package recorder_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/ftp"
	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/kvstore/storetest"
	"github.com/yuu-biz/ims-practice/internal/metrics"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/tce"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/trace/recorder"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The tests play the signalling of calls and registrations, as a
// P-CSCF sees it, to recorders: each message to the observer, and each
// request that may start a recording to Begin as well, as the P-CSCF
// does. The files go over FTP to a TCE of internal/tce, which checks
// them as it takes them, and the tests read them back from there.

const (
	domain      = "ims.mnc001.mcc001.3gppnetwork.org"
	alice       = "sip:001010000000001@" + domain
	bob         = "sip:001010000000002@" + domain
	ftpUser     = "trace"
	ftpPassword = "test-password-trace"
	// sender is the node name, the SenderName of the files.
	sender = "pcscf"
)

var (
	// The UEs are on 192.0.2.0/24, which makes their messages Gm, and
	// the core on 198.51.100.0/24, which makes them Mw.
	ues        = netip.MustParsePrefix("192.0.2.0/24")
	core       = netip.MustParsePrefix("198.51.100.0/24")
	aliceUE    = netip.MustParseAddrPort("192.0.2.1:5060")
	bobUE      = netip.MustParseAddrPort("192.0.2.2:5060")
	pcscfAt    = netip.MustParseAddrPort("203.0.113.10:5060")
	scscfAt    = netip.MustParseAddrPort("198.51.100.20:5060")
	icscfAt    = netip.MustParseAddrPort("198.51.100.30:5060")
	aliceTrace = reference(1)
	bobTrace   = reference(2)
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func reference(id byte) tracefile.TraceReference {
	return tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 0, id}}
}

// interfaceOf is the interface of a message by the address at its other
// end, which stands for what a role knows of its neighbours.
func interfaceOf(c sip.Capture) (trace.Interface, bool) {
	peer := c.Source
	if c.Sent {
		peer = c.Destination
	}
	switch {
	case ues.Contains(peer.Addr()):
		return trace.Gm, true
	case core.Contains(peer.Addr()):
		return trace.Mw, true
	}
	return "", false
}

// classifier is interfaceOf as a role gives it to its recorder.
func classifier(_ context.Context, c sip.Capture) (trace.Interface, bool) { return interfaceOf(c) }

// testTiming has a recording linger for a fifth of a second, so that a
// test that waits past the end of a recording waits a little.
var testTiming = recorder.Timing{
	Linger: 200 * time.Millisecond, HoldLimit: 300 * time.Millisecond, Retransmissions: time.Second,
	Sweep: 20 * time.Millisecond, Lease: 500 * time.Millisecond, FirstWait: 20 * time.Millisecond,
	FTPTimeout: time.Second,
}

// world is a store with the Trace Sessions of the P-CSCF in it, and a
// TCE behind an FTP server.
type world struct {
	kv  kvstore.Store
	cfg kvjson.Config
	// sessions are the Trace Sessions as the element manager sees them.
	sessions *trace.Sessions
	tce      *tce.TCE
	timing   recorder.Timing
	// ftpPort is where the TCE of the test listens.
	ftpPort uint16
	mu      sync.Mutex
	last    time.Time
}

func newWorld(t *testing.T, kv kvstore.Store) *world {
	t.Helper()
	w := &world{kv: kv, cfg: kvjson.Config{Prefix: storetest.Prefix()}, timing: testTiming}
	w.sessions = trace.New(kv, w.cfg, trace.PCSCF)
	collector, err := tce.New(t.TempDir(), quiet())
	if err != nil {
		t.Fatal(err)
	}
	w.tce = collector
	w.ftpPort = serve(t, collector.FTPServer(ftpUser, ftpPassword, ftp.PortRange{}))
	return w
}

// serve runs s on a port that the system picks, and returns the port.
func serve(t *testing.T, s *ftp.Server) uint16 {
	t.Helper()
	s.Log = quiet()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve(l)
	t.Cleanup(func() { s.Close() })
	return uint16(l.Addr().(*net.TCPAddr).Port)
}

// forEachBackend runs f on a world on each backend: a
// kvstore.MemoryStore, and Valkey when KVSTORE_VALKEY_ADDR names one.
func forEachBackend(t *testing.T, f func(t *testing.T, w *world)) {
	for _, backend := range storetest.Backends() {
		t.Run(backend.Name, func(t *testing.T) { f(t, newWorld(t, backend.New(t))) })
	}
}

