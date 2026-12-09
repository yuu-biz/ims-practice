package pcscf

import (
	"context"
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/agw"
	"github.com/yuu-biz/ims-practice/internal/policy"
	"github.com/yuu-biz/ims-practice/internal/precondition"
	"github.com/yuu-biz/ims-practice/internal/sdp"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// The tests of this file are the re-INVITE without an offer, which asks
// the party it reaches for one: its 2xx carries the offer and the ACK
// the answer (RFC 3261 13.2.1, 14.1).

// reinviteWithoutOffer sends a re-INVITE of the UE of c with the CSeq
// number cseq and no offer, and returns the transaction of the UE and
// the one that the far end answers by hand.
func (c *rawINVITE) reinviteWithoutOffer(t *testing.T, cseq string) (*sip.ClientTransaction, *sip.ServerTransaction) {
	t.Helper()
	m := c.inDialog(sip.INVITE, cseq)
	m.Add("Contact", c.st.Request.Get("Contact"))
	return c.sendReINVITE(t, m)
}

// ackWithAnswer hands the P-CSCF the ACK of the UE for the 2xx with the
// CSeq number cseq, carrying the UE's answer at media to the offer of
// that 2xx (RFC 3261 13.2.2.4).
func (c *rawINVITE) ackWithAnswer(cseq, session string, media netip.AddrPort) {
	m := c.inDialog(sip.ACK, cseq)
	m.Add("Content-Type", "application/sdp")
	m.Body = sdp.Offer(session, media).Bytes()
	c.p.OnACK(m)
}

// offerIn2xx has the far end of c answer the re-INVITE of st with its
// offer at media (RFC 3261 14.1), and returns the 2xx as the UE got it.
func (c *rawINVITE) offerIn2xx(t *testing.T, ct *sip.ClientTransaction, st *sip.ServerTransaction, session string, media netip.AddrPort) *sip.Message {
	t.Helper()
	ok := sip.NewResponse(st.Request, 200, "")
	ok.Add("Contact", "<"+c.farContact+">")
	ok.Add("Content-Type", "application/sdp")
	ok.Body = sdp.Offer(session, media).Bytes()
	st.Respond(ok)
	resp := final(t, ct.Responses(), 3*time.Second)
	if resp.StatusCode != 200 {
		t.Fatalf("the re-INVITE without an offer got %d, want the 200 of the far end", resp.StatusCode)
	}
	return resp
}

// offerIn183 has the far end of c show its offer at media in a 183 that
// is not reliable, before the 2xx that carries it (RFC 3261 13.2.1),
// and waits for the UE to get that 183.
func (c *rawINVITE) offerIn183(t *testing.T, ct *sip.ClientTransaction, st *sip.ServerTransaction, session string, media netip.AddrPort) {
	t.Helper()
	progress := sip.NewResponse(st.Request, 183, "")
	progress.Add("Contact", "<"+c.farContact+">")
	progress.Add("Content-Type", "application/sdp")
	progress.Body = sdp.Offer(session, media).Bytes()
	st.Respond(progress)
	r := next(t, ct.Responses())
	for r.StatusCode == 100 {
		r = next(t, ct.Responses())
	}
	if r.StatusCode != 183 {
		t.Fatalf("the UE got %d, want the 183 of the far end", r.StatusCode)
	}
}

// TestOfferInThe2xxOfAReINVITEWithoutAnOfferIsRelayedAndAuthorised: the
// UE asks the far end for an offer with a re-INVITE without one, so the
// 2xx carries the offer and the ACK the answer (RFC 3261 13.2.1, 14.1).
// Both go through the relay context of the dialog, as the offer and the
// answer of a re-INVITE that offers do (TS 24.229 6.7.2.1), and the PCRF
// gets the service information of the media they agree on with the
// answer (TS 29.214 A.1).
func TestOfferInThe2xxOfAReINVITEWithoutAnOfferIsRelayedAndAuthorised(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	wantAuthorised(t, pcrf, "for the INVITE", ueMedia)
	before := len(pcrf.mediaRequests())

	ct, st := c.reinviteWithoutOffer(t, "2")
	if len(st.Request.Body) != 0 {
		t.Fatalf("the far end got a re-INVITE with %d bytes of body, want one without an offer", len(st.Request.Body))
	}
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	resp := c.offerIn2xx(t, ct, st, "3", farMoved)
	if got := audio(t, resp.Body); got != relayAccess {
		t.Errorf("the offer in the 2xx names %v at the UE, want the access termination %v", got, relayAccess)
	}
	if got := c.relay.remote("1", agw.Core); got != farMoved {
		t.Errorf("the core termination sends to %v, want the address of the offer %v", got, farMoved)
	}
	if n := len(pcrf.mediaRequests()); n != before {
		t.Errorf("the PCRF got %d service information for the offer of the 2xx, want none before the answer", n-before)
	}

	// The answer in the ACK moves the UE's media, so the access
	// termination is asked to latch onto the new source of it.
	ueMoved := netip.MustParseAddrPort("192.0.2.10:4006")
	c.ackWithAnswer("2", "4", ueMoved)
	ack := nextRequest(t, "the far end", c.farGot)
	if ack.Method != sip.ACK {
		t.Fatalf("the far end got %s, want the ACK with the answer", ack.Method)
	}
	if got := audio(t, ack.Body); got != relayCore {
		t.Errorf("the answer in the ACK names %v at the far end, want the core termination %v", got, relayCore)
	}
	if got := c.relay.remote("1", agw.Access); got != ueMoved {
		t.Errorf("the access termination sends to %v, want the address of the answer %v", got, ueMoved)
	}
	wantLatchings(t, c.relay, agw.Access, "", agw.NAPTRelatch)

	requests := pcrf.mediaRequests()
	if len(requests) != before+1 {
		t.Fatalf("the PCRF got %d service information for the re-INVITE, want one for the answer of the ACK", len(requests)-before)
	}
	r := requests[len(requests)-1]
	if r.Session != "session-1" || r.SDP.UEOffered || r.UE != c.ue.LocalAddr().Addr() {
		t.Errorf("request after the ACK = %+v; want session-1 for the UE's address with the offer it received", r)
	}
	if got := audio(t, r.SDP.Offer); got != relayAccess {
		t.Errorf("the offer the PCRF authorises names %v, want the access termination %v", got, relayAccess)
	}
	if got := audio(t, r.SDP.Answer); got != ueMoved {
		t.Errorf("the answer the PCRF authorises names %v, want the UE's new address %v", got, ueMoved)
	}
}

// TestACKWithTheAnswerSentAgainReachesThePCRFOnce: the far end sends the
// 2xx of a re-INVITE without an offer again until its ACK arrives, so
// the ACK with the answer comes again too. The answer goes through the
// relay each time, which moves nothing and so asks for no latching
// again, and reaches the PCRF once (TS 29.214 A.1).
func TestACKWithTheAnswerSentAgainReachesThePCRFOnce(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	ct, st := c.reinviteWithoutOffer(t, "2")
	c.offerIn2xx(t, ct, st, "3", netip.MustParseAddrPort("192.0.2.99:6008"))

	ueMoved := netip.MustParseAddrPort("192.0.2.10:4006")
	c.ackWithAnswer("2", "4", ueMoved)
	nextRequest(t, "the far end", c.farGot)
	authorised := len(pcrf.mediaRequests())

	c.ackWithAnswer("2", "4", ueMoved)
	again := nextRequest(t, "the far end", c.farGot)
	if got := audio(t, again.Body); got != relayCore {
		t.Errorf("the answer in the ACK sent again names %v at the far end, want the core termination %v", got, relayCore)
	}
	if n := len(pcrf.mediaRequests()); n != authorised {
		t.Errorf("the PCRF got %d service information for the ACK sent again, want none", n-authorised)
	}
	wantLatchings(t, c.relay, agw.Access, "", agw.NAPTRelatch, "")
}

// TestOfferInThe2xxSentAgainReachesThePCRFOnce: the far end sends the
// 2xx of a re-INVITE without an offer again (RFC 3261 13.3.1.4) after
// the ACK with the answer has passed, so the UE sends that ACK again
// (13.2.2.4). The 2xx carries the offer that the PCRF has the answer
// of already, and the ACK sent again reaches the PCRF no more (TS
// 29.214 A.1).
func TestOfferInThe2xxSentAgainReachesThePCRFOnce(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	ct, st := c.reinviteWithoutOffer(t, "2")
	ok := sip.NewResponse(st.Request, 200, "")
	ok.Add("Contact", "<"+c.farContact+">")
	ok.Add("Content-Type", "application/sdp")
	ok.Body = sdp.Offer("3", netip.MustParseAddrPort("192.0.2.99:6008")).Bytes()
	st.Respond(ok)
	first := final(t, ct.Responses(), 3*time.Second)

	ueMoved := netip.MustParseAddrPort("192.0.2.10:4006")
	c.ackWithAnswer("2", "4", ueMoved)
	nextRequest(t, "the far end", c.farGot)
	authorised := len(pcrf.mediaRequests())

	st.Respond(ok)
	again := final(t, ct.Responses(), 3*time.Second)
	if string(again.Body) != string(first.Body) {
		t.Errorf("the 2xx sent again carries\n%s\nwant the SDP of the first 2xx\n%s", again.Body, first.Body)
	}
	c.ackWithAnswer("2", "4", ueMoved)
	nextRequest(t, "the far end", c.farGot)
	if n := len(pcrf.mediaRequests()); n != authorised {
		t.Errorf("the PCRF got %d service information for the 2xx and the ACK sent again, want none", n-authorised)
	}
}

// TestACKOfAnotherRequestLeavesTheOfferOfThe2xxWaiting: the ACK of the
// INVITE comes again, as when the far end sent its 200 again, after the
// 2xx of a re-INVITE without an offer. It carries no answer and names
// the CSeq of the INVITE, so the offer of that 2xx goes on waiting for
// its own ACK (RFC 3261 13.2.2.4). So does it for an ACK with SDP from
// the far end that names the CSeq number of the re-INVITE: the far end
// numbers its own requests (12.2.1.1), so that ACK is not of the
// re-INVITE of the UE.
func TestACKOfAnotherRequestLeavesTheOfferOfThe2xxWaiting(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	before := len(pcrf.mediaRequests())
	ct, st := c.reinviteWithoutOffer(t, "2")
	c.offerIn2xx(t, ct, st, "3", netip.MustParseAddrPort("192.0.2.99:6008"))

	c.ack("1")
	if m := nextRequest(t, "the far end", c.farGot); m.Method != sip.ACK {
		t.Fatalf("the far end got %s, want the ACK of the INVITE sent again", m.Method)
	}
	stray := c.fromFarEnd(sip.ACK, "2")
	stray.Add("Content-Type", "application/sdp")
	strayMedia := netip.MustParseAddrPort("192.0.2.99:6010")
	stray.Body = sdp.Offer("5", strayMedia).Bytes()
	c.p.OnACK(stray)
	if got := c.relay.remote("1", agw.Core); got == strayMedia {
		t.Errorf("the core termination sends to %v of the ACK of the far end, want it left as the offer of the 2xx said", got)
	}

	ueMoved := netip.MustParseAddrPort("192.0.2.10:4006")
	c.ackWithAnswer("2", "4", ueMoved)
	ack := nextRequest(t, "the far end", c.farGot)
	if got := audio(t, ack.Body); got != relayCore {
		t.Errorf("the answer in the ACK names %v at the far end, want the core termination %v", got, relayCore)
	}
	if got := c.relay.remote("1", agw.Access); got != ueMoved {
		t.Errorf("the access termination sends to %v, want the address of the answer %v", got, ueMoved)
	}
	requests := pcrf.mediaRequests()
	if len(requests) != before+1 {
		t.Fatalf("the PCRF got %d service information for the re-INVITE, want one for the answer of the ACK", len(requests)-before)
	}
	if got := audio(t, requests[len(requests)-1].SDP.Answer); got != ueMoved {
		t.Errorf("the answer the PCRF authorises names %v, want the UE's new address %v", got, ueMoved)
	}
}

// TestRefusedOfferInThe2xxReleasesTheDialog: the relay does not take the
// offer that the 2xx of a re-INVITE without one carries, so the P-CSCF
// has no SDP with the relay's address to pass on (TS 24.229 6.7.2.1).
// The 2xx is the final response of the request and goes on as it came,
// and the P-CSCF releases the dialog (TS 24.229 5.2.8.1.2) once the ACK
// of that 2xx has passed, so that no BYE overtakes it (RFC 3261 15). The
// answer of that ACK reaches neither the relay nor the PCRF.
func TestRefusedOfferInThe2xxReleasesTheDialog(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	authorised := len(pcrf.mediaRequests())

	ct, st := c.reinviteWithoutOffer(t, "2")
	c.relay.refuseModify(agw.Core)
	c.offerIn2xx(t, ct, st, "3", netip.MustParseAddrPort("192.0.2.99:6008"))
	noRequest(t, "the far end before the ACK", c.farGot)

	c.ackWithAnswer("2", "4", netip.MustParseAddrPort("192.0.2.10:4006"))
	wantACKAndBYE(t, c.farGot)
	if m := nextRequest(t, "the UE", c.ueGot); m.Method != sip.BYE {
		t.Errorf("the UE got %s, want the BYE of the release", m.Method)
	}
	if n := len(pcrf.mediaRequests()); n != authorised {
		t.Errorf("the PCRF got %d service information after the refused offer, want none", n-authorised)
	}
}

// TestRefusedOfferInThe2xxAfterAPreviewReleasesTheDialog: the far end
// shows its offer in a 183 that is not reliable, which the relay takes,
// and then the relay does not take the offer of the 2xx. Only the 2xx
// carries the offer (RFC 3261 13.2.1), so the P-CSCF has no offer with
// the relay's address to pass on, and releases the dialog as for any
// offer of a 2xx that the relay did not take (TS 24.229 5.2.8.1).
func TestRefusedOfferInThe2xxAfterAPreviewReleasesTheDialog(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	authorised := len(pcrf.mediaRequests())

	ct, st := c.reinviteWithoutOffer(t, "2")
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	c.offerIn183(t, ct, st, "3", farMoved)

	c.relay.refuseModify(agw.Core)
	c.offerIn2xx(t, ct, st, "3", farMoved)
	noRequest(t, "the far end before the ACK", c.farGot)

	c.ackWithAnswer("2", "4", netip.MustParseAddrPort("192.0.2.10:4006"))
	wantACKAndBYE(t, c.farGot)
	if m := nextRequest(t, "the UE", c.ueGot); m.Method != sip.BYE {
		t.Errorf("the UE got %s, want the BYE of the release", m.Method)
	}
	if n := len(pcrf.mediaRequests()); n != authorised {
		t.Errorf("the PCRF got %d service information after the refused offer, want none", n-authorised)
	}
}

// TestRefusedOfferOfA183ToAReINVITEWithoutAnOfferThatFailsIsReleasedAtOnce:
// the far end answers a re-INVITE without an offer first with a 183
// whose offer the relay does not take, and the re-INVITE then ends
// without a 2xx. The release would wait for the ACK of a 2xx (RFC 3261
// 15), but a final response other than 2xx gets its ACK hop by hop (RFC
// 3261 17.1.1.2, 17.2.1), and none passes the P-CSCF; nor does one when
// no final response comes. So the BYEs go out, and the relay context and
// the policy session go, once the re-INVITE has ended, not after the
// wait for the ACK. The 183 may be reliable or not (RFC 3262 5, RFC 3261
// 13.2.1), and the re-INVITE may end with a failure of the far end or
// after the UE cancelled it (RFC 3261 9.1), with the 487 of the far end
// or, when that never comes, the 504 of the P-CSCF.
func TestRefusedOfferOfA183ToAReINVITEWithoutAnOfferThatFailsIsReleasedAtOnce(t *testing.T) {
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	unreliable := func(c *rawINVITE, ct *sip.ClientTransaction, st *sip.ServerTransaction) {
		c.offerIn183(t, ct, st, "3", farMoved)
	}
	reliable := func(c *rawINVITE, ct *sip.ClientTransaction, st *sip.ServerTransaction) {
		c.offerInReliable183(t, ct, st, "1", "3", farMoved)
	}
	busy := func(ct *sip.ClientTransaction, st *sip.ServerTransaction) {
		st.Respond(sip.NewResponse(st.Request, 486, ""))
	}
	cancelled := func(answer bool) func(*sip.ClientTransaction, *sip.ServerTransaction) {
		return func(ct *sip.ClientTransaction, st *sip.ServerTransaction) {
			if err := ct.Cancel(); err != nil {
				t.Fatal(err)
			}
			select {
			case <-st.Cancelled():
			case <-time.After(3 * time.Second):
				t.Fatal("the far end got no CANCEL")
			}
			if answer {
				st.Respond(sip.NewResponse(st.Request, 487, ""))
			}
		}
	}
	for _, tc := range []struct {
		name string
		// timers are those of the P-CSCF. With fast ones, it gives up a
		// cancelled re-INVITE whose final response never comes after 64*T1
		// (RFC 3261 9.1), rather than after 32 s.
		timers sip.Timers
		offer  func(*rawINVITE, *sip.ClientTransaction, *sip.ServerTransaction)
		end    func(*sip.ClientTransaction, *sip.ServerTransaction)
		want   int
	}{
		{"183 that is not reliable, then 486", sip.DefaultTimers(), unreliable, busy, 486},
		{"reliable 183, then 486", sip.DefaultTimers(), reliable, busy, 486},
		{"cancelled, then 487", sip.DefaultTimers(), unreliable, cancelled(true), 487},
		{"cancelled, then no final response", fast, unreliable, cancelled(false), 504},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pcrf := &fakePolicy{}
			c := newRawINVITEWithTimers(t, pcrf, tc.timers)
			c.p.ackWait = time.Minute
			c.upCall(t)

			ct, st := c.reinviteWithoutOffer(t, "2")
			c.relay.refuseModify(agw.Core)
			tc.offer(c, ct, st)
			tc.end(ct, st)
			if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != tc.want {
				t.Fatalf("the re-INVITE got %d, want %d", r.StatusCode, tc.want)
			}
			if m := nextRequest(t, "the far end", c.farGot); m.Method != sip.BYE {
				t.Errorf("the far end got %s, want the BYE of the release", m.Method)
			}
			if m := nextRequest(t, "the UE", c.ueGot); m.Method != sip.BYE {
				t.Errorf("the UE got %s, want the BYE of the release", m.Method)
			}
			c.relay.waitHeld(t, 0, time.Second)
			pcrf.waitReleased(t, "session-1")
		})
	}
}

