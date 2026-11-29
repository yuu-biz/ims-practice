package mrfc_test

import (
	"context"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/agw"
	"github.com/yuu-biz/ims-practice/internal/mrfc"
	"github.com/yuu-biz/ims-practice/internal/rtptest"
	"github.com/yuu-biz/ims-practice/internal/sdp"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// The MRFC has the MRFP change the termination of a party before it
// answers the re-INVITE, so the peer may cancel the re-INVITE in
// between. The UA then answers it with 487 (Request Terminated) (RFC
// 3261 9.2), and the session stays as it was before the re-INVITE (RFC
// 3261 12.2.2, RFC 6141 3.1): the termination goes back to the mode,
// the address and the payload type of the last offer and answer.

// gated holds back the answer of the MRFP to the first Modify that sets
// mode, once the MRFP has made the change, until release is closed:
// applied is closed then. The request fails as an MRFP that does not
// answer in time fails it.
type gated struct {
	mrfc.MRFP
	mode    agw.Mode
	once    sync.Once
	applied chan struct{}
	release chan struct{}
}

func gate(p mrfc.MRFP, mode agw.Mode) *gated {
	return &gated{MRFP: p, mode: mode, applied: make(chan struct{}), release: make(chan struct{})}
}

func (g *gated) Modify(ctx context.Context, id string, tid agw.TerminationID, change agw.TerminationRequest) error {
	if err := g.MRFP.Modify(ctx, id, tid, change); err != nil {
		return err
	}
	first := false
	if change.Mode == g.mode {
		g.once.Do(func() { first = true; close(g.applied) })
	}
	if !first {
		return nil
	}
	select {
	case <-g.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// holdOffer is the offer of a party that holds the call: sendonly,
// from another port, with PCMU under a dynamic payload type, so that a termination left with it sends nowhere that
// the party listens, and under another number.
func holdOffer(t *testing.T, addr netip.AddrPort) sip.Body {
	t.Helper()
	o, err := sdp.AudioOffer("1", addr, []sdp.Codec{{PayloadType: dynamicPCMU, Name: sdp.NamePCMU, ClockRate: 8000}})
	if err != nil {
		t.Fatal(err)
	}
	o.AudioMedia().SetDirection("sendonly")
	return sip.Body{Type: "application/sdp", Content: o.Bytes()}
}

// termination is the termination of the MRFP whose own address is
// local, once want holds for it.
func termination(t *testing.T, r *agw.Relay, local netip.AddrPort, want func(agw.Termination) bool, what string) agw.Termination {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var last agw.Termination
		for _, c := range r.Contexts() {
			for _, term := range c.Terminations {
				if term.Local == local {
					last = *term
				}
			}
		}
		if want(last) {
			return last
		}
		if time.Now().After(deadline) {
			t.Fatalf("the termination at %v is %+v, want %s", local, last, what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// cancelDuringModify sends the re-INVITE with body on out, cancels it
// once the MRFP has made the change that g holds back, and lets the MRFP
// answer once the re-INVITE has its final response, which it returns.
func cancelDuringModify(t *testing.T, out *sip.OutgoingCall, g *gated, body sip.Body) *sip.Message {
	t.Helper()
	type result struct {
		resp *sip.Message
		err  error
	}
	done := make(chan result, 1)
	go func() {
		resp, err := out.ReInvite(body)
		done <- result{resp, err}
	}()
	select {
	case <-g.applied:
	case <-time.After(10 * time.Second):
		t.Fatal("the MRFP got no Modify for the re-INVITE")
	}
	if err := out.CancelReInvite(); err != nil {
		t.Fatalf("CancelReInvite: %v", err)
	}
	var r result
	select {
	case r = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the cancelled re-INVITE got no final response")
	}
	close(g.release)
	if r.err != nil {
		t.Fatalf("the cancelled re-INVITE: %v", r.err)
	}
	return r.resp
}

// A party of a conference holds it, and gives the hold up while the
// MRFP changes its termination. The re-INVITE ends with 487, and the
// party hears the mix again, at its old address and under its old
// payload type.
func TestACancelledHoldPutsThePartyBackInTheMix(t *testing.T) {
	media := startMRFP(t)
	processor := media.processor("mrfp1")
	g := gate(processor.Control, agw.ReceiveOnly)
	processor.Control = g
	m := startMRFC(t, mrfc.NewMemoryStore(), processor)
	as := newUA(t, "mmtel", nil)
	listener, speaker := party(t), party(t)
	held := invite(t, as, "sip:conf=cancelled@"+m.host, offerFrom(t, addrOf(listener), "sendrecv"))
	okHeld := final(t, held)
	if okHeld.StatusCode != 200 {
		t.Fatalf("the party that holds got %d", okHeld.StatusCode)
	}
	defer held.Bye()
	other := invite(t, as, "sip:conf=cancelled@"+m.host, offerFrom(t, addrOf(speaker), "sendrecv"))
	okOther := final(t, other)
	if okOther.StatusCode != 200 {
		t.Fatalf("the other party got %d", okOther.StatusCode)
	}
	defer other.Bye()
	local := mrfpAddress(t, okHeld)

	resp := cancelDuringModify(t, held, g, holdOffer(t, addrOf(party(t))))
	if resp.StatusCode != 487 {
		t.Fatalf("the cancelled hold got %d, want 487", resp.StatusCode)
	}
	termination(t, media.relay, local, func(term agw.Termination) bool {
		return term.Mode == agw.SendReceive && term.Remote == addrOf(listener)
	}, "sendrecv to the address of the first offer once the hold is cancelled")

	// Packets of the mix from before the hold hold no tone, so the
	// tone shows that the termination sends the mix again.
	speak(t, speaker, mrfpAddress(t, okOther), sdp.PCMU, 1000)
	samples := rtptest.Heard(t, listener, rtptest.PCMU, []float64{1000}, 30, 10*time.Second)
	if p := rtptest.Power(samples, 1000); p < 1e5 {
		t.Errorf("the party hears the other party only at %.0f after the cancelled hold", p)
	}
}

// A party holds the conference with a 200, and gives up the re-INVITE
// that takes it back while the MRFP changes its termination. The hold
// is the last offer and answer, so the termination stays recvonly.
func TestACancelledResumeKeepsTheHold(t *testing.T) {
	media := startMRFP(t)
	processor := media.processor("mrfp1")
	g := gate(processor.Control, agw.SendReceive)
	processor.Control = g
	m := startMRFC(t, mrfc.NewMemoryStore(), processor)
	as := newUA(t, "mmtel", nil)
	p := party(t)
	out := invite(t, as, "sip:conf=resume@"+m.host, offerFrom(t, addrOf(p), "sendrecv"))
	ok := final(t, out)
	if ok.StatusCode != 200 {
		t.Fatalf("got %d", ok.StatusCode)
	}
	defer out.Bye()
	local := mrfpAddress(t, ok)
	holding := addrOf(party(t))
	if resp, err := out.ReInvite(holdOffer(t, holding)); err != nil || resp.StatusCode != 200 {
		t.Fatalf("the hold got %v, %v; want 200", resp, err)
	}
	if err := out.CancelReInvite(); err != sip.ErrNoReInvite {
		t.Fatalf("CancelReInvite after the 200 of the hold: %v, want ErrNoReInvite", err)
	}

	resp := cancelDuringModify(t, out, g, offerFrom(t, addrOf(p), "sendrecv"))
	if resp.StatusCode != 487 {
		t.Fatalf("the cancelled resume got %d, want 487", resp.StatusCode)
	}
	termination(t, media.relay, local, func(term agw.Termination) bool {
		return term.Mode == agw.ReceiveOnly && term.Remote == holding
	}, "recvonly to the address of the hold once the resume is cancelled")
}
