package pcscf

import (
	"context"
	"net/netip"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/agw"
	"github.com/yuu-biz/ims-practice/internal/precondition"
	"github.com/yuu-biz/ims-practice/internal/sdp"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// answering makes a stack that answers every request 200 as the UAS of
// a dialog does: with its tag, its Contact and the Record-Route of the
// request (RFC 3261 12.1.1), and with an SDP answer naming media when
// the request has an offer. It hands each request to the test.
//
// A BYE is answered only once holdBYE is closed, unless holdBYE is nil.
func answering(t *testing.T, tag string, media netip.AddrPort, holdBYE <-chan struct{}) (*sip.Stack, <-chan *sip.Message) {
	t.Helper()
	got := make(chan *sip.Message, 4)
	// The handler names the stack in its Contact, and the stack exists
	// only once NewStack has returned.
	var stack *sip.Stack
	listening := make(chan struct{})
	stack = newStack(t, func(st *sip.ServerTransaction) {
		<-listening
		got <- st.Request
		if st.Request.Method == sip.BYE && holdBYE != nil {
			<-holdBYE
		}
		ok := sip.NewResponse(st.Request, 200, tag)
		for _, r := range st.Request.GetAll("Record-Route") {
			ok.Add("Record-Route", r)
		}
		ok.Add("Contact", "<sip:"+tag+"@"+stack.LocalAddr().String()+">")
		if sip.HasSessionDescription(st.Request) {
			ok.Add("Content-Type", "application/sdp")
			ok.Body = sdp.Offer("2", media).Bytes()
		}
		st.Respond(ok)
	})
	close(listening)
	return stack, got
}

// update is an UPDATE within the dialog of invite with a new offer (RFC
// 3311 5.1), from the caller or, with fromCallee, from the callee.
func update(inviteRequest *sip.Message, fromCallee bool, target string, cseq string, offer netip.AddrPort) *sip.Message {
	from, to := inviteRequest.Get("From"), inviteRequest.Get("To")+";tag=callee"
	if fromCallee {
		from, to = to, from
	}
	m := &sip.Message{Method: "UPDATE", RequestURI: target}
	m.Add("Route", "<sip:pcscf."+domain+":5060;lr>")
	m.Add("Max-Forwards", "70")
	m.Add("From", from)
	m.Add("To", to)
	m.Add("Call-ID", inviteRequest.Get("Call-ID"))
	m.Add("CSeq", cseq+" UPDATE")
	m.Add("Content-Type", "application/sdp")
	m.Body = sdp.Offer("3", offer).Bytes()
	return m
}

// rawCall is a confirmed call from a UE through a P-CSCF with a PCRF
// and a media relay, between two stacks that show a test each request
// they get. The policy session of the call is session-1.
type rawCall struct {
	t      *testing.T
	p      *PCSCF
	store  *MemoryStore
	pcrf   *fakePolicy
	relay  *fakeRelay
	pcscf  *sip.Stack
	ue     *sip.Stack
	far    *sip.Stack
	toUE   <-chan *sip.Message
	toFar  <-chan *sip.Message
	invite *sip.Message
	// ueContact and farContact are the Contact URIs of the two.
	ueContact, farContact string
}

func newRawCall(t *testing.T) *rawCall {
	t.Helper()
	c := newRawCallBeforeACK(t, nil)
	c.ack()
	return c
}

// newRawCallBeforeACK is a rawCall whose UE has the 200 to its INVITE
// and has not sent the ACK yet. The other party answers a BYE only once
// farHoldsBYE is closed, unless it is nil.
func newRawCallBeforeACK(t *testing.T, farHoldsBYE <-chan struct{}) *rawCall {
	t.Helper()
	relay := newFakeRelay()
	c := newRawCallThrough(t, only(relay), coreMedia, farHoldsBYE)
	c.relay = relay
	return c
}

// newRawCallThrough is newRawCallBeforeACK with the P-CSCF driving
// relays, and the other party answering with its media at farMedia.
func newRawCallThrough(t *testing.T, relays []MediaRelay, farMedia netip.AddrPort, farHoldsBYE <-chan struct{}) *rawCall {
	t.Helper()
	return newRawCallConfigured(t, relays, farMedia, farHoldsBYE, func(*Config) {})
}

// newRawCallConfigured is newRawCallThrough with configure changing the
// Config before the P-CSCF starts.
func newRawCallConfigured(t *testing.T, relays []MediaRelay, farMedia netip.AddrPort, farHoldsBYE <-chan struct{}, configure func(*Config)) *rawCall {
	t.Helper()
	c := &rawCall{t: t, pcrf: &fakePolicy{}, store: NewMemoryStore()}
	c.far, c.toFar = answering(t, "callee", farMedia, farHoldsBYE)
	c.ue, c.toUE = answering(t, "ue", ueMedia, nil)
	c.ueContact = "sip:001010000000001@" + c.ue.LocalAddr().String()
	c.farContact = "sip:callee@" + c.far.LocalAddr().String()
	locate := locatorFunc(func(string) []sip.Destination {
		return []sip.Destination{{Transport: sip.UDP, Addr: c.far.LocalAddr()}}
	})
	cfg := Config{Host: "pcscf." + domain, Port: 5060, VisitedNetworkID: domain}
	configure(&cfg)
	c.p = newPCSCF(t, cfg, locate, c.store, relays, quiet())
	c.p.SetPolicyControl(c.pcrf)
	c.p.store.PutAssociation(context.Background(), Association{
		Source: sip.Destination{Transport: sip.UDP, Addr: c.ue.LocalAddr()}, SentBy: c.ue.LocalAddr().String(), Contact: c.ueContact,
		PrivateIdentity: impi, PublicIdentities: []string{impu}, ServiceRoute: []string{"<sip:orig@scscf." + domain + ":5060;lr>"},
		Expires: time.Now().Add(time.Hour), SignallingSession: "signalling",
	})
	c.pcscf = newPCSCFStack(t, c.p)
	c.p.SetStack(c.pcscf)

	c.invite = invite("sip:001010000000002@"+domain, "<sip:pcscf."+domain+":5060;lr>")
	c.invite.Set("Contact", "<"+c.ueContact+">")
	c.send(c.ue, c.invite)
	<-c.toFar
	return c
}

// ack hands the P-CSCF the UE's ACK for the 200 (RFC 3261 13.2.2.4) the
// way its stack does. When ack returns, the P-CSCF has taken it.
func (c *rawCall) ack() {
	m := &sip.Message{Method: sip.ACK, RequestURI: c.farContact}
	m.Add("Route", "<sip:pcscf."+domain+":5060;lr>")
	m.Add("Max-Forwards", "70")
	m.Add("From", c.invite.Get("From"))
	m.Add("To", c.invite.Get("To")+";tag=callee")
	m.Add("Call-ID", c.invite.Get("Call-ID"))
	m.Add("CSeq", "1 ACK")
	c.p.OnACK(m)
}

// send sends m through the P-CSCF and returns its 200.
func (c *rawCall) send(from *sip.Stack, m *sip.Message) *sip.Message {
	c.t.Helper()
	ct, err := from.SendRequest(m, sip.Destination{Transport: sip.UDP, Addr: c.pcscf.LocalAddr()})
	if err != nil {
		c.t.Fatal(err)
	}
	resp := final(c.t, ct.Responses(), 3*time.Second)
	if resp.StatusCode != 200 {
		c.t.Fatalf("%s answered %d, want 200", m.Method, resp.StatusCode)
	}
	return resp
}

// TestOfferWithinTheDialogIsRelayedAndAuthorisedAgain: a new offer in
// an UPDATE goes through the relay context of the dialog, in either
// direction, and its answer gives the PCRF the changed service
// information in the session of the dialog (TS 29.214 A.1, 4.4.2).
func TestOfferWithinTheDialogIsRelayedAndAuthorisedAgain(t *testing.T) {
	c := newRawCall(t)
	pcrf, relay, inv, ue, far, toFar, toUE := c.pcrf, c.relay, c.invite, c.ue, c.far, c.toFar, c.toUE
	send, ueContact := c.send, c.ueContact

	// The UE moves its media: the far end hears the relay's address, and
	// the relay learns the new one.
	ueMoved := netip.MustParseAddrPort("192.0.2.10:4002")
	answer := send(ue, update(inv, false, c.farContact, "2", ueMoved))
	if got := audio(t, (<-toFar).Body); got != relayCore {
		t.Errorf("offer of the UE's UPDATE names %v towards the network, want the core termination %v", got, relayCore)
	}
	if got := audio(t, answer.Body); got != relayAccess {
		t.Errorf("answer to the UE's UPDATE names %v, want the access termination %v", got, relayAccess)
	}
	if got := relay.remote("1", agw.Access); got != ueMoved {
		t.Errorf("the access termination sends to %v, want the UE's new address %v", got, ueMoved)
	}
	requests := pcrf.mediaRequests()
	if len(requests) != 2 {
		t.Fatalf("%d requests to authorise media after the UPDATE, want 2", len(requests))
	}
	r := requests[1]
	if r.Session != "session-1" || !r.SDP.UEOffered || audio(t, r.SDP.Offer) != ueMoved || audio(t, r.SDP.Answer) != relayAccess {
		t.Errorf("request after the UE's UPDATE = %+v; want session-1 with the UE's new offer and the answer it received", r)
	}

	// The far end moves its media.
	farMoved := netip.MustParseAddrPort("192.0.2.99:6002")
	answer = send(far, update(inv, true, ueContact, "1", farMoved))
	if got := audio(t, (<-toUE).Body); got != relayAccess {
		t.Errorf("offer of the far end's UPDATE names %v towards the UE, want the access termination %v", got, relayAccess)
	}
	if got := audio(t, answer.Body); got != relayCore {
		t.Errorf("answer to the far end's UPDATE names %v, want the core termination %v", got, relayCore)
	}
	requests = pcrf.mediaRequests()
	if len(requests) != 3 {
		t.Fatalf("%d requests to authorise media after the second UPDATE, want 3", len(requests))
	}
	r = requests[2]
	if r.Session != "session-1" || r.SDP.UEOffered || audio(t, r.SDP.Offer) != relayAccess || audio(t, r.SDP.Answer) != ueMedia {
		t.Errorf("request after the far end's UPDATE = %+v; want session-1 with the offer the UE received and its answer", r)
	}
	if got := relay.remote("1", agw.Core); got != farMoved {
		t.Errorf("the core termination sends to %v, want the far end's new address %v", got, farMoved)
	}
}

// TestTargetRefreshReplacesTheContacts is TS 24.229 5.2.6.4.5 item 5
// with 5.2.6.4.6 item 3: an UPDATE is a target refresh request (RFC
// 3311 5.1), so once it is answered the dialog keeps the Contact of the
// request for the party that sent it, and the Contact of the response
// for the other one. A BYE of the P-CSCF then goes to them.
func TestTargetRefreshReplacesTheContacts(t *testing.T) {
	c := newRawCall(t)
	farMoved := "sip:moved@" + c.far.LocalAddr().String()
	refresh := update(c.invite, true, c.ueContact, "1", coreMedia)
	refresh.Set("Contact", "<"+farMoved+">")
	c.send(c.far, refresh)
	<-c.toUE

	// The targets are read from the Store. The UE's stack answers with a
	// Contact that is not the one the UE registered, so in this harness
	// a BYE to it would go the way of a request to the network; the BYEs
	// of a release to the targets of the dialog are checked in
	// release_test.go.
	key := DialogKey{CallID: c.invite.Get("Call-ID"), UETag: tagOf(c.invite.Get("From"))}
	d, ok, _ := c.store.UpdateDialog(context.Background(), key, func(*Dialog) {})
	if !ok {
		t.Fatal("the dialog is gone after the UPDATE")
	}
	if d.Callee.Target != farMoved {
		t.Errorf("target of the callee = %q, want the Contact of its UPDATE %q", d.Callee.Target, farMoved)
	}
	if want := "sip:ue@" + c.ue.LocalAddr().String(); d.Caller.Target != want {
		t.Errorf("target of the UE = %q, want the Contact of its 200 %q", d.Caller.Target, want)
	}
}

// inDialog is a request of the UE of c within the dialog of its INVITE,
// with the method and the CSeq number cseq.
func (c *rawINVITE) inDialog(method sip.Method, cseq string) *sip.Message {
	m := &sip.Message{Method: method, RequestURI: c.farContact}
	m.Add("Route", "<sip:pcscf."+domain+":5060;lr>")
	m.Add("Max-Forwards", "70")
	m.Add("From", c.st.Request.Get("From"))
	m.Add("To", c.st.Request.Get("To")+";tag=callee")
	m.Add("Call-ID", c.st.Request.Get("Call-ID"))
	m.Add("CSeq", cseq+" "+string(method))
	return m
}

// reinvite sends a re-INVITE of the UE of c with the CSeq number cseq
// and a new offer at media, whose SDP session identifier is session, and
// returns the transaction of the UE and the one that the far end answers
// by hand.
func (c *rawINVITE) reinvite(t *testing.T, cseq, session string, media netip.AddrPort) (*sip.ClientTransaction, *sip.ServerTransaction) {
	t.Helper()
	m := c.inDialog(sip.INVITE, cseq)
	m.Add("Contact", c.st.Request.Get("Contact"))
	m.Add("Content-Type", "application/sdp")
	m.Body = sdp.Offer(session, media).Bytes()
	return c.sendReINVITE(t, m)
}

// sendReINVITE sends m, a re-INVITE of the UE of c, and returns the
// transaction of the UE and the one that the far end answers by hand.
func (c *rawINVITE) sendReINVITE(t *testing.T, m *sip.Message) (*sip.ClientTransaction, *sip.ServerTransaction) {
	t.Helper()
	ct, err := c.ue.SendRequest(m, sip.Destination{Transport: sip.UDP, Addr: c.pcscf.LocalAddr()})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case st := <-c.invites:
		return ct, st
	case <-time.After(3 * time.Second):
		t.Fatal("the far end got no re-INVITE")
	}
	return nil, nil
}