// TestRefusedOfferOfA183ToAReINVITEWithoutAnOfferThatSucceedsIsReleasedAfterTheACK:
// as above, but the re-INVITE then gets its 2xx, which the relay does
// not see, as the release is under way. That 2xx gets its ACK end to end
// (RFC 3261 13.2.2.4), and the BYE of the far end must not overtake it
// (RFC 3261 15), so the release waits for the ACK to pass the P-CSCF,
// even once the client transaction of the P-CSCF has stopped waiting for
// more 2xx responses (Timer M, RFC 6026 7.2).
func TestRefusedOfferOfA183ToAReINVITEWithoutAnOfferThatSucceedsIsReleasedAfterTheACK(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWithTimers(t, pcrf, fast)
	c.p.ackWait = time.Minute
	c.upCall(t)

	ct, st := c.reinviteWithoutOffer(t, "2")
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	c.relay.refuseModify(agw.Core)
	c.offerIn183(t, ct, st, "3", farMoved)
	c.offerIn2xx(t, ct, st, "3", farMoved)
	select {
	case m := <-c.farGot:
		t.Errorf("the far end got a %s before the ACK", m.Method)
	case m := <-c.ueGot:
		t.Errorf("the UE got a %s before the ACK", m.Method)
	case <-time.After(64*fast.T1 + watch):
	}
	c.relay.waitHeld(t, 1, 0)

	c.ackWithAnswer("2", "4", netip.MustParseAddrPort("192.0.2.10:4006"))
	wantACKAndBYE(t, c.farGot)
	if m := nextRequest(t, "the UE", c.ueGot); m.Method != sip.BYE {
		t.Errorf("the UE got %s, want the BYE of the release", m.Method)
	}
	c.relay.waitHeld(t, 0, time.Second)
	pcrf.waitReleased(t, "session-1")
}

