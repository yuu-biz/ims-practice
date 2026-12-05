package scscf

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/netip"
	"os"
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
	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/metrics"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/sipdns"
	"github.com/yuu-biz/ims-practice/internal/tce"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/trace/recorder"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The tests of this file have the S-CSCF trace its users, and read the
// files that a TCE of internal/tce takes from it. A recording that has
// ended goes to the TCE T4 after its end, at the next round of the
// sweep, so each file takes some 6 seconds to come, and the tests run in
// parallel. The next hops, the application servers and the P-CSCF that
// sends the requests of the user are stacks on the loopback, and every
// message of the S-CSCF is kept as it crossed the wire, so that a test
// works out what each file must hold from what the S-CSCF sent and
// received.

const (
	impi2 = "001010000000002@" + domain
	impu2 = "sip:001010000000002@" + domain
	// mmtelHost is a B2BUA, as the MMTel AS is, which gives each leg a
	// Call-ID of its own.
	mmtelHost = "mmtel." + domain
	mmtelURI  = "sip:" + mmtelHost + ":5060"
)

var (
	aliceTrace = tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 6, 1}}
	bobTrace   = tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 6, 2}}
)

// onTheWire keeps every message of the S-CSCF, as the transport handed it to
// the observers: the Wire of each is the slice that the recorder and the
// copy to a HEP collector share.
type onTheWire struct {
	mu  sync.Mutex
	all []sip.Capture
}

func (w *onTheWire) observe(c sip.Capture) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.all = append(w.all, c)
}

// of are the messages of callID from the request start on, in the order
// of the wire, but those to and from a node at one of skip.
func (w *onTheWire) of(callID string, start time.Time, skip ...netip.AddrPort) []sip.Capture {
	w.mu.Lock()
	defer w.mu.Unlock()
	var held []sip.Capture
	for _, c := range w.all {
		if c.Message.Get("Call-ID") != callID || c.Time.Before(start) || slices.ContainsFunc(skip, func(at netip.AddrPort) bool { return otherEnd(c) == at }) {
			continue
		}
		held = append(held, c)
	}
	slices.SortStableFunc(held, func(a, b sip.Capture) int { return a.Time.Compare(b.Time) })
	return held
}

// first is the first request without a To tag of callID that the
// S-CSCF received.
func (w *onTheWire) first(t *testing.T, callID string) sip.Capture {
	t.Helper()
	held := w.of(callID, time.Time{})
	for _, c := range held {
		if !c.Sent && c.Message.IsRequest() && !ims.IsInDialog(c.Message) {
			return c
		}
	}
	t.Fatalf("the S-CSCF received no request of %s", callID)
	return sip.Capture{}
}

// otherEnd is the node at the other end of c by the port that it listens
// on: the top Via names it for a received request and a sent response,
// since over TCP the peer may be a port of the moment.
func otherEnd(c sip.Capture) netip.AddrPort {
	at := c.Source
	if c.Sent {
		at = c.Destination
	}
	if c.Message.IsRequest() != c.Sent {
		if v, err := sip.ParseVia(c.Message.Get("Via")); err == nil {
			if sentBy, err := netip.ParseAddrPort(v.SentBy()); err == nil {
				at = sentBy
			}
		}
	}
	return at
}

// forEachStore runs f with each store that the recordings may be kept
// in: a kvstore.MemoryStore, and Valkey when KVSTORE_VALKEY_ADDR names a
// server, as for the tests of the adapters.
func forEachStore(t *testing.T, f func(t *testing.T, kv kvstore.Store)) {
	t.Run("Memory", func(t *testing.T) {
		t.Parallel()
		f(t, kvstore.NewMemoryStore(nil))
	})
	if addr := os.Getenv("KVSTORE_VALKEY_ADDR"); addr != "" {
		t.Run("Valkey", func(t *testing.T) {
			t.Parallel()
			v := kvstore.NewValkey(kvstore.ValkeyConfig{Address: addr})
			t.Cleanup(v.Close)
			f(t, v)
		})
	}
}

// literals is fakeResolver for the URIs that name an address too, such
// as the contacts in a dialog.
type literals struct{ fakeResolver }

func (r literals) Locate(ctx context.Context, host string, port int, transport sip.Transport) ([]sip.Destination, error) {
	if addr, err := netip.ParseAddr(host); err == nil {
		return []sip.Destination{{Transport: sip.UDP, Addr: netip.AddrPortFrom(addr, uint16(port))}}, nil
	}
	return r.fakeResolver.Locate(ctx, host, port, transport)
}

// tracing is an S-CSCF that records for its Trace Sessions, with a TCE
// that takes the files. The I-CSCF of the home domain and the P-CSCF of
// the Path answer 200 unless a test has the I-CSCF do otherwise.
type tracing struct {
	*harness
	kv       kvstore.Store
	kvcfg    kvjson.Config
	sessions *trace.Sessions
	tce      *tce.TCE
	ftpPort  uint16
	metrics  *metrics.Registry
	wire     *onTheWire
	resolver literals
	icscf    *sip.Stack
	pcscf    *sip.Stack
	// atICSCF, when set, handles what reaches the I-CSCF. A test sets it
	// while the stack of the I-CSCF, which reads it, is running.
	atICSCF atomic.Pointer[func(st *sip.ServerTransaction)]
}

// newTracing starts an S-CSCF configured as cfg says that keeps its
// recordings in kv, with the users subs, the first of them alice with a
// tel URI, the criteria for every user, and the hosts besides the
// I-CSCF and the P-CSCF.
func newTracing(t *testing.T, kv kvstore.Store, cfg Config, criteria []ifc.InitialFilterCriteria, hosts map[string]netip.AddrPort, subs ...hss.Subscription) *tracing {
	t.Helper()
	tr := &tracing{kv: kv, kvcfg: kvjson.Config{Prefix: "scscf-test:" + rand.Text() + ":"}, metrics: metrics.NewRegistry(), wire: &onTheWire{}}
	tr.sessions = trace.New(kv, tr.kvcfg, trace.SCSCF)
	collector, err := tce.New(t.TempDir(), quiet())
	if err != nil {
		t.Fatal(err)
	}
	tr.tce = collector
	files := collector.FTPServer("trace", "test-password-trace", ftp.PortRange{})
	files.Log = quiet()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go files.Serve(l)
	t.Cleanup(func() { files.Close() })
	tr.ftpPort = uint16(l.Addr().(*net.TCPAddr).Port)

	answer := func(st *sip.ServerTransaction) { st.Respond(sip.NewResponse(st.Request, 200, sip.NewTag())) }
	tr.icscf = newStack(t, func(st *sip.ServerTransaction) {
		if handle := tr.atICSCF.Load(); handle != nil {
			(*handle)(st)
			return
		}
		answer(st)
	})
	tr.pcscf = newStack(t, answer)
	tr.resolver = literals{fakeResolver{hosts: map[string]netip.AddrPort{domain: tr.icscf.LocalAddr(), "pcscf." + domain: tr.pcscf.LocalAddr()}}}
	for host, at := range hosts {
		tr.resolver.hosts[host] = at
	}
	cfg.Metrics = tr.metrics
	cfg.TraceSessions = tr.sessions
	cfg.Recording = tr.recording(kv)
	if len(subs) == 0 {
		subs = []hss.Subscription{{PrivateIdentity: impi, PublicIdentities: []string{impu, telURI}, Password: password}}
	}
	tr.harness = newObservedHarness(t, cfg, tr.resolver, hssProfile(criteria...), tr.wire.observe, subs...)
	tr.resolver.hosts["scscf."+domain] = tr.scscf.LocalAddr()
	return tr
}

// recording is what an instance of the S-CSCF of tr records with: kv,
// which is the store of tr as that instance sees it.
func (tr *tracing) recording(kv kvstore.Store) *recorder.Config {
	return &recorder.Config{SenderName: "scscf", Instance: "test", Store: kv, KV: tr.kvcfg,
		FTPUser: "trace", FTPPassword: "test-password-trace", FTPPort: tr.ftpPort}
}

// activate has the S-CSCF trace identity under ref.
func (tr *tracing) activate(t *testing.T, ref tracefile.TraceReference, identity string) {
	t.Helper()
	p := traceOf()
	p.TraceTarget.TraceTargetValueList = []string{identity}
	p.TraceCollectionEntityIPAddress = netip.MustParseAddr("127.0.0.1")
	if _, _, err := tr.sessions.Activate(t.Context(), ref, p); err != nil {
		t.Fatal(err)
	}
}

