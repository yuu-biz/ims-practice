package scscf

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/dict"

	"github.com/yuu-biz/ims-practice/internal/aka"
	"github.com/yuu-biz/ims-practice/internal/cx"
	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/hss"
	"github.com/yuu-biz/ims-practice/internal/ifc"
	"github.com/yuu-biz/ims-practice/internal/reginfo"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

const (
	domain   = "ims.mnc001.mcc001.3gppnetwork.org"
	impi     = "001010000000001@" + domain
	impu     = "sip:001010000000001@" + domain
	password = "test-password-1"
)

func init() {
	if err := diameter.LoadDictionary(); err != nil {
		panic(err)
	}
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// watch is how long a test watches for something the S-CSCF must not
// do. Each test that watches this long has a twin that waits as long
// for what the S-CSCF must do, and sees it come.
const watch = time.Second

// came tells whether cond held within d.
func came(d time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(d)
	for !cond() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
	return true
}

// fakeHSS hands each request to the HSS stub through the wire format,
// and records the Server-Assignment-Type of every SAR.
type fakeHSS struct {
	hss *hss.HSS
	// identity is the Diameter identity of hss, which it answers under.
	identity diameter.Identity
	// subscribers is the store of hss, where a test reads what the HSS
	// holds of a user.
	subscribers *hss.MemoryStore
	mu          sync.Mutex
	sar         []cx.ServerAssignmentType
	// routing holds, per Cx request that arrived, the command and the
	// Destination-Host it named.
	routing []routedTo
	// stalled, when set, holds the requests of stalledUser until it
	// closes, or until the caller's context ends, as an HSS that does not
	// answer does. The S-CSCF reads it from its own goroutines, after a
	// message over a socket, which the race detector does not see as a
	// hand-over; hence mu.
	stalled     <-chan struct{}
	stalledUser string
	// lost, unless notLost, is how the next SAR of lostType goes
	// missing, as on a Diameter path that fails.
	lost     lostAt
	lostType cx.ServerAssignmentType
	// refusal, when set, is the result that the next SAR of refusalType
	// is answered with in place of the HSS stub's own answer, as an HSS
	// that cannot serve it answers.
	refusal     *diameter.Result
	refusalType cx.ServerAssignmentType
}

// lostAt is where a request goes missing on the way to the HSS and back.
type lostAt int

const (
	notLost lostAt = iota
	// requestLost: the request never reaches the HSS.
	requestLost
	// answerLost: the HSS takes the request, and only its answer is lost.
	answerLost
)

// errNoAnswer is what a Cx request that goes missing gets, as one that
// runs out of time does.
var errNoAnswer = errors.New("no answer from the HSS")

// lose makes the next SAR of type t go missing as at says.
func (f *fakeHSS) lose(t cx.ServerAssignmentType, at lostAt) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lost, f.lostType = at, t
}

// refuse answers the next SAR of type t with the result r, and leaves
// what the HSS stub holds of the user untouched.
func (f *fakeHSS) refuse(t cx.ServerAssignmentType, r diameter.Result) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refusal, f.refusalType = &r, t
}

// subscriber is what the HSS holds of the user of the harness.
func (f *fakeHSS) subscriber(t *testing.T) hss.Subscriber {
	t.Helper()
	sub, ok, err := f.subscribers.Subscriber(t.Context(), impi)
	if err != nil || !ok {
		t.Fatalf("the HSS holds no %s (%v)", impi, err)
	}
	return sub
}

func (f *fakeHSS) stall(user string, until <-chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stalled, f.stalledUser = until, user
}

func (f *fakeHSS) Request(ctx context.Context, m *diam.Message) (*diam.Message, error) {
	b, err := m.Serialize()
	if err != nil {
		return nil, err
	}
	req, err := diam.ReadMessage(bytes.NewReader(b), dict.Default)
	if err != nil {
		return nil, err
	}
	user, lost := "", notLost
	var refusal *diameter.Result
	if r, err := cx.ParseMultimediaAuthRequest(req); err == nil && req.Header.CommandCode == cx.CommandMultimediaAuth {
		user = r.UserName
		f.mu.Lock()
		f.routing = append(f.routing, routedTo{"MAR", r.Header.DestinationHost})
		f.mu.Unlock()
	}
	if r, err := cx.ParseServerAssignmentRequest(req); err == nil && req.Header.CommandCode == cx.CommandServerAssignment {
		user = r.UserName
		f.mu.Lock()
		f.sar = append(f.sar, r.ServerAssignmentType)
		f.routing = append(f.routing, routedTo{"SAR", r.Header.DestinationHost})
		if f.lost != notLost && f.lostType == r.ServerAssignmentType {
			lost, f.lost = f.lost, notLost
		}
		if f.refusal != nil && f.refusalType == r.ServerAssignmentType {
			refusal, f.refusal = f.refusal, nil
		}
		f.mu.Unlock()
	}
	if lost == requestLost {
		return nil, errNoAnswer
	}
	if refusal != nil {
		return cx.ServerAssignmentAnswer{Result: *refusal}.Message(req, f.identity), nil
	}
	f.mu.Lock()
	stalled := f.stalled
	if user != f.stalledUser {
		stalled = nil
	}
	f.mu.Unlock()
	if stalled != nil {
		select {
		case <-stalled:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	answer := f.hss.Handle(req)
	if lost == answerLost {
		return nil, errNoAnswer
	}
	return answer, nil
}

func (f *fakeHSS) assignments() []cx.ServerAssignmentType {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]cx.ServerAssignmentType(nil), f.sar...)
}

// routedTo is one Cx request as the HSS saw it: which command, and the
// Destination-Host it named, "" for a request that named none.
type routedTo struct {
	command         string
	destinationHost string
}

func (f *fakeHSS) requestRouting() []routedTo {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]routedTo(nil), f.routing...)
}

type harness struct {
	t     *testing.T
	hss   *fakeHSS
	scscf *sip.Stack
	role  *SCSCF
	store *MemoryStore
	// failing is the Store of the S-CSCF: store, with operations that a
	// test makes fail.
	failing *failingStore
	ue      *sip.Stack
	// contact is the Contact of the REGISTERs; empty means ueContact, and
	// noContact leaves the header field out.
	contact string
	// contactParams follow the contact, such as ";+g.3gpp.smsip".
	contactParams string
	// extra are header fields that every REGISTER carries besides.
	extra []sip.HeaderField
	// observe sees every message of the S-CSCF beside its recorder, and
	// those of each instance that anotherInstance starts.
	observe sip.Observer
}

func newHarness(t *testing.T, cfg Config) *harness {
	t.Helper()
	return newHarnessWith(t, cfg, nil)
}

func newHarnessWith(t *testing.T, cfg Config, resolver Resolver) *harness {
	t.Helper()
	return newHarnessWithHSS(t, cfg, resolver, hss.Config{}, hss.Subscription{PrivateIdentity: impi, PublicIdentities: []string{impu}, Password: password})
}

// hssProfile is an HSS configuration whose only service profile, the
// one that every subscription gets, has these criteria.
func hssProfile(criteria ...ifc.InitialFilterCriteria) hss.Config {
	return hss.Config{
		ServiceProfiles:       map[string]hss.ServiceProfile{"default": {Criteria: criteria}},
		DefaultServiceProfile: "default",
	}
}

// newHarnessWithHSS is newHarnessWith with the HSS stub configured as
// hssCfg says, and holding subs. The harness registers the first one.
func newHarnessWithHSS(t *testing.T, cfg Config, resolver Resolver, hssCfg hss.Config, subs ...hss.Subscription) *harness {
	t.Helper()
	return newObservedHarness(t, cfg, resolver, hssCfg, nil, subs...)
}

