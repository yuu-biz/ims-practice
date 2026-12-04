package tce

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The errors of the reading side, which the handler turns into status
// codes.
var (
	// ErrInvalidRequest is a file name or a Trace Reference that the TCE
	// cannot take as it is.
	ErrInvalidRequest = errors.New("invalid request")
	// ErrNotFound is a file that the TCE does not hold.
	ErrNotFound = errors.New("not found")
)

// errConflict is a file whose name the TCE holds with other octets.
var errConflict = errors.New("conflict")

// MaxFileSize bounds a trace file. A file holds each message in hex,
// twice its size, so a call of a few dozen SIP messages comes to a few
// hundred kilooctets; the bound leaves room for a long call with many
// re-INVITEs, and keeps a request from holding the memory of the node.
const MaxFileSize = 4 << 20

// TCE keeps the trace files in a directory. It holds nothing else, so
// that several instances may share the directory.
type TCE struct {
	dir     string
	managed atomic.Pointer[maintenance.ManagedFunction]
	log     *slog.Logger

	// beforeRemovingDirectory, when set, runs in Delete after it has
	// removed what it read and before it removes the directory. A test
	// stores a file there, as another instance can.
	beforeRemovingDirectory func()
}

// New makes a TCE that keeps its files under dir, which it makes if
// there is none, and checks that dir takes a file and a hard link to
// it, so that a directory that the TCE cannot store files in stops the
// node at the start rather than at the first file.
func New(dir string, log *slog.Logger) (*TCE, error) {
	// The files hold the signalling of the traced users, so the
	// directory is the TCE's own.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("tce: %w", err)
	}
	if err := probe(dir); err != nil {
		return nil, fmt.Errorf("tce: %w", err)
	}
	return &TCE{dir: dir, log: log}, nil
}

// probe creates a file in dir and links it to a second name, the two
// steps by which link stores a trace file, and removes both. Their
// names start with a dot, as those of the temporary files of link do.
func probe(dir string) error {
	f, err := os.CreateTemp(dir, ".probe-")
	if err != nil {
		return fmt.Errorf("the directory %s takes no file: %w", dir, err)
	}
	defer os.Remove(f.Name())
	if err := f.Close(); err != nil {
		return fmt.Errorf("the directory %s takes no file: %w", dir, err)
	}
	linked := f.Name() + ".link"
	if err := os.Link(f.Name(), linked); err != nil {
		return fmt.Errorf("the directory %s takes no hard link, with which the TCE gives each trace file its name: %w", dir, err)
	}
	return os.Remove(linked)
}

// StoredFile is a trace file that the TCE holds: the fields of its name
// (TS 32.423 B.1), and its size.
type StoredFile struct {
	FileName string `json:"file_name"`
	// Start is the time of the first record of the file, to the second
	// as the name gives it.
	Start                          time.Time `json:"start"`
	SenderType                     string    `json:"sender_type"`
	SenderName                     string    `json:"sender_name"`
	TraceReference                 string    `json:"trace_reference"`
	TraceRecordingSessionReference string    `json:"trace_recording_session_reference"`
	// Size is the number of octets of the file.
	Size int64 `json:"size"`
}

// FileList is the files of one Trace Reference.
type FileList struct {
	Files []StoredFile `json:"files"`
}

// TraceReferenceList is one page of the Trace References that the TCE
// keeps files of, in their order.
type TraceReferenceList struct {
	TraceReferences []string `json:"trace_references"`
	// Next is where the next page starts: the last Trace Reference of a
	// page that holds as many as its limit, "" on the last page.
	Next string `json:"next,omitempty"`
}

// Message is one message of a trace file, with its SIP text.
type Message struct {
	// Interface is the interface the message crossed, such as Gm.
	Interface string `json:"interface"`
	// Name is the method of a request, or the status code and reason
	// phrase of a response.
	Name      string    `json:"name"`
	Time      time.Time `json:"time"`
	Initiator Endpoint  `json:"initiator"`
	Target    Endpoint  `json:"target"`
	// SIP is the message as it crossed the wire. Octets that are not
	// UTF-8, as a binary body may hold, read as U+FFFD here; the file
	// itself keeps every octet.
	SIP string `json:"sip"`
}

// Endpoint is the element that sent a message or the one it was sent
// to.
type Endpoint struct {
	Address string `json:"address"`
	Type    string `json:"type,omitempty"`
}

// MessageList is the messages of one trace file, in its order.
type MessageList struct {
	Messages []Message `json:"messages"`
}

// outcome is what came of taking a trace file. It is all that a
// sender needs to learn: whether the file is there, whether to send it
// again later, or whether never to send it again.
type outcome int