// count is the counter name of the S-CSCF with the labels after its
// role, such as `reason="unclassified"`, in reg.
func count(t *testing.T, reg *metrics.Registry, name, labels string) float64 {
	t.Helper()
	var b bytes.Buffer
	if err := reg.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	want := name + `{role="scscf"} `
	if labels != "" {
		want = name + `{role="scscf",` + labels + `} `
	}
	for line := range strings.Lines(b.String()) {
		if v, ok := strings.CutPrefix(line, want); ok {
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil {
				t.Fatal(err)
			}
			return f
		}
	}
	return 0
}

// files waits until the TCE holds n files of ref, and gives them by
// their Trace Recording Session Reference, each as tracefile.Decode
// reads it.
func (tr *tracing) files(t *testing.T, ref tracefile.TraceReference, n int, within time.Duration) []tracefile.File {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		list, err := tr.tce.Files(ref)
		if err != nil {
			t.Fatal(err)
		}
		if len(list.Files) >= n {
			var files []tracefile.File
			for _, s := range list.Files {
				if s.SenderType != "SCSCF" || s.SenderName != "scscf" {
					t.Errorf("%s: sent by %s %s, want SCSCF scscf", s.FileName, s.SenderType, s.SenderName)
				}
				b, err := tr.tce.Read(ref, s.FileName)
				if err != nil {
					t.Fatal(err)
				}
				f, err := tracefile.Decode(b)
				if err != nil {
					t.Fatalf("%s: %v", s.FileName, err)
				}
				files = append(files, f)
			}
			slices.SortFunc(files, func(a, b tracefile.File) int { return int(a.Session.Reference) - int(b.Session.Reference) })
			return files
		}
		if time.Now().After(deadline) {
			t.Fatalf("the TCE holds %d files of %s after %v, want %d", len(list.Files), ref, within, n)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// keys matches the values of ck and ik, which a file holds as zeros.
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

// holds checks that f holds want, the messages as they crossed the wire,
// all on Mw, in that order, with their bytes and their time.
func holds(t *testing.T, f tracefile.File, want []sip.Capture) {
	t.Helper()
	describe := func(raw []byte) string {
		m, err := sip.Parse(raw)
		if err != nil {
			return err.Error()
		}
		if m.IsRequest() {
			return string(m.Method)
		}
		return strconv.Itoa(m.StatusCode) + " " + m.Get("CSeq")
	}
	var got, wanted []string
	for _, m := range f.Session.Messages {
		got = append(got, m.Interface+" "+describe(m.Raw))
	}
	for _, c := range want {
		wanted = append(wanted, "Mw "+describe(c.Wire))
	}
	if !slices.Equal(got, wanted) {
		t.Fatalf("the file of %s %04X holds\n%s\nwant\n%s", f.Session.TraceReference, f.Session.Reference, strings.Join(got, "\n"), strings.Join(wanted, "\n"))
	}
	for i, m := range f.Session.Messages {
		if c := want[i]; !bytes.Equal(m.Raw, zeroed(c.Wire)) || m.Time.Sub(c.Time).Abs() >= time.Millisecond {
			t.Errorf("message %d of the file of %s %04X is\n%s\nat %s, want\n%s\nat %s", i+1, f.Session.TraceReference, f.Session.Reference, m.Raw, m.Time, zeroed(c.Wire), c.Time)
		}
	}
}

// messageTo is a MESSAGE of the user of from to requestURI as the node
// in front of the S-CSCF passes it on, with route on top.
func messageTo(from, requestURI, route string) *sip.Message {
	m := newRequest(sip.MESSAGE, requestURI, route, from)
	m.Set("From", "<"+from+">;tag="+sip.NewTag())
	if route == "" {
		m.Remove("Route")
	}
	m.Add("Content-Type", "text/plain")
	m.Body = []byte("hello")
	return m
}

// messageCriterion sends the MESSAGEs that the user sends to server.
func messageCriterion(server string) ifc.InitialFilterCriteria {
	originating := ifc.OriginatingRegistered
	return ifc.InitialFilterCriteria{
		TriggerPoint: &ifc.TriggerPoint{ConditionTypeCNF: true, SPT: []ifc.SPT{
			{Group: []int{0}, Method: "MESSAGE"},
			{Group: []int{1}, SessionCase: &originating},
		}},
		ApplicationServer: ifc.ApplicationServer{ServerName: server, DefaultHandling: ifc.SessionTerminated},
	}
}

// TestTheSCSCFRecordsWhomItServes: the S-CSCF starts a recording for a
// REGISTER when its To names the traced user, for an originating request
// when the user is the one it serves it for, and for a terminating
// request when its Request-URI names the user. The user that a request
// only goes to starts nothing. Each recording holds the messages of its
// request on Mw, from the request to the final response, and each
// REGISTER of a registration is a recording of its own.
func TestTheSCSCFRecordsWhomItServes(t *testing.T) {
	t.Parallel()
	tr := newTracing(t, kvstore.NewMemoryStore(nil), Config{}, nil, nil)
	other := "sip:" + sip.NewTag() + "@" + domain
	tr.activate(t, bobTrace, other)
	callID := sip.NewCallID()
	tr.registerUser(callID)
	toOther := messageTo(impu, other, orig)
	if r := tr.send(toOther); r.StatusCode != 200 {
		t.Fatalf("the MESSAGE to the other user got %d", r.StatusCode)
	}
	if got := count(t, tr.metrics, "ims_trace_recordings_started_total", ""); got != 0 {
		t.Errorf("recordings started = %v for requests that serve no traced user, want 0", got)
	}

	tr.activate(t, aliceTrace, impu)
	registration := sip.NewCallID()
	tr.registerUser(registration)
	sent := messageTo(impu, other, orig)
	if r := tr.send(sent); r.StatusCode != 200 {
		t.Fatalf("the MESSAGE of the user got %d", r.StatusCode)
	}
	received := messageTo(other, impu, "")
	if r := tr.send(received); r.StatusCode != 200 {
		t.Fatalf("the MESSAGE to the user got %d", r.StatusCode)
	}
	files := tr.files(t, aliceTrace, 4, 15*time.Second)
	var first, second []sip.Capture
	for _, c := range tr.wire.of(registration, time.Time{}) {
		if cseq, _ := sip.ParseCSeq(c.Message.Get("CSeq")); cseq.Number == 1 {
			first = append(first, c)
		} else {
			second = append(second, c)
		}
	}
	holds(t, files[0], first)
	holds(t, files[1], second)
	holds(t, files[2], tr.wire.of(sent.Get("Call-ID"), time.Time{}))
	holds(t, files[3], tr.wire.of(received.Get("Call-ID"), time.Time{}))
	if got := count(t, tr.metrics, "ims_trace_recordings_started_total", ""); got != 4 {
		t.Errorf("recordings started = %v, want 4", got)
	}
	// The TCE holds a file before its 226 reaches the S-CSCF, which
	// counts the file only once it has read the 226.
	if !came(5*time.Second, func() bool { return count(t, tr.metrics, "ims_trace_files_sent_total", "") == 4 }) {
		t.Errorf("files that the TCE took with 226 = %v after 5s, want 4", count(t, tr.metrics, "ims_trace_files_sent_total", ""))
	}
}

// b2bua is an application server that answers each request with one of
// its own on another Call-ID, as the MMTel AS does: it sends the new leg
// to the S-CSCF with the Route that the S-CSCF gave it, its original
// dialog identifier with it, and answers the first leg with the final
// status of the second. It reports the Call-ID of each new leg.
func b2bua(t *testing.T, scscf netip.AddrPort) (*sip.Stack, <-chan string) {
	t.Helper()
	return b2buaNaming(t, scscf, "")
}

// b2buaNaming is b2bua with sentBy in the Via of what the server sends,
// another address at which it listens; empty means the address of its
// stack.
func b2buaNaming(t *testing.T, scscf netip.AddrPort, sentBy string) (*sip.Stack, <-chan string) {
	t.Helper()
	legs := make(chan string, 4)
	var as *sip.Stack
	tr, err := sip.Listen("127.0.0.1:0", quiet())
	if err != nil {
		t.Fatal(err)
	}
	if sentBy == "" {
		sentBy = tr.LocalAddr().String()
	}
	as, err = sip.NewStack(tr, sip.Config{SentBy: sentBy, OnRequest: func(st *sip.ServerTransaction) {
		in := st.Request
		routes := in.GetAll("Route")
		leg := &sip.Message{Method: in.Method, RequestURI: in.RequestURI}
		leg.Add("Max-Forwards", "70")
		leg.Add("Route", routes[len(routes)-1])
		from, _ := sip.ParseNameAddr(in.Get("From"))
		from.Params.Set("tag", sip.NewTag())
		leg.Add("From", from.String())
		leg.Add("To", in.Get("To"))
		leg.Add("Call-ID", sip.NewCallID())
		leg.Add("CSeq", "1 "+string(in.Method))
		leg.Add("P-Asserted-Identity", in.Get("P-Asserted-Identity"))
		leg.Add("Content-Type", in.Get("Content-Type"))
		leg.Body = in.Body
		legs <- leg.Get("Call-ID")
		status := 500
		if ct, err := as.SendRequest(leg, sip.Destination{Transport: sip.UDP, Addr: scscf}); err == nil {
			for r := range ct.Responses() {
				status = r.StatusCode
			}
		}
		st.Respond(sip.NewResponse(in, status, sip.NewTag()))
	}}, quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(as.Close)
	return as, legs
}

// TestARequestBackFromAnApplicationServerStaysInItsRecording: an
// application server that proxies a MESSAGE of the traced user sends it
// back to the S-CSCF on the same Call-ID, with the same CSeq. The S-CSCF
// serves it for the user of the original dialog, and it starts no
// recording of its own: the one that its first copy started takes it.
// That recording holds the messages on Mw and none on ISC.
func TestARequestBackFromAnApplicationServerStaysInItsRecording(t *testing.T) {
	t.Parallel()
	tr := newTracing(t, kvstore.NewMemoryStore(nil), Config{}, []ifc.InitialFilterCriteria{messageCriterion(asURI)}, nil)
	as := newProxyAS(t, asHost, "")
	scscfAt := tr.scscf.LocalAddr()
	as.scscf.Store(&scscfAt)
	tr.resolver.hosts[asHost] = as.stack.LocalAddr()
	tr.registerUser(sip.NewCallID())
	tr.activate(t, aliceTrace, impu)
	m := messageTo(impu, impu2, orig)
	if r := tr.send(m); r.StatusCode != 200 {
		t.Fatalf("the MESSAGE got %d", r.StatusCode)
	}
	all := tr.wire.of(m.Get("Call-ID"), time.Time{})
	f := tr.files(t, aliceTrace, 1, 15*time.Second)[0]
	held := tr.wire.of(m.Get("Call-ID"), time.Time{}, as.stack.LocalAddr())
	if len(held) == len(all) {
		t.Fatalf("no message of the call crossed ISC: %d messages", len(all))
	}
	holds(t, f, held)
	if got := count(t, tr.metrics, "ims_trace_recordings_started_total", ""); got != 1 {
		t.Errorf("recordings started = %v, want 1", got)
	}
}

// TestTheLegsOfAB2BUAAreRecordingsApart: an application server that
// gives its leg a Call-ID of its own makes two recordings of one
// MESSAGE, with Trace Recording Session References of their own. The
// leg that comes back from the server over ISC starts the second
// recording, for the user of the original dialog, and is not in it; the
// MESSAGE that the S-CSCF sends on is. The MESSAGE is too large for UDP
// (RFC 3261 18.1.1), so the server sends its leg over TCP, from a port
// of the moment, and the S-CSCF tells the server by the top Via.
func TestTheLegsOfAB2BUAAreRecordingsApart(t *testing.T) {
	t.Parallel()
	tr := newTracing(t, kvstore.NewMemoryStore(nil), Config{}, []ifc.InitialFilterCriteria{messageCriterion(mmtelURI)}, nil)
	as, legs := b2bua(t, tr.scscf.LocalAddr())
	tr.resolver.hosts[mmtelHost] = as.LocalAddr()
	tr.registerUser(sip.NewCallID())
	tr.activate(t, aliceTrace, impu)
	m := messageTo(impu, impu2, orig)
	m.Body = bytes.Repeat([]byte("large "), 300)
	if r := tr.send(m); r.StatusCode != 200 {
		t.Fatalf("the MESSAGE got %d", r.StatusCode)
	}
	leg := <-legs
	files := tr.files(t, aliceTrace, 2, 15*time.Second)
	holds(t, files[0], tr.wire.of(m.Get("Call-ID"), time.Time{}, as.LocalAddr()))
	held := tr.wire.of(leg, time.Time{}, as.LocalAddr())
	holds(t, files[1], held)
	if c := tr.wire.first(t, leg); c.Transport != sip.TCP || c.Source == as.LocalAddr() {
		t.Errorf("the leg of the server came over %s from %s, want TCP from a port of the moment", c.Transport, c.Source)
	}
	if files[0].Session.Reference == files[1].Session.Reference {
		t.Errorf("both recordings have the Trace Recording Session Reference %04X", files[0].Session.Reference)
	}
}

// registerAs registers the user privateID with publicID, as registerUser
// does for the user of the harness.
func (tr *tracing) registerAs(t *testing.T, privateID, publicID, pass string) {
	t.Helper()
	register := func(cseq int, authorization string) *sip.Message {
		m := &sip.Message{Method: sip.REGISTER, RequestURI: "sip:" + domain}
		m.Add("Max-Forwards", "70")
		m.Add("From", "<"+publicID+">;tag="+sip.NewTag())
		m.Add("To", "<"+publicID+">")
		m.Add("Call-ID", "registration-of-"+privateID)
		m.Add("CSeq", strconv.Itoa(cseq)+" REGISTER")
		m.Add("Contact", "<"+strings.Replace(publicID, domain, "192.0.2.20:5060", 1)+">;expires=600000")
		m.Add("Path", "<sip:term@pcscf."+domain+":5060;lr>")
		m.Add("Authorization", authorization)
		return tr.send(m)
	}
	r := register(1, `Digest username="`+privateID+`", realm="`+domain+`", nonce="", uri="sip:`+domain+`", response=""`)
	ch, err := sip.ParseChallenge(r.Get("WWW-Authenticate"))
	if err != nil {
		t.Fatal(err)
	}
	c := sip.Credentials{Username: privateID, Realm: ch.Realm, Nonce: ch.Nonce, URI: "sip:" + domain,
		Algorithm: "MD5", CNonce: "0a4f113b", QOP: "auth", NC: "00000001"}
	if c.Response, err = sip.DigestResponse(sip.HA1(c.Algorithm, privateID, ch.Realm, pass), sip.REGISTER, c); err != nil {
		t.Fatal(err)
	}
	c.AuthParams.Set("integrity-protected", `"ip-assoc-pending"`)
	if r := register(2, c.String()); r.StatusCode != 200 {
		t.Fatalf("the registration of %s got %d", publicID, r.StatusCode)
	}
}

// TestBothUsersOfACallAtOneSCSCF: the I-CSCF sends the request of a user
// to the S-CSCF again, for the user it is for, as when both users have
// this S-CSCF. A call of the traced user to herself is one recording,
// which both legs of the S-CSCF are in. A call between two users that
// two Trace Sessions trace is a recording of each, each in a file of its
// Trace Session: the one of the caller from her request on, the one of
// the callee from the request that the S-CSCF serves for him on.
func TestBothUsersOfACallAtOneSCSCF(t *testing.T) {
	t.Parallel()
	tr := newTracing(t, kvstore.NewMemoryStore(nil), Config{}, nil, nil,
		hss.Subscription{PrivateIdentity: impi, PublicIdentities: []string{impu, telURI}, Password: password},
		hss.Subscription{PrivateIdentity: impi2, PublicIdentities: []string{impu2}, Password: "test-password-2"})
	scscfAt := tr.scscf.LocalAddr()
	handle := func(st *sip.ServerTransaction) {
		out := st.Request.Clone()
		if err := sip.DecrementMaxForwards(out); err != nil {
			st.Respond(sip.NewResponse(st.Request, 483, sip.NewTag()))
			return
		}
		final, err := st.ProxyWith(out, nil, sip.Destination{Transport: sip.UDP, Addr: scscfAt})
		ims.Finish(st, final, err)
	}
	tr.atICSCF.Store(&handle)
	tr.registerUser(sip.NewCallID())
	tr.registerAs(t, impi2, impu2, "test-password-2")
	tr.activate(t, aliceTrace, impu)
	tr.activate(t, bobTrace, impu2)

	toHerself := messageTo(impu, impu, orig)
	if r := tr.send(toHerself); r.StatusCode != 200 {
		t.Fatalf("the MESSAGE to herself got %d", r.StatusCode)
	}
	toBob := messageTo(impu, impu2, orig)
	if r := tr.send(toBob); r.StatusCode != 200 {
		t.Fatalf("the MESSAGE to bob got %d", r.StatusCode)
	}
	alice := tr.files(t, aliceTrace, 2, 15*time.Second)
	holds(t, alice[0], tr.wire.of(toHerself.Get("Call-ID"), time.Time{}))
	holds(t, alice[1], tr.wire.of(toBob.Get("Call-ID"), time.Time{}))
	var terminating sip.Capture
	for _, c := range tr.wire.of(toBob.Get("Call-ID"), time.Time{}) {
		if !c.Sent && c.Message.IsRequest() && otherEnd(c) == tr.icscf.LocalAddr() {
			terminating = c
		}
	}
	bob := tr.files(t, bobTrace, 1, 15*time.Second)
	holds(t, bob[0], tr.wire.of(toBob.Get("Call-ID"), terminating.Time))
	if got := count(t, tr.metrics, "ims_trace_recordings_started_total", ""); got != 3 {
		t.Errorf("recordings started = %v, want 3", got)
	}
}

// TestTheKeysOfIMSAKAAreZerosInTheFile: the 401 that the S-CSCF sends
// on Mw carries CK and IK for the P-CSCF in WWW-Authenticate. The file
// holds their values as zeros of the same length (TS 32.423 4.1), and
// the message that the other observers of the transport see, such as the
// copy to a HEP collector, keeps them.
func TestTheKeysOfIMSAKAAreZerosInTheFile(t *testing.T) {
	t.Parallel()
	tr := newTracing(t, kvstore.NewMemoryStore(nil), Config{}, nil, nil,
		hss.Subscription{PrivateIdentity: impi, PublicIdentities: []string{impu}, AKA: &hss.AKACredentials{Secret: testSet1}})
	tr.activate(t, aliceTrace, impu)
	callID := sip.NewCallID()
	ch := akaChallenge(t, tr.register(callID, 1, 600000, akaInitial))
	ik, ck, ok := ch.Keys()
	if !ok || strings.Trim(ik, "0") == "" || strings.Trim(ck, "0") == "" {
		t.Fatalf("the 401 carries ik %q and ck %q, want both", ik, ck)
	}
	f := tr.files(t, aliceTrace, 1, 15*time.Second)[0]
	held := tr.wire.of(callID, time.Time{})
	holds(t, f, held)
	challenge := held[len(held)-1]
	if challenge.Message.StatusCode != 401 {
		t.Fatalf("the last message of the REGISTER is %d, want the 401", challenge.Message.StatusCode)
	}
	raw := f.Session.Messages[len(f.Session.Messages)-1].Raw
	if !bytes.Contains(raw, []byte(`ck="`+strings.Repeat("0", len(ck))+`"`)) || !bytes.Contains(raw, []byte(`ik="`+strings.Repeat("0", len(ik))+`"`)) {
		t.Errorf("the 401 in the file is\n%s\nwant ck and ik as zeros", raw)
	}
	if !bytes.Contains(challenge.Wire, []byte(`ck="`+ck+`"`)) || !bytes.Contains(challenge.Wire, []byte(`ik="`+ik+`"`)) {
		t.Errorf("the 401 that the other observers saw is now\n%s\nwant ck %s and ik %s", challenge.Wire, ck, ik)
	}
}

// failingKV is a store whose operations fail where fail says, as when the
// store cannot be reached: from the operation on once crash is set.
type failingKV struct {
	kvstore.Store
	fail func(op, key string) bool
	// crash keeps every operation failing once one has.
	crash   bool
	mu      sync.Mutex
	crashed bool
}

func (s *failingKV) fails(op, key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.crashed {
		return true
	}
	if !s.fail(op, key) {
		return false
	}
	s.crashed = s.crash
	return true
}

func (s *failingKV) hasCrashed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.crashed
}

func (s *failingKV) Get(ctx context.Context, key string) (kvstore.Item, error) {
	if s.fails("Get", key) {
		return kvstore.Item{}, errUnreachable
	}
	return s.Store.Get(ctx, key)
}

func (s *failingKV) Put(ctx context.Context, key string, v []byte, ttl time.Duration) (string, error) {
	if s.fails("Put", key) {
		return "", errUnreachable
	}
	return s.Store.Put(ctx, key, v, ttl)
}

func (s *failingKV) CompareAndSwap(ctx context.Context, key, version string, v []byte, ttl time.Duration) (string, error) {
	if s.fails("CompareAndSwap", key) {
		return "", errUnreachable
	}
	return s.Store.CompareAndSwap(ctx, key, version, v, ttl)
}

func (s *failingKV) Delete(ctx context.Context, key string) error {
	if s.fails("Delete", key) {
		return errUnreachable
	}
	return s.Store.Delete(ctx, key)
}

func (s *failingKV) CompareAndDelete(ctx context.Context, key, version string) error {
	if s.fails("CompareAndDelete", key) {
		return errUnreachable
	}
	return s.Store.CompareAndDelete(ctx, key, version)
}

func (s *failingKV) Schedule(ctx context.Context, index, member string, at time.Time) error {
	if s.fails("Schedule", index) {
		return errUnreachable
	}
	return s.Store.Schedule(ctx, index, member, at)
}

func (s *failingKV) Unschedule(ctx context.Context, index, member string) error {
	if s.fails("Unschedule", index) {
		return errUnreachable
	}
	return s.Store.Unschedule(ctx, index, member)
}

func (s *failingKV) ClaimDue(ctx context.Context, index string, now time.Time, lease time.Duration, limit int) ([]kvstore.Claim, error) {
	if s.fails("ClaimDue", index) {
		return nil, errUnreachable
	}
	return s.Store.ClaimDue(ctx, index, now, lease, limit)
}

func (s *failingKV) Done(ctx context.Context, c kvstore.Claim) error {
	if s.fails("Done", c.Index) {
		return errUnreachable
	}
	return s.Store.Done(ctx, c)
}

func (s *failingKV) AddToIndex(ctx context.Context, index, member string) error {
	if s.fails("AddToIndex", index) {
		return errUnreachable
	}
	return s.Store.AddToIndex(ctx, index, member)
}

func (s *failingKV) RemoveFromIndex(ctx context.Context, index, member string) error {
	if s.fails("RemoveFromIndex", index) {
		return errUnreachable
	}
	return s.Store.RemoveFromIndex(ctx, index, member)
}

func (s *failingKV) MembersAfter(ctx context.Context, index, after string, limit int) ([]string, error) {
	if s.fails("MembersAfter", index) {
		return nil, errUnreachable
	}
	return s.Store.MembersAfter(ctx, index, after, limit)
}

// TestTheSCSCFTellsTheInterfaceByTheNodeAtTheOtherEnd: a MESSAGE of the
// traced user to another network leaves through the IBCF of the
// configuration, and the recording holds the messages on Mw with the
// P-CSCF and none on Mx. A message whose node the S-CSCF cannot tell,
// here since the store fails to say whether the I-CSCF is an application
// server, is in no recording, and is counted.
func TestTheSCSCFTellsTheInterfaceByTheNodeAtTheOtherEnd(t *testing.T) {
	t.Parallel()
	ibcf := newStack(t, func(st *sip.ServerTransaction) { st.Respond(sip.NewResponse(st.Request, 200, sip.NewTag())) })
	var icscf atomic.Pointer[string]
	kv := &failingKV{Store: kvstore.NewMemoryStore(nil), fail: func(op, key string) bool {
		at := icscf.Load()
		return op == "Get" && at != nil && strings.HasSuffix(key, ":trace-application-server:"+kvjson.Member(*at))
	}}
	tr := newTracing(t, kv, Config{IBCF: sip.URI{Scheme: "sip", Host: "ibcf." + domain, Port: 5060}}, nil,
		map[string]netip.AddrPort{"ibcf." + domain: ibcf.LocalAddr()})
	tr.registerUser(sip.NewCallID())
	tr.activate(t, aliceTrace, impu)

	away := messageTo(impu, "sip:bob@"+peerDomain, orig)
	if r := tr.send(away); r.StatusCode != 200 {
		t.Fatalf("the MESSAGE to another network got %d", r.StatusCode)
	}
	// The transport hands a message that it sends to the observers once it
	// has gone out, so the 200 can reach the P-CSCF before the S-CSCF has
	// observed it.
	var all, held []sip.Capture
	if !came(5*time.Second, func() bool {
		all = tr.wire.of(away.Get("Call-ID"), time.Time{})
		held = tr.wire.of(away.Get("Call-ID"), time.Time{}, ibcf.LocalAddr())
		return len(held) == 2 && len(all) == 4
	}) {
		t.Fatalf("the MESSAGE crossed the S-CSCF in %d messages after 5s, %d of them with the P-CSCF; want 4 and 2", len(all), len(held))
	}
	holds(t, tr.files(t, aliceTrace, 1, 15*time.Second)[0], held)

	at := tr.icscf.LocalAddr().String()
	icscf.Store(&at)
	home := messageTo(impu, impu2, orig)
	if r := tr.send(home); r.StatusCode != 200 {
		t.Fatalf("the MESSAGE in the home network got %d", r.StatusCode)
	}
	holds(t, tr.files(t, aliceTrace, 2, 15*time.Second)[1], tr.wire.of(home.Get("Call-ID"), time.Time{}, tr.icscf.LocalAddr()))
	if got := count(t, tr.metrics, "ims_trace_messages_lost_total", `reason="unclassified"`); got != 2 {
		t.Errorf("messages lost as unclassified = %v, want the MESSAGE to the I-CSCF and its 200", got)
	}
}

// TestAViaThatNamesAHostTellsTheNode: a request that an application
// server sends from a port of the moment, and the response to it, have
// the server at the other end by the host that the top Via names, as
// DNS resolves it. A Via whose host does not resolve tells no
// interface.
func TestAViaThatNamesAHostTellsTheNode(t *testing.T) {
	t.Parallel()
	asAt := netip.MustParseAddrPort("127.0.0.1:5070")
	tr := newTracing(t, kvstore.NewMemoryStore(nil), Config{}, nil, map[string]netip.AddrPort{asHost: asAt})
	tr.role.reachingApplicationServer(sip.URI{Scheme: "sip", Host: asHost, Port: 5070}, quiet())
	capture := func(sent bool, raw string) sip.Capture {
		m, err := sip.Parse([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		c := sip.Capture{Transport: sip.TCP, Sent: sent, Message: m, Wire: []byte(raw), Time: time.Now(),
			Source: netip.MustParseAddrPort("127.0.0.1:40001"), Destination: tr.scscf.LocalAddr()}
		if sent {
			c.Source, c.Destination = c.Destination, c.Source
		}
		return c
	}
	request := func(via string) string {
		return "MESSAGE sip:" + impu2[len("sip:"):] + " SIP/2.0\r\nVia: SIP/2.0/TCP " + via + ";branch=z9hG4bK" + sip.NewTag() +
			"\r\nFrom: <" + impu + ">;tag=1\r\nTo: <" + impu2 + ">\r\nCall-ID: " + sip.NewCallID() + "\r\nCSeq: 1 MESSAGE\r\nContent-Length: 0\r\n\r\n"
	}
	for _, tt := range []struct {
		name string
		c    sip.Capture
		want trace.Interface
		ok   bool
	}{
		{"a request of the server", capture(false, request(asHost+":5070")), isc, true},
		{"the response to it", capture(true, strings.Replace(request(asHost+":5070"), "MESSAGE sip:"+impu2[len("sip:"):], "SIP/2.0 200 OK", 1)), isc, true},
		{"a request of a CSCF", capture(false, request("pcscf."+domain+":5060")), trace.Mw, true},
		{"a host that does not resolve", capture(false, request("nowhere."+domain+":5060")), "", false},
	} {
		got, ok := tr.role.recordedInterface(t.Context(), tt.c)
		if got != tt.want || ok != tt.ok {
			t.Errorf("%s: %q, %v; want %q, %v", tt.name, got, ok, tt.want, tt.ok)
		}
	}
	// The store keeps the address at which the server listens, and that
	// address is at the other end of every message with the server, over
	// UDP and over TCP: as the Via of a request of the server and of the
	// response to it, whatever port of the moment its connection comes
	// from, and as the peer of a request to the server and of its
	// response.
	ofTheServer := request(asAt.String())
	toTheServer := strings.Replace(ofTheServer, "Via: SIP/2.0/TCP "+asAt.String(), "Via: SIP/2.0/TCP "+tr.scscf.LocalAddr().String(), 1)
	ok200 := func(req string) string {
		return strings.Replace(req, "MESSAGE sip:"+impu2[len("sip:"):], "SIP/2.0 200 OK", 1)
	}
	moment := netip.MustParseAddrPort("127.0.0.1:40001")
	for _, transport := range []sip.Transport{sip.UDP, sip.TCP} {
		// The port that a connection of the server comes from; over UDP the
		// server sends from where it listens.
		from := asAt
		if transport == sip.TCP {
			from = moment
		}
		for _, d := range []struct {
			name  string
			sent  bool
			raw   string
			other netip.AddrPort
		}{
			{"a request that the server sends", false, ofTheServer, from},
			{"the response that the S-CSCF sends to it", true, ok200(ofTheServer), from},
			{"a request that the S-CSCF sends to the server", true, toTheServer, asAt},
			{"the response of the server to it", false, ok200(toTheServer), asAt},
		} {
			c := capture(d.sent, strings.ReplaceAll(d.raw, "SIP/2.0/TCP", "SIP/2.0/"+string(transport)))
			c.Transport = transport
			if d.sent {
				c.Destination = d.other
			} else {
				c.Source = d.other
			}
			if got, ok := tr.role.recordedInterface(t.Context(), c); got != isc || !ok {
				t.Errorf("%s over %s: %q, %v; want %q", d.name, transport, got, ok, isc)
			}
		}
	}
	// A sent-by without a port is looked up by the SRV records of its
	// transport, as for a response (RFC 3263 5), and not as the host at
	// the port of SIP, which here has no address.
	tr.role.resolver = srvOnly{host: asHost, at: asAt}
	if got, ok := tr.role.recordedInterface(t.Context(), capture(false, request(asHost))); got != isc || !ok {
		t.Errorf("a request of the server with a sent-by without a port: %q, %v; want %q, true", got, ok, isc)
	}
}

// srvOnly is a resolver that finds host only by its SRV records, when
// it is asked without a port.
type srvOnly struct {
	host string
	at   netip.AddrPort
}

func (r srvOnly) Locate(_ context.Context, host string, port int, _ sip.Transport) ([]sip.Destination, error) {
	if host == r.host && port == 0 {
		return []sip.Destination{{Transport: sip.UDP, Addr: r.at}}, nil
	}
	return nil, errors.New("no address record for " + host)
}

func (srvOnly) ENUM(context.Context, string, string) (string, error) {
	return "", sipdns.ErrNoENUMRecord
}

// TestEveryAnswerOfTheSCSCFReachesTheRecorder: the S-CSCF hands every
// request without a To tag to the recorder before it answers, whichever
// way it answers, so that no hold of its Call-ID runs out. One that it
// answers once it knows the traced user is recorded with its answer.
func TestEveryAnswerOfTheSCSCFReachesTheRecorder(t *testing.T) {
	t.Parallel()
	tr := newTracing(t, kvstore.NewMemoryStore(nil), Config{}, nil, nil)
	tr.registerUser(sip.NewCallID())
	tr.activate(t, aliceTrace, impu)
	subscribe := func(requestURI, accept string) *sip.Message {
		m := newRequest(sip.SUBSCRIBE, requestURI, "<sip:scscf."+domain+":5060;lr>", impu)
		m.Remove("Route")
		m.Add("Event", "reg")
		m.Add("Accept", accept)
		m.Add("Contact", "<sip:pcscf."+domain+":5060>")
		return m
	}
	register := func(to, expires string) *sip.Message {
		m := &sip.Message{Method: sip.REGISTER, RequestURI: "sip:" + domain}
		m.Add("Max-Forwards", "70")
		m.Add("From", "<"+impu+">;tag="+sip.NewTag())
		m.Add("To", to)
		m.Add("Call-ID", sip.NewCallID())
		m.Add("CSeq", "1 REGISTER")
		m.Add("Contact", "<"+ueContact+">;expires="+expires)
		m.Add("Authorization", initial)
		return m
	}
	usedUp := messageTo(impu, impu2, orig)
	usedUp.Set("Max-Forwards", "0")
	noIdentity := messageTo(impu, impu2, orig)
	noIdentity.Remove("P-Asserted-Identity")
	unknownDialog := messageTo(impu, impu2, "<sip:scscf."+domain+":5060;lr;odi=unknown>")
	// An expires parameter that does not read counts as 3600 (RFC 3261
	// 10.2), so the interval that does not read is in Expires.
	traced := register("<"+impu+">", "600000")
	traced.Set("Contact", "<"+ueContact+">")
	traced.Add("Expires", "forever")
	// The identifier names no original dialog, so the S-CSCF takes the
	// node that sent it for no application server.
	server := newStack(t, func(*sip.ServerTransaction) {})
	if ct, err := server.SendRequest(unknownDialog, sip.Destination{Transport: sip.UDP, Addr: tr.scscf.LocalAddr()}); err != nil {
		t.Fatal(err)
	} else if r := lastOf(ct); r == nil || r.StatusCode != 500 {
		t.Errorf("a request back from an application server with an identifier that the S-CSCF did not give got %v, want 500", r)
	}
	// Nor can it tell whom a request back from an application server is
	// for while the store does not give it the original dialog.
	tr.failing.fail("OriginalDialog")
	unread := messageTo(impu, impu2, "<sip:scscf."+domain+":5060;lr;odi=any>")
	if ct, err := server.SendRequest(unread, sip.Destination{Transport: sip.UDP, Addr: tr.scscf.LocalAddr()}); err != nil {
		t.Fatal(err)
	} else if r := lastOf(ct); r == nil || r.StatusCode != 500 {
		t.Errorf("a request back from an application server while the store fails got %v, want 500", r)
	}
	tr.failing.repair()
	for _, tt := range []struct {
		name   string
		m      *sip.Message
		status int
	}{
		{"a REGISTER without a public identity in To", register("<urn:service:sos>", "600000"), 400},
		{"a request with Max-Forwards used up", usedUp, 483},
		{"a request without a served user", noIdentity, 403},
		{"a request for no user", messageTo(impu, "sip:001010000000009@"+domain, ""), 404},
		{"a request to a URI of a scheme that names no user", messageTo(impu, "urn:service:sos", ""), 416},
		{"a SUBSCRIBE that takes no reginfo", subscribe(impu, "text/plain"), 406},
		{"a SUBSCRIBE to no user", subscribe("urn:service:sos", "application/reginfo+xml"), 400},
		{"a REGISTER of the traced user without an expiry that reads", traced, 400},
	} {
		if r := tr.send(tt.m); r.StatusCode != tt.status {
			t.Errorf("%s got %d, want %d", tt.name, r.StatusCode, tt.status)
		}
	}
	node := maintained(t, tr.harness, func() bool { return true })
	if _, err := node.SetAdministrativeState(role, maintenance.AdministrativeStateRequest{AdministrativeState: maintenance.Locked}); err != nil {
		t.Fatal(err)
	}
	if r := tr.send(messageTo(impu, impu2, orig)); r.StatusCode != 503 {
		t.Errorf("a request while the S-CSCF is locked got %d, want 503", r.StatusCode)
	}
	holds(t, tr.files(t, aliceTrace, 1, 15*time.Second)[0], tr.wire.of(traced.Get("Call-ID"), time.Time{}))
	// A hold runs out 5 s after its request came.
	time.Sleep(6 * time.Second)
	if got := count(t, tr.metrics, "ims_trace_messages_lost_total", `reason="hold_expired"`); got != 0 {
		t.Errorf("holds that ran out = %v, want none", got)
	}
}

// farEnd has the I-CSCF of tr stand for the UA of the callee of a call:
// it answers an INVITE with 200 and the Record-Route of the request, and
// a BYE with 200.
func (tr *tracing) farEnd() {
	at := tr.icscf.LocalAddr()
	handle := func(st *sip.ServerTransaction) {
		r := sip.NewResponse(st.Request, 200, sip.NewTag())
		if st.Request.Method == sip.INVITE {
			for _, rr := range st.Request.GetAll("Record-Route") {
				r.Add("Record-Route", rr)
			}
			r.Add("Contact", "<sip:callee@"+at.String()+">")
		}
		st.Respond(r)
	}
	tr.atICSCF.Store(&handle)
}

// inDialog is the request of method that the caller sends within the
// dialog that ok, the 200 to invite, set up (RFC 3261 12.2.1.1).
func inDialog(t *testing.T, invite, ok *sip.Message, method sip.Method, cseq int) *sip.Message {
	t.Helper()
	contact, err := sip.ParseNameAddr(ok.Get("Contact"))
	if err != nil {
		t.Fatal(err)
	}
	m := &sip.Message{Method: method, RequestURI: contact.URI}
	m.Add("Max-Forwards", "70")
	routes := ok.GetAll("Record-Route")
	for i := len(routes) - 1; i >= 0; i-- {
		m.Add("Route", routes[i])
	}
	m.Add("From", invite.Get("From"))
	m.Add("To", ok.Get("To"))
	m.Add("Call-ID", invite.Get("Call-ID"))
	m.Add("CSeq", strconv.Itoa(cseq)+" "+string(method))
	return m
}

// TestTwoInstancesRecordOneCall: two instances of the S-CSCF on one
// store, under one host name, record one call into one file: the INVITE
// and the ACK cross the first, and the BYE that ends the recording the
// second.
func TestTwoInstancesRecordOneCall(t *testing.T) {
	t.Parallel()
	forEachStore(t, func(t *testing.T, kv kvstore.Store) {
		tr := newTracing(t, kv, Config{}, nil, nil)
		tr.farEnd()
		second := metrics.NewRegistry()
		other := anotherInstanceWith(t, tr.harness, func(c *Config) {
			c.Host, c.Metrics, c.Recording = "scscf."+domain, second, tr.recording(kv)
		})
		tr.registerUser(sip.NewCallID())
		tr.activate(t, aliceTrace, impu)

		invite := newRequest(sip.INVITE, impu2, orig, impu)
		invite.Add("Contact", "<"+ueContact+">")
		// The client transaction of an INVITE takes retransmissions of the
		// 2xx for 64*T1 after it (RFC 6026 8.4), so the test reads the 2xx
		// as it comes.
		ct, err := tr.ue.SendRequest(invite, sip.Destination{Transport: sip.UDP, Addr: tr.scscf.LocalAddr()})
		if err != nil {
			t.Fatal(err)
		}
		var ok *sip.Message
		for r := range ct.Responses() {
			if r.StatusCode >= 200 {
				ok = r
				break
			}
		}
		if ok == nil || ok.StatusCode != 200 {
			t.Fatalf("the INVITE got %v, want 200", ok)
		}
		if err := tr.ue.SendACK(inDialog(t, invite, ok, sip.ACK, 1), sip.Destination{Transport: sip.UDP, Addr: tr.scscf.LocalAddr()}); err != nil {
			t.Fatal(err)
		}
		if r := other.send(inDialog(t, invite, ok, sip.BYE, 2)); r.StatusCode != 200 {
			t.Fatalf("the BYE at the second instance got %d", r.StatusCode)
		}
		f := tr.files(t, aliceTrace, 1, 15*time.Second)[0]
		held := tr.wire.of(invite.Get("Call-ID"), time.Time{})
		var at []string
		for _, c := range held {
			if c.Message.Method == sip.BYE && !c.Sent {
				at = append(at, c.Destination.String())
			}
		}
		if !slices.Equal(at, []string{other.scscf.LocalAddr().String()}) {
			t.Fatalf("the BYE reached the S-CSCF at %v, want the second instance alone", at)
		}
		holds(t, f, held)
		started := count(t, tr.metrics, "ims_trace_recordings_started_total", "") + count(t, second, "ims_trace_recordings_started_total", "")
		if started != 1 {
			t.Errorf("the instances started %v recordings, want 1", started)
		}
		// The instance that sent the file counts it once it has read the
		// 226, after the TCE holds the file.
		sent := func() float64 {
			return count(t, tr.metrics, "ims_trace_files_sent_total", "") + count(t, second, "ims_trace_files_sent_total", "")
		}
		if !came(5*time.Second, func() bool { return sent() == 1 }) {
			t.Errorf("the instances sent %v files after 5s, want 1", sent())
		}
	})
}

// TestAnExportThatStoppedIsDoneAgainByAnotherInstance: the instance of
// the S-CSCF that exports a recording stops once the TCE has the file,
// before it has removed the recording from the store. Another instance
// exports the recording again once the claim of the first has run out,
// 30 s on, and the TCE takes the same file again with 226: it holds one
// file, and the store no recording.
func TestAnExportThatStoppedIsDoneAgainByAnotherInstance(t *testing.T) {
	t.Parallel()
	forEachStore(t, func(t *testing.T, kv kvstore.Store) {
		dying := &failingKV{Store: kv, crash: true, fail: func(op, key string) bool {
			return op == "Delete" && strings.Contains(key, ":trace-message:")
		}}
		tr := newTracing(t, dying, Config{}, nil, nil)
		tr.registerUser(sip.NewCallID())
		tr.activate(t, aliceTrace, impu)
		m := messageTo(impu, impu2, orig)
		if r := tr.send(m); r.StatusCode != 200 {
			t.Fatalf("the MESSAGE got %d", r.StatusCode)
		}
		f := tr.files(t, aliceTrace, 1, 15*time.Second)[0]
		if !came(5*time.Second, dying.hasCrashed) {
			t.Fatal("the instance that exports did not stop within 5 s of the file")
		}
		tr.role.Close()
		second := metrics.NewRegistry()
		anotherInstanceWith(t, tr.harness, func(c *Config) {
			c.Metrics, c.Recording, c.TraceSessions = second, tr.recording(kv), trace.New(kv, tr.kvcfg, trace.SCSCF)
		})
		if !came(45*time.Second, func() bool { return count(t, second, "ims_trace_files_sent_total", "") == 1 }) {
			t.Fatal("the other instance sent no file within 45 s")
		}
		again := tr.files(t, aliceTrace, 1, time.Second)
		if len(again) != 1 {
			t.Fatalf("the TCE holds %d files, want 1", len(again))
		}
		holds(t, again[0], tr.wire.of(m.Get("Call-ID"), time.Time{}))
		if !bytes.Equal(tracefileBytes(t, f), tracefileBytes(t, again[0])) {
			t.Error("the file that the TCE holds changed")
		}
		keys := kvjson.New(kv, tr.kvcfg, role)
		if !came(5*time.Second, func() bool {
			_, err := kv.Get(t.Context(), keys.Key("trace-recording", aliceTrace.String(), "0"))
			return errors.Is(err, kvstore.ErrNotFound)
		}) {
			t.Error("the recording is still in the store")
		}
	})
}

func tracefileBytes(t *testing.T, f tracefile.File) []byte {
	t.Helper()
	b, err := tracefile.Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// lastOf is the last response of ct, nil for none.
func lastOf(ct *sip.ClientTransaction) *sip.Message {
	var last *sip.Message
	for r := range ct.Responses() {
		last = r
	}
	return last
}

// TestARequestWithOrigTellsNoApplicationServer: an I-CSCF puts "orig" on
// the URI of the S-CSCF for a request that an application server or an
// IBCF at the entry of the network sent it (TS 24.229 5.3.2.1A), so the
// parameter does not tell that the node before the S-CSCF is an
// application server. The request and the rest of its transaction with
// the I-CSCF are in the recording on Mw, and so is a later message of
// the I-CSCF.
func TestARequestWithOrigTellsNoApplicationServer(t *testing.T) {
	t.Parallel()
	tr := newTracing(t, kvstore.NewMemoryStore(nil), Config{}, nil, nil)
	tr.registerUser(sip.NewCallID())
	tr.activate(t, aliceTrace, impu)
	m := messageTo(impu, impu2, "<sip:scscf."+domain+":5060;lr;orig>")
	ct, err := tr.icscf.SendRequest(m, sip.Destination{Transport: sip.UDP, Addr: tr.scscf.LocalAddr()})
	if err != nil {
		t.Fatal(err)
	}
	if r := lastOf(ct); r == nil || r.StatusCode != 200 {
		t.Fatalf("the MESSAGE with orig from the I-CSCF got %v, want 200", r)
	}
	holds(t, tr.files(t, aliceTrace, 1, 15*time.Second)[0], tr.wire.of(m.Get("Call-ID"), time.Time{}))
	at := tr.icscf.LocalAddr()
	raw := "MESSAGE sip:" + impu2[len("sip:"):] + " SIP/2.0\r\nVia: SIP/2.0/UDP " + at.String() + ";branch=z9hG4bK" + sip.NewTag() +
		"\r\nFrom: <" + impu + ">;tag=1\r\nTo: <" + impu2 + ">\r\nCall-ID: " + sip.NewCallID() + "\r\nCSeq: 1 MESSAGE\r\nContent-Length: 0\r\n\r\n"
	later, err := sip.Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	c := sip.Capture{Transport: sip.UDP, Message: later, Wire: []byte(raw), Time: time.Now(), Source: at, Destination: tr.scscf.LocalAddr()}
	if got, ok := tr.role.recordedInterface(t.Context(), c); got != trace.Mw || !ok {
		t.Errorf("a later request of the I-CSCF is %q, %v; want Mw", got, ok)
	}
}

// TestAnApplicationServerThatSendsFromAnotherAddress: an application
// server whose Via names an address other than the one that its server
// name resolves to sends a leg of its own back with the original dialog
// identifier, over TCP from a port of the moment. The S-CSCF knows the
// server there only from that request, and the recording of the leg
// holds no message on ISC.
func TestAnApplicationServerThatSendsFromAnotherAddress(t *testing.T) {
	t.Parallel()
	tr := newTracing(t, kvstore.NewMemoryStore(nil), Config{}, []ifc.InitialFilterCriteria{messageCriterion(mmtelURI)}, nil)
	other := newStack(t, func(*sip.ServerTransaction) {})
	as, legs := b2buaNaming(t, tr.scscf.LocalAddr(), other.LocalAddr().String())
	tr.resolver.hosts[mmtelHost] = as.LocalAddr()
	tr.registerUser(sip.NewCallID())
	tr.activate(t, aliceTrace, impu)
	m := messageTo(impu, impu2, orig)
	m.Body = bytes.Repeat([]byte("large "), 300)
	if r := tr.send(m); r.StatusCode != 200 {
		t.Fatalf("the MESSAGE got %d", r.StatusCode)
	}
	leg := <-legs
	files := tr.files(t, aliceTrace, 2, 15*time.Second)
	if c := tr.wire.first(t, leg); c.Transport != sip.TCP || c.Source == as.LocalAddr() || otherEnd(c) != other.LocalAddr() {
		t.Fatalf("the leg came over %s from %s naming %s, want TCP from a port of the moment naming %s", c.Transport, c.Source, otherEnd(c), other.LocalAddr())
	}
	holds(t, files[1], tr.wire.of(leg, time.Time{}, as.LocalAddr(), other.LocalAddr()))
}

// TestAPortOfTheMomentIsNoApplicationServer: the S-CSCF does not keep the
// port that a TCP connection of an application server came from. Another
// node may come from that address and port later, here a CSCF with a Via
// of its own, and its messages stay on Mw.
func TestAPortOfTheMomentIsNoApplicationServer(t *testing.T) {
	t.Parallel()
	tr := newTracing(t, kvstore.NewMemoryStore(nil), Config{}, []ifc.InitialFilterCriteria{messageCriterion(mmtelURI)}, nil)
	as, legs := b2bua(t, tr.scscf.LocalAddr())
	tr.resolver.hosts[mmtelHost] = as.LocalAddr()
	tr.registerUser(sip.NewCallID())
	tr.activate(t, aliceTrace, impu)
	m := messageTo(impu, impu2, orig)
	m.Body = bytes.Repeat([]byte("large "), 300)
	if r := tr.send(m); r.StatusCode != 200 {
		t.Fatalf("the MESSAGE got %d", r.StatusCode)
	}
	c := tr.wire.first(t, <-legs)
	if c.Transport != sip.TCP || c.Source == as.LocalAddr() {
		t.Fatalf("the leg came over %s from %s, want TCP from a port of the moment", c.Transport, c.Source)
	}
	key := tr.role.peers.Key("trace-application-server", c.Source.String())
	if _, err := tr.kv.Get(t.Context(), key); !errors.Is(err, kvstore.ErrNotFound) {
		t.Errorf("the store holds %s, the port of the moment of the server, as an application server: %v", c.Source, err)
	}
	raw := "MESSAGE sip:" + impu2[len("sip:"):] + " SIP/2.0\r\nVia: SIP/2.0/TCP 192.0.2.77:5060;branch=z9hG4bK" + sip.NewTag() +
		"\r\nFrom: <" + impu + ">;tag=1\r\nTo: <" + impu2 + ">\r\nCall-ID: " + sip.NewCallID() + "\r\nCSeq: 1 MESSAGE\r\nContent-Length: 0\r\n\r\n"
	later, err := sip.Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	cscf := sip.Capture{Transport: sip.TCP, Message: later, Wire: []byte(raw), Time: time.Now(), Source: c.Source, Destination: tr.scscf.LocalAddr()}
	if got, ok := tr.role.recordedInterface(t.Context(), cscf); got != trace.Mw || !ok {
		t.Errorf("a request of a CSCF from that port is %q, %v; want Mw", got, ok)
	}
}

// silent is a DNS that never answers: a lookup ends when its context
// does.
type silent struct{}

func (silent) Locate(ctx context.Context, _ string, _ int, _ sip.Transport) ([]sip.Destination, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (silent) ENUM(ctx context.Context, _, _ string) (string, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

// TestALookupThatGetsNoAnswerEndsInTime: with a DNS that does not answer,
// the S-CSCF gives up telling the interface of a message after
// lookupWithin and leaves the message untold, rather than holding up the
// writer of the recorder; and it gives up keeping the address of an
// application server, rather than holding up the request to it.
func TestALookupThatGetsNoAnswerEndsInTime(t *testing.T) {
	t.Parallel()
	tr := newTracing(t, kvstore.NewMemoryStore(nil), Config{}, nil, nil)
	tr.role.resolver = silent{}
	raw := "MESSAGE sip:" + impu2[len("sip:"):] + " SIP/2.0\r\nVia: SIP/2.0/UDP pcscf." + domain + ":5060;branch=z9hG4bK" + sip.NewTag() +
		"\r\nFrom: <" + impu + ">;tag=1\r\nTo: <" + impu2 + ">\r\nCall-ID: " + sip.NewCallID() + "\r\nCSeq: 1 MESSAGE\r\nContent-Length: 0\r\n\r\n"
	m, err := sip.Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	c := sip.Capture{Transport: sip.UDP, Message: m, Wire: []byte(raw), Time: time.Now(),
		Source: netip.MustParseAddrPort("127.0.0.1:5061"), Destination: tr.scscf.LocalAddr()}
	within := func(what string, f func()) {
		t.Helper()
		done := make(chan struct{})
		go func() { defer close(done); f() }()
		select {
		case <-done:
		case <-time.After(lookupWithin + 2*time.Second):
			t.Fatalf("%s took longer than %v with a DNS that does not answer", what, lookupWithin+2*time.Second)
		}
	}
	within("telling the interface", func() {
		if got, ok := tr.role.recordedInterface(context.Background(), c); ok {
			t.Errorf("the interface is %q with a DNS that does not answer, want none", got)
		}
	})
	within("keeping the address of an application server", func() {
		tr.role.reachingApplicationServer(sip.URI{Scheme: "sip", Host: asHost, Port: 5060}, quiet())
	})
}

// recordRoutingAS is an application server that acts as a proxy and
// stays on the path of the dialogs it creates, with a Record-Route of
// its own (TS 24.229 5.7.4). It takes requests at the address of its
// stack and sends each one, ACKs too, to the S-CSCF at *next along the
// rest of its Route, with sentBy, another address at which it listens,
// in its Via.
func recordRoutingAS(t *testing.T, host, sentBy string, next *atomic.Pointer[netip.AddrPort]) *sip.Stack {
	t.Helper()
	own, err := ims.LooseRoute("sip:" + host + ":5060")
	if err != nil {
		t.Fatal(err)
	}
	onward := func(m *sip.Message) *sip.Message {
		out := m.Clone()
		sip.PopOwnRoute(out, own)
		if err := sip.DecrementMaxForwards(out); err != nil {
			return nil
		}
		return out
	}
	tr, err := sip.Listen("127.0.0.1:0", quiet())
	if err != nil {
		t.Fatal(err)
	}
	var as *sip.Stack
	as, err = sip.NewStack(tr, sip.Config{SentBy: sentBy,
		OnRequest: func(st *sip.ServerTransaction) {
			out := onward(st.Request)
			if out == nil {
				st.Respond(sip.NewResponse(st.Request, 483, sip.NewTag()))
				return
			}
			if !ims.IsInDialog(out) && ims.CreatesDialog(out.Method) {
				sip.AddRecordRoute(out, own)
			}
			final, err := st.Proxy(out, sip.Destination{Transport: sip.UDP, Addr: *next.Load()})
			ims.Finish(st, final, err)
		},
		OnACK: func(ack *sip.Message) {
			if out := onward(ack); out != nil {
				as.SendACK(out, sip.Destination{Transport: sip.UDP, Addr: *next.Load()})
			}
		},
	}, quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(as.Close)
	return as
}

// TestTwoInstancesTellAnApplicationServerAlike: one instance of the
// S-CSCF invokes an application server that stays on the path of the
// call, and the BYE comes to the other instance, which sends it to the
// server, gets its response, and gets the BYE back from the server. The
// other instance never reached the server itself, and the server names
// another address in its Via, which the first instance kept when the
// INVITE came back. Both instances tell every message with the server
// as one on ISC, from the store that they share, and the file holds none
// of them.
func TestTwoInstancesTellAnApplicationServerAlike(t *testing.T) {
	t.Parallel()
	forEachStore(t, func(t *testing.T, kv kvstore.Store) {
		const host = "proxy-as." + domain
		tr := newTracing(t, kv, Config{}, []ifc.InitialFilterCriteria{callCriterion(0, ifc.OriginatingRegistered, "sip:"+host+":5060")}, nil)
		tr.farEnd()
		second := metrics.NewRegistry()
		other := anotherInstanceWith(t, tr.harness, func(c *Config) {
			c.Host, c.Metrics, c.Recording = "scscf."+domain, second, tr.recording(kv)
		})
		named := newStack(t, func(*sip.ServerTransaction) {})
		var next atomic.Pointer[netip.AddrPort]
		first := tr.scscf.LocalAddr()
		next.Store(&first)
		as := recordRoutingAS(t, host, named.LocalAddr().String(), &next)
		tr.resolver.hosts[host] = as.LocalAddr()
		tr.registerUser(sip.NewCallID())
		tr.activate(t, aliceTrace, impu)

		invite := newRequest(sip.INVITE, impu2, orig, impu)
		invite.Add("Contact", "<"+ueContact+">")
		ct, err := tr.ue.SendRequest(invite, sip.Destination{Transport: sip.UDP, Addr: first})
		if err != nil {
			t.Fatal(err)
		}
		var ok *sip.Message
		for r := range ct.Responses() {
			if r.StatusCode >= 200 {
				ok = r
				break
			}
		}
		if ok == nil || ok.StatusCode != 200 {
			t.Fatalf("the INVITE got %v, want 200", ok)
		}
		if err := tr.ue.SendACK(inDialog(t, invite, ok, sip.ACK, 1), sip.Destination{Transport: sip.UDP, Addr: first}); err != nil {
			t.Fatal(err)
		}
		at := other.scscf.LocalAddr()
		next.Store(&at)
		if r := other.send(inDialog(t, invite, ok, sip.BYE, 2)); r.StatusCode != 200 {
			t.Fatalf("the BYE at the second instance got %d", r.StatusCode)
		}
		f := tr.files(t, aliceTrace, 1, 15*time.Second)[0]
		all := tr.wire.of(invite.Get("Call-ID"), time.Time{})
		fromTheServer := 0
		for _, c := range all {
			if !c.Sent && c.Destination == at && (c.Source == as.LocalAddr() || otherEnd(c) == named.LocalAddr()) {
				fromTheServer++
			}
		}
		if fromTheServer < 2 {
			t.Fatalf("the second instance got %d messages from the server, want its response to the BYE and the BYE", fromTheServer)
		}
		holds(t, f, tr.wire.of(invite.Get("Call-ID"), time.Time{}, as.LocalAddr(), named.LocalAddr()))
	})
}