// newObservedHarness is newHarnessWithHSS with observe seeing every
// message of the S-CSCF.
func newObservedHarness(t *testing.T, cfg Config, resolver Resolver, hssCfg hss.Config, observe sip.Observer, subs ...hss.Subscription) *harness {
	t.Helper()
	identity := diameter.Identity{OriginHost: "hss." + domain, OriginRealm: domain}
	subscribers, err := hss.NewMemoryStore(subs...)
	if err != nil {
		t.Fatal(err)
	}
	hssCfg.Realm, hssCfg.VisitedNetworks = domain, []string{domain}
	h, err := hss.New(hssCfg, subscribers,
		diameter.NewNode(identity, []uint32{diameter.ApplicationIDCx}, diameter.Timers{}, quiet()), quiet())
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeHSS{hss: h, identity: identity, subscribers: subscribers}
	node := diameter.NewNode(diameter.Identity{OriginHost: "scscf." + domain, OriginRealm: domain}, []uint32{diameter.ApplicationIDCx}, diameter.Timers{}, quiet())

	cfg.HomeDomain = domain
	cfg.Host = "scscf." + domain
	cfg.Port = 5060
	cfg.ServerName = "sip:scscf." + domain + ":5060"
	if cfg.MinExpires == 0 {
		cfg.MinExpires = time.Second
	}
	if cfg.MaxExpires == 0 {
		cfg.MaxExpires = time.Hour
	}
	// The sweep comes round often, so that a test does not wait a second
	// for an expiry that is due.
	if cfg.SweepInterval == 0 {
		cfg.SweepInterval = 20 * time.Millisecond
	}
	store := NewMemoryStore()
	failing := &failingStore{MemoryStore: store}
	s, err := New(cfg, f, node, failing, resolver, quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	stack := newObservedStack(t, sip.Observers(s.TraceObserver(), observe), s.OnRequest)
	s.SetStack(stack)
	return &harness{t: t, hss: f, scscf: stack, role: s, store: store, failing: failing, ue: newStack(t, func(*sip.ServerTransaction) {}),
		observe: observe}
}

func newStack(t *testing.T, onRequest func(*sip.ServerTransaction)) *sip.Stack {
	t.Helper()
	return newObservedStack(t, nil, onRequest)
}

// newObservedStack is newStack with observe seeing every message of its
// transport.
func newObservedStack(t *testing.T, observe sip.Observer, onRequest func(*sip.ServerTransaction)) *sip.Stack {
	t.Helper()
	tr, err := sip.ListenObserved("127.0.0.1:0", quiet(), observe)
	if err != nil {
		t.Fatal(err)
	}
	s, err := sip.NewStack(tr, sip.Config{SentBy: tr.LocalAddr().String(), OnRequest: onRequest}, quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

// register sends one REGISTER and returns the final response.
func (h *harness) register(callID string, cseq int, expires int, authorization string) *sip.Message {
	h.t.Helper()
	m := &sip.Message{Method: sip.REGISTER, RequestURI: "sip:" + domain}
	m.Add("Max-Forwards", "70")
	m.Add("From", "<"+impu+">;tag="+sip.NewTag())
	m.Add("To", "<"+impu+">")
	m.Add("Call-ID", callID)
	m.Add("CSeq", strconv.Itoa(cseq)+" REGISTER")
	contact := h.contact
	if contact == "" {
		contact = ueContact
	}
	switch contact {
	case "*":
		// RFC 3261 10.2.2: the wildcard comes with Expires: 0.
		m.Add("Contact", "*")
		m.Add("Expires", "0")
	case noContact:
		// RFC 3261 10.2.3: a REGISTER without a Contact fetches the
		// bindings. Its Expires means nothing, and a negative one leaves
		// the header field out.
		if expires >= 0 {
			m.Add("Expires", strconv.Itoa(expires))
		}
	default:
		m.Add("Contact", "<"+contact+">"+h.contactParams+";expires="+strconv.Itoa(expires))
	}
	m.Add("Path", "<sip:term@pcscf."+domain+":5060;lr>")
	for _, f := range h.extra {
		m.Add(f.Name, f.Value)
	}
	if authorization != "" {
		m.Add("Authorization", authorization)
	}
	ct, err := h.ue.SendRequest(m, sip.Destination{Transport: sip.UDP, Addr: h.scscf.LocalAddr()})
	if err != nil {
		h.t.Fatal(err)
	}
	var final *sip.Message
	for r := range ct.Responses() {
		final = r
	}
	if final == nil {
		h.t.Fatalf("no final response: %v", ct.Err())
	}
	return final
}

// answer builds the Authorization of the second REGISTER from a 401.
func answer(t *testing.T, resp *sip.Message, pass, integrity string) (string, sip.Credentials) {
	t.Helper()
	ch, err := sip.ParseChallenge(resp.Get("WWW-Authenticate"))
	if err != nil {
		t.Fatal(err)
	}
	c := sip.Credentials{Username: impi, Realm: ch.Realm, Nonce: ch.Nonce, URI: "sip:" + domain,
		Algorithm: "MD5", CNonce: "0a4f113b", QOP: "auth", NC: "00000001"}
	c.Response, err = sip.DigestResponse(sip.HA1(c.Algorithm, impi, ch.Realm, pass), sip.REGISTER, c)
	if err != nil {
		t.Fatal(err)
	}
	c.AuthParams.Set("integrity-protected", `"`+integrity+`"`)
	return c.String(), c
}

// noContact is the harness.contact of a REGISTER that fetches the bindings.
const noContact = "no Contact"

// initial is the first REGISTER of TS 24.229 5.1.1.2.3: empty nonce and
// response, and no integrity-protected because the P-CSCF has no IP
// association yet.
var initial = `Digest username="` + impi + `", realm="` + domain + `", nonce="", uri="sip:` + domain + `", response=""`

// The S-CSCF learns which HSS serves the user from the Origin-Host of
// the MAA and names it in the Destination-Host of the requests that
// follow, while the MAR of an initial registration names none and goes
// to the realm (TS 29.229 5.5, TS 29.228 Table 6.3.1 and Table
// 6.1.2.1). A farm of HSS instances therefore keeps a started
// registration at the instance that answered first, and only the
// requests without a Destination-Host can go to another instance.
func TestTheSARNamesTheHSSThatAnsweredTheMAR(t *testing.T) {
	h := newHarness(t, Config{})
	callID := sip.NewCallID()

	r := h.register(callID, 1, 600000, initial)
	auth, _ := answer(t, r, password, "ip-assoc-pending")
	if r := h.register(callID, 2, 600000, auth); r.StatusCode != 200 {
		t.Fatalf("registration got %d, want 200", r.StatusCode)
	}
	dereg := `Digest username="` + impi + `", realm="` + domain + `", nonce="", uri="sip:` + domain + `", response="", integrity-protected="ip-assoc-yes"`
	if r := h.register(callID, 3, 0, dereg); r.StatusCode != 200 {
		t.Fatalf("deregistration got %d, want 200", r.StatusCode)
	}
	want := []routedTo{
		{"MAR", ""},
		{"SAR", "hss." + domain},
		{"SAR", "hss." + domain},
	}
	if got := h.hss.requestRouting(); !slices.Equal(got, want) {
		t.Errorf("the Cx requests went to %+v, want %+v", got, want)
	}
}

func TestRegistrationWithSIPDigest(t *testing.T) {
	h := newHarness(t, Config{})
	callID := sip.NewCallID()

	r := h.register(callID, 1, 600000, initial)
	if r.StatusCode != 401 {
		t.Fatalf("first REGISTER got %d, want 401", r.StatusCode)
	}
	ch, err := sip.ParseChallenge(r.Get("WWW-Authenticate"))
	if err != nil || ch.Realm != domain || ch.Nonce == "" || len(ch.QOP) != 1 || ch.QOP[0] != "auth" {
		t.Fatalf("WWW-Authenticate = %q (%v)", r.Get("WWW-Authenticate"), err)
	}

	auth, creds := answer(t, r, password, "ip-assoc-pending")
	r = h.register(callID, 2, 600000, auth)
	if r.StatusCode != 200 {
		t.Fatalf("second REGISTER got %d, want 200", r.StatusCode)
	}
	if got := r.Get("Service-Route"); got != "<sip:orig@scscf."+domain+":5060;lr>" {
		t.Errorf("Service-Route = %q", got)
	}
	if got := r.Get("P-Associated-URI"); got != "<"+impu+">" {
		t.Errorf("P-Associated-URI = %q", got)
	}
	if got := r.Get("Path"); got != "<sip:term@pcscf."+domain+":5060;lr>" {
		t.Errorf("Path = %q", got)
	}
	// 600000 s is shortened to MaxExpires.
	if got := r.Get("Contact"); !strings.HasSuffix(got, ";expires=3600") {
		t.Errorf("Contact = %q, want expires=3600", got)
	}
	rspauth, _ := sip.DigestResponse(sip.HA1(creds.Algorithm, impi, domain, password), "", creds)
	if got := r.Get("Authentication-Info"); !strings.Contains(got, `rspauth="`+rspauth+`"`) {
		t.Errorf("Authentication-Info = %q, want rspauth %s", got, rspauth)
	}

	// Deregistration over the existing IP association (TS 24.229
	// 5.4.1.4.1).
	dereg := `Digest username="` + impi + `", realm="` + domain + `", nonce="", uri="sip:` + domain + `", response="", integrity-protected="ip-assoc-yes"`
	r = h.register(callID, 3, 0, dereg)
	if r.StatusCode != 200 || !strings.HasSuffix(r.Get("Contact"), ";expires=0") {
		t.Fatalf("deregistration got %d %q", r.StatusCode, r.Get("Contact"))
	}
	want := []cx.ServerAssignmentType{cx.AssignRegistration, cx.UserDeregistration}
	if got := h.hss.assignments(); !slices.Equal(got, want) {
		t.Errorf("SARs = %v, want %v", got, want)
	}
}

// A deregistration whose SAR gets no SAA leaves the S-CSCF unable to
// tell whether the HSS took it. The S-CSCF keeps the registration and
// answers 500, and the UE deregisters again, which brings the S-CSCF
// and the HSS to the same state whichever way the SAR went missing.
func TestDeregistrationWithoutAnSAA(t *testing.T) {
	dereg := `Digest username="` + impi + `", realm="` + domain + `", nonce="", uri="sip:` + domain + `", response="", integrity-protected="ip-assoc-yes"`
	register := func(t *testing.T, h *harness, callID string) {
		t.Helper()
		r := h.register(callID, 1, 600000, initial)
		auth, _ := answer(t, r, password, "ip-assoc-pending")
		if r := h.register(callID, 2, 600000, auth); r.StatusCode != 200 {
			t.Fatalf("registration got %d, want 200", r.StatusCode)
		}
	}
	registered := func(t *testing.T, h *harness) (Registration, bool) {
		t.Helper()
		reg, ok, err := h.store.Registration(t.Context(), impi)
		if err != nil {
			t.Fatal(err)
		}
		return reg, ok
	}
	for _, tc := range []struct {
		name string
		lost lostAt
		// held is the registration state that the HSS holds once the
		// SAR has gone missing.
		held hss.RegistrationState
	}{
		{"the SAR does not reach the HSS", requestLost, hss.Registered},
		{"the HSS takes the SAR and the SAA is lost", answerLost, hss.NotRegistered},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, Config{})
			callID := sip.NewCallID()
			register(t, h, callID)
			h.hss.lose(cx.UserDeregistration, tc.lost)
			if r := h.register(callID, 3, 0, dereg); r.StatusCode != 500 {
				t.Fatalf("deregistration without an SAA got %d, want 500", r.StatusCode)
			}
			if _, ok := registered(t, h); !ok {
				t.Error("the registration is gone after a deregistration that got no SAA")
			}
			if got := h.hss.subscriber(t).State; got != tc.held {
				t.Errorf("the HSS holds the user %v, want %v", got, tc.held)
			}

			if r := h.register(callID, 4, 0, dereg); r.StatusCode != 200 || !strings.HasSuffix(r.Get("Contact"), ";expires=0") {
				t.Fatalf("the deregistration sent again got %d %q, want 200 with expires=0", r.StatusCode, r.Get("Contact"))
			}
			if _, ok := registered(t, h); ok {
				t.Error("the registration stays after the deregistration sent again")
			}
			if sub := h.hss.subscriber(t); sub.State != hss.NotRegistered || sub.ServerName != "" {
				t.Errorf("the HSS holds the user %v at %q, want %v at none", sub.State, sub.ServerName, hss.NotRegistered)
			}
			want := []cx.ServerAssignmentType{cx.AssignRegistration, cx.UserDeregistration, cx.UserDeregistration}
			if got := h.hss.assignments(); !slices.Equal(got, want) {
				t.Errorf("SARs = %v, want %v", got, want)
			}
		})
	}

	// A REGISTER that comes while the SAR is out waits for the lock of
	// the user, and registers once the deregistration has failed. The
	// HSS has taken the SAR, so the registration starts afresh there.
	t.Run("a registration that comes during the deregistration", func(t *testing.T) {
		h := newHarness(t, Config{})
		callID := sip.NewCallID()
		register(t, h, callID)
		release := make(chan struct{})
		h.hss.stall(impi, release)
		h.hss.lose(cx.UserDeregistration, answerLost)
		deregistered := make(chan int, 1)
		go func() { deregistered <- h.register(callID, 3, 0, dereg).StatusCode }()
		if !came(3*time.Second, func() bool { return len(h.hss.assignments()) == 2 }) {
			t.Fatalf("SARs = %v, want the deregistration's to have gone out", h.hss.assignments())
		}
		newCallID := sip.NewCallID()
		challenged := make(chan *sip.Message, 1)
		go func() { challenged <- h.register(newCallID, 1, 600000, initial) }()
		close(release)
		select {
		case code := <-deregistered:
			if code != 500 {
				t.Errorf("deregistration without an SAA got %d, want 500", code)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the deregistration got no final response within 5 s")
		}
		var r *sip.Message
		select {
		case r = <-challenged:
		case <-time.After(5 * time.Second):
			t.Fatal("the new REGISTER got no final response within 5 s")
		}
		auth, _ := answer(t, r, password, "ip-assoc-pending")
		if r := h.register(newCallID, 2, 600000, auth); r.StatusCode != 200 {
			t.Fatalf("the new registration got %d, want 200", r.StatusCode)
		}
		if reg, ok := registered(t, h); !ok || reg.CallID != newCallID {
			t.Errorf("the S-CSCF holds %+v (%v), want the registration of Call-ID %s", reg, ok, newCallID)
		}
		if sub := h.hss.subscriber(t); sub.State != hss.Registered || sub.ServerName != h.role.cfg.ServerName {
			t.Errorf("the HSS holds the user %v at %q, want %v at %s", sub.State, sub.ServerName, hss.Registered, h.role.cfg.ServerName)
		}
	})
}

func TestWrongPasswordIsForbidden(t *testing.T) {
	h := newHarness(t, Config{})
	callID := sip.NewCallID()
	r := h.register(callID, 1, 600000, initial)
	auth, _ := answer(t, r, "wrong-password", "ip-assoc-pending")
	if r := h.register(callID, 2, 600000, auth); r.StatusCode != 403 {
		t.Fatalf("wrong password got %d, want 403", r.StatusCode)
	}
	if got := h.hss.assignments(); !slices.Equal(got, []cx.ServerAssignmentType{cx.AuthenticationFailure}) {
		t.Errorf("SARs = %v, want AUTHENTICATION_FAILURE", got)
	}
}

func TestAnswerOnAnotherCallIDIsForbidden(t *testing.T) {
	h := newHarness(t, Config{})
	r := h.register(sip.NewCallID(), 1, 600000, initial)
	auth, _ := answer(t, r, password, "ip-assoc-pending")
	if r := h.register(sip.NewCallID(), 2, 600000, auth); r.StatusCode != 403 {
		t.Fatalf("answer with a new Call-ID got %d, want 403", r.StatusCode)
	}
}

func TestRegisterWithoutAuthorizationIsChallenged(t *testing.T) {
	// A softphone sends no Authorization at first; the private identity
	// then comes from To (TS 24.229 5.4.1.1 item 3).
	h := newHarness(t, Config{})
	if r := h.register(sip.NewCallID(), 1, 3600, ""); r.StatusCode != 401 {
		t.Fatalf("REGISTER without Authorization got %d, want 401", r.StatusCode)
	}
}

func TestTooBriefIntervalGets423(t *testing.T) {
	h := newHarness(t, Config{MinExpires: time.Minute})
	r := h.register(sip.NewCallID(), 1, 10, initial)
	if r.StatusCode != 423 || r.Get("Min-Expires") != "60" {
		t.Fatalf("got %d Min-Expires %q, want 423 and 60", r.StatusCode, r.Get("Min-Expires"))
	}
}

func TestRegistrationExpires(t *testing.T) {
	h := newHarness(t, Config{MinExpires: time.Second, MaxExpires: time.Second})
	callID := sip.NewCallID()
	r := h.register(callID, 1, 600000, initial)
	auth, _ := answer(t, r, password, "ip-assoc-pending")
	if r := h.register(callID, 2, 600000, auth); r.StatusCode != 200 {
		t.Fatalf("got %d", r.StatusCode)
	}
	waitForAssignments(t, h.hss, cx.AssignRegistration, cx.TimeoutDeregistration)
}

// TestAnotherSCSCFTookTheUserOver: the user registered again at another
// S-CSCF, whose MAR took the user over at the HSS (TS 29.228 8.1.1),
// while this S-CSCF still has the registration. When the registration
// ends, by expiry or by the UE, the HSS answers the SAR with
// DIAMETER_ERROR_IDENTITY_ALREADY_REGISTERED and keeps the user at the
// other S-CSCF (8.1.2). The S-CSCF removes the registration all the
// same, and the UE gets its 200. A protected re-registration with IMS
// AKA needs no new authentication here (TS 24.229 5.4.1.2.2 step 1), so
// no MAR takes the user back and its SAR is refused too: the UE gets
// 500, and the S-CSCF keeps the registration as it was until it expires
// (8.1.1).
func TestAnotherSCSCFTookTheUserOver(t *testing.T) {
	const other = "sip:scscf2." + domain + ":5060"
	hdr := diameter.Header{SessionID: "scscf2;1;1", OriginHost: "scscf2." + domain, OriginRealm: domain, DestinationRealm: domain}
	toHSS := func(t *testing.T, f *fakeHSS, m *diam.Message) *diam.Message {
		t.Helper()
		b, err := m.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		req, err := diam.ReadMessage(bytes.NewReader(b), dict.Default)
		if err != nil {
			t.Fatal(err)
		}
		return f.hss.Handle(req)
	}
	takeOver := func(t *testing.T, f *fakeHSS, scheme string) {
		t.Helper()
		maa, err := cx.ParseMultimediaAuthAnswer(toHSS(t, f, cx.MultimediaAuthRequest{Header: hdr, UserName: impi, PublicIdentity: impu,
			SIPAuthenticationScheme: scheme, SIPNumberAuthItems: 1, ServerName: other}.Message()))
		if err != nil || !maa.Result.Success() {
			t.Fatalf("MAA to the other S-CSCF = %+v (%v)", maa, err)
		}
		saa, err := cx.ParseServerAssignmentAnswer(toHSS(t, f, cx.ServerAssignmentRequest{Header: hdr, UserName: impi,
			PublicIdentities: []string{impu}, ServerName: other, ServerAssignmentType: cx.AssignRegistration}.Message()))
		if err != nil || !saa.Result.Success() {
			t.Fatalf("SAA to the other S-CSCF = %+v (%v)", saa, err)
		}
	}
	// calledAtTheOther fails the test unless the HSS still sends a call
	// to the user to the other S-CSCF.
	calledAtTheOther := func(t *testing.T, f *fakeHSS) {
		t.Helper()
		lia, err := cx.ParseLocationInfoAnswer(toHSS(t, f, cx.LocationInfoRequest{Header: hdr, PublicIdentity: impu}.Message()))
		if err != nil || !lia.Result.Success() || lia.ServerName != other {
			t.Errorf("LIA = %+v (%v), want DIAMETER_SUCCESS with %s", lia, err, other)
		}
	}
	registered := func(t *testing.T, h *harness) bool {
		t.Helper()
		_, ok, err := h.store.Registration(t.Context(), impi)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	register := func(t *testing.T, h *harness, callID string) {
		t.Helper()
		r := h.register(callID, 1, 600000, initial)
		auth, _ := answer(t, r, password, "ip-assoc-pending")
		if r := h.register(callID, 2, 600000, auth); r.StatusCode != 200 {
			t.Fatalf("registration got %d, want 200", r.StatusCode)
		}
	}

	t.Run("expiry", func(t *testing.T) {
		h := newHarness(t, Config{MinExpires: time.Second, MaxExpires: time.Second})
		register(t, h, sip.NewCallID())
		takeOver(t, h.hss, cx.SchemeUnknown)
		waitForAssignments(t, h.hss, cx.AssignRegistration, cx.TimeoutDeregistration)
		// The S-CSCF removes the registration once it has the SAA,
		// after the fake HSS counted the SAR.
		if !came(3*time.Second, func() bool { return !registered(t, h) }) {
			t.Error("the registration stays after its expiry")
		}
		calledAtTheOther(t, h.hss)
	})
	// The first SAR of the expiry does not reach the HSS, and the user
	// registers at the other S-CSCF before the expiry is claimed again.
	// The SAR sent again is refused, and leaves the user at the other
	// S-CSCF: the S-CSCF takes the refusal for the HSS's answer, removes
	// its registration and sends the SAR no more.
	t.Run("expiry whose first SAR got no answer", func(t *testing.T) {
		h := newHarness(t, Config{MinExpires: time.Second, MaxExpires: time.Second, ExpiryLease: time.Second})
		h.hss.lose(cx.TimeoutDeregistration, requestLost)
		register(t, h, sip.NewCallID())
		waitForAssignments(t, h.hss, cx.AssignRegistration, cx.TimeoutDeregistration)
		takeOver(t, h.hss, cx.SchemeUnknown)
		waitForAssignments(t, h.hss, cx.AssignRegistration, cx.TimeoutDeregistration, cx.TimeoutDeregistration)
		if !came(3*time.Second, func() bool { return !registered(t, h) }) {
			t.Error("the registration stays after the HSS refused its SAR")
		}
		calledAtTheOther(t, h.hss)
		if came(watch, func() bool { return len(h.hss.assignments()) > 3 }) {
			t.Errorf("SARs = %v, want no more after the refusal", h.hss.assignments())
		}
	})
	t.Run("deregistration by the UE", func(t *testing.T) {
		h := newHarness(t, Config{})
		callID := sip.NewCallID()
		register(t, h, callID)
		takeOver(t, h.hss, cx.SchemeUnknown)
		dereg := `Digest username="` + impi + `", realm="` + domain + `", nonce="", uri="sip:` + domain + `", response="", integrity-protected="ip-assoc-yes"`
		if r := h.register(callID, 3, 0, dereg); r.StatusCode != 200 || !strings.HasSuffix(r.Get("Contact"), ";expires=0") {
			t.Fatalf("deregistration got %d %q, want 200 with expires=0", r.StatusCode, r.Get("Contact"))
		}
		waitForAssignments(t, h.hss, cx.AssignRegistration, cx.UserDeregistration)
		if registered(t, h) {
			t.Error("the registration stays after the deregistration")
		}
		calledAtTheOther(t, h.hss)
	})
	t.Run("protected re-registration with IMS AKA", func(t *testing.T) {
		h := newAKAHarness(t)
		callID := sip.NewCallID()
		ch := akaChallenge(t, h.register(callID, 1, 600000, akaInitial))
		res, err := authenticate(t, aka.NewUSIM(testSet1, 0), ch)
		if err != nil {
			t.Fatal(err)
		}
		creds := akaAnswer(ch, akaPassword(ch, res), sip.IntegrityProtectedYes)
		if r := h.register(callID, 2, 600000, creds.String()); r.StatusCode != 200 {
			t.Fatalf("registration got %d, want 200", r.StatusCode)
		}
		before, _, err := h.store.Registration(t.Context(), impi)
		if err != nil {
			t.Fatal(err)
		}
		takeOver(t, h.hss, cx.SchemeDigestAKAv1MD5)
		if r := h.register(callID, 3, 600000, creds.String()); r.StatusCode != 500 {
			t.Fatalf("protected re-registration got %d, want 500", r.StatusCode)
		}
		waitForAssignments(t, h.hss, cx.AssignRegistration, cx.ReRegistration)
		if after, ok, err := h.store.Registration(t.Context(), impi); err != nil || !ok || !reflect.DeepEqual(after, before) {
			t.Errorf("the registration is %+v (%v, %v) after the refused re-registration, want it as it was, %+v", after, ok, err, before)
		}
		calledAtTheOther(t, h.hss)
	})
}

func TestRegAwaitAuthExpiry(t *testing.T) {
	h := newHarness(t, Config{RegAwaitAuth: 100 * time.Millisecond})
	h.register(sip.NewCallID(), 1, 600000, initial)
	waitForAssignments(t, h.hss, cx.AuthenticationTimeout)
}

// The SAR of an authentication that timed out goes out again when its
// answer does not come: nothing else tells the HSS of a challenge that
// no REGISTER answered, and until the HSS is told it keeps the
// authentication pending with this S-CSCF assigned (TS 29.228 6.1.2.1,
// 6.3.1). The expiry stays in the Store for another claim, so the
// instance that claims it next sends the SAR again, and the HSS reaches
// the same state whether it took the first SAR or not.
func TestTheSAROfAnAuthenticationTimeoutIsSentAgain(t *testing.T) {
	for _, tc := range []struct {
		name string
		lost lostAt
	}{
		{"the SAR does not reach the HSS", requestLost},
		{"the HSS takes the SAR and the SAA is lost", answerLost},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, Config{RegAwaitAuth: time.Second, ExpiryLease: 100 * time.Millisecond})
			h.hss.lose(cx.AuthenticationTimeout, tc.lost)
			if r := h.register(sip.NewCallID(), 1, 600000, initial); r.StatusCode != 401 {
				t.Fatalf("REGISTER got %d, want 401", r.StatusCode)
			}
			waitForAssignments(t, h.hss, cx.AuthenticationTimeout, cx.AuthenticationTimeout)
			// The fake HSS counts a SAR when it arrives, before the HSS
			// stub takes it and before the S-CSCF reads the SAA and
			// removes the challenge. The sweep marks the expiry done only
			// once the handler that got the SAA has returned, so the HSS
			// has been told, and the S-CSCF has acted on its answer, by
			// then.
			if !came(3*time.Second, func() bool { return h.failing.handled(RegAwaitAuthExpiry) > 0 }) {
				t.Fatalf("the expiry was never marked done after the SARs %v", h.hss.assignments())
			}
			if sub := h.hss.subscriber(t); sub.State != hss.NotRegistered || sub.ServerName != "" || sub.AuthenticationPending {
				t.Errorf("the HSS holds the user %v at %q with the authentication pending %v, want %v at no S-CSCF with none pending",
					sub.State, sub.ServerName, sub.AuthenticationPending, hss.NotRegistered)
			}
			if _, ok, err := h.store.Challenge(t.Context(), impi); err != nil || ok {
				t.Errorf("the challenge is %v (%v) once the HSS has been told, want it gone", ok, err)
			}
		})
	}
}

