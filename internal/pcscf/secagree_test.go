package pcscf

import (
	"context"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/netip"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/ims"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

const (
	testIK = "0123456789abcdef0123456789abcdef"
	testCK = "fedcba9876543210fedcba9876543210"
)

// akaHarness is a P-CSCF with a protected server port in front of a
// fake home network that challenges a REGISTER marked "no" with the
// 401 of TS 24.229 5.4.1.2.1A, accepts one marked "yes", and accepts
// the reg event SUBSCRIBE of the P-CSCF.
type akaHarness struct {
	t             *testing.T
	p             *PCSCF
	store         *MemoryStore
	unprotected   *sip.Stack // the P-CSCF at 5060
	protected     *sip.Stack // the P-CSCF at port_ps
	ueUnprotected *sip.Stack
	ueProtected   *sip.Stack // the UE at port_us
	home          *sip.Stack // the I-CSCF and the S-CSCF
	received      chan *sip.Message
	// toUE are the requests that reach the UE's protected server port.
	toUE chan *sip.Message
	// subscriptions are the reg event subscriptions that the home
	// network accepted, for the test to send NOTIFYs in.
	subscriptions chan *sip.NotifierSubscription
	// contact is the URI in the Contact of the UE's REGISTERs.
	contact string
	// uePortC is the UE's protected client port, which its requests
	// leave from; zero when it sends from the port it listens on.
	uePortC        uint16
	securityClient string
	// noKeys leaves ik and ck out of the 401. The fake home network reads
	// it from a goroutine of its stack, after a message over a socket,
	// which the race detector does not see as a hand-over.
	noKeys atomic.Bool
	// failWith, when not zero, is the status with which the fake home
	// network answers a REGISTER marked "yes".
	failWith atomic.Int32
}

func newAKAHarness(t *testing.T, protectedPort bool) *akaHarness {
	t.Helper()
	return newAKAHarnessOf(t, akaOptions{protectedPort: protectedPort})
}

// newAKAHarnessWith is newAKAHarness with the P-CSCF logging to log. When
// wrap is not nil, the P-CSCF uses the Store that wrap makes of h.store.
func newAKAHarnessWith(t *testing.T, protectedPort bool, log *slog.Logger, wrap func(*MemoryStore) Store) *akaHarness {
	t.Helper()
	return newAKAHarnessOf(t, akaOptions{protectedPort: protectedPort, log: log, wrap: wrap})
}

// akaOptions are what one akaHarness has that another does not.
type akaOptions struct {
	// protectedPort gives the P-CSCF a protected server port, without
	// which it does no IMS AKA.
	protectedPort bool
	// log is where the P-CSCF writes; nil writes nowhere.
	log *slog.Logger
	// wrap, when not nil, puts the Store it makes of h.store in front
	// of the P-CSCF.
	wrap func(*MemoryStore) Store
	// esp has the P-CSCF protect the signalling with IPsec ESP, in a
	// kernel that takes every command and does nothing.
	esp bool
	// uePortC has the UE bind a protected client port and send its
	// requests from it, which is what a UE with ESP does (TS 33.203 7.1
	// item 2). Its protected server port stays the one of its contact
	// and of its Via.
	uePortC bool
	// confidentiality gives the P-CSCF the policy of TS 33.203 5.1.3
	// item 2, and the UE the encryption algorithm to offer for it. It
	// needs esp: only a P-CSCF that sets ESP up encrypts anything.
	confidentiality bool
}

func newAKAHarnessOf(t *testing.T, o akaOptions) *akaHarness {
	t.Helper()
	log := o.log
	if log == nil {
		log = quiet()
	}
	wrap := o.wrap
	protectedPort := o.protectedPort
	h := &akaHarness{t: t, received: make(chan *sip.Message, 10), toUE: make(chan *sip.Message, 10),
		subscriptions: make(chan *sip.NotifierSubscription, 1)}
	h.home = newStack(t, func(st *sip.ServerTransaction) {
		h.received <- st.Request
		req := st.Request
		if req.Method == sip.SUBSCRIBE && sip.ReceivedDialogID(req).LocalTag == "" {
			h.acceptSubscription(st)
			return
		}
		if req.Method != sip.REGISTER {
			st.Respond(sip.NewResponse(req, 486, sip.NewTag()))
			return
		}
		c, _ := sip.ParseCredentials(req.Get("Authorization"))
		if c.IntegrityProtected() != sip.IntegrityProtectedYes {
			resp := sip.NewResponse(req, 401, sip.NewTag())
			ch := sip.Challenge{Realm: "scscf." + domain, Nonce: "bm9uY2U=", Algorithm: sip.AlgorithmAKAv1MD5, QOP: []string{"auth"}}
			if !h.noKeys.Load() {
				ch.SetKeys(testIK, testCK)
			}
			resp.Add("WWW-Authenticate", ch.String())
			st.Respond(resp)
			return
		}
		if status := h.failWith.Load(); status != 0 {
			st.Respond(sip.NewResponse(req, int(status), sip.NewTag()))
			return
		}
		expires := "3600"
		if strings.Contains(req.Get("Contact"), "expires=0") {
			expires = "0"
		}
		resp := sip.NewResponse(req, 200, sip.NewTag())
		resp.Add("Service-Route", "<sip:orig@scscf."+domain+":5060;lr>")
		resp.Add("P-Associated-URI", "<"+impu+">")
		resp.Add("Contact", "<sip:ue@127.0.0.1>;expires="+expires)
		st.Respond(resp)
	})
	locate := locatorFunc(func(string) []sip.Destination {
		return []sip.Destination{{Transport: sip.UDP, Addr: h.home.LocalAddr()}}
	})
	tr, err := sip.Listen("127.0.0.1:0", quiet())
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{Host: "pcscf." + domain, Port: 5060, VisitedNetworkID: domain}
	if protectedPort {
		cfg.ProtectedServerPort = int(tr.LocalAddr().Port())
	}
	if o.esp {
		cfg.ESP = quietESP(t)
		if o.confidentiality {
			cfg.ESP.Confidentiality = ims.WithConfidentiality
		}
	}
	h.store = NewMemoryStore()
	var store Store = h.store
	if wrap != nil {
		store = wrap(h.store)
	}
	h.p = newPCSCF(t, cfg, locate, store, nil, log)
	h.unprotected = newPCSCFStack(t, h.p)
	h.p.SetStack(h.unprotected)
	h.protected, err = sip.NewStack(tr, sip.Config{SentBy: tr.LocalAddr().String(), Admit: h.p.AdmitProtected, OnRequest: h.p.OnProtectedRequest}, quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.protected.Close)
	h.p.SetProtectedStack(h.protected)
	h.ueUnprotected = newStack(t, func(*sip.ServerTransaction) {})
	toUE := func(st *sip.ServerTransaction) {
		h.toUE <- st.Request
		st.Respond(sip.NewResponse(st.Request, 486, sip.NewTag()))
	}
	if o.uePortC {
		h.uePortC = freePort(t)
		h.ueProtected = newProtectedStack(t, h.uePortC, toUE)
	} else {
		h.ueProtected = newStack(t, toUE)
	}
	h.contact = "sip:ue@" + h.ueProtected.LocalAddr().String()
	// port-c is the port the UE really sends its requests from, which
	// the P-CSCF holds the associations of (TS 33.203 7.1 rule 4); the
	// UE that sends from the port it listens on names one it never
	// binds, as this project's UE does without ESP.
	portC := uint16(50001)
	if h.uePortC != 0 {
		portC = h.uePortC
	}
	var mechanisms []string
	for _, t := range ims.SupportedTransforms(ims.Confidentiality(o.confidentiality)) {
		mechanisms = append(mechanisms, fmt.Sprintf("ipsec-3gpp;alg=%s;ealg=%s;spi-c=1111;spi-s=2222;port-c=%d;port-s=%d",
			t.Algorithm, t.EncryptionAlgorithm, portC, h.ueProtected.LocalAddr().Port()))
	}
	h.securityClient = strings.Join(mechanisms, ", ")
	return h
}

// acceptSubscription accepts an initial SUBSCRIBE for the duration it
// asks for, as the S-CSCF does, and hands the subscription to the test.
func (h *akaHarness) acceptSubscription(st *sip.ServerTransaction) {
	expires, err := sip.SubscribeExpires(st.Request, time.Hour)
	if err != nil {
		h.t.Errorf("SubscribeExpires: %v", err)
		return
	}
	ok, sub, err := sip.AcceptSubscription(st.Request, expires, "sip:scscf."+domain+":5060", time.Now())
	if err != nil {
		h.t.Errorf("AcceptSubscription: %v", err)
		return
	}
	st.Respond(ok)
	select {
	case h.subscriptions <- &sub:
	default:
	}
}

// register sends a REGISTER of the UE, from its protected server port
// to the protected server port of the P-CSCF when protected is set, and
// returns the final response and the REGISTER the home network got, if
// any.
func (h *akaHarness) register(protected bool, response, expires string, extra ...sip.HeaderField) (*sip.Message, *sip.Message) {
	h.t.Helper()
	m := h.aRegister(response, expires, extra...)
	from, to := h.ueUnprotected, h.unprotected
	if protected {
		from, to = h.ueProtected, h.protected
	}
	final := h.send(from, to, m)
	deadline := time.After(100 * time.Millisecond)
	for {
		select {
		case got := <-h.received:
			// The P-CSCF's own reg event SUBSCRIBE may come between.
			if got.Method == sip.REGISTER {
				return final, got
			}
		case <-deadline:
			return final, nil
		}
	}
}

// aRegister is the REGISTER that register sends, for a test that sends
// it from somewhere else.
func (h *akaHarness) aRegister(response, expires string, extra ...sip.HeaderField) *sip.Message {
	h.t.Helper()
	m := &sip.Message{Method: sip.REGISTER, RequestURI: "sip:" + domain}
	m.Add("Max-Forwards", "70")
	m.Add("From", "<"+impu+">;tag="+sip.NewTag())
	m.Add("To", "<"+impu+">")
	m.Add("Call-ID", "call-1")
	m.Add("CSeq", "1 REGISTER")
	m.Add("Contact", "<"+h.contact+">;expires="+expires)
	m.Add("Supported", "path")
	m.Add("Require", sip.OptionSecAgree)
	m.Add("Proxy-Require", sip.OptionSecAgree)
	m.Add("Security-Client", h.securityClient)
	for _, f := range extra {
		m.Add(f.Name, f.Value)
	}
	m.Add("Authorization", `Digest username="`+impi+`", realm="`+domain+`", nonce="", uri="sip:`+domain+
		`", response="`+response+`", algorithm=AKAv1-MD5`)
	return m
}

func (h *akaHarness) send(from, to *sip.Stack, m *sip.Message) *sip.Message {
	h.t.Helper()
	ct, err := from.SendRequest(m, sip.Destination{Transport: sip.UDP, Addr: to.LocalAddr()})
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

// overTCP tells whether the UE sent m over TCP: the transport of the
// UE's Via, the last one of m as the home network got it.
func overTCP(m *sip.Message) bool {
	vias := m.GetAll("Via")
	if len(vias) == 0 {
		return false
	}
	via, err := sip.ParseVia(vias[len(vias)-1])
	return err == nil && via.Transport == string(sip.TCP)
}

// largerThanUDP makes a REGISTER larger than 1300 bytes, which the UE
// then sends over TCP (RFC 3261 18.1.1).
var largerThanUDP = sip.HeaderField{Name: "User-Agent", Value: strings.Repeat("x", 1300)}

// ueKey is the UE in the SA table: its address and protected server
// port.
func (h *akaHarness) ueKey() netip.AddrPort { return h.ueProtected.LocalAddr() }

// noSecurityAssociations checks that the UE has no entry in the SA
// table: its REGISTER to the protected port is refused, since the
// protected server port takes no unprotected message (TS 33.203 7.1,
// item 1 of the ports).
//
// The other checks of the SA table read the Store: the keys, the SPIs
// and the expiry of an entry are what ESP would use, and this project
// sets up no ESP, so no message shows them.
func (h *akaHarness) noSecurityAssociations(after string) {
	h.t.Helper()
	if r, got := h.register(true, "6629fae49393a05397450978507c4ef1", "600000"); r.StatusCode != 403 || got != nil {
		h.t.Errorf("protected REGISTER after %s got %d, want 403 and nothing forwarded", after, r.StatusCode)
	}
}

// shortGrace makes associationGrace short enough for a test to wait
// for the end of what the P-CSCF keeps after a registration has ended.
func shortGrace(t *testing.T) {
	grace := associationGrace
	associationGrace = 300 * time.Millisecond
	t.Cleanup(func() { associationGrace = grace })
}

// securityAssociationsEnd waits until the UE's entry has left the SA
// table, which the end of its registration shortens to associationGrace
// (TS 24.229 5.2.5.1 item 2, 5.2.5.2), and then checks
// noSecurityAssociations.
func (h *akaHarness) securityAssociationsEnd(after string) {
	h.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, ok, err := h.store.SecurityAssociations(context.Background(), h.ueKey())
		if err == nil && !ok {
			break
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("the security associations were still in the SA table 5 s after %s (%v)", after, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	h.noSecurityAssociations(after)
}

// challenge runs the first REGISTER and returns the Security-Server of
// the 401, as the UE mirrors it in Security-Verify.
func (h *akaHarness) challenge() []sip.HeaderField {
	h.t.Helper()
	r, _ := h.register(false, "", "600000")
	if r.StatusCode != 401 {
		h.t.Fatalf("first REGISTER got %d, want 401", r.StatusCode)
	}
	var verify []sip.HeaderField
	for _, v := range r.GetAll("Security-Server") {
		verify = append(verify, sip.HeaderField{Name: "Security-Verify", Value: v})
	}
	return append(verify, sip.HeaderField{Name: "Security-Client", Value: h.securityClient})
}

// TS 24.229 5.2.2.2 and TS 33.203 7.2: the Security-Client stays at the
// P-CSCF, the 401 loses ik and ck and gains Security-Server, and the
// answer that comes protected and repeats both lists goes on with
// integrity-protected "yes".
func TestIMSAKASecurityAgreement(t *testing.T) {
	logs := newLogRecords()
	h := newAKAHarnessWith(t, true, slog.New(logs), nil)
	r, first := h.register(false, "", "600000")
	if first == nil || r.StatusCode != 401 {
		t.Fatalf("first REGISTER got %d", r.StatusCode)
	}
	c, _ := sip.ParseCredentials(first.Get("Authorization"))
	if c.IntegrityProtected() != sip.IntegrityProtectedNo {
		t.Errorf("Authorization to the home network = %s, want integrity-protected no", first.Get("Authorization"))
	}
	// RFC 3329 2.3.1: the agreement ends at the P-CSCF.
	if first.Get("Security-Client") != "" || first.Requires(sip.OptionSecAgree) || first.Get("Proxy-Require") != "" {
		t.Errorf("forwarded Security-Client %q, Require %v, Proxy-Require %q", first.Get("Security-Client"), first.GetAll("Require"), first.Get("Proxy-Require"))
	}
	if strings.Contains(r.Get("WWW-Authenticate"), "ik=") || strings.Contains(r.Get("WWW-Authenticate"), "ck=") {
		t.Errorf("WWW-Authenticate to the UE = %s, want no keys", r.Get("WWW-Authenticate"))
	}
	server, err := ims.IPsec3GPPMechanisms(r, "Security-Server")
	offered := ims.SupportedTransforms(ims.WithoutConfidentiality)
	if err != nil || len(server) != len(offered) {
		t.Fatalf("Security-Server = %v (%v)", r.GetAll("Security-Server"), err)
	}
	ps := uint16(h.protected.LocalAddr().Port())
	for i, m := range server {
		if m.Transform != offered[i] || m.PortS != ps || m.PortC == ps || m.SPIC == 1111 || m.SPIS == 2222 || m.SPIC == m.SPIS {
			t.Errorf("Security-Server %d = %+v", i, m)
		}
	}
	sas, ok, _ := h.store.SecurityAssociations(context.Background(), h.ueKey())
	if !ok || !sas.Temporary || hex.EncodeToString(sas.IK[:]) != testIK || hex.EncodeToString(sas.CK[:]) != testCK ||
		sas.PCSCFMechanism.Algorithm != "hmac-sha2-256-128" || sas.UEMechanism.SPIS != 2222 || sas.PrivateIdentity != impi {
		t.Fatalf("SA table entry = %+v, %v", sas, ok)
	}

	var verify []sip.HeaderField
	for _, v := range r.GetAll("Security-Server") {
		verify = append(verify, sip.HeaderField{Name: "Security-Verify", Value: v})
	}
	r, second := h.register(true, "6629fae49393a05397450978507c4ef1", "600000", verify...)
	if second == nil || r.StatusCode != 200 {
		t.Fatalf("protected REGISTER got %d", r.StatusCode)
	}
	if c, _ := sip.ParseCredentials(second.Get("Authorization")); c.IntegrityProtected() != sip.IntegrityProtectedYes {
		t.Errorf("Authorization to the home network = %s, want integrity-protected yes", second.Get("Authorization"))
	}
	if second.Get("Security-Verify") != "" || second.Get("Security-Client") != "" {
		t.Errorf("forwarded Security-Verify %q, Security-Client %q", second.Get("Security-Verify"), second.Get("Security-Client"))
	}
	if got, want := second.Get("Path"), fmt.Sprintf("<sip:term@pcscf.%s:%d;lr>", domain, ps); got != want {
		t.Errorf("Path = %q, want %q", got, want)
	}
	sas, ok, _ = h.store.SecurityAssociations(context.Background(), h.ueKey())
	if !ok || sas.Temporary || time.Until(sas.Expires) < time.Hour {
		t.Errorf("after the 200 the entry is %+v, %v; want it established past the registration", sas, ok)
	}

	// TS 24.229 5.2.6.3.3 and 5.2.6.3.4 item 4: an initial request over
	// the protected port is Record-Routed with that port.
	invite := &sip.Message{Method: sip.INVITE, RequestURI: "sip:001010000000002@" + domain}
	invite.Add("Max-Forwards", "70")
	invite.Add("Route", fmt.Sprintf("<sip:pcscf.%s:%d;lr>", domain, ps))
	invite.Add("Route", "<sip:orig@scscf."+domain+":5060;lr>")
	invite.Add("From", "<"+impu+">;tag="+sip.NewTag())
	invite.Add("To", "<sip:001010000000002@"+domain+">")
	invite.Add("Call-ID", sip.NewCallID())
	invite.Add("CSeq", "1 INVITE")
	invite.Add("Contact", "<sip:ue@"+h.ueProtected.LocalAddr().String()+">")
	if r := h.send(h.ueProtected, h.protected, invite); r.StatusCode != 486 {
		t.Fatalf("INVITE got %d, want the 486 of the home network", r.StatusCode)
	}
	// The P-CSCF's own reg event SUBSCRIBE may come first.
	forwarded := <-h.received
	for forwarded.Method != sip.INVITE {
		forwarded = <-h.received
	}
	if got, want := forwarded.Get("Record-Route"), fmt.Sprintf("<sip:pcscf.%s:%d;lr>", domain, ps); got != want {
		t.Errorf("Record-Route = %q, want %q", got, want)
	}
	if routes := forwarded.GetAll("Route"); len(routes) != 1 {
		t.Errorf("Route = %v, want the Service-Route only", routes)
	}

	// TS 24.229 5.2.6.4.3: an INVITE to the UE, which comes along the
	// Path, reaches it from the protected server port, with that port
	// in Via and Record-Route.
	terminating := &sip.Message{Method: sip.INVITE, RequestURI: "sip:ue@" + h.ueProtected.LocalAddr().String()}
	terminating.Add("Max-Forwards", "70")
	terminating.Add("Route", fmt.Sprintf("<sip:term@pcscf.%s:%d;lr>", domain, ps))
	terminating.Add("From", "<sip:001010000000002@"+domain+">;tag="+sip.NewTag())
	terminating.Add("To", "<"+impu+">")
	terminating.Add("Call-ID", sip.NewCallID())
	terminating.Add("CSeq", "1 INVITE")
	terminating.Add("Contact", "<sip:caller@"+h.home.LocalAddr().String()+">")
	if r := h.send(h.home, h.protected, terminating); r.StatusCode != 486 {
		t.Fatalf("terminating INVITE got %d, want the 486 of the UE", r.StatusCode)
	}
	atUE := <-h.toUE
	if via, _ := sip.ParseVia(atUE.Get("Via")); via.SentBy() != h.protected.LocalAddr().String() {
		t.Errorf("the INVITE reached the UE with Via %q, want the protected server port %s", atUE.Get("Via"), h.protected.LocalAddr())
	}
	if got, want := atUE.Get("Record-Route"), fmt.Sprintf("<sip:pcscf.%s:%d;lr>", domain, ps); got != want {
		t.Errorf("Record-Route at the UE = %q, want %q", got, want)
	}

	// TS 24.229 5.2.1 NOTE 8 and TS 33.203 7.1 item 3: the same INVITE on
	// the unprotected port is not protected, and the P-CSCF discards it.
	invite.Set("Call-ID", sip.NewCallID())
	unprotected, err := h.ueProtected.SendRequest(invite, sip.Destination{Transport: sip.UDP, Addr: h.unprotected.LocalAddr()})
	if err != nil {
		t.Fatal(err)
	}
	logs.waitFor(t, 1, discardedUnprotected)
	select {
	case r := <-unprotected.Responses():
		t.Errorf("unprotected INVITE got %d, want nothing", r.StatusCode)
	default:
	}

	// TS 33.203 7.4.2a: deregistration removes the entry, once the server
	// transaction of the REGISTER has terminated (TS 24.229 5.2.5.1 item
	// 2; TestFinalNotifyOverTheSecurityAssociations).
	if r, _ := h.register(true, "6629fae49393a05397450978507c4ef1", "0", verify...); r.StatusCode != 200 {
		t.Fatalf("deregistration got %d", r.StatusCode)
	}
	sas, ok, _ = h.store.SecurityAssociations(context.Background(), h.ueKey())
	if !ok || time.Until(sas.Expires) > associationGrace {
		t.Errorf("after the deregistration the entry is %+v, %v; want it until the server transaction has terminated", sas, ok)
	}
}

// TestFinalNotifyOverTheSecurityAssociations: the NOTIFY that reports a
// deregistration of the UE comes after the 200 (OK) to the REGISTER. The
// P-CSCF deletes the security associations only after the server
// transaction of that REGISTER has terminated (TS 24.229 5.2.5.1 item
// 2), which over TCP is at its final response, and shortens them so that
// the NOTIFY still has them (5.2.5.2 NOTE 2). The NOTIFY reaches the UE
// from the protected server port, which the P-CSCF names in Via and
// Record-Route (5.2.6.4.5 items 1 and 3), whichever transport the
// deregistration took. Then the associations are gone.
func TestFinalNotifyOverTheSecurityAssociations(t *testing.T) {
	for name, extra := range map[string][]sip.HeaderField{
		"over UDP": nil,
		"over TCP": {largerThanUDP},
	} {
		t.Run(name, func(t *testing.T) {
			shortGrace(t)
			h := newAKAHarness(t, true)
			verify := h.registerOverUDP()
			if r, got := h.register(true, "6629fae49393a05397450978507c4ef1", "0", append(verify, extra...)...); r.StatusCode != 200 || got == nil || overTCP(got) != (extra != nil) {
				t.Fatalf("deregistration %s got %d", name, r.StatusCode)
			}
			ps := h.protected.LocalAddr().Port()
			notify := &sip.Message{Method: sip.NOTIFY, RequestURI: h.contact}
			notify.Add("Route", fmt.Sprintf("<sip:pcscf.%s:%d;lr>", domain, ps))
			notify.Add("Max-Forwards", "70")
			notify.Add("From", "<"+impu+">;tag=scscf")
			notify.Add("To", "<"+impu+">;tag=ue")
			notify.Add("Call-ID", sip.NewCallID())
			notify.Add("CSeq", "2 NOTIFY")
			notify.Add("Contact", "<sip:scscf."+domain+":5060>")
			notify.Add("Event", "reg")
			notify.Add("Subscription-State", "terminated;reason=noresource")
			if r := h.send(h.home, h.protected, notify); r.StatusCode != 486 {
				t.Fatalf("NOTIFY got %d, want the 486 of the UE", r.StatusCode)
			}
			var atUE *sip.Message
			select {
			case atUE = <-h.toUE:
			case <-time.After(5 * time.Second):
				t.Fatal("the NOTIFY did not reach the UE within 5 s")
			}
			if via, _ := sip.ParseVia(atUE.Get("Via")); via.SentBy() != h.protected.LocalAddr().String() {
				t.Errorf("the NOTIFY reached the UE with Via %q, want the protected server port %s", atUE.Get("Via"), h.protected.LocalAddr())
			}
			if got, want := atUE.Get("Record-Route"), fmt.Sprintf("<sip:pcscf.%s:%d;lr>", domain, ps); got != want {
				t.Errorf("Record-Route of the NOTIFY at the UE = %q, want %q", got, want)
			}
			h.securityAssociationsEnd("the deregistration")
		})
	}
}

// TS 24.229 5.2.2.2 item 3 a and RFC 3329 2.3.1: a protected answer whose
// Security-Verify or Security-Client differs from what the P-CSCF sent
// and received gets 494, and does not reach the home network.
func TestIMSAKAChangedSecurityHeaders(t *testing.T) {
	for name, change := range map[string]func([]sip.HeaderField) []sip.HeaderField{
		"Security-Verify changed": func(f []sip.HeaderField) []sip.HeaderField {
			f[0].Value = strings.Replace(f[0].Value, "hmac-sha2-256-128", "hmac-sha-1-96", 1)
			return f
		},
		"Security-Verify left out": func(f []sip.HeaderField) []sip.HeaderField { return f[len(f)-1:] },
		"Security-Client changed": func(f []sip.HeaderField) []sip.HeaderField {
			f[len(f)-1].Value = strings.Replace(f[len(f)-1].Value, "spi-c=1111", "spi-c=1112", 1)
			return f
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newAKAHarness(t, true)
			headers := change(h.challenge())
			client := headers[len(headers)-1].Value
			h.securityClient = client
			r, got := h.register(true, "6629fae49393a05397450978507c4ef1", "600000", headers[:len(headers)-1]...)
			if r.StatusCode != 494 || got != nil {
				t.Errorf("got %d and the home network got %v; want 494 and nothing", r.StatusCode, got != nil)
			}
		})
	}
}

// TestProtectedRegisterOverTCP is RFC 3261 18.1.1 for the answer to the
// challenge: over 1300 bytes, it goes over TCP, from a port of the
// moment. TCP and UDP share the security associations (TS 33.203 7.1),
// and the P-CSCF finds them from the sent-by of the Via, the UE's
// protected server port, as it finds the UE of any request over TCP. The
// IP association it then keeps is the one that the UE's later requests
// over UDP match.
func TestProtectedRegisterOverTCP(t *testing.T) {
	h := newAKAHarness(t, true)
	headers := h.challenge()
	headers = append(headers[:len(headers)-1], largerThanUDP)
	r, got := h.register(true, "6629fae49393a05397450978507c4ef1", "600000", headers...)
	if r.StatusCode != 200 || got == nil {
		t.Fatalf("protected REGISTER over TCP got %d, want the 200 of the home network", r.StatusCode)
	}
	if !overTCP(got) {
		t.Fatalf("the REGISTER came with Via %v, want the UE's over TCP", got.GetAll("Via"))
	}
	if sas, ok, _ := h.store.SecurityAssociations(context.Background(), h.ueKey()); !ok || sas.Temporary {
		t.Errorf("after the 200 the entry is %+v, %v; want it established", sas, ok)
	}
	if _, ok, _ := h.store.Association(context.Background(), sip.Destination{Transport: sip.UDP, Addr: h.ueKey()}); !ok {
		t.Error("no association for the protected address of the UE")
	}
}

// registerOverUDP registers the UE with IMS AKA, with REGISTERs small
// enough for UDP, and returns the Security-Verify of its later
// REGISTERs.
func (h *akaHarness) registerOverUDP() []sip.HeaderField {
	h.t.Helper()
	headers := h.challenge()
	verify := headers[:len(headers)-1]
	if r, got := h.register(true, "6629fae49393a05397450978507c4ef1", "600000", verify...); r.StatusCode != 200 || got == nil || overTCP(got) {
		h.t.Fatalf("protected REGISTER got %d, want the 200 of the home network over UDP", r.StatusCode)
	}
	return verify
}

// A deregistration larger than 1300 bytes goes over TCP although the UE
// registered over UDP. The P-CSCF finds the IP association from the
// sent-by of its Via, and the 200 ends it with the security
// associations (TS 24.229 5.2.2.3, TS 33.203 7.4.2a).
func TestDeregistrationOverTCP(t *testing.T) {
	shortGrace(t)
	h := newAKAHarness(t, true)
	verify := h.registerOverUDP()
	r, got := h.register(true, "6629fae49393a05397450978507c4ef1", "0", append(verify, largerThanUDP)...)
	if r.StatusCode != 200 || got == nil || !overTCP(got) {
		t.Fatalf("deregistration got %d, want the 200 of the home network to a REGISTER over TCP", r.StatusCode)
	}
	if a, ok, _ := h.store.Association(context.Background(), sip.Destination{Transport: sip.UDP, Addr: h.ueKey()}); ok && a.Expires.After(time.Now()) {
		t.Errorf("the IP association of the UE lasts until %v after its deregistration", a.Expires)
	}
	h.securityAssociationsEnd("the deregistration")
}

// A REGISTER without a Contact only fetches the bindings (RFC 3261
// 10.2.3) and changes none (10.3 step 6), so the 200 to it, which lists
// the contact of the UE with its remaining expiry, leaves what the
// P-CSCF holds of the registration as it is: the IP association with its
// contact, expiry and security association set, and the security
// associations themselves. Requests to the UE still reach it. The reg
// event subscription of the user is not asked for again.
func TestFetchingBindingsKeepsTheIPAssociation(t *testing.T) {
	h := newAKAHarness(t, true)
	h.registerOverUDP()
	ctx := context.Background()
	source := sip.Destination{Transport: sip.UDP, Addr: h.ueKey()}
	before, ok, _ := h.store.Association(ctx, source)
	if !ok || before.Contact != h.contact || before.SPIs == (SPIs{}) {
		t.Fatalf("after the registration the IP association is %+v, %v; want the UE's contact and its SPIs", before, ok)
	}
	sasBefore, _, _ := h.store.SecurityAssociations(ctx, h.ueKey())
	subscribes := func() (n int) {
		for {
			select {
			case m := <-h.received:
				if m.Method == sip.SUBSCRIBE {
					n++
				}
			default:
				return n
			}
		}
	}
	// The P-CSCF subscribes once the 200 has gone to the UE.
	select {
	case <-h.subscriptions:
	case <-time.After(3 * time.Second):
		t.Fatal("the P-CSCF did not subscribe to the reg event package after the registration")
	}
	subscribes()

	query := h.aRegister("6629fae49393a05397450978507c4ef1", "")
	query.Remove("Contact")
	if r := h.send(h.ueProtected, h.protected, query); r.StatusCode != 200 || r.Get("Contact") == "" {
		t.Fatalf("REGISTER without a Contact got %d with Contact %q, want the 200 of the home network that lists the contact", r.StatusCode, r.Get("Contact"))
	}

	after, ok, _ := h.store.Association(ctx, source)
	if !ok || !reflect.DeepEqual(after, before) {
		t.Errorf("after the fetch the IP association is %+v, %v; want it as it was, %+v", after, ok, before)
	}
	sasAfter, ok, _ := h.store.SecurityAssociations(ctx, h.ueKey())
	// The answer to a REGISTER that fetches may move the lifetime of the
	// set on, as any 200 does, but never replaces the set.
	sasBefore.Expires, sasAfter.Expires = time.Time{}, time.Time{}
	if !ok || !reflect.DeepEqual(sasAfter, sasBefore) {
		t.Errorf("after the fetch the security associations are %+v, %v; want the set they were, %+v", sasAfter, ok, sasBefore)
	}
	if came(watch, func() bool { return subscribes() > 0 }) {
		t.Error("the P-CSCF subscribed to the reg event package again after the fetch")
	}

	invite := &sip.Message{Method: sip.INVITE, RequestURI: h.contact}
	invite.Add("Max-Forwards", "70")
	invite.Add("Route", fmt.Sprintf("<sip:term@pcscf.%s:%d;lr>", domain, h.protected.LocalAddr().Port()))
	invite.Add("From", "<sip:001010000000002@"+domain+">;tag="+sip.NewTag())
	invite.Add("To", "<"+impu+">")
	invite.Add("Call-ID", sip.NewCallID())
	invite.Add("CSeq", "1 INVITE")
	invite.Add("Contact", "<sip:caller@"+h.home.LocalAddr().String()+">")
	if r := h.send(h.home, h.protected, invite); r.StatusCode != 486 {
		t.Fatalf("INVITE to the UE after the fetch got %d, want the 486 of the UE", r.StatusCode)
	}
	select {
	case <-h.toUE:
	case <-time.After(time.Second):
		t.Error("the INVITE did not reach the UE")
	}
}

// TS 24.229 5.2.2.3: a 500 or a 504 to a REGISTER deletes the IP
// association of the UE, also when the REGISTER went over TCP because
// it is larger than 1300 bytes.
func TestNetworkFailureToARegisterOverTCP(t *testing.T) {
	for _, status := range []int{500, 504} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			h := newAKAHarness(t, true)
			verify := h.registerOverUDP()
			h.failWith.Store(int32(status))
			r, got := h.register(true, "6629fae49393a05397450978507c4ef1", "600000", append(verify, largerThanUDP)...)
			if r.StatusCode != status || got == nil || !overTCP(got) {
				t.Fatalf("REGISTER got %d, want the %d of the home network to a REGISTER over TCP", r.StatusCode, status)
			}
			if a, ok, _ := h.store.Association(context.Background(), sip.Destination{Transport: sip.UDP, Addr: h.ueKey()}); ok {
				t.Errorf("the IP association of the UE is still there after the %d: %+v", status, a)
			}
		})
	}
}

