package ue_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/ftp"
	"github.com/yuu-biz/ims-practice/internal/hss"
	"github.com/yuu-biz/ims-practice/internal/ifc"
	"github.com/yuu-biz/ims-practice/internal/ims"
	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/metrics"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/tce"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/trace/recorder"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
	"github.com/yuu-biz/ims-practice/internal/ue"
)

// The test of this file has the P-CSCF of the whole network trace three
// of its users, plays registrations with SIP Digest and IMS AKA, calls
// that are answered, refused and given up, and a short message, and
// compares every trace file that reaches the TCE with every message of
// its Call-ID that the P-CSCF sent and received. What a file should hold
// is worked out here from those messages alone: which requests start a
// recording, from the identity that the P-CSCF served each one for, and
// which messages of the Call-ID belong to it, from their CSeq and their
// time.

// seen is one message that the P-CSCF sent or received, with what the
// test reads of it, kept as it crossed the wire.
type seen struct {
	sent      bool
	other     netip.AddrPort // the node at the other end
	time      time.Time
	wire      []byte
	callID    string
	cseq      sip.CSeq
	request   bool
	status    int
	toTag     bool
	to        string
	asserted  []string
	called    string
	stamped   bool // the request is not its wire once received and rport are in
	transport sip.Transport
}

func (s seen) String() string {
	dir := "recv"
	if s.sent {
		dir = "sent"
	}
	what := string(s.cseq.Method)
	if !s.request {
		what = fmt.Sprint(s.status)
	}
	return fmt.Sprintf("%s %s %s %d %s at %s", dir, s.transport, what, s.cseq.Number, s.cseq.Method, s.time.Format("15:04:05.000000"))
}

// starts reports whether s is a request that may start a recording: one
// without a To tag that the P-CSCF received, other than ACK and CANCEL.
func (s seen) starts() bool {
	return !s.sent && s.request && !s.toTag && s.cseq.Method != sip.ACK && s.cseq.Method != sip.CANCEL
}

type wire struct {
	mu   sync.Mutex
	seen []seen
}

func (w *wire) observe(c sip.Capture) {
	m := c.Message
	s := seen{sent: c.Sent, time: c.Time, wire: bytes.Clone(c.Wire), callID: m.Get("Call-ID"), request: m.IsRequest(),
		status: m.StatusCode, to: m.Get("To"), called: m.Get("P-Called-Party-ID"), transport: c.Transport,
		stamped: !c.Sent && m.IsRequest() && !bytes.Equal(c.Wire, m.Bytes())}
	s.cseq, _ = sip.ParseCSeq(m.Get("CSeq"))
	if to, err := sip.ParseNameAddr(s.to); err == nil {
		_, s.toTag = to.Params.Get("tag")
	}
	for _, v := range m.GetAll("P-Asserted-Identity") {
		if na, err := sip.ParseNameAddr(v); err == nil {
			s.asserted = append(s.asserted, na.URI)
		}
	}
	// The node at the other end: the top Via names it for a received
	// request and a sent response, since over TCP the peer is a port of
	// the moment; the peer otherwise.
	s.other = c.Source
	if c.Sent {
		s.other = c.Destination
	}
	if m.IsRequest() != c.Sent {
		if v, err := sip.ParseVia(m.Get("Via")); err == nil {
			if at, err := netip.ParseAddrPort(v.SentBy()); err == nil {
				s.other = at
			}
		}
	}
	w.mu.Lock()
	w.seen = append(w.seen, s)
	w.mu.Unlock()
}

func (w *wire) all() []seen {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.seen)
}

// keys matches the values of ck and ik, which the files hold as zeros.
var keys = regexp.MustCompile(`(?i)\b(?:ck|ik)="([0-9a-f]*)"`)

func zeroed(b []byte) []byte {
	out := bytes.Clone(b)
	for _, m := range keys.FindAllSubmatchIndex(b, -1) {
		for i := m[2]; i < m[3]; i++ {
			out[i] = '0'
		}
	}
	return out
}