// ack hands the P-CSCF the ACK of the UE for the 2xx of the INVITE with
// the CSeq number cseq (RFC 3261 13.2.2.4), the way its stack does.
func (c *rawINVITE) ack(cseq string) {
	c.p.OnACK(c.inDialog(sip.ACK, cseq))
}

// upCall has the far end of c answer the INVITE 200 and the UE
// acknowledge it, so that the call is up. It returns once the ACK of
// the INVITE has reached the far end, and so left what the far end
// receives next to the requests of the tests.
func (c *rawINVITE) upCall(t *testing.T) {
	t.Helper()
	c.st.Respond(c.response(200))
	if r := final(t, c.ct.Responses(), 3*time.Second); r.StatusCode != 200 {
		t.Fatalf("the UE got %d, want the 200 of the far end", r.StatusCode)
	}
	c.ack("1")
	if m := nextRequest(t, "the far end", c.farGot); m.Method != sip.ACK {
		t.Fatalf("the far end got %s, want the ACK of the INVITE", m.Method)
	}
}

// wantAuthorised checks the media that the PCRF holds for the call: the
// service information it got last names offer as the address the UE
// offers its media at, and the access termination of the relay as the
// address the other party's media comes from (TS 29.214 A.1).
func wantAuthorised(t *testing.T, pcrf *fakePolicy, when string, offer netip.AddrPort) {
	t.Helper()
	requests := pcrf.mediaRequests()
	if len(requests) == 0 {
		t.Fatalf("the PCRF has no service information %s, want the media offered from %v", when, offer)
	}
	last := requests[len(requests)-1]
	if got := audio(t, last.SDP.Offer); got != offer {
		t.Errorf("%s the PCRF authorises the media offered from %v, want %v", when, got, offer)
	}
	if got := audio(t, last.SDP.Answer); got != relayAccess {
		t.Errorf("%s the answer the PCRF authorises names %v, want the access termination %v", when, got, relayAccess)
	}
}