// TestFailedReINVITEWithoutAnOfferAfterAPreviewGoesBack: the far end
// shows its offer in a 183 that is not reliable, which moves the core
// termination, and then turns the re-INVITE down with 488. The 183
// carried no offer (RFC 3261 13.2.1), so the session is as it was
// before the re-INVITE (14.1), and the core termination sends where the
// INVITE and its answer said again. The call goes on.
func TestFailedReINVITEWithoutAnOfferAfterAPreviewGoesBack(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	core := c.relay.remote("1", agw.Core)
	authorised := len(pcrf.mediaRequests())

	ct, st := c.reinviteWithoutOffer(t, "2")
	preview := netip.MustParseAddrPort("192.0.2.99:6008")
	c.offerIn183(t, ct, st, "3", preview)
	if got := c.relay.remote("1", agw.Core); got != preview {
		t.Fatalf("the core termination sends to %v for the 183, want %v", got, preview)
	}
	st.Respond(sip.NewResponse(st.Request, 488, ""))
	if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 488 {
		t.Fatalf("the re-INVITE got %d, want the 488 of the far end", r.StatusCode)
	}
	if got := c.relay.remote("1", agw.Core); got != core {
		t.Errorf("the core termination sends to %v after the 488, want %v of the INVITE's answer again", got, core)
	}
	noRequest(t, "the far end", c.farGot)
	noRequest(t, "the UE", c.ueGot)
	if n := len(pcrf.mediaRequests()); n != authorised {
		t.Errorf("the PCRF got %d service information for the failed re-INVITE, want none", n-authorised)
	}
}

