package tce

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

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
	return recording{ref: traced, session: session, senderType: "P-CSCF", start: recorded, messages: messages}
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
			Target:    tracefile.Endpoint{Address: "192.0.2.20:5060", Type: "P-CSCF"},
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

// newTCE makes a TCE on dir and its handler, with every exchange
// checked against openapi.yaml.
func newTCE(t *testing.T, dir string) (*TCE, http.Handler) {
	t.Helper()
	tce, err := New(dir, quiet())
	if err != nil {
		t.Fatal(err)
	}
	return tce, openapitest.Load(t, "openapi.yaml").Handler(t, tce.Handler())
}

type answer struct {
	status int
	header http.Header
	body   []byte
}

func send(h http.Handler, method, path string, body []byte) answer {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/xml")
	}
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
// element puts is in the directory of its Trace Reference under its
// own name, octet for octet, and the TCE serves it back, lists it and
// turns its messages back into SIP text.
func TestATraceFileIsKeptUnderItsTraceReference(t *testing.T) {
	dir := t.TempDir()
	_, h := newTCE(t, dir)
	rec := newRecording(0x1F, register, unauthorized)
	name, file := rec.name(), rec.file(t)

	put := send(h, http.MethodPut, FilePath(name), file)
	if put.status != http.StatusCreated {
		t.Fatalf("PUT = %d %s, want 201", put.status, put.body)
	}
	if got, want := put.header.Get("Location"), "/tce/v1/trace-sessions/00F11000012A/files/"+name; got != want {
		t.Errorf("Location = %q, want %q", got, want)
	}
	stored, err := os.ReadFile(filepath.Join(dir, tracedHex, name))
	if err != nil || !bytes.Equal(stored, file) {
		t.Fatalf("the stored file is %q (%v), want the octets that were put", stored, err)
	}
	if got := entries(t, filepath.Join(dir, tracedHex)); !slices.Equal(got, []string{name}) {
		t.Errorf("the directory holds %v, want the file alone", got)
	}

	want := StoredFile{
		FileName: name, Start: recorded.UTC(), SenderType: "P-CSCF", SenderName: "pcscf-1",
		TraceReference: tracedHex, TraceRecordingSessionReference: "1F", Size: int64(len(file)),
	}
	if got := decode[StoredFile](t, put); got != want {
		t.Errorf("PUT answered %+v, want %+v", got, want)
	}
	list := decode[FileList](t, send(h, http.MethodGet, TraceSessionFilesPath(tracedHex), nil))
	if !slices.Equal(list.Files, []StoredFile{want}) {
		t.Errorf("the list is %+v, want %+v", list.Files, want)
	}

	get := send(h, http.MethodGet, put.header.Get("Location"), nil)
	if get.status != http.StatusOK || get.header.Get("Content-Type") != "application/xml" || !bytes.Equal(get.body, file) {
		t.Errorf("GET = %d %s %q, want 200 and the file as it was put", get.status, get.header.Get("Content-Type"), get.body)
	}

	messages := decode[MessageList](t, send(h, http.MethodGet, MessagesPath(tracedHex, name), nil))
	wantMessages := []Message{
		{Interface: "Gm", Name: "REGISTER", Time: recorded.Add(250 * time.Millisecond).UTC(),
			Initiator: Endpoint{Address: "192.0.2.10:5060", Type: "UE"}, Target: Endpoint{Address: "192.0.2.20:5060", Type: "P-CSCF"}, SIP: register},
		{Interface: "Gm", Name: "401 Unauthorized", Time: recorded.Add(500 * time.Millisecond).UTC(),
			Initiator: Endpoint{Address: "192.0.2.10:5060", Type: "UE"}, Target: Endpoint{Address: "192.0.2.20:5060", Type: "P-CSCF"}, SIP: unauthorized},
	}
	if !slices.Equal(messages.Messages, wantMessages) {
		t.Errorf("the messages are\n%+v\nwant\n%+v", messages.Messages, wantMessages)
	}
}

