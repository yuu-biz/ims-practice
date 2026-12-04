package b2bua_test

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/b2bua"
	"github.com/yuu-biz/ims-practice/internal/sdp"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// The tests of this file have the role end a call that it cannot let go
// on: with Refusal.Release, or by declining a response or an ACK
// (Hooks).

// endedByBYE waits until the leg whose Done is done has ended, and
// checks that a BYE of the B2BUA ended it.
func endedByBYE(t *testing.T, what string, done <-chan struct{}, endedBy func() *sip.Message) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not end", what)
	}
	if m := endedBy(); m == nil || m.Method != sip.BYE {
		t.Errorf("%s ended by %v, want a BYE of the B2BUA", what, m)
	}
}

// cancelled waits until the callee's INVITE has ended, and checks that
// a CANCEL ended it.
func cancelled(t *testing.T, in *sip.IncomingCall) {
	t.Helper()
	select {
	case <-in.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the callee's INVITE did not end")
	}
	if !errors.Is(in.Err(), sip.ErrCancelled) {
		t.Errorf("the callee's INVITE ended with %v, want a CANCEL", in.Err())
	}
}

// releaseINFO refuses each INFO with 500 and releases the call.
func releaseINFO(req *sip.Message, _ b2bua.Direction) *b2bua.Refusal {
	if req.Method == "INFO" {
		return &b2bua.Refusal{Status: 500, Release: true}
	}
	return nil
}

// A request that the role refuses with Release gets the refusal, and
// then each side of the answered call gets a BYE.
func TestRefusalReleasesTheAnsweredCall(t *testing.T) {
	h := &hooks{request: releaseINFO}
	calls := make(chan *sip.IncomingCall, 1)
	callee := newUA(t, "callee", func(in *sip.IncomingCall) {
		calls <- in
		in.Accept(answer)
	})
	b2b := newB2BUA(t, h, contactOf(t, callee))
	caller := newUA(t, "caller", func(in *sip.IncomingCall) { in.Reject(480) })
	out, err := caller.Invite(invitation(t, b2b, nil))
	if err != nil {
		t.Fatal(err)
	}
	if _, final := finalOf(t, out); final.StatusCode != 200 {
		t.Fatalf("the call got %d", final.StatusCode)
	}
	in := within(t, "call at the callee", calls)
	if resp, err := out.Send("INFO", sip.Body{}); err != nil || resp.StatusCode != 500 {
		t.Errorf("the INFO got %v %v, want the role's 500", resp, err)
	}
	endedByBYE(t, "the caller's call", out.Done(), out.EndedBy)
	endedByBYE(t, "the callee's call", in.Done(), in.EndedBy)
}

// Before the callee has answered, a release ends the caller's INVITE
// with 500 and cancels the one toward the callee.
func TestRefusalReleasesTheEarlyCall(t *testing.T) {
	h := &hooks{request: releaseINFO}
	calls := make(chan *sip.IncomingCall, 1)
	callee := newUA(t, "callee", func(in *sip.IncomingCall) {
		calls <- in
		in.Progress(180, sip.Body{})
	})
	b2b := newB2BUA(t, h, contactOf(t, callee))
	caller := newUA(t, "caller", func(in *sip.IncomingCall) { in.Reject(480) })
	out, err := caller.Invite(invitation(t, b2b, nil))
	if err != nil {
		t.Fatal(err)
	}
	in := within(t, "call at the callee", calls)
	if resp := within(t, "180 at the caller", out.Responses()); resp.StatusCode != 180 {
		t.Fatalf("the caller got %d, want 180", resp.StatusCode)
	}
	if resp, err := out.Send("INFO", sip.Body{}); err != nil || resp.StatusCode != 500 {
		t.Errorf("the INFO got %v %v, want the role's 500", resp, err)
	}
	if _, final := finalOf(t, out); final.StatusCode != 500 {
		t.Errorf("the INVITE got %d, want 500", final.StatusCode)
	}
	cancelled(t, in)
}

