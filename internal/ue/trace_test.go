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
	"sync/atomic"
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

// The test of this file has the P-CSCF and the S-CSCF of the whole
// network trace three of their users, plays registrations with SIP
// Digest and IMS AKA, calls that are answered, refused and given up, and
// short messages, and compares every trace file that reaches the TCE
// with every message of its Call-ID that the node of the file sent and
// received. What a file should hold is worked out here from those
// messages alone: which requests start a recording, from the identity
// that the node served each one for, which messages of the Call-ID
// belong to it, from their CSeq, their From tag and their time, and
// which of those crossed an interface that the node records.

// seen is one message that a node sent or received, with what the test
// reads of it, kept as it crossed the wire.
type seen struct {
	sent      bool
	other     netip.AddrPort // the node at the other end
	time      time.Time
	wire      []byte
	callID    string
	cseq      sip.CSeq
	branch    string // of the top Via, which a request and its responses share
	request   bool
	status    int
	toTag     bool
	to        string
	asserted  []string
	called    string
	stamped   bool // the request is not its wire once received and rport are in
	transport sip.Transport
	fromTag   string
	// requestURI, routes, served and event are of a request: the
	// Request-URI, the Route values, the URI of P-Served-User and the
	// Event.
	requestURI string
	routes     []string
	served     string
	event      string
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
// without a To tag that the node received, other than ACK and CANCEL.
func (s seen) starts() bool {
	return !s.sent && s.request && !s.toTag && s.cseq.Method != sip.ACK && s.cseq.Method != sip.CANCEL
}

type wire struct {
	mu   sync.Mutex
	seen []seen
}

func (w *wire) observe(c sip.Capture) {
	m := c.Message
	// The recorder orders the messages by the wall clock, which is all
	// that its store and the file hold. Compare would take the monotonic
	// clock of c.Time, which time.Now reads after the wall clock: when two
	// goroutines each take a message at the same moment, the two clocks
	// may order the messages differently. Round(0) leaves the wall clock.
	s := seen{sent: c.Sent, time: c.Time.Round(0), wire: bytes.Clone(c.Wire), callID: m.Get("Call-ID"), request: m.IsRequest(),
		status: m.StatusCode, to: m.Get("To"), called: m.Get("P-Called-Party-ID"), transport: c.Transport,
		stamped: !c.Sent && m.IsRequest() && !bytes.Equal(c.Wire, m.Bytes())}
	s.cseq, _ = sip.ParseCSeq(m.Get("CSeq"))
	if v, err := sip.ParseVia(m.Get("Via")); err == nil {
		s.branch = v.Branch()
	}
	if to, err := sip.ParseNameAddr(s.to); err == nil {
		_, s.toTag = to.Params.Get("tag")
	}
	if from, err := sip.ParseNameAddr(m.Get("From")); err == nil {
		s.fromTag, _ = from.Params.Get("tag")
	}
	if m.IsRequest() {
		s.requestURI, s.routes, s.event = m.RequestURI, m.GetAll("Route"), m.Get("Event")
		if served, err := sip.ParsePServedUser(m.Get("P-Served-User")); err == nil {
			s.served = served.URI
		}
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

// settled waits until w holds both ends of every transaction of the
// node: the final response that the node sent to each request that it
// received, and the request that it sent for each response that it
// received. The transport hands a message that it sends to the
// observers once it has gone out, so the peer, and in the end the UE,
// can act on it before the node has observed it.
func (w *wire) settled(t *testing.T, node string, within time.Duration) []seen {
	t.Helper()
	type transaction struct {
		callID, branch string
		cseq           sip.CSeq
	}
	deadline := time.Now().Add(within)
	for {
		all := w.all()
		requested, answered := map[transaction]bool{}, map[transaction]bool{}
		for _, s := range all {
			switch {
			case s.sent && s.request:
				requested[transaction{s.callID, s.branch, s.cseq}] = true
			case s.sent && s.status >= 200:
				answered[transaction{s.callID, s.branch, s.cseq}] = true
			}
		}
		var open []string
		for _, s := range all {
			at := transaction{s.callID, s.branch, s.cseq}
			switch {
			case !s.sent && s.request && s.cseq.Method != sip.ACK && !answered[at]:
				open = append(open, s.String()+" without the final response that the "+node+" sent")
			case !s.sent && !s.request && !requested[at]:
				open = append(open, s.String()+" without the request that the "+node+" sent")
			}
		}
		if len(open) == 0 {
			return all
		}
		if time.Now().After(deadline) {
			t.Fatalf("after %v the wire of the %s holds\n%s", within, node, strings.Join(open, "\n"))
		}
		time.Sleep(10 * time.Millisecond)
	}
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

// tracer is one node of the test that records: what it sent and
// received, whom it served each request for, and the interface of each
// message, with whether it records that interface.
type tracer struct {
	sender    string
	wire      *wire
	servedFor func(s seen, call, all []seen) []string
	recorded  func(s seen) (iface string, ok bool)
}

// expected works out, from what the node sent and received, which
// recordings the Trace Sessions traced start, and what each holds.
func (n tracer) expected(all []seen, targets map[string]tracefile.TraceReference) []recording {
	byCall := map[string][]seen{}
	for _, s := range all {
		byCall[s.callID] = append(byCall[s.callID], s)
	}
	var recordings []recording
	for _, call := range byCall {
		slices.SortStableFunc(call, func(a, b seen) int { return a.time.Compare(b.time) })
		started := map[string]bool{}
		for _, s := range call {
			if !s.starts() {
				continue
			}
			for _, identity := range n.servedFor(s, call, all) {
				ref, traced := targets[identity]
				name := ref.String() + " " + string(s.cseq.Method) + fmt.Sprint(s.cseq.Number) + " " + s.fromTag
				if !traced || started[name] {
					continue
				}
				started[name] = true
				var held []seen
				for _, h := range heldBy(s, call) {
					if _, ok := n.recorded(h); ok {
						held = append(held, h)
					}
				}
				recordings = append(recordings, recording{ref: ref, start: s, held: held})
			}
		}
	}
	return recordings
}

// canonical is the identity of a URI or a name-addr, in the form in
// which the Trace Sessions keep their targets.
func canonical(uri string) string {
	if na, err := sip.ParseNameAddr(uri); err == nil {
		uri = na.URI
	}
	c, _ := ims.CanonicalURI(uri)
	return c
}

// pcscfServedFor is whom the P-CSCF served the request s for: the To of
// a REGISTER; for a request from the UE, the identities that the P-CSCF
// asserted on it as it sent it on; for a request to the UE, its
// P-Called-Party-ID.
func pcscfServedFor(s seen, call, _ []seen) []string {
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

// scscfServedFor is whom the S-CSCF served the request s for: the To of
// a REGISTER; the resource of a SUBSCRIBE to the reg event, which its
// Request-URI names; the served user of a request that its own URI on
// top of Route marks as originating, by the user part or the parameter
// "orig", which is P-Served-User or else the first P-Asserted-Identity;
// for a request that comes back from an application server, the user
// that the S-CSCF named in the P-Served-User of the request that took
// the original dialog identifier there; otherwise the Request-URI.
func scscfServedFor(s seen, _, all []seen) []string {
	if s.cseq.Method == sip.REGISTER {
		return []string{canonical(s.to)}
	}
	if s.cseq.Method == sip.SUBSCRIBE && s.event == "reg" {
		return []string{canonical(s.requestURI)}
	}
	var top sip.URI
	if len(s.routes) > 0 {
		if na, err := sip.ParseNameAddr(s.routes[0]); err == nil {
			top, _ = sip.ParseURI(na.URI)
		}
	}
	if top.Host != "scscf."+domain {
		return []string{canonical(s.requestURI)}
	}
	if odi, ok := top.Params.Get("odi"); ok {
		for _, out := range all {
			if out.sent && out.request && slices.ContainsFunc(out.routes, func(r string) bool { return strings.Contains(r, ";odi="+odi) }) {
				return []string{canonical(out.served)}
			}
		}
		return nil
	}
	if _, orig := top.Params.Get("orig"); orig || top.User == "orig" {
		if s.served != "" {
			return []string{canonical(s.served)}
		}
		if len(s.asserted) > 0 {
			return []string{canonical(s.asserted[0])}
		}
		return nil
	}
	return []string{canonical(s.requestURI)}
}

// heldBy are the messages of the Call-ID that belong to the recording
// that start begins: from start, of its transaction, or of its dialog
// when an INVITE started it, until T4 after the final response that
// ends it, one that the node sent, or one to a BYE either way. A CSeq is
// that of start only with its From tag.
func heldBy(start seen, call []seen) []seen {
	const t4 = 5 * time.Second
	numbered := func(s seen) bool { return s.cseq.Number == start.cseq.Number && s.fromTag == start.fromTag }
	belongs := func(s seen) bool {
		if s.starts() {
			return s.cseq.Method == start.cseq.Method && numbered(s)
		}
		if start.cseq.Method != sip.INVITE {
			return numbered(s) && (s.cseq.Method == start.cseq.Method || s.cseq.Method == sip.CANCEL)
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
			return s.cseq.Method == sip.INVITE && numbered(s) && s.status >= 300
		}
		return s.cseq.Method == start.cseq.Method && numbered(s)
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
// At the S-CSCF, a message with an application server is on ISC, which a
// trace does not record, and one with any other node is on Mw.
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

func pcscfInterfaceOf(s seen) (string, bool) {
	if core.has(s.other) {
		return string(trace.Mw), true
	}
	return string(trace.Gm), true
}

// TestTheCSCFsRecordTheSignallingOfTheirTargets runs the network with
// Trace Sessions for three users at the P-CSCF and the S-CSCF, and
// checks the files that the TCE gets against every message of each node:
// one file for each request that the node served for a traced user,
// none for the user that is not traced, each with every message of its
// recording on the interfaces that the node records, once, with its
// interface, in the order and with the bytes of the wire, the keys of
// IMS AKA as zeros.
func TestTheCSCFsRecordTheSignallingOfTheirTargets(t *testing.T) {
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
	pcscfSessions, scscfSessions := trace.New(kv, kvcfg, trace.PCSCF), trace.New(kv, kvcfg, trace.SCSCF)
	for identity, ref := range targets {
		p := trace.Parameters{
			TraceTarget:                    trace.Target{TraceTargetType: trace.PublicID, TraceTargetValueList: []string{identity}},
			TraceDepth:                     trace.Maximum,
			TriggeringEvents:               []trace.TriggeringEvent{trace.SIPSessionOrStandaloneTransaction},
			TraceCollectionEntityIPAddress: netip.MustParseAddr("127.0.0.1"),
			JobType:                        trace.TraceOnly,
			TraceReportingFormat:           trace.FileBased,
		}
		for _, sessions := range []*trace.Sessions{pcscfSessions, scscfSessions} {
			if _, _, err := sessions.Activate(t.Context(), ref, p); err != nil {
				t.Fatal(err)
			}
		}
	}
	recordingOf := func(sender string) *recorder.Config {
		return &recorder.Config{SenderName: sender, Instance: "test", Store: kv, KV: kvcfg,
			FTPUser: "trace", FTPPassword: "test-password-trace", FTPPort: uint16(l.Addr().(*net.TCPAddr).Port)}
	}
	// The IP-SM-GW is the application server of the network, the node
	// at the other end of ISC; the test learns its address once it runs.
	var ipsmgw atomic.Pointer[netip.AddrPort]
	nodes := []tracer{
		{sender: "PCSCF", wire: &wire{}, servedFor: pcscfServedFor, recorded: pcscfInterfaceOf},
		{sender: "SCSCF", wire: &wire{}, servedFor: scscfServedFor, recorded: func(s seen) (string, bool) {
			if at := ipsmgw.Load(); at != nil && s.other == *at {
				return "ISC", false
			}
			return string(trace.Mw), true
		}},
	}
	reg := metrics.NewRegistry()
	n := startNetwork(t, networkConfig{minExpires: time.Second, maxExpires: time.Hour, subscriptions: subs, metrics: reg,
		criteria:      []ifc.InitialFilterCriteria{moSMSCriterion()},
		traceSessions: pcscfSessions, pcscfObserver: nodes[0].wire.observe, recording: recordingOf("pcscf"),
		scscfTraceSessions: scscfSessions, scscfObserver: nodes[1].wire.observe, scscfRecording: recordingOf("scscf")})
	g := newFakeIPSMGW(t, n)
	at := g.stack.LocalAddr()
	ipsmgw.Store(&at)
	core.mu.Lock()
	// An earlier run of the test in this process (-count) left the
	// addresses of its nodes, whose ports a UE of this run may have now.
	clear(core.nodes)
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
	// The IP-SM-GW takes each submission, sends the submit report and the
	// message on, and takes the delivery report of the recipient, all
	// before the users deregister. The message to alice comes from the
	// IP-SM-GW through the I-CSCF, and her delivery report goes to the
	// IP-SM-GW over ISC.
	for _, m := range []struct {
		from *party
		to   string
	}{{alice, carolTel[len("tel:"):]}, {carol, "+12025550401"}} {
		if _, err := m.from.ue.SendSMS(ctx, ue.OutgoingSMS{To: m.to, Text: "hello"}); err != nil {
			t.Fatalf("the short message to %s: %v", m.to, err)
		}
		receive(t, g.submissions, "submission")
		for range 2 {
			if r := receive(t, g.delivered, "MESSAGE from the IP-SM-GW"); r.status != 200 {
				t.Errorf("the MESSAGE of the IP-SM-GW to %s got %d, want 200", r.req.RequestURI, r.status)
			}
		}
		receive(t, g.reports, "delivery report")
	}
	for _, p := range []*party{alice, bob, carol, dave} {
		if err := p.ue.Deregister(ctx); err != nil {
			t.Errorf("deregister: %v", err)
		}
	}

	wanted := map[string][]recording{}
	expecting := 0
	for _, node := range nodes {
		wanted[node.sender] = node.expected(node.wire.settled(t, node.sender, 10*time.Second), targets)
		expecting += len(wanted[node.sender])
	}
	got := awaitFiles(t, collector, targets, expecting, reg)
	for _, node := range nodes {
		node.check(t, wanted[node.sender], got[node.sender])
	}
	sawISC := false
	for _, s := range nodes[1].wire.all() {
		if iface, _ := nodes[1].recorded(s); iface == "ISC" {
			sawISC = true
		}
	}
	if !sawISC {
		t.Error("no message of the S-CSCF crossed ISC")
	}
}

// check compares the files of the node with the recordings that want.
func (n tracer) check(t *testing.T, want []recording, got []tracefile.File) {
	t.Helper()
	if len(want) < 10 {
		t.Fatalf("the test expects %d recordings of the %s, too few for what it played", len(want), n.sender)
	}
	messages := 0
	for _, r := range want {
		messages += len(r.held)
	}
	t.Logf("%d messages crossed the %s; %d recordings of %d messages are expected, and the TCE holds %d files of it", len(n.wire.all()), n.sender, len(want), messages, len(got))
	byKey := map[string]tracefile.File{}
	for _, f := range got {
		byKey[fileKey(f)] = f
	}
	sawKeys, sawStamped := false, false
	for _, r := range want {
		f, ok := byKey[r.key()]
		if !ok {
			t.Errorf("no file of the %s of %s for %s", n.sender, r.ref, r.start)
			continue
		}
		delete(byKey, r.key())
		orderTies(r.held, f.Session.Messages)
		var described, expect []string
		for _, s := range r.held {
			iface, _ := n.recorded(s)
			expect = append(expect, iface+" "+s.String())
		}
		for i, m := range f.Session.Messages {
			name, _ := m.Name()
			described = append(described, m.Interface+" "+name)
			if i >= len(r.held) {
				continue
			}
			s := r.held[i]
			if iface, _ := n.recorded(s); m.Interface != iface || !bytes.Equal(m.Raw, zeroed(s.wire)) || m.Time.Sub(s.time).Abs() >= time.Millisecond {
				t.Errorf("message %d of the file of the %s of %s for %s is %s %s at %s, want %s %s", i+1, n.sender, r.ref, r.start, m.Interface, name, m.Time, iface, s)
			}
			sawKeys = sawKeys || bytes.Contains(m.Raw, []byte(`ck="000000`))
			sawStamped = sawStamped || s.stamped
		}
		if len(f.Session.Messages) != len(r.held) {
			t.Errorf("the file of the %s of %s for %s holds %d messages, want %d:\n%s\nwant\n%s", n.sender, r.ref, r.start,
				len(f.Session.Messages), len(r.held), strings.Join(described, "\n"), strings.Join(expect, "\n"))
		}
	}
	for key := range byKey {
		t.Errorf("a file of the %s that no request of a traced user started: %s", n.sender, key)
	}
	if !sawKeys {
		t.Errorf("no file of the %s holds the 401 of IMS AKA with its keys as zeros", n.sender)
	}
	if !sawStamped {
		t.Errorf("no file of the %s holds a request whose wire differs from the message", n.sender)
	}
}

// orderTies puts the messages of held that the node took at the very
// same time in the order in which the file holds them: nothing tells
// which of them crossed the wire first. The others keep their places.
func orderTies(held []seen, file []tracefile.Message) {
	for i := 0; i < min(len(held), len(file)); i++ {
		for j := i; j < len(held) && held[j].time.Equal(held[i].time); j++ {
			if held[j].sent == (file[i].Initiator.Type != "") && bytes.Equal(file[i].Raw, zeroed(held[j].wire)) {
				held[i], held[j] = held[j], held[i]
				break
			}
		}
	}
}

// TestOrderTiesMovesOnlyMessagesOfOneTime: two messages of the same time
// follow the file, and two of different times stay in the order of time,
// so that a file that swaps those still fails the comparison.
func TestOrderTiesMovesOnlyMessagesOfOneTime(t *testing.T) {
	at := time.Now().Round(0)
	file := []tracefile.Message{{Raw: []byte("200")}, {Raw: []byte("CANCEL")}}
	for _, tc := range []struct {
		name  string
		apart time.Duration
		first string
	}{
		{"the same time", 0, "200"},
		{"a nanosecond apart", time.Nanosecond, "CANCEL"},
	} {
		held := []seen{{time: at, wire: []byte("CANCEL")}, {time: at.Add(tc.apart), wire: []byte("200")}}
		orderTies(held, file)
		if got := string(held[0].wire); got != tc.first {
			t.Errorf("%s: %s comes first, want %s", tc.name, got, tc.first)
		}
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
// P-CSCF and the S-CSCF, which count in reg, have sent a file for every
// recording that they started, so that no other file is still to come.
// It gives the files by their SenderType.
func awaitFiles(t *testing.T, collector *tce.TCE, targets map[string]tracefile.TraceReference, want int, reg *metrics.Registry) map[string][]tracefile.File {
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
		n := 0
		for line := range strings.Lines(b.String()) {
			for _, role := range []string{"pcscf", "scscf"} {
				if v, ok := strings.CutPrefix(line, name+`{role="`+role+`"} `); ok {
					c, err := strconv.Atoi(strings.TrimSpace(v))
					if err != nil {
						t.Fatal(err)
					}
					n += c
				}
			}
		}
		return n
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		started, sent := count("ims_trace_recordings_started_total"), count("ims_trace_files_sent_total")
		if files := read(); len(files) >= want && sent == started {
			bySender := map[string][]tracefile.File{}
			for _, f := range files {
				bySender[f.SenderType] = append(bySender[f.SenderType], f)
			}
			return bySender
		}
		if time.Now().After(deadline) {
			t.Fatalf("after 30s the TCE holds %d files, want %d; the CSCFs started %d recordings and sent %d files", len(read()), want, started, sent)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
