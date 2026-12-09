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

// TestReINVITEThatFailsAfterASecondReliable183GoesBackToBeforeIt: the
// far end answers a re-INVITE of the UE in a reliable 183, and sends
// another reliable 183 after it, whose SDP has preconditions and another
// port. Only the first SDP in a reliable response is the answer (RFC
// 3261 13.2.1, RFC 6337 3.1.1), and the relay takes the second one all
// the same, so the core termination sends where it says. When the far
// end then ends the re-INVITE with 580, the session is as it was before
// the re-INVITE (RFC 3261 14.1): both terminations go back where the
// INVITE and its answer said, from where the second 183 left them, and
// the Dialog keeps those addresses. A UAS sends every SDP of its
// responses the same, or none after the answer in a reliable one (RFC
// 6337 3.1.1); the other port of the second 183 is of a UAS that does
// not, and only makes the difference between the two SDPs visible.
func TestReINVITEThatFailsAfterASecondReliable183GoesBackToBeforeIt(t *testing.T) {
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
	later := netip.MustParseAddrPort("192.0.2.99:6010")
	progress(2, withQoS(t, sdp.Offer("3", later), precondition.Terminating, nil))
	if got := c.relay.remote("1", agw.Core); got != later {
		t.Fatalf("the core termination sends to %v after the second 183, want %v of its SDP", got, later)
	}

	st.Respond(sip.NewResponse(st.Request, 580, ""))
	if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 580 {
		t.Fatalf("the re-INVITE got %d, want the 580 of the far end", r.StatusCode)
	}
	if got := c.relay.remote("1", agw.Access); got != ueMedia {
		t.Errorf("the access termination sends to %v after the 580, want %v of the INVITE again", got, ueMedia)
	}
	if got := c.relay.remote("1", agw.Core); got != coreMedia {
		t.Errorf("the core termination sends to %v after the 580, want %v of the answer to the INVITE again", got, coreMedia)
	}
	if d := c.dialog(t); d.Relay == nil || d.Relay.AccessRemote != ueMedia || d.Relay.CoreRemote != coreMedia {
		t.Errorf("the Dialog keeps %+v as the last offer and answer after the 580, want %v and %v of the INVITE", d.Relay, ueMedia, coreMedia)
	}
	t.Logf("core termination told %v, access termination told %v",
		remotes(c.relay.modified("1", agw.Core)), remotes(c.relay.modified("1", agw.Access)))
}

// TestReINVITEAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt:
// the UE offers in a re-INVITE with preconditions, and the far end
// answers with preconditions in a reliable 183, which the UE
// acknowledges; in two cases neither has preconditions. Before the re-INVITE has its final response, one party
// sends an UPDATE whose offer the other party answers in its 200: the
// UPDATE of a party that moves its media again, or the one of the UE that
// tells that the preconditions of its side are met (RFC 3312 7). The
// relay, the Dialog and the PCRF then have the media of that UPDATE. The
// far end ends the re-INVITE with 580. The UAC then has the session as
// it was before the re-INVITE, though offers and answers were done in
// between (RFC 3261 14.1, RFC 6337 3.4, RFC 6141 3.1): an UPDATE with
// preconditions has executed nothing (RFC 6141 3.3), and after one
// without them the UAC offers that session anew (RFC 6141 3.4). So each
// termination goes back where the INVITE and its answer said, whichever
// request moved it, one that only the UPDATE moved as well, the Dialog
// keeps those addresses, and the PCRF gets the service information of
// those media again (TS 29.214 4.4.2).
func TestReINVITEAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt(t *testing.T) {
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	ueAgain := netip.MustParseAddrPort("192.0.2.10:4020")
	farAgain := netip.MustParseAddrPort("192.0.2.99:6020")
	for _, tc := range []struct {
		name string
		// ue and far are where the re-INVITE and the answer of its 183
		// have the UE and the far end take their media.
		ue, far netip.AddrPort
		// fromUE is set for an UPDATE of the UE, and of the far end
		// otherwise. updateOffer and updateAnswer are where its offer and
		// the answer in its 200 have the party that sends it and the other
		// party take theirs. qos sets preconditions on its offer.
		fromUE                    bool
		updateOffer, updateAnswer netip.AddrPort
		qos                       bool
		// plain leaves the preconditions off the re-INVITE and its 183.
		plain bool
	}{
		{name: "UPDATE of the far end moves both sides",
			ue: moved, far: farMoved, updateOffer: farAgain, updateAnswer: ueAgain},
		{name: "UPDATE of the UE moves both sides", fromUE: true,
			ue: moved, far: farMoved, updateOffer: ueAgain, updateAnswer: farAgain},
		{name: "UPDATE of the far end moves both sides, without preconditions", plain: true,
			ue: moved, far: farMoved, updateOffer: farAgain, updateAnswer: ueAgain},
		{name: "UPDATE of the UE moves both sides, without preconditions", fromUE: true, plain: true,
			ue: moved, far: farMoved, updateOffer: ueAgain, updateAnswer: farAgain},
		{name: "UPDATE of the far end moves the side that the re-INVITE left",
			ue: moved, far: coreMedia, updateOffer: farAgain, updateAnswer: moved},
		{name: "UPDATE of the UE moves the side that the re-INVITE left", fromUE: true,
			ue: ueMedia, far: farMoved, updateOffer: ueAgain, updateAnswer: farMoved},
		{name: "UPDATE of the UE confirms the preconditions", fromUE: true,
			ue: moved, far: farMoved, updateOffer: moved, updateAnswer: farMoved, qos: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pcrf := &fakePolicy{}
			c := newRawINVITEWith(t, pcrf)
			c.upCall(t)
			ct, st := c.answerInAReliable183(t, pcrf, tc.ue, tc.far, !tc.plain)

			access, core := tc.updateAnswer, tc.updateOffer
			if tc.fromUE {
				access, core = tc.updateOffer, tc.updateAnswer
			}
			c.updateWithin(t, tc.fromUE, tc.updateOffer, tc.updateAnswer, tc.qos)
			if got := c.relay.remote("1", agw.Access); got != access {
				t.Fatalf("the access termination sends to %v after the UPDATE, want %v of its offer and answer", got, access)
			}
			if got := c.relay.remote("1", agw.Core); got != core {
				t.Fatalf("the core termination sends to %v after the UPDATE, want %v of its offer and answer", got, core)
			}
			if rc := c.dialog(t).Relay; rc == nil || rc.AccessRemote != access || rc.CoreRemote != core {
				t.Fatalf("the Dialog keeps the relay context %+v after the UPDATE, want the UE at %v and the far end at %v", rc, access, core)
			}
			authorised := len(pcrf.mediaRequests())

			st.Respond(sip.NewResponse(st.Request, 580, ""))
			if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 580 {
				t.Fatalf("the re-INVITE got %d, want the 580 of the far end", r.StatusCode)
			}
			if got := c.relay.remote("1", agw.Access); got != ueMedia {
				t.Errorf("the access termination sends to %v after the 580, want %v of the INVITE again", got, ueMedia)
			}
			if got := c.relay.remote("1", agw.Core); got != coreMedia {
				t.Errorf("the core termination sends to %v after the 580, want %v of the answer to the INVITE again", got, coreMedia)
			}
			d := c.dialog(t)
			if d.Relay == nil || d.Relay.AccessRemote != ueMedia || d.Relay.CoreRemote != coreMedia {
				t.Errorf("the Dialog keeps %+v as the last offer and answer after the 580, want %v and %v of the INVITE", d.Relay, ueMedia, coreMedia)
			}
			if n := len(pcrf.mediaRequests()) - authorised; n != 1 {
				t.Errorf("the PCRF got %d service information for the 580, want one: the media before the re-INVITE", n)
			}
			wantAuthorised(t, pcrf, "after the 580", ueMedia)
			if d.Authorized == nil || audio(t, d.Authorized.SDP.Offer) != ueMedia {
				t.Errorf("the Dialog keeps %+v as the media that the PCRF has, want those of the INVITE", d.Authorized)
			}
			t.Logf("core termination told %v, access termination told %v",
				remotes(c.relay.modified("1", agw.Core)), remotes(c.relay.modified("1", agw.Access)))
		})
	}
}

