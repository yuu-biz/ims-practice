package lab

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/ftp"
	"github.com/yuu-biz/ims-practice/internal/hep"
	"github.com/yuu-biz/ims-practice/internal/tce"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// collector is a TCE, with its FTP server, to which a test sends the
// trace files as a node does, and its HTTP API, which the Lab reads. It
// counts the requests of the Lab.
type collector struct {
	t   *testing.T
	ftp string
	url string
	// dir is the directory that the TCE keeps its files in.
	dir string

	mu    sync.Mutex
	paths []string
	// answer, when set, answers a request in place of the TCE when it
	// reports that it did.
	answer func(http.ResponseWriter, *http.Request) bool
}

func newCollector(t *testing.T) *collector {
	t.Helper()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	dir := t.TempDir()
	held, err := tce.New(dir, quiet)
	if err != nil {
		t.Fatal(err)
	}
	server := held.FTPServer("trace", "test-password-trace", ftp.PortRange{})
	server.Log = quiet
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go server.Serve(l)
	t.Cleanup(func() { server.Close() })
	c := &collector{t: t, ftp: l.Addr().String(), dir: dir}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		c.paths = append(c.paths, r.URL.EscapedPath())
		answer := c.answer
		c.mu.Unlock()
		if answer != nil && answer(w, r) {
			return
		}
		held.Handler().ServeHTTP(w, r)
	}))
	t.Cleanup(api.Close)
	c.url = api.URL
	return c
}

func (c *collector) requests() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.paths)
}

// traceFile is one Trace Recording Session of a node, as it sends it.
type traceFile struct {
	ne       trace.NEType
	ref      tracefile.TraceReference
	session  uint16
	start    time.Time
	messages []tracefile.Message
}

func (f traceFile) name() string {
	return tracefile.Name{Start: f.start, SenderType: f.ne.ElementType, SenderName: f.ne.Role,
		TraceReference: f.ref, TraceRecordingSessionReference: f.session}.String()
}

// send stores f in the TCE over FTP.
func (c *collector) send(f traceFile) string {
	c.t.Helper()
	for i, m := range f.messages {
		f.messages[i].Time = m.Time.Add(f.start.Sub(start))
	}
	body, err := tracefile.Encode(tracefile.File{SenderType: f.ne.ElementType, BeginTime: f.start,
		Session: tracefile.TraceRecordingSession{Reference: f.session, Start: f.start, TraceReference: f.ref, Messages: f.messages}})
	if err != nil {
		c.t.Fatal(err)
	}
	client, err := ftp.Dial(c.ftp, 10*time.Second)
	if err != nil {
		c.t.Fatal(err)
	}
	defer client.Quit()
	if err := client.Login("trace", "test-password-trace"); err != nil {
		c.t.Fatal(err)
	}
	if err := client.Store(f.name(), body); err != nil {
		c.t.Fatalf("STOR %s: %v", f.name(), err)
	}
	return f.name()
}

// recorded is the message that ne records of text going from one node
// to the other on in: the node writes its own type beside its own end.
// Its time is that of the start of the harness, which send moves to the
// start of its file.
func recorded(ne trace.NEType, in trace.Interface, from, to node, text string) tracefile.Message {
	m := tracefile.Message{Interface: string(in), Time: start, Raw: []byte(text),
		Initiator: tracefile.Endpoint{Address: from.addr.String()}, Target: tracefile.Endpoint{Address: to.addr.String()}}
	if from.name == ne.Role {
		m.Initiator.Type = ne.ElementType
	} else {
		m.Target.Type = ne.ElementType
	}
	return m
}

var (
	traced      = tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 0x61, 0x7A}}
	tracedOther = tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 0x61, 0x7B}}
)

// overlay reads /api/trace-overlay for the Call-IDs.
func (h *harness) overlay(callIDs ...string) TraceOverlay {
	h.t.Helper()
	q := url.Values{"call_id": callIDs}
	var o TraceOverlay
	h.get("/api/trace-overlay?"+q.Encode(), &o)
	return o
}