// TestFailedReINVITEWithoutAnOfferAfterAPreviewAndAReliableOfferGoesBack:
// the far end shows an offer in a 183 that is not reliable, which moves
// the core termination, then carries its offer in a reliable 183, with
// preconditions or without, which the UE answers in its PRACK (RFC 3262
// 5), and then turns the re-INVITE down with 488. That offer and answer
// are done, and the PCRF has their media (TS 29.214 A.1), yet the error
// leaves the session as it was before the re-INVITE (RFC 3261 14.1, RFC
// 6141 3.1, RFC 6337 3.4). So both terminations go back where the
// INVITE and its answer said, the Dialog keeps those addresses, and the
// PCRF gets the media of the INVITE again (TS 29.214 4.4.2).
func TestFailedReINVITEWithoutAnOfferAfterAPreviewAndAReliableOfferGoesBack(t *testing.T) {
	for _, preconditions := range []bool{false, true} {
		t.Run(fmt.Sprintf("preconditions=%t", preconditions), func(t *testing.T) {
			pcrf := &fakePolicy{}
			c := newRawINVITEWith(t, pcrf)
			c.upCall(t)

			ct, st := c.reinviteWithoutOffer(t, "2")
			c.offerIn183(t, ct, st, "3", netip.MustParseAddrPort("192.0.2.98:6006"))

			farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
			ueMoved := netip.MustParseAddrPort("192.0.2.10:4006")
			offer, answer := sdp.Offer("4", farMoved).Bytes(), sdp.Offer("5", ueMoved).Bytes()
			if preconditions {
				offer = withQoS(t, sdp.Offer("4", farMoved), precondition.Terminating, nil)
				answer = withQoS(t, sdp.Offer("5", ueMoved), precondition.Originating, offer)
			}
			progress := sip.NewResponse(st.Request, 183, "")
			progress.Add("Contact", "<"+c.farContact+">")
			progress.Add("Require", sip.Option100rel)
			progress.Add("RSeq", "1")
			progress.Add("Content-Type", "application/sdp")
			progress.Body = offer
			st.Respond(progress)
			if r := next(t, ct.Responses()); r.StatusCode != 183 {
				t.Fatalf("the UE got %d, want the reliable 183 with the offer", r.StatusCode)
			}
			authorised := len(pcrf.mediaRequests())
			prack := c.inDialog(sip.PRACK, "3")
			prack.Add("RAck", "1 2 INVITE")
			prack.Add("Content-Type", "application/sdp")
			prack.Body = answer
			pct, err := c.ue.SendRequest(prack, sip.Destination{Transport: sip.UDP, Addr: c.pcscf.LocalAddr()})
			if err != nil {
				t.Fatal(err)
			}
			if got := final(t, pct.Responses(), 3*time.Second); got.StatusCode != 200 {
				t.Fatalf("the PRACK got %d, want the 200 of the far end", got.StatusCode)
			}
			if m := nextRequest(t, "the far end", c.farGot); m.Method != sip.PRACK {
				t.Fatalf("the far end got %s, want the PRACK with the answer", m.Method)
			}
			if a, c := c.relay.remote("1", agw.Access), c.relay.remote("1", agw.Core); a != ueMoved || c != farMoved {
				t.Fatalf("the relay sends to the UE at %v and to the far end at %v after the PRACK, want %v and %v", a, c, ueMoved, farMoved)
			}
			if n := len(pcrf.mediaRequests()) - authorised; n != 1 {
				t.Fatalf("the PCRF got %d service information for the PRACK, want one: its answer", n)
			}
			authorised++

			st.Respond(sip.NewResponse(st.Request, 488, ""))
			if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 488 {
				t.Fatalf("the re-INVITE got %d, want the 488 of the far end", r.StatusCode)
			}
			if got := c.relay.remote("1", agw.Core); got != coreMedia {
				t.Errorf("the core termination sends to %v after the 488, want %v of the answer to the INVITE again", got, coreMedia)
			}
			if got := c.relay.remote("1", agw.Access); got != ueMedia {
				t.Errorf("the access termination sends to %v after the 488, want %v of the INVITE again", got, ueMedia)
			}
			d := c.dialog(t)
			if d.Relay == nil || d.Relay.AccessRemote != ueMedia || d.Relay.CoreRemote != coreMedia {
				t.Errorf("the Dialog keeps %+v as the last offer and answer after the 488, want %v and %v of the INVITE", d.Relay, ueMedia, coreMedia)
			}
			if n := len(pcrf.mediaRequests()) - authorised; n != 1 {
				t.Errorf("the PCRF got %d service information for the 488, want one: the media before the re-INVITE", n)
			}
			wantAuthorised(t, pcrf, "after the 488", ueMedia)
			if d.Authorized == nil || audio(t, d.Authorized.SDP.Offer) != ueMedia {
				t.Errorf("the Dialog keeps %+v as the media that the PCRF has, want those of the INVITE", d.Authorized)
			}
			noRequest(t, "the far end", c.farGot)
			noRequest(t, "the UE", c.ueGot)
		})
	}
}

// TestFailedReINVITEWithoutAnOfferEndsTheCallWhenTheRelayDoesNotGoBack:
// as above, but the relay does not take the core termination back
// after the 488. It keeps sending where the far end no longer takes the
// media, so the P-CSCF releases the dialog (TS 24.229 5.2.8.1.2): the
// 488 goes on, and each party then gets a BYE.
func TestFailedReINVITEWithoutAnOfferEndsTheCallWhenTheRelayDoesNotGoBack(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	core := c.relay.remote("1", agw.Core)

	ct, st := c.reinviteWithoutOffer(t, "2")
	c.offerIn183(t, ct, st, "3", netip.MustParseAddrPort("192.0.2.99:6008"))
	c.relay.refuseRemote(core)
	st.Respond(sip.NewResponse(st.Request, 488, ""))
	if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 488 {
		t.Fatalf("the re-INVITE got %d, want the 488 of the far end", r.StatusCode)
	}
	if m := nextRequest(t, "the far end", c.farGot); m.Method != sip.BYE {
		t.Errorf("the far end got %s, want the BYE of the release", m.Method)
	}
	if m := nextRequest(t, "the UE", c.ueGot); m.Method != sip.BYE {
		t.Errorf("the UE got %s, want the BYE of the release", m.Method)
	}
}

// TestRefusedAnswerInTheACKReleasesTheDialog: the relay takes the offer
// of the 2xx but not the answer of the ACK. The P-CSCF has no answer
// with the relay's address to pass on (TS 24.229 6.7.2.1), and an ACK
// takes no response, so the ACK goes no further and the
// P-CSCF releases the dialog (TS 24.229 5.2.8.1.2).
func TestRefusedAnswerInTheACKReleasesTheDialog(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	authorised := len(pcrf.mediaRequests())

	ct, st := c.reinviteWithoutOffer(t, "2")
	c.offerIn2xx(t, ct, st, "3", netip.MustParseAddrPort("192.0.2.99:6008"))
	c.relay.refuseModify(agw.Access)
	c.ackWithAnswer("2", "4", netip.MustParseAddrPort("192.0.2.10:4006"))

	if m := nextRequest(t, "the far end", c.farGot); m.Method != sip.BYE {
		t.Fatalf("the far end got %s, want the BYE of the release and no ACK", m.Method)
	}
	if m := nextRequest(t, "the UE", c.ueGot); m.Method != sip.BYE {
		t.Errorf("the UE got %s, want the BYE of the release", m.Method)
	}
	if n := len(pcrf.mediaRequests()); n != authorised {
		t.Errorf("the PCRF got %d service information for the answer that the relay did not take, want none", n-authorised)
	}
}

// offerIn2xxOfTheUE has the UE of the call in answer a re-INVITE
// without an offer with its own offer at media (RFC 3261 14.1), and
// returns the channel that waitACK reads: the ACK with the answer, or
// what kept the UE from answering.
func offerIn2xxOfTheUE(in *sip.IncomingCall, media netip.AddrPort) <-chan error {
	acked := make(chan error, 1)
	in.Handle(func(r *sip.InDialogRequest) {
		if len(r.Request.Body) != 0 {
			acked <- fmt.Errorf("the UE got a re-INVITE with %d bytes of body, want one without an offer", len(r.Request.Body))
			return
		}
		_, err := r.Accept(sdpBody(sdp.Offer("3", media)))
		acked <- err
	})
	return acked
}

