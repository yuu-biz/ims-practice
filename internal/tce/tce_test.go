package tce

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/ftp"
	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/openapitest"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The Trace Session of the tests: MCC 001 and MNC 01, the test PLMN,
// whose Trace Reference the file names carry as 00F11000012A.
var (
	traced     = tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0x00, 0x01, 0x2A}}
	tracedHex  = "00F11000012A"
	otherTrace = tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0x00, 0x01, 0x2B}}
	recorded   = time.Date(2026, 12, 3, 10, 15, 0, 0, time.FixedZone("", 9*60*60))
)

const (
	register = "REGISTER sip:ims.mnc001.mcc001.3gppnetwork.org SIP/2.0\r\n" +
		"Via: SIP/2.0/UDP 192.0.2.10:5060;branch=z9hG4bK-r1\r\n" +
		"Max-Forwards: 70\r\n" +
		"To: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org>\r\n" +
		"From: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org>;tag=r1\r\n" +
		"Call-ID: trace-register-1\r\n" +
		"CSeq: 1 REGISTER\r\n" +
		"Content-Length: 0\r\n\r\n"
	unauthorized = "SIP/2.0 401 Unauthorized\r\n" +
		"Via: SIP/2.0/UDP 192.0.2.10:5060;branch=z9hG4bK-r1\r\n" +
		"To: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org>;tag=s1\r\n" +
		"From: <sip:+12025550101@ims.mnc001.mcc001.3gppnetwork.org>;tag=r1\r\n" +
		"Call-ID: trace-register-1\r\n" +
		"CSeq: 1 REGISTER\r\n" +
		"Content-Length: 0\r\n\r\n"
)

// recording describes a trace file that a P-CSCF sends: its name and
// what it holds.
type recording struct {
	ref        tracefile.TraceReference
	session    uint16
	senderType string
	start      time.Time
	messages   []string
}

func newRecording(session uint16, messages ...string) recording {
	return recording{ref: traced, session: session, senderType: "PCSCF", start: recorded, messages: messages}
}

func (r recording) name() string {
	return tracefile.Name{Start: r.start, SenderType: r.senderType, SenderName: "pcscf-1",
		TraceReference: r.ref, TraceRecordingSessionReference: r.session}.String()
}