// An HSS that answers the SAR has had its say, and the same SAR would
// only hear it again: DIAMETER_ERROR_USER_UNKNOWN ends the attempts.
// DIAMETER_UNABLE_TO_COMPLY does not, because the HSS answers it when
// it cannot serve the request and then changes no registration state
// (TS 29.228 6.1.2.1), which a later SAR may still find it able to do.
func TestTheSAROfAnAuthenticationTimeoutAfterARefusal(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result diameter.Result
		want   []cx.ServerAssignmentType
	}{
		{"DIAMETER_UNABLE_TO_COMPLY", diameter.Base(diameter.DiameterUnableToComply),
			[]cx.ServerAssignmentType{cx.AuthenticationTimeout, cx.AuthenticationTimeout}},
		{"DIAMETER_ERROR_USER_UNKNOWN", diameter.Experimental(cx.DiameterErrorUserUnknown),
			[]cx.ServerAssignmentType{cx.AuthenticationTimeout}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, Config{RegAwaitAuth: time.Second, ExpiryLease: 100 * time.Millisecond})
			h.hss.refuse(cx.AuthenticationTimeout, tc.result)
			if r := h.register(sip.NewCallID(), 1, 600000, initial); r.StatusCode != 401 {
				t.Fatalf("REGISTER got %d, want 401", r.StatusCode)
			}
			waitForAssignments(t, h.hss, tc.want...)
			if came(watch, func() bool { return len(h.hss.assignments()) > len(tc.want) }) {
				t.Errorf("SARs = %v, want %v", h.hss.assignments(), tc.want)
			}
		})
	}
}