// TestRejectedOfferAfterAPreviewKeepsTheAuthorisedMedia: the far end
// shows its answer to a re-INVITE of the UE in a 183 that is not
// reliable, and then turns the offer down with 488. Only an answer in a
// 2xx or a reliable provisional response is the answer (RFC 3261
// 13.2.1), so the session carries the media of the last offer and answer
// that are done (14.1), and the PCRF keeps the authorisation of those
// media: the bearer that the network reserved carries what the call
// carries (TS 29.214 4.4.2). The offer after it is answered, and the
// PCRF authorises the media of that answer.
func TestRejectedOfferAfterAPreviewKeepsTheAuthorisedMedia(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	wantAuthorised(t, pcrf, "for the INVITE", ueMedia)

	ct, st := c.reinvite(t, "2", "2", moved)
	preview := netip.MustParseAddrPort("192.0.2.99:6008")
	progress := sip.NewResponse(st.Request, 183, "")
	progress.Add("Contact", "<"+c.farContact+">")
	progress.Add("Content-Type", "application/sdp")
	progress.Body = sdp.Offer("3", preview).Bytes()
	st.Respond(progress)
	r := next(t, ct.Responses())
	for r.StatusCode == 100 {
		r = next(t, ct.Responses())
	}
	if r.StatusCode != 183 {
		t.Fatalf("the UE got %d, want the 183 of the far end", r.StatusCode)
	}
	st.Respond(sip.NewResponse(st.Request, 488, ""))
	if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 488 {
		t.Fatalf("the re-INVITE got %d, want the 488 of the far end", r.StatusCode)
	}
	wantAuthorised(t, pcrf, "after the 488", ueMedia)
	if n := c.relay.held(); n != 1 {
		t.Fatalf("the relay holds %d contexts after the 488, want the one of the call", n)
	}

	// The UE offers again, and the far end answers in its 200.
	movedAgain := netip.MustParseAddrPort("192.0.2.50:4004")
	ct, st = c.reinvite(t, "3", "4", movedAgain)
	answer := sip.NewResponse(st.Request, 200, "")
	answer.Add("Contact", "<"+c.farContact+">")
	answer.Add("Content-Type", "application/sdp")
	answer.Body = sdp.Offer("5", preview).Bytes()
	st.Respond(answer)
	if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 200 {
		t.Fatalf("the second re-INVITE got %d, want the 200 of the far end", r.StatusCode)
	}
	c.ack("3")
	wantAuthorised(t, pcrf, "for the answered offer", movedAgain)
}