// activate traces identity under ref, with its files to the TCE of w,
// on the interfaces given, all when none.
func (w *world) activate(t *testing.T, ref tracefile.TraceReference, identity string, interfaces ...trace.Interface) {
	t.Helper()
	p := trace.Parameters{
		TraceTarget:                    trace.Target{TraceTargetType: trace.PublicID, TraceTargetValueList: []string{identity}},
		TraceDepth:                     trace.Maximum,
		ListOfInterfaces:               interfaces,
		TriggeringEvents:               []trace.TriggeringEvent{trace.SIPSessionOrStandaloneTransaction},
		TraceCollectionEntityIPAddress: netip.MustParseAddr("127.0.0.1"),
		JobType:                        trace.TraceOnly,
		TraceReportingFormat:           trace.FileBased,
	}
	if _, _, err := w.sessions.Activate(t.Context(), ref, p); err != nil {
		t.Fatal(err)
	}
}

// node is one instance of the P-CSCF's recorder, with the metrics of
// its node.
type node struct {
	r   *recorder.Recorder
	reg *metrics.Registry
}

// node starts an instance named instance on kv, the store of w or one
// that stands for it; nil is the store of w.
func (w *world) node(t *testing.T, instance string, kv kvstore.Store, timing recorder.Timing) *node {
	t.Helper()
	if kv == nil {
		kv = w.kv
	}
	reg := metrics.NewRegistry()
	r, err := recorder.NewWithTiming(recorder.Config{
		NE: trace.PCSCF, SenderName: sender, Instance: instance,
		Sessions: trace.New(kv, w.cfg, trace.PCSCF), Store: kv, KV: w.cfg,
		FTPUser: ftpUser, FTPPassword: ftpPassword, FTPPort: w.ftpPort, Interface: classifier,
		Metrics: reg, Log: quiet(),
	}, timing)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return &node{r: r, reg: reg}
}

// await waits until the counter name with labels reaches want, which
// it does a little after what it counts can be seen elsewhere, such as
// the file that it counts at the TCE.
func (n *node) await(t *testing.T, name, labels string, want float64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for n.count(t, name, labels) != want {
		if time.Now().After(deadline) {
			t.Errorf("%s{%s} = %v after 5s, want %v", name, labels, n.count(t, name, labels), want)
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// count is the value of the counter name with the labels given, such
// as `role="pcscf",reason="store"`.
func (n *node) count(t *testing.T, name, labels string) float64 {
	t.Helper()
	var b bytes.Buffer
	if err := n.reg.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	prefix := name + "{" + labels + "} "
	for line := range strings.Lines(b.String()) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), prefix); ok {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				t.Fatal(err)
			}
			return f
		}
	}
	return 0
}

// now is the time of the next message: never the time of the one
// before it, so that the order of the wire is the order of the test.
func (w *world) now() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	at := time.Now()
	if !at.After(w.last) {
		at = w.last.Add(time.Microsecond)
	}
	w.last = at
	return at
}

// receive hands n the message m as the P-CSCF received it from from.
// The capture of a request is not quite Message.Bytes(), as the wire of
// a request seldom is once the transport has stamped its Via.
func (w *world) receive(n *node, from netip.AddrPort, m *sip.Message) sip.Capture {
	wire := m.Bytes()
	if m.IsRequest() {
		wire = bytes.Replace(wire, []byte("CSeq: "), []byte("CSeq:  "), 1)
	}
	c := sip.Capture{Transport: sip.UDP, Source: from, Destination: pcscfAt, Message: m, Wire: wire, Time: w.now()}
	n.r.Observer()(c)
	return c
}

// send hands n the message m as the P-CSCF sent it to to.
func (w *world) send(n *node, to netip.AddrPort, m *sip.Message) sip.Capture {
	c := sip.Capture{Transport: sip.UDP, Sent: true, Source: pcscfAt, Destination: to, Message: m, Wire: m.Bytes(), Time: w.now()}
	n.r.Observer()(c)
	return c
}

// call is one Call-ID, with the tag that the callee gives it.
type call struct {
	id, toTag string
}

func newCall() call { return call{id: sip.NewCallID(), toTag: sip.NewTag()} }

