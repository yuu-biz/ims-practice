package ibcf

import (
	"context"
	"io"
	"log/slog"
	"maps"
	"net/netip"
	"strconv"
	"sync"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/agw"
	"github.com/yuu-biz/ims-practice/internal/b2bua"
	"github.com/yuu-biz/ims-practice/internal/interconnect"
	"github.com/yuu-biz/ims-practice/internal/precondition"
	"github.com/yuu-biz/ims-practice/internal/sdp"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// The tests of this file hand the hooks of one call (b2bua.Hooks) the
// messages of a call in the order in which they pass the IBCF, where a
// request within the dialog gets no 2xx while another offer is on its
// way. The two networks of the other tests cannot fix that order: a UA
// answers an offer that crosses one of its own at once (RFC 3311 5.2),
// so its response would pass the IBCF before the message that the test
// wants first. The call is an exit point: the caller is in the home
// network, behind the core termination, and the callee in the peer
// network, behind the peer termination. What the tests read is where
// the TrGW was told to send.

// recordingTrGW is a TrGW with one context, which keeps every Modify.
type recordingTrGW struct {
	mu       sync.Mutex
	remote   map[agw.TerminationID]netip.AddrPort
	modifies map[agw.TerminationID][]netip.AddrPort
}

func (r *recordingTrGW) Add(_ context.Context, ts ...agw.TerminationRequest) (agw.Context, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.remote = map[agw.TerminationID]netip.AddrPort{}
	r.modifies = map[agw.TerminationID][]netip.AddrPort{}
	c := agw.Context{ID: "trgw-1", Terminations: map[agw.TerminationID]*agw.Termination{}}
	for i, t := range ts {
		c.Terminations[t.ID] = &agw.Termination{ID: t.ID, Local: netip.MustParseAddrPort("127.0.3.50:" + strconv.Itoa(40000+2*i))}
	}
	return c, nil
}

func (r *recordingTrGW) Modify(_ context.Context, _ string, t agw.TerminationID, change agw.TerminationRequest) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.remote[t] = change.Remote
	r.modifies[t] = append(r.modifies[t], change.Remote)
	return nil
}

func (r *recordingTrGW) Subtract(context.Context, string) error { return nil }

func (r *recordingTrGW) Audit(_ context.Context, id string) (agw.Context, error) {
	return agw.Context{ID: id}, nil
}

// sends is where each side's termination was last told to send.
func (r *recordingTrGW) sends() map[Side]netip.AddrPort {
	r.mu.Lock()
	defer r.mu.Unlock()
	return map[Side]netip.AddrPort{CoreSide: r.remote[agw.Core], PeerSide: r.remote[agw.Access]}
}

// told is every address that the termination of side s was told to send
// to, in order.
func (r *recordingTrGW) told(s Side) []netip.AddrPort {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]netip.AddrPort(nil), r.modifies[terminations[s]]...)
}

var (
	callerMedia = netip.MustParseAddrPort("192.0.2.10:4000")
	calleeMedia = netip.MustParseAddrPort("198.51.100.20:6000")
)