// fromFarEnd is a request of the far end of c within the dialog of its
// INVITE, with the method and the CSeq number cseq.
func (c *rawINVITE) fromFarEnd(method sip.Method, cseq string) *sip.Message {
	m := &sip.Message{Method: method, RequestURI: c.ueContact}
	m.Add("Route", "<sip:pcscf."+domain+":5060;lr>")
	m.Add("Max-Forwards", "70")
	m.Add("From", c.st.Request.Get("To")+";tag=callee")
	m.Add("To", c.st.Request.Get("From"))
	m.Add("Call-ID", c.st.Request.Get("Call-ID"))
	m.Add("CSeq", cseq+" "+string(method))
	return m
}

// TestOfferOfTheNextUPDATEThatFailsGoesBackToTheOfferOfThe2xx: the offer
// of the 2xx and the answer of the ACK are the last offer and answer
// that are done, so when the next offer gets a final response other than
// 2xx, the termination that the offer moved goes back where they said
// (RFC 3261 14.1, RFC 3311 5.3).
func TestOfferOfTheNextUPDATEThatFailsGoesBackToTheOfferOfThe2xx(t *testing.T) {
	c := newRawINVITE(t)
	c.upCall(t)
	ct, st := c.reinviteWithoutOffer(t, "2")
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	c.offerIn2xx(t, ct, st, "3", farMoved)
	c.ackWithAnswer("2", "4", netip.MustParseAddrPort("192.0.2.10:4006"))
	nextRequest(t, "the far end", c.farGot)

	// The far end offers again in an UPDATE, and the UE turns it down.
	c.ueAnswers.Store(488)
	update := c.fromFarEnd(sip.UPDATE, "1")
	update.Add("Content-Type", "application/sdp")
	update.Body = sdp.Offer("5", netip.MustParseAddrPort("192.0.2.99:6010")).Bytes()
	if r := c.through(t, c.far, update); r.StatusCode != 488 {
		t.Fatalf("the UPDATE got %d, want the 488 of the UE", r.StatusCode)
	}
	if got := c.relay.remote("1", agw.Core); got != farMoved {
		t.Errorf("the core termination sends to %v after the 488, want %v of the offer of the 2xx", got, farMoved)
	}
}

// TestOfferInThe2xxOfTheUEIsRelayedAndAuthorised: the far end asks the
// UE for an offer with a re-INVITE without one, so the UE offers in its
// 2xx and the far end answers in the ACK (RFC 3261 14.1). The offer of
// the UE moves the access termination, which is asked to latch onto the
// new source of the UE's media, and the PCRF gets the UE's offer with
// the answer that the UE receives (TS 29.214 A.1).
func TestOfferInThe2xxOfTheUEIsRelayedAndAuthorised(t *testing.T) {
	h, pcrf, relay := newPolicyHarness(t)
	out, in := h.callUE()
	acked := accept(in, answerTo(t, in.Request, ueMedia))
	answered(t, out, 200)
	waitACK(t, acked)

	ueMoved := netip.MustParseAddrPort("192.0.2.10:4006")
	offered := offerIn2xxOfTheUE(in, ueMoved)
	resp, err := out.ReInvite(sip.Body{})
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("the re-INVITE without an offer got %v, %v; want 200 with the offer of the UE", resp, err)
	}
	if got := audio(t, resp.Body); got != relayCore {
		t.Errorf("the offer in the 2xx names %v at the far end, want the core termination %v", got, relayCore)
	}
	if got := relay.remote("1", agw.Access); got != ueMoved {
		t.Errorf("the access termination sends to %v, want the UE's new address %v", got, ueMoved)
	}
	wantLatchings(t, relay, agw.Access, "", agw.NAPTRelatch)

	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	if err := out.Ack(sdpBody(sdp.Offer("4", farMoved))); err != nil {
		t.Fatal(err)
	}
	waitACK(t, offered)
	ack := h.ueGot.wait(t, "the ACK with the answer at the UE", func(m *sip.Message) bool {
		return m.Method == sip.ACK && len(m.Body) > 0
	})
	if got := audio(t, ack.Body); got != relayAccess {
		t.Errorf("the answer in the ACK names %v at the UE, want the access termination %v", got, relayAccess)
	}
	if got := relay.remote("1", agw.Core); got != farMoved {
		t.Errorf("the core termination sends to %v, want the address of the answer %v", got, farMoved)
	}

	requests := waitForAuthorisations(t, pcrf, 2)
	r := requests[len(requests)-1]
	if r.Session != "session-1" || !r.SDP.UEOffered {
		t.Errorf("request after the ACK = %+v; want session-1 with the offer of the UE", r)
	}
	if got := audio(t, r.SDP.Offer); got != ueMoved {
		t.Errorf("the offer the PCRF authorises names %v, want the UE's new address %v", got, ueMoved)
	}
	if got := audio(t, r.SDP.Answer); got != relayAccess {
		t.Errorf("the answer the PCRF authorises names %v, want the access termination %v", got, relayAccess)
	}
}

// TestAnswerInTheACKWithoutAMediaRelayIsAuthorised: a P-CSCF that has no
// media relay sends the PCRF the service information of the offer in the
// 2xx and the answer in the ACK all the same (TS 29.214 A.1).
func TestAnswerInTheACKWithoutAMediaRelayIsAuthorised(t *testing.T) {
	pcrf := &fakePolicy{}
	h := newCallHarness(t, harnessConfig{
		association: func(a *Association) { a.SignallingSession = "signalling" },
		configure:   func(p *PCSCF) { p.SetPolicyControl(pcrf) },
	})
	out, in := h.callUE()
	acked := accept(in, answerTo(t, in.Request, ueMedia))
	answered(t, out, 200)
	waitACK(t, acked)

	ueMoved := netip.MustParseAddrPort("192.0.2.10:4006")
	offered := offerIn2xxOfTheUE(in, ueMoved)
	resp, err := out.ReInvite(sip.Body{})
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("the re-INVITE without an offer got %v, %v; want 200 with the offer of the UE", resp, err)
	}
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	if err := out.Ack(sdpBody(sdp.Offer("4", farMoved))); err != nil {
		t.Fatal(err)
	}
	waitACK(t, offered)

	requests := waitForAuthorisations(t, pcrf, 2)
	r := requests[len(requests)-1]
	if got := audio(t, r.SDP.Offer); got != ueMoved {
		t.Errorf("the offer the PCRF authorises names %v, want the UE's own address %v", got, ueMoved)
	}
	if got := audio(t, r.SDP.Answer); got != farMoved {
		t.Errorf("the answer the PCRF authorises names %v, want the address of the far end %v", got, farMoved)
	}
}

// waitForAuthorisations waits until the PCRF has taken want requests to
// authorise media. The one of the answer in an ACK comes once the P-CSCF
// has taken that ACK, which is after the UA that sent it has returned.
func waitForAuthorisations(t *testing.T, pcrf *fakePolicy, want int) []policy.MediaRequest {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		requests := pcrf.mediaRequests()
		if len(requests) >= want {
			return requests
		}
		if time.Now().After(deadline) {
			t.Fatalf("the PCRF got %d service information, want %d", len(requests), want)
		}
	}
}

