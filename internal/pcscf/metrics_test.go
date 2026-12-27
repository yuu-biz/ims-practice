package pcscf

import (
	"bytes"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/metrics"
	"github.com/yuu-biz/ims-practice/internal/sdp"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// scraped is the value of series, such as
// ims_registration_attempts_total{role="pcscf",type="initial"}, in what
// Prometheus would scrape from reg, and 0 when reg has no such series.
func scraped(t *testing.T, reg *metrics.Registry, series string) float64 {
	t.Helper()
	var text bytes.Buffer
	if err := reg.WriteText(&text); err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(text.String(), "\n") {
		if v, ok := strings.CutPrefix(line, series+" "); ok {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				t.Fatalf("%s: %v", line, err)
			}
			return f
		}
	}
	return 0
}

// counted checks the series of reg against want. The P-CSCF counts a
// response before it hands it to the stack, so the counts are there
// once the UE has the response.
func counted(t *testing.T, reg *metrics.Registry, want map[string]float64) {
	t.Helper()
	for series, n := range want {
		if got := scraped(t, reg, series); got != n {
			t.Errorf("%s = %v, want %v", series, got, n)
		}
	}
}

// TS 32.409 4.1.2.2 counts a successful session establishment on the
// first response that tells of one, under the type of that message, and
// 4.1.2.12 has the P-CSCF count a terminating one on the response it
// sends towards the S-CSCF. The UE here alerts its user and then
// answers, so the 180 (Ringing) is that response and the 200 (OK) after
// it adds nothing; the 200 is an answered session establishment of its
// own (4.1.2.3).
func TestTheFirst180OfATerminatingCallIsASuccessAtThePCSCF(t *testing.T) {
	h := newCallHarness(t, harnessConfig{})
	out, err := h.core.Invite(sip.Invitation{RequestURI: h.ueContact, From: "sip:001010000000002@" + domain, To: impu,
		Route: []string{"<sip:term@pcscf." + domain + ":5060;lr>"},
		Body:  sdpBody(sdp.Offer("1", coreMedia))})
	if err != nil {
		t.Fatal(err)
	}
	in := receiveCall(t, h.toUE)
	if err := in.Progress(180, sip.Body{}); err != nil {
		t.Fatal(err)
	}
	go in.Accept(answerTo(t, in.Request, ueMedia))
	for range out.Responses() {
	}
	counted(t, h.metrics, map[string]float64{
		`ims_session_attempts_total{role="pcscf",direction="terminating"}`:                 1,
		`ims_session_successes_total{role="pcscf",direction="terminating",response="180"}`: 1,
		`ims_session_successes_total{role="pcscf",direction="terminating",response="200"}`: 0,
		`ims_session_answers_total{role="pcscf",direction="terminating"}`:                  1,
		`ims_session_attempts_total{role="pcscf",direction="originating"}`:                 0,
	})
}

// A callee that answers without alerting its user sends no 180, so the
// first response that tells of the success is the 200 (OK), and TS
// 32.409 4.1.2.2 counts the successful establishment under that message
// type instead.
func TestThe200OfACallAnsweredWithoutRingingIsASuccessAtThePCSCF(t *testing.T) {
	h := newCallHarness(t, harnessConfig{})
	out, err := h.core.Invite(sip.Invitation{RequestURI: h.ueContact, From: "sip:001010000000002@" + domain, To: impu,
		Route: []string{"<sip:term@pcscf." + domain + ":5060;lr>"},
		Body:  sdpBody(sdp.Offer("1", coreMedia))})
	if err != nil {
		t.Fatal(err)
	}
	in := receiveCall(t, h.toUE)
	go in.Accept(answerTo(t, in.Request, ueMedia))
	for range out.Responses() {
	}
	counted(t, h.metrics, map[string]float64{
		`ims_session_attempts_total{role="pcscf",direction="terminating"}`:                 1,
		`ims_session_successes_total{role="pcscf",direction="terminating",response="180"}`: 0,
		`ims_session_successes_total{role="pcscf",direction="terminating",response="200"}`: 1,
		`ims_session_answers_total{role="pcscf",direction="terminating"}`:                  1,
	})
}