// interleavedCall is a call of the IBCF whose INVITE offered
// callerMedia and whose 200 answered calleeMedia, both through trgw. The
// SDP of the INVITE goes through the TrGW in a copy, as the IBCF takes it
// (crossing.req), so that the INVITE that the 200 answers still offers
// callerMedia, as the one of the caller does.
func interleavedCall(t *testing.T) (*call, *recordingTrGW) {
	t.Helper()
	trgw := &recordingTrGW{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	b := &IBCF{trgw: trgw, store: NewMemoryStore(), log: log}
	border := interconnect.Border{Peer: interconnect.Profile{Name: "peer-b", Transports: []sip.Transport{sip.UDP}}}
	c := &call{b: b, crossing: &crossing{direction: interconnect.Exit, border: border, log: log}}
	invite := withSDP(&sip.Message{Method: sip.INVITE}, "1", callerMedia)
	invite.Set("CSeq", "1 INVITE")
	if err := c.throughTrGW(invite.Clone(), interconnect.Exit); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Response(withSDP(response(invite, 200), "2", calleeMedia), invite, b2bua.ToCaller); !ok {
		t.Fatal("the 200 of the INVITE did not cross")
	}
	if got := trgw.sends(); got[CoreSide] != callerMedia || got[PeerSide] != calleeMedia {
		t.Fatalf("the TrGW sends to %v for the INVITE, want %v and %v", got, callerMedia, calleeMedia)
	}
	if want := map[Side]netip.AddrPort{CoreSide: callerMedia, PeerSide: calleeMedia}; !maps.Equal(c.agreed, want) {
		t.Fatalf("the call keeps %v as the offer and answer of the INVITE, want %v", c.agreed, want)
	}
	return c, trgw
}

// withSDP is m with an SDP of session at media.
func withSDP(m *sip.Message, session string, media netip.AddrPort) *sip.Message {
	m.Set("Content-Type", "application/sdp")
	m.Body = sdp.Offer(session, media).Bytes()
	return m
}

// response is a response with status to req.
func response(req *sip.Message, status int) *sip.Message {
	resp := &sip.Message{StatusCode: status}
	resp.Set("CSeq", req.Get("CSeq"))
	return resp
}

// reliable is resp sent reliably, with rseq (RFC 3262 3).
func reliable(resp *sip.Message, rseq int) *sip.Message {
	resp.Set("Require", sip.Option100rel)
	resp.Set("RSeq", strconv.Itoa(rseq))
	return resp
}

// request is a request within the dialog with method and the CSeq
// number cseq.
func request(method sip.Method, cseq int) *sip.Message {
	m := &sip.Message{Method: method}
	m.Set("CSeq", strconv.Itoa(cseq)+" "+string(method))
	return m
}

func crossRequest(t *testing.T, c *call, req *sip.Message, d b2bua.Direction) {
	t.Helper()
	if _, refusal := c.Request(req, d); refusal != nil {
		t.Fatalf("the %s was refused with %d", req.Method, refusal.Status)
	}
}

func crossResponse(t *testing.T, c *call, resp, req *sip.Message, d b2bua.Direction) {
	t.Helper()
	if _, ok := c.Response(resp, req, d); !ok {
		t.Fatalf("the %d to the %s was held back", resp.StatusCode, req.Method)
	}
}

// TestUPDATEThatCrossedTheAnswerOfAReINVITEAndFailsKeepsThatAnswer: the
// caller offers a new port in a re-INVITE. The callee sends its 200 with
// the answer, and then an UPDATE with an offer of its own, which overtake
// each other on the way: the UPDATE passes the IBCF first, and the 200
// after it, so the re-INVITE is answered while the UPDATE of the callee
// is still pending. The caller then turns that UPDATE down with 491, as
// RFC 6337 4.1 (Figure 8) has it do. The 491 leaves the session as if
// the UPDATE had not been sent (RFC 3311 5.3): the re-INVITE and its 200
// are the last offer and answer, so the peer termination sends where
// that 200 said.
func TestUPDATEThatCrossedTheAnswerOfAReINVITEAndFailsKeepsThatAnswer(t *testing.T) {
	c, trgw := interleavedCall(t)
	moved := netip.MustParseAddrPort("192.0.2.10:4002")
	answered := netip.MustParseAddrPort("198.51.100.20:6002")
	offered := netip.MustParseAddrPort("198.51.100.20:6004")

	reinvite := withSDP(request(sip.INVITE, 2), "3", moved)
	crossRequest(t, c, reinvite, b2bua.ToCallee)
	update := withSDP(request(sip.UPDATE, 1), "4", offered)
	crossRequest(t, c, update, b2bua.ToCaller)
	crossResponse(t, c, withSDP(response(reinvite, 200), "4", answered), reinvite, b2bua.ToCaller)
	if _, ok := c.Ack(request(sip.ACK, 2), b2bua.ToCallee); !ok {
		t.Fatal("the ACK was held back")
	}
	if !c.Unanswered(update, b2bua.ToCaller) {
		t.Fatal("the IBCF releases the call after the 491")
	}

	want := map[Side]netip.AddrPort{CoreSide: moved, PeerSide: answered}
	if got := trgw.sends(); !maps.Equal(got, want) {
		t.Errorf("the TrGW sends to %v after the 491, want %v of the re-INVITE and its 200", got, want)
	}
	t.Logf("peer termination told %v, core termination told %v", trgw.told(PeerSide), trgw.told(CoreSide))
}

// TestReINVITEWithoutAnOfferThatFailsBeforeThePRACKGoesBack: the caller
// sends a re-INVITE without an offer. The callee shows an offer in a 183
// that is not reliable, then carries its offer at another port in a
// reliable 183, and ends the re-INVITE with 488 before the PRACK with
// the answer has come (RFC 3262 3 lets it). The offer got no answer, so
// no offer and answer is done (RFC 3261 13.2.1, RFC 3262 5), and nothing
// of the re-INVITE was carried out (RFC 6141 3.3): the session is as it
// was before the re-INVITE (RFC 3261 14.1). The callee has been ready to
// receive at its old address since it sent the offer (RFC 3264 8.3.1).
// So the peer termination sends where the 200 of the INVITE said again.
// Without the 183 before it, the reliable 183 alone is the same.
func TestReINVITEWithoutAnOfferThatFailsBeforeThePRACKGoesBack(t *testing.T) {
	for _, preview := range []bool{true, false} {
		t.Run("preview="+strconv.FormatBool(preview), func(t *testing.T) {
			c, trgw := interleavedCall(t)
			reinvite := request(sip.INVITE, 2)
			crossRequest(t, c, reinvite, b2bua.ToCallee)
			if preview {
				crossResponse(t, c, withSDP(response(reinvite, 183), "3", netip.MustParseAddrPort("198.51.100.20:6002")), reinvite, b2bua.ToCaller)
			}
			crossResponse(t, c, reliable(withSDP(response(reinvite, 183), "3", netip.MustParseAddrPort("198.51.100.20:6004")), 1), reinvite, b2bua.ToCaller)
			if !c.Unanswered(reinvite, b2bua.ToCallee) {
				t.Fatal("the IBCF releases the call after the 488")
			}

			want := map[Side]netip.AddrPort{CoreSide: callerMedia, PeerSide: calleeMedia}
			if got := trgw.sends(); !maps.Equal(got, want) {
				t.Errorf("the TrGW sends to %v after the 488, want %v of the INVITE and its 200", got, want)
			}
			t.Logf("peer termination told %v, core termination told %v", trgw.told(PeerSide), trgw.told(CoreSide))
		})
	}
}

// TestReINVITEWithoutAnOfferThatFailsAfterThePRACKGoesBack: as above,
// but the PRACK with the answer has passed before the 488. That offer
// and answer are done, yet the error leaves the session as it was
// before the re-INVITE (RFC 3261 14.1, RFC 6141 3.1, RFC 6337 3.4). So
// both terminations go back where the INVITE and its 200 said, from
// where the offer of the 183 and the answer of the PRACK had them send,
// and the call keeps those addresses as the last offer and answer.
func TestReINVITEWithoutAnOfferThatFailsAfterThePRACKGoesBack(t *testing.T) {
	c, trgw := interleavedCall(t)
	offer := netip.MustParseAddrPort("198.51.100.20:6004")
	answer := netip.MustParseAddrPort("192.0.2.10:4002")
	reinvite := request(sip.INVITE, 2)
	crossRequest(t, c, reinvite, b2bua.ToCallee)
	crossResponse(t, c, reliable(withSDP(response(reinvite, 183), "3", offer), 1), reinvite, b2bua.ToCaller)
	crossRequest(t, c, withSDP(prack(1, 2), "3", answer), b2bua.ToCallee)
	if got, want := trgw.sends(), (map[Side]netip.AddrPort{CoreSide: answer, PeerSide: offer}); !maps.Equal(got, want) {
		t.Fatalf("the TrGW sends to %v after the PRACK, want %v of the offer and its answer", got, want)
	}
	if !c.Unanswered(reinvite, b2bua.ToCallee) {
		t.Fatal("the IBCF releases the call after the 488")
	}

	before := map[Side]netip.AddrPort{CoreSide: callerMedia, PeerSide: calleeMedia}
	if got := trgw.sends(); !maps.Equal(got, before) {
		t.Errorf("the TrGW sends to %v after the 488, want %v of the INVITE and its 200", got, before)
	}
	if !maps.Equal(c.agreed, before) {
		t.Errorf("the call keeps %v as the last offer and answer after the 488, want %v of the INVITE and its 200", c.agreed, before)
	}
}

// TestPRACKAfterTheFailureOfItsReINVITEChangesNothing: as in
// TestReINVITEWithoutAnOfferThatFailsBeforeThePRACKGoesBack, but the
// caller had sent the PRACK with its answer before it saw the 488, and
// that PRACK reaches the hooks after the 488 has. The callee still
// processes it (RFC 3262 3), so it goes on. The 488 left the session as
// it was before the re-INVITE (RFC 3261 14.1), so its answer is none:
// the TrGW stays as the rollback left it, and the callee sees the
// address of the TrGW rather than the caller's.
func TestPRACKAfterTheFailureOfItsReINVITEChangesNothing(t *testing.T) {
	c, trgw := interleavedCall(t)
	answer := netip.MustParseAddrPort("192.0.2.10:4002")
	reinvite := request(sip.INVITE, 2)
	crossRequest(t, c, reinvite, b2bua.ToCallee)
	crossResponse(t, c, reliable(withSDP(response(reinvite, 183), "3", netip.MustParseAddrPort("198.51.100.20:6004")), 1), reinvite, b2bua.ToCaller)
	if !c.Unanswered(reinvite, b2bua.ToCallee) {
		t.Fatal("the IBCF releases the call after the 488")
	}
	told := len(trgw.told(CoreSide))

	m, refusal := c.Request(withSDP(prack(1, 2), "3", answer), b2bua.ToCallee)
	if refusal != nil {
		t.Fatalf("the PRACK was refused with %d", refusal.Status)
	}
	s, err := sdp.Parse(m.Body.Content)
	if err != nil {
		t.Fatal(err)
	}
	if got, _, _ := s.Audio(); got != c.media.local(PeerSide) {
		t.Errorf("the SDP of the PRACK names %v at the callee, want the peer termination %v", got, c.media.local(PeerSide))
	}
	if n := len(trgw.told(CoreSide)) - told; n != 0 {
		t.Errorf("the core termination was told %d changes for the PRACK, want none", n)
	}
	want := map[Side]netip.AddrPort{CoreSide: callerMedia, PeerSide: calleeMedia}
	if got := trgw.sends(); !maps.Equal(got, want) {
		t.Errorf("the TrGW sends to %v after the PRACK, want %v of the INVITE and its 200", got, want)
	}
}

// TestReINVITEAnsweredInAReliable183ThatFailsGoesBackToBeforeIt: the
// caller offers a new port in a re-INVITE, and the callee answers it at
// a new port of its own in a reliable 183, which the caller
// acknowledges. That offer and answer are done (RFC 3261 13.2.1, RFC
// 3262 5), with preconditions or without. The callee then ends the
// re-INVITE with 488, which leaves the session as it was before the
// re-INVITE (RFC 3261 14.1, RFC 6337 3.4): without preconditions the
// change counted as executed (RFC 6141 3.3), and the callee asks with
// the error to have it undone (RFC 6141 3.2). So both terminations go
// back where the INVITE and its 200 said, and the call keeps those
// addresses as the last offer and answer. In one case the callee sends
// another reliable 183 before the error, at another port: only the first
// SDP in a reliable response is the answer (RFC 6337 3.1.1), the TrGW
// takes the second one all the same, and the terminations go back from
// there.
//
// Where the change was executed, the caller then offers the session
// before the re-INVITE anew (RFC 6141 3.4), and that re-INVITE and its
// 200 leave the TrGW and the call at the same addresses.
func TestReINVITEAnsweredInAReliable183ThatFailsGoesBackToBeforeIt(t *testing.T) {
	moved := netip.MustParseAddrPort("192.0.2.10:4002")
	answered := netip.MustParseAddrPort("198.51.100.20:6002")
	later := netip.MustParseAddrPort("198.51.100.20:6004")
	before := map[Side]netip.AddrPort{CoreSide: callerMedia, PeerSide: calleeMedia}
	for _, tc := range []struct {
		name          string
		qos, repeated bool
	}{
		{name: "without preconditions"},
		{name: "with preconditions", qos: true},
		{name: "after a second reliable 183 at another port", repeated: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, trgw := interleavedCall(t)
			reinvite := withSDP(request(sip.INVITE, 2), "3", moved)
			progress := reliable(withSDP(response(reinvite, 183), "3", answered), 1)
			if tc.qos {
				reinvite.Body = withQoS(t, reinvite.Body)
				progress.Body = withQoS(t, progress.Body)
			}
			crossRequest(t, c, reinvite, b2bua.ToCallee)
			crossResponse(t, c, progress, reinvite, b2bua.ToCaller)
			crossRequest(t, c, prack(1, 2), b2bua.ToCallee)
			want := map[Side]netip.AddrPort{CoreSide: moved, PeerSide: answered}
			if tc.repeated {
				crossResponse(t, c, reliable(withSDP(response(reinvite, 183), "3", later), 2), reinvite, b2bua.ToCaller)
				crossRequest(t, c, prack(2, 2), b2bua.ToCallee)
				want[PeerSide] = later
			}
			if got := trgw.sends(); !maps.Equal(got, want) {
				t.Fatalf("the TrGW sends to %v after the 183, want %v", got, want)
			}

			if !c.Unanswered(reinvite, b2bua.ToCallee) {
				t.Fatal("the IBCF releases the call after the 488")
			}
			if got := trgw.sends(); !maps.Equal(got, before) {
				t.Errorf("the TrGW sends to %v after the 488, want %v of the INVITE and its 200", got, before)
			}
			if !maps.Equal(c.agreed, before) {
				t.Errorf("the call keeps %v as the last offer and answer after the 488, want %v of the INVITE and its 200", c.agreed, before)
			}
			t.Logf("after the 488: peer termination told %v, core termination told %v", trgw.told(PeerSide), trgw.told(CoreSide))

			resync := withSDP(request(sip.INVITE, 3), "4", callerMedia)
			crossRequest(t, c, resync, b2bua.ToCallee)
			crossResponse(t, c, withSDP(response(resync, 200), "4", calleeMedia), resync, b2bua.ToCaller)
			if _, ok := c.Ack(request(sip.ACK, 3), b2bua.ToCallee); !ok {
				t.Fatal("the ACK of the re-INVITE that offers the session anew was held back")
			}
			if got := trgw.sends(); !maps.Equal(got, before) {
				t.Errorf("the TrGW sends to %v after the re-INVITE that offers the session anew, want %v", got, before)
			}
			if !maps.Equal(c.agreed, before) {
				t.Errorf("the call keeps %v after the re-INVITE that offers the session anew, want %v", c.agreed, before)
			}
			if len(c.requests) != 0 {
				t.Errorf("the call keeps %d requests after the re-INVITE that offers the session anew, want none", len(c.requests))
			}
		})
	}
}