// TestAFileOfAKnownNameIsKeptAsItWas: the same octets again are the
// file that its sender sent once more, and other octets under the same
// name are refused, and the file of that name stays as it was.
func TestAFileOfAKnownNameIsKeptAsItWas(t *testing.T) {
	dir := t.TempDir()
	_, h := newTCE(t, dir)
	first := newRecording(7, register, unauthorized)
	name, file := first.name(), first.file(t)
	if a := send(h, http.MethodPut, FilePath(name), file); a.status != http.StatusCreated {
		t.Fatalf("the first PUT = %d %s, want 201", a.status, a.body)
	}

	again := send(h, http.MethodPut, FilePath(name), file)
	if again.status != http.StatusOK || again.header.Get("Location") != "" {
		t.Errorf("the same file again = %d, Location %q, want 200 without Location", again.status, again.header.Get("Location"))
	}
	if got := decode[StoredFile](t, again); got.FileName != name || got.Size != int64(len(file)) {
		t.Errorf("the same file again answered %+v", got)
	}

	shorter := newRecording(7, register).file(t)
	conflict := send(h, http.MethodPut, FilePath(name), shorter)
	if conflict.status != http.StatusConflict || !strings.Contains(decode[maintenance.ErrorBody](t, conflict).Error, name) {
		t.Errorf("other octets under the name = %d %s, want 409 naming the file", conflict.status, conflict.body)
	}
	if stored, _ := os.ReadFile(filepath.Join(dir, tracedHex, name)); !bytes.Equal(stored, file) {
		t.Errorf("after the 409 the stored file is %q, want the first one", stored)
	}
	if got := entries(t, filepath.Join(dir, tracedHex)); !slices.Equal(got, []string{name}) {
		t.Errorf("the directory holds %v, want the first file alone", got)
	}
}