// status is the status and the body of GET path.
func (h *harness) status(path string) (int, string) {
	h.t.Helper()
	resp, err := http.Get(h.server.URL + path)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// copiesOf are the copies of the Call-IDs as /api/messages gives them.
func (h *harness) copiesOf(callIDs ...string) []Message {
	h.t.Helper()
	var messages []Message
	h.get("/api/messages?"+url.Values{"call_id": callIDs}.Encode(), &messages)
	return messages
}

// copyAt finds the copy that node made of the message whose summary
// starts with summary, going from one node to the other.
func copyAt(t *testing.T, copies []Message, captor, from, to node, summary string) Message {
	t.Helper()
	for _, m := range copies {
		if m.Node == captor.name && m.Src == from.addr.String() && m.Dst == to.addr.String() && strings.HasPrefix(m.Summary, summary) {
			return m
		}
	}
	t.Fatalf("no copy of %s by %s from %s to %s in %v", summary, captor.name, from.addr, to.addr, copies)
	return Message{}
}

func inOverlay(t *testing.T, o TraceOverlay, id uint64) CopyInTrace {
	t.Helper()
	for _, c := range o.Copies {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("copy %d is not in the overlay %+v", id, o.Copies)
	return CopyInTrace{}
}

// A call of a traced user through the P-CSCF and the S-CSCF, which an
// application server takes over ISC, and for which the S-CSCF asks the
// HSS over Cx and the P-CSCF the PCRF over Rx. The P-CSCF records Gm and
// Mw, the S-CSCF Mw: the overlay marks each copy that a file holds with
// its interface and file, and reads every other as not recorded, with
// the reason where the copy shows it.
func TestTheOverlayMarksTheCopiesThatATraceFileHolds(t *testing.T) {
	c := newCollector(t)
	h := newHarness(t, Config{TCE: c.url})
	const callID = "call-traced@172.28.0.100"
	inv := invite(callID)
	ringing := response(callID, 180, "Ringing", 1, "INVITE", "callee1")
	h.hop(ue1, pcscf, inv)
	h.rx(265, "pcscf;rx", framedIPAVP("172.28.0.100"))
	h.hop(pcscf, scscf, inv)
	h.cx(scscf, lirCode, "scscf;lir", publicIdentityAVP(callee))
	h.hop(scscf, mmtel, inv)
	h.hop(mmtel, scscf, inv)
	h.hop(scscf, icscf, inv)
	h.hop(icscf, scscf, ringing)
	h.hop(scscf, pcscf, ringing)
	h.hop(pcscf, ue1, ringing)
	// Another call at the same time, which no file holds.
	h.hop(ue2, pcscf, invite("call-other@172.28.0.101"))

	// What the S-CSCF records is on Mw; nothing between it and the AS,
	// which is ISC. The P-CSCF file holds a message that no copy is.
	lost := response(callID, 183, "Session Progress", 1, "INVITE", "callee1")
	pcscfFile := c.send(traceFile{ne: trace.PCSCF, ref: traced, start: start, messages: []tracefile.Message{
		recorded(trace.PCSCF, trace.Gm, ue1, pcscf, inv),
		recorded(trace.PCSCF, trace.Mw, pcscf, scscf, inv),
		recorded(trace.PCSCF, trace.Mw, scscf, pcscf, lost),
		recorded(trace.PCSCF, trace.Mw, scscf, pcscf, ringing),
		recorded(trace.PCSCF, trace.Gm, pcscf, ue1, ringing),
	}})
	scscfFile := c.send(traceFile{ne: trace.SCSCF, ref: traced, start: start, messages: []tracefile.Message{
		recorded(trace.SCSCF, trace.Mw, pcscf, scscf, inv),
		recorded(trace.SCSCF, trace.Mw, scscf, icscf, inv),
		recorded(trace.SCSCF, trace.Mw, icscf, scscf, ringing),
		recorded(trace.SCSCF, trace.Mw, scscf, pcscf, ringing),
	}})
	// A file of another Call-ID of the same time, and a file of this
	// call that starts an hour later, which cannot hold these copies
	// and is not read.
	c.send(traceFile{ne: trace.PCSCF, ref: traced, session: 1, start: start, messages: []tracefile.Message{
		recorded(trace.PCSCF, trace.Gm, ue1, pcscf, userRequest("REGISTER", "sip:"+domain, "register-1")),
	}})
	late := c.send(traceFile{ne: trace.PCSCF, ref: traced, session: 2, start: start.Add(time.Hour), messages: []tracefile.Message{
		recorded(trace.PCSCF, trace.Gm, ue1, pcscf, inv),
	}})

	o := h.overlay(callID)
	if o.Incomplete != "" {
		t.Errorf("the overlay is incomplete: %s", o.Incomplete)
	}
	var files []string
	for _, f := range o.Files {
		files = append(files, f.FileName)
	}
	if want := []string{pcscfFile, scscfFile}; !slices.Equal(slices.Sorted(slices.Values(files)), slices.Sorted(slices.Values(want))) {
		t.Errorf("the files are %v, want %v", files, want)
	}
	for _, f := range o.Files {
		if f.TraceReference != traced.String() || f.TraceRecordingSessionReference != "0" || (f.SenderType != "PCSCF" && f.SenderType != "SCSCF") {
			t.Errorf("the file %+v", f)
		}
	}
	for _, p := range c.requests() {
		if strings.Contains(p, url.PathEscape(late)) {
			t.Errorf("the Lab read the file %s, which starts an hour after the call", late)
		}
	}

	copies := h.copiesOf(callID)
	if len(o.Copies) != len(copies) {
		t.Fatalf("the overlay has %d copies, /api/messages %d", len(o.Copies), len(copies))
	}
	diameter := "TS 32.422 5.5 lists %s for the %s, and no Diameter interface."
	other := "Here only the S-CSCF and the P-CSCF record a trace, and another node made this copy."
	for _, tt := range []struct {
		captor, from, to node
		summary          string
		want             []Recording
		reason           string
	}{
		{ue1, ue1, pcscf, "INVITE", nil, other},
		{pcscf, ue1, pcscf, "INVITE", []Recording{{pcscfFile, 0, "Gm"}}, ""},
		{pcscf, pcscf, scscf, "INVITE", []Recording{{pcscfFile, 1, "Mw"}}, ""},
		{scscf, pcscf, scscf, "INVITE", []Recording{{scscfFile, 0, "Mw"}}, ""},
		{scscf, scscf, mmtel, "INVITE", nil, ""},
		{mmtel, scscf, mmtel, "INVITE", nil, other},
		{scscf, mmtel, scscf, "INVITE", nil, ""},
		{scscf, scscf, icscf, "INVITE", []Recording{{scscfFile, 1, "Mw"}}, ""},
		{icscf, scscf, icscf, "INVITE", nil, other},
		{scscf, icscf, scscf, "180", []Recording{{scscfFile, 2, "Mw"}}, ""},
		{scscf, scscf, pcscf, "180", []Recording{{scscfFile, 3, "Mw"}}, ""},
		{pcscf, scscf, pcscf, "180", []Recording{{pcscfFile, 3, "Mw"}}, ""},
		{pcscf, pcscf, ue1, "180", []Recording{{pcscfFile, 4, "Gm"}}, ""},
		{scscf, scscf, hss, "", nil, fmt.Sprintf(diameter, "Mw, Mg, Mr and Mi", "S-CSCF")},
		{hss, scscf, hss, "", nil, other},
		{pcscf, pcscf, pcrf, "", nil, fmt.Sprintf(diameter, "Gm and Mw", "P-CSCF")},
		{pcrf, pcscf, pcrf, "", nil, other},
	} {
		m := copyAt(t, copies, tt.captor, tt.from, tt.to, tt.summary)
		got := inOverlay(t, o, m.ID)
		if !slices.Equal(got.Recorded, tt.want) && !(len(got.Recorded) == 0 && tt.want == nil) {
			t.Errorf("%s's copy of %s from %s to %s is recorded in %v, want %v", tt.captor.name, tt.summary, tt.from.name, tt.to.name, got.Recorded, tt.want)
		}
		if got.Reason != tt.reason {
			t.Errorf("%s's copy of %s from %s to %s is not recorded because %q, want %q", tt.captor.name, tt.summary, tt.from.name, tt.to.name, got.Reason, tt.reason)
		}
	}
	if len(o.Unmatched) != 1 || o.Unmatched[0].FileName != pcscfFile || o.Unmatched[0].Index != 2 ||
		o.Unmatched[0].Name != "183 Session Progress" || o.Unmatched[0].Interface != "Mw" {
		t.Errorf("the messages that no copy is are %+v, want the 183 of the P-CSCF file", o.Unmatched)
	}

	// The answer holds no message of a file.
	body, _ := json.Marshal(o)
	if bytes.Contains(body, []byte("Via:")) {
		t.Errorf("the overlay holds the text of a message: %s", body)
	}
}

// Before any file of a call comes, the overlay holds nothing, and the
// copies are as the Lab gives them without a TCE.
func TestTheOverlayOfACallThatNoFileHoldsYet(t *testing.T) {
	c := newCollector(t)
	with := newHarness(t, Config{TCE: c.url})
	without := newHarness(t, Config{})
	const callID = "call-untraced@172.28.0.100"
	for _, h := range []*harness{with, without} {
		h.along(toCallee, invite(callID))
		h.along(toCaller, response(callID, 200, "OK", 1, "INVITE", "callee1"))
	}
	// A file of another call of the same time.
	c.send(traceFile{ne: trace.PCSCF, ref: traced, start: start, messages: []tracefile.Message{
		recorded(trace.PCSCF, trace.Gm, ue1, pcscf, invite("call-traced@172.28.0.100")),
	}})

	o := with.overlay(callID)
	if len(o.Files) != 0 || len(o.Copies) != 0 || len(o.Unmatched) != 0 || o.Incomplete != "" {
		t.Errorf("the overlay of a call that no file holds is %+v, want empty lists", o)
	}
	got, _ := json.Marshal(with.copiesOf(callID))
	want, _ := json.Marshal(without.copiesOf(callID))
	if !bytes.Equal(got, want) {
		t.Errorf("the messages of a Lab with a TCE differ from those of a Lab without:\n%s\n%s", got, want)
	}
}

// A Lab without a TCE answers everything as it did, and says that the
// overlay is not available. One with a TCE reads nothing for an overlay
// of no copy, which is how the page learns that it can ask.
func TestTheOverlayIsAvailableWithATCEOnly(t *testing.T) {
	without := newHarness(t, Config{})
	without.along(toCallee, invite("call-1@172.28.0.100"))
	if status, body := without.status("/api/trace-overlay"); status != http.StatusServiceUnavailable || !strings.Contains(body, "no TCE is configured") {
		t.Errorf("GET /api/trace-overlay without a TCE = %d %s, want 503", status, body)
	}
	if status, _ := without.status("/api/trace-overlay?call_id=call-1@172.28.0.100"); status != http.StatusServiceUnavailable {
		t.Errorf("the overlay of a call without a TCE = %d, want 503", status)
	}
	if got := len(without.copiesOf("call-1@172.28.0.100")); got != 8 {
		t.Errorf("the call has %d copies, want 8", got)
	}

	c := newCollector(t)
	with := newHarness(t, Config{TCE: c.url})
	with.along(toCallee, invite("call-1@172.28.0.100"))
	for _, callIDs := range [][]string{nil, {"call-unknown@172.28.0.100"}} {
		if o := with.overlay(callIDs...); len(o.Files) != 0 || len(o.Copies) != 0 {
			t.Errorf("the overlay of %v is %+v, want empty lists", callIDs, o)
		}
	}
	if got := c.requests(); len(got) != 0 {
		t.Errorf("the overlay of no copy read %v from the TCE", got)
	}
	if status, _ := with.status("/api/trace-overlay?call_id=%zz"); status != http.StatusBadRequest {
		t.Errorf("a malformed query = %d, want 400", status)
	}
}

// The 401 of IMS AKA carries ck and ik in the HEP copy and zeros in
// the file, which still holds the copy.
func TestTheOverlayFindsThe401OfIMSAKA(t *testing.T) {
	c := newCollector(t)
	h := newHarness(t, Config{TCE: c.url})
	const callID = "register-aka@172.28.0.100"
	challenge := func(ck, ik string) string {
		return sipText("SIP/2.0 401 Unauthorized", "",
			"Via: SIP/2.0/UDP 172.28.0.40:5060;branch=z9hG4bKreg",
			"From: <"+impu+">;tag=r1", "To: <"+impu+">;tag=s1", "Call-ID: "+callID, "CSeq: 1 REGISTER",
			`WWW-Authenticate: Digest realm="`+domain+`", nonce="bm9uY2U=", algorithm=AKAv1-MD5, ck="`+ck+`", ik="`+ik+`"`)
	}
	keys := challenge("00112233445566778899aabbccddeeff", "ffeeddccbbaa99887766554433221100")
	h.hop(scscf, pcscf, keys)
	zeros := challenge(strings.Repeat("0", 32), strings.Repeat("0", 32))
	name := c.send(traceFile{ne: trace.SCSCF, ref: traced, start: start, messages: []tracefile.Message{
		recorded(trace.SCSCF, trace.Mw, scscf, pcscf, zeros),
	}})
	o := h.overlay(callID)
	sent := copyAt(t, h.copiesOf(callID), scscf, scscf, pcscf, "401")
	if got := inOverlay(t, o, sent.ID).Recorded; !slices.Equal(got, []Recording{{name, 0, "Mw"}}) || len(o.Unmatched) != 0 {
		t.Errorf("the S-CSCF's copy of the 401 is recorded in %v, and %+v match no copy; want the file %s", got, o.Unmatched, name)
	}
}

// A node that records the call for two Trace Sessions writes the same
// message in two files, and the copy is in both. Two copies of the same
// octets between the same ends pair with the messages in their order
// of time: a retransmission that the node took in and did not record is
// the later one, and one that it sent and recorded pairs with its own
// copy.
func TestTheOverlayPairsEachFileOnItsOwn(t *testing.T) {
	c := newCollector(t)
	h := newHarness(t, Config{TCE: c.url})
	const callID = "call-both@172.28.0.100"
	inv := invite(callID)
	h.hop(ue1, pcscf, inv)
	h.hop(ue1, pcscf, inv)
	h.hop(pcscf, scscf, inv)
	h.hop(pcscf, scscf, inv)
	first := c.send(traceFile{ne: trace.PCSCF, ref: traced, start: start, messages: []tracefile.Message{
		recorded(trace.PCSCF, trace.Gm, ue1, pcscf, inv),
		recorded(trace.PCSCF, trace.Mw, pcscf, scscf, inv),
		recorded(trace.PCSCF, trace.Mw, pcscf, scscf, inv),
	}})
	second := c.send(traceFile{ne: trace.PCSCF, ref: tracedOther, start: start, messages: []tracefile.Message{
		recorded(trace.PCSCF, trace.Mw, pcscf, scscf, inv),
	}})
	o := h.overlay(callID)
	var received []Message
	for _, m := range h.copiesOf(callID) {
		if m.Node == "pcscf" && m.Direction == DirectionRecv {
			received = append(received, m)
		}
	}
	if len(received) != 2 {
		t.Fatalf("the P-CSCF received %d copies of the INVITE, want 2", len(received))
	}
	if got := inOverlay(t, o, received[0].ID).Recorded; !slices.Equal(got, []Recording{{first, 0, "Gm"}}) {
		t.Errorf("the first INVITE that the P-CSCF received is recorded in %v, want %s", got, first)
	}
	if got := inOverlay(t, o, received[1].ID); len(got.Recorded) != 0 || got.Reason != "" {
		t.Errorf("the retransmission that the P-CSCF received is %+v, want not recorded and no reason", got)
	}
	var sent []Message
	for _, m := range h.copiesOf(callID) {
		if m.Node == "pcscf" && m.Direction == DirectionSend {
			sent = append(sent, m)
		}
	}
	if len(sent) != 2 {
		t.Fatalf("the P-CSCF sent %d copies of the INVITE, want 2", len(sent))
	}
	if got := inOverlay(t, o, sent[0].ID).Recorded; !slices.Equal(got, []Recording{{first, 1, "Mw"}, {second, 0, "Mw"}}) {
		t.Errorf("the INVITE that the P-CSCF sent first is recorded in %v, want both files", got)
	}
	if got := inOverlay(t, o, sent[1].ID).Recorded; !slices.Equal(got, []Recording{{first, 2, "Mw"}}) {
		t.Errorf("the INVITE that the P-CSCF sent again is recorded in %v, want %s", got, first)
	}
	if len(o.Unmatched) != 0 {
		t.Errorf("%+v match no copy", o.Unmatched)
	}
}

// More files that may hold a copy than one overlay reads: the Lab reads
// the earliest, and the answer says so.
func TestTheOverlayReadsABoundedNumberOfFiles(t *testing.T) {
	c := newCollector(t)
	h := newHarness(t, Config{TCE: c.url})
	const callID = "call-many@172.28.0.100"
	inv := invite(callID)
	h.hop(ue1, pcscf, inv)
	for i := range maxTraceFiles + 1 {
		c.send(traceFile{ne: trace.PCSCF, ref: traced, session: uint16(i), start: start, messages: []tracefile.Message{
			recorded(trace.PCSCF, trace.Gm, ue1, pcscf, inv),
		}})
	}
	o := h.overlay(callID)
	if want := fmt.Sprintf("%d files may hold messages of this ladder; the Lab read the %d that start nearest to its copies.", maxTraceFiles+1, maxTraceFiles); o.Incomplete != want {
		t.Errorf("incomplete is %q, want %q", o.Incomplete, want)
	}
	if len(o.Files) != maxTraceFiles {
		t.Errorf("the overlay holds %d files, want %d", len(o.Files), maxTraceFiles)
	}
	received := copyAt(t, h.copiesOf(callID), pcscf, ue1, pcscf, "INVITE")
	if got := inOverlay(t, o, received.ID).Recorded; len(got) != maxTraceFiles {
		t.Errorf("the INVITE is recorded in %d files, want each of the %d files read", len(got), maxTraceFiles)
	}
}

// A file starts with the first message of its recording, which may be
// long gone from the Lab when the call is long: the Lab still finds the
// file from the copies it keeps, and lists the messages it no longer
// has.
func TestTheOverlayFindsTheFileOfACallWhoseFirstCopiesAreGone(t *testing.T) {
	c := newCollector(t)
	h := newHarness(t, Config{TCE: c.url, MaxMessages: 2})
	const callID = "call-long@172.28.0.100"
	inv := invite(callID)
	bye := request(callID, "BYE", 2, "callee1")
	h.hop(ue1, pcscf, inv)
	h.clock = h.clock.Add(50 * time.Minute)
	h.hop(ue1, pcscf, bye)
	ended := recorded(trace.PCSCF, trace.Gm, ue1, pcscf, bye)
	ended.Time = start.Add(50 * time.Minute)
	name := c.send(traceFile{ne: trace.PCSCF, ref: traced, start: start, messages: []tracefile.Message{
		recorded(trace.PCSCF, trace.Gm, ue1, pcscf, inv), ended,
	}})

	o := h.overlay(callID)
	copies := h.copiesOf(callID)
	if len(copies) != 2 || !strings.HasPrefix(copies[0].Summary, "BYE") {
		t.Fatalf("the Lab keeps %v, want the two copies of the BYE alone", copies)
	}
	received := copyAt(t, copies, pcscf, ue1, pcscf, "BYE")
	if got := inOverlay(t, o, received.ID).Recorded; !slices.Equal(got, []Recording{{name, 1, "Gm"}}) {
		t.Errorf("the BYE that the P-CSCF received is recorded in %v, want message 1 of %s", got, name)
	}
	if len(o.Unmatched) != 1 || o.Unmatched[0].Name != "INVITE" || o.Unmatched[0].Index != 0 {
		t.Errorf("the messages that no copy is are %+v, want the INVITE, which the Lab no longer keeps", o.Unmatched)
	}
}

// The window of the files that may hold the copies: a file that starts
// up to the longest recording, T4 and a second before the first copy,
// or T4 and a second after the last, and no file outside it. The files
// that start among the copies are read first.
func TestTheOverlayReadsTheFilesOfItsWindowTheNearestFirst(t *testing.T) {
	c := newCollector(t)
	h := newHarness(t, Config{TCE: c.url})
	const callID = "call-window@172.28.0.100"
	inv := invite(callID)
	h.hop(ue1, pcscf, inv)
	holding := func(session uint16, at time.Time) string {
		return c.send(traceFile{ne: trace.PCSCF, ref: traced, session: session, start: at, messages: []tracefile.Message{
			recorded(trace.PCSCF, trace.Gm, ue1, pcscf, inv),
		}})
	}
	// The copies are at start + 1 ms and start + 2 ms; the names of the
	// files give the second.
	earliest := holding(1, start.Add(-longestRecording-traceWindowMargin+time.Second))
	holding(2, start.Add(-longestRecording-traceWindowMargin-time.Second))
	latest := holding(3, start.Add(traceWindowMargin))
	holding(4, start.Add(traceWindowMargin+time.Second))
	o := h.overlay(callID)
	var files []string
	for _, f := range o.Files {
		files = append(files, f.FileName)
	}
	if want := []string{latest, earliest}; !slices.Equal(files, want) {
		t.Errorf("the files are %v, want %v, the one among the copies first", files, want)
	}

	// More files of the hour before than one overlay reads, and the file
	// that starts with the call: that one is read.
	c2 := newCollector(t)
	h2 := newHarness(t, Config{TCE: c2.url})
	h2.hop(ue1, pcscf, inv)
	for i := range maxTraceFiles {
		c2.send(traceFile{ne: trace.PCSCF, ref: traced, session: uint16(i), start: start.Add(-30 * time.Minute), messages: []tracefile.Message{
			recorded(trace.PCSCF, trace.Gm, ue1, pcscf, userRequest("REGISTER", "sip:"+domain, fmt.Sprintf("register-%d", i))),
		}})
	}
	call := c2.send(traceFile{ne: trace.PCSCF, ref: traced, session: 99, start: start, messages: []tracefile.Message{
		recorded(trace.PCSCF, trace.Gm, ue1, pcscf, inv),
	}})
	o = h2.overlay(callID)
	if len(o.Files) != 1 || o.Files[0].FileName != call || o.Incomplete == "" {
		t.Errorf("the overlay holds %+v, incomplete %q; want the file of the call, and that the bound stopped the reading", o.Files, o.Incomplete)
	}
}

// Files that come to more octets than one overlay reads: the Lab reads
// those that fit, and the answer says so.
func TestTheOverlayStopsAtItsOctets(t *testing.T) {
	c := newCollector(t)
	h := newHarness(t, Config{TCE: c.url})
	const callID = "call-large@172.28.0.100"
	h.hop(ue1, pcscf, invite(callID))
	// Each file holds its message in hex, twice its octets, and so
	// comes close to tce.MaxFileSize.
	large := sipText("MESSAGE "+callee+" SIP/2.0", strings.Repeat("x", tce.MaxFileSize/2-4096),
		"Via: SIP/2.0/UDP 172.28.0.100:5060;branch=z9hG4bKlarge", "From: <"+caller+">;tag=caller1", "To: <"+callee+">",
		"Call-ID: "+callID, "CSeq: 2 MESSAGE", "Content-Type: text/plain")
	files := maxTraceOctets/tce.MaxFileSize + 1
	for i := range files {
		c.send(traceFile{ne: trace.PCSCF, ref: traced, session: uint16(i), start: start, messages: []tracefile.Message{
			recorded(trace.PCSCF, trace.Gm, ue1, pcscf, large),
		}})
	}
	o := h.overlay(callID)
	if want := fmt.Sprintf("The files that may hold messages of this ladder come to more than %d MiB; the Lab read the %d that start nearest to its copies.", maxTraceOctets>>20, files-1); o.Incomplete != want {
		t.Errorf("incomplete is %q, want %q", o.Incomplete, want)
	}
	if len(o.Files) != files-1 || len(o.Unmatched) != files-1 {
		t.Errorf("the overlay holds %d files and %d messages that match no copy, want %d of each", len(o.Files), len(o.Unmatched), files-1)
	}
}

// A TCE that keeps the files of as many Trace Sessions as one overlay
// looks at, and of one more: only the second says that the Lab did not
// look at them all. The directories stand for the Trace References, as
// in the TCE.
func TestTheOverlayLooksAtABoundedNumberOfTraceSessions(t *testing.T) {
	for _, n := range []int{maxTraceSessions, maxTraceSessions + 1} {
		dir := t.TempDir()
		held, err := tce.New(dir, slog.New(slog.NewTextHandler(io.Discard, nil)))
		if err != nil {
			t.Fatal(err)
		}
		for i := range n {
			ref := tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, byte(i >> 8), byte(i)}}
			if err := os.Mkdir(filepath.Join(dir, ref.String()), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		var mu sync.Mutex
		lists := 0
		tceAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/files") {
				mu.Lock()
				lists++
				mu.Unlock()
			}
			held.Handler().ServeHTTP(w, r)
		}))
		h := newHarness(t, Config{TCE: tceAPI.URL})
		h.hop(ue1, pcscf, invite("call-1@172.28.0.100"))
		o := h.overlay("call-1@172.28.0.100")
		tceAPI.Close()
		want := ""
		if n > maxTraceSessions {
			want = fmt.Sprintf("The TCE keeps the files of more than %d Trace Sessions; the Lab looked at the first %d in the order of their Trace References, which is not the order in which they were made.", maxTraceSessions, maxTraceSessions)
		}
		if o.Incomplete != want {
			t.Errorf("with %d Trace References, incomplete is %q, want %q", n, o.Incomplete, want)
		}
		if lists != maxTraceSessions {
			t.Errorf("with %d Trace References, the Lab read %d lists of files, want %d", n, lists, maxTraceSessions)
		}
	}
}