// offerInReliable183 has the far end of c answer the re-INVITE of st
// with its offer at media in a reliable 183 with the RSeq rseq (RFC 3262
// 5), and returns the 183 as the UE got it.
func (c *rawINVITE) offerInReliable183(t *testing.T, ct *sip.ClientTransaction, st *sip.ServerTransaction, rseq, session string, media netip.AddrPort) *sip.Message {
	t.Helper()
	progress := sip.NewResponse(st.Request, 183, "")
	progress.Add("Contact", "<"+c.farContact+">")
	progress.Add("Require", sip.Option100rel)
	progress.Add("RSeq", rseq)
	progress.Add("Content-Type", "application/sdp")
	progress.Body = sdp.Offer(session, media).Bytes()
	st.Respond(progress)
	r := next(t, ct.Responses())
	for r.StatusCode == 100 {
		r = next(t, ct.Responses())
	}
	if r.StatusCode != 183 {
		t.Fatalf("the UE got %d, want the reliable 183 with the offer", r.StatusCode)
	}
	return r
}

// prackWithAnswer has the UE of c acknowledge the reliable response
// that rack names with a PRACK of the CSeq number cseq, carrying the
// UE's answer at media (RFC 3262 5), and returns the final response to
// the PRACK.
func (c *rawINVITE) prackWithAnswer(t *testing.T, cseq, rack, session string, media netip.AddrPort) *sip.Message {
	t.Helper()
	prack := c.inDialog(sip.PRACK, cseq)
	prack.Add("RAck", rack)
	prack.Add("Content-Type", "application/sdp")
	prack.Body = sdp.Offer(session, media).Bytes()
	ct, err := c.ue.SendRequest(prack, sip.Destination{Transport: sip.UDP, Addr: c.pcscf.LocalAddr()})
	if err != nil {
		t.Fatal(err)
	}
	return final(t, ct.Responses(), 3*time.Second)
}

// dialog is the Dialog of the call of c as the Store keeps it.
func (c *rawINVITE) dialog(t *testing.T) Dialog {
	t.Helper()
	key := DialogKey{CallID: c.st.Request.Get("Call-ID"), UETag: tagOf(c.st.Request.Get("From"))}
	d, ok, err := c.store.UpdateDialog(context.Background(), key, func(*Dialog) {})
	if err != nil || !ok {
		t.Fatalf("the Store has no dialog of the call: %v", err)
	}
	return d
}

// TestOfferInAReliable183AndTheAnswerInThePRACKAreRelayedAndAuthorised:
// the far end answers a re-INVITE without an offer with its offer in a
// reliable 183, so the PRACK carries the answer (RFC 3262 5). Both go
// through the relay context of the dialog (TS 24.229 6.7.2.1), the
// Dialog keeps where the relay now sends to each party, and the PCRF
// gets the service information of the media they agree on with the
// answer (TS 29.214 A.1). The 2xx that then repeats the offer leaves the
// ACK without an answer, which changes nothing, and the PCRF gets that
// offer and answer no more.
func TestOfferInAReliable183AndTheAnswerInThePRACKAreRelayedAndAuthorised(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	before := len(pcrf.mediaRequests())

	ct, st := c.reinviteWithoutOffer(t, "2")
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	r := c.offerInReliable183(t, ct, st, "1", "3", farMoved)
	if got := audio(t, r.Body); got != relayAccess {
		t.Errorf("the offer in the reliable 183 names %v at the UE, want the access termination %v", got, relayAccess)
	}
	if got := c.relay.remote("1", agw.Core); got != farMoved {
		t.Errorf("the core termination sends to %v, want the address of the offer %v", got, farMoved)
	}
	if n := len(pcrf.mediaRequests()); n != before {
		t.Errorf("the PCRF got %d service information for the offer of the 183, want none before the answer", n-before)
	}

	// The answer in the PRACK moves the UE's media, so the access
	// termination is asked to latch onto the new source of it.
	ueMoved := netip.MustParseAddrPort("192.0.2.10:4006")
	if got := c.prackWithAnswer(t, "3", "1 2 INVITE", "4", ueMoved); got.StatusCode != 200 {
		t.Fatalf("the PRACK got %d, want the 200 of the far end", got.StatusCode)
	}
	prack := nextRequest(t, "the far end", c.farGot)
	if prack.Method != sip.PRACK {
		t.Fatalf("the far end got %s, want the PRACK with the answer", prack.Method)
	}
	if got := audio(t, prack.Body); got != relayCore {
		t.Errorf("the answer in the PRACK names %v at the far end, want the core termination %v", got, relayCore)
	}
	if got := c.relay.remote("1", agw.Access); got != ueMoved {
		t.Errorf("the access termination sends to %v, want the address of the answer %v", got, ueMoved)
	}
	wantLatchings(t, c.relay, agw.Access, "", agw.NAPTRelatch)
	if rc := c.dialog(t).Relay; rc == nil || rc.CoreRemote != farMoved || rc.AccessRemote != ueMoved {
		t.Errorf("the Dialog keeps the relay context %+v, want the far end at %v and the UE at %v", rc, farMoved, ueMoved)
	}

	requests := pcrf.mediaRequests()
	if len(requests) != before+1 {
		t.Fatalf("the PCRF got %d service information for the re-INVITE, want one for the answer of the PRACK", len(requests)-before)
	}
	a := requests[len(requests)-1]
	if a.Session != "session-1" || a.SDP.UEOffered || a.UE != c.ue.LocalAddr().Addr() {
		t.Errorf("request after the PRACK = %+v; want session-1 for the UE's address with the offer it received", a)
	}
	if got := audio(t, a.SDP.Offer); got != relayAccess {
		t.Errorf("the offer the PCRF authorises names %v, want the access termination %v", got, relayAccess)
	}
	if got := audio(t, a.SDP.Answer); got != ueMoved {
		t.Errorf("the answer the PCRF authorises names %v, want the UE's new address %v", got, ueMoved)
	}

	// The 2xx repeats the offer, and the ACK carries no answer.
	c.offerIn2xx(t, ct, st, "3", farMoved)
	c.ack("2")
	ack := nextRequest(t, "the far end", c.farGot)
	if ack.Method != sip.ACK || len(ack.Body) != 0 {
		t.Fatalf("the far end got %s with %d bytes of body, want an ACK without an answer", ack.Method, len(ack.Body))
	}
	if got := c.relay.remote("1", agw.Access); got != ueMoved {
		t.Errorf("the access termination sends to %v after the ACK, want the address of the answer %v", got, ueMoved)
	}
	noRequest(t, "the far end after the ACK", c.farGot)
	if n := len(pcrf.mediaRequests()); n != before+1 {
		t.Errorf("the PCRF got %d service information for the 2xx and the ACK, want none", n-before-1)
	}
	if d := c.dialog(t); d.PendingOffer != nil {
		t.Errorf("the Dialog keeps the offer %+v after the ACK, want none", d.PendingOffer)
	}
}

// TestPRACKWithTheAnswerSentAgainReachesThePCRFOnce: the UE may send a
// PRACK again for the reliable 183 that carried the offer, as when the
// far end sent that 183 again (RFC 3262 4). The answer goes through the
// relay again, which moves nothing and so asks for no latching again,
// and reaches the PCRF once (TS 29.214 A.1).
func TestPRACKWithTheAnswerSentAgainReachesThePCRFOnce(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	ct, st := c.reinviteWithoutOffer(t, "2")
	c.offerInReliable183(t, ct, st, "1", "3", netip.MustParseAddrPort("192.0.2.99:6008"))

	ueMoved := netip.MustParseAddrPort("192.0.2.10:4006")
	c.prackWithAnswer(t, "3", "1 2 INVITE", "4", ueMoved)
	nextRequest(t, "the far end", c.farGot)
	authorised := len(pcrf.mediaRequests())

	c.prackWithAnswer(t, "4", "1 2 INVITE", "4", ueMoved)
	again := nextRequest(t, "the far end", c.farGot)
	if got := audio(t, again.Body); got != relayCore {
		t.Errorf("the answer in the PRACK sent again names %v at the far end, want the core termination %v", got, relayCore)
	}
	if n := len(pcrf.mediaRequests()); n != authorised {
		t.Errorf("the PCRF got %d service information for the PRACK sent again, want none", n-authorised)
	}
	wantLatchings(t, c.relay, agw.Access, "", agw.NAPTRelatch, "")
}

