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
// where it sends then, whichever request moved it there. A termination
// that sends for the offer of another request that has no answer yet
// stays, whatever Rollback names: that offer is no offer and answer yet,
// and its answer or its failure moves the termination later.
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
	// Answered is a request whose answer a 2xx or a reliable provisional
	// response has carried, or a re-INVITE without an offer whose offer
	// the PRACK has answered. The offer and answer are done. When an error
	// response comes all the same, it takes the session back to that
	// before the re-INVITE (Rollback): that holds with preconditions or
	// without, whether the change counts as executed or not (RFC 6141
	// 3.2, 3.3).
	Answered
)

func (a Answer) String() string {
	return [...]string{"Unanswered", "Previewed", "Offered", "Answered"}[a]
}

// Response is the kind of a response to the request, a provisional
// response or a 2xx, whose session description the relay has taken.
type Response uint8

const (
	// Unreliable is a provisional response that is not reliable, which
	// may show the answer before the response that carries it (RFC 3261
	// 13.2.1).
	Unreliable Response = iota
	// Reliable is a reliable provisional response.
	Reliable
	// Success is a 2xx.
	Success
)

func (r Response) String() string {
	return [...]string{"Unreliable", "Reliable", "Success"}[r]
}

// ResponseOf is the kind of resp, a provisional response or a 2xx.
func ResponseOf(resp *sip.Message) Response {
	switch {
	case resp.StatusCode/100 == 2:
		return Success
	case !sip.ReliableNonFailure(resp):
		return Unreliable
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
// takes it as the first one when it differs (RFC 6337 3.1.1). Only a
// 2xx moves on a request that is Offered: the request has succeeded,
// and the change with it.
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
	return a == Offered || a == Answered
}

// Rollback is what the IMS-ALG puts back when a request within a dialog
// ends with a final response other than 2xx, or with none. The session
// is then as it was before the request (RFC 3261 14.1, RFC 3311 5.3),
// and the IMS-ALG follows that session: each termination that the
// request moved away from where the last offer and answer that are done
// said is to send there again.
type Rollback struct {
	// FacingUAC is set when the termination that faces the UAC of the
	// request goes back: the IMS-ALG told it where the offer of the
	// request says when it passed that offer on, or, for a re-INVITE
	// without an offer, where the answer in the PRACK says.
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
	// An error response to a re-INVITE leaves no state changed by the
	// re-INVITE or by any transaction within it (RFC 6141 3.1), and the
	// session parameters are those before it, though offers and answers
	// were done in between and media has flowed with them (RFC 3261 14.1,
	// RFC 6337 3.4). The UAS that sends that error after it executed a
	// change asks with it to have the change undone (RFC 6141 3.2), and
	// the UAC that gets it takes the session before the re-INVITE again
	// (RFC 6141 3.7). That is the session that the IMS-ALG follows once
	// the error has passed it: it puts the relay there, also each
	// termination that only another request within the re-INVITE, such as
	// an UPDATE, moved.
	//
	// The offer of such a request that has no answer yet when the error
	// passes is the exception. It has done no offer and answer (RFC 3264
	// 4), so the error has none of it to undo, and the party that sent it
	// is ready to receive where it says as well as where the last offer
	// and answer said (RFC 3264 8.3.1). The termination that sends for it
	// stays, so that the relay follows the record when the 2xx of that
	// request then completes an offer and answer after the re-INVITE.
	// RFC 6141 3.5 leaves such a crossing of an UPDATE and an error
	// response to the UAC's new offer of RFC 6141 3.4, and says nothing
	// of the UPDATE itself. Letting it stand is the choice of this
	// package: a party may as well take the UPDATE as gone with the
	// re-INVITE, and the new offer brings the two parties to one view
	// again.
	//
	// Whether the UAS has gone back there too, the IMS-ALG cannot tell. One that follows RFC 6141 3.3 sends a 2xx rather
	// than the error after a change that it executed; one that does not,
	// or messages that crossed, can leave the UAS on other parameters. So
	// after an executed change the UAC offers the session before the
	// re-INVITE anew, and both hold one view of it again (RFC 6141 3.4):
	// that offer goes through the relay as any other.
	Undo bool
}

// Rollback is what goes back after the request gets no 2xx: a request
// with an offer of its own when offerInRequest is set, and a re-INVITE
// without one otherwise, whose offer comes in a response. Until the
// PRACK has answered that offer, it is no offer and answer, and only the
// termination that the response moved goes back. Once the PRACK has
// answered it, the offer and answer are done and go back as those of a
// request that offers do.
func (a Answer) Rollback(offerInRequest bool) Rollback {
	switch {
	case a == Answered:
		return Rollback{FacingUAC: true, FacingUAS: true, Undo: true}
	case !offerInRequest:
		return Rollback{FacingUAS: a == Previewed || a == Offered}
	}
	return Rollback{FacingUAC: true, FacingUAS: a != Unanswered}
}