// The SARs stop when the Store forgets the challenge, reg-await-auth
// after its Expires: the record that says whom to tell is gone by then,
// and the MAR of the next REGISTER of the user tells the HSS that the
// user is authenticating here again. An HSS that answers nothing
// therefore costs a bounded number of SARs, one per claim of the expiry,
// and the expiry does not stay in the Store for ever.
func TestTheSAROfAnAuthenticationTimeoutStopsWithTheChallenge(t *testing.T) {
	h := newHarness(t, Config{RegAwaitAuth: time.Second, ExpiryLease: 100 * time.Millisecond})
	if r := h.register(sip.NewCallID(), 1, 600000, initial); r.StatusCode != 401 {
		t.Fatalf("REGISTER got %d, want 401", r.StatusCode)
	}
	ch := heldChallenge(t, h)
	// From here the HSS answers nothing, as one that cannot be reached
	// does: every SAR ends with the claim of the expiry that sent it.
	h.hss.stall(impi, make(chan struct{}))
	if !came(3*time.Second, func() bool { return len(h.hss.assignments()) >= 2 }) {
		t.Fatalf("SARs = %v, want the SAR of AUTHENTICATION_TIMEOUT sent again while the Store holds the challenge",
			h.hss.assignments())
	}
	if !came(3*time.Second, func() bool {
		_, ok, err := h.store.Challenge(t.Context(), impi)
		return err == nil && !ok
	}) {
		t.Fatalf("the Store holds the challenge past its KeepUntil %v", ch.KeepUntil)
	}
	sent := len(h.hss.assignments())
	if came(watch, func() bool { return len(h.hss.assignments()) > sent }) {
		t.Errorf("SARs = %v, want no more than the %d sent while the Store held the challenge",
			h.hss.assignments(), sent)
	}
	if h.failing.handled(RegAwaitAuthExpiry) == 0 {
		t.Error("the expiry was never marked done, so it stays in the Store")
	}
}