// recording is what the test expects of one file: the Trace Session,
// the request that starts it, and the messages it holds.
type recording struct {
	ref   tracefile.TraceReference
	start seen
	held  []seen
}

func (r recording) key() string {
	return r.ref.String() + " " + r.start.callID + " " + r.start.time.UTC().Format(time.RFC3339Nano)
}

// expected works out, from what the P-CSCF sent and received, which
// recordings the Trace Sessions traced start, and what each holds.
// interfaceOf names the interface of a message.
func expected(all []seen, targets map[string]tracefile.TraceReference) []recording {
	byCall := map[string][]seen{}
	for _, s := range all {
		byCall[s.callID] = append(byCall[s.callID], s)
	}
	var recordings []recording
	for _, call := range byCall {
		slices.SortFunc(call, func(a, b seen) int { return a.time.Compare(b.time) })
		started := map[string]bool{}
		for _, s := range call {
			if !s.starts() {
				continue
			}
			for _, identity := range servedFor(s, call) {
				ref, traced := targets[identity]
				name := ref.String() + " " + string(s.cseq.Method) + fmt.Sprint(s.cseq.Number)
				if !traced || started[name] {
					continue
				}
				started[name] = true
				recordings = append(recordings, recording{ref: ref, start: s, held: heldBy(s, call)})
			}
		}
	}
	return recordings
}

// servedFor is whom the P-CSCF served the request s for: the To of a
// REGISTER; for a request from the UE, the identities that the P-CSCF
// asserted on it as it sent it on; for a request to the UE, its
// P-Called-Party-ID.
func servedFor(s seen, call []seen) []string {
	canonical := func(uri string) string {
		if na, err := sip.ParseNameAddr(uri); err == nil {
			uri = na.URI
		}
		c, _ := ims.CanonicalURI(uri)
		return c
	}
	if s.cseq.Method == sip.REGISTER {
		return []string{canonical(s.to)}
	}
	if s.called != "" && core.has(s.other) {
		return []string{canonical(s.called)}
	}
	for _, out := range call {
		if out.sent && out.request && out.cseq == s.cseq && core.has(out.other) && len(out.asserted) > 0 {
			var ids []string
			for _, id := range out.asserted {
				ids = append(ids, canonical(id))
			}
			return ids
		}
	}
	return nil
}

// heldBy are the messages of the Call-ID that the recording that start
// begins holds: from start, of its transaction, or of its dialog when
// an INVITE started it, until T4 after the final response that ends it,
// one that the P-CSCF sent, or one to a BYE either way.
func heldBy(start seen, call []seen) []seen {
	const t4 = 5 * time.Second
	belongs := func(s seen) bool {
		if s.starts() {
			return s.cseq == start.cseq
		}
		if start.cseq.Method != sip.INVITE {
			return s.cseq.Number == start.cseq.Number && (s.cseq.Method == start.cseq.Method || s.cseq.Method == sip.CANCEL)
		}
		return true
	}
	ends := func(s seen) bool {
		if s.request || s.status < 200 {
			return false
		}
		if start.cseq.Method == sip.INVITE && s.cseq.Method == sip.BYE {
			return true
		}
		if !s.sent {
			return false
		}
		if start.cseq.Method == sip.INVITE {
			return s.cseq == start.cseq && s.status >= 300
		}
		return s.cseq == start.cseq
	}
	var held []seen
	var end time.Time
	for _, s := range call {
		if s.time.Before(start.time) || !belongs(s) || (!end.IsZero() && s.time.After(end.Add(t4))) {
			continue
		}
		held = append(held, s)
		if end.IsZero() && ends(s) {
			end = s.time
		}
	}
	return held
}

