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

// The errors of the operations, which the handler turns into status
// codes.
var (
	// ErrInvalidRequest is a file name, a Trace Reference or a file that
	// the TCE cannot take as it is.
	ErrInvalidRequest = errors.New("invalid request")
	// ErrNotFound is a file that the TCE does not hold.
	ErrNotFound = errors.New("not found")
	// ErrConflict is a file whose name the TCE holds with other octets.
	ErrConflict = errors.New("conflict")
	// ErrOutOfService is a file sent while the operator has the TCE
	// shut down or locked.
	ErrOutOfService = errors.New("out of service")
)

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
}

// New makes a TCE that keeps its files under dir, which it makes if
// there is none, so that a directory that cannot be written to stops
// the node at the start rather than at the first file.
func New(dir string, log *slog.Logger) (*TCE, error) {
	// The files hold the signalling of the traced users, so the
	// directory is the TCE's own.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("tce: %w", err)
	}
	return &TCE{dir: dir, log: log}, nil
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

// Put keeps body as the trace file fileName. It reports true when it
// stored the file, and false when it held a file of that name with the
// same octets already, which is a file that its sender sent again.
func (t *TCE) Put(fileName string, body []byte) (StoredFile, bool, error) {
	if m := t.managed.Load(); m != nil && m.AdministrativeState() != maintenance.Unlocked {
		return StoredFile{}, false, fmt.Errorf("%w: the TCE is %s and takes no trace file", ErrOutOfService, m.AdministrativeState())
	}
	name, err := parseFileName(fileName)
	if err != nil {
		return StoredFile{}, false, err
	}
	file, err := tracefile.Decode(body)
	if err != nil {
		return StoredFile{}, false, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	if err := nameMatches(name, file); err != nil {
		return StoredFile{}, false, fmt.Errorf("%w: file name %q: %v", ErrInvalidRequest, fileName, err)
	}
	created, err := t.store(name.TraceReference, fileName, body)
	if errors.Is(err, ErrConflict) {
		t.log.Warn("trace file refused: another file has its name", "file", fileName)
		return StoredFile{}, false, err
	}
	if err != nil {
		return StoredFile{}, false, fmt.Errorf("tce: storing %s: %w", fileName, err)
	}
	if created {
		t.log.Info("trace file stored", "file", fileName, "size", len(body))
	}
	return describe(fileName, name, int64(len(body))), created, nil
}

// parseFileName reads the name of a trace file of type A. The file is
// stored under the name as it is written, which B.1 allows two ways for
// a time zone without an offset from UTC: +0000 and -0000.
func parseFileName(s string) (tracefile.Name, error) {
	// tracefile.ParseName refuses these too, as characters that no
	// field of a name holds. They are named here because they are what
	// would take a file out of its directory.
	if strings.ContainsAny(s, `/\`) {
		return tracefile.Name{}, fmt.Errorf("%w: file name %q holds a path separator", ErrInvalidRequest, s)
	}
	n, err := tracefile.ParseName(s)
	if err != nil {
		return tracefile.Name{}, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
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
// time it received the request that started the recording, so that a
// file it writes again has the same name; the first message of the file
// may be later.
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

// attempts bounds how often an operation starts over because a delete
// of the same Trace Reference removed its directory, or put a file in
// it, while it ran.
const attempts = 3

// store gives body the name fileName in the directory of ref, unless a
// file has that name already, and reports whether it did. It returns
// ErrConflict for a file of that name with other octets.
func (t *TCE) store(ref tracefile.TraceReference, fileName string, body []byte) (bool, error) {
	dir := filepath.Join(t.dir, ref.String())
	var err error
	for range attempts {
		var created bool
		created, err = link(dir, fileName, body)
		// The directory went while the file was on its way into it:
		// a delete of the Trace Reference ran meanwhile. The file
		// arrived after the delete, so it is kept.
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
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, fs.ErrExist) {
		return false, err
	}
	held, err := os.ReadFile(final)
	if err != nil {
		return false, err
	}
	if !bytes.Equal(held, body) {
		return false, fmt.Errorf("%w: the TCE holds a trace file %s with other octets, and keeps it", ErrConflict, fileName)
	}
	return false, nil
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
		return FileList{}, fmt.Errorf("tce: listing %s: %w", ref, err)
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		// A name that the TCE did not give, such as that of a file
		// copied there by hand, is not one of the trace files.
		name, err := tracefile.ParseName(e.Name())
		if err != nil || name.TraceReference != ref {
			continue
		}
		info, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue // deleted since the directory was read
		}
		if err != nil {
			return FileList{}, fmt.Errorf("tce: listing %s: %w", ref, err)
		}
		list.Files = append(list.Files, describe(e.Name(), name, info.Size()))
	}
	slices.SortFunc(list.Files, func(a, b StoredFile) int {
		return cmp.Or(a.Start.Compare(b.Start), strings.Compare(a.FileName, b.FileName))
	})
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
		return nil, err
	}
	if name.TraceReference != ref {
		return nil, fmt.Errorf("%w: the file %s is not one of the Trace Reference %s", ErrNotFound, fileName, ref)
	}
	b, err := os.ReadFile(filepath.Join(t.dir, ref.String(), fileName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: no trace file %s", ErrNotFound, fileName)
	}
	if err != nil {
		return nil, fmt.Errorf("tce: reading %s: %w", fileName, err)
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

// Delete removes every file of ref. Removing a Trace Reference that has
// none succeeds, so that a delete may be sent again.
func (t *TCE) Delete(ref tracefile.TraceReference) error {
	dir := filepath.Join(t.dir, ref.String())
	var err error
	for range attempts {
		err = os.RemoveAll(dir)
		// A file came into the directory after its files were removed
		// and before the directory was: the removal takes it too.
		if !errors.Is(err, syscall.ENOTEMPTY) {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("tce: deleting %s: %w", ref, err)
	}
	t.log.Info("trace files deleted", "trace_reference", ref.String())
	return nil
}