// A 183 (Session Progress) is none of the responses that TS 32.409
// 4.1.2.2 names, so a session that got no further than one counts as a
// failure and as no success. The fake S-CSCF of the harness answers 183
// with the SDP answer and then 486 (Busy Here).
func TestA183IsNoSuccessfulSessionEstablishment(t *testing.T) {
	h := newSessionHarness(t)
	responses := h.send(h.ue, invite("sip:001010000000002@"+domain, "<sip:pcscf."+domain+":5060;lr>"))
	arrives(t, h.scscf, responses, "S-CSCF")
	if ringing := next(t, responses); ringing.StatusCode != 183 {
		t.Fatalf("UE got %d, want 183", ringing.StatusCode)
	}
	close(h.release)
	if r := next(t, responses); r.StatusCode != 486 {
		t.Fatalf("UE got %d, want 486", r.StatusCode)
	}
	// The failure is counted once the P-CSCF is through with the INVITE,
	// just after the UE has the 486.
	failed := `ims_session_failures_total{role="pcscf",direction="originating",status="486"}`
	if !came(3*time.Second, func() bool { return scraped(t, h.metrics, failed) == 1 }) {
		t.Errorf("%s = %v, want 1", failed, scraped(t, h.metrics, failed))
	}
	counted(t, h.metrics, map[string]float64{
		`ims_session_attempts_total{role="pcscf",direction="originating"}`:                 1,
		`ims_session_successes_total{role="pcscf",direction="originating",response="180"}`: 0,
		`ims_session_successes_total{role="pcscf",direction="originating",response="200"}`: 0,
	})
}

// digestRegistrar is a fake home network that challenges a REGISTER, accepts
// the one that answers its last challenge, and answers 403 to one that
// does so with the response "wrong". A deregistration it accepts at
// once. It refuses any other request, such as the reg event SUBSCRIBE
// of the P-CSCF, which the P-CSCF then only logs.
type digestRegistrar struct {
	mu      sync.Mutex
	pending string
	nonces  int
	// registers counts the REGISTERs that reached it.
	registers int
}

func (r *digestRegistrar) serve(st *sip.ServerTransaction) {
	req := st.Request
	if req.Method != sip.REGISTER {
		st.Respond(sip.NewResponse(req, 403, sip.NewTag()))
		return
	}
	c, _ := sip.ParseCredentials(req.Get("Authorization"))
	r.mu.Lock()
	r.registers++
	answers := c.Nonce != "" && c.Nonce == r.pending
	if answers {
		r.pending = ""
	}
	deregisters := strings.Contains(req.Get("Contact"), "expires=0")
	if !answers && !deregisters {
		r.nonces++
		r.pending = "nonce-" + strconv.Itoa(r.nonces)
	}
	nonce := r.pending
	r.mu.Unlock()
	switch {
	case deregisters:
		resp := sip.NewResponse(req, 200, sip.NewTag())
		resp.Add("Contact", "<sip:ue@127.0.0.1>;expires=0")
		st.Respond(resp)
	case !answers:
		resp := sip.NewResponse(req, 401, sip.NewTag())
		resp.Add("WWW-Authenticate", sip.Challenge{Realm: domain, Nonce: nonce, Algorithm: "MD5", QOP: []string{"auth"}}.String())
		st.Respond(resp)
	case c.Response == "wrong":
		st.Respond(sip.NewResponse(req, 403, sip.NewTag()))
	default:
		resp := sip.NewResponse(req, 200, sip.NewTag())
		resp.Add("Service-Route", "<sip:orig@scscf."+domain+":5060;lr>")
		resp.Add("P-Associated-URI", "<"+impu+">")
		resp.Add("Contact", "<sip:ue@127.0.0.1>;expires=3600")
		st.Respond(resp)
	}
}

// digestUE is a UE that registers with SIP Digest through the P-CSCF at
// pcscf, from a port of its own.
type digestUE struct {
	t     *testing.T
	stack *sip.Stack
	pcscf netip.AddrPort
	cseq  int
}

func newDigestUE(t *testing.T, pcscf netip.AddrPort) *digestUE {
	t.Helper()
	return &digestUE{t: t, stack: newStack(t, func(*sip.ServerTransaction) {}), pcscf: pcscf}
}

// register sends a REGISTER that names nonce and response and asks for
// expires, and returns its final response.
func (u *digestUE) register(nonce, response, expires string) *sip.Message {
	u.t.Helper()
	u.cseq++
	m := &sip.Message{Method: sip.REGISTER, RequestURI: "sip:" + domain}
	m.Add("Max-Forwards", "70")
	m.Add("From", "<"+impu+">;tag="+sip.NewTag())
	m.Add("To", "<"+impu+">")
	m.Add("Call-ID", "call-"+u.stack.LocalAddr().String())
	m.Add("CSeq", strconv.Itoa(u.cseq)+" REGISTER")
	m.Add("Contact", "<sip:ue@"+u.stack.LocalAddr().String()+">;expires="+expires)
	m.Add("Authorization", `Digest username="`+impi+`", realm="`+domain+`", nonce="`+nonce+`", uri="sip:`+domain+`", response="`+response+`"`)
	return u.send(m)
}