// The names that the TCE gives go into the paths of the Lab's requests
// as path segments, escaped, and a TCE that does not answer is a 502.
// The TCE answers 404 to this file, which it listed: the file is gone,
// as when the OAM deleted its job since, and is no file of the
// overlay.
func TestTheOverlayEscapesWhatTheTCEGives(t *testing.T) {
	var paths []string
	tceAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.EscapedPath())
		switch {
		case r.URL.Path == tce.TraceSessionsPath:
			writeJSON(w, http.StatusOK, tce.TraceReferenceList{TraceReferences: []string{traced.String()}})
		case strings.HasSuffix(r.URL.Path, "/files"):
			writeJSON(w, http.StatusOK, tce.FileList{Files: []tce.StoredFile{{FileName: "../../x?y#z", Start: start, TraceReference: traced.String()}}})
		default:
			writeJSON(w, http.StatusNotFound, apiError{"no such file"})
		}
	}))
	defer tceAPI.Close()
	h := newHarness(t, Config{TCE: tceAPI.URL})
	h.hop(ue1, pcscf, invite("call-1@172.28.0.100"))
	if o := h.overlay("call-1@172.28.0.100"); len(o.Files) != 0 {
		t.Errorf("the overlay holds %+v, want no file: the TCE no longer holds the one it listed", o.Files)
	}
	want := tce.TraceSessionFilePath(traced.String(), "..%2F..%2Fx%3Fy%23z")
	if !slices.Contains(paths, want) {
		t.Errorf("the Lab asked for %v, want %s among them", paths, want)
	}

	tceAPI.Close()
	if status, _ := h.status("/api/trace-overlay?call_id=call-1@172.28.0.100"); status != http.StatusBadGateway {
		t.Errorf("the overlay with the TCE gone = %d, want 502", status)
	}
}