// TestAnswerAfterAPreviewIsAuthorisedOnce: the far end shows its
// answer to a re-INVITE of the UE in a 183 that is not reliable, and
// then answers in its 200. The 183 is no answer (RFC 3261 13.2.1), so
// the PCRF gets nothing for it; the 200 is, and the PCRF gets the media
// of that answer once (TS 29.214 A.1).
func TestAnswerAfterAPreviewIsAuthorisedOnce(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	wantAuthorised(t, pcrf, "for the INVITE", ueMedia)
	before := len(pcrf.mediaRequests())

	ct, st := c.reinvite(t, "2", "2", moved)
	farMedia := netip.MustParseAddrPort("192.0.2.99:6008")
	progress := sip.NewResponse(st.Request, 183, "")
	progress.Add("Contact", "<"+c.farContact+">")
	progress.Add("Content-Type", "application/sdp")
	progress.Body = sdp.Offer("3", farMedia).Bytes()
	st.Respond(progress)
	r := next(t, ct.Responses())
	for r.StatusCode == 100 {
		r = next(t, ct.Responses())
	}
	if r.StatusCode != 183 {
		t.Fatalf("the UE got %d, want the 183 of the far end", r.StatusCode)
	}
	if n := len(pcrf.mediaRequests()); n != before {
		t.Fatalf("the PCRF got %d service information for the 183, want none", n-before)
	}
	answer := sip.NewResponse(st.Request, 200, "")
	answer.Add("Contact", "<"+c.farContact+">")
	answer.Add("Content-Type", "application/sdp")
	answer.Body = sdp.Offer("3", farMedia).Bytes()
	st.Respond(answer)
	if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 200 {
		t.Fatalf("the re-INVITE got %d, want the 200 of the far end", r.StatusCode)
	}
	c.ack("2")
	wantAuthorised(t, pcrf, "for the answer of the 200", moved)
	if n := len(pcrf.mediaRequests()); n != before+1 {
		t.Errorf("the PCRF got %d service information for the re-INVITE, want one for its 200", n-before)
	}
}