const (
	// outcomeStored: the TCE stored the file.
	outcomeStored outcome = iota + 1
	// outcomeAlreadyStored: the TCE held the same octets under the name
	// already, a file that its sender sent again.
	outcomeAlreadyStored
	// outcomeConflict: the TCE holds other octets under the name, and
	// keeps them.
	outcomeConflict
	// outcomeNotAcceptable: the name is not that of a trace file of type
	// A, or the file is not one that the TCE takes, or the two disagree.
	outcomeNotAcceptable
	// outcomeNotStored: the TCE did not store the file now, because its
	// storage failed or the operator has it out of service. It may take
	// the same file later.
	outcomeNotStored
)

// take keeps file as the trace file fileName, unless the TCE holds a
// file of that name already. It is the one way into the TCE: the FTP
// server (ftp.go) calls it for every file that comes whole, and another
// way to send files would call it too. The error says why for every
// outcome but outcomeStored and outcomeAlreadyStored.
func (t *TCE) take(fileName string, file []byte) (outcome, error) {
	if m := t.managed.Load(); m != nil && m.AdministrativeState() != maintenance.Unlocked {
		return outcomeNotStored, fmt.Errorf("the TCE is %s and takes no trace file", m.AdministrativeState())
	}
	name, err := parseFileName(fileName)
	if err != nil {
		return outcomeNotAcceptable, err
	}
	decoded, err := tracefile.Decode(file)
	if err != nil {
		return outcomeNotAcceptable, err
	}
	if err := nameMatches(name, decoded); err != nil {
		return outcomeNotAcceptable, fmt.Errorf("file name %q: %w", fileName, err)
	}
	created, err := t.store(name.TraceReference, fileName, file)
	switch {
	case errors.Is(err, errConflict):
		t.log.Warn("trace file refused: another file has its name", "file", fileName)
		return outcomeConflict, err
	case err != nil:
		t.log.Error("trace file not stored", "file", fileName, "error", err.Error())
		return outcomeNotStored, fmt.Errorf("storing %s: %w", fileName, withoutPath(err))
	case created:
		t.log.Info("trace file stored", "file", fileName, "size", len(file))
		return outcomeStored, nil
	}
	return outcomeAlreadyStored, nil
}

