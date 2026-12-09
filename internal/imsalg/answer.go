// Package imsalg holds what an IMS-ALG (TS 24.229 6.7.1, 6.7.2) decides
// about a request within a dialog whose session description it puts
// through its media relay: how far the answer to its offer has come
// (Answer, moved on by Next and AnswerInPRACK), and what goes back when
// the request then gets no 2xx (Rollback). Where each termination sends,
// the record of the dialog, the PCRF and the requests to the relay stay
// with each node. Like the offer/answer table of package sip, nothing
// here touches the network.
//
// The P-CSCF and the IBCF each keep an Answer for each such request, and
// move it as the responses pass, and the PRACK that answers an offer in
// one of them. Rollback names the terminations that the failed request
// moved. Each node then has them send where the last offer and answer
// that are done say, as the node holds them when the request fails:
// another request may have done an offer and answer in the meantime.
// When Rollback undoes the offer and answer of the request, those of the
// other requests within it go too, and each termination goes back from
// where it sends then, whichever request moved it there.
package imsalg

import "github.com/yuu-biz/ims-practice/internal/sip"

// Answer is how far the answer to the offer of one request within a
// dialog has come, from the responses whose session description the
// relay has taken. For a re-INVITE without an offer, it is how far the
// offer has come that a response to it carries, which the ACK or the
// PRACK then answers (RFC 3261 14.1, RFC 3262 5).
type Answer uint8

const (
	// Unanswered is a request that no response with a session
	// description has passed yet.
	Unanswered Answer = iota
	// Previewed is a request whose answer only a provisional response
	// that is not reliable has shown. That is no answer (RFC 3261
	// 13.2.1): the session is still that of the last offer and answer,
	// though the relay sends where the response said, so that early media
	// passes.
	Previewed
	// Offered is a re-INVITE without an offer whose offer a reliable
	// provisional response has carried, while the PRACK of that response
	// has not yet brought the answer (RFC 3262 5). No offer and answer is
	// done, so nothing of the change is executed (RFC 6141 3.3), and an
	// error response leaves the session as it was (RFC 3261 14.1). The
	// UAS, which offered, has been ready to receive at its old address as
	// well as the new one since it sent the offer (RFC 3264 8.3.1), so
	// sending there again takes nothing from it.
	Offered
	// Answered is a request whose answer a 2xx, or a reliable provisional
	// response without preconditions, has carried, or a re-INVITE without
	// an offer whose offer the PRACK has answered. The offer and answer
	// are done, and the change counts as executed (RFC 6141 3.3), so a
	// UAS that follows that clause answers the re-INVITE with a 2xx. When
	// an error response comes all the same, the UAC takes the session
	// before the re-INVITE again (RFC 3261 14.1, RFC 6337 3.4) and offers
	// it anew (RFC 6141 3.4). Rollback keeps the change until that offer
	// comes (SIMPLIFIED there).
	Answered
	// Ready is a request whose answer a reliable provisional response
	// with preconditions has carried. The offer and answer are done, but
	// they only make the new media ready to be used (RFC 6141 3.3): until
	// a 2xx comes, an error response says that the UAS executed nothing.
	Ready
)

func (a Answer) String() string {
	return [...]string{"Unanswered", "Previewed", "Offered", "Answered", "Ready"}[a]
}

// Response is the kind of a response to the request, a provisional
// response or a 2xx, whose session description the relay has taken.
type Response uint8

const (
	// Unreliable is a provisional response that is not reliable, which
	// may show the answer before the response that carries it (RFC 3261
	// 13.2.1).
	Unreliable Response = iota
	// Reliable is a reliable provisional response whose session
	// description sets no precondition.
	Reliable
	// ReliableWithPreconditions is a reliable provisional response whose
	// session description sets a precondition.
	ReliableWithPreconditions
	// Success is a 2xx.
	Success
)

func (r Response) String() string {
	return [...]string{"Unreliable", "Reliable", "Reliable with preconditions", "Success"}[r]
}

// ResponseOf is the kind of resp, a provisional response or a 2xx.
// preconditions is whether its session description sets a precondition,
// which the node tells from the SDP that it reads.
func ResponseOf(resp *sip.Message, preconditions bool) Response {
	switch {
	case resp.StatusCode/100 == 2:
		return Success
	case !sip.ReliableNonFailure(resp):
		return Unreliable
	case preconditions:
		return ReliableWithPreconditions
	}
	return Reliable
}

// Next is how far the answer has come once the relay has taken the
// session description of a response of kind r to a request that carried
// an offer when offerInRequest is set, or to a re-INVITE without one.
// Each node calls it on each such response. Only a reliable non-failure
// response carries the answer, or the offer of a re-INVITE without one
// (RFC 3261 13.2.1). Once one has, the session description of a later
// response repeats it (Done): the UAC ignores that description, and
// takes it as the first one when it differs (RFC 6337 3.1.1), so
// preconditions in it make nothing Ready. Only a 2xx moves on a request
// that is Ready or Offered: the request has succeeded, and the change
// with it.
func (a Answer) Next(r Response, offerInRequest bool) Answer {
	switch {
	case r == Success:
		return Answered
	case a.Done():
		return a
	case r == Unreliable:
		return Previewed
	case !offerInRequest:
		return Offered
	case r == ReliableWithPreconditions:
		return Ready
	}
	return Answered
}