// wantACKAndBYE checks that the far end got the ACK of a 2xx and the
// BYE of a release. The P-CSCF sends the ACK first, and the stack of the
// far end hands each message it takes to a goroutine of its own, so the
// two may reach the test either way round.
func wantACKAndBYE(t *testing.T, requests <-chan *sip.Message) {
	t.Helper()
	got := []sip.Method{nextRequest(t, "the far end", requests).Method, nextRequest(t, "the far end", requests).Method}
	if !slices.Contains(got, sip.ACK) || !slices.Contains(got, sip.BYE) {
		t.Errorf("the far end got %v, want the ACK of the 2xx and the BYE of the release", got)
	}
}

// TestRefusedAnswerOfThe2xxAfterAPreviewReleasesTheDialog: the relay
// took the SDP of a 183 that is not reliable, which is no answer (RFC
// 3261 13.2.1), and then does not take the answer of the 2xx. The
// P-CSCF has no answer with the relay's address to pass on (TS 24.229
// 6.7.2.1), and the far end has taken the offer already, so the 2xx goes
// on as it came and the P-CSCF releases the dialog (TS 24.229 5.2.8.1.2)
// once the ACK of that 2xx has passed, so that no BYE overtakes it (RFC
// 3261 15).
func TestRefusedAnswerOfThe2xxAfterAPreviewReleasesTheDialog(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	authorised := len(pcrf.mediaRequests())

	ct, st := c.reinvite(t, "2", "2", moved)
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	progress := sip.NewResponse(st.Request, 183, "")
	progress.Add("Contact", "<"+c.farContact+">")
	progress.Add("Content-Type", "application/sdp")
	progress.Body = sdp.Offer("3", farMoved).Bytes()
	st.Respond(progress)
	r := next(t, ct.Responses())
	for r.StatusCode == 100 {
		r = next(t, ct.Responses())
	}
	if r.StatusCode != 183 {
		t.Fatalf("the UE got %d, want the 183 of the far end", r.StatusCode)
	}

	// The relay has restarted and knows the context no longer.
	c.relay.refuseModify(agw.Core)
	answer := sip.NewResponse(st.Request, 200, "")
	answer.Add("Contact", "<"+c.farContact+">")
	answer.Add("Content-Type", "application/sdp")
	answer.Body = sdp.Offer("3", farMoved).Bytes()
	st.Respond(answer)
	if got := final(t, ct.Responses(), 3*time.Second); got.StatusCode != 200 {
		t.Fatalf("the re-INVITE got %d, want the 200 of the far end", got.StatusCode)
	}
	noRequest(t, "the far end before the ACK", c.farGot)

	c.ack("2")
	wantACKAndBYE(t, c.farGot)
	if m := nextRequest(t, "the UE", c.ueGot); m.Method != sip.BYE {
		t.Errorf("the UE got %s, want the BYE of the release", m.Method)
	}
	if n := len(pcrf.mediaRequests()); n != authorised {
		t.Errorf("the PCRF got %d service information for the answer that the relay did not take, want none", n-authorised)
	}
}