// coreNodes are the addresses of the nodes of the network, which make a
// message Mw at the P-CSCF; any other node is a UE, which makes it Gm.
type coreNodes struct {
	mu    sync.Mutex
	nodes map[netip.AddrPort]bool
}

func (c *coreNodes) has(at netip.AddrPort) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.nodes[at]
}

var core = &coreNodes{nodes: map[netip.AddrPort]bool{}}

func interfaceOf(s seen) string {
	if core.has(s.other) {
		return string(trace.Mw)
	}
	return string(trace.Gm)
}

// TestThePCSCFRecordsTheSignallingOfItsTargets runs the network with
// Trace Sessions for three users, and checks the files that the TCE
// gets against every message of the P-CSCF: one file for each request
// that the P-CSCF served for a traced user, none for the user that is
// not traced, each with every message of its recording, once, with its
// interface, in the order and with the bytes of the wire, the keys of
// IMS AKA as zeros.
func TestThePCSCFRecordsTheSignallingOfItsTargets(t *testing.T) {
	user := func(n int) (impi, impu, tel string) {
		return fmt.Sprintf("0010100000004%02d@%s", n, domain), fmt.Sprintf("sip:0010100000004%02d@%s", n, domain), fmt.Sprintf("tel:+120255504%02d", n)
	}
	aliceIMPI, aliceIMPU, _ := user(1)
	bobIMPI, bobIMPU, _ := user(2)
	carolIMPI, carolIMPU, carolTel := user(3)
	daveIMPI, daveIMPU, daveAlias := fmt.Sprintf("001010000000411@%s", domain), fmt.Sprintf("sip:001010000000411@%s", domain), "sip:+12025550411@"+domain
	password := func(impi string) string { return "test-password-" + impi[:15] }
	subs := []hss.Subscription{
		{PrivateIdentity: aliceIMPI, PublicIdentities: []string{aliceIMPU, "tel:+12025550401"}, Password: password(aliceIMPI)},
		{PrivateIdentity: bobIMPI, PublicIdentities: []string{bobIMPU, "tel:+12025550402"}, Password: password(bobIMPI)},
		{PrivateIdentity: carolIMPI, PublicIdentities: []string{carolIMPU, carolTel}, Password: password(carolIMPI)},
		{PrivateIdentity: daveIMPI, PublicIdentities: []string{daveIMPU, daveAlias}, BarredIdentities: []string{daveIMPU},
			AKA: &hss.AKACredentials{Secret: testSet1}},
	}
	targets := map[string]tracefile.TraceReference{}
	for i, identity := range []string{aliceIMPU, bobIMPU, daveIMPU} {
		targets[identity] = tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 4, byte(i + 1)}}
	}

	collector, err := tce.New(t.TempDir(), quiet())
	if err != nil {
		t.Fatal(err)
	}
	files := collector.FTPServer("trace", "test-password-trace", ftp.PortRange{})
	files.Log = quiet()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go files.Serve(l)
	t.Cleanup(func() { files.Close() })
	kv, kvcfg := kvstore.NewMemoryStore(nil), kvjson.Config{Prefix: "trace-test:"}
	sessions := trace.New(kv, kvcfg, trace.PCSCF)
	for identity, ref := range targets {
		p := trace.Parameters{
			TraceTarget:                    trace.Target{TraceTargetType: trace.PublicID, TraceTargetValueList: []string{identity}},
			TraceDepth:                     trace.Maximum,
			TriggeringEvents:               []trace.TriggeringEvent{trace.SIPSessionOrStandaloneTransaction},
			TraceCollectionEntityIPAddress: netip.MustParseAddr("127.0.0.1"),
			JobType:                        trace.TraceOnly,
			TraceReportingFormat:           trace.FileBased,
		}
		if _, _, err := sessions.Activate(t.Context(), ref, p); err != nil {
			t.Fatal(err)
		}
	}
	w := &wire{}
	reg := metrics.NewRegistry()
	n := startNetwork(t, networkConfig{minExpires: time.Second, maxExpires: time.Hour, subscriptions: subs, metrics: reg,
		criteria: []ifc.InitialFilterCriteria{moSMSCriterion()}, traceSessions: sessions, pcscfObserver: w.observe,
		recording: &recorder.Config{SenderName: "pcscf", Instance: "test", Store: kv, KV: kvcfg,
			FTPUser: "trace", FTPPassword: "test-password-trace", FTPPort: uint16(l.Addr().(*net.TCPAddr).Port)}})
	g := newFakeIPSMGW(t, n)
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case <-g.submissions:
			case <-g.reports:
			case <-g.delivered:
			case <-done:
				return
			}
		}
	}()
	core.mu.Lock()
	n.dns.mu.Lock()
	for name, at := range n.dns.hosts {
		if !strings.HasPrefix(name, "pcscf") {
			core.nodes[at] = true
		}
	}
	n.dns.mu.Unlock()
	core.mu.Unlock()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	alice := newIMSParty(t, n.pcscf, aliceIMPI, aliceIMPU, password(aliceIMPI), nil)
	bob := newIMSParty(t, n.pcscf, bobIMPI, bobIMPU, password(bobIMPI), nil)
	carol := newIMSParty(t, n.pcscf, carolIMPI, carolIMPU, password(carolIMPI), nil)
	dave := newIMSParty(t, n.pcscf, daveIMPI, daveIMPU, "", &ue.AKA{Secret: testSet1})
	for _, p := range []*party{alice, bob, carol, dave} {
		if p.reg, err = p.ue.Register(ctx); err != nil {
			t.Fatal(err)
		}
	}
	speech := ue.Speech{PCM: ue.Tone(440, 300*time.Millisecond)}
	for _, c := range []struct {
		name   string
		answer ue.AnswerOptions
		call   ue.CallOptions
		status int
	}{
		{"answered", ue.AnswerOptions{PickUp: time.After(0)}, ue.CallOptions{}, 0},
		{"refused", ue.AnswerOptions{Reject: 486}, ue.CallOptions{}, 486},
		{"given up", ue.AnswerOptions{PickUp: time.After(time.Minute)}, ue.CallOptions{GiveUpAfter: 300 * time.Millisecond}, 487},
	} {
		answered := make(chan error, 1)
		go func() {
			select {
			case ic := <-bob.calls:
				answered <- bob.ue.Answer(ctx, ic, bob.media, speech, c.answer)
			case <-ctx.Done():
				answered <- ctx.Err()
			}
		}()
		err := alice.ue.Call(ctx, alice.ua, alice.reg, bobIMPU, alice.media, speech, c.call)
		var failed *ue.CallFailed
		switch {
		case c.status == 0 && err != nil && !strings.Contains(err.Error(), "no RTP"):
			t.Errorf("the %s call: %v", c.name, err)
		case c.status != 0 && !(errors.As(err, &failed) && failed.StatusCode == c.status):
			t.Errorf("the %s call: %v, want %d", c.name, err, c.status)
		}
		select {
		case <-answered:
		case <-time.After(10 * time.Second):
			t.Fatalf("bob never ended the %s call", c.name)
		}
	}
	if _, err := alice.ue.SendSMS(ctx, ue.OutgoingSMS{To: carolTel[len("tel:"):], Text: "hello"}); err != nil {
		t.Errorf("the short message: %v", err)
	}
	for _, p := range []*party{alice, bob, carol, dave} {
		if err := p.ue.Deregister(ctx); err != nil {
			t.Errorf("deregister: %v", err)
		}
	}

	all := w.all()
	want := expected(all, targets)
	if len(want) < 10 {
		t.Fatalf("the test expects %d recordings, too few for what it played", len(want))
	}
	got := awaitFiles(t, collector, targets, len(want), reg)
	messages := 0
	for _, r := range want {
		messages += len(r.held)
	}
	t.Logf("%d messages crossed the P-CSCF; %d recordings of %d messages are expected, and the TCE holds %d files", len(all), len(want), messages, len(got))
	byKey := map[string]tracefile.File{}
	for _, f := range got {
		byKey[fileKey(f)] = f
	}
	sawKeys, sawStamped := false, false
	for _, r := range want {
		f, ok := byKey[r.key()]
		if !ok {
			t.Errorf("no file of %s for %s", r.ref, r.start)
			continue
		}
		delete(byKey, r.key())
		var described, expect []string
		for _, s := range r.held {
			expect = append(expect, interfaceOf(s)+" "+s.String())
		}
		for i, m := range f.Session.Messages {
			name, _ := m.Name()
			described = append(described, m.Interface+" "+name)
			if i >= len(r.held) {
				continue
			}
			s := r.held[i]
			if m.Interface != interfaceOf(s) || !bytes.Equal(m.Raw, zeroed(s.wire)) || m.Time.Sub(s.time).Abs() >= time.Millisecond {
				t.Errorf("message %d of the file of %s for %s is %s %s at %s, want %s", i+1, r.ref, r.start, m.Interface, name, m.Time, s)
			}
			sawKeys = sawKeys || bytes.Contains(m.Raw, []byte(`ck="000000`))
			sawStamped = sawStamped || s.stamped
		}
		if len(f.Session.Messages) != len(r.held) {
			t.Errorf("the file of %s for %s holds %d messages, want %d:\n%s\nwant\n%s", r.ref, r.start,
				len(f.Session.Messages), len(r.held), strings.Join(described, "\n"), strings.Join(expect, "\n"))
		}
	}
	for key := range byKey {
		t.Errorf("a file that no request of a traced user started: %s", key)
	}
	if !sawKeys {
		t.Error("no file holds the 401 of IMS AKA with its keys as zeros")
	}
	if !sawStamped {
		t.Error("no file holds a request whose wire differs from the message")
	}
}