// TestRefusedAnswerInThePRACKReleasesTheDialog: the relay takes the
// offer of the reliable 183 but not the answer of its PRACK. The P-CSCF
// has no answer with the relay's address to pass on (TS 24.229
// 6.7.2.1), so the PRACK goes no further: it gets 500 (RFC 3261 21.5.1),
// and the P-CSCF releases the dialog (TS 24.229 5.2.8.1.2). The PCRF
// gets nothing for that answer. The SDP of the PRACK is the answer of the
// offer of the 183 (RFC 3262 5), not an offer of its own.
func TestRefusedAnswerInThePRACKReleasesTheDialog(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	authorised := len(pcrf.mediaRequests())

	ct, st := c.reinviteWithoutOffer(t, "2")
	c.offerInReliable183(t, ct, st, "1", "3", netip.MustParseAddrPort("192.0.2.99:6008"))
	c.relay.refuseModify(agw.Access)
	if got := c.prackWithAnswer(t, "3", "1 2 INVITE", "4", netip.MustParseAddrPort("192.0.2.10:4006")); got.StatusCode != 500 {
		t.Errorf("the PRACK got %d, want the 500 of the P-CSCF", got.StatusCode)
	}
	// The PRACK was taken as the answer of the offer of the 183, which
	// the Dialog keeps, rather than as an offer of its own.
	if o := c.dialog(t).PendingOffer; o == nil || o.CSeq != 2 || o.ToUE || !o.Authorized {
		t.Errorf("the Dialog keeps the offer %+v, want the offer of the 183 to the re-INVITE 2, taken by its PRACK", o)
	}
	if m := nextRequest(t, "the far end", c.farGot); m.Method != sip.BYE {
		t.Fatalf("the far end got %s, want the BYE of the release and no PRACK", m.Method)
	}
	if m := nextRequest(t, "the UE", c.ueGot); m.Method != sip.BYE {
		t.Errorf("the UE got %s, want the BYE of the release", m.Method)
	}
	if n := len(pcrf.mediaRequests()); n != authorised {
		t.Errorf("the PCRF got %d service information for the answer that the relay did not take, want none", n-authorised)
	}
}

// TestPRACKOfARefusedOfferInAReliable183GoesOnAsItCame: the relay does
// not take the offer of a reliable 183 to a re-INVITE without one, so the
// 183 goes on as it came and the P-CSCF releases the dialog once the ACK
// of the 2xx has passed. The PRACK of that 183 carries the answer to the
// offer as the UE got it (RFC 3262 5); it is no offer of its own (RFC
// 6337 2.2). As the answer of the ACK after an offer of the 2xx that the
// relay did not take, it reaches neither the relay nor the PCRF, and the
// PRACK goes on to the far end as it came, which answers it (RFC 3262 3).
func TestPRACKOfARefusedOfferInAReliable183GoesOnAsItCame(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.p.ackWait = time.Minute
	c.upCall(t)
	authorised := len(pcrf.mediaRequests())
	access := c.relay.remote("1", agw.Access)

	ct, st := c.reinviteWithoutOffer(t, "2")
	c.relay.refuseModify(agw.Core)
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	if r := c.offerInReliable183(t, ct, st, "1", "3", farMoved); audio(t, r.Body) != farMoved {
		t.Fatalf("the offer of the 183 names %v at the UE, want %v of the far end as it came", audio(t, r.Body), farMoved)
	}

	ueMoved := netip.MustParseAddrPort("192.0.2.10:4006")
	answer := sdp.Offer("4", ueMoved).Bytes()
	if got := c.prackWithAnswer(t, "3", "1 2 INVITE", "4", ueMoved); got.StatusCode != 200 {
		t.Fatalf("the PRACK got %d, want the 200 of the far end", got.StatusCode)
	}
	prack := nextRequest(t, "the far end", c.farGot)
	if prack.Method != sip.PRACK {
		t.Fatalf("the far end got %s, want the PRACK", prack.Method)
	}
	if string(prack.Body) != string(answer) {
		t.Errorf("the far end got the PRACK with\n%s\nwant the answer of the UE as it came\n%s", prack.Body, answer)
	}
	if got := prack.Get("Content-Type"); got != "application/sdp" {
		t.Errorf("the PRACK has the Content-Type %q, want application/sdp", got)
	}
	if got := prack.Get("RAck"); got != "1 2 INVITE" {
		t.Errorf("the PRACK has the RAck %q, want that of the UE, 1 2 INVITE", got)
	}
	if got := c.relay.remote("1", agw.Access); got != access {
		t.Errorf("the access termination sends to %v after the PRACK, want %v as before the re-INVITE", got, access)
	}
	wantLatchings(t, c.relay, agw.Access, "")
	if n := len(pcrf.mediaRequests()); n != authorised {
		t.Errorf("the PCRF got %d service information for the answer to the refused offer, want none", n-authorised)
	}

	// The re-INVITE ends with its 2xx, and the release waits for its ACK.
	c.offerIn2xx(t, ct, st, "3", farMoved)
	noRequest(t, "the far end before the ACK", c.farGot)
	c.ack("2")
	wantACKAndBYE(t, c.farGot)
	if m := nextRequest(t, "the UE", c.ueGot); m.Method != sip.BYE {
		t.Errorf("the UE got %s, want the BYE of the release", m.Method)
	}
	if n := len(pcrf.mediaRequests()); n != authorised {
		t.Errorf("the PCRF got %d service information after the refused offer, want none", n-authorised)
	}
}

// ueTransaction is the next request that reaches the UE of c while
// c.ueByHand is set, for the test to answer.
func (c *rawINVITE) ueTransaction(t *testing.T, what string) *sip.ServerTransaction {
	t.Helper()
	select {
	case st := <-c.ueTransactions:
		return st
	case <-time.After(3 * time.Second):
		t.Fatalf("the UE got no %s", what)
		return nil
	}
}