// withQoS is the SDP of s with the segmented QoS preconditions of a
// VoLTE UE on its audio stream (TS 24.229 6.1.2, 6.1.3): mandatory for
// the segment of the writer and optional for the other one, as the
// table of role writes them in an offer or, given the offer, in its
// answer (RFC 3312 5.1, 5.2).
func withQoS(t *testing.T, s sdp.Session, role precondition.Role, offer []byte) []byte {
	t.Helper()
	table := precondition.NewSegmented(role, precondition.Mandatory, precondition.Optional)
	attrs := table.Offer()
	if offer != nil {
		o, err := sdp.Parse(offer)
		if err != nil {
			t.Fatal(err)
		}
		offered, err := o.AudioMedia().Preconditions()
		if err != nil {
			t.Fatal(err)
		}
		if attrs, err = table.Answer(offered); err != nil {
			t.Fatal(err)
		}
	}
	s.AudioMedia().SetPreconditions(attrs)
	return s.Bytes()
}

// answerInAReliable183 has the UE of c offer its media at ueMoved in a
// re-INVITE, and the far end answer it at farMoved in a reliable 183,
// which the UE acknowledges with a PRACK that reaches the far end (RFC
// 3262). With qos, the offer and the answer set the preconditions of a
// VoLTE UE (RFC 3312). It returns the transaction of the UE and the one
// that the far end answers by hand, with the re-INVITE waiting for its
// final response.
func (c *rawINVITE) answerInAReliable183(t *testing.T, pcrf *fakePolicy, ueMoved, farMoved netip.AddrPort, qos bool) (*sip.ClientTransaction, *sip.ServerTransaction) {
	t.Helper()
	m := c.inDialog(sip.INVITE, "2")
	m.Add("Contact", c.st.Request.Get("Contact"))
	m.Add("Content-Type", "application/sdp")
	m.Body = sdp.Offer("2", ueMoved).Bytes()
	if qos {
		m.Add("Require", sip.OptionPrecondition)
		m.Body = withQoS(t, sdp.Offer("2", ueMoved), precondition.Originating, nil)
	}
	ct, st := c.sendReINVITE(t, m)
	progress := sip.NewResponse(st.Request, 183, "")
	progress.Add("Contact", "<"+c.farContact+">")
	progress.Add("Require", sip.Option100rel)
	progress.Add("RSeq", "1")
	progress.Add("Content-Type", "application/sdp")
	progress.Body = sdp.Offer("3", farMoved).Bytes()
	if qos {
		progress.Set("Require", sip.Option100rel+", "+sip.OptionPrecondition)
		progress.Body = withQoS(t, sdp.Offer("3", farMoved), precondition.Terminating, st.Request.Body)
	}
	st.Respond(progress)
	r := next(t, ct.Responses())
	for r.StatusCode == 100 {
		r = next(t, ct.Responses())
	}
	if r.StatusCode != 183 {
		t.Fatalf("the UE got %d, want the reliable 183 of the far end", r.StatusCode)
	}
	prack := c.inDialog(sip.PRACK, "3")
	prack.Set("To", progress.Get("To"))
	prack.Add("RAck", "1 2 INVITE")
	pct, err := c.ue.SendRequest(prack, sip.Destination{Transport: sip.UDP, Addr: c.pcscf.LocalAddr()})
	if err != nil {
		t.Fatal(err)
	}
	if got := final(t, pct.Responses(), 3*time.Second); got.StatusCode != 200 {
		t.Fatalf("the PRACK got %d, want the 200 of the far end", got.StatusCode)
	}
	if m := nextRequest(t, "the far end", c.farGot); m.Method != sip.PRACK {
		t.Fatalf("the far end got %s, want the PRACK of the 183", m.Method)
	}
	wantAuthorised(t, pcrf, "for the answer of the reliable 183", ueMoved)
	if got := c.relay.remote("1", agw.Core); got != farMoved {
		t.Fatalf("the core termination sends to %v after the 183, want %v of its answer", got, farMoved)
	}
	return ct, st
}