// A provisional response that the role declines does not reach the
// caller: the caller's INVITE gets 500, and the callee a CANCEL.
func TestDeclinedProvisionalResponseReleasesTheCall(t *testing.T) {
	h := &hooks{decline: func(m *sip.Message, _ b2bua.Direction) bool { return m.StatusCode == 183 }}
	calls := make(chan *sip.IncomingCall, 1)
	callee := newUA(t, "callee", func(in *sip.IncomingCall) {
		calls <- in
		in.Progress(183, answer)
	})
	b2b := newB2BUA(t, h, contactOf(t, callee))
	caller := newUA(t, "caller", func(in *sip.IncomingCall) { in.Reject(480) })
	out, err := caller.Invite(invitation(t, b2b, nil))
	if err != nil {
		t.Fatal(err)
	}
	in := within(t, "call at the callee", calls)
	provisional, final := finalOf(t, out)
	if final.StatusCode != 500 {
		t.Errorf("the INVITE got %d, want 500", final.StatusCode)
	}
	for _, resp := range provisional {
		if resp.StatusCode == 183 {
			t.Error("the caller got the 183 that the role declined")
		}
	}
	cancelled(t, in)
}

// A 2xx that the role declines does not reach the caller, which gets 500
// in its place; the callee's 2xx is acknowledged, and the callee gets a
// BYE.
func TestDeclined2xxReleasesTheCall(t *testing.T) {
	h := &hooks{decline: func(m *sip.Message, _ b2bua.Direction) bool { return m.StatusCode == 200 }}
	calls := make(chan *sip.IncomingCall, 1)
	acked := make(chan error, 1)
	callee := newUA(t, "callee", func(in *sip.IncomingCall) {
		calls <- in
		_, err := in.Accept(answer)
		acked <- err
	})
	b2b := newB2BUA(t, h, contactOf(t, callee))
	caller := newUA(t, "caller", func(in *sip.IncomingCall) { in.Reject(480) })
	out, err := caller.Invite(invitation(t, b2b, nil))
	if err != nil {
		t.Fatal(err)
	}
	in := within(t, "call at the callee", calls)
	if _, final := finalOf(t, out); final.StatusCode != 500 {
		t.Errorf("the INVITE got %d, want 500", final.StatusCode)
	}
	if err := within(t, "ACK at the callee", acked); err != nil {
		t.Errorf("the callee's 2xx got no ACK: %v", err)
	}
	endedByBYE(t, "the callee's call", in.Done(), in.EndedBy)
}

// A 2xx to a request within the dialog that the role declines: the
// request gets 500 in its place, and both sides get a BYE.
func TestDeclined2xxOfARequestReleasesTheCall(t *testing.T) {
	var armed atomic.Bool
	h := &hooks{decline: func(m *sip.Message, d b2bua.Direction) bool {
		return armed.Load() && m.StatusCode == 200 && d == b2bua.ToCaller
	}}
	calls := make(chan *sip.IncomingCall, 1)
	callee := newUA(t, "callee", func(in *sip.IncomingCall) {
		calls <- in
		in.Handle(func(r *sip.InDialogRequest) { r.Accept(answer) })
		in.Accept(answer)
	})
	b2b := newB2BUA(t, h, contactOf(t, callee))
	caller := newUA(t, "caller", func(in *sip.IncomingCall) { in.Reject(480) })
	out, err := caller.Invite(invitation(t, b2b, nil))
	if err != nil {
		t.Fatal(err)
	}
	if _, final := finalOf(t, out); final.StatusCode != 200 {
		t.Fatalf("the call got %d", final.StatusCode)
	}
	in := within(t, "call at the callee", calls)
	armed.Store(true)
	if resp, err := out.ReInvite(offer); err != nil || resp.StatusCode != 500 {
		t.Errorf("the re-INVITE got %v %v, want 500 in the place of the declined 2xx", resp, err)
	}
	endedByBYE(t, "the caller's call", out.Done(), out.EndedBy)
	endedByBYE(t, "the callee's call", in.Done(), in.EndedBy)
}