// parseFileName reads the name of a trace file of type A. The file is
// stored under the name as it is written, which B.1 allows two ways for
// a time zone without an offset from UTC: +0000 and -0000.
func parseFileName(s string) (tracefile.Name, error) {
	// tracefile.ParseName refuses these too, as characters that no
	// field of a name holds. They are named here because they are what
	// would take a file out of its directory.
	if strings.ContainsAny(s, `/\`) {
		return tracefile.Name{}, fmt.Errorf("file name %q holds a path separator", s)
	}
	n, err := tracefile.ParseName(s)
	if err != nil {
		return tracefile.Name{}, err
	}
	// The API gives the time of a file in UTC, in RFC 3339, whose year
	// has four digits. A name of the year 9999 or 0001 can be outside
	// them in UTC, by its offset.
	if y := n.Start.UTC().Year(); y < 1 || y > 9999 {
		return tracefile.Name{}, fmt.Errorf("file name %q: its time %s is not in the years 1 to 9999 in UTC", s, n.Start.UTC().Format(time.RFC3339))
	}
	return n, nil
}

// nameMatches tells whether the name of a file says what the file
// holds: the Trace Session and the Trace Recording Session that its
// messages belong to, and the type of the element that sent it. The
// collector files the file by its name, so a name that says otherwise
// would put the file among the records of another Trace Session.
//
// The time of the name is not compared. The sender names a file by the
// time of the first message it stored for the recording, and keeps that
// name when it writes the file again; by then the file may have lost
// that message, and the clocks of two instances that recorded the
// messages may differ.
func nameMatches(n tracefile.Name, f tracefile.File) error {
	switch {
	case n.TraceReference != f.Session.TraceReference:
		return fmt.Errorf("it gives the Trace Reference %s, the file holds %s", n.TraceReference, f.Session.TraceReference)
	case n.TraceRecordingSessionReference != f.Session.Reference:
		return fmt.Errorf("it gives the Trace Recording Session Reference %X, the file holds %X", n.TraceRecordingSessionReference, f.Session.Reference)
	case n.SenderType != f.SenderType:
		return fmt.Errorf("it gives the sender type %s, the file holds %s", n.SenderType, f.SenderType)
	}
	return nil
}

// attempts bounds how often store starts over because a delete of the
// same Trace Reference ran meanwhile. A delete reads the directory once,
// removes what it read, and then removes the directory (Delete), so it
// fails at most two attempts of a store: the one whose temporary file,
// or whose file under the name, the delete read and removed, and the
// next, whose directory the delete removed before the temporary file
// was made. The third attempt stores the file. When
// several deletes, or other stores of the same name, run at once, the
// attempts can run out; the store then fails, and the sender sends the
// file again later.
const attempts = 3

// store gives body the name fileName in the directory of ref, unless a
// file has that name already, and reports whether it did. It returns
// errConflict for a file of that name with other octets.
func (t *TCE) store(ref tracefile.TraceReference, fileName string, body []byte) (bool, error) {
	dir := filepath.Join(t.dir, ref.String())
	var err error
	for range attempts {
		var created bool
		created, err = link(dir, fileName, body)
		// The directory, or the temporary file in it, went while the
		// file was on its way: a delete of the Trace Reference ran
		// meanwhile. The file arrives after the delete, so it is kept.
		if !errors.Is(err, fs.ErrNotExist) {
			return created, err
		}
	}
	return false, err
}

// link writes body to a temporary file of dir and then links the file
// to its name. A hard link, unlike a rename, fails when the name exists,
// and it does so in one step of the file system, so of two instances
// that write the same name at once, one links its file and the other
// finds that file, whole. The temporary file starts with a dot, which
// no name of a trace file does, so that a listing passes over it; one
// that a crash leaves behind goes with the delete of its Trace
// Reference.
func link(dir, fileName string, body []byte) (bool, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, err
	}
	tmp, err := os.CreateTemp(dir, ".incoming-")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(body)
	// Synced before it has its name, so that a file that has a name is
	// whole even after the node lost power.
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return false, err
	}
	final := filepath.Join(dir, fileName)
	err = os.Link(tmp.Name(), final)
	created := err == nil
	if !created && !errors.Is(err, fs.ErrExist) {
		return false, err
	}
	if !created {
		held, err := os.ReadFile(final)
		if err != nil {
			return false, err
		}
		if !bytes.Equal(held, body) {
			return false, fmt.Errorf("%w: the TCE holds a trace file %s with other octets, and keeps it", errConflict, fileName)
		}
	}
	// The name is in the directory, but a loss of power can still take
	// it away until the directory itself is on the disk, and the reply
	// that the TCE has the file waits for that; a name that another
	// instance linked may not be there yet either. The directory of the
	// Trace Reference may be new, so its parent is synced as well.
	if err := syncDir(dir); err != nil {
		return false, err
	}
	if err := syncDir(filepath.Dir(dir)); err != nil {
		return false, err
	}
	return created, nil
}

// syncDir writes the entries of the directory dir to the disk.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}

// Files lists the files of ref, the earliest first. It reads the one
// directory of ref.
func (t *TCE) Files(ref tracefile.TraceReference) (FileList, error) {
	list := FileList{Files: []StoredFile{}}
	entries, err := os.ReadDir(filepath.Join(t.dir, ref.String()))
	if errors.Is(err, fs.ErrNotExist) {
		return list, nil
	}
	if err != nil {
		return FileList{}, t.storageError("listing "+ref.String(), err)
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		// A name that the TCE did not give, such as that of a file
		// copied there by hand, is not one of the trace files.
		name, err := parseFileName(e.Name())
		if err != nil || name.TraceReference != ref {
			continue
		}
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue // deleted since the directory was read
		}
		if err != nil {
			return FileList{}, t.storageError("listing "+ref.String(), err)
		}
		list.Files = append(list.Files, describe(e.Name(), name, info.Size()))
	}
	slices.SortFunc(list.Files, func(a, b StoredFile) int {
		return cmp.Or(a.Start.Compare(b.Start), strings.Compare(a.FileName, b.FileName))
	})
	return list, nil
}

// TraceReferences lists the Trace References that the TCE keeps files
// of, at most limit of them, in their order, starting after after, or
// at the first for "". It reads the names in the one directory that
// holds a directory per Trace Reference, and reads none of those: a
// name stands for a Trace Reference whether or not a file has been
// given its name in it yet, as when the first file of the Trace
// Reference is still being written. There are as many names as Trace
// References with files, which the OAM removes with their jobs.
func (t *TCE) TraceReferences(after string, limit int) (TraceReferenceList, error) {
	list := TraceReferenceList{TraceReferences: []string{}}
	entries, err := os.ReadDir(t.dir)
	if err != nil {
		return TraceReferenceList{}, t.storageError("listing the Trace References", err)
	}
	// os.ReadDir gives the names in their order, which is that of the
	// Trace References.
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || name <= after {
			continue
		}
		// A directory that the TCE did not make is no Trace Reference.
		if _, err := tracefile.ParseTraceReference(name); err != nil {
			continue
		}
		list.TraceReferences = append(list.TraceReferences, name)
		if len(list.TraceReferences) == limit {
			list.Next = name
			break
		}
	}
	return list, nil
}

func describe(fileName string, n tracefile.Name, size int64) StoredFile {
	return StoredFile{
		FileName:                       fileName,
		Start:                          n.Start.UTC(),
		SenderType:                     n.SenderType,
		SenderName:                     n.SenderName,
		TraceReference:                 n.TraceReference.String(),
		TraceRecordingSessionReference: fmt.Sprintf("%X", n.TraceRecordingSessionReference),
		Size:                           size,
	}
}

// Read gives the file fileName of ref as it was received.
func (t *TCE) Read(ref tracefile.TraceReference, fileName string) ([]byte, error) {
	name, err := parseFileName(fileName)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	if name.TraceReference != ref {
		return nil, fmt.Errorf("%w: the file %s is not one of the Trace Reference %s", ErrNotFound, fileName, ref)
	}
	b, err := os.ReadFile(filepath.Join(t.dir, ref.String(), fileName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: no trace file %s", ErrNotFound, fileName)
	}
	if err != nil {
		return nil, t.storageError("reading "+fileName, err)
	}
	return b, nil
}

// Messages gives the messages of the file fileName of ref in their
// order.
func (t *TCE) Messages(ref tracefile.TraceReference, fileName string) (MessageList, error) {
	b, err := t.Read(ref, fileName)
	if err != nil {
		return MessageList{}, err
	}
	// The file was checked when it came, so a file that does not read
	// now is one that changed on the disk.
	f, err := tracefile.Decode(b)
	if err != nil {
		return MessageList{}, fmt.Errorf("tce: the stored file %s: %w", fileName, err)
	}
	list := MessageList{Messages: []Message{}}
	for _, m := range f.Session.Messages {
		name, err := m.Name()
		if err != nil {
			return MessageList{}, fmt.Errorf("tce: the stored file %s: %w", fileName, err)
		}
		list.Messages = append(list.Messages, Message{
			Interface: m.Interface,
			Name:      name,
			Time:      m.Time.UTC(),
			Initiator: Endpoint{Address: m.Initiator.Address, Type: m.Initiator.Type},
			Target:    Endpoint{Address: m.Target.Address, Type: m.Target.Type},
			SIP:       string(m.Raw),
		})
	}
	return list, nil
}

// Delete removes every file of ref: it reads the directory of ref,
// removes each entry that it read, and then the directory. Removing a
// Trace Reference that has none succeeds, so that a delete may be sent
// again.
//
// Another instance may store a file of ref while the delete runs. A file
// stored before the delete read the directory goes. One that comes after
// the read stays, whole, and keeps the directory: it arrived after the
// delete, as a file sent a moment later would. The delete has removed
// every file that it found, and succeeds. Reading the directory again
// would not end the race, since a file can come at any time.
func (t *TCE) Delete(ref tracefile.TraceReference) error {
	dir := filepath.Join(t.dir, ref.String())
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return t.storageError("deleting "+ref.String(), err)
	}
	for _, e := range entries {
		// Every entry goes: a temporary file that a crash left behind,
		// or a directory made there by hand, as well as the files.
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return t.storageError("deleting "+ref.String(), err)
		}
	}
	if t.beforeRemovingDirectory != nil {
		t.beforeRemovingDirectory()
	}
	switch err := os.Remove(dir); {
	case errors.Is(err, syscall.ENOTEMPTY):
		t.log.Info("trace files deleted; a file that came meanwhile is kept", "trace_reference", ref.String())
		return nil
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return t.storageError("deleting "+ref.String(), err)
	}
	t.log.Info("trace files deleted", "trace_reference", ref.String())
	return nil
}

// storageError logs err, an error of the file system, and returns it
// for a reply without the paths that it names. Whoever sends or reads a
// file has no need to learn where the TCE keeps its files; the log of
// the node tells the operator.
func (t *TCE) storageError(doing string, err error) error {
	t.log.Error("trace file storage failed", "doing", doing, "error", err.Error())
	return fmt.Errorf("tce: %s: %w", doing, withoutPath(err))
}

// withoutPath is an error of the os package without the paths that it
// names: the operation and the error of the system call alone.
func withoutPath(err error) error {
	var pathErr *fs.PathError
	var linkErr *os.LinkError
	switch {
	case errors.As(err, &pathErr):
		return fmt.Errorf("%s: %w", pathErr.Op, pathErr.Err)
	case errors.As(err, &linkErr):
		return fmt.Errorf("%s: %w", linkErr.Op, linkErr.Err)
	}
	return err
}
