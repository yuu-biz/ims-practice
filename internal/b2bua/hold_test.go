package b2bua_test

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/b2bua"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// This file is about a re-INVITE that the callee sends as soon as its
// 2xx has the ACK. The UA of the callee's leg sends that ACK before the
// role has the 2xx, so the re-INVITE may reach the B2BUA while the role
// is still preparing the 2xx for the caller. The B2BUA sends no INVITE
// in the caller's dialog before the caller has acknowledged the 2xx, so
// it holds the re-INVITE until then.

// calleeOffer is the offer of the callee's re-INVITE.
var calleeOffer = sip.Body{Type: "application/sdp", Content: []byte("v=0\r\no=callee 1 2 IN IP4 127.0.0.1\r\n")}

// heldCall is a call through the B2BUA that holds a re-INVITE of the
// callee, while its role holds the 2xx of the call.
type heldCall struct {
	// out is the caller's call, in the callee's.
	out *sip.OutgoingCall
	in  *sip.IncomingCall
	// callerWire keeps the requests that reached the caller.
	callerWire *wire
	// reinvited gets the final response to the callee's re-INVITE.
	reinvited <-chan result
	// release lets the role pass the 2xx on.
	release func()
}

// holdReInvite is a call through a B2BUA with h, whose callee sends a
// re-INVITE with calleeOffer as soon as its 2xx has the ACK, and whose
// role holds the 2xx until release is called. It returns once the
// B2BUA holds the re-INVITE: the callee has the 100 (Trying) that the
// stack of the B2BUA sends for an INVITE that its user has not answered
// within 200 ms (RFC 3261 17.2.1). A final response that comes first
// fails the test.
func holdReInvite(t *testing.T, h *hooks) heldCall {
	t.Helper()
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	t.Cleanup(release)
	h.answer = func() {
		select {
		case <-gate:
		case <-time.After(5 * time.Second):
			t.Errorf("the role held the 2xx for 5 s, and the test did not let it go")
		}
	}
	calleeWire := newWire()
	calleeWire.responses = make(chan *sip.Message, 64)
	calls := make(chan *sip.IncomingCall, 1)
	reinvited := make(chan result, 1)
	callee := startUA(t, "callee", timers, calleeWire, func(in *sip.IncomingCall) {
		go func() {
			if _, err := in.Accept(answer); err != nil {
				reinvited <- result{err: err}
				return
			}
			calls <- in
			resp, err := in.ReInvite(calleeOffer)
			reinvited <- result{resp: resp, err: err}
		}()
	})
	b2b := newB2BUA(t, h, contactOf(t, callee))
	callerWire := newWire()
	caller := startUA(t, "caller", timers, callerWire, func(in *sip.IncomingCall) { in.Reject(480) })
	out, err := caller.Invite(invitation(t, b2b, answerOffers(make(chan *sip.Message, 2))))
	if err != nil {
		t.Fatal(err)
	}
	in := within(t, "the ACK of the callee's 2xx", calls)
	if first := firstResponse(t, calleeWire, sip.INVITE); first.StatusCode != 100 {
		t.Fatalf("the callee's re-INVITE got %d before the caller had the 2xx, want the B2BUA to hold it", first.StatusCode)
	}
	return heldCall{out: out, in: in, callerWire: callerWire, reinvited: reinvited, release: release}
}

// firstResponse is the first response to a request of method that the
// node of w received. It fails the test when none comes within 5 s.
func firstResponse(t *testing.T, w *wire, method sip.Method) *sip.Message {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case m := <-w.responses:
			if cseq, err := sip.ParseCSeq(m.Get("CSeq")); err == nil && cseq.Method == method {
				return m
			}
		case <-timeout:
			t.Fatalf("no response to the %s within 5 s", method)
		}
	}
}

// status is the status code of the final response in r, or its error.
func status(r result) string {
	if r.err != nil {
		return r.err.Error()
	}
	return strconv.Itoa(r.resp.StatusCode)
}