// The SAR of a registration that expired goes out again when its answer
// does not come, as the SAR of an authentication that timed out does:
// until the HSS is told, it keeps the user registered at this S-CSCF
// (TS 29.228 6.1.2.1). The expiry stays in the Store for another claim,
// and the registration with it, so the instance that claims it next
// sends the SAR again, and the HSS reaches the same state whether it
// took the first SAR or not. The subscriber hears of the expiry once.
func TestTheSAROfATimeoutDeregistrationIsSentAgain(t *testing.T) {
	for _, tc := range []struct {
		name string
		lost lostAt
	}{
		{"the SAR does not reach the HSS", requestLost},
		{"the HSS takes the SAR and the SAA is lost", answerLost},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newSubscriberHarness(t, Config{MinExpires: time.Second, MaxExpires: 2 * time.Second, ExpiryLease: 100 * time.Millisecond})
			h.hss.lose(cx.TimeoutDeregistration, tc.lost)
			h.registerUser(sip.NewCallID())
			sub, got := h.subscribe(pcscfPath, "")
			nextNotify(t, got)
			_, doc := nextNotify(t, got)
			contactState(t, doc, 1, reginfo.Terminated, reginfo.Expired)
			waitEnd(t, sub)
			waitForAssignments(t, h.hss, cx.AssignRegistration, cx.TimeoutDeregistration, cx.TimeoutDeregistration)
			// As in TestTheSAROfAnAuthenticationTimeoutIsSentAgain, the
			// expiry is marked done only once the handler that got the SAA
			// has returned.
			if !came(3*time.Second, func() bool { return h.failing.handled(RegistrationExpiry) > 0 }) {
				t.Fatalf("the expiry was never marked done after the SARs %v", h.hss.assignments())
			}
			if sub := h.hss.subscriber(t); sub.State != hss.NotRegistered || sub.ServerName != "" {
				t.Errorf("the HSS holds the user %v at %q, want %v at no S-CSCF", sub.State, sub.ServerName, hss.NotRegistered)
			}
			if _, ok, err := h.store.Registration(t.Context(), impi); err != nil || ok {
				t.Errorf("the registration is %v (%v) once the HSS has been told, want it gone", ok, err)
			}
			// The subscription left the Store before its NOTIFY, so the
			// expiry handled again told it nothing more.
			if subs, err := h.store.SubscriptionsOf(t.Context(), impi); err != nil || len(subs) != 0 {
				t.Errorf("subscriptions after the expiry = %v (%v), want none", subs, err)
			}
			if came(watch, func() bool { return len(h.hss.assignments()) > 3 }) {
				t.Errorf("SARs = %v, want no more once the HSS has answered", h.hss.assignments())
			}
		})
	}
}

// While the HSS answers nothing, the SAR of the expiry goes out once
// per claim, and the registration stays in the Store. It is no binding
// all the while: the lookup of where to send a call for the user finds
// none. Once the HSS answers again, the next SAR gets through, and the
// registration leaves the Store.
func TestARegistrationWhoseExpiryTheHSSHasNotHeardIsNoBinding(t *testing.T) {
	h := newHarness(t, Config{MinExpires: time.Second, MaxExpires: time.Second, ExpiryLease: 100 * time.Millisecond})
	h.registerUser(sip.NewCallID())
	expired := heldRegistration(t, h)
	answering := make(chan struct{})
	var once sync.Once
	answer := func() { once.Do(func() { close(answering) }) }
	defer answer()
	h.hss.stall(impi, answering)
	if !came(3*time.Second, func() bool { return len(h.hss.assignments()) >= 3 }) {
		t.Fatalf("SARs = %v, want the SAR of TIMEOUT_DEREGISTRATION sent again while the HSS answers nothing", h.hss.assignments())
	}
	if reg := heldRegistration(t, h); !reg.Expires.Equal(expired.Expires) {
		t.Errorf("registration = %+v, want the expired one kept until the HSS answers, %+v", reg, expired)
	}
	if reg, ok, err := h.store.RegistrationOf(t.Context(), impu); err != nil || ok {
		t.Errorf("the binding of %s is %+v (%v, %v), want none once the registration has expired", impu, reg, ok, err)
	}
	answer()
	if !came(3*time.Second, func() bool {
		_, ok, err := h.store.Registration(t.Context(), impi)
		return err == nil && !ok
	}) {
		t.Fatalf("the registration stays after the HSS answered; SARs = %v", h.hss.assignments())
	}
	if sub := h.hss.subscriber(t); sub.State != hss.NotRegistered || sub.ServerName != "" {
		t.Errorf("the HSS holds the user %v at %q, want %v at no S-CSCF", sub.State, sub.ServerName, hss.NotRegistered)
	}
	for _, sar := range h.hss.assignments()[1:] {
		if sar != cx.TimeoutDeregistration {
			t.Errorf("SARs = %v, want TIMEOUT_DEREGISTRATION after the registration", h.hss.assignments())
			break
		}
	}
}

// The SARs of an expiry that the HSS never answers stop at the
// KeepUntil of the registration, reg-await-auth after its Expires, as
// those of a challenge do: the last attempt before then removes the
// registration, and the expiry is marked done. An HSS that answers
// nothing therefore costs a bounded number of SARs, and the expired
// registration does not stay in the Store for ever.
func TestTheSAROfATimeoutDeregistrationStopsAtTheKeepUntil(t *testing.T) {
	h := newHarness(t, Config{MinExpires: time.Second, MaxExpires: time.Second, RegAwaitAuth: time.Second, ExpiryLease: 100 * time.Millisecond})
	h.registerUser(sip.NewCallID())
	reg := heldRegistration(t, h)
	if want := reg.Expires.Add(time.Second); !reg.KeepUntil.Equal(want) {
		t.Fatalf("KeepUntil = %v, want reg-await-auth after the Expires, %v", reg.KeepUntil, want)
	}
	// From here the HSS answers nothing: every SAR ends with the claim
	// of the expiry that sent it.
	h.hss.stall(impi, make(chan struct{}))
	if !came(3*time.Second, func() bool { return len(h.hss.assignments()) >= 3 }) {
		t.Fatalf("SARs = %v, want the SAR of TIMEOUT_DEREGISTRATION sent again before the KeepUntil", h.hss.assignments())
	}
	if !came(3*time.Second, func() bool {
		_, ok, err := h.store.Registration(t.Context(), impi)
		return err == nil && !ok
	}) {
		t.Fatalf("the Store holds the registration past its KeepUntil %v", reg.KeepUntil)
	}
	sent := len(h.hss.assignments())
	if came(watch, func() bool { return len(h.hss.assignments()) > sent }) {
		t.Errorf("SARs = %v, want no more than the %d sent before the KeepUntil", h.hss.assignments(), sent)
	}
	if h.failing.handled(RegistrationExpiry) == 0 {
		t.Error("the expiry was never marked done, so it stays in the Store")
	}
}