func (r recording) file(t *testing.T) []byte {
	t.Helper()
	f := tracefile.File{SenderType: r.senderType, BeginTime: r.start,
		Session: tracefile.TraceRecordingSession{Reference: r.session, Start: r.start, TraceReference: r.ref}}
	for i, m := range r.messages {
		f.Session.Messages = append(f.Session.Messages, tracefile.Message{
			Interface: "Gm",
			Time:      r.start.Add(time.Duration(i+1) * 250 * time.Millisecond),
			Initiator: tracefile.Endpoint{Address: "192.0.2.10:5060", Type: "UE"},
			Target:    tracefile.Endpoint{Address: "192.0.2.20:5060", Type: "PCSCF"},
			Raw:       []byte(m),
		})
	}
	b, err := tracefile.Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// node is a TCE as a node runs it: its FTP server on a port of the
// loopback that the system picks, and its HTTP handler, with every
// exchange checked against openapi.yaml.
type node struct {
	tce  *TCE
	ftp  string
	http http.Handler
}

const (
	account  = "trace"
	password = "test-password-trace"
)

func newNode(t *testing.T, dir string) node {
	t.Helper()
	tce, err := New(dir, quiet())
	if err != nil {
		t.Fatal(err)
	}
	server := tce.FTPServer(account, password, ftp.PortRange{})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go server.Serve(l)
	t.Cleanup(func() { server.Close() })
	return node{tce: tce, ftp: l.Addr().String(), http: openapitest.Load(t, "openapi.yaml").Handler(t, tce.Handler())}
}

// upload sends file under name to the FTP server at addr, as a network
// element does: it logs in, stores the file, and quits. It returns nil
// for a STOR that ended in 226, and the *ftp.Error of any other reply.
func upload(addr, name string, file []byte) error {
	c, err := ftp.Dial(addr, 10*time.Second)
	if err != nil {
		return err
	}
	defer c.Quit()
	if err := c.Login(account, password); err != nil {
		return err
	}
	return c.Store(name, file)
}

// refused is the reply that turned the STOR down, or the zero Reply.
func refused(t *testing.T, err error) ftp.Reply {
	t.Helper()
	var e *ftp.Error
	if err != nil && !errors.As(err, &e) {
		t.Fatalf("the upload failed without a reply: %v", err)
	}
	if e == nil {
		return ftp.Reply{}
	}
	return e.Reply
}

type answer struct {
	status int
	header http.Header
	body   []byte
}

func send(h http.Handler, method, path string) answer {
	req := httptest.NewRequest(method, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return answer{rec.Code, rec.Header(), rec.Body.Bytes()}
}

func decode[T any](t *testing.T, a answer) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(a.body, &v); err != nil {
		t.Fatalf("the answer %d is not JSON: %v\n%s", a.status, err, a.body)
	}
	return v
}

// entries lists what dir holds, the temporary files too.
func entries(t *testing.T, dir string) []string {
	t.Helper()
	des, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range des {
		names = append(names, d.Name())
	}
	return names
}

// TestATraceFileIsKeptUnderItsTraceReference: a file that a network
// element stores over FTP is in the directory of its Trace Reference
// under its own name, octet for octet, and the HTTP API lists it, serves
// it back octet for octet, and turns its messages back into SIP text.
func TestATraceFileIsKeptUnderItsTraceReference(t *testing.T) {
	dir := t.TempDir()
	n := newNode(t, dir)
	rec := newRecording(0x1F, register, unauthorized)
	name, file := rec.name(), rec.file(t)

	if err := upload(n.ftp, name, file); err != nil {
		t.Fatalf("STOR %s: %v", name, err)
	}
	stored, err := os.ReadFile(filepath.Join(dir, tracedHex, name))
	if err != nil || !bytes.Equal(stored, file) {
		t.Fatalf("the stored file is %q (%v), want the octets that were sent", stored, err)
	}
	if got := entries(t, filepath.Join(dir, tracedHex)); !slices.Equal(got, []string{name}) {
		t.Errorf("the directory holds %v, want the file alone", got)
	}

	want := StoredFile{
		FileName: name, Start: recorded.UTC(), SenderType: "PCSCF", SenderName: "pcscf-1",
		TraceReference: tracedHex, TraceRecordingSessionReference: "1F", Size: int64(len(file)),
	}
	list := decode[FileList](t, send(n.http, http.MethodGet, TraceSessionFilesPath(tracedHex)))
	if !slices.Equal(list.Files, []StoredFile{want}) {
		t.Errorf("the list is %+v, want %+v", list.Files, want)
	}

	get := send(n.http, http.MethodGet, TraceSessionFilePath(tracedHex, name))
	if get.status != http.StatusOK || get.header.Get("Content-Type") != "application/xml" || !bytes.Equal(get.body, file) {
		t.Errorf("GET = %d %s %q, want 200 and the file as it was sent", get.status, get.header.Get("Content-Type"), get.body)
	}

	messages := decode[MessageList](t, send(n.http, http.MethodGet, MessagesPath(tracedHex, name)))
	wantMessages := []Message{
		{Interface: "Gm", Name: "REGISTER", Time: recorded.Add(250 * time.Millisecond).UTC(),
			Initiator: Endpoint{Address: "192.0.2.10:5060", Type: "UE"}, Target: Endpoint{Address: "192.0.2.20:5060", Type: "PCSCF"}, SIP: register},
		{Interface: "Gm", Name: "401 Unauthorized", Time: recorded.Add(500 * time.Millisecond).UTC(),
			Initiator: Endpoint{Address: "192.0.2.10:5060", Type: "UE"}, Target: Endpoint{Address: "192.0.2.20:5060", Type: "PCSCF"}, SIP: unauthorized},
	}
	if !slices.Equal(messages.Messages, wantMessages) {
		t.Errorf("the messages are\n%+v\nwant\n%+v", messages.Messages, wantMessages)
	}
}

// TestAFileOfAKnownNameIsKeptAsItWas: the same octets again are the
// file that its sender sent once more, and end in 226. Other octets
// under the same name end in 552, which tells the sender not to send
// them again, and the file of that name stays as it was.
func TestAFileOfAKnownNameIsKeptAsItWas(t *testing.T) {
	dir := t.TempDir()
	n := newNode(t, dir)
	first := newRecording(7, register, unauthorized)
	name, file := first.name(), first.file(t)
	for range 2 {
		if err := upload(n.ftp, name, file); err != nil {
			t.Fatalf("STOR %s: %v", name, err)
		}
	}

	shorter := newRecording(7, register).file(t)
	if r := refused(t, upload(n.ftp, name, shorter)); r.Code != 552 || !strings.Contains(r.Text, name) {
		t.Errorf("other octets under the name = %v, want 552 naming the file", r)
	}
	if stored, _ := os.ReadFile(filepath.Join(dir, tracedHex, name)); !bytes.Equal(stored, file) {
		t.Errorf("after the 552 the stored file is %q, want the first one", stored)
	}
	if got := entries(t, filepath.Join(dir, tracedHex)); !slices.Equal(got, []string{name}) {
		t.Errorf("the directory holds %v, want the first file alone", got)
	}
}

// TestFilesThatTheTCETurnsDown: a file that breaks the schema, whose
// name is not that of a trace file of type A, or whose name says another
// thing than the file, ends in 551; a name with a path separator is
// turned down with 553 before the file comes. Nothing is stored.
func TestFilesThatTheTCETurnsDown(t *testing.T) {
	good := newRecording(0x1F, register)
	otherRef := good
	otherRef.ref = otherTrace
	otherSession := good
	otherSession.session = 0x20
	otherSender := good
	otherSender.senderType = "SCSCF"
	// No file system here takes a name longer than 255 octets.
	long := tracefile.Name{Start: good.start, SenderType: good.senderType, SenderName: strings.Repeat("p", 300),
		TraceReference: good.ref, TraceRecordingSessionReference: good.session}.String()
	for _, tt := range []struct {
		name, fileName string
		body           func(t *testing.T) []byte
		code           int
		want           string
	}{
		{"a file that is not XML", good.name(),
			func(*testing.T) []byte { return []byte("REGISTER sip:ims SIP/2.0\r\n\r\n") }, 551, "tracefile"},
		{"a file that breaks the schema", good.name(),
			func(t *testing.T) []byte {
				return bytes.Replace(good.file(t), []byte(`traceRecSessionRef="001F"`), []byte(`traceRecSessionRef="1F"`), 1)
			}, 551, "traceRecSessionRef"},
		{"a name of type B, several Trace Recording Sessions", "B" + strings.TrimPrefix(good.name(), "A"), good.file, 551, "type A"},
		{"a name of another Trace Reference", otherRef.name(), good.file, 551, "Trace Reference 00F11000012B"},
		{"a name of another Trace Recording Session", otherSession.name(), good.file, 551, "Trace Recording Session Reference 20"},
		{"a name of another sender type", otherSender.name(), good.file, 551, "sender type SCSCF"},
		{"a name longer than a file name may be", long, good.file, 551, "255"},
		{"a name with a slash", "x/" + good.name(), good.file, 553, "File name not allowed"},
		{"a name with a backslash", `x\` + good.name(), good.file, 553, "File name not allowed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			n := newNode(t, dir)
			r := refused(t, upload(n.ftp, tt.fileName, tt.body(t)))
			if r.Code != tt.code || !strings.Contains(r.Text, tt.want) {
				t.Errorf("STOR = %v, want %d saying %q", r, tt.code, tt.want)
			}
			for _, d := range []string{dir, filepath.Join(dir, tracedHex), filepath.Join(dir, "00F11000012B")} {
				if got := entries(t, d); len(got) != 0 {
					t.Errorf("%s holds %v, want nothing", d, got)
				}
			}
		})
	}
}

// A file of no message is one that the schema allows, so the TCE takes
// it: whether to send one is the sender's choice.
func TestAFileWithoutMessagesIsAFile(t *testing.T) {
	n := newNode(t, t.TempDir())
	empty := newRecording(0x1F)
	if err := upload(n.ftp, empty.name(), empty.file(t)); err != nil {
		t.Errorf("STOR of a file of no message: %v", err)
	}
}

// TestTheFilesOfATraceReference: the list holds the files of one Trace
// Reference, the earliest first, a Trace Reference with no file has an
// empty list, and a delete removes the files of its Trace Reference and
// no other, as often as it is sent.
func TestTheFilesOfATraceReference(t *testing.T) {
	dir := t.TempDir()
	n := newNode(t, dir)
	later := newRecording(2, register)
	later.start = recorded.Add(time.Minute)
	earlier := newRecording(1, register)
	elsewhere := newRecording(1, register)
	elsewhere.ref = otherTrace
	for _, r := range []recording{later, earlier, elsewhere} {
		if err := upload(n.ftp, r.name(), r.file(t)); err != nil {
			t.Fatalf("STOR %s: %v", r.name(), err)
		}
	}
	// A temporary file that a stopped instance left behind is no file of
	// the list.
	if err := os.WriteFile(filepath.Join(dir, tracedHex, ".incoming-1"), []byte("<?xml"), 0o600); err != nil {
		t.Fatal(err)
	}

	names := func(ref string) []string {
		t.Helper()
		a := send(n.http, http.MethodGet, TraceSessionFilesPath(ref))
		if a.status != http.StatusOK {
			t.Fatalf("GET the list of %s = %d %s", ref, a.status, a.body)
		}
		var out []string
		for _, f := range decode[FileList](t, a).Files {
			out = append(out, f.FileName)
		}
		return out
	}
	if got, want := names(tracedHex), []string{earlier.name(), later.name()}; !slices.Equal(got, want) {
		t.Errorf("the files are %v, want %v", got, want)
	}
	if got := names("00F11000FFFF"); len(got) != 0 {
		t.Errorf("a Trace Reference with no file lists %v", got)
	}
	if a := send(n.http, http.MethodGet, TraceSessionFilesPath("00f11000012a")); a.status != http.StatusBadRequest {
		t.Errorf("a Trace Reference in lower case = %d, want 400", a.status)
	}

	for range 2 {
		if a := send(n.http, http.MethodDelete, TraceSessionPath(tracedHex)); a.status != http.StatusNoContent {
			t.Fatalf("DELETE = %d %s, want 204", a.status, a.body)
		}
	}
	if got := names(tracedHex); len(got) != 0 {
		t.Errorf("after the delete the list is %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, tracedHex)); !os.IsNotExist(err) {
		t.Errorf("the directory of the Trace Reference stayed: %v", err)
	}
	if a := send(n.http, http.MethodGet, TraceSessionFilePath(tracedHex, earlier.name())); a.status != http.StatusNotFound {
		t.Errorf("GET a deleted file = %d, want 404", a.status)
	}
	if got := names("00F11000012B"); !slices.Equal(got, []string{elsewhere.name()}) {
		t.Errorf("the other Trace Reference lists %v, want its file", got)
	}
}

// TestTheTraceReferencesOfTheFiles: the TCE lists, a page at a time and
// in their order, the Trace References that it keeps files of, and no
// other name of its directory.
func TestTheTraceReferencesOfTheFiles(t *testing.T) {
	dir := t.TempDir()
	n := newNode(t, dir)
	page := func(query string) TraceReferenceList {
		t.Helper()
		a := send(n.http, http.MethodGet, TraceSessionsPath+query)
		if a.status != http.StatusOK {
			t.Fatalf("GET %s = %d %s", TraceSessionsPath+query, a.status, a.body)
		}
		return decode[TraceReferenceList](t, a)
	}
	if got := page(""); got.TraceReferences == nil || len(got.TraceReferences) != 0 || got.Next != "" {
		t.Errorf("a TCE with no file lists %+v, want an empty list", got)
	}

	refs := []string{"00F11000012A", "00F11000012B", "00F110FFFFFF"}
	for _, hex := range refs {
		ref, err := tracefile.ParseTraceReference(hex)
		if err != nil {
			t.Fatal(err)
		}
		r := newRecording(1, register)
		r.ref = ref
		if err := upload(n.ftp, r.name(), r.file(t)); err != nil {
			t.Fatalf("STOR %s: %v", r.name(), err)
		}
	}
	// Names that the TCE did not give are no Trace References: a
	// directory in lower case, one of another name, and a file.
	for _, d := range []string{"00f11000012c", "notes", ".partial"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "00F11000012D"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if got := page(""); !slices.Equal(got.TraceReferences, refs) || got.Next != "" {
		t.Errorf("the list is %+v, want %v and no next page", got, refs)
	}
	first := page("?limit=2")
	if !slices.Equal(first.TraceReferences, refs[:2]) || first.Next != refs[1] {
		t.Fatalf("the first page of 2 is %+v, want %v and next %s", first, refs[:2], refs[1])
	}
	if got := page("?limit=2&after=" + first.Next); !slices.Equal(got.TraceReferences, refs[2:]) || got.Next != "" {
		t.Errorf("the second page of 2 is %+v, want %v and no next page", got, refs[2:])
	}
	// A page of exactly its limit names the next, which is empty.
	if got := page("?limit=1&after=" + refs[1]); got.Next != refs[2] {
		t.Errorf("the last page of 1 is %+v, want next %s", got, refs[2])
	}
	if got := page("?after=" + refs[2]); len(got.TraceReferences) != 0 || got.Next != "" {
		t.Errorf("the page after the last is %+v, want an empty list", got)
	}
	for _, query := range []string{"?limit=0", "?limit=1001", "?after=00f11000012a", "?limit=1&limit=2", "?from=00F11000012A"} {
		if a := send(n.http, http.MethodGet, TraceSessionsPath+query); a.status != http.StatusBadRequest {
			t.Errorf("GET %s = %d %s, want 400", query, a.status, a.body)
		}
	}
}

// TestAFileIsReadUnderItsOwnTraceReference: the path of a file names
// the Trace Reference that its name carries, and no other.
func TestAFileIsReadUnderItsOwnTraceReference(t *testing.T) {
	n := newNode(t, t.TempDir())
	r := newRecording(1, register)
	if err := upload(n.ftp, r.name(), r.file(t)); err != nil {
		t.Fatal(err)
	}
	if a := send(n.http, http.MethodGet, TraceSessionFilePath("00F11000012B", r.name())); a.status != http.StatusNotFound {
		t.Errorf("GET under another Trace Reference = %d, want 404", a.status)
	}
	if a := send(n.http, http.MethodGet, MessagesPath(tracedHex, "A"+r.name())); a.status != http.StatusBadRequest {
		t.Errorf("GET the messages of a name that is none = %d, want 400", a.status)
	}
	long := tracefile.Name{Start: recorded, SenderType: "PCSCF", SenderName: strings.Repeat("p", 300),
		TraceReference: traced, TraceRecordingSessionReference: 1}.String()
	if a := send(n.http, http.MethodGet, TraceSessionFilePath(tracedHex, long)); a.status != http.StatusBadRequest {
		t.Errorf("GET a name longer than a file name may be = %d %s, want 400", a.status, a.body)
	}
}

// TestTheMessagesOfABinaryBody: JSON text is UTF-8, so an octet of a
// message that is not UTF-8 reads as U+FFFD among the messages, while
// the file keeps it.
func TestTheMessagesOfABinaryBody(t *testing.T) {
	n := newNode(t, t.TempDir())
	body := []byte{0x01, 0xFF, 0x41}
	message := "MESSAGE sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org SIP/2.0\r\n" +
		"Via: SIP/2.0/UDP 192.0.2.10:5060;branch=z9hG4bK-m1\r\n" +
		"Call-ID: trace-message-1\r\n" +
		"CSeq: 1 MESSAGE\r\n" +
		"Content-Type: application/vnd.3gpp.sms\r\n" +
		"Content-Length: 3\r\n\r\n" + string(body)
	r := newRecording(1, message)
	file := r.file(t)
	if err := upload(n.ftp, r.name(), file); err != nil {
		t.Fatal(err)
	}

	got := decode[MessageList](t, send(n.http, http.MethodGet, MessagesPath(tracedHex, r.name()))).Messages
	if len(got) != 1 || !strings.HasSuffix(got[0].SIP, "\r\n\r\n\x01�A") {
		t.Errorf("the messages are %+q, want the body with U+FFFD for the octet 0xFF", got)
	}
	if a := send(n.http, http.MethodGet, TraceSessionFilePath(tracedHex, r.name())); !bytes.Equal(a.body, file) {
		t.Errorf("the file is %q, want every octet as it was sent", a.body)
	}
}

// TestATimeThatTheAPICannotGive: the API gives the time of a file in
// UTC, in RFC 3339, whose year has four digits. A name whose time in
// UTC is outside the years 1 to 9999, though not as the name writes it,
// ends in 551, and the list of the Trace Reference reads as before.
func TestATimeThatTheAPICannotGive(t *testing.T) {
	n := newNode(t, t.TempDir())
	kept := newRecording(1, register)
	if err := upload(n.ftp, kept.name(), kept.file(t)); err != nil {
		t.Fatal(err)
	}
	for _, start := range []time.Time{
		time.Date(9999, 12, 31, 23, 59, 59, 0, time.FixedZone("", -5*60*60)),
		time.Date(1, 1, 1, 0, 30, 0, 0, time.FixedZone("", 60*60)),
	} {
		r := newRecording(2, register)
		r.start = start
		name := tracefile.Name{Start: start, SenderType: r.senderType, SenderName: "pcscf-1",
			TraceReference: r.ref, TraceRecordingSessionReference: r.session}.String()
		// The file itself is one of the year 2026, which Encode writes.
		if got := refused(t, upload(n.ftp, name, newRecording(2, register).file(t))); got.Code != 551 || !strings.Contains(got.Text, "1 to 9999") {
			t.Errorf("STOR %s = %v, want 551 naming the years", name, got)
		}
	}
	a := send(n.http, http.MethodGet, TraceSessionFilesPath(tracedHex))
	if list := decode[FileList](t, a); a.status != http.StatusOK || len(list.Files) != 1 || list.Files[0].FileName != kept.name() {
		t.Errorf("the list is %d %s, want the one file of the year 2026", a.status, a.body)
	}
}

// TestAnAnswerThatCannotBeWrittenAsJSON: a body that encoding/json
// cannot write, such as a time past the year 9999, is answered 500 with
// an ErrorBody, and not with the status of the operation and no body.
func TestAnAnswerThatCannotBeWrittenAsJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	writeJSON(rec, http.StatusOK, FileList{Files: []StoredFile{{Start: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}}})
	a := answer{rec.Code, rec.Header(), rec.Body.Bytes()}
	if a.status != http.StatusInternalServerError || a.header.Get("Content-Type") != "application/json" {
		t.Errorf("the answer is %d %s, want 500 and JSON", a.status, a.header.Get("Content-Type"))
	}
	if body := decode[maintenance.ErrorBody](t, a); body.Error == "" {
		t.Errorf("the ErrorBody %s says nothing", a.body)
	}
}

// TestAFileAboveTheBound ends in 552, and nothing is stored.
func TestAFileAboveTheBound(t *testing.T) {
	dir := t.TempDir()
	n := newNode(t, dir)
	r := newRecording(1, register)
	big := append(r.file(t), bytes.Repeat([]byte(" "), MaxFileSize)...)
	if got := refused(t, upload(n.ftp, r.name(), big)); got.Code != 552 {
		t.Errorf("STOR of %d octets = %v, want 552", len(big), got)
	}
	if got := entries(t, dir); len(got) != 0 {
		t.Errorf("the directory holds %v, want nothing", got)
	}
}

// TestTwoInstancesShareOneDirectory: two instances of the TCE on one
// directory take the same name at once from many senders, each in a
// session of its own, half of them with one file and half with another.
// The first file to arrive is stored, whole, and kept; every sender of
// the same octets is told 226 and every sender of the others 552. What
// one instance stored the other serves.
func TestTwoInstancesShareOneDirectory(t *testing.T) {
	dir := t.TempDir()
	nodes := []node{newNode(t, dir), newNode(t, dir)}
	r := newRecording(0x1F, register, unauthorized)
	name := r.name()
	files := [][]byte{r.file(t), newRecording(0x1F, register).file(t)}

	const senders = 32
	results := make([]error, senders)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range senders {
		wg.Go(func() {
			<-start
			results[i] = upload(nodes[i%2].ftp, name, files[i/2%2])
		})
	}
	close(start)
	wait(t, &wg, 30*time.Second, "the uploads of the senders")

	stored, err := os.ReadFile(filepath.Join(dir, tracedHex, name))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored, files[0]) && !bytes.Equal(stored, files[1]) {
		t.Fatalf("the stored file is neither of the two files: %q", stored)
	}
	for i, err := range results {
		same := bytes.Equal(files[i/2%2], stored)
		switch r := refused(t, err); {
		case same && r.Code == 0, !same && r.Code == 552:
		default:
			t.Errorf("sender %d (the stored octets: %v) was answered %v", i, same, r)
		}
	}
	if got := entries(t, filepath.Join(dir, tracedHex)); !slices.Equal(got, []string{name}) {
		t.Errorf("the directory holds %v, want the one file and no temporary file", got)
	}
	for _, n := range nodes {
		if a := send(n.http, http.MethodGet, TraceSessionFilePath(tracedHex, name)); !bytes.Equal(a.body, stored) {
			t.Errorf("an instance serves %d %q, want the stored file", a.status, a.body)
		}
	}
}

// TestAFileThatComesWhileItsTraceReferenceIsDeleted: a delete of a
// Trace Reference and a file of that Trace Reference that arrive at the
// same time on two instances both succeed, in one order or the other:
// the file is then either gone or there whole.
func TestAFileThatComesWhileItsTraceReferenceIsDeleted(t *testing.T) {
	dir := t.TempDir()
	stores, deletes := newNode(t, dir), newNode(t, dir)
	r := newRecording(1, register, unauthorized)
	name, file := r.name(), r.file(t)
	for round := range 200 {
		var stored error
		var del answer
		var wg sync.WaitGroup
		wg.Go(func() { stored = upload(stores.ftp, name, file) })
		wg.Go(func() { del = send(deletes.http, http.MethodDelete, TraceSessionPath(tracedHex)) })
		wait(t, &wg, 10*time.Second, "an upload and a DELETE")
		if stored != nil {
			t.Fatalf("round %d: STOR: %v", round, stored)
		}
		if del.status != http.StatusNoContent {
			t.Fatalf("round %d: DELETE = %d %s", round, del.status, del.body)
		}
		names := entries(t, filepath.Join(dir, tracedHex))
		switch {
		case len(names) == 0:
		case slices.Equal(names, []string{name}):
			if stored, _ := os.ReadFile(filepath.Join(dir, tracedHex, name)); !bytes.Equal(stored, file) {
				t.Fatalf("round %d: the stored file is %q", round, stored)
			}
		default:
			t.Fatalf("round %d: the directory holds %v", round, names)
		}
	}
}

// TestAFileThatComesAfterTheDeleteReadTheDirectory: a file that one
// instance stores after the delete on another instance has read and
// removed the files of the Trace Reference, and before it removes the
// directory, stays, whole, and the delete answers 204. The file stored
// before the delete is gone. A second delete removes the one that came.
func TestAFileThatComesAfterTheDeleteReadTheDirectory(t *testing.T) {
	dir := t.TempDir()
	stores, deletes := newNode(t, dir), newNode(t, dir)
	before, during := newRecording(1, register), newRecording(2, register, unauthorized)
	if err := upload(stores.ftp, before.name(), before.file(t)); err != nil {
		t.Fatal(err)
	}
	var stored error
	deletes.tce.beforeRemovingDirectory = func() {
		deletes.tce.beforeRemovingDirectory = nil
		stored = upload(stores.ftp, during.name(), during.file(t))
	}
	if a := send(deletes.http, http.MethodDelete, TraceSessionPath(tracedHex)); a.status != http.StatusNoContent {
		t.Fatalf("DELETE = %d %s, want 204", a.status, a.body)
	}
	if stored != nil {
		t.Fatalf("STOR during the delete: %v", stored)
	}
	if got := entries(t, filepath.Join(dir, tracedHex)); !slices.Equal(got, []string{during.name()}) {
		t.Errorf("the directory holds %v, want the file that came during the delete alone", got)
	}
	for _, n := range []node{stores, deletes} {
		if a := send(n.http, http.MethodGet, TraceSessionFilePath(tracedHex, during.name())); !bytes.Equal(a.body, during.file(t)) {
			t.Errorf("the file that came during the delete is served %d %q", a.status, a.body)
		}
		if a := send(n.http, http.MethodGet, TraceSessionFilePath(tracedHex, before.name())); a.status != http.StatusNotFound {
			t.Errorf("the file stored before the delete is served %d, want 404", a.status)
		}
		if a := send(n.http, http.MethodGet, TraceSessionsPath); !slices.Equal(decode[TraceReferenceList](t, a).TraceReferences, []string{tracedHex}) {
			t.Errorf("the Trace References are %s, want the one that has a file", a.body)
		}
	}

	if a := send(deletes.http, http.MethodDelete, TraceSessionPath(tracedHex)); a.status != http.StatusNoContent {
		t.Fatalf("the second DELETE = %d %s, want 204", a.status, a.body)
	}
	if _, err := os.Stat(filepath.Join(dir, tracedHex)); !os.IsNotExist(err) {
		t.Errorf("after the second delete the directory stayed: %v", err)
	}
}

// TestAShutDownTCETakesNoFile: there is nothing to drain, so a shut
// down locks the TCE at once. It then ends a STOR with 451, which tells
// the sender to send the file again later, serves the files it holds,
// and once unlocked takes files again.
func TestAShutDownTCETakesNoFile(t *testing.T) {
	n := newNode(t, t.TempDir())
	api, err := maintenance.New(maintenance.Config{Node: "tce", LogLevel: new(slog.LevelVar),
		Functions: []maintenance.Function{n.tce.Function()}, Configuration: func() any { return struct{}{} }})
	if err != nil {
		t.Fatal(err)
	}
	managed := api.ManagedFunction("tce")
	n.tce.Manage(managed)
	kept := newRecording(1, register)
	if err := upload(n.ftp, kept.name(), kept.file(t)); err != nil {
		t.Fatal(err)
	}

	if err := managed.ShutDown(0); err != nil || managed.AdministrativeState() != maintenance.Locked {
		t.Fatalf("a shut down left the TCE %s (%v), want LOCKED at once", managed.AdministrativeState(), err)
	}
	if users, counted := managed.Users(); counted {
		t.Errorf("the TCE counts %d users, want none counted", users)
	}
	later := newRecording(2, register)
	if r := refused(t, upload(n.ftp, later.name(), later.file(t))); r.Code != 451 || !strings.Contains(r.Text, "LOCKED") {
		t.Errorf("STOR to a locked TCE = %v, want 451 saying that it is LOCKED", r)
	}
	if a := send(n.http, http.MethodGet, TraceSessionFilePath(tracedHex, kept.name())); a.status != http.StatusOK {
		t.Errorf("GET from a locked TCE = %d, want 200", a.status)
	}
	managed.Unlock()
	if err := upload(n.ftp, later.name(), later.file(t)); err != nil {
		t.Errorf("STOR to an unlocked TCE: %v", err)
	}
}

// TestAStorageFailureNamesNoPath: when the directory of the TCE fails,
// here because a file has taken its place, a STOR ends in 451, which
// tells the sender to try again later, and each request of the API in
// 500. No reply names where the directory is: that is for the log of
// the node, not for whoever sends or reads a file.
func TestAStorageFailureNamesNoPath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tce")
	n := newNode(t, dir)
	r := newRecording(1, register)
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := refused(t, upload(n.ftp, r.name(), r.file(t))); got.Code != 451 || strings.Contains(got.Text, dir) {
		t.Errorf("STOR = %v, want 451 without the path %s", got, dir)
	}
	for _, req := range []struct{ method, path string }{
		{http.MethodGet, TraceSessionFilesPath(tracedHex)},
		{http.MethodGet, TraceSessionFilePath(tracedHex, r.name())},
		{http.MethodGet, MessagesPath(tracedHex, r.name())},
		{http.MethodDelete, TraceSessionPath(tracedHex)},
	} {
		a := send(n.http, req.method, req.path)
		if a.status != http.StatusInternalServerError || bytes.Contains(a.body, []byte(dir)) {
			t.Errorf("%s %s = %d %s, want 500 without the path %s", req.method, req.path, a.status, a.body, dir)
		}
	}
}

// TestANewTCEMakesItsDirectory: the directory is made when the TCE
// starts, so that one that cannot be made stops the start.
func TestANewTCEMakesItsDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tce")
	if _, err := New(dir, quiet()); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Errorf("the directory: %v", err)
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(filepath.Join(file, "tce"), quiet()); err == nil {
		t.Error("a TCE under a file started")
	}
	// The start leaves the directory as it found it.
	if _, err := New(dir, quiet()); err != nil {
		t.Fatal(err)
	}
	if got := entries(t, dir); len(got) != 0 {
		t.Errorf("after the start the directory holds %v, want nothing", got)
	}
}

// TestANewTCEStopsOnADirectoryThatTakesNoFile: the TCE stores a file by
// creating it and linking it to its name. An existing directory that
// takes no file stops the start, with an error that says so, rather
// than the first trace file.
func TestANewTCEStopsOnADirectoryThatTakesNoFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	if f, err := os.CreateTemp(dir, ".probe-"); err == nil {
		f.Close()
		os.Remove(f.Name())
		t.Skip("this process writes to a directory of mode 0500, as root does")
	}
	_, err := New(dir, quiet())
	if err == nil || !strings.Contains(err.Error(), "takes no file") {
		t.Errorf("New on a directory of mode 0500 = %v, want an error that it takes no file", err)
	}
}

// wait waits for wg, and fails t when it takes longer than d.
func wait(t *testing.T, wg *sync.WaitGroup, d time.Duration, what string) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("%s did not finish within %s", what, d)
	}
}