// The B2BUA holds the callee's re-INVITE until the caller has
// acknowledged the 2xx. Then the re-INVITE reaches the caller, and the
// callee gets the caller's answer.
func TestTheCalleesReInviteRightAfterItsACK(t *testing.T) {
	c := holdReInvite(t, &hooks{})
	c.release()
	if _, final := finalOf(t, c.out); final.StatusCode != 200 {
		t.Fatalf("the call got %d", final.StatusCode)
	}
	r := within(t, "the final response to the callee's re-INVITE", c.reinvited)
	if r.err != nil {
		t.Fatalf("the callee's re-INVITE: %v", r.err)
	}
	if r.resp.StatusCode != 200 || string(r.resp.Body) != string(callerSession(2).Content) {
		t.Fatalf("the callee's re-INVITE got %d with %q, want 200 with the caller's answer", r.resp.StatusCode, r.resp.Body)
	}
	if got := c.callerWire.bodies(sip.INVITE); len(got) != 1 || got[0] != string(calleeOffer.Content) {
		t.Errorf("the caller got re-INVITEs with %q, want one with the callee's offer", got)
	}
	c.out.Bye()
}

// The callee hangs up while the B2BUA holds its re-INVITE. The BYE ends
// the callee's leg and the re-INVITE with it, which gets 487 (RFC 3261
// 15.1.2) though the caller has not acknowledged the 2xx. The caller
// never gets that re-INVITE: it gets the 2xx, and then a BYE.
func TestTheCalleesHeldReInviteEndsWithItsBYE(t *testing.T) {
	c := holdReInvite(t, &hooks{})
	if err := c.in.Bye(); err != nil {
		t.Fatalf("the callee's BYE: %v", err)
	}
	r := within(t, "the final response to the held re-INVITE", c.reinvited)
	if r.err != nil || r.resp.StatusCode != 487 {
		t.Errorf("the held re-INVITE got %s, want 487", status(r))
	}
	c.release()
	if _, final := finalOf(t, c.out); final.StatusCode != 200 {
		t.Fatalf("the call got %d", final.StatusCode)
	}
	endedByBYE(t, "the caller's call", c.out.Done(), c.out.EndedBy)
	if c.callerWire.has(sip.INVITE) {
		t.Errorf("the caller got %v, want no re-INVITE of a callee who has hung up", c.callerWire.requests())
	}
}

// The role cannot pass the 2xx on while the B2BUA holds the callee's
// re-INVITE: the caller gets 500 in its place and the callee a BYE
// (b2bua.Hooks), and the held re-INVITE gets 487. The caller never had
// a dialog for it, and never gets it.
func TestTheCalleesHeldReInviteEndsWithADeclinedAnswer(t *testing.T) {
	c := holdReInvite(t, &hooks{decline: func(m *sip.Message, d b2bua.Direction) bool {
		return d == b2bua.ToCaller && m.StatusCode == 200
	}})
	c.release()
	if _, final := finalOf(t, c.out); final.StatusCode != 500 {
		t.Errorf("the INVITE got %d, want 500", final.StatusCode)
	}
	r := within(t, "the final response to the held re-INVITE", c.reinvited)
	if r.err != nil || r.resp.StatusCode != 487 {
		t.Errorf("the held re-INVITE got %s, want 487", status(r))
	}
	endedByBYE(t, "the callee's call", c.in.Done(), c.in.EndedBy)
	if c.callerWire.has(sip.INVITE) {
		t.Errorf("the caller got %v, want no re-INVITE in a call that it never had", c.callerWire.requests())
	}
}

// The callee cancels the re-INVITE that the B2BUA holds. Nothing of it
// has gone to the caller, so the B2BUA answers it 487 at once (RFC 3261
// 9.2), though the caller has not acknowledged the 2xx, and the caller
// gets neither the re-INVITE nor a CANCEL.
func TestTheCancelOfTheCalleesHeldReInvite(t *testing.T) {
	c := holdReInvite(t, &hooks{})
	if err := c.in.CancelReInvite(cancelReason.Header()); err != nil {
		t.Fatalf("the callee's CANCEL: %v", err)
	}
	r := within(t, "the final response to the held re-INVITE that the callee cancelled", c.reinvited)
	if r.err != nil || r.resp.StatusCode != 487 {
		t.Errorf("the cancelled re-INVITE got %s, want 487", status(r))
	}
	c.release()
	if _, final := finalOf(t, c.out); final.StatusCode != 200 {
		t.Fatalf("the call got %d", final.StatusCode)
	}
	if err := c.out.Bye(); err != nil {
		t.Fatalf("the caller's BYE: %v", err)
	}
	if c.callerWire.has(sip.INVITE) || c.callerWire.has(sip.CANCEL) {
		t.Errorf("the caller got %v, want neither the re-INVITE that the callee cancelled nor a CANCEL", c.callerWire.requests())
	}
}