// TestASlowExpiryHoldsUpNeitherAnotherNorClose: the HSS does not answer
// the SAR of one user's expiry, so that handler waits. The expiry of
// another user is handled all the same. Close lets the handler that
// waits finish, as it lets every handler (ims.Sweep), but waits for it
// no longer than its claim: after that the expiry is any instance's.
func TestASlowExpiryHoldsUpNeitherAnotherNorClose(t *testing.T) {
	const otherIMPI = "001010000000002@" + domain
	const lease = 2 * time.Second
	for _, tt := range []struct {
		name     string
		answered bool
	}{
		{"the HSS answers once Close has begun", true},
		{"the HSS never answers", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarnessWithHSS(t, Config{ExpiryLease: lease}, nil, hss.Config{},
				hss.Subscription{PrivateIdentity: impi, PublicIdentities: []string{impu}, Password: password})
			stalled := make(chan struct{})
			var once sync.Once
			answer := func() { once.Do(func() { close(stalled) }) }
			defer answer()
			h.hss.stall(impi, stalled)
			ctx := context.Background()
			// A registration of impi whose time is up: its handler sends the
			// SAR that the HSS leaves unanswered, and waits there.
			if err := h.store.PutRegistration(ctx, Registration{PrivateIdentity: impi, PublicIdentities: []string{impu},
				Contact: ueContact, Expires: time.Now().Add(-time.Second)}); err != nil {
				t.Fatal(err)
			}
			waitForAssignments(t, h.hss, cx.TimeoutDeregistration)

			// The rounds that follow go on claiming: the reg-await-auth of
			// another user, which runs out while that handler waits, is
			// handled.
			if err := h.store.PutChallenge(ctx, Challenge{PrivateIdentity: otherIMPI, PublicIdentity: impu, Nonce: "n1",
				Expires: time.Now().Add(-time.Second), KeepUntil: time.Now().Add(time.Hour)}); err != nil {
				t.Fatal(err)
			}
			if !came(3*time.Second, func() bool { return slices.Contains(h.hss.assignments(), cx.AuthenticationTimeout) }) {
				t.Fatalf("SARs = %v, want AUTHENTICATION_TIMEOUT while the other expiry waits for the HSS", h.hss.assignments())
			}
			closed := make(chan struct{})
			go func() {
				h.role.Close()
				close(closed)
			}()
			select {
			case <-closed:
				t.Fatal("Close cut short the handler that waits for the HSS")
			case <-time.After(lease / 4):
			}
			if tt.answered {
				answer()
			}
			select {
			case <-closed:
			case <-time.After(lease + 3*time.Second):
				t.Errorf("Close waited past the claim of the handler that waits for the HSS")
			}
		})
	}
}

func TestFailedReauthenticationKeepsTheRegistrationExpiry(t *testing.T) {
	h := newHarness(t, Config{MinExpires: time.Second, MaxExpires: time.Second})
	callID := sip.NewCallID()
	r := h.register(callID, 1, 600000, initial)
	auth, _ := answer(t, r, password, "ip-assoc-pending")
	if r := h.register(callID, 2, 600000, auth); r.StatusCode != 200 {
		t.Fatalf("registration got %d", r.StatusCode)
	}
	// A refresh that fails authentication: the user stays registered
	// until the registration expires (TS 24.229 5.4.1.2.3B).
	r = h.register(callID, 3, 600000, initial)
	auth, _ = answer(t, r, "wrong-password", "ip-assoc-yes")
	if r := h.register(callID, 4, 600000, auth); r.StatusCode != 403 {
		t.Fatalf("wrong refresh got %d, want 403", r.StatusCode)
	}
	waitForAssignments(t, h.hss, cx.AssignRegistration, cx.AuthenticationFailure, cx.TimeoutDeregistration)
}

// TestRegisterOutOfOrderLeavesTheBindingAlone: RFC 3261 10.3 steps 6 and
// 7. A REGISTER with the Call-ID of the stored binding and a CSeq that
// is not higher than the stored one fails, for the removal of the
// contact, for its refresh, and for the wildcard removal, and the
// binding and its expiry stay. A higher CSeq goes through. The
// de-registration over the IP association has no authentication in its
// way, so a late one from an earlier transaction would otherwise remove
// the contact that a newer REGISTER has just registered.
func TestRegisterOutOfOrderLeavesTheBindingAlone(t *testing.T) {
	h := newHarness(t, Config{})
	callID := sip.NewCallID()
	r := h.register(callID, 1, 600000, initial)
	auth, _ := answer(t, r, password, "ip-assoc-pending")
	if r := h.register(callID, 2, 600000, auth); r.StatusCode != 200 {
		t.Fatalf("registration got %d, want 200", r.StatusCode)
	}
	// A re-registration with CSeq 4 (3 got the challenge).
	r = h.register(callID, 3, 600000, initial)
	auth, _ = answer(t, r, password, "ip-assoc-yes")
	if r := h.register(callID, 4, 600000, auth); r.StatusCode != 200 {
		t.Fatalf("re-registration got %d, want 200", r.StatusCode)
	}
	stored, ok, err := h.store.Registration(context.Background(), impi)
	if err != nil || !ok || stored.CSeq != 4 {
		t.Fatalf("stored registration = %+v, %v, %v; want CSeq 4", stored, ok, err)
	}

	dereg := `Digest username="` + impi + `", realm="` + domain + `", nonce="", uri="sip:` + domain + `", response="", integrity-protected="ip-assoc-yes"`
	for _, cseq := range []int{3, 4} {
		if r := h.register(callID, cseq, 0, dereg); r.StatusCode != 500 {
			t.Errorf("de-registration with CSeq %d got %d, want 500", cseq, r.StatusCode)
		}
	}
	// A refresh that answers a challenge with a CSeq that is not higher.
	r = h.register(callID, 3, 600000, initial)
	auth, _ = answer(t, r, password, "ip-assoc-yes")
	if r := h.register(callID, 4, 600000, auth); r.StatusCode != 500 {
		t.Errorf("refresh with CSeq 4 got %d, want 500", r.StatusCode)
	}
	after, ok, err := h.store.Registration(context.Background(), impi)
	if err != nil || !ok || after.Contact != stored.Contact || !after.Expires.Equal(stored.Expires) || after.CSeq != 4 {
		t.Fatalf("registration after the refusals = %+v, %v, %v; want %+v", after, ok, err, stored)
	}
	if got := h.hss.assignments(); !slices.Equal(got, []cx.ServerAssignmentType{cx.AssignRegistration, cx.ReRegistration}) {
		t.Errorf("SARs = %v: a refused REGISTER must not reach the HSS", got)
	}

	h.contact = "*"
	if r := h.register(callID, 4, 0, dereg); r.StatusCode != 500 {
		t.Errorf("wildcard de-registration with CSeq 4 got %d, want 500", r.StatusCode)
	}
	h.contact = ""

	// A different Call-ID is a different UA registration, whatever its CSeq.
	other := sip.NewCallID()
	r = h.register(other, 1, 600000, initial)
	auth, _ = answer(t, r, password, "ip-assoc-yes")
	if r := h.register(other, 2, 600000, auth); r.StatusCode != 200 {
		t.Errorf("refresh with another Call-ID got %d, want 200", r.StatusCode)
	}
	// A higher CSeq removes the binding.
	if r := h.register(other, 3, 0, dereg); r.StatusCode != 200 {
		t.Errorf("de-registration with a higher CSeq got %d, want 200", r.StatusCode)
	}
	if _, ok, _ := h.store.Registration(context.Background(), impi); ok {
		t.Errorf("the registration is still stored after the de-registration")
	}
}

// TestRegisterWithoutContactFetchesTheBinding: RFC 3261 10.2.3 and 10.3
// steps 6 and 8. A REGISTER without a Contact is authenticated like any
// other, and then answers with the bindings as they are: a registered
// user gets the stored contact with the time it has left, and the
// registration, its expiry and the HSS stay as they were, whatever the
// Expires of the query says. A user who is not registered gets a 200
// without a Contact, and no binding is made for it.
func TestRegisterWithoutContactFetchesTheBinding(t *testing.T) {
	h := newHarness(t, Config{})
	ctx := context.Background()
	callID := sip.NewCallID()

	// Not registered: the query is authenticated, and makes no binding.
	h.contact = noContact
	r := h.register(callID, 1, -1, initial)
	auth, _ := answer(t, r, password, "ip-assoc-pending")
	r = h.register(callID, 2, -1, auth)
	if r.StatusCode != 200 || r.Get("Contact") != "" {
		t.Fatalf("query of an unregistered user got %d with Contact %q, want 200 without one", r.StatusCode, r.Get("Contact"))
	}
	if _, ok, err := h.store.Registration(ctx, impi); err != nil || ok {
		t.Fatalf("the query of an unregistered user stored a registration (%v, %v)", ok, err)
	}
	if got := h.hss.assignments(); len(got) != 0 {
		t.Errorf("SARs = %v: a query must send none", got)
	}

	// Registered: the query leaves the contact and its expiry alone.
	h.contact = ""
	r = h.register(callID, 3, 600000, initial)
	auth, _ = answer(t, r, password, "ip-assoc-pending")
	if r := h.register(callID, 4, 600000, auth); r.StatusCode != 200 {
		t.Fatalf("registration got %d, want 200", r.StatusCode)
	}
	stored, ok, err := h.store.Registration(ctx, impi)
	if err != nil || !ok || stored.Contact != ueContact {
		t.Fatalf("stored registration = %+v, %v, %v; want the contact %s", stored, ok, err, ueContact)
	}

	h.contact = noContact
	// The Expires of a query is not an interval: 5 would be below
	// Min-Expires here, and 0 would read as a de-registration. A
	// negative one sends no Expires, so the default interval would apply.
	for i, expires := range []int{-1, 0, 5, 7200} {
		r = h.register(callID, 5+2*i, expires, `Digest username="`+impi+`", realm="`+domain+`", nonce="", uri="sip:`+domain+`", response="", integrity-protected="ip-assoc-yes"`)
		auth, _ = answer(t, r, password, "ip-assoc-yes")
		r = h.register(callID, 6+2*i, expires, auth)
		if r.StatusCode != 200 {
			t.Fatalf("query with Expires %d got %d, want 200", expires, r.StatusCode)
		}
		na, err := sip.ParseNameAddr(r.Get("Contact"))
		if err != nil || na.URI != ueContact {
			t.Fatalf("query with Expires %d answered Contact %q, want the stored contact", expires, r.Get("Contact"))
		}
		left, _ := na.Params.Get("expires")
		if n, err := strconv.Atoi(left); err != nil || n < 1 || n > 3600 {
			t.Errorf("expires of the answered contact = %q, want what is left of the stored interval", left)
		}
		if len(r.GetAll("P-Associated-URI")) == 0 || r.Get("Service-Route") == "" || len(r.GetAll("Path")) == 0 {
			t.Errorf("the answer lacks P-Associated-URI, Service-Route or Path: %v", r)
		}
	}
	// An Expires that does not read is no interval either: the S-CSCF
	// does not read the Expires of a query (RFC 3261 10.3 step 6).
	h.extra = []sip.HeaderField{{Name: "Expires", Value: "abc"}}
	r = h.register(callID, 13, -1, `Digest username="`+impi+`", realm="`+domain+`", nonce="", uri="sip:`+domain+`", response="", integrity-protected="ip-assoc-yes"`)
	auth, _ = answer(t, r, password, "ip-assoc-yes")
	if r = h.register(callID, 14, -1, auth); r.StatusCode != 200 {
		t.Errorf("query with an Expires that does not read got %d, want 200", r.StatusCode)
	}
	h.extra = nil
	after, ok, err := h.store.Registration(ctx, impi)
	if err != nil || !ok || after.Contact != stored.Contact || !after.Expires.Equal(stored.Expires) || after.ContactID != stored.ContactID {
		t.Fatalf("registration after the queries = %+v, %v, %v; want %+v", after, ok, err, stored)
	}
	if got := h.hss.assignments(); !slices.Equal(got, []cx.ServerAssignmentType{cx.AssignRegistration}) {
		t.Errorf("SARs = %v: a query must send none", got)
	}
}