// prack is the PRACK of the reliable response with rseq to the INVITE
// with the CSeq number cseq, without a body.
func prack(rseq, cseq int) *sip.Message {
	m := request(sip.PRACK, 10+rseq)
	m.Set("RAck", strconv.Itoa(rseq)+" "+strconv.Itoa(cseq)+" INVITE")
	return m
}

// withQoS is body with the segmented QoS preconditions of a VoLTE UE
// that answers (TS 24.229 6.1.3, RFC 3312 5.2).
func withQoS(t *testing.T, body []byte) []byte {
	t.Helper()
	s, err := sdp.Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	s.AudioMedia().SetPreconditions(precondition.NewSegmented(precondition.Terminating, precondition.Mandatory, precondition.Optional).Offer())
	return s.Bytes()
}

// TestReINVITEAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt:
// the caller offers in a re-INVITE, and the callee answers with
// preconditions in a reliable 183, which the caller acknowledges; in two
// cases neither has preconditions. Before
// the re-INVITE has its final response, one side sends an UPDATE whose
// offer the other side answers in its 200: the UPDATE of a side that
// moves its media again, or the one of the caller that tells that the
// preconditions of its side are met (RFC 3312 7). The callee then ends
// the re-INVITE with 580. The caller then has the session as it was
// before the re-INVITE, though offers and answers were done in between
// (RFC 3261 14.1, RFC 6337 3.4, RFC 6141 3.1): an UPDATE with
// preconditions has executed nothing (RFC 6141 3.3), and after one
// without them the caller offers that session anew (RFC 6141 3.4). So
// each termination goes back where the INVITE and its 200 said,
// whichever request moved it, and the call keeps those addresses as the
// last offer and answer.
func TestReINVITEAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt(t *testing.T) {
	moved := netip.MustParseAddrPort("192.0.2.10:4002")
	answered := netip.MustParseAddrPort("198.51.100.20:6002")
	callerAgain := netip.MustParseAddrPort("192.0.2.10:4020")
	calleeAgain := netip.MustParseAddrPort("198.51.100.20:6020")
	for _, tc := range []struct {
		name string
		// offer and answer are where the re-INVITE and the answer of its
		// 183 have the caller and the callee take their media.
		offer, answer netip.AddrPort
		// fromCaller is set for an UPDATE of the caller, and of the callee
		// otherwise. updateOffer and updateAnswer are where its offer and
		// the answer in its 200 have the side that sends it and the other
		// side take theirs. qos sets preconditions on its offer.
		fromCaller                bool
		updateOffer, updateAnswer netip.AddrPort
		qos                       bool
		// plain leaves the preconditions off the re-INVITE and its 183.
		plain bool
	}{
		{name: "UPDATE of the callee moves both sides",
			offer: moved, answer: answered, updateOffer: calleeAgain, updateAnswer: callerAgain},
		{name: "UPDATE of the caller moves both sides", fromCaller: true,
			offer: moved, answer: answered, updateOffer: callerAgain, updateAnswer: calleeAgain},
		{name: "UPDATE of the callee moves both sides, without preconditions", plain: true,
			offer: moved, answer: answered, updateOffer: calleeAgain, updateAnswer: callerAgain},
		{name: "UPDATE of the caller moves both sides, without preconditions", fromCaller: true, plain: true,
			offer: moved, answer: answered, updateOffer: callerAgain, updateAnswer: calleeAgain},
		{name: "UPDATE of the callee moves the side that the re-INVITE left",
			offer: moved, answer: calleeMedia, updateOffer: calleeAgain, updateAnswer: moved},
		{name: "UPDATE of the caller moves the side that the re-INVITE left", fromCaller: true,
			offer: callerMedia, answer: answered, updateOffer: callerAgain, updateAnswer: answered},
		{name: "UPDATE of the caller confirms the preconditions", fromCaller: true,
			offer: moved, answer: answered, updateOffer: moved, updateAnswer: answered, qos: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, trgw := interleavedCall(t)
			reinvite := withSDP(request(sip.INVITE, 2), "3", tc.offer)
			progress := reliable(withSDP(response(reinvite, 183), "3", tc.answer), 1)
			if !tc.plain {
				reinvite.Body = withQoS(t, reinvite.Body)
				progress.Body = withQoS(t, progress.Body)
			}
			crossRequest(t, c, reinvite, b2bua.ToCallee)
			crossResponse(t, c, progress, reinvite, b2bua.ToCaller)
			crossRequest(t, c, prack(1, 2), b2bua.ToCallee)

			toOffer, toAnswer := b2bua.ToCaller, b2bua.ToCallee
			updated := map[Side]netip.AddrPort{CoreSide: tc.updateAnswer, PeerSide: tc.updateOffer}
			if tc.fromCaller {
				toOffer, toAnswer = b2bua.ToCallee, b2bua.ToCaller
				updated = map[Side]netip.AddrPort{CoreSide: tc.updateOffer, PeerSide: tc.updateAnswer}
			}
			update := withSDP(request(sip.UPDATE, 3), "4", tc.updateOffer)
			if tc.qos {
				update.Body = withQoS(t, update.Body)
			}
			crossRequest(t, c, update, toOffer)
			crossResponse(t, c, withSDP(response(update, 200), "4", tc.updateAnswer), update, toAnswer)
			if got := trgw.sends(); !maps.Equal(got, updated) {
				t.Fatalf("the TrGW sends to %v after the UPDATE, want %v of its offer and answer", got, updated)
			}

			if !c.Unanswered(reinvite, b2bua.ToCallee) {
				t.Fatal("the IBCF releases the call after the 580")
			}
			before := map[Side]netip.AddrPort{CoreSide: callerMedia, PeerSide: calleeMedia}
			if got := trgw.sends(); !maps.Equal(got, before) {
				t.Errorf("the TrGW sends to %v after the 580, want %v of the INVITE and its 200", got, before)
			}
			if !maps.Equal(c.agreed, before) {
				t.Errorf("the call keeps %v as the last offer and answer after the 580, want %v of the INVITE and its 200", c.agreed, before)
			}
			t.Logf("peer termination told %v, core termination told %v", trgw.told(PeerSide), trgw.told(CoreSide))
		})
	}
}