// TestOfferOfTheUEInAReliable183AndTheAnswerInThePRACKAreRelayedAndAuthorised:
// the far end asks the UE for an offer with a re-INVITE without one, and
// the UE offers in a reliable 183, so the PRACK of the far end carries
// the answer (RFC 3262 5). The offer moves the access termination and
// the answer the core termination (TS 24.229 6.7.2.1), the Dialog keeps
// where the relay now sends to each party, and the PCRF gets the UE's
// offer with the answer that the UE receives once (TS 29.214 A.1), not
// again for the 2xx that repeats the offer and its ACK.
func TestOfferOfTheUEInAReliable183AndTheAnswerInThePRACKAreRelayedAndAuthorised(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	before := len(pcrf.mediaRequests())
	c.ueByHand.Store(true)

	reinvite := c.fromFarEnd(sip.INVITE, "1")
	reinvite.Add("Contact", "<"+c.farContact+">")
	ct, err := c.far.SendRequest(reinvite, sip.Destination{Transport: sip.UDP, Addr: c.pcscf.LocalAddr()})
	if err != nil {
		t.Fatal(err)
	}
	st := c.ueTransaction(t, "re-INVITE")
	if st.Request.Method != sip.INVITE || len(st.Request.Body) != 0 {
		t.Fatalf("the UE got %s with %d bytes of body, want a re-INVITE without an offer", st.Request.Method, len(st.Request.Body))
	}

	ueMoved := netip.MustParseAddrPort("192.0.2.10:4006")
	progress := sip.NewResponse(st.Request, 183, "")
	progress.Add("Contact", "<"+c.ueContact+">")
	progress.Add("Require", sip.Option100rel)
	progress.Add("RSeq", "1")
	progress.Add("Content-Type", "application/sdp")
	progress.Body = sdp.Offer("3", ueMoved).Bytes()
	st.Respond(progress)
	r := next(t, ct.Responses())
	for r.StatusCode == 100 {
		r = next(t, ct.Responses())
	}
	if r.StatusCode != 183 {
		t.Fatalf("the far end got %d, want the reliable 183 of the UE", r.StatusCode)
	}
	if got := audio(t, r.Body); got != relayCore {
		t.Errorf("the offer in the reliable 183 names %v at the far end, want the core termination %v", got, relayCore)
	}
	if got := c.relay.remote("1", agw.Access); got != ueMoved {
		t.Errorf("the access termination sends to %v, want the UE's new address %v", got, ueMoved)
	}
	wantLatchings(t, c.relay, agw.Access, "", agw.NAPTRelatch)
	if n := len(pcrf.mediaRequests()); n != before {
		t.Errorf("the PCRF got %d service information for the offer of the 183, want none before the answer", n-before)
	}

	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	prack := c.fromFarEnd(sip.PRACK, "2")
	prack.Add("RAck", "1 1 INVITE")
	prack.Add("Content-Type", "application/sdp")
	prack.Body = sdp.Offer("4", farMoved).Bytes()
	pt, err := c.far.SendRequest(prack, sip.Destination{Transport: sip.UDP, Addr: c.pcscf.LocalAddr()})
	if err != nil {
		t.Fatal(err)
	}
	got := c.ueTransaction(t, "PRACK")
	if got.Request.Method != sip.PRACK {
		t.Fatalf("the UE got %s, want the PRACK with the answer", got.Request.Method)
	}
	if a := audio(t, got.Request.Body); a != relayAccess {
		t.Errorf("the answer in the PRACK names %v at the UE, want the access termination %v", a, relayAccess)
	}
	got.Respond(sip.NewResponse(got.Request, 200, ""))
	if r := final(t, pt.Responses(), 3*time.Second); r.StatusCode != 200 {
		t.Fatalf("the PRACK got %d, want the 200 of the UE", r.StatusCode)
	}
	if a := c.relay.remote("1", agw.Core); a != farMoved {
		t.Errorf("the core termination sends to %v, want the address of the answer %v", a, farMoved)
	}
	if rc := c.dialog(t).Relay; rc == nil || rc.AccessRemote != ueMoved || rc.CoreRemote != farMoved {
		t.Errorf("the Dialog keeps the relay context %+v, want the UE at %v and the far end at %v", rc, ueMoved, farMoved)
	}

	requests := pcrf.mediaRequests()
	if len(requests) != before+1 {
		t.Fatalf("the PCRF got %d service information for the re-INVITE, want one for the answer of the PRACK", len(requests)-before)
	}
	a := requests[len(requests)-1]
	if a.Session != "session-1" || !a.SDP.UEOffered || a.UE != c.ue.LocalAddr().Addr() {
		t.Errorf("request after the PRACK = %+v; want session-1 for the UE's address with the offer of the UE", a)
	}
	if got := audio(t, a.SDP.Offer); got != ueMoved {
		t.Errorf("the offer the PCRF authorises names %v, want the UE's new address %v", got, ueMoved)
	}
	if got := audio(t, a.SDP.Answer); got != relayAccess {
		t.Errorf("the answer the PCRF authorises names %v, want the access termination %v", got, relayAccess)
	}

	// The 2xx repeats the offer, and the ACK carries no answer.
	ok := sip.NewResponse(st.Request, 200, "")
	ok.Add("Contact", "<"+c.ueContact+">")
	ok.Add("Content-Type", "application/sdp")
	ok.Body = sdp.Offer("3", ueMoved).Bytes()
	st.Respond(ok)
	if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 200 {
		t.Fatalf("the re-INVITE got %d, want the 200 of the UE", r.StatusCode)
	}
	c.p.OnACK(c.fromFarEnd(sip.ACK, "1"))
	if n := len(pcrf.mediaRequests()); n != before+1 {
		t.Errorf("the PCRF got %d service information for the 2xx and the ACK, want none", n-before-1)
	}
	if d := c.dialog(t); d.PendingOffer != nil {
		t.Errorf("the Dialog keeps the offer %+v after the ACK, want none", d.PendingOffer)
	}
}

// TestPRACKOfAnotherResponseIsNoAnswerToTheOfferOfThe183: the offer of a
// reliable 183 to a re-INVITE without one is answered by the PRACK whose
// RAck names the RSeq of that 183 and the CSeq of the re-INVITE (RFC
// 3262 5, 7.2). A PRACK with SDP whose RAck names another RSeq, or the
// CSeq of another INVITE, acknowledges another response, so its SDP is
// an offer of its own (renegotiate): the offer of the 183 goes on
// waiting for its answer, and the PCRF gets no service information for
// that SDP as the answer. The PRACK of the 183 then brings the answer.
func TestPRACKOfAnotherResponseIsNoAnswerToTheOfferOfThe183(t *testing.T) {
	for _, tc := range []struct{ name, rack string }{
		{"another RSeq", "2 2 INVITE"},
		{"another CSeq", "1 1 INVITE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pcrf := &fakePolicy{}
			c := newRawINVITEWith(t, pcrf)
			c.upCall(t)
			before := len(pcrf.mediaRequests())
			ct, st := c.reinviteWithoutOffer(t, "2")
			c.offerInReliable183(t, ct, st, "1", "3", netip.MustParseAddrPort("192.0.2.99:6008"))

			c.prackWithAnswer(t, "3", tc.rack, "4", netip.MustParseAddrPort("192.0.2.10:4004"))
			if m := nextRequest(t, "the far end", c.farGot); m.Method != sip.PRACK {
				t.Fatalf("the far end got %s, want the PRACK", m.Method)
			}
			if d := c.dialog(t); d.PendingOffer == nil || d.PendingOffer.Authorized {
				t.Errorf("the Dialog keeps the offer %+v after the PRACK of RAck %q, want the offer of the 183 still unanswered", d.PendingOffer, tc.rack)
			}
			if n := len(pcrf.mediaRequests()); n != before {
				t.Errorf("the PCRF got %d service information for the PRACK of RAck %q, want none", n-before, tc.rack)
			}

			ueMoved := netip.MustParseAddrPort("192.0.2.10:4006")
			if got := c.prackWithAnswer(t, "4", "1 2 INVITE", "5", ueMoved); got.StatusCode != 200 {
				t.Fatalf("the PRACK of the 183 got %d, want the 200 of the far end", got.StatusCode)
			}
			nextRequest(t, "the far end", c.farGot)
			requests := pcrf.mediaRequests()
			if len(requests) != before+1 {
				t.Fatalf("the PCRF got %d service information for the re-INVITE, want one for the answer of the PRACK of the 183", len(requests)-before)
			}
			if got := audio(t, requests[len(requests)-1].SDP.Answer); got != ueMoved {
				t.Errorf("the answer the PCRF authorises names %v, want the UE's address in the PRACK of the 183 %v", got, ueMoved)
			}
		})
	}
}