// answer answers the challenge of r, which must be a 401, with response.
func (u *digestUE) answer(r *sip.Message, response string) *sip.Message {
	u.t.Helper()
	ch, err := sip.ParseChallenge(r.Get("WWW-Authenticate"))
	if r.StatusCode != 401 || err != nil {
		u.t.Fatalf("got %d with %q, want a 401 with a challenge", r.StatusCode, r.Get("WWW-Authenticate"))
	}
	return u.register(ch.Nonce, response, "600000")
}

// send sends m to the P-CSCF and returns its final response.
func (u *digestUE) send(m *sip.Message) *sip.Message {
	u.t.Helper()
	ct, err := u.stack.SendRequest(m, sip.Destination{Transport: sip.UDP, Addr: u.pcscf})
	if err != nil {
		u.t.Fatal(err)
	}
	var final *sip.Message
	for r := range ct.Responses() {
		final = r
	}
	if final == nil {
		u.t.Fatalf("no final response: %v", ct.Err())
	}
	return final
}

// TS 32.409 4.1.1 at the P-CSCF: a REGISTER that the home network
// challenges and the one that answers the challenge are one procedure,
// whose type comes from the IP association that the UE has when the
// procedure starts. The 401 between them is neither a success nor a
// failure, and the set-up time of an initial registration runs from
// its first REGISTER to its 200 (OK).
func TestRegistrationProceduresAreCountedAtThePCSCF(t *testing.T) {
	registrar := &digestRegistrar{}
	home := newStack(t, registrar.serve)
	reg := metrics.NewRegistry()
	p := newPCSCF(t, Config{Host: "pcscf." + domain, Port: 5060, VisitedNetworkID: domain, Metrics: reg},
		locatorFunc(func(string) []sip.Destination { return []sip.Destination{{Transport: sip.UDP, Addr: home.LocalAddr()}} }),
		NewMemoryStore(), nil, quiet())
	pcscfStack := newPCSCFStack(t, p)
	p.SetStack(pcscfStack)
	ue := newDigestUE(t, pcscfStack.LocalAddr())
	register, answer := ue.register, ue.answer

	if r := answer(register("", "", "600000"), "right"); r.StatusCode != 200 {
		t.Fatalf("initial registration got %d, want 200", r.StatusCode)
	}
	counted(t, reg, map[string]float64{
		`ims_registration_attempts_total{role="pcscf",type="initial"}`:  1,
		`ims_registration_successes_total{role="pcscf",type="initial"}`: 1,
		`ims_registration_setup_seconds_count{role="pcscf"}`:            1,
	})
	if got := scraped(t, reg, `ims_registration_setup_seconds_sum{role="pcscf"}`); got <= 0 {
		t.Errorf("the set-up time is %v s, want more than 0", got)
	}

	// The refresh names the nonce of the last challenge, which the
	// P-CSCF no longer holds: it starts a procedure of its own, and the
	// home network challenges it again.
	if r := answer(register("nonce-1", "right", "600000"), "right"); r.StatusCode != 200 {
		t.Fatalf("re-registration got %d, want 200", r.StatusCode)
	}
	if r := register("", "", "0"); r.StatusCode != 200 {
		t.Fatalf("deregistration got %d, want 200", r.StatusCode)
	}
	if r := answer(register("", "", "600000"), "wrong"); r.StatusCode != 403 {
		t.Fatalf("a wrong response got %d, want 403", r.StatusCode)
	}
	counted(t, reg, map[string]float64{
		`ims_registration_attempts_total{role="pcscf",type="initial"}`:              2,
		`ims_registration_successes_total{role="pcscf",type="initial"}`:             1,
		`ims_registration_failures_total{role="pcscf",type="initial",status="403"}`: 1,
		`ims_registration_attempts_total{role="pcscf",type="re"}`:                   1,
		`ims_registration_successes_total{role="pcscf",type="re"}`:                  1,
		`ims_registration_attempts_total{role="pcscf",type="de"}`:                   1,
		`ims_registration_successes_total{role="pcscf",type="de"}`:                  1,
		// Only a successful initial registration has a set-up time.
		`ims_registration_setup_seconds_count{role="pcscf"}`: 1,
	})
}