// TestUPDATEAnsweredAfterTheErrorOfItsReINVITE: as
// TestReINVITEAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt,
// with or without preconditions, or with a re-INVITE without an offer
// whose offer in a reliable 183 the PRACK of the UE has answered, but
// the 580 of the far end passes the
// P-CSCF while the UPDATE still waits for its final response: the far
// end sent its UPDATE and then failed the re-INVITE, or the 580 crossed
// the UPDATE of the UE. The UPDATE had done no offer and answer (RFC
// 3264 4), so the error has none of it to undo. The termination facing
// the party that sent the UPDATE keeps sending where its offer said,
// where that party is ready to receive since it offered (RFC 3264
// 8.3.1), and the other termination, the Dialog and the PCRF go back to
// the media of the INVITE. The 200 of the UPDATE then completes
// an offer and answer after the re-INVITE has ended, and both
// terminations, the Dialog and the PCRF take its media. A 488 to the
// UPDATE instead leaves the session that the 580 left (RFC 3311 5.3):
// the termination facing the party that sent the UPDATE goes back to
// the media of the INVITE too.
func TestUPDATEAnsweredAfterTheErrorOfItsReINVITE(t *testing.T) {
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	ueAgain := netip.MustParseAddrPort("192.0.2.10:4020")
	farAgain := netip.MustParseAddrPort("192.0.2.99:6020")
	for _, fromUE := range []bool{false, true} {
		for _, reinvite := range []string{"preconditions", "plain", "without an offer"} {
			for _, status := range []int{200, 488} {
				t.Run(fmt.Sprintf("fromUE=%t/%s/%d", fromUE, reinvite, status), func(t *testing.T) {
					pcrf := &fakePolicy{}
					c := newRawINVITEWith(t, pcrf)
					c.upCall(t)
					var ct *sip.ClientTransaction
					var st *sip.ServerTransaction
					if reinvite == "without an offer" {
						ct, st = c.reinviteWithoutOffer(t, "2")
						c.offerInReliable183(t, ct, st, "1", "3", farMoved)
						if got := c.prackWithAnswer(t, "3", "1 2 INVITE", "4", moved); got.StatusCode != 200 {
							t.Fatalf("the PRACK got %d, want the 200 of the far end", got.StatusCode)
						}
						if m := nextRequest(t, "the far end", c.farGot); m.Method != sip.PRACK {
							t.Fatalf("the far end got %s, want the PRACK with the answer", m.Method)
						}
					} else {
						ct, st = c.answerInAReliable183(t, pcrf, moved, farMoved, reinvite == "preconditions")
					}

					// offerer is the termination facing the party that sends the
					// UPDATE, and answerer the other one.
					offerer, answerer := agw.Core, agw.Access
					offer, answer := farAgain, ueAgain
					if fromUE {
						offerer, answerer = agw.Access, agw.Core
						offer, answer = ueAgain, farAgain
					}
					before := map[agw.TerminationID]netip.AddrPort{agw.Access: ueMedia, agw.Core: coreMedia}
					respond := c.pendingUPDATE(t, fromUE, updateCSeq(fromUE), offer, false)
					if got := c.relay.remote("1", offerer); got != offer {
						t.Fatalf("the %s termination sends to %v for the offer of the UPDATE, want %v", offerer, got, offer)
					}
					toOfferer := len(c.relay.modified("1", offerer))

					st.Respond(sip.NewResponse(st.Request, 580, ""))
					if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 580 {
						t.Fatalf("the re-INVITE got %d, want the 580 of the far end", r.StatusCode)
					}
					if changes := c.relay.modified("1", offerer)[toOfferer:]; len(changes) != 0 {
						t.Errorf("the %s termination was told %v for the 580, want nothing: it sends where the offer of the UPDATE said", offerer, remotes(changes))
					}
					if got := c.relay.remote("1", answerer); got != before[answerer] {
						t.Errorf("the %s termination sends to %v after the 580, want %v of the INVITE again", answerer, got, before[answerer])
					}
					if rc := c.dialog(t).Relay; rc == nil || rc.AccessRemote != ueMedia || rc.CoreRemote != coreMedia {
						t.Errorf("the Dialog keeps %+v as the last offer and answer after the 580, want %v and %v of the INVITE", rc, ueMedia, coreMedia)
					}
					wantAuthorised(t, pcrf, "after the 580", ueMedia)
					authorised := len(pcrf.mediaRequests())

					respond(status, answer)
					want := before
					if status == 200 {
						want = map[agw.TerminationID]netip.AddrPort{offerer: offer, answerer: answer}
					}
					for _, side := range []agw.TerminationID{agw.Access, agw.Core} {
						if got := c.relay.remote("1", side); got != want[side] {
							t.Errorf("the %s termination sends to %v after the %d of the UPDATE, want %v", side, got, status, want[side])
						}
					}
					if rc := c.dialog(t).Relay; rc == nil || rc.AccessRemote != want[agw.Access] || rc.CoreRemote != want[agw.Core] {
						t.Errorf("the Dialog keeps %+v after the %d of the UPDATE, want the UE at %v and the far end at %v", rc, status, want[agw.Access], want[agw.Core])
					}
					requests := pcrf.mediaRequests()[authorised:]
					switch {
					case status != 200 && len(requests) != 0:
						t.Errorf("the PCRF got %d service information for the %d of the UPDATE, want none", len(requests), status)
					case status == 200 && len(requests) != 1:
						t.Errorf("the PCRF got %d service information for the 200 of the UPDATE, want one", len(requests))
					case status == 200:
						if got := audio(t, requests[0].SDP.Offer); fromUE && got != ueAgain {
							t.Errorf("the PCRF authorises the media offered from %v, want %v of the UPDATE", got, ueAgain)
						}
						if got := audio(t, requests[0].SDP.Answer); !fromUE && got != ueAgain {
							t.Errorf("the PCRF authorises the media answered from %v, want %v of the 200 of the UPDATE", got, ueAgain)
						}
					}
					t.Logf("core termination told %v, access termination told %v",
						remotes(c.relay.modified("1", agw.Core)), remotes(c.relay.modified("1", agw.Access)))
				})
			}
		}
	}
}