// TS 33.203 7.1, item 1 of the ports: a REGISTER to the protected port
// from an address without security associations is refused.
func TestIMSAKAWithoutSecurityAssociations(t *testing.T) {
	h := newAKAHarness(t, true)
	if r, got := h.register(true, "6629fae49393a05397450978507c4ef1", "600000"); r.StatusCode != 403 || got != nil {
		t.Errorf("got %d, want 403 and nothing forwarded", r.StatusCode)
	}
}

// TS 24.229 5.2.2.2 item 2 of the 401: without ik and ck the 401 does
// not reach the UE.
func TestIMSAKAChallengeWithoutKeys(t *testing.T) {
	h := newAKAHarness(t, true)
	h.noKeys.Store(true)
	if r, _ := h.register(false, "", "600000"); r.StatusCode != 500 {
		t.Errorf("got %d, want 500", r.StatusCode)
	}
	h.noSecurityAssociations("a 401 without keys")
}

// TS 33.203 7.3.1.2 and 7.3.1.3: the unprotected REGISTER with which the
// UE reports a challenge it found invalid ends the temporary
// associations.
func TestIMSAKAFailureReportEndsTheTemporaryAssociations(t *testing.T) {
	h := newAKAHarness(t, true)
	h.challenge()
	h.securityClient = strings.Replace(h.securityClient, "spi-c=1111;spi-s=2222", "spi-c=3333;spi-s=4444", 1)
	h.noKeys.Store(true) // the fake home network has no new challenge to give
	h.register(false, "", "600000")
	h.noSecurityAssociations("the failure report")
}