// An answer in the ACK that the role declines does not go on: the
// callee's 2xx gets an ACK without it, and both sides get a BYE.
func TestDeclinedAckReleasesTheCall(t *testing.T) {
	h := &hooks{decline: func(m *sip.Message, _ b2bua.Direction) bool { return m.Method == sip.ACK }}
	calls := make(chan *sip.IncomingCall, 1)
	w := newWire()
	callee := startUA(t, "callee", timers, w, func(in *sip.IncomingCall) {
		calls <- in
		in.Accept(offer)
	})
	b2b := newB2BUA(t, h, contactOf(t, callee))
	caller := newUA(t, "caller", func(in *sip.IncomingCall) { in.Reject(480) })
	inv := invitation(t, b2b, nil)
	inv.Body = sip.Body{}
	out, err := caller.Invite(inv)
	if err != nil {
		t.Fatal(err)
	}
	if _, final := finalOf(t, out); final.StatusCode != 200 {
		t.Fatalf("the call got %d", final.StatusCode)
	}
	if err := out.Ack(answer); err != nil {
		t.Fatalf("ACK: %v", err)
	}
	in := within(t, "call at the callee", calls)
	endedByBYE(t, "the caller's call", out.Done(), out.EndedBy)
	endedByBYE(t, "the callee's call", in.Done(), in.EndedBy)
	// A retransmission of the 200 that crosses the ACK gets an ACK again
	// (RFC 3261 13.2.2.4), and none of them has the declined answer: the
	// UA that ends the call answers the offer of the 200 by rejecting
	// every stream (RFC 3264 6).
	bodies := w.bodies(sip.ACK)
	if len(bodies) == 0 {
		t.Error("the callee got no ACK")
	}
	for _, b := range bodies {
		answer, err := sdp.Parse([]byte(b))
		if err != nil {
			t.Errorf("the callee got an ACK with %q, want an answer that rejects the offer: %v", b, err)
			continue
		}
		for _, m := range answer.Media {
			if m.Port != 0 {
				t.Errorf("the callee got an ACK with %q, want no stream accepted", b)
			}
		}
	}
}

// A release that comes after the callee's 2xx, while the Call prepares
// that 2xx for the caller: the caller has no final response yet, so it
// gets 500 and not the 2xx, and the callee gets a BYE.
func TestReleaseBeforeTheCallerHasThe2xx(t *testing.T) {
	h := &hooks{request: releaseINFO}
	calls := make(chan *sip.IncomingCall, 1)
	callee := newUA(t, "callee", func(in *sip.IncomingCall) {
		calls <- in
		in.Progress(180, sip.Body{})
		in.Accept(answer)
	})
	b2b := newB2BUA(t, h, contactOf(t, callee))
	caller := newUA(t, "caller", func(in *sip.IncomingCall) { in.Reject(480) })
	outs := make(chan *sip.OutgoingCall, 1)
	finals := make(chan *sip.Message, 1)
	// over is closed once the caller's INVITE has its final response, or
	// once its responses end without one, as they do when the caller's UA
	// closes after the test.
	over := make(chan struct{})
	h.answer = func() {
		// The caller's INFO in its early dialog crosses the callee's 2xx,
		// and the role releases the call for it. The 2xx waits here until
		// the caller's INVITE has its final response.
		out := <-outs
		if resp, err := out.Send("INFO", sip.Body{}); err != nil || resp.StatusCode != 500 {
			t.Errorf("the caller's INFO got %v %v, want the role's 500", resp, err)
		}
		<-over
	}
	out, err := caller.Invite(invitation(t, b2b, nil))
	if err != nil {
		t.Fatal(err)
	}
	outs <- out
	go func() {
		defer close(over)
		for resp := range out.Responses() {
			if resp.StatusCode >= 200 {
				finals <- resp
				return
			}
		}
	}()
	in := within(t, "call at the callee", calls)
	if final := within(t, "final response at the caller", finals); final.StatusCode != 500 {
		t.Errorf("the INVITE got %d, want 500", final.StatusCode)
	}
	endedByBYE(t, "the callee's call", in.Done(), in.EndedBy)
}