// TestReINVITEThatFailsAfterAnUPDATEWhose2xxHadNoAnswerGoesBack: the
// far end sends an UPDATE with an offer, and the UE ends it with a 200
// without an answer, which a UAS is not to do (RFC 3311 5.2). That 200
// ends the UPDATE all the same, and with it the offer that the core
// termination sent for. The UE then offers in a re-INVITE, which the far
// end answers in a reliable 183 and then ends with 580. The error takes
// the session back to before the re-INVITE (RFC 3261 14.1, RFC 6337
// 3.4), and no offer of another request is on its way any longer, so
// both terminations go back where the Dialog says.
func TestReINVITEThatFailsAfterAnUPDATEWhose2xxHadNoAnswerGoesBack(t *testing.T) {
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	farAgain := netip.MustParseAddrPort("192.0.2.99:6020")
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	c.pendingUPDATE(t, false, updateCSeq(false), farAgain, false)(200, netip.AddrPort{})
	if rc := c.dialog(t).Relay; rc == nil || rc.CoreRemote != coreMedia {
		t.Fatalf("the Dialog keeps %+v after the 200 without an answer, want the far end at %v of the INVITE", rc, coreMedia)
	}

	ct, st := c.answerInAReliable183(t, pcrf, moved, farMoved, true)
	st.Respond(sip.NewResponse(st.Request, 580, ""))
	if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 580 {
		t.Fatalf("the re-INVITE got %d, want the 580 of the far end", r.StatusCode)
	}
	if got := c.relay.remote("1", agw.Access); got != ueMedia {
		t.Errorf("the access termination sends to %v after the 580, want %v of the INVITE again", got, ueMedia)
	}
	if got := c.relay.remote("1", agw.Core); got != coreMedia {
		t.Errorf("the core termination sends to %v after the 580, want %v of the answer to the INVITE again", got, coreMedia)
	}
	t.Logf("core termination told %v", remotes(c.relay.modified("1", agw.Core)))
}

// TestSecondOfferOfTheUEWhileItsUPDATEWaitsLeavesThatUPDATEOnItsWay: as
// TestUPDATEAnsweredAfterTheErrorOfItsReINVITE with an UPDATE of the UE,
// but while that UPDATE waits for its final response the UE offers
// again, in a second UPDATE with the same offer. A party is not to offer
// before its last offer has its answer (RFC 3264 4), and the far end
// turns the second UPDATE down with 500 (RFC 3311 5.2). The first UPDATE
// is still on its way: the 580 of the re-INVITE then leaves the access
// termination where its offer has it send, and its 200 completes the
// offer and answer.
func TestSecondOfferOfTheUEWhileItsUPDATEWaitsLeavesThatUPDATEOnItsWay(t *testing.T) {
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	ueAgain := netip.MustParseAddrPort("192.0.2.10:4020")
	farAgain := netip.MustParseAddrPort("192.0.2.99:6020")
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	ct, st := c.answerInAReliable183(t, pcrf, moved, farMoved, true)

	respond := c.pendingUPDATE(t, true, "4", ueAgain, false)
	c.pendingUPDATE(t, true, "5", ueAgain, false)(500, netip.AddrPort{})
	if got := c.relay.remote("1", agw.Access); got != ueAgain {
		t.Errorf("the access termination sends to %v after the 500 of the second UPDATE, want %v of the first one", got, ueAgain)
	}

	st.Respond(sip.NewResponse(st.Request, 580, ""))
	if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 580 {
		t.Fatalf("the re-INVITE got %d, want the 580 of the far end", r.StatusCode)
	}
	if got := c.relay.remote("1", agw.Access); got != ueAgain {
		t.Errorf("the access termination sends to %v after the 580, want %v of the UPDATE on its way", got, ueAgain)
	}
	if got := c.relay.remote("1", agw.Core); got != coreMedia {
		t.Errorf("the core termination sends to %v after the 580, want %v of the answer to the INVITE again", got, coreMedia)
	}

	respond(200, farAgain)
	if got := c.relay.remote("1", agw.Core); got != farAgain {
		t.Errorf("the core termination sends to %v after the 200 of the UPDATE, want %v of its answer", got, farAgain)
	}
	if rc := c.dialog(t).Relay; rc == nil || rc.AccessRemote != ueAgain || rc.CoreRemote != farAgain {
		t.Errorf("the Dialog keeps %+v after the 200 of the UPDATE, want the UE at %v and the far end at %v", rc, ueAgain, farAgain)
	}
	t.Logf("access termination told %v", remotes(c.relay.modified("1", agw.Access)))
}

// TestReINVITEOfTheFarEndAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt:
// as TestReINVITEAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt,
// with the re-INVITE sent by the far end, so that the UAC of the
// re-INVITE faces the core termination and its UAS the access
// termination. The UE answers with preconditions in a reliable 183, which
// the far end acknowledges, and then sends an UPDATE that takes its media
// back to the address of the INVITE, which the far end answers at a new
// address. The UE ends the re-INVITE with 580. Each termination goes
// back from where it sends then: the core termination is told to send
// where the answer to the INVITE said, and the access termination, which
// sends where the INVITE said already, is told nothing.
func TestReINVITEOfTheFarEndAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt(t *testing.T) {
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	farAgain := netip.MustParseAddrPort("192.0.2.99:6020")
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	c.ueByHand.Store(true)

	reinvite := c.fromFarEnd(sip.INVITE, "2")
	reinvite.Add("Contact", "<"+c.farContact+">")
	reinvite.Add("Require", sip.OptionPrecondition)
	reinvite.Add("Content-Type", "application/sdp")
	reinvite.Body = withQoS(t, sdp.Offer("2", farMoved), precondition.Originating, nil)
	ct, err := c.far.SendRequest(reinvite, sip.Destination{Transport: sip.UDP, Addr: c.pcscf.LocalAddr()})
	if err != nil {
		t.Fatal(err)
	}
	st := c.ueTransaction(t, "re-INVITE")
	progress := sip.NewResponse(st.Request, 183, "")
	progress.Add("Contact", "<"+c.ueContact+">")
	progress.Add("Require", sip.Option100rel+", "+sip.OptionPrecondition)
	progress.Add("RSeq", "1")
	progress.Add("Content-Type", "application/sdp")
	progress.Body = withQoS(t, sdp.Offer("3", moved), precondition.Terminating, st.Request.Body)
	st.Respond(progress)
	r := next(t, ct.Responses())
	for r.StatusCode == 100 {
		r = next(t, ct.Responses())
	}
	if r.StatusCode != 183 {
		t.Fatalf("the far end got %d, want the reliable 183 of the UE", r.StatusCode)
	}
	prack := c.fromFarEnd(sip.PRACK, "3")
	prack.Add("RAck", "1 2 INVITE")
	pt, err := c.far.SendRequest(prack, sip.Destination{Transport: sip.UDP, Addr: c.pcscf.LocalAddr()})
	if err != nil {
		t.Fatal(err)
	}
	got := c.ueTransaction(t, "PRACK")
	got.Respond(sip.NewResponse(got.Request, 200, ""))
	if r := final(t, pt.Responses(), 3*time.Second); r.StatusCode != 200 {
		t.Fatalf("the PRACK got %d, want the 200 of the UE", r.StatusCode)
	}
	if a, c := c.relay.remote("1", agw.Access), c.relay.remote("1", agw.Core); a != moved || c != farMoved {
		t.Fatalf("the relay sends to the UE at %v and to the far end at %v after the 183, want %v and %v", a, c, moved, farMoved)
	}

	c.updateWithin(t, true, ueMedia, farAgain, false)
	if a, c := c.relay.remote("1", agw.Access), c.relay.remote("1", agw.Core); a != ueMedia || c != farAgain {
		t.Fatalf("the relay sends to the UE at %v and to the far end at %v after the UPDATE, want %v and %v", a, c, ueMedia, farAgain)
	}
	authorised := len(pcrf.mediaRequests())
	toAccess, toCore := len(c.relay.modified("1", agw.Access)), len(c.relay.modified("1", agw.Core))

	st.Respond(sip.NewResponse(st.Request, 580, ""))
	if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 580 {
		t.Fatalf("the re-INVITE got %d, want the 580 of the UE", r.StatusCode)
	}
	if changes := c.relay.modified("1", agw.Access)[toAccess:]; len(changes) != 0 {
		t.Errorf("the access termination was told %v for the 580, want nothing: it sends to %v of the INVITE already", remotes(changes), ueMedia)
	}
	if changes := c.relay.modified("1", agw.Core)[toCore:]; len(changes) != 1 || changes[0].Remote != coreMedia {
		t.Errorf("the core termination was told %v for the 580, want %v of the answer to the INVITE", remotes(changes), coreMedia)
	}
	d := c.dialog(t)
	if d.Relay == nil || d.Relay.AccessRemote != ueMedia || d.Relay.CoreRemote != coreMedia {
		t.Errorf("the Dialog keeps %+v as the last offer and answer after the 580, want %v and %v of the INVITE", d.Relay, ueMedia, coreMedia)
	}
	if n := len(pcrf.mediaRequests()) - authorised; n != 1 {
		t.Errorf("the PCRF got %d service information for the 580, want one: the media before the re-INVITE", n)
	}
	wantAuthorised(t, pcrf, "after the 580", ueMedia)
}