// TS 33.203 7.3.2.1: a Security-Client with none of the P-CSCF's
// algorithms is refused, with the P-CSCF's list.
func TestIMSAKANoAlgorithmsInCommon(t *testing.T) {
	h := newAKAHarness(t, true)
	h.securityClient = strings.Replace(h.securityClient, "hmac-sha2-256-128", "hmac-sha-1-96", 1)
	r, got := h.register(false, "", "600000")
	if r.StatusCode != 494 || got != nil || !strings.Contains(r.Get("Security-Server"), "alg=hmac-sha2-256-128") {
		t.Errorf("got %d with Security-Server %q; want 494 with the P-CSCF's algorithms, and nothing forwarded", r.StatusCode, r.Get("Security-Server"))
	}
}

// RFC 3261 16.3 step 5: a P-CSCF without a protected server port does
// not support sec-agree.
func TestSecAgreeWithoutAProtectedPort(t *testing.T) {
	h := newAKAHarness(t, false)
	r, got := h.register(false, "", "600000")
	if r.StatusCode != 420 || !slices.Contains(r.GetAll("Unsupported"), sip.OptionSecAgree) || got != nil {
		t.Errorf("got %d with Unsupported %v; want 420 with sec-agree, and nothing forwarded", r.StatusCode, r.GetAll("Unsupported"))
	}
}