// TestRejectedOfferAfterAReliableAnswerGoesBack: the UE offers a new
// port in a re-INVITE, and the far end answers it at a new port of its
// own in a reliable 183, which the UE acknowledges. That offer and
// answer are done (RFC 3261 13.2.1, RFC 3262 5). The far end then ends
// the re-INVITE with 488, or with the 580 of a UE that cannot reserve
// the resources (TS 24.229 6.1.4.3), or the UE cancels the re-INVITE, as
// one does whose own network cannot reserve them (6.1.4.2 item b), and
// the far end answers 487 (RFC 3261 9.2). A far end that follows RFC
// 6141 3.8 answers that CANCEL with a 2xx once it has carried a change
// out, so its 487 comes with preconditions, and without them from one
// that does not follow that clause. The error leaves the session as it
// was before the re-INVITE (RFC 3261 14.1, RFC 6337 3.4), with
// preconditions or without: without them the change counted as executed
// (RFC 6141 3.3), and the far end asks with the error to have it undone
// (RFC 6141 3.2). So both terminations of the relay go back to the media
// of the INVITE before the response goes on, the Dialog keeps those
// media as the last offer and answer, and the PCRF gets the service
// information of those media again (TS 29.214 4.4.2), having got that of
// the answer of the 183 (A.1).
//
// Where the change was executed, the UE then offers the session before
// the re-INVITE anew (RFC 6141 3.4). That re-INVITE and its 200 go
// through the relay as any other, and leave the relay, the Dialog and
// the PCRF at the same media.
func TestRejectedOfferAfterAReliableAnswerGoesBack(t *testing.T) {
	for _, tc := range []struct {
		name   string
		qos    bool
		status int
		// cancel has the UE cancel the re-INVITE, which the far end then
		// answers with status.
		cancel bool
	}{
		{"488 without preconditions", false, 488, false},
		{"488 with preconditions", true, 488, false},
		{"580 with preconditions", true, 580, false},
		{"487 after a CANCEL with preconditions", true, 487, true},
		{"487 after a CANCEL without preconditions", false, 487, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pcrf := &fakePolicy{}
			c := newRawINVITEWith(t, pcrf)
			c.upCall(t)
			wantAuthorised(t, pcrf, "for the INVITE", ueMedia)
			authorised := len(pcrf.mediaRequests())

			farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
			ct, st := c.answerInAReliable183(t, pcrf, moved, farMoved, tc.qos)

			if tc.cancel {
				if err := ct.Cancel(); err != nil {
					t.Fatal(err)
				}
				select {
				case <-st.Cancelled():
				case <-time.After(3 * time.Second):
					t.Fatal("the far end got no CANCEL")
				}
			}
			st.Respond(sip.NewResponse(st.Request, tc.status, ""))
			if got := final(t, ct.Responses(), 3*time.Second); got.StatusCode != tc.status {
				t.Fatalf("the re-INVITE got %d, want the %d of the far end", got.StatusCode, tc.status)
			}
			after := "after the " + strconv.Itoa(tc.status)
			wantAt := func(when string) {
				t.Helper()
				if got := c.relay.remote("1", agw.Access); got != ueMedia {
					t.Errorf("the access termination sends to %v %s, want %v of the INVITE", got, when, ueMedia)
				}
				if got := c.relay.remote("1", agw.Core); got != coreMedia {
					t.Errorf("the core termination sends to %v %s, want %v of the answer to the INVITE", got, when, coreMedia)
				}
				d := c.dialog(t)
				if d.Relay == nil || d.Relay.AccessRemote != ueMedia || d.Relay.CoreRemote != coreMedia {
					t.Errorf("the Dialog keeps %+v as the last offer and answer %s, want %v and %v of the INVITE", d.Relay, when, ueMedia, coreMedia)
				}
				wantAuthorised(t, pcrf, when, ueMedia)
				if d.Authorized == nil || audio(t, d.Authorized.SDP.Offer) != ueMedia {
					t.Errorf("the Dialog keeps %+v as the media that the PCRF has %s, want those of the INVITE", d.Authorized, when)
				}
				if n := c.relay.held(); n != 1 {
					t.Errorf("the relay holds %d contexts %s, want the one of the call", n, when)
				}
			}
			wantAt(after)
			if n := len(pcrf.mediaRequests()); n != authorised+2 {
				t.Errorf("the PCRF got %d service information for the re-INVITE, want two: the answer of the 183, and the media before it again", n-authorised)
			}
			t.Logf("%s: core termination told %v, access termination told %v", after,
				remotes(c.relay.modified("1", agw.Core)), remotes(c.relay.modified("1", agw.Access)))

			ct, st = c.reinvite(t, "4", "4", ueMedia)
			resync := sip.NewResponse(st.Request, 200, "")
			resync.Add("Contact", "<"+c.farContact+">")
			resync.Add("Content-Type", "application/sdp")
			resync.Body = sdp.Offer("4", coreMedia).Bytes()
			st.Respond(resync)
			if got := final(t, ct.Responses(), 3*time.Second); got.StatusCode != 200 {
				t.Fatalf("the re-INVITE that offers the session anew got %d, want the 200 of the far end", got.StatusCode)
			}
			c.ack("4")
			if m := nextRequest(t, "the far end", c.farGot); m.Method != sip.ACK {
				t.Fatalf("the far end got %s, want the ACK of the re-INVITE that offers the session anew", m.Method)
			}
			wantAt("after the re-INVITE that offers the session anew")
			if n := len(pcrf.mediaRequests()); n != authorised+3 {
				t.Errorf("the PCRF got %d service information since the INVITE, want three: the answer of the 183, the media before it again, and the answer of the new re-INVITE", n-authorised)
			}
			noRequest(t, "the far end", c.farGot)
			noRequest(t, "the UE", c.ueGot)
		})
	}
}