// What one file or one list of the TCE does to the overlay: a file that
// the TCE listed and no longer holds is skipped, a list of files over its
// bound is said in the answer, and the overlay goes on with the other
// files. A file that does not read, an answer that is not 200 and a
// redirect end the overlay with 502, and the Lab keeps a short part of
// the body of an answer that is not 200.
func TestTheOverlayOfFilesThatTheTCECannotGive(t *testing.T) {
	const callID = "call-faults@172.28.0.100"
	inv := invite(callID)
	setup := func(t *testing.T) (*collector, *harness, string, string) {
		c := newCollector(t)
		h := newHarness(t, Config{TCE: c.url})
		h.hop(ue1, pcscf, inv)
		kept := c.send(traceFile{ne: trace.PCSCF, ref: traced, session: 1, start: start, messages: []tracefile.Message{
			recorded(trace.PCSCF, trace.Gm, ue1, pcscf, inv),
		}})
		other := c.send(traceFile{ne: trace.PCSCF, ref: tracedOther, session: 2, start: start, messages: []tracefile.Message{
			recorded(trace.PCSCF, trace.Gm, ue1, pcscf, inv),
		}})
		return c, h, kept, other
	}
	answering := func(c *collector, path string, answer func(http.ResponseWriter)) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.answer = func(w http.ResponseWriter, r *http.Request) bool {
			if r.URL.Path != path {
				return false
			}
			answer(w)
			return true
		}
	}
	fileNames := func(o TraceOverlay) []string {
		var names []string
		for _, f := range o.Files {
			names = append(names, f.FileName)
		}
		return names
	}

	t.Run("a file that is gone", func(t *testing.T) {
		c, h, kept, other := setup(t)
		answering(c, tce.TraceSessionFilePath(tracedOther.String(), other), func(w http.ResponseWriter) {
			writeJSON(w, http.StatusNotFound, apiError{"tce: no trace file " + other})
		})
		if o := h.overlay(callID); !slices.Equal(fileNames(o), []string{kept}) || o.Incomplete != "" {
			t.Errorf("the overlay holds %v, incomplete %q; want %s alone", fileNames(o), o.Incomplete, kept)
		}
	})
	t.Run("a list of files over its bound", func(t *testing.T) {
		c, h, kept, _ := setup(t)
		answering(c, tce.TraceSessionFilesPath(tracedOther.String()), func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(bytes.Repeat([]byte(" "), maxFileListBody+1))
		})
		o := h.overlay(callID)
		want := fmt.Sprintf("The list of the files of the Trace Reference %s is longer than the 1024 KiB that the Lab reads of one; the Lab read none of its files.", tracedOther)
		if !slices.Equal(fileNames(o), []string{kept}) || o.Incomplete != want {
			t.Errorf("the overlay holds %v, incomplete %q; want %s, and %q", fileNames(o), o.Incomplete, kept, want)
		}
	})
	t.Run("a file that does not read", func(t *testing.T) {
		c, h, _, other := setup(t)
		answering(c, tce.TraceSessionFilePath(tracedOther.String(), other), func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte("<traceCollecFile/>"))
		})
		if status, body := h.status("/api/trace-overlay?call_id=" + url.QueryEscape(callID)); status != http.StatusBadGateway || !strings.Contains(body, "does not read") {
			t.Errorf("the overlay = %d %s, want 502", status, body)
		}
	})
	t.Run("an answer that is not 200", func(t *testing.T) {
		c, h, _, _ := setup(t)
		answering(c, tce.TraceSessionsPath, func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write(bytes.Repeat([]byte("x"), 1<<20))
		})
		status, body := h.status("/api/trace-overlay?call_id=" + url.QueryEscape(callID))
		if status != http.StatusBadGateway || !strings.Contains(body, "with 500: "+strings.Repeat("x", maxErrorText)+"...") || len(body) > 2*maxErrorText+200 {
			t.Errorf("the overlay = %d with a body of %d octets, want 502 with %d octets of the answer of the TCE: %.300s", status, len(body), maxErrorText, body)
		}
	})
	t.Run("a redirect", func(t *testing.T) {
		c, h, _, _ := setup(t)
		elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("the Lab followed the redirect of the TCE to %s", r.URL)
			writeJSON(w, http.StatusOK, tce.TraceReferenceList{TraceReferences: []string{}})
		}))
		defer elsewhere.Close()
		answering(c, tce.TraceSessionsPath, func(w http.ResponseWriter) {
			w.Header().Set("Location", elsewhere.URL+tce.TraceSessionsPath)
			w.WriteHeader(http.StatusFound)
		})
		if status, body := h.status("/api/trace-overlay?call_id=" + url.QueryEscape(callID)); status != http.StatusBadGateway || !strings.Contains(body, "302") {
			t.Errorf("the overlay = %d %s, want 502 with the 302 of the TCE", status, body)
		}
	})
}