// The SA table of MemoryStore lets an entry go at its Expires even when
// nothing reads it again: a UE that deregisters and does not come back,
// or one that never answers the 401, would otherwise leave its entry in
// the memory of the P-CSCF for good.
func TestSATableForgetsExpiredEntriesUnread(t *testing.T) {
	ue := netip.MustParseAddrPort("192.0.2.10:5062")
	set := SecurityAssociations{UE: ue, PCSCFMechanism: ims.IPsec3GPP{SPIC: 1001, SPIS: 1002}}
	for name, write := range map[string]func(s *MemoryStore) error{
		"shortened by the deregistration": func(s *MemoryStore) error {
			long := set
			long.Expires = time.Now().Add(time.Hour)
			if err := s.PutSecurityAssociations(context.Background(), long); err != nil {
				return err
			}
			return s.ShortenSecurityAssociationsOf(context.Background(), ue, set.SPIs(), time.Now().Add(50*time.Millisecond))
		},
		"put with a short life": func(s *MemoryStore) error {
			short := set
			short.Expires = time.Now().Add(50 * time.Millisecond)
			return s.PutSecurityAssociations(context.Background(), short)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := NewMemoryStore()
			if err := write(s); err != nil {
				t.Fatal(err)
			}
			held := func() bool {
				s.saTable.mu.Lock()
				defer s.saTable.mu.Unlock()
				_, ok := s.saTable.m[ue]
				return ok
			}
			deadline := time.Now().Add(5 * time.Second)
			for held() {
				if time.Now().After(deadline) {
					t.Fatal("the entry was still in the SA table 5 s after its Expires, with nobody reading it")
				}
				time.Sleep(10 * time.Millisecond)
			}
		})
	}
}

// A later write of the entry keeps it past the Expires of the earlier
// one, as PutAssociation keeps a newer association.
func TestSATableKeepsAReplacedEntry(t *testing.T) {
	ue := netip.MustParseAddrPort("192.0.2.10:5062")
	s := NewMemoryStore()
	first := SecurityAssociations{UE: ue, PCSCFMechanism: ims.IPsec3GPP{SPIC: 1001, SPIS: 1002}, Expires: time.Now().Add(50 * time.Millisecond)}
	second := SecurityAssociations{UE: ue, PCSCFMechanism: ims.IPsec3GPP{SPIC: 2001, SPIS: 2002}, Expires: time.Now().Add(time.Hour)}
	for _, sas := range []SecurityAssociations{first, second} {
		if err := s.PutSecurityAssociations(context.Background(), sas); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(200 * time.Millisecond)
	if got, ok, err := s.SecurityAssociations(context.Background(), ue); err != nil || !ok || got.SPIs() != second.SPIs() {
		t.Fatalf("after the Expires of the replaced set the entry is %+v, %v, %v; want the second set", got, ok, err)
	}
}