// TestReINVITEAnsweredInAReliable183ThatFailsWhileTheStoreFailsGoesBackFromItsOwnAddresses:
// as TestReINVITEAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt,
// with an UPDATE of the far end that moves the core termination, which
// the re-INVITE left, and a Store that fails when the 580 comes. takeBack
// then cannot read where the Dialog had each termination send, nor write
// the addresses before the re-INVITE back. Each termination goes back
// from where the offer of the re-INVITE and the answer of its 183 had it
// send: the access termination to the address of the INVITE, while the
// core termination, which only the UPDATE moved, is told nothing and
// keeps sending where the UPDATE said. The Dialog keeps the offer and
// answer of the UPDATE, as a write that fails leaves it. The PCRF, which
// takeBack asks before it writes the Dialog, gets the media before the
// re-INVITE all the same, and the call goes on.
func TestReINVITEAnsweredInAReliable183ThatFailsWhileTheStoreFailsGoesBackFromItsOwnAddresses(t *testing.T) {
	farAgain := netip.MustParseAddrPort("192.0.2.99:6020")
	pcrf := &fakePolicy{}
	c := newRawINVITEWith(t, pcrf)
	c.upCall(t)
	ct, st := c.answerInAReliable183(t, pcrf, moved, coreMedia, true)
	c.updateWithin(t, false, farAgain, moved, false)
	kept := c.dialog(t)
	if kept.Relay == nil || kept.Relay.AccessRemote != moved || kept.Relay.CoreRemote != farAgain || kept.Authorized == nil {
		t.Fatalf("the Dialog keeps %+v after the UPDATE, want the UE at %v and the far end at %v, with authorised media", kept.Relay, moved, farAgain)
	}
	authorised := len(pcrf.mediaRequests())
	toCore := len(c.relay.modified("1", agw.Core))

	c.failing.down.Store(true)
	st.Respond(sip.NewResponse(st.Request, 580, ""))
	r := final(t, ct.Responses(), 3*time.Second)
	c.failing.down.Store(false)
	if r.StatusCode != 580 {
		t.Fatalf("the re-INVITE got %d, want the 580 of the far end", r.StatusCode)
	}
	if got := c.relay.remote("1", agw.Access); got != ueMedia {
		t.Errorf("the access termination sends to %v after the 580, want %v of the INVITE again", got, ueMedia)
	}
	if changes := c.relay.modified("1", agw.Core)[toCore:]; len(changes) != 0 {
		t.Errorf("the core termination was told %v for the 580, want nothing: the re-INVITE did not move it", remotes(changes))
	}
	if got := c.relay.remote("1", agw.Core); got != farAgain {
		t.Errorf("the core termination sends to %v after the 580, want %v of the UPDATE still", got, farAgain)
	}
	d := c.dialog(t)
	if d.Relay == nil || d.Relay.AccessRemote != moved || d.Relay.CoreRemote != farAgain {
		t.Errorf("the Dialog keeps %+v after the 580, want the UE at %v and the far end at %v of the UPDATE", d.Relay, moved, farAgain)
	}
	if d.Authorized == nil || audio(t, d.Authorized.SDP.Offer) != audio(t, kept.Authorized.SDP.Offer) {
		t.Errorf("the Dialog keeps %+v as the media that the PCRF has, want those of the UPDATE that it kept before the 580", d.Authorized)
	}
	if n := len(pcrf.mediaRequests()) - authorised; n != 1 {
		t.Errorf("the PCRF got %d service information for the 580, want one: the media before the re-INVITE", n)
	}
	wantAuthorised(t, pcrf, "after the 580", ueMedia)
}