// TestUPDATEAnsweredAfterTheErrorOfItsReINVITE: as
// TestReINVITEAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt,
// with or without preconditions, or with a re-INVITE without an offer
// whose offer in a reliable 183 the PRACK of the caller has answered,
// but the 580 of the callee reaches the hooks while the UPDATE still
// waits for its final response: the callee sent its UPDATE and then
// failed the re-INVITE, or the 580 crossed the UPDATE of the caller. The
// UPDATE had done no offer and answer (RFC 3264 4), so the error has
// none of it to undo. The termination facing the side that sent the
// UPDATE keeps sending where its offer said, where that side is ready to
// receive since it offered (RFC 3264 8.3.1), and the other termination
// and the call go back to the INVITE and its 200. The
// 200 of the UPDATE then completes an offer and answer after the
// re-INVITE has ended, and both terminations and the call take its
// media. A 488 to the UPDATE instead leaves the session that the 580
// left (RFC 3311 5.3): the termination facing the side that sent the
// UPDATE goes back to the INVITE and its 200 too.
func TestUPDATEAnsweredAfterTheErrorOfItsReINVITE(t *testing.T) {
	moved := netip.MustParseAddrPort("192.0.2.10:4002")
	answered := netip.MustParseAddrPort("198.51.100.20:6002")
	callerAgain := netip.MustParseAddrPort("192.0.2.10:4020")
	calleeAgain := netip.MustParseAddrPort("198.51.100.20:6020")
	before := map[Side]netip.AddrPort{CoreSide: callerMedia, PeerSide: calleeMedia}
	for _, fromCaller := range []bool{false, true} {
		for _, reinvite := range []string{"preconditions", "plain", "without an offer"} {
			for _, status := range []int{200, 488} {
				t.Run("fromCaller="+strconv.FormatBool(fromCaller)+"/"+reinvite+"/"+strconv.Itoa(status), func(t *testing.T) {
					c, trgw := interleavedCall(t)
					var invite *sip.Message
					if reinvite == "without an offer" {
						invite = request(sip.INVITE, 2)
						crossRequest(t, c, invite, b2bua.ToCallee)
						crossResponse(t, c, reliable(withSDP(response(invite, 183), "3", answered), 1), invite, b2bua.ToCaller)
						crossRequest(t, c, withSDP(prack(1, 2), "3", moved), b2bua.ToCallee)
					} else {
						invite = withSDP(request(sip.INVITE, 2), "3", moved)
						progress := reliable(withSDP(response(invite, 183), "3", answered), 1)
						if reinvite == "preconditions" {
							invite.Body = withQoS(t, invite.Body)
							progress.Body = withQoS(t, progress.Body)
						}
						crossRequest(t, c, invite, b2bua.ToCallee)
						crossResponse(t, c, progress, invite, b2bua.ToCaller)
						crossRequest(t, c, prack(1, 2), b2bua.ToCallee)
					}

					// offerer is the side that sends the UPDATE, and answerer the
					// other one.
					offerer, answerer, toOffer, toAnswer := PeerSide, CoreSide, b2bua.ToCaller, b2bua.ToCallee
					offer, answer := calleeAgain, callerAgain
					if fromCaller {
						offerer, answerer, toOffer, toAnswer = CoreSide, PeerSide, b2bua.ToCallee, b2bua.ToCaller
						offer, answer = callerAgain, calleeAgain
					}
					update := withSDP(request(sip.UPDATE, 3), "4", offer)
					crossRequest(t, c, update, toOffer)
					if got := trgw.sends()[offerer]; got != offer {
						t.Fatalf("the %s termination sends to %v for the offer of the UPDATE, want %v", offerer, got, offer)
					}
					toOfferer := len(trgw.told(offerer))

					if !c.Unanswered(invite, b2bua.ToCallee) {
						t.Fatal("the IBCF releases the call after the 580")
					}
					if changes := trgw.told(offerer)[toOfferer:]; len(changes) != 0 {
						t.Errorf("the %s termination was told %v for the 580, want nothing: it sends where the offer of the UPDATE said", offerer, changes)
					}
					if got := trgw.sends()[answerer]; got != before[answerer] {
						t.Errorf("the %s termination sends to %v after the 580, want %v of the INVITE and its 200", answerer, got, before[answerer])
					}
					if !maps.Equal(c.agreed, before) {
						t.Errorf("the call keeps %v as the last offer and answer after the 580, want %v of the INVITE and its 200", c.agreed, before)
					}

					want := before
					if status == 200 {
						crossResponse(t, c, withSDP(response(update, 200), "4", answer), update, toAnswer)
						want = map[Side]netip.AddrPort{offerer: offer, answerer: answer}
					} else if !c.Unanswered(update, toOffer) {
						t.Fatalf("the IBCF releases the call after the %d of the UPDATE", status)
					}
					if got := trgw.sends(); !maps.Equal(got, want) {
						t.Errorf("the TrGW sends to %v after the %d of the UPDATE, want %v", got, status, want)
					}
					if !maps.Equal(c.agreed, want) {
						t.Errorf("the call keeps %v as the last offer and answer after the %d of the UPDATE, want %v", c.agreed, status, want)
					}
					t.Logf("peer termination told %v, core termination told %v", trgw.told(PeerSide), trgw.told(CoreSide))
				})
			}
		}
	}
}