// TestRegisterWithAContactThatIsNoSIPURIGets400: a Contact that names
// the sip scheme but that the parser refuses, or that has no scheme
// at all, cannot be bound: the S-CSCF
// could neither reach the UE at it nor hand it to the P-CSCF. A host in
// brackets that is no IPv6 address, or a bracket left open, is malformed
// (RFC 3261 25.1, 21.4.1); the grammar takes any digits as a port, but no
// request can be sent to one above 65535, and the parser refuses such a
// port wherever it reads a URI. The registrar answers 400 to the initial
// registration, the re-registration and the deregistration alike, asks
// the HSS nothing, and the binding that the user holds stays as it was.
func TestRegisterWithAContactThatIsNoSIPURIGets400(t *testing.T) {
	for _, contact := range []string{
		"sip:ue@[192.0.2.10]:5060",
		"sip:ue@[" + domain + "]",
		"sip:ue@[2001:db8::1:5060",
		"sip:ue@192.0.2.10:99999",
		// No scheme: a scheme starts with a letter (RFC 3986 3.1).
		"1:2",
	} {
		t.Run(contact, func(t *testing.T) {
			h := newHarness(t, Config{})
			ctx := context.Background()
			callID := sip.NewCallID()

			h.contact = contact
			if r := h.register(callID, 1, 600000, initial); r.StatusCode != 400 {
				t.Fatalf("initial registration got %d, want 400", r.StatusCode)
			}
			if _, ok, err := h.store.Registration(ctx, impi); err != nil || ok {
				t.Fatalf("the refused registration is stored (%v, %v)", ok, err)
			}
			if got := h.hss.requestRouting(); len(got) != 0 {
				t.Fatalf("Cx requests %v: a refused REGISTER must send none", got)
			}

			h.contact = ""
			r := h.register(callID, 2, 600000, initial)
			auth, _ := answer(t, r, password, "ip-assoc-pending")
			if r := h.register(callID, 3, 600000, auth); r.StatusCode != 200 {
				t.Fatalf("registration of %s got %d, want 200", ueContact, r.StatusCode)
			}
			stored, _, _ := h.store.Registration(ctx, impi)

			h.contact = contact
			protected := `Digest username="` + impi + `", realm="` + domain + `", nonce="", uri="sip:` + domain + `", response="", integrity-protected="ip-assoc-yes"`
			for _, expires := range []int{600000, 0} {
				if r := h.register(callID, 4, expires, protected); r.StatusCode != 400 {
					t.Errorf("REGISTER with Expires %d got %d, want 400", expires, r.StatusCode)
				}
			}
			after, ok, err := h.store.Registration(ctx, impi)
			if err != nil || !ok || after.Contact != stored.Contact || !after.Expires.Equal(stored.Expires) || after.CSeq != stored.CSeq {
				t.Errorf("registration after the refusals = %+v, %v, %v; want %+v", after, ok, err, stored)
			}
			if got := h.hss.assignments(); !slices.Equal(got, []cx.ServerAssignmentType{cx.AssignRegistration}) {
				t.Errorf("SARs = %v: a refused REGISTER must send none", got)
			}
		})
	}
}

// TestRegisterWithALaterContactThatDoesNotReadGets400: a value that is
// no name-addr at all (no scheme, no closing bracket) is unreadable too,
// wherever it stands, and so is "*" next to any other Contact: the
// wildcard is a REGISTER of its own (RFC 3261 10.2.2), and the request
// is processed whole or not at all (10.3). The registrar answers 400 to
// the initial registration, the re-registration and the deregistration,
// asks the HSS nothing, and the binding stays as it was.
func TestRegisterWithALaterContactThatDoesNotReadGets400(t *testing.T) {
	for _, c := range []struct {
		name string
		// contact is the Contact of the harness ("*" brings Expires: 0),
		// and extra the header fields that follow it.
		contact string
		extra   []sip.HeaderField
	}{
		{"no scheme second", "", []sip.HeaderField{{Name: "Contact", Value: "<1:2>"}}},
		{"no closing bracket second", "", []sip.HeaderField{{Name: "Contact", Value: "<sip:a@b"}}},
		{"no scheme second in one row", "", []sip.HeaderField{{Name: "Contact", Value: "<sip:ue2@192.0.2.20>, <1:2>"}}},
		{"wildcard second", "", []sip.HeaderField{{Name: "Contact", Value: "*"}}},
		{"wildcard first, a contact second", "*", []sip.HeaderField{{Name: "Contact", Value: "<sip:ue2@192.0.2.20>"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, Config{})
			ctx := context.Background()
			callID := sip.NewCallID()

			h.contact, h.extra = c.contact, c.extra
			if r := h.register(callID, 1, 600000, initial); r.StatusCode != 400 {
				t.Fatalf("initial registration got %d, want 400", r.StatusCode)
			}
			if _, ok, err := h.store.Registration(ctx, impi); err != nil || ok {
				t.Fatalf("the refused registration is stored (%v, %v)", ok, err)
			}
			if got := h.hss.requestRouting(); len(got) != 0 {
				t.Fatalf("Cx requests %v: a refused REGISTER must send none", got)
			}

			h.contact, h.extra = "", nil
			r := h.register(callID, 2, 600000, initial)
			auth, _ := answer(t, r, password, "ip-assoc-pending")
			if r := h.register(callID, 3, 600000, auth); r.StatusCode != 200 {
				t.Fatalf("registration of %s got %d, want 200", ueContact, r.StatusCode)
			}
			stored, _, _ := h.store.Registration(ctx, impi)

			h.contact, h.extra = c.contact, c.extra
			protected := `Digest username="` + impi + `", realm="` + domain + `", nonce="", uri="sip:` + domain + `", response="", integrity-protected="ip-assoc-yes"`
			for _, expires := range []int{600000, 0} {
				if r := h.register(callID, 4, expires, protected); r.StatusCode != 400 {
					t.Errorf("REGISTER with Expires %d got %d, want 400", expires, r.StatusCode)
				}
			}
			after, ok, err := h.store.Registration(ctx, impi)
			if err != nil || !ok || after.Contact != stored.Contact || !after.Expires.Equal(stored.Expires) || after.CSeq != stored.CSeq {
				t.Errorf("registration after the refusals = %+v, %v, %v; want %+v", after, ok, err, stored)
			}
			if got := h.hss.assignments(); !slices.Equal(got, []cx.ServerAssignmentType{cx.AssignRegistration}) {
				t.Errorf("SARs = %v: a refused REGISTER must send none", got)
			}
		})
	}
}