// TestReINVITEAnsweredInAReliable183ThatFailsAfterTheStoreMissedItsAnswerGoesBack:
// as TestRejectedOfferAfterAReliableAnswerGoesBack, with or without
// preconditions, with a Store that fails only while the reliable 183
// passes, so that the
// Dialog does not get the offer and answer of the re-INVITE, though the
// relay sends where they say. The Store is back when the far end ends
// the re-INVITE with 580, and its Dialog shows no move of either
// termination. Each termination goes back from where this request had
// it send all the same: both are told to send where the INVITE and its
// answer said, and the Dialog and the PCRF end with those media. When
// an UPDATE of the far end moves both terminations again after the 183,
// and the Store keeps that, each goes back from where the UPDATE had it
// send.
func TestReINVITEAnsweredInAReliable183ThatFailsAfterTheStoreMissedItsAnswerGoesBack(t *testing.T) {
	farMoved := netip.MustParseAddrPort("192.0.2.99:6008")
	ueAgain := netip.MustParseAddrPort("192.0.2.10:4020")
	farAgain := netip.MustParseAddrPort("192.0.2.99:6020")
	for _, tc := range []struct {
		name   string
		qos    bool
		update bool
	}{
		{name: "nothing moves the relay after the 183 without preconditions"},
		{name: "nothing moves the relay after the 183 with preconditions", qos: true},
		{name: "UPDATE of the far end moves both sides after the 183", qos: true, update: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pcrf := &fakePolicy{}
			c := newRawINVITEWith(t, pcrf)
			c.upCall(t)
			before := c.dialog(t)

			m := c.inDialog(sip.INVITE, "2")
			m.Add("Contact", c.st.Request.Get("Contact"))
			m.Add("Content-Type", "application/sdp")
			m.Body = sdp.Offer("2", moved).Bytes()
			if tc.qos {
				m.Add("Require", sip.OptionPrecondition)
				m.Body = withQoS(t, sdp.Offer("2", moved), precondition.Originating, nil)
			}
			ct, st := c.sendReINVITE(t, m)
			progress := sip.NewResponse(st.Request, 183, "")
			progress.Add("Contact", "<"+c.farContact+">")
			progress.Add("Require", sip.Option100rel)
			progress.Add("RSeq", "1")
			progress.Add("Content-Type", "application/sdp")
			progress.Body = sdp.Offer("3", farMoved).Bytes()
			if tc.qos {
				progress.Set("Require", sip.Option100rel+", "+sip.OptionPrecondition)
				progress.Body = withQoS(t, sdp.Offer("3", farMoved), precondition.Terminating, st.Request.Body)
			}
			c.failing.down.Store(true)
			st.Respond(progress)
			r := next(t, ct.Responses())
			for r.StatusCode == 100 {
				r = next(t, ct.Responses())
			}
			c.failing.down.Store(false)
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
			if a, c := c.relay.remote("1", agw.Access), c.relay.remote("1", agw.Core); a != moved || c != farMoved {
				t.Fatalf("the relay sends to the UE at %v and to the far end at %v after the 183, want %v and %v", a, c, moved, farMoved)
			}
			if rc := c.dialog(t).Relay; rc == nil || rc.AccessRemote != ueMedia || rc.CoreRemote != coreMedia {
				t.Fatalf("the Dialog keeps %+v after the 183, want %v and %v of the INVITE: the store failed", rc, ueMedia, coreMedia)
			}
			fromAccess, fromCore := moved, farMoved
			if tc.update {
				c.updateWithin(t, false, farAgain, ueAgain, false)
				fromAccess, fromCore = ueAgain, farAgain
				if a, c := c.relay.remote("1", agw.Access), c.relay.remote("1", agw.Core); a != fromAccess || c != fromCore {
					t.Fatalf("the relay sends to the UE at %v and to the far end at %v after the UPDATE, want %v and %v", a, c, fromAccess, fromCore)
				}
			}
			authorised := len(pcrf.mediaRequests())
			toAccess, toCore := len(c.relay.modified("1", agw.Access)), len(c.relay.modified("1", agw.Core))

			st.Respond(sip.NewResponse(st.Request, 580, ""))
			if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != 580 {
				t.Fatalf("the re-INVITE got %d, want the 580 of the far end", r.StatusCode)
			}
			if changes := c.relay.modified("1", agw.Access)[toAccess:]; len(changes) != 1 || changes[0].Remote != ueMedia {
				t.Errorf("the access termination was told %v for the 580, want %v of the INVITE: it sent to %v", remotes(changes), ueMedia, fromAccess)
			}
			if changes := c.relay.modified("1", agw.Core)[toCore:]; len(changes) != 1 || changes[0].Remote != coreMedia {
				t.Errorf("the core termination was told %v for the 580, want %v of the answer to the INVITE: it sent to %v", remotes(changes), coreMedia, fromCore)
			}
			d := c.dialog(t)
			if d.Relay == nil || d.Relay.AccessRemote != ueMedia || d.Relay.CoreRemote != coreMedia {
				t.Errorf("the Dialog keeps %+v as the last offer and answer after the 580, want %v and %v of the INVITE", d.Relay, ueMedia, coreMedia)
			}
			if d.Authorized == nil || before.Authorized == nil || audio(t, d.Authorized.SDP.Offer) != audio(t, before.Authorized.SDP.Offer) {
				t.Errorf("the Dialog keeps %+v as the media that the PCRF has, want those of the INVITE", d.Authorized)
			}
			if n := len(pcrf.mediaRequests()) - authorised; n != 1 {
				t.Errorf("the PCRF got %d service information for the 580, want one: the media before the re-INVITE", n)
			}
			wantAuthorised(t, pcrf, "after the 580", ueMedia)
		})
	}
}