// A REGISTER that the P-CSCF answers itself ends its procedure too: with
// no I-CSCF left to try, it fails with 504 (TS 24.229 5.2.2.1).
func TestTheAnswerOfThePCSCFItselfEndsTheProcedure(t *testing.T) {
	reg := metrics.NewRegistry()
	p := newPCSCF(t, Config{Host: "pcscf." + domain, Port: 5060, VisitedNetworkID: domain, Metrics: reg},
		locatorFunc(func(string) []sip.Destination { return nil }), NewMemoryStore(), nil, quiet())
	pcscfStack := newPCSCFStack(t, p)
	ue := newStack(t, func(*sip.ServerTransaction) {})
	m := &sip.Message{Method: sip.REGISTER, RequestURI: "sip:" + domain}
	m.Add("Max-Forwards", "70")
	m.Add("From", "<"+impu+">;tag="+sip.NewTag())
	m.Add("To", "<"+impu+">")
	m.Add("Call-ID", sip.NewCallID())
	m.Add("CSeq", "1 REGISTER")
	m.Add("Contact", "<sip:ue@127.0.0.1>")
	ct, err := ue.SendRequest(m, sip.Destination{Transport: sip.UDP, Addr: pcscfStack.LocalAddr()})
	if err != nil {
		t.Fatal(err)
	}
	var final *sip.Message
	for r := range ct.Responses() {
		final = r
	}
	if final == nil || final.StatusCode != 504 {
		t.Fatalf("got %v, want 504", final)
	}
	counted(t, reg, map[string]float64{
		`ims_registration_attempts_total{role="pcscf",type="initial"}`:              1,
		`ims_registration_failures_total{role="pcscf",type="initial",status="504"}`: 1,
	})
}

const answeredSessions = `ims_answered_sessions{role="pcscf"}`

// awaitAnswered waits for the answered sessions of reg to become want.
func awaitAnswered(t *testing.T, reg *metrics.Registry, want float64) {
	t.Helper()
	if !came(3*time.Second, func() bool { return scraped(t, reg, answeredSessions) == want }) {
		t.Fatalf("%s = %v, want %v", answeredSessions, scraped(t, reg, answeredSessions), want)
	}
}

// TS 32.409 4.1.2.5 and 4.1.2.7 sample the sessions between the 200 (OK)
// and the BYE. A P-CSCF recreated under the same name in the middle of a
// call has that call among them, and none once it has ended: the process
// that counts the session out is not the one that counted it in.
func TestARecreatedPCSCFGoesOnFromTheAnsweredSessionsItLeft(t *testing.T) {
	h := newCallHarness(t, harnessConfig{})
	out, in := h.call()
	go in.Accept(answerTo(t, in.Request, coreMedia))
	answered(t, out, 200)
	awaitAnswered(t, h.metrics, 1)

	reg := metrics.NewRegistry()
	_, stack := h.instanceNamed("pcscf."+domain, reg)
	h.sendTo(stack)
	awaitAnswered(t, reg, 1)
	if err := out.Bye(); err != nil {
		t.Fatal(err)
	}
	awaitAnswered(t, reg, 0)
}

// A call that ends at another instance than the one it began at leaves
// the answered sessions of the first, so that no instance goes below
// zero and the sum over the instances is the number of the calls that go
// on, here one of two.
func TestTheAnsweredSessionsOfTheInstancesAddUp(t *testing.T) {
	h := newCallHarness(t, harnessConfig{})
	reg := metrics.NewRegistry()
	_, second := h.instanceNamed("pcscf-2."+domain, reg)

	out, in := h.call()
	go in.Accept(answerTo(t, in.Request, coreMedia))
	answered(t, out, 200)
	h.sendTo(second)
	other, otherIn := h.call()
	go otherIn.Accept(answerTo(t, otherIn.Request, coreMedia))
	answered(t, other, 200)
	awaitAnswered(t, h.metrics, 1)
	awaitAnswered(t, reg, 1)

	if err := out.Bye(); err != nil {
		t.Fatal(err)
	}
	awaitAnswered(t, h.metrics, 0)
	awaitAnswered(t, reg, 1)
}

// A store that cannot be read gives no sample: a zero would say that no
// call is up.
func TestAnsweredSessionsOfAStoreThatFailsAreNotServed(t *testing.T) {
	var failing *failingStore
	h := newCallHarness(t, harnessConfig{wrap: func(s *MemoryStore) Store {
		failing = &failingStore{Store: s}
		return failing
	}})
	has := func() bool {
		var text bytes.Buffer
		if err := h.metrics.WriteText(&text); err != nil {
			t.Fatal(err)
		}
		return strings.Contains(text.String(), "\n"+answeredSessions+" ")
	}
	if !has() {
		t.Errorf("no sample of %s before any call, want 0", answeredSessions)
	}
	failing.down.Store(true)
	if has() {
		t.Errorf("a sample of %s from a store that fails", answeredSessions)
	}
}
