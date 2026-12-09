package pcscf

import (
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/agw"
	"github.com/yuu-biz/ims-practice/internal/precondition"
	"github.com/yuu-biz/ims-practice/internal/sdp"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// The tests of this file have a request within the dialog get no 2xx
// while another offer is on its way, in the order in which the messages
// pass the P-CSCF, and read where the relay was told to send.

// TestUPDATEThatCrossedTheAnswerOfAReINVITEAndFailsKeepsThatAnswer: the
// UE offers a new port in a re-INVITE. The far end sends its 200 with
// the answer, and then an UPDATE with an offer of its own, which overtake
// each other on the way: the UPDATE passes the P-CSCF first, and the 200
// after it, so the re-INVITE is answered while the UPDATE of the far end
// is still pending. The UE then turns that UPDATE down with 491, as RFC
// 6337 4.1 (Figure 8) has it do. The 491 leaves the session as if the
// UPDATE had not been sent (RFC 3311 5.3): the re-INVITE and its 200 are
// the last offer and answer, so the core termination sends where that
// 200 said, and the Dialog keeps it there.
func TestUPDATEThatCrossedTheAnswerOfAReINVITEAndFailsKeepsThatAnswer(t *testing.T) {
	c := newRawINVITE(t)
	c.upCall(t)
	ct, st := c.reinvite(t, "2", "2", moved)

	c.ueByHand.Store(true)
	update := c.fromFarEnd(sip.UPDATE, "1")
	update.Add("Content-Type", "application/sdp")
	update.Body = sdp.Offer("4", netip.MustParseAddrPort("192.0.2.99:6010")).Bytes()
	uct, err := c.far.SendRequest(update, sip.Destination{Transport: sip.UDP, Addr: c.pcscf.LocalAddr()})
	if err != nil {
		t.Fatal(err)
	}
	ust := c.ueTransaction(t, "UPDATE of the far end")

	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	ok := sip.NewResponse(st.Request, 200, "")
	ok.Add("Contact", "<"+c.farContact+">")
	ok.Add("Content-Type", "application/sdp")
	ok.Body = sdp.Offer("3", farMoved).Bytes()
	st.Respond(ok)
	if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 200 {
		t.Fatalf("the re-INVITE got %d, want the 200 of the far end", r.StatusCode)
	}
	c.ack("2")
	if m := nextRequest(t, "the far end", c.farGot); m.Method != sip.ACK {
		t.Fatalf("the far end got %s, want the ACK of the re-INVITE", m.Method)
	}

	ust.Respond(sip.NewResponse(ust.Request, 491, ""))
	if r := final(t, uct.Responses(), 3*time.Second); r.StatusCode != 491 {
		t.Fatalf("the UPDATE got %d, want the 491 of the UE", r.StatusCode)
	}
	if got := c.relay.remote("1", agw.Core); got != farMoved {
		t.Errorf("the core termination sends to %v after the 491, want %v of the 200 of the re-INVITE", got, farMoved)
	}
	if got := c.relay.remote("1", agw.Access); got != moved {
		t.Errorf("the access termination sends to %v after the 491, want %v of the re-INVITE", got, moved)
	}
	if got := c.dialog(t).Relay.CoreRemote; got != farMoved {
		t.Errorf("the Dialog keeps %v for the core termination, want %v of the 200 of the re-INVITE", got, farMoved)
	}
	t.Logf("core termination told %v", remotes(c.relay.modified("1", agw.Core)))
}

// TestReINVITEWithoutAnOfferThatFailsBeforeThePRACKGoesBack: the UE
// sends a re-INVITE without an offer. The far end shows an offer in a
// 183 that is not reliable, then carries its offer at another port in a
// reliable 183, and ends the re-INVITE with 488 before the PRACK with
// the answer has come (RFC 3262 3 lets it). The offer got no answer, so
// no offer and answer is done (RFC 3261 13.2.1, RFC 3262 5), and nothing
// of the re-INVITE was carried out (RFC 6141 3.3): the session is as it
// was before the re-INVITE (RFC 3261 14.1). The far end has been ready
// to receive at its old address since it sent the offer (RFC 3264
// 8.3.1). So the core termination sends where the INVITE and its answer
// said again, and the Dialog keeps that. Without the 183 before it, the
// reliable 183 alone is the same.
func TestReINVITEWithoutAnOfferThatFailsBeforeThePRACKGoesBack(t *testing.T) {
	for _, preview := range []bool{true, false} {
		t.Run(fmt.Sprintf("preview=%t", preview), func(t *testing.T) {
			c := newRawINVITEWith(t, &fakePolicy{})
			c.upCall(t)
			core := c.relay.remote("1", agw.Core)

			ct, st := c.reinviteWithoutOffer(t, "2")
			if preview {
				c.offerIn183(t, ct, st, "3", netip.MustParseAddrPort("192.0.2.98:6006"))
			}
			c.offerInReliable183(t, ct, st, "1", "4", netip.MustParseAddrPort("192.0.2.99:6008"))
			st.Respond(sip.NewResponse(st.Request, 488, ""))
			if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 488 {
				t.Fatalf("the re-INVITE got %d, want the 488 of the far end", r.StatusCode)
			}
			if got := c.relay.remote("1", agw.Core); got != core {
				t.Errorf("the core termination sends to %v after the 488, want %v of the INVITE's answer again", got, core)
			}
			if got := c.dialog(t).Relay.CoreRemote; got != core {
				t.Errorf("the Dialog keeps %v for the core termination, want %v of the INVITE's answer", got, core)
			}
			noRequest(t, "the far end", c.farGot)
			noRequest(t, "the UE", c.ueGot)
			t.Logf("core termination told %v", remotes(c.relay.modified("1", agw.Core)))
		})
	}
}

// TestPRACKAfterTheFailureOfItsReINVITEChangesNothing: as above, but
// the UE had sent the PRACK with its answer before it saw the 488, and
// that PRACK passes the P-CSCF after it. The far end still processes it
// (RFC 3262 3), so it goes on. The 488 left the session as it was before
// the re-INVITE (RFC 3261 14.1), so its answer is none: the relay, the
// Dialog and the PCRF stay as the rollback left them, and the far end
// sees the relay's address rather than the UE's.
func TestPRACKAfterTheFailureOfItsReINVITEChangesNothing(t *testing.T) {
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	access, core := c.relay.remote("1", agw.Access), c.relay.remote("1", agw.Core)
	told := len(c.relay.modified("1", agw.Access))

	ct, st := c.reinviteWithoutOffer(t, "2")
	c.offerInReliable183(t, ct, st, "1", "3", netip.MustParseAddrPort("192.0.2.99:6008"))
	st.Respond(sip.NewResponse(st.Request, 488, ""))
	if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 488 {
		t.Fatalf("the re-INVITE got %d, want the 488 of the far end", r.StatusCode)
	}
	authorised := len(pcrf.mediaRequests())

	if got := c.prackWithAnswer(t, "3", "1 2 INVITE", "4", netip.MustParseAddrPort("192.0.2.10:4006")); got.StatusCode != 200 {
		t.Fatalf("the PRACK got %d, want the 200 of the far end", got.StatusCode)
	}
	prack := nextRequest(t, "the far end", c.farGot)
	if prack.Method != sip.PRACK {
		t.Fatalf("the far end got %s, want the PRACK", prack.Method)
	}
	if got := audio(t, prack.Body); got != relayCore {
		t.Errorf("the SDP of the PRACK names %v at the far end, want the core termination %v", got, relayCore)
	}
	if got := c.relay.remote("1", agw.Access); got != access {
		t.Errorf("the access termination sends to %v after the PRACK, want %v of the INVITE's offer", got, access)
	}
	if n := len(c.relay.modified("1", agw.Access)); n != told {
		t.Errorf("the access termination was told %d changes for the re-INVITE and its PRACK, want none", n-told)
	}
	if got := c.relay.remote("1", agw.Core); got != core {
		t.Errorf("the core termination sends to %v after the PRACK, want %v of the INVITE's answer", got, core)
	}
	if rc := c.dialog(t).Relay; rc == nil || rc.AccessRemote != access || rc.CoreRemote != core {
		t.Errorf("the Dialog keeps the relay context %+v, want the UE at %v and the far end at %v", rc, access, core)
	}
	if n := len(pcrf.mediaRequests()); n != authorised {
		t.Errorf("the PCRF got %d service information for the PRACK, want none", n-authorised)
	}
}

// TestReliable183WithPreconditionsAfterTheAnswerChangesNothing: the far
// end answers a re-INVITE of the UE in a reliable 183 without
// preconditions, and sends another reliable 183 after it, whose SDP has
// preconditions and another port. Only the first SDP in a reliable
// response is the answer (RFC 3261 13.2.1, RFC 6337 3.1.1), so that
// offer and answer are done without preconditions, and the change
// counts as carried out (RFC 6141 3.3). When the far end then ends the
// re-INVITE with 580, nothing goes back: the relay is left where the
// responses of the re-INVITE last told it. A UAS sends every SDP of its
// responses the same, or none after the answer in a reliable one (RFC
// 6337 3.1.1); the other port of the second 183 is of a UAS that does
// not, and only makes the difference between the two SDPs visible.
func TestReliable183WithPreconditionsAfterTheAnswerChangesNothing(t *testing.T) {
	c := newRawINVITEWith(t, &fakePolicy{})
	c.upCall(t)
	ct, st := c.reinvite(t, "2", "2", moved)

	progress := func(rseq int, body []byte) {
		t.Helper()
		resp := sip.NewResponse(st.Request, 183, "")
		resp.Add("Contact", "<"+c.farContact+">")
		resp.Add("Require", sip.Option100rel)
		resp.Add("RSeq", fmt.Sprint(rseq))
		resp.Add("Content-Type", "application/sdp")
		resp.Body = body
		st.Respond(resp)
		r := next(t, ct.Responses())
		for r.StatusCode == 100 {
			r = next(t, ct.Responses())
		}
		if r.StatusCode != 183 {
			t.Fatalf("the UE got %d, want the reliable 183 with RSeq %d", r.StatusCode, rseq)
		}
		prack := c.inDialog(sip.PRACK, fmt.Sprint(2+rseq))
		prack.Add("RAck", fmt.Sprintf("%d 2 INVITE", rseq))
		if got := c.through(t, c.ue, prack); got.StatusCode != 200 {
			t.Fatalf("the PRACK got %d, want the 200 of the far end", got.StatusCode)
		}
		if m := nextRequest(t, "the far end", c.farGot); m.Method != sip.PRACK {
			t.Fatalf("the far end got %s, want the PRACK", m.Method)
		}
	}
	progress(1, sdp.Offer("3", netip.MustParseAddrPort("192.0.2.99:6008")).Bytes())
	progress(2, withQoS(t, sdp.Offer("3", netip.MustParseAddrPort("192.0.2.99:6010")), precondition.Terminating, nil))
	access, core := c.relay.remote("1", agw.Access), c.relay.remote("1", agw.Core)

	st.Respond(sip.NewResponse(st.Request, 580, ""))
	if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 580 {
		t.Fatalf("the re-INVITE got %d, want the 580 of the far end", r.StatusCode)
	}
	if got := c.relay.remote("1", agw.Access); got != access {
		t.Errorf("the access termination sends to %v after the 580, want %v as before it", got, access)
	}
	if got := c.relay.remote("1", agw.Core); got != core {
		t.Errorf("the core termination sends to %v after the 580, want %v as before it", got, core)
	}
	t.Logf("core termination told %v, access termination told %v",
		remotes(c.relay.modified("1", agw.Core)), remotes(c.relay.modified("1", agw.Access)))
}

// remotes are the addresses that changes told a termination to send to.
func remotes(changes []agw.TerminationRequest) []netip.AddrPort {
	var to []netip.AddrPort
	for _, c := range changes {
		to = append(to, c.Remote)
	}
	return to
}