// updateWithin has the UE of c, when fromUE is set, or the far end
// otherwise, send an UPDATE with an offer at offer, with preconditions
// when qos is set, which the other party answers at answer in its 200.
// It returns once the 200 has reached the party that sent the UPDATE.
func (c *rawINVITE) updateWithin(t *testing.T, fromUE bool, offer, answer netip.AddrPort, qos bool) {
	t.Helper()
	c.pendingUPDATE(t, fromUE, updateCSeq(fromUE), offer, qos)(200, answer)
}

// updateCSeq is the CSeq number of the UPDATE that updateWithin has the
// UE send after the re-INVITE and its PRACK, when fromUE is set, or the
// far end send as its first request of the dialog otherwise.
func updateCSeq(fromUE bool) string {
	if fromUE {
		return "4"
	}
	return "1"
}

// pendingUPDATE is updateWithin, with the CSeq number cseq, up to the
// moment the UPDATE has reached the other party, which then waits. The
// function it returns has that party send its final response with
// status, and with an answer at answer for a 2xx when answer is valid,
// and returns once that response has reached the party that sent the
// UPDATE.
func (c *rawINVITE) pendingUPDATE(t *testing.T, fromUE bool, cseq string, offer netip.AddrPort, qos bool) func(status int, answer netip.AddrPort) {
	t.Helper()
	body := sdp.Offer("4", offer).Bytes()
	if qos {
		role := precondition.Terminating
		if fromUE {
			role = precondition.Originating
		}
		body = withQoS(t, sdp.Offer("4", offer), role, nil)
	}
	update, from, contact := c.fromFarEnd(sip.UPDATE, cseq), c.far, "<"+c.ueContact+">"
	c.ueByHand.Store(true)
	transactions := c.ueTransactions
	if fromUE {
		update, from, contact = c.inDialog(sip.UPDATE, cseq), c.ue, "<"+c.farContact+">"
		update.Add("Contact", c.st.Request.Get("Contact"))
		c.farByHand.Store(true)
		transactions = c.farTransactions
	} else {
		update.Add("Contact", "<"+c.farContact+">")
	}
	update.Add("Content-Type", "application/sdp")
	update.Body = body
	ct, err := from.SendRequest(update, sip.Destination{Transport: sip.UDP, Addr: c.pcscf.LocalAddr()})
	if err != nil {
		t.Fatal(err)
	}
	var st *sip.ServerTransaction
	select {
	case st = <-transactions:
	case <-time.After(3 * time.Second):
		t.Fatal("the other party got no UPDATE")
	}
	return func(status int, answer netip.AddrPort) {
		t.Helper()
		resp := sip.NewResponse(st.Request, status, "")
		if status/100 == 2 {
			resp.Add("Contact", contact)
		}
		if status/100 == 2 && answer.IsValid() {
			resp.Add("Content-Type", "application/sdp")
			resp.Body = sdp.Offer("5", answer).Bytes()
		}
		st.Respond(resp)
		if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != status {
			t.Fatalf("the UPDATE got %d, want the %d of the other party", r.StatusCode, status)
		}
		c.ueByHand.Store(false)
		c.farByHand.Store(false)
	}
}

// remotes are the addresses that changes told a termination to send to.
func remotes(changes []agw.TerminationRequest) []netip.AddrPort {
	var to []netip.AddrPort
	for _, c := range changes {
		to = append(to, c.Remote)
	}
	return to
}