// TestRefusedAnswerOfThe2xxAfterAReliableAnswerWithPreconditionsKeepsTheCall:
// the far end answers a re-INVITE of the UE with preconditions in a
// reliable 183, which the UE acknowledges, and then sends its 200, whose
// SDP the relay does not take. The answer of the 183 is the answer (RFC
// 3261 13.2.1), though it only makes the new media ready (RFC 6141 3.3),
// and the relay took it: the SDP of the 200 repeats it, and a failure of
// the relay to take that again changes nothing. The 200 goes on, and the
// call goes on with no release.
func TestRefusedAnswerOfThe2xxAfterAReliableAnswerWithPreconditionsKeepsTheCall(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	ct, st := c.answerInAReliable183(t, pcrf, moved, farMoved, true)

	c.relay.refuseModify(agw.Core)
	answer := sip.NewResponse(st.Request, 200, "")
	answer.Add("Contact", "<"+c.farContact+">")
	answer.Add("Content-Type", "application/sdp")
	answer.Body = withQoS(t, sdp.Offer("3", farMoved), precondition.Terminating, st.Request.Body)
	st.Respond(answer)
	if got := final(t, ct.Responses(), 3*time.Second); got.StatusCode != 200 {
		t.Fatalf("the re-INVITE got %d, want the 200 of the far end", got.StatusCode)
	}
	c.ack("2")
	if m := nextRequest(t, "the far end", c.farGot); m.Method != sip.ACK {
		t.Fatalf("the far end got %s, want the ACK of the 200", m.Method)
	}
	noRequest(t, "the far end after the ACK", c.farGot)
	noRequest(t, "the UE", c.ueGot)
	if n := c.relay.held(); n != 1 {
		t.Errorf("the relay holds %d contexts after the 200, want the one of the call", n)
	}
}