// AnswerInPRACK is how far the offer of a re-INVITE without one has come
// once the PRACK of the reliable provisional response that carried it
// has brought the answer (RFC 3262 5): the offer and answer are done.
// Each node calls it when that PRACK passes.
func (a Answer) AnswerInPRACK() Answer {
	if a == Offered {
		return Answered
	}
	return a
}

// Done reports whether a reliable non-failure response has carried the
// answer, or the offer of a re-INVITE without one (RFC 3261 13.2.1). A
// later response repeats it, as a 2xx after a reliable provisional
// response, or a response that comes again, does. The P-CSCF asks it to
// tell such a response from the one that carries the answer or the
// offer.
func (a Answer) Done() bool {
	return a == Offered || a == Answered || a == Ready
}

// Rollback is what the IMS-ALG puts back when a request within a dialog
// ends with a final response other than 2xx, or with none. The session
// is then as it was before the request (RFC 3261 14.1, RFC 3311 5.3), so
// each party takes its media where the last offer and answer that are
// done said, and each termination that the request moved away from there
// is to send there again.
type Rollback struct {
	// FacingUAC is set when the termination that faces the UAC of the
	// request goes back: the IMS-ALG told it where the offer of the
	// request says when it passed that offer on.
	FacingUAC bool
	// FacingUAS is set when the termination that faces the UAS of the
	// request goes back: the session description of a response told it
	// where that response says.
	FacingUAS bool
	// Undo is set when the offer and answer of the request, which are
	// done, count for nothing: the last offer and answer are again those
	// before the request, and what the IMS-ALG keeps of them, such as the
	// media that the PCRF has authorised, goes back there.
	//
	// The offers and answers that another request within the re-INVITE,
	// such as an UPDATE, has done since go too. After the error the UAC
	// has the session parameters before the re-INVITE again, though
	// offers and answers were done in between (RFC 3261 14.1, RFC 6337
	// 3.4, RFC 6141 3.1). When a change had been executed, it then sends
	// a new offer as close to them as it can, so that both parties have
	// one view of the session (RFC 6141 3.4, RFC 6337 3.4), and that offer
	// goes through the relay as any other. So each termination goes back
	// from where it sends when the request fails, also one that only that
	// other request moved. An UPDATE whose offer and answer came with
	// preconditions, such as the one that tells that the resources are
	// reserved (RFC 3312 7), executes nothing either (RFC 6141 3.3), and
	// the error says what both parties hold. One without preconditions
	// has executed a change (the same clause), and a UAS that follows that
	// clause would have sent a 2xx: the error comes from a UAS that does
	// not, or after messages that crossed (RFC 6141 3.4, 3.7).
	Undo bool
}

// Rollback is what goes back after the request gets no 2xx: a request
// with an offer of its own when offerInRequest is set, and a re-INVITE
// without one otherwise, whose offer comes in a response.
//
// SIMPLIFIED: RFC 6141 3.3. With preconditions, the change also counts
// as executed once a party has sent or received media with the new
// parameters, or once an offer and answer without preconditions are done
// in another request within the re-INVITE, such as an UPDATE. Answer has
// no input for either: the IMS-ALG does not ask the relay whether such
// media has passed, and does not look at the other requests within the
// re-INVITE. So a Ready request is undone after the error as one that
// executed nothing, also when such an UPDATE has executed the change,
// rather than kept as an Answered one is. The UAC takes the session
// before the re-INVITE again either way (Undo). Nor does it take back the offer that a re-INVITE without one
// gets in a reliable provisional response, and the answer in its PRACK,
// when they came with preconditions: once the PRACK has answered that
// offer, the request is Answered and puts nothing back.
//
// SIMPLIFIED: RFC 6141 3.4. An Answered request puts nothing back when
// it fails. A UAS that follows RFC 6141 3.3 answers such a re-INVITE
// with a 2xx, so an error response comes from one that does not, or
// after messages that crossed (RFC 6141 3.7). The UAC then takes the
// session before the re-INVITE again (RFC 3261 14.1, RFC 6337 3.4) and
// offers it anew, as close to it as it can. The relay keeps sending
// each party's media where the answer said, and what the IMS-ALG keeps
// of that answer, such as the media that the PCRF has authorised, stays,
// until that offer passes and moves them as any other.
func (a Answer) Rollback(offerInRequest bool) Rollback {
	switch {
	case a == Answered:
		// The change is executed, and stays until the UAC offers anew.
		return Rollback{}
	case !offerInRequest:
		// Only the session description of a response has moved the relay,
		// and no offer and answer is done.
		return Rollback{FacingUAS: a == Previewed || a == Offered}
	}
	return Rollback{FacingUAC: true, FacingUAS: a != Unanswered, Undo: a == Ready}
}