// TestFilesThatTheTCETurnsDown: a file that breaks the schema, whose
// name is not that of a trace file of type A or holds a path
// separator, or whose name says another thing than the file, is
// refused with 400, and nothing is stored.
func TestFilesThatTheTCETurnsDown(t *testing.T) {
	good := newRecording(0x1F, register)
	otherRef := good
	otherRef.ref = otherTrace
	otherSession := good
	otherSession.session = 0x20
	otherSender := good
	otherSender.senderType = "S-CSCF"
	for _, tt := range []struct {
		name, path string
		body       func(t *testing.T) []byte
		want       string
	}{
		{"a file that is not XML", FilePath(good.name()),
			func(*testing.T) []byte { return []byte("REGISTER sip:ims SIP/2.0\r\n\r\n") }, "tracefile"},
		{"a file that breaks the schema", FilePath(good.name()),
			func(t *testing.T) []byte {
				return bytes.Replace(good.file(t), []byte(`traceRecSessionRef="001F"`), []byte(`traceRecSessionRef="1F"`), 1)
			}, "traceRecSessionRef"},
		{"a name with a slash", FilePath("x%2F" + good.name()), good.file, "path separator"},
		{"a name with a backslash", FilePath("x%5C" + good.name()), good.file, "path separator"},
		{"a name of type B, several Trace Recording Sessions", FilePath("B" + strings.TrimPrefix(good.name(), "A")), good.file, "type A"},
		{"a name of another Trace Reference", FilePath(otherRef.name()), good.file, "Trace Reference 00F11000012B"},
		{"a name of another Trace Recording Session", FilePath(otherSession.name()), good.file, "Trace Recording Session Reference 20"},
		{"a name of another sender type", FilePath(otherSender.name()), good.file, "sender type S-CSCF"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			_, h := newTCE(t, dir)
			body := tt.body(t)
			a := send(h, http.MethodPut, tt.path, body)
			if a.status != http.StatusBadRequest {
				t.Fatalf("PUT = %d %s, want 400", a.status, a.body)
			}
			if msg := decode[maintenance.ErrorBody](t, a).Error; !strings.Contains(msg, tt.want) {
				t.Errorf("the error %q does not say %q", msg, tt.want)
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
	_, h := newTCE(t, t.TempDir())
	empty := newRecording(0x1F)
	if a := send(h, http.MethodPut, FilePath(empty.name()), empty.file(t)); a.status != http.StatusCreated {
		t.Errorf("PUT of a file of no message = %d %s, want 201", a.status, a.body)
	}
}

// TestTheFilesOfATraceReference: the list holds the files of one Trace
// Reference, the earliest first, a Trace Reference with no file has an
// empty list, and a delete removes the files of its Trace Reference and
// no other, as often as it is sent.
func TestTheFilesOfATraceReference(t *testing.T) {
	dir := t.TempDir()
	_, h := newTCE(t, dir)
	later := newRecording(2, register)
	later.start = recorded.Add(time.Minute)
	earlier := newRecording(1, register)
	elsewhere := newRecording(1, register)
	elsewhere.ref = otherTrace
	for _, r := range []recording{later, earlier, elsewhere} {
		if a := send(h, http.MethodPut, FilePath(r.name()), r.file(t)); a.status != http.StatusCreated {
			t.Fatalf("PUT %s = %d %s", r.name(), a.status, a.body)
		}
	}
	// A temporary file that a stopped instance left behind is no file of
	// the list.
	if err := os.WriteFile(filepath.Join(dir, tracedHex, ".incoming-1"), []byte("<?xml"), 0o600); err != nil {
		t.Fatal(err)
	}

	names := func(ref string) []string {
		t.Helper()
		a := send(h, http.MethodGet, TraceSessionFilesPath(ref), nil)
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
	if a := send(h, http.MethodGet, TraceSessionFilesPath("00f11000012a"), nil); a.status != http.StatusBadRequest {
		t.Errorf("a Trace Reference in lower case = %d, want 400", a.status)
	}

	for range 2 {
		if a := send(h, http.MethodDelete, TraceSessionPath(tracedHex), nil); a.status != http.StatusNoContent {
			t.Fatalf("DELETE = %d %s, want 204", a.status, a.body)
		}
	}
	if got := names(tracedHex); len(got) != 0 {
		t.Errorf("after the delete the list is %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, tracedHex)); !os.IsNotExist(err) {
		t.Errorf("the directory of the Trace Reference stayed: %v", err)
	}
	if a := send(h, http.MethodGet, TraceSessionFilePath(tracedHex, earlier.name()), nil); a.status != http.StatusNotFound {
		t.Errorf("GET a deleted file = %d, want 404", a.status)
	}
	if got := names("00F11000012B"); !slices.Equal(got, []string{elsewhere.name()}) {
		t.Errorf("the other Trace Reference lists %v, want its file", got)
	}
}

// TestAFileIsReadUnderItsOwnTraceReference: the path of a file names
// the Trace Reference that its name carries, and no other.
func TestAFileIsReadUnderItsOwnTraceReference(t *testing.T) {
	_, h := newTCE(t, t.TempDir())
	r := newRecording(1, register)
	send(h, http.MethodPut, FilePath(r.name()), r.file(t))
	if a := send(h, http.MethodGet, TraceSessionFilePath("00F11000012B", r.name()), nil); a.status != http.StatusNotFound {
		t.Errorf("GET under another Trace Reference = %d, want 404", a.status)
	}
	if a := send(h, http.MethodGet, MessagesPath(tracedHex, "A"+r.name()), nil); a.status != http.StatusBadRequest {
		t.Errorf("GET the messages of a name that is none = %d, want 400", a.status)
	}
}

// TestTheMessagesOfABinaryBody: JSON text is UTF-8, so an octet of a
// message that is not UTF-8 reads as U+FFFD among the messages, while
// the file keeps it.
func TestTheMessagesOfABinaryBody(t *testing.T) {
	_, h := newTCE(t, t.TempDir())
	body := []byte{0x01, 0xFF, 0x41}
	message := "MESSAGE sip:+12025550102@ims.mnc001.mcc001.3gppnetwork.org SIP/2.0\r\n" +
		"Via: SIP/2.0/UDP 192.0.2.10:5060;branch=z9hG4bK-m1\r\n" +
		"Call-ID: trace-message-1\r\n" +
		"CSeq: 1 MESSAGE\r\n" +
		"Content-Type: application/vnd.3gpp.sms\r\n" +
		"Content-Length: 3\r\n\r\n" + string(body)
	r := newRecording(1, message)
	file := r.file(t)
	send(h, http.MethodPut, FilePath(r.name()), file)

	got := decode[MessageList](t, send(h, http.MethodGet, MessagesPath(tracedHex, r.name()), nil)).Messages
	if len(got) != 1 || !strings.HasSuffix(got[0].SIP, "\r\n\r\n\x01�A") {
		t.Errorf("the messages are %+q, want the body with U+FFFD for the octet 0xFF", got)
	}
	if a := send(h, http.MethodGet, TraceSessionFilePath(tracedHex, r.name()), nil); !bytes.Equal(a.body, file) {
		t.Errorf("the file is %q, want every octet as it was put", a.body)
	}
}

// TestAFileAboveTheBound is refused with 413, and nothing is stored.
func TestAFileAboveTheBound(t *testing.T) {
	dir := t.TempDir()
	_, h := newTCE(t, dir)
	r := newRecording(1, register)
	big := append(r.file(t), bytes.Repeat([]byte(" "), MaxFileSize)...)
	if a := send(h, http.MethodPut, FilePath(r.name()), big); a.status != http.StatusRequestEntityTooLarge {
		t.Errorf("PUT of %d octets = %d %s, want 413", len(big), a.status, a.body)
	}
	if got := entries(t, dir); len(got) != 0 {
		t.Errorf("the directory holds %v, want nothing", got)
	}
}

// TestTwoInstancesShareOneDirectory: two instances of the TCE on one
// directory take the same name at once from many senders, half of them
// with one file and half with another. The first file to arrive is
// stored, whole, and kept; every sender of the same octets is told 200
// and every sender of the others 409. What one instance stored the
// other lists and serves.
func TestTwoInstancesShareOneDirectory(t *testing.T) {
	dir := t.TempDir()
	_, first := newTCE(t, dir)
	_, second := newTCE(t, dir)
	r := newRecording(0x1F, register, unauthorized)
	name := r.name()
	files := [][]byte{r.file(t), newRecording(0x1F, register).file(t)}

	const senders = 32
	answers := make([]answer, senders)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range senders {
		h := []http.Handler{first, second}[i%2]
		wg.Go(func() {
			<-start
			answers[i] = send(h, http.MethodPut, FilePath(name), files[i/2%2])
		})
	}
	close(start)
	wait(t, &wg, 10*time.Second, "the PUTs of the senders")

	stored, err := os.ReadFile(filepath.Join(dir, tracedHex, name))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored, files[0]) && !bytes.Equal(stored, files[1]) {
		t.Fatalf("the stored file is neither of the two files: %q", stored)
	}
	created := 0
	for i, a := range answers {
		same := bytes.Equal(files[i/2%2], stored)
		switch {
		case a.status == http.StatusCreated && same:
			created++
		case a.status == http.StatusOK && same, a.status == http.StatusConflict && !same:
		default:
			t.Errorf("sender %d (the stored octets: %v) was answered %d %s", i, same, a.status, a.body)
		}
	}
	if created != 1 {
		t.Errorf("%d senders were answered 201, want 1", created)
	}
	if got := entries(t, filepath.Join(dir, tracedHex)); !slices.Equal(got, []string{name}) {
		t.Errorf("the directory holds %v, want the one file and no temporary file", got)
	}
	for _, h := range []http.Handler{first, second} {
		if a := send(h, http.MethodGet, TraceSessionFilePath(tracedHex, name), nil); !bytes.Equal(a.body, stored) {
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
	_, puts := newTCE(t, dir)
	_, deletes := newTCE(t, dir)
	r := newRecording(1, register, unauthorized)
	name, file := r.name(), r.file(t)
	for round := range 200 {
		var put, del answer
		var wg sync.WaitGroup
		wg.Go(func() { put = send(puts, http.MethodPut, FilePath(name), file) })
		wg.Go(func() { del = send(deletes, http.MethodDelete, TraceSessionPath(tracedHex), nil) })
		wait(t, &wg, 10*time.Second, "a PUT and a DELETE")
		if put.status != http.StatusCreated && put.status != http.StatusOK {
			t.Fatalf("round %d: PUT = %d %s", round, put.status, put.body)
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

// TestAShutDownTCETakesNoFile: there is nothing to drain, so a shut
// down locks the TCE at once. It then refuses a file with 503 and
// serves the files it holds, and once unlocked takes files again.
func TestAShutDownTCETakesNoFile(t *testing.T) {
	tce, h := newTCE(t, t.TempDir())
	api, err := maintenance.New(maintenance.Config{Node: "tce", LogLevel: new(slog.LevelVar),
		Functions: []maintenance.Function{tce.Function()}, Configuration: func() any { return struct{}{} }})
	if err != nil {
		t.Fatal(err)
	}
	managed := api.ManagedFunction("tce")
	tce.Manage(managed)
	kept := newRecording(1, register)
	send(h, http.MethodPut, FilePath(kept.name()), kept.file(t))

	if err := managed.ShutDown(0); err != nil || managed.AdministrativeState() != maintenance.Locked {
		t.Fatalf("a shut down left the TCE %s (%v), want LOCKED at once", managed.AdministrativeState(), err)
	}
	if users, counted := managed.Users(); counted {
		t.Errorf("the TCE counts %d users, want none counted", users)
	}
	refused := newRecording(2, register)
	if a := send(h, http.MethodPut, FilePath(refused.name()), refused.file(t)); a.status != http.StatusServiceUnavailable || a.header.Get("Retry-After") != "" {
		t.Errorf("PUT to a locked TCE = %d, Retry-After %q, want 503 without it", a.status, a.header.Get("Retry-After"))
	}
	if a := send(h, http.MethodGet, TraceSessionFilePath(tracedHex, kept.name()), nil); a.status != http.StatusOK {
		t.Errorf("GET from a locked TCE = %d, want 200", a.status)
	}
	managed.Unlock()
	if a := send(h, http.MethodPut, FilePath(refused.name()), refused.file(t)); a.status != http.StatusCreated {
		t.Errorf("PUT to an unlocked TCE = %d %s, want 201", a.status, a.body)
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