// A PRACK that the role refuses ends the INVITE, even without a
// release: the callee's reliable response gets no PRACK. The caller has
// its 200 for the PRACK, its INVITE gets 500, and the callee a CANCEL.
func TestRefusedPRACKEndsTheINVITE(t *testing.T) {
	h := &hooks{request: func(req *sip.Message, _ b2bua.Direction) *b2bua.Refusal {
		if req.Method == sip.PRACK {
			return &b2bua.Refusal{Status: 403}
		}
		return nil
	}}
	calls := make(chan *sip.IncomingCall, 1)
	callee := newUA(t, "callee", func(in *sip.IncomingCall) {
		calls <- in
		in.Progress(183, answer)
	})
	b2b := newB2BUA(t, h, contactOf(t, callee))
	caller := newUA(t, "caller", func(in *sip.IncomingCall) { in.Reject(480) })
	out, err := caller.Invite(invitation(t, b2b, nil))
	if err != nil {
		t.Fatal(err)
	}
	in := within(t, "call at the callee", calls)
	if _, final := finalOf(t, out); final.StatusCode != 500 {
		t.Errorf("the INVITE got %d, want 500", final.StatusCode)
	}
	cancelled(t, in)
}

// A release before the callee's answer, whose 2xx crosses the CANCEL:
// the caller has its 500, and the callee's 2xx still gets its ACK and
// then a BYE, as the B2BUA has given the call up (RFC 3261 13.2.2.4,
// 15). The B2BUA cancels only once the release has given the caller's
// INVITE its 500, and the callee answers as that CANCEL comes: the
// goroutine that receives the CANCEL holds it until the 200 has gone
// out, so that the callee's UA reads it with the INVITE answered, and
// it changes nothing (9.2).
func TestCalleeAnswerCrossingTheCancelOfARelease(t *testing.T) {
	h := &hooks{request: releaseINFO}
	cancelCame, okSent := make(chan struct{}), make(chan struct{})
	var cancelOnce, okOnce sync.Once
	var okLate atomic.Bool
	observe := func(c sip.Capture) {
		cseq, _ := sip.ParseCSeq(c.Message.Get("CSeq"))
		switch {
		case c.Sent && c.Message.StatusCode == 200 && cseq.Method == sip.INVITE:
			okOnce.Do(func() { close(okSent) })
		case !c.Sent && c.Message.Method == sip.CANCEL:
			cancelOnce.Do(func() {
				close(cancelCame)
				select {
				case <-okSent:
				case <-time.After(5 * time.Second):
					okLate.Store(true)
				}
			})
		}
	}
	calls := make(chan *sip.IncomingCall, 1)
	acked := make(chan error, 1)
	callee := observedUA(t, "callee", timers, observe, func(in *sip.IncomingCall) {
		calls <- in
		in.Progress(180, sip.Body{})
		select {
		case <-cancelCame:
		case <-in.Done():
			return
		}
		_, err := in.Accept(answer)
		acked <- err
	})
	b2b := newB2BUA(t, h, contactOf(t, callee))
	caller := newUA(t, "caller", func(in *sip.IncomingCall) { in.Reject(480) })
	out, err := caller.Invite(invitation(t, b2b, nil))
	if err != nil {
		t.Fatal(err)
	}
	in := within(t, "call at the callee", calls)
	if resp := within(t, "180 at the caller", out.Responses()); resp.StatusCode != 180 {
		t.Fatalf("the caller got %d, want 180", resp.StatusCode)
	}
	if resp, err := out.Send("INFO", sip.Body{}); err != nil || resp.StatusCode != 500 {
		t.Errorf("the INFO got %v %v, want the role's 500", resp, err)
	}
	if _, final := finalOf(t, out); final.StatusCode != 500 {
		t.Errorf("the INVITE got %d, want 500", final.StatusCode)
	}
	if err := within(t, "ACK at the callee", acked); err != nil {
		t.Errorf("the callee's 2xx got no ACK: %v", err)
	}
	if okLate.Load() {
		t.Error("the callee's 200 had not gone out 5 s after the CANCEL came, so its UA read the CANCEL first")
	}
	endedByBYE(t, "the callee's call", in.Done(), in.EndedBy)
}