// request is a request of the call from the node at via: with the To
// tag of the dialog when inDialog.
func (c call) request(t *testing.T, method sip.Method, cseq int, via netip.AddrPort, inDialog bool) *sip.Message {
	t.Helper()
	to := "<" + bob + ">"
	if inDialog {
		to += ";tag=" + c.toTag
	}
	m, err := sip.Parse(fmt.Appendf(nil, "%s %s SIP/2.0\r\nVia: SIP/2.0/UDP %s;branch=%s\r\nMax-Forwards: 70\r\n"+
		"From: <%s>;tag=caller\r\nTo: %s\r\nCall-ID: %s\r\nCSeq: %d %s\r\nContent-Length: 0\r\n\r\n",
		method, bob, via, sip.NewBranch(), alice, to, c.id, cseq, method))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// response is the response status to req, in the dialog of the call.
func (c call) response(req *sip.Message, status int) *sip.Message {
	if status == 100 {
		return sip.NewResponse(req, status, "")
	}
	return sip.NewResponse(req, status, c.toTag)
}

// originating plays the INVITE of a call from alice's UE, through the
// P-CSCF to the S-CSCF, with the answer. The role serves it for served.
func (w *world) originating(t *testing.T, n *node, c call, served ...string) []sip.Capture {
	t.Helper()
	invite := c.request(t, sip.INVITE, 1, aliceUE, false)
	start := w.receive(n, aliceUE, invite)
	n.r.Begin(start, served)
	return []sip.Capture{start,
		w.send(n, aliceUE, c.response(invite, 100)),
		w.send(n, scscfAt, invite.Clone()),
		w.receive(n, scscfAt, c.response(invite, 180)),
		w.send(n, aliceUE, c.response(invite, 180)),
		w.receive(n, scscfAt, c.response(invite, 200)),
		w.send(n, aliceUE, c.response(invite, 200)),
	}
}

// bye plays the end of the call from alice's UE.
func (w *world) bye(t *testing.T, n *node, c call, cseq int) []sip.Capture {
	t.Helper()
	bye := c.request(t, sip.BYE, cseq, aliceUE, true)
	return []sip.Capture{
		w.receive(n, aliceUE, bye),
		w.send(n, scscfAt, bye.Clone()),
		w.receive(n, scscfAt, c.response(bye, 200)),
		w.send(n, aliceUE, c.response(bye, 200)),
	}
}

// ack plays the ACK of the 2xx from alice's UE.
func (w *world) ack(t *testing.T, n *node, c call, cseq int) []sip.Capture {
	t.Helper()
	ack := c.request(t, sip.ACK, cseq, aliceUE, true)
	return []sip.Capture{w.receive(n, aliceUE, ack), w.send(n, scscfAt, ack.Clone())}
}

// files waits until the TCE holds want files of ref, and returns them
// in the order of their Trace Recording Session Reference.
func (w *world) files(t *testing.T, ref tracefile.TraceReference, want int) []tracefile.File {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		list, err := w.tce.Files(ref)
		if err != nil {
			t.Fatal(err)
		}
		if len(list.Files) >= want {
			var files []tracefile.File
			for _, s := range list.Files {
				b, err := w.tce.Read(ref, s.FileName)
				if err != nil {
					t.Fatal(err)
				}
				f, err := tracefile.Decode(b)
				if err != nil {
					t.Fatalf("%s: %v", s.FileName, err)
				}
				name, err := tracefile.ParseName(s.FileName)
				if err != nil {
					t.Fatal(err)
				}
				if name.SenderType != "PCSCF" || name.SenderName != sender || f.SenderType != "PCSCF" {
					t.Errorf("%s: sender %s %s, file sender %s; want PCSCF %s", s.FileName, name.SenderType, name.SenderName, f.SenderType, sender)
				}
				files = append(files, f)
			}
			if len(files) != want {
				t.Fatalf("the TCE holds %d files of %s, want %d", len(files), ref, want)
			}
			slices.SortFunc(files, func(a, b tracefile.File) int { return int(a.Session.Reference) - int(b.Session.Reference) })
			return files
		}
		if time.Now().After(deadline) {
			t.Fatalf("the TCE holds %d files of %s after 5s, want %d", len(list.Files), ref, want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// noFiles checks that no file of ref reaches the TCE in the time that
// one would have taken.
func (w *world) noFiles(t *testing.T, ref tracefile.TraceReference) {
	t.Helper()
	time.Sleep(w.timing.Linger + 10*w.timing.Sweep)
	if list, err := w.tce.Files(ref); err != nil || len(list.Files) != 0 {
		t.Errorf("the TCE holds %v, %v of %s; want none", list.Files, err, ref)
	}
}

// holds checks that f holds the messages of want, in their order, with
// their interface, their time to the millisecond and their bytes.
func holds(t *testing.T, f tracefile.File, want []sip.Capture) {
	t.Helper()
	got := f.Session.Messages
	describe := func(ms []tracefile.Message) []string {
		var names []string
		for _, m := range ms {
			name, _ := m.Name()
			names = append(names, m.Interface+" "+name)
		}
		return names
	}
	var expected []tracefile.Message
	for _, c := range want {
		iface, _ := interfaceOf(c)
		expected = append(expected, tracefile.Message{Interface: string(iface), Time: c.Time, Raw: c.Wire})
	}
	if len(got) != len(expected) {
		t.Fatalf("the file of %04X holds %q, want %q", f.Session.Reference, describe(got), describe(expected))
	}
	for i := range got {
		g, e := got[i], expected[i]
		// The file gives the time of a message to the millisecond after
		// its begin time.
		if g.Interface != e.Interface || !bytes.Equal(g.Raw, e.Raw) || g.Time.Sub(e.Time).Abs() >= time.Millisecond {
			t.Errorf("message %d of %04X is %s at %s\n%s\nwant %s at %s\n%s", i+1, f.Session.Reference,
				describe(got[i:i+1]), g.Time, g.Raw, describe(expected[i:i+1]), e.Time, e.Raw)
		}
	}
}

func cat(parts ...[]sip.Capture) []sip.Capture { return slices.Concat(parts...) }

// TestARecordingHoldsTheCallOfItsTarget: a call of the traced user, from
// the INVITE to the 200 to the BYE, is one file of every message that
// the P-CSCF sent and received, each with its interface, in the order of
// the wire, the requests as they came off the wire.
func TestARecordingHoldsTheCallOfItsTarget(t *testing.T) {
	forEachBackend(t, func(t *testing.T, w *world) {
		w.activate(t, aliceTrace, alice)
		n := w.node(t, "a", nil, w.timing)
		c := newCall()
		want := cat(w.originating(t, n, c, alice), w.ack(t, n, c, 1), w.bye(t, n, c, 2))
		f := w.files(t, aliceTrace, 1)[0]
		holds(t, f, want)
		if f.Session.TraceReference != aliceTrace || f.Session.Reference != 0 || !f.Session.Start.Equal(want[0].Time) {
			t.Errorf("the file is of %s %04X, started %s; want %s 0000 at %s", f.Session.TraceReference, f.Session.Reference,
				f.Session.Start, aliceTrace, want[0].Time)
		}
		if got := n.count(t, "ims_trace_recordings_started_total", `role="pcscf"`); got != 1 {
			t.Errorf("recordings started = %v, want 1", got)
		}
		n.await(t, "ims_trace_files_sent_total", `role="pcscf"`, 1)
		if got := n.count(t, "ims_trace_messages_recorded_total", `role="pcscf"`); got != float64(len(want)) {
			t.Errorf("messages recorded = %v, want %d", got, len(want))
		}
	})
}

// TestOnlyAServedUserStartsARecording: a call that the P-CSCF serves for
// a user who is not traced starts nothing, even when the traced user is
// the other party of the call.
func TestOnlyAServedUserStartsARecording(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	w.activate(t, bobTrace, bob)
	n := w.node(t, "a", nil, w.timing)
	c := newCall()
	w.originating(t, n, c, alice)
	w.ack(t, n, c, 1)
	w.bye(t, n, c, 2)
	// A request that the role answers before it knows the user is
	// handed over with no one.
	other := newCall()
	w.originating(t, n, other)
	w.noFiles(t, bobTrace)
	if got := n.count(t, "ims_trace_recordings_started_total", `role="pcscf"`); got != 0 {
		t.Errorf("recordings started = %v, want 0", got)
	}
}

// TestARequestOutsideTheInterfacesStartsTheRecording: a Trace Session of
// Mw alone starts its recording with the INVITE that the UE sends on Gm,
// which the file leaves out. The file names the time of the first
// message that it holds, and gives the time of the INVITE as the start.
func TestARequestOutsideTheInterfacesStartsTheRecording(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	w.activate(t, aliceTrace, alice, trace.Mw)
	n := w.node(t, "a", nil, w.timing)
	c := newCall()
	invite := c.request(t, sip.INVITE, 1, aliceUE, false)
	// The UE sent it a few seconds ago, which the name of the file, to
	// the second, tells from the time of the INVITE that went on.
	started := time.Now().Add(-3 * time.Second)
	start := sip.Capture{Transport: sip.UDP, Source: aliceUE, Destination: pcscfAt, Message: invite, Wire: invite.Bytes(), Time: started}
	n.r.Observer()(start)
	n.r.Begin(start, []string{alice})
	w.send(n, aliceUE, c.response(invite, 100))
	forwarded := w.send(n, scscfAt, invite.Clone())
	answered := w.receive(n, scscfAt, c.response(invite, 486))
	w.send(n, aliceUE, c.response(invite, 486))
	f := w.files(t, aliceTrace, 1)[0]
	holds(t, f, []sip.Capture{forwarded, answered})
	if f.Session.Start.Sub(started).Abs() >= time.Millisecond {
		t.Errorf("the recording started at %s, want %s", f.Session.Start, started)
	}
	list, err := w.tce.Files(aliceTrace)
	if err != nil {
		t.Fatal(err)
	}
	name, err := tracefile.ParseName(list.Files[0].FileName)
	if err != nil {
		t.Fatal(err)
	}
	if want := forwarded.Time.Truncate(time.Second); !name.Start.Equal(want) {
		t.Errorf("the name gives %s, want the time of the first message recorded, %s", name.Start, want)
	}
}

// TestTheMessagesOfAStartGetThere: the 100 (Trying) that the stack sends
// while the role is still working out whom the INVITE is for, before the
// recording exists, is in the recording, after the INVITE.
func TestTheMessagesOfAStartGetThere(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	w.activate(t, aliceTrace, alice)
	n := w.node(t, "a", nil, w.timing)
	// A message of another recording, queued behind the 100, tells when
	// the writer has come to the 100, had the 100 been queued: the writer
	// takes the queue in order.
	other := newCall()
	m := other.request(t, sip.MESSAGE, 1, aliceUE, false)
	n.r.Begin(w.receive(n, aliceUE, m), []string{alice})
	n.await(t, "ims_trace_messages_recorded_total", `role="pcscf"`, 1)

	c := newCall()
	invite := c.request(t, sip.INVITE, 1, aliceUE, false)
	start := w.receive(n, aliceUE, invite)
	trying := w.send(n, aliceUE, c.response(invite, 100))
	w.send(n, scscfAt, m.Clone())
	n.await(t, "ims_trace_messages_recorded_total", `role="pcscf"`, 2)
	n.r.Begin(start, []string{alice})
	want := []sip.Capture{start, trying, w.send(n, scscfAt, invite.Clone()),
		w.receive(n, scscfAt, c.response(invite, 486)), w.send(n, aliceUE, c.response(invite, 486))}
	holds(t, w.files(t, aliceTrace, 1)[0], want)
}

// TestAHoldThatTheRoleNeverClosesRunsOut: a request that never reaches
// the role, such as one that the P-CSCF screens out, opens a hold that
// runs out. What waited in it goes on to the recordings of the Call-ID,
// the request itself is counted lost.
func TestAHoldThatTheRoleNeverClosesRunsOut(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	w.activate(t, aliceTrace, alice)
	n := w.node(t, "a", nil, w.timing)
	c := newCall()
	invite := c.request(t, sip.INVITE, 1, aliceUE, false)
	start := w.receive(n, aliceUE, invite)
	n.r.Begin(start, []string{alice})
	forwarded := w.send(n, scscfAt, invite.Clone())
	// A request without a To tag that the role never gets.
	w.receive(n, aliceUE, c.request(t, sip.MESSAGE, 7, aliceUE, false))
	refused := w.receive(n, scscfAt, c.response(invite, 486))
	sent := w.send(n, aliceUE, c.response(invite, 486))
	holds(t, w.files(t, aliceTrace, 1)[0], []sip.Capture{start, forwarded, refused, sent})
	if got := n.count(t, "ims_trace_messages_lost_total", `role="pcscf",reason="hold_expired"`); got != 1 {
		t.Errorf("messages lost for a hold that ran out = %v, want 1", got)
	}
}

// TestACancelIsRecorded: the CANCEL, which the stack answers and the
// role never sees, is in the recording of its INVITE, and the 487 ends
// it.
func TestACancelIsRecorded(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	w.activate(t, aliceTrace, alice)
	n := w.node(t, "a", nil, w.timing)
	c := newCall()
	invite := c.request(t, sip.INVITE, 1, aliceUE, false)
	start := w.receive(n, aliceUE, invite)
	n.r.Begin(start, []string{alice})
	cancel := c.request(t, sip.CANCEL, 1, aliceUE, false)
	want := []sip.Capture{start,
		w.send(n, scscfAt, invite.Clone()),
		w.receive(n, aliceUE, cancel),
		w.send(n, aliceUE, c.response(cancel, 200)),
		w.send(n, scscfAt, cancel.Clone()),
		w.receive(n, scscfAt, c.response(cancel, 200)),
		w.receive(n, scscfAt, c.response(invite, 487)),
		w.send(n, aliceUE, c.response(invite, 487)),
	}
	holds(t, w.files(t, aliceTrace, 1)[0], want)
}

// TestWhatEndsARecordingThatAnInviteStarted: neither the 2xx of the
// INVITE nor a refused re-INVITE ends the recording; the 200 to the BYE
// does. A refusal of the INVITE itself ends it too, and what comes once
// it has ended is left out.
func TestWhatEndsARecordingThatAnInviteStarted(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	w.activate(t, aliceTrace, alice)
	n := w.node(t, "a", nil, w.timing)
	pause := func() { time.Sleep(2 * w.timing.Linger) }

	c := newCall()
	want := cat(w.originating(t, n, c, alice), w.ack(t, n, c, 1))
	pause()
	reinvite := c.request(t, sip.INVITE, 2, aliceUE, true)
	want = cat(want, []sip.Capture{
		w.receive(n, aliceUE, reinvite),
		w.send(n, scscfAt, reinvite.Clone()),
		w.receive(n, scscfAt, c.response(reinvite, 488)),
		w.send(n, aliceUE, c.response(reinvite, 488)),
	}, w.ack(t, n, c, 2))
	pause()
	want = cat(want, w.bye(t, n, c, 3))
	holds(t, w.files(t, aliceTrace, 1)[0], want)

	refused := newCall()
	invite := refused.request(t, sip.INVITE, 1, aliceUE, false)
	start := w.receive(n, aliceUE, invite)
	n.r.Begin(start, []string{alice})
	want = []sip.Capture{start,
		w.send(n, scscfAt, invite.Clone()),
		w.receive(n, scscfAt, refused.response(invite, 486)),
		w.send(n, aliceUE, refused.response(invite, 486)),
	}
	// The ACK comes within T4 of the 486, and joins.
	want = append(want, w.receive(n, aliceUE, refused.request(t, sip.ACK, 1, aliceUE, true)))
	pause()
	w.receive(n, aliceUE, refused.request(t, sip.Method("INFO"), 2, aliceUE, true))
	holds(t, w.files(t, aliceTrace, 2)[1], want)
}

// TestARegistrationIsOneRecordingForEachRequest: under IMS AKA the second
// REGISTER comes with the next CSeq on the same Call-ID, and is a
// recording of its own, with another Trace Recording Session Reference.
// The CK and IK of the 401 from the I-CSCF are written as zeros of the
// same length, while the capture, which the HEP copy shares, keeps them.
func TestARegistrationIsOneRecordingForEachRequest(t *testing.T) {
	forEachBackend(t, func(t *testing.T, w *world) {
		w.activate(t, aliceTrace, alice)
		n := w.node(t, "a", nil, w.timing)
		c := newCall()
		register := func(cseq int, status int, challenge string) []sip.Capture {
			req := c.request(t, sip.REGISTER, cseq, aliceUE, false)
			req.Set("To", "<"+alice+">")
			start := w.receive(n, aliceUE, req)
			n.r.Begin(start, []string{alice})
			forwarded := w.send(n, icscfAt, req.Clone())
			answer := c.response(req, status)
			if challenge != "" {
				answer.Add("WWW-Authenticate", challenge)
			}
			received := w.receive(n, icscfAt, answer)
			toUE := answer.Clone()
			toUE.Set("WWW-Authenticate", `Digest realm="`+domain+`", nonce="bm9uY2U=", algorithm=AKAv1-MD5`)
			return []sip.Capture{start, forwarded, received, w.send(n, aliceUE, toUE)}
		}
		challenge := `Digest realm="` + domain + `", nonce="bm9uY2U=", algorithm=AKAv1-MD5, ik="0123456789abcdef0123456789abcdef", ck="fedcba9876543210fedcba9876543210"`
		first := register(1, 401, challenge)
		second := register(2, 200, "")
		files := w.files(t, aliceTrace, 2)
		holds(t, files[1], second)
		if files[0].Session.Reference == files[1].Session.Reference {
			t.Errorf("both registrations are recording %04X", files[0].Session.Reference)
		}
		raw := files[0].Session.Messages[2].Raw
		zeroed := strings.Replace(strings.Replace(string(first[2].Wire), "0123456789abcdef0123456789abcdef", strings.Repeat("0", 32), 1),
			"fedcba9876543210fedcba9876543210", strings.Repeat("0", 32), 1)
		if string(raw) != zeroed {
			t.Errorf("the 401 is recorded as\n%s\nwant\n%s", raw, zeroed)
		}
		if !bytes.Contains(first[2].Wire, []byte(`ck="fedcba9876543210fedcba9876543210"`)) {
			t.Errorf("the capture of the 401 has changed to\n%s", first[2].Wire)
		}
		first[2].Wire = []byte(zeroed)
		holds(t, files[0], first)
	})
}

// TestTheGuardTimerEndsARecording: a recording that no response ends
// ends when its guard timer runs out, and what comes after is left out.
func TestTheGuardTimerEndsARecording(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	w.activate(t, aliceTrace, alice)
	guarded := w.nodeWithGuard(t, 300*time.Millisecond)
	c := newCall()
	invite := c.request(t, sip.INVITE, 1, aliceUE, false)
	start := w.receive(guarded, aliceUE, invite)
	guarded.r.Begin(start, []string{alice})
	want := []sip.Capture{start, w.send(guarded, scscfAt, invite.Clone())}
	holds(t, w.files(t, aliceTrace, 1)[0], want)
	w.receive(guarded, scscfAt, c.response(invite, 180))
	time.Sleep(w.timing.Linger)
	if files := w.files(t, aliceTrace, 1); len(files[0].Session.Messages) != len(want) {
		t.Errorf("the file holds %d messages after its end, want %d", len(files[0].Session.Messages), len(want))
	}
}

// nodeWithGuard is a node whose recordings last guard at most.
func (w *world) nodeWithGuard(t *testing.T, guard time.Duration) *node {
	t.Helper()
	reg := metrics.NewRegistry()
	r, err := recorder.NewWithTiming(recorder.Config{
		NE: trace.PCSCF, SenderName: sender, Instance: "guarded",
		Sessions: trace.New(w.kv, w.cfg, trace.PCSCF), Store: w.kv, KV: w.cfg,
		FTPUser: ftpUser, FTPPassword: ftpPassword, FTPPort: w.ftpPort, Interface: classifier, Guard: guard,
		Metrics: reg, Log: quiet(),
	}, w.timing)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return &node{r: r, reg: reg}
}

// TestARecordingOutlivesItsTraceSession: a Trace Session that the
// element manager deactivates in the middle of a call lets the recording
// of the call go on to its end (TS 32.422 4.1.3.4), and starts no more.
func TestARecordingOutlivesItsTraceSession(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	w.activate(t, aliceTrace, alice)
	n := w.node(t, "a", nil, w.timing)
	c := newCall()
	want := w.originating(t, n, c, alice)
	if err := w.sessions.Deactivate(t.Context(), aliceTrace); err != nil {
		t.Fatal(err)
	}
	want = cat(want, w.ack(t, n, c, 1), w.bye(t, n, c, 2))
	holds(t, w.files(t, aliceTrace, 1)[0], want)
	other := newCall()
	w.originating(t, n, other, alice)
	w.bye(t, n, other, 2)
	time.Sleep(w.timing.Linger + 10*w.timing.Sweep)
	if list, _ := w.tce.Files(aliceTrace); len(list.Files) != 1 {
		t.Errorf("the TCE holds %d files after the deactivation, want 1", len(list.Files))
	}
}

// TestATraceSessionThatUsedUpItsReferencesStartsNothing: once a Trace
// Session has given out the last Trace Recording Session Reference, a
// request of its target starts no recording, which the node counts.
func TestATraceSessionThatUsedUpItsReferencesStartsNothing(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	w.activate(t, aliceTrace, alice)
	for range 0x10000 {
		if _, _, err := w.sessions.NewTraceRecordingSession(t.Context(), aliceTrace); err != nil {
			t.Fatal(err)
		}
	}
	n := w.node(t, "a", nil, w.timing)
	c := newCall()
	w.originating(t, n, c, alice)
	w.bye(t, n, c, 2)
	w.noFiles(t, aliceTrace)
	if got := n.count(t, "ims_trace_recordings_used_up_total", `role="pcscf"`); got != 1 {
		t.Errorf("recordings not started for want of a reference = %v, want 1", got)
	}
}

// bothLegs plays a call from alice to bob, both served by the P-CSCF:
// the Call-ID crosses it twice, from alice's UE to the S-CSCF and back
// from the S-CSCF to bob's UE. It returns the captures from alice's
// INVITE and from bob's.
func (w *world) bothLegs(t *testing.T, n *node, c call) (all, fromBob []sip.Capture) {
	t.Helper()
	invite := c.request(t, sip.INVITE, 1, aliceUE, false)
	aliceStart := w.receive(n, aliceUE, invite)
	n.r.Begin(aliceStart, []string{alice})
	all = []sip.Capture{aliceStart, w.send(n, scscfAt, invite.Clone())}
	terminating := invite.Clone()
	terminating.Prepend("Via", "SIP/2.0/UDP "+scscfAt.String()+";branch="+sip.NewBranch())
	bobStart := w.receive(n, scscfAt, terminating)
	n.r.Begin(bobStart, []string{bob})
	fromBob = []sip.Capture{bobStart,
		w.send(n, bobUE, terminating.Clone()),
		w.receive(n, bobUE, c.response(terminating, 200)),
		w.send(n, scscfAt, c.response(terminating, 200)),
		w.receive(n, scscfAt, c.response(invite, 200)),
		w.send(n, aliceUE, c.response(invite, 200)),
	}
	bye := c.request(t, sip.BYE, 2, aliceUE, true)
	toBob := bye.Clone()
	toBob.Prepend("Via", "SIP/2.0/UDP "+scscfAt.String()+";branch="+sip.NewBranch())
	fromBob = append(fromBob,
		w.receive(n, aliceUE, bye),
		w.send(n, scscfAt, bye.Clone()),
		w.receive(n, scscfAt, toBob),
		w.send(n, bobUE, toBob.Clone()),
		w.receive(n, bobUE, c.response(toBob, 200)),
		w.send(n, scscfAt, c.response(toBob, 200)),
		w.receive(n, scscfAt, c.response(bye, 200)),
		w.send(n, aliceUE, c.response(bye, 200)),
	)
	return append(all, fromBob...), fromBob
}

// TestACallThroughOneNodeTwice: when the P-CSCF serves both users of a
// call, both legs are in the recording of the traced caller; with both
// users traced, each Trace Session has a recording of its own, from the
// INVITE of its user, and a message after both INVITEs is in both.
func TestACallThroughOneNodeTwice(t *testing.T) {
	t.Run("caller traced", func(t *testing.T) {
		w := newWorld(t, kvstore.NewMemoryStore(nil))
		w.activate(t, aliceTrace, alice)
		n := w.node(t, "a", nil, w.timing)
		all, _ := w.bothLegs(t, n, newCall())
		holds(t, w.files(t, aliceTrace, 1)[0], all)
		w.noFiles(t, bobTrace)
	})
	t.Run("both traced", func(t *testing.T) {
		w := newWorld(t, kvstore.NewMemoryStore(nil))
		w.activate(t, aliceTrace, alice)
		w.activate(t, bobTrace, bob)
		n := w.node(t, "a", nil, w.timing)
		all, fromBob := w.bothLegs(t, n, newCall())
		holds(t, w.files(t, aliceTrace, 1)[0], all)
		holds(t, w.files(t, bobTrace, 1)[0], fromBob)
		if got := n.count(t, "ims_trace_messages_recorded_total", `role="pcscf"`); got != float64(len(all)+len(fromBob)) {
			t.Errorf("messages recorded = %v, want %d", got, len(all)+len(fromBob))
		}
	})
}

// TestTheNodeNameMustNameAFile: a node whose name would split a field
// of the file name records nothing.
func TestTheNodeNameMustNameAFile(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	_, err := recorder.New(recorder.Config{NE: trace.PCSCF, SenderName: "pcscf.ims", Sessions: w.sessions, Store: w.kv, KV: w.cfg, Interface: classifier, Log: quiet()})
	if err == nil {
		t.Error("a recorder with the sender name pcscf.ims started")
	}
}

// TestZeroKeys: the values of ck and ik become zeros wherever the
// header field puts them, and nothing else changes.
func TestZeroKeys(t *testing.T) {
	head := "SIP/2.0 401 Unauthorized\r\nCall-ID: c\r\n"
	tests := []struct{ name, field, want string }{
		{"quoted", `WWW-Authenticate: Digest nonce="n", ck="ab12", ik="cd34"`, `WWW-Authenticate: Digest nonce="n", ck="0000", ik="0000"`},
		{"token and case", `www-authenticate: Digest IK=ab12 , CK = cd34`, `www-authenticate: Digest IK=0000 , CK = 0000`},
		{"folded", "WWW-Authenticate: Digest nonce=\"n\",\r\n ck=\"ab12\",\r\n\tik=\"cd\\\"34\"", "WWW-Authenticate: Digest nonce=\"n\",\r\n ck=\"0000\",\r\n\tik=\"000000\""},
		{"not a key", `WWW-Authenticate: Digest nonce="ck=ab12", realm="ik"`, `WWW-Authenticate: Digest nonce="ck=ab12", realm="ik"`},
		{"another header", `Authorization: Digest ck="ab12"`, `Authorization: Digest ck="ab12"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := "\r\nck=\"ab12\""
			raw := []byte(head + tt.field + "\r\nContent-Length: 10\r\n" + body)
			was := bytes.Clone(raw)
			got := recorder.ZeroKeys(raw)
			if want := head + tt.want + "\r\nContent-Length: 10\r\n" + body; string(got) != want {
				t.Errorf("got\n%q\nwant\n%q", got, want)
			}
			if !bytes.Equal(raw, was) {
				t.Errorf("the message changed to %q", raw)
			}
		})
	}
}