// fileKey names a file as recording.key does.
func fileKey(f tracefile.File) string {
	callID := ""
	if m, err := sip.Parse(f.Session.Messages[0].Raw); err == nil {
		callID = m.Get("Call-ID")
	}
	return f.Session.TraceReference.String() + " " + callID + " " + f.Session.Start.UTC().Format(time.RFC3339Nano)
}

// awaitFiles waits until the TCE holds want files of the Trace
// Sessions, which come T4 after the end of each recording, and until the
// P-CSCF, which counts in reg, has sent a file for every recording that
// it started, so that no other file is still to come.
func awaitFiles(t *testing.T, collector *tce.TCE, targets map[string]tracefile.TraceReference, want int, reg *metrics.Registry) []tracefile.File {
	t.Helper()
	read := func() []tracefile.File {
		var files []tracefile.File
		for _, ref := range targets {
			list, err := collector.Files(ref)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range list.Files {
				b, err := collector.Read(ref, s.FileName)
				if err != nil {
					t.Fatal(err)
				}
				f, err := tracefile.Decode(b)
				if err != nil {
					t.Fatalf("%s: %v", s.FileName, err)
				}
				files = append(files, f)
			}
		}
		return files
	}
	count := func(name string) int {
		var b bytes.Buffer
		if err := reg.WriteText(&b); err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(b.String()) {
			if v, ok := strings.CutPrefix(line, name+`{role="pcscf"} `); ok {
				n, err := strconv.Atoi(strings.TrimSpace(v))
				if err != nil {
					t.Fatal(err)
				}
				return n
			}
		}
		return 0
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		started, sent := count("ims_trace_recordings_started_total"), count("ims_trace_files_sent_total")
		if files := read(); len(files) >= want && sent == started {
			return files
		}
		if time.Now().After(deadline) {
			t.Fatalf("after 30s the TCE holds %d files, want %d; the P-CSCF started %d recordings and sent %d files", len(read()), want, started, sent)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