// TestRegisterWithReadableLaterContactsIsAccepted: the check of a later
// Contact refuses only a value that does not read, so a REGISTER whose
// later Contacts all read is challenged and accepted as before, and the
// S-CSCF binds the first Contact alone. The later Contacts below are
// valid in RFC 3261 25.1 and 20.10, though each is easy to split wrongly:
// another scheme, a quoted display name with a comma, a quoted feature-tag
// value that holds angle brackets and a comma, two Contacts in one row,
// and an IPv6 host.
func TestRegisterWithReadableLaterContactsIsAccepted(t *testing.T) {
	for _, c := range []struct{ name, later string }{
		{"another scheme", "<tel:+12025550100>"},
		{"display name with a comma", `"Doe, John" <sip:ue@192.0.2.11>`},
		{"feature tags with brackets and a comma in a quoted value", `<sip:ue@192.0.2.12>;+sip.instance="<urn:gsma:imei:35209900-176148-0>";+g.3gpp.icsi-ref="urn%3Aurn-7%3A3gpp-service.ims.icsi.mmtel";reg-id=1`},
		{"two Contacts in one row", "<sip:ue2@192.0.2.20>, <sip:ue3@192.0.2.21>"},
		{"IPv6 host", "<sip:ue@[2001:db8::1]:5060>"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, Config{})
			h.extra = []sip.HeaderField{{Name: "Contact", Value: c.later}}
			callID := sip.NewCallID()
			r := h.register(callID, 1, 600000, initial)
			if r.StatusCode != 401 {
				t.Fatalf("initial registration got %d, want 401", r.StatusCode)
			}
			auth, _ := answer(t, r, password, "ip-assoc-pending")
			r = h.register(callID, 2, 600000, auth)
			if r.StatusCode != 200 {
				t.Fatalf("registration got %d, want 200", r.StatusCode)
			}
			if got := r.GetAll("Contact"); len(got) != 1 || !strings.HasPrefix(got[0], "<"+ueContact+">") {
				t.Errorf("the 200 lists the contacts %q, want the first one alone", got)
			}
			if stored, ok, _ := h.store.Registration(context.Background(), impi); !ok || stored.Contact != ueContact {
				t.Errorf("stored contact = %q, want the first one, %s", stored.Contact, ueContact)
			}
		})
	}
}

// TestRegisterWithALoneWildcardRemovesTheBinding: "Contact: *" with
// Expires: 0 and nothing else removes every binding of the user (RFC 3261
// 10.2.2), and the S-CSCF tells the HSS of the de-registration.
func TestRegisterWithALoneWildcardRemovesTheBinding(t *testing.T) {
	h := newHarness(t, Config{})
	callID := sip.NewCallID()
	r := h.register(callID, 1, 600000, initial)
	auth, _ := answer(t, r, password, "ip-assoc-pending")
	if r := h.register(callID, 2, 600000, auth); r.StatusCode != 200 {
		t.Fatalf("registration got %d, want 200", r.StatusCode)
	}

	h.contact = "*"
	dereg := `Digest username="` + impi + `", realm="` + domain + `", nonce="", uri="sip:` + domain + `", response="", integrity-protected="ip-assoc-yes"`
	if r := h.register(callID, 3, 0, dereg); r.StatusCode != 200 {
		t.Fatalf("wildcard de-registration got %d, want 200", r.StatusCode)
	}
	if _, ok, err := h.store.Registration(context.Background(), impi); err != nil || ok {
		t.Errorf("the registration is still stored after the wildcard de-registration (%v, %v)", ok, err)
	}
	want := []cx.ServerAssignmentType{cx.AssignRegistration, cx.UserDeregistration}
	if got := h.hss.assignments(); !slices.Equal(got, want) {
		t.Errorf("SARs = %v, want %v", got, want)
	}
}

// TestRegisterBindsAContactOfAnotherSchemeOrInIPv6: the check of the
// Contact refuses only a sip URI that does not read. A Contact may hold
// any scheme (RFC 3261 10.2.1), and an IPv6 address in brackets is a
// host of a SIP URI (25.1), so both are challenged and bound.
func TestRegisterBindsAContactOfAnotherSchemeOrInIPv6(t *testing.T) {
	for _, contact := range []string{"tel:+12025550100", "sip:ue@[2001:db8::1]:5060"} {
		t.Run(contact, func(t *testing.T) {
			h := newHarness(t, Config{})
			h.contact = contact
			callID := sip.NewCallID()
			r := h.register(callID, 1, 600000, initial)
			if r.StatusCode != 401 {
				t.Fatalf("initial registration got %d, want 401", r.StatusCode)
			}
			auth, _ := answer(t, r, password, "ip-assoc-pending")
			if r := h.register(callID, 2, 600000, auth); r.StatusCode != 200 {
				t.Fatalf("registration got %d, want 200", r.StatusCode)
			}
			if stored, ok, _ := h.store.Registration(context.Background(), impi); !ok || stored.Contact != contact {
				t.Errorf("stored contact = %q, want %s", stored.Contact, contact)
			}
		})
	}
}

// TestEveryContactOfARegisterIsRead: RFC 3261 10.3 step 7 takes each
// contact of a REGISTER, whether the contacts come in one Contact header
// field or in several (7.3.1), and the request is processed whole or not
// at all. A malformed SIP URI among them gets the REGISTER 400 wherever it
// stands, and the HSS is asked nothing. Two good contacts register as
// before: the S-CSCF binds the first one alone, and the 200 lists it.
func TestEveryContactOfARegisterIsRead(t *testing.T) {
	const bad, good = "sip:ue@[192.0.2.10]:5060", "sip:ue2@192.0.2.20:5060"
	for _, c := range []struct {
		name string
		// contact is the first Contact, and second a header field of its
		// own after it, or "" for none.
		contact, second string
	}{
		{"a good row, then a bad one", ueContact, "<" + bad + ">;expires=600000"},
		{"a bad row, then a good one", bad, "<" + good + ">;expires=600000"},
		{"one row, good then bad", ueContact + ">;expires=600000, <" + bad, ""},
		{"one row, bad then good", bad + ">;expires=600000, <" + good, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, Config{})
			h.contact = c.contact
			if c.second != "" {
				h.extra = []sip.HeaderField{{Name: "Contact", Value: c.second}}
			}
			if r := h.register(sip.NewCallID(), 1, 600000, initial); r.StatusCode != 400 {
				t.Fatalf("REGISTER got %d, want 400", r.StatusCode)
			}
			if _, ok, err := h.store.Registration(context.Background(), impi); err != nil || ok {
				t.Fatalf("the refused registration is stored (%v, %v)", ok, err)
			}
			if got := h.hss.requestRouting(); len(got) != 0 {
				t.Fatalf("Cx requests %v: a refused REGISTER must send none", got)
			}
		})
	}

	h := newHarness(t, Config{})
	h.extra = []sip.HeaderField{{Name: "Contact", Value: "<" + good + ">;expires=600000"}}
	callID := sip.NewCallID()
	r := h.register(callID, 1, 600000, initial)
	auth, _ := answer(t, r, password, "ip-assoc-pending")
	r = h.register(callID, 2, 600000, auth)
	if r.StatusCode != 200 {
		t.Fatalf("REGISTER with two good contacts got %d, want 200", r.StatusCode)
	}
	if got := r.GetAll("Contact"); len(got) != 1 || !strings.HasPrefix(got[0], "<"+ueContact+">") {
		t.Errorf("the 200 lists the contacts %q, want the first one alone", got)
	}
	if stored, ok, _ := h.store.Registration(context.Background(), impi); !ok || stored.Contact != ueContact {
		t.Errorf("stored contact = %q, want the first one, %s", stored.Contact, ueContact)
	}
}

func TestOldNonceWithTheRightPasswordIsStale(t *testing.T) {
	h := newHarness(t, Config{})
	callID := sip.NewCallID()
	r := h.register(callID, 1, 600000, initial)
	ch, _ := sip.ParseChallenge(r.Get("WWW-Authenticate"))
	ch.Nonce = "an-old-nonce"
	old := sip.NewResponse(r, 401, "")
	old.Set("WWW-Authenticate", ch.String())
	auth, _ := answer(t, old, password, "ip-assoc-pending")
	r = h.register(callID, 2, 600000, auth)
	again, err := sip.ParseChallenge(r.Get("WWW-Authenticate"))
	if r.StatusCode != 401 || err != nil || !again.Stale {
		t.Fatalf("got %d %q, want 401 with stale=true", r.StatusCode, r.Get("WWW-Authenticate"))
	}
}

func TestDeregisteringAnUnregisteredUserGets481(t *testing.T) {
	h := newHarness(t, Config{})
	if r := h.register(sip.NewCallID(), 1, 0, initial); r.StatusCode != 481 {
		t.Fatalf("got %d, want 481", r.StatusCode)
	}
}

// TestUsersDoNotWaitForEachOther: while the Cx round trip of
// one user's registration hangs, another user's REGISTER is answered.
func TestUsersDoNotWaitForEachOther(t *testing.T) {
	h := newHarness(t, Config{})
	stalled := make(chan struct{})
	h.hss.stall(impi, stalled)
	first := make(chan int, 1)
	go func() { first <- h.register(sip.NewCallID(), 1, 600000, initial).StatusCode }()
	if !came(3*time.Second, func() bool { return len(h.hss.requestRouting()) == 1 }) {
		close(stalled)
		t.Fatal("the first user's MAR did not reach the HSS within 3 s")
	}

	// The HSS knows no such user, and answers its MAR at once.
	other := strings.ReplaceAll(initial, impi, "001010000000009@"+domain)
	second := make(chan int, 1)
	go func() { second <- h.register(sip.NewCallID(), 1, 600000, other).StatusCode }()
	select {
	case code := <-second:
		if code != 403 {
			t.Errorf("the other user got %d, want 403", code)
		}
	case <-time.After(2 * time.Second):
		t.Error("the other user's REGISTER waited for the first user's MAR")
	}
	close(stalled)
	if code := <-first; code != 401 {
		t.Errorf("the first user got %d, want 401", code)
	}
}