// Two instances of one role, here two S-CSCFs, send each other a message
// that the network element records twice: as the instance that sent it,
// and as the one that received it. Both copies have the role, the two
// ends and the octets of both messages; their directions tell which is
// which. The time cannot: a HEP copy gives the microsecond, so two
// copies of one microsecond are in the order that they reached the Lab,
// and the file orders its messages to the nanosecond.
func TestTheOverlayPairsTheCopiesOfTwoInstancesByTheirDirection(t *testing.T) {
	c := newCollector(t)
	h := newHarness(t, Config{TCE: c.url})
	const callID = "call-instances@172.28.0.100"
	scscfA, scscfB := scscf, node{"scscf", netip.MustParseAddrPort("172.28.0.31:5060")}
	bye := request(callID, "BYE", 2, "callee1")
	at := start.Add(time.Second)
	for _, captor := range []node{scscfB, scscfA} {
		h.l.ingest(hep.Packet{IPProtocol: hep.IPProtocolUDP, Source: scscfA.addr, Destination: scscfB.addr, Time: at,
			ProtocolType: hep.ProtocolTypeSIP, CorrelationID: callID, NodeName: captor.name, Payload: []byte(bye)}, captor.addr.Addr())
	}
	sent := recorded(trace.SCSCF, trace.Mw, scscfA, scscfB, bye)
	received := sent
	received.Initiator.Type, received.Target.Type = "", trace.SCSCF.ElementType
	name := c.send(traceFile{ne: trace.SCSCF, ref: traced, start: start, messages: []tracefile.Message{sent, received}})

	o := h.overlay(callID)
	copies := h.copiesOf(callID)
	if len(copies) != 2 || copies[0].Direction != DirectionRecv {
		t.Fatalf("the copies are %+v, want the receiving instance's first", copies)
	}
	for _, m := range copies {
		want := []Recording{{name, 0, "Mw"}}
		if m.Direction == DirectionRecv {
			want = []Recording{{name, 1, "Mw"}}
		}
		if got := inOverlay(t, o, m.ID).Recorded; !slices.Equal(got, want) {
			t.Errorf("the copy of the %s S-CSCF is recorded in %v, want %v", map[Direction]string{DirectionSend: "sending", DirectionRecv: "receiving"}[m.Direction], got, want)
		}
	}
}
