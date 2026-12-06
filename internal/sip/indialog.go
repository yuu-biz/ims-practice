package sip

import (
	"errors"
	"fmt"
	"sync"
)

// This file holds what a UA does within a dialog besides the BYE: the
// requests that the user of a call sends, and the requests of the peer
// that the user answers.

// inviteProgress tells which INVITE transaction is in progress within
// a dialog: the INVITE that created it, or a re-INVITE. RFC 3261 14.1
// forbids a UA to send an INVITE while there is one, and 14.2 tells how
// to answer one that comes all the same.
type inviteProgress int

const (
	noInvite inviteProgress = iota
	// inviteSent is an INVITE of this UA that has no final response.
	inviteSent
	// inviteReceived is an INVITE of the peer that has no final
	// response. Once its 2xx is sent the peer may send the next INVITE
	// (14.1), even before the ACK, which takes its own path.
	inviteReceived
)

// InDialogRequest is a request of the peer within a dialog that the
// user of the call answers, with Accept or Reject: a re-INVITE, which
// may get provisional responses with Progress first, an UPDATE, a PRACK
// with a session description (any PRACK, after RelayPRACK), or a
// request of a method that the UA does not handle by itself, such as
// INFO or REFER. The UA has checked that it is in order (RFC 3261
// 12.2.2), and that an offer in it does not cross another offer.
type InDialogRequest struct {
	// Request is the request as received.
	Request *Message
	// Offer tells that the body of Request is an offer. The user gives
	// the answer to Accept.
	Offer bool
	// Arrival is the place of the request among those of the call that
	// the UA hands to the user: 1 for the first, and one up for each
	// after it, in the order in which the UA took them. That is the
	// order of their CSeq numbers within a dialog (RFC 3261 12.2.2). The
	// UA hands each request to a goroutine of its own, so one that came
	// later may run first; a B2BUA that relays the requests to its other
	// leg uses Arrival to send them on in the order they came. A request
	// that the UA answers itself, such as one out of order, takes no
	// number.
	Arrival uint64

	d  *CallDialog
	st *ServerTransaction
	// dialog is the dialog state that the request came in. The
	// CallDialog of a UAS gets a new one when a 199 ends its early
	// dialog.
	dialog *Dialog
	// target is the URI of the Contact of a target refresh request while
	// it has not taken hold, which an error response to the request
	// takes back (dropTarget). It is empty for any other request, and
	// once the target holds whatever the final response (RFC 6141 4.6):
	// after a reliable provisional response or a 2xx to the request
	// (holdTarget), or a request of this UA within the dialog
	// (targetUsed).
	target string
	// answered tells that the request has its final response, and ended
	// that a BYE in the dialog is what answered it (endPending). Both are
	// guarded by the mu of the call.
	answered bool
	ended    bool

	// For a re-INVITE: cseq is its CSeq number, by which the ACK for
	// its 2xx is found. settled is closed with its final response, and
	// acked when the ACK has come, which is then in ack.
	cseq    uint32
	settled chan struct{}
	acked   chan struct{}
	ack     *Message
	// provisionals are the responses of the re-INVITE before its final
	// one (Progress). described tells that a reliable one has carried
	// its session description: the answer to its offer, or the offer
	// when it had none (RFC 3262 5); it is guarded by the mu of the call.
	provisionals
	described bool

	// session is what the UA answers to the session timer of a re-INVITE
	// or UPDATE within the confirmed dialog; nil for any other request.
	session *SessionTimerAnswer
}

// Dialog is the dialog that the request came in.
func (r *InDialogRequest) Dialog() *CallDialog { return r.d }

// Accept answers the request with 200 (OK). body and headers go into
// the 200; when the request carried an offer, body is the answer.
//
// For a re-INVITE, Accept returns the ACK. The UA sends the 200 again
// until the ACK arrives, and ends the call with a BYE when none comes
// within 64*T1; Accept then returns ErrNoACK (RFC 3261 14.2). A
// re-INVITE without an offer asks for one: body is then the offer, and
// the ACK carries the answer. When a reliable provisional response has
// carried the session description already, body may be empty (RFC
// 3262 5). While a reliable provisional response with a session
// description waits for its PRACK, Accept waits for that PRACK: the 2xx
// must not pass it (RFC 3262 3). For any other request the returned
// message is nil.
//
// A BYE in the dialog, in either direction, answers the request with
// 487 before the user of the call gets to it (RFC 3261 15.1.2). Accept
// then sends nothing and returns ErrCallEnded.
func (r *InDialogRequest) Accept(body Body, headers ...HeaderField) (*Message, error) {
	if r.Request.Method == INVITE {
		return r.acceptReInvite(body, headers)
	}
	resp := NewResponse(r.Request, 200, "")
	if r.Request.Method == UPDATE {
		// The 2xx to a target refresh request carries the Contact that
		// the peer sends its next requests to (RFC 3261 12.2.1.2).
		resp.Add("Contact", r.d.c.contactValue())
	}
	if r.session != nil {
		addHeaders(resp, r.session.Headers)
	}
	addHeaders(resp, headers)
	body.addTo(resp)
	if r.Offer && len(body.Content) == 0 {
		return nil, ErrNoAnswer
	}
	return nil, r.respond(resp, true)
}

// ErrNoAnswer is what Accept returns for a request with an offer when
// it gets no body: the 2xx has to carry the answer (RFC 3311 5.2).
var ErrNoAnswer = errors.New("sip: the 2xx to a request with an offer needs the answer")

// Reject answers the request with a final response from 300 to 699,
// such as 488 (Not Acceptable Here) for an offer that the user cannot
// take. The session stays as it was before the request, and the dialog
// as if the request had not come: a target refresh request that the
// peer sent after it still counts. Only a remote target that has taken
// hold already stays: after a reliable provisional response, or after a
// request of this UA within the dialog, which went to it (RFC 6141
// 4.6). Reject does not wait for
// the PRACK of a reliable provisional response to a re-INVITE, as a
// final response other than 2xx may pass one (RFC 3262 3); a Progress
// that waits for that PRACK then returns ErrRequestAnswered. Like
// Accept, Reject sends nothing and returns ErrCallEnded once a BYE has
// answered the request with 487.
func (r *InDialogRequest) Reject(code int, headers ...HeaderField) error {
	if code < 300 || code > 699 {
		return fmt.Errorf("sip: %d is not a final response that Reject can send", code)
	}
	resp := NewResponse(r.Request, code, "")
	addHeaders(resp, headers)
	return r.respond(resp, false)
}

// ErrRequestAnswered is what Accept and Reject return once the request
// has its final response.
var ErrRequestAnswered = errors.New("sip: the request has its final response already")

// answerable reports why the user of the call can no longer answer the
// request: it has its final response already, or a BYE in the dialog
// answered it with 487 (endPending). c.mu is held.
func (r *InDialogRequest) answerable() error {
	switch {
	case r.ended:
		return ErrCallEnded
	case r.answered:
		return ErrRequestAnswered
	}
	return nil
}

// respond sends the one final response of the request, and makes the
// changes of state that come with it.
func (r *InDialogRequest) respond(resp *Message, accepted bool) error {
	c := r.d.c
	c.mu.Lock()
	if err := r.answerable(); err != nil {
		c.mu.Unlock()
		return err
	}
	r.settle(resp, accepted)
	c.mu.Unlock()
	return r.st.Respond(resp)
}

// settle marks the request answered by resp and makes the changes of
// state that the response brings. accepted tells that resp is a 2xx.
// c.mu is held.
func (r *InDialogRequest) settle(resp *Message, accepted bool) {
	d := r.d
	r.answered = true
	d.removePending(r)
	if d.dialog != r.dialog {
		// The dialog of the request is gone (EarlyDialogTerminated), so
		// the response has no state left to change.
		return
	}
	if accepted {
		d.holdTarget(r)
	} else {
		d.dropTarget(r)
	}
	switch r.Request.Method {
	case UPDATE:
		d.updatePending = false
	case INVITE:
		// Only a re-INVITE that was refused or ended by a BYE comes here;
		// acceptReInvite has its own way.
		d.invite = noInvite
		d.inviteOver(r.cseq)
		close(r.settled)
	}
	switch {
	case r.described:
		// A reliable provisional response of the re-INVITE carried its
		// session description (RFC 3262 5). An offer there that has no
		// answer in a PRACK yet goes with the re-INVITE (RFC 3261 14.1).
		// An answer that went there has been taken, and an offer that
		// this UA made after the exchange, in an UPDATE, stays open.
		if r.offerRSeq > r.prackedRSeq {
			d.offerEvent(OfferRejected)
		}
	case r.Offer && accepted:
		d.offerEvent(AnswerSent)
		d.sent(BodyOf(resp))
	case r.Offer:
		d.offerEvent(OfferRejected)
	}
	if accepted && r.session != nil {
		d.setSession(r.session.Timer)
	}
}

// holdTarget is RFC 6141 4.6 for a reliable provisional response or a
// 2xx that the UA sends to r: the Contact of r takes hold as the remote
// target. A target refresh request that came after r and has not taken
// hold yet stays the remote target, and when both take hold, the
// Contact of the later request stays, whatever the order of the answers.
// RFC 6141 names no rule for two target refresh requests that both take
// hold, and a literal reading of 4.6 would follow the order of the
// answers. Keeping the Contact of the later request is this
// implementation's choice: it is the last one that the peer sent, and
// the CSeq tells which of two requests is the newer (RFC 6141 4.8).
// c.mu is held.
func (d *CallDialog) holdTarget(r *InDialogRequest) {
	if r.target != "" {
		d.heldTarget, r.target = r.target, ""
	}
}

// dropTarget is RFC 6141 4.6 for an error response that the UA sends to
// r instead: the Contact of r does not become the remote target, which
// is then that of the other target refresh request of the peer, when it
// waits for its final response and has not taken hold yet, or else the
// target that has taken hold (heldTarget). There is at most one other:
// a re-INVITE and an UPDATE may wait at the same time, but not two of
// either (RFC 3261 14.2, RFC 3311 5.2). c.mu is held.
func (d *CallDialog) dropTarget(r *InDialogRequest) {
	if r.target == "" {
		return
	}
	r.target = ""
	if d.targetMoved() {
		return
	}
	d.dialog.RemoteTarget = d.heldTarget
	for _, p := range d.pending {
		if p.target != "" {
			d.dialog.RemoteTarget = p.target
		}
	}
}

// receiveOther takes a request of a method that the UA does not handle
// by itself, for the user of the call to answer. Without a user, the
// method is one the dialog does not take (takes).
func (d *CallDialog) receiveOther(st *ServerTransaction) {
	c := d.c
	c.mu.Lock()
	if st.Request.Method == REFER && len(st.Request.GetAll("Refer-To")) != 1 {
		// RFC 3515 2.4.2: a REFER has exactly one Refer-To.
		c.mu.Unlock()
		d.respond(st, 400)
		return
	}
	if d.inOrder(st) {
		c.handOver(&InDialogRequest{Request: st.Request, d: d, st: st, dialog: d.dialog})
	}
	c.mu.Unlock()
}

var errNoDialog = errors.New("sip: no dialog to send the request in")

// usable reports whether requests of the session can go out within the
// dialog: it exists, it has not ended, and nor has its session. c.mu is
// held.
func (d *CallDialog) usable() error {
	switch {
	case d.dialog == nil:
		return errNoDialog
	case d.dialog.State == DialogTerminated || d.sessionEnded:
		return ErrCallEnded
	}
	return nil
}

// Send sends a request within the dialog, early or confirmed, and
// returns its final response. It is for the methods that the UA has no
// method of its own for, such as INFO or REFER: a B2BUA relays what its
// one leg received to the other leg with it. Once a BYE has ended the
// session, Send sends only the SUBSCRIBEs and NOTIFYs of the
// subscriptions that the dialog lives on for (AddSubscriptionUsage).
func (d *CallDialog) Send(method Method, body Body, headers ...HeaderField) (*Message, error) {
	switch method {
	case INVITE, ACK, CANCEL, BYE, PRACK, UPDATE:
		return nil, fmt.Errorf("sip: Send cannot send %s; the call has a method of its own for it", method)
	}
	c := d.c
	c.mu.Lock()
	err := d.usable()
	if d.sessionEnded && d.dialog.State != DialogTerminated && ofSubscription(method) {
		err = nil
	}
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	req := d.newRequest(method, body, headers)
	t := d.takeTurn()
	c.mu.Unlock()
	return d.roundTrip(req, t)
}

// newRequest builds a request within the dialog with what the user of
// the call adds to it. c.mu is held.
func (d *CallDialog) newRequest(method Method, body Body, headers []HeaderField) *Message {
	req := d.dialog.NewRequest(method)
	d.targetUsed()
	// RFC 4028 7.1: every request but ACK lists timer in Supported.
	req.Add("Supported", d.c.ua.supportedHeader())
	addHeaders(req, headers)
	body.addTo(req)
	return req
}

// targetUsed is RFC 6141 4.6 for a request that this UA sends within
// the dialog to its remote target, the ACK for a 2xx among them (RFC
// 3261 13.2.2.4): the target refresh requests of the peer that wait for
// their final response have refreshed the target for good, so an error
// response to them no longer puts the old one back. With two of them,
// the remote target is the Contact of the later one (dropTarget), and
// both are made final: the Contact of the later request stays, as when
// both take hold by their responses (holdTarget). The refresh holds from
// the moment the request is built, as its Request-URI is fixed then.
// That is so too while the request waits for its turn, which lasts as
// long as the request before it has no response (turn), and when the
// request then fails to go out. A CANCEL does not count: it goes to the
// Request-URI of the request it cancels (RFC 3261 9.1), not to the
// remote target. c.mu is held.
func (d *CallDialog) targetUsed() {
	for _, r := range d.pending {
		r.target = ""
	}
}

// targetMoved reports whether the remote target has changed since this
// call last set it, by a way other than the target refresh requests of
// the peer that wait for the user: a request of the peer that the UA
// does not hold back, such as a SUBSCRIBE (RFC 6665 3.1), or a response
// to a request of this UA (RFC 3261 12.2.1.2, RFC 6141 4.7). That target
// has taken hold, and the Contacts of the requests that wait and have
// not taken hold give way to it (targetUsed): an error response to them
// leaves it, and a 2xx does not bring theirs back. That is this
// implementation's choice. For a request, the CSeq tells that it came
// after them; for a response, RFC 6141 4.8 says that the UA cannot know
// whether the peer sent it or a request last, and this implementation
// keeps what came last to the UA. c.mu is held.
func (d *CallDialog) targetMoved() bool {
	if d.dialog.targetChanges == d.seenTargetChanges {
		return false
	}
	d.seenTargetChanges = d.dialog.targetChanges
	d.targetUsed()
	return true
}

// turn is the place of a request among the requests that this UA sends
// within a dialog. RFC 3261 12.2.1.1 numbers them by CSeq, one up for
// each, and 12.2.2 has the peer reject with 500 a request whose number
// is lower than that of one it has already taken. Requests that are on
// their way at the same time can pass each other: a large one goes over
// TCP while a small one goes over UDP (RFC 3261 18.1.1). So the UA
// sends a request only once the peer has shown that it took the one
// before: by its final response, or by a provisional response other
// than 100 (Trying), which only tells that the next hop has it.
//
// The INVITE that creates the dialog takes no turn: the PRACKs and
// UPDATEs of the early dialog go while it is pending (RFC 3262, RFC
// 3311). Nor does the BYE: hanging up does not wait, and a request that
// the BYE passes finds the dialog ended.
type turn struct {
	// before is closed once the peer has taken the request before; nil
	// for the first request of the dialog.
	before <-chan struct{}
	// taken is closed by end, once the peer has taken this request or
	// it is clear that the request will get no response.
	taken chan struct{}
	end   func()
}

// takeTurn puts the request that newRequest has just built after the
// requests that this UA sent before it in the dialog, in the order of
// their CSeq numbers. c.mu is held.
func (d *CallDialog) takeTurn() turn {
	taken := make(chan struct{})
	t := turn{before: d.lastTurn.taken, taken: taken, end: sync.OnceFunc(func() { close(taken) })}
	d.lastTurn = t
	return t
}

// send sends req once the peer has taken the request before it. The
// turn ends with the first response of the peer (turn), or at once
// when req does not go out.
func (t turn) send(c *call, req *Message) (*ClientTransaction, error) {
	if t.before != nil {
		<-t.before
	}
	ct, err := c.send(req)
	if err != nil {
		t.end()
	}
	return ct, err
}

// took ends the turn when resp shows that the peer has taken the
// request.
func (t turn) took(resp *Message) {
	if resp.StatusCode > 100 {
		t.end()
	}
}

// ErrDialogLost is why a call ends when the peer answers a request
// within the dialog with 481 or 408, or not at all (RFC 3261 12.2.1.2).
var ErrDialogLost = errors.New("sip: the peer no longer answers within the dialog")

// roundTrip sends a non-INVITE request within the dialog and waits for
// its final response, after the requests before it (turn).
//
// RFC 3261 12.2.1.2: a 481 (Call/Transaction Does Not Exist), a 408
// (Request Timeout), or no response at all tells that the peer has lost
// the dialog, and the UAC SHOULD end it, with a BYE for the dialog of
// an INVITE.
//
// SIMPLIFIED: RFC 3261 12.2.1.2. In an early dialog the loss is only
// logged. The callee must not send a BYE there (RFC 3261 15), and for
// the caller the final response to the INVITE ends the dialog anyway.
func (d *CallDialog) roundTrip(req *Message, t turn) (*Message, error) {
	c := d.c
	ct, err := t.send(c, req)
	if err != nil {
		return nil, err
	}
	defer t.end()
	var final *Message
	for resp := range ct.Responses() {
		t.took(resp)
		final = resp
	}
	if final == nil || final.StatusCode == 408 || final.StatusCode == 481 {
		d.lost(req, final)
	}
	if final == nil {
		return nil, ct.Err()
	}
	return final, nil
}

// lost is RFC 3261 12.2.1.2 for a request that showed that the peer has
// lost the dialog: the UA ends the session with a BYE. A dialog that
// has a subscription besides the session keeps it (endSession). The
// failure of a SUBSCRIBE or a NOTIFY in such a dialog ends only the
// subscription it was of (RFC 5057 5.1, 5.2), which is for the user of
// the call to end (AddSubscriptionUsage).
func (d *CallDialog) lost(req, final *Message) {
	c := d.c
	status := 0
	if final != nil {
		status = final.StatusCode
	}
	c.ua.log.Warn("request within the dialog failed", "method", string(req.Method), "call_id", req.Get("Call-ID"), "status", status)
	c.mu.Lock()
	subscriptionOnly := ofSubscription(req.Method) && d.subscriptions > 0
	c.mu.Unlock()
	if subscriptionOnly {
		return
	}
	reason := ErrDialogLost
	if status == 0 || status == 408 {
		// No answer came in time, which a Reason can tell (TS 24.229
		// Table 7.2A.18.11-2); a 481 is no timeout.
		reason = fmt.Errorf("%w: %w", ErrDialogLost, ErrTimeout)
	}
	if err := d.byeOwn(reason); err != nil && !errors.Is(err, errNoConfirmedDialog) && !errors.Is(err, ErrCallEnded) {
		c.ua.log.Warn("BYE for a lost dialog failed", "call_id", req.Get("Call-ID"), "error", err.Error())
	}
}

// Update sends an UPDATE within the dialog and returns its final
// response (RFC 3311 5.1). An UPDATE changes the session while the
// INVITE is still pending, which a re-INVITE cannot: a caller tells the
// callee with it that the resources for the media are reserved. In a
// confirmed dialog it refreshes the session, and may change it too.
//
// With a body, the UPDATE carries an offer, and the 2xx the answer.
// Update returns ErrOfferPending or ErrOfferUnanswered, and sends
// nothing, while another offer is open in the dialog: before the answer
// to the offer of the INVITE has come in a reliable response, or while
// an offer of the peer waits for its answer. While a reliable
// provisional response of this UA with a session description waits for
// its PRACK, which may carry a new offer of the peer (RFC 3262 5), an
// Update with an offer waits for that PRACK, or for the final response
// of the INVITE: it would cross that offer, and a PRACK can only get a
// 2xx (RFC 6337 4.2). Without a body, the UPDATE leaves the session as
// it is.
//
// A final response other than 2xx leaves the session unchanged (5.3).
// After a 491 (Request Pending), the offer crossed one of the peer; the
// user may try again after GlareDelay. In a confirmed dialog, a 2xx
// whose Contact gives the dialog a remote target that does not read has
// the UA end the call with a BYE (ErrUnreadableTarget); Update still
// returns the 2xx.
func (d *CallDialog) Update(body Body, headers ...HeaderField) (*Message, error) {
	c := d.c
	c.mu.Lock()
	offers := len(body.Content) > 0
	for p := d.pendingPRACK(); offers && p != nil; p = d.pendingPRACK() {
		pracked, finished := p.pracked, p.finished
		c.mu.Unlock()
		select {
		case <-pracked:
		case <-finished:
		case <-c.done:
			return nil, ErrCallEnded
		}
		c.mu.Lock()
	}
	if err := d.usable(); err != nil {
		c.mu.Unlock()
		return nil, err
	}
	if offers {
		if err := d.offerEvent(OfferSent); err != nil {
			c.mu.Unlock()
			return nil, err
		}
		d.sent(body)
	}
	req := d.newRequest(UPDATE, body, append(d.sessionRequestHeaders(), headers...))
	// UPDATE is a target refresh request (RFC 3311 5.1).
	req.Add("Contact", c.contactLocked())
	t := d.takeTurn()
	c.mu.Unlock()

	resp, err := d.roundTrip(req, t)
	c.mu.Lock()
	defer c.mu.Unlock()
	d.answered(resp, offers)
	if resp != nil && resp.StatusCode < 300 && d.dialog.State == DialogConfirmed {
		d.abandonUnreadable()
	}
	return resp, err
}

// pendingPRACK is the UAS side of the INVITE of the peer whose reliable
// provisional response with a session description waits for its PRACK,
// before the final response of the INVITE; nil when none does. c.mu is
// held.
func (d *CallDialog) pendingPRACK() *provisionals {
	for _, p := range d.peerInvites {
		if !p.over && p.unacked != nil && HasSessionDescription(p.unacked) {
			return p
		}
	}
	return nil
}

// abandonUnreadable ends the dialog with a BYE when the 2xx that has just
// come to an INVITE, a re-INVITE or an UPDATE of this UA left it with a
// remote target that does not read (ErrUnreadableTarget): the target
// comes from a Contact in the responses of the peer (RFC 3261 12.1.2,
// 12.2.1.2), which a UAC cannot refuse. The ACK of a 2xx to an INVITE
// has gone first (13.2.2.4, 14.1). With a route set whose first URI has
// lr, the ACK and the BYE carry the target as their Request-URI
// (12.2.1.1) and go to the first Route (8.1.2); without a route set
// neither can go anywhere, and the call ends all the same. Sending the
// BYE right after the ACK is this implementation's choice: 13.2.2.4
// asks for a BYE after the ACK when the UAC does not go on with the
// dialog, and names no time. It reports whether the dialog ended. c.mu
// is held.
func (d *CallDialog) abandonUnreadable() bool {
	err := d.dialog.unreadableTarget()
	if err == nil {
		return false
	}
	d.c.ua.log.Warn("2xx leaves a remote target that does not read", "call_id", d.dialog.ID.CallID, "error", err.Error())
	d.abandon(err)
	return true
}

// answered makes the changes of state that the final response to a
// target refresh request of this UA brings (RFC 3261 12.2.1.2, 14.1;
// RFC 3311 5.3). resp is nil when none came. offers tells that the
// request carried an offer that is still open: no reliable provisional
// response has answered it (RFC 3262 5). c.mu is held.
func (d *CallDialog) answered(resp *Message, offers bool) {
	accepted := resp != nil && resp.StatusCode < 300
	if accepted && d.dialog.State != DialogTerminated {
		d.dialog.refreshTarget(resp)
	}
	if d.dialog.State == DialogConfirmed && resp != nil {
		// The request was a session refresh request (RFC 4028 7.2, 7.3).
		switch {
		case accepted:
			d.setSession(d.session.After2xx(resp))
		case resp.StatusCode == 422:
			d.session, _ = d.session.After422(resp)
		}
	}
	switch {
	case !offers:
	case accepted && len(resp.Body) > 0:
		d.offerEvent(AnswerReceived)
	default:
		// The session stays as it was before the offer.
		d.offerEvent(OfferRejected)
	}
}

// receiveUpdate is RFC 3311 5.2 for an UPDATE of the peer. The user of
// the call answers one that carries an offer. An UPDATE without a body
// changes nothing in the session, so a call without a handler answers
// it with 200 itself.
func (d *CallDialog) receiveUpdate(st *ServerTransaction) {
	c := d.c
	c.mu.Lock()
	if d.updatePending {
		// 5.2: the UPDATE before this one has no final response yet.
		c.mu.Unlock()
		d.respond(st, 500, retryAfter())
		return
	}
	r := d.admit(st)
	if r == nil {
		c.mu.Unlock()
		return
	}
	d.updatePending = true
	if c.onRequest != nil {
		c.handOver(r)
		c.mu.Unlock()
		return
	}
	// The UA answers below, outside the lock, so a BYE can get there
	// first (endPending).
	d.addPending(r)
	c.mu.Unlock()
	switch {
	case r.Offer:
		r.Reject(488, append(c.ua.own(UPDATE, true, nil), c.ua.noSessionChange())...)
	default:
		r.Accept(Body{}, c.ua.own(UPDATE, true, nil)...)
	}
}

// noSessionChange is the Warning of the 488 (Not Acceptable Here) that
// the UA sends for an offer within a dialog when the call has no
// handler, so that nobody is there to answer it. RFC 3261 14.2 and RFC
// 3311 5.2 ask for a Warning in that 488; 399 is the code for a warning
// that fits none of the others (RFC 3261 20.43).
func (ua *UA) noSessionChange() HeaderField {
	return HeaderField{Name: "Warning", Value: "399 " + ua.cfg.SentBy + ` "The session of this call cannot be changed"`}
}

// admit is what a re-INVITE and an UPDATE of the peer share (RFC 3261
// 12.2.2, 14.2; RFC 3311 5.2): the request has to be in order, and an
// offer in it must not cross another offer. admit answers a request
// that fails either check and returns nil. c.mu is held.
func (d *CallDialog) admit(st *ServerTransaction) *InDialogRequest {
	req := st.Request
	prevTarget, prevSeq := d.dialog.RemoteTarget, d.dialog.RemoteSeq
	d.targetMoved()
	if !d.inOrder(st) {
		return nil
	}
	d.seenTargetChanges = d.dialog.targetChanges
	r := &InDialogRequest{Request: req, Offer: len(req.Body) > 0, d: d, st: st, dialog: d.dialog}
	if t, err := requestTarget(req); err == nil {
		if !d.refreshing() {
			d.heldTarget = prevTarget
		}
		r.target = t
	}
	// reject answers the request; a rejected request changes no state
	// (RFC 3261 12.2.2).
	reject := func(code int, headers ...HeaderField) *InDialogRequest {
		d.dialog.RemoteTarget, d.dialog.RemoteSeq = prevTarget, prevSeq
		d.respond(st, code, headers...)
		return nil
	}
	if d.dialog.State == DialogConfirmed {
		// Within a confirmed dialog, the request is a session refresh
		// request (RFC 4028 9).
		a := d.c.ua.cfg.SessionTimer.Answer(req, d.session)
		if a.TooSmall > 0 {
			return reject(422, HeaderField{Name: "Min-SE", Value: deltaSeconds(a.TooSmall)})
		}
		r.session = &a
	}
	if !r.Offer {
		return r
	}
	switch err := d.offerEvent(OfferReceived); {
	case err == nil:
		return r
	case errors.Is(err, ErrOfferPending):
		// The offer crosses one of this UA.
		return reject(491)
	default:
		// An earlier offer of the peer has no answer yet.
		return reject(500, retryAfter())
	}
}

// respond answers a request within the dialog that the UA does not
// pass on to the user.
func (d *CallDialog) respond(st *ServerTransaction, code int, headers ...HeaderField) {
	resp := NewResponse(st.Request, code, "")
	addHeaders(resp, headers)
	d.c.ua.respondOwn(st, resp)
}

// ErrInviteInProgress is what ReInvite returns while another INVITE
// transaction is in progress within the dialog (RFC 3261 14.1).
var ErrInviteInProgress = errors.New("sip: an INVITE transaction is in progress within the dialog")

// ReInvitation is what the user of a call puts in a re-INVITE, and how
// it takes the provisional responses to it.
type ReInvitation struct {
	// Body is normally the offer. Without one, the re-INVITE asks the
	// peer for an offer, which may come in a reliable provisional
	// response. The PRACK of that response carries the answer (RFC 3262
	// 5), which the user sends with PRACK once OnProvisional has handed
	// it the response.
	Body Body
	// Headers are further header fields of the re-INVITE.
	Headers []HeaderField
	// OnProvisional, when set, is called with each provisional response
	// other than 100 (Trying) that the UA takes, in the order they come:
	// not a retransmission of a reliable one, nor one that comes out of
	// order (RFC 3262 4). It runs in the goroutine of ReInviteWith, which
	// reads the next response only once it returns, so it should hand
	// any wait, such as for a PRACK of its own, to a goroutine. A B2BUA
	// that relays the provisional responses passes each one on to its
	// other leg here.
	OnProvisional func(*Message)
	// ManualPRACK leaves the PRACK for each reliable provisional response
	// to the user, who sends it with PRACK, and so needs OnProvisional
	// too. A B2BUA that relays the PRACK of its other leg, with its body,
	// sets it.
	ManualPRACK bool
	// Cancelled, when set, is a channel whose close cancels the
	// re-INVITE, as CancelReInvite does. It is for a user that may have
	// the reason to give the change up before ReInviteWith has sent the
	// re-INVITE, when CancelReInvite would find none to cancel: a B2BUA
	// passes the Cancelled of the re-INVITE that it relays here, so that
	// a CANCEL that comes while the re-INVITE waits for its turn is not
	// lost (InDialogRequest.Cancelled). A user that holds the re-INVITE
	// in hand calls CancelReInvite instead.
	Cancelled <-chan struct{}
	// CancelHeaders, when set, gives the header fields of that CANCEL
	// once Cancelled has closed, such as the Reason of the CANCEL that a
	// B2BUA took on its other leg (RFC 3326 2).
	CancelHeaders func() []HeaderField
}

// ReInvite is ReInviteWith for a re-INVITE with body and headers, whose
// provisional responses the UA takes by itself. It is for a re-INVITE
// with an offer. One without an offer may get the offer of the peer in
// a reliable provisional response, whose PRACK has to carry the answer
// (RFC 3262 5): only the user has it, and ReInvite does not hand the
// response over. The UA then logs a warning and sends no PRACK, and the
// UAS gives the re-INVITE up with a 5xx after 64*T1 (RFC 3262 3). A user
// that sends a re-INVITE without an offer uses ReInviteWith with
// OnProvisional.
func (d *CallDialog) ReInvite(body Body, headers ...HeaderField) (*Message, error) {
	return d.ReInviteWith(ReInvitation{Body: body, Headers: headers})
}

// ReInviteWith sends an INVITE within the confirmed dialog and returns
// its final response (RFC 3261 14.1). A re-INVITE changes the session:
// a UE puts a call on hold with one whose offer makes the media
// sendonly, and takes it back with the next. The offer is the whole
// session description, not only what changes.
//
// With a body, the re-INVITE carries the offer, the 2xx the answer, and
// the UA sends the ACK itself. Without a body, the 2xx carries the
// offer, and the user sends the ACK with the answer (Ack).
//
// The re-INVITE lists 100rel in Supported, as every request within the
// dialog does, so the peer may send its provisional responses reliably.
// Each one gets its PRACK (RFC 3262 4). Without ManualPRACK the UA
// sends it itself, without a body, except for a response that carries
// an offer: its PRACK has to carry the answer, which the user sends
// with PRACK (RFC 3262 5).
//
// The first reliable provisional response with a session description
// carries the answer to the offer of the re-INVITE, or the offer when
// the re-INVITE had none, and the 2xx then carries none that counts
// (RFC 3261 13.2.1, RFC 3262 5). OnProvisional is where the user takes
// it. A provisional response that is not reliable changes nothing: what
// session description it has only shows the answer before it comes.
//
// A final response other than 2xx leaves the session as it was. After a
// 491 (Request Pending), the re-INVITE crossed one of the peer; the
// user may try again after GlareDelay. A 2xx whose Contact gives the
// dialog a remote target that does not read gets its ACK, and the UA
// then ends the call with a BYE (ErrUnreadableTarget); ReInviteWith
// still returns the 2xx.
func (d *CallDialog) ReInviteWith(re ReInvitation) (*Message, error) {
	c := d.c
	c.mu.Lock()
	body, headers := re.Body, re.Headers
	offers := len(body.Content) > 0
	var err error
	switch {
	case d.dialog == nil || d.dialog.State != DialogConfirmed:
		err = errNoConfirmedDialog
	case d.sessionEnded:
		err = ErrCallEnded
	case d.invite != noInvite || d.awaitsACK():
		// 14.1: no INVITE while another INVITE transaction is in progress
		// within the dialog. The UAS also waits for the ACK of its 2xx,
		// which carries the answer to an offer in the 2xx (13.2.2.4), and
		// without which the UA ends the session (13.3.1.4).
		err = ErrInviteInProgress
	case offers:
		err = d.offerEvent(OfferSent)
	default:
		// The peer can only offer in its 2xx when no offer is open.
		_, err = d.offer.Next(OfferReceived)
	}
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	d.sent(body)
	req := d.newRequest(INVITE, body, append(d.sessionRequestHeaders(), headers...))
	// A re-INVITE is a target refresh request (RFC 3261 12.2).
	req.Add("Contact", c.contactLocked())
	req.Add("Allow", c.ua.allowHeader())
	cseq, _ := ParseCSeq(req.Get("CSeq"))
	d.invite = inviteSent
	d.expectReliable(cseq.Number)
	t := d.takeTurn()
	reinvite := &reInviteSent{offers: offers, manualPRACK: re.ManualPRACK, handsOver: re.OnProvisional != nil}
	d.sentReInvite = reinvite
	c.mu.Unlock()

	if re.Cancelled != nil {
		// The watch ends with the final response of the re-INVITE, after
		// which there is nothing left to cancel (RFC 3261 9.1).
		over := make(chan struct{})
		defer close(over)
		c.ua.spawn(func() { d.cancelWhenAsked(re, reinvite, over) })
	}
	var final *Message
	ct, err := t.send(c, req)
	d.sending(reinvite, ct)
	if err == nil {
		for resp := range ct.Responses() {
			t.took(resp)
			if resp.StatusCode >= 200 {
				final = resp
				break
			}
			if resp.StatusCode > 100 && d.reInviteProvisional(resp, reinvite) && re.OnProvisional != nil {
				re.OnProvisional(resp)
			}
		}
		t.end()
		if final == nil {
			err = ct.Err()
		}
	}
	accepted := final != nil && final.StatusCode < 300

	c.mu.Lock()
	d.invite = noInvite
	d.sentReInvite = nil
	// RFC 3262 4: the UAC keeps the RSeq until the final response. One
	// that comes after it is discarded, which the RFC allows.
	seq := d.reliable[cseq.Number]
	delete(d.reliable, cseq.Number)
	offerIn2xx := accepted && !offers && !reinvite.described && len(final.Body) > 0
	switch {
	case !accepted && reinvite.offerRSeq > seq.pracked:
		// The offer of a reliable response has no answer in a PRACK yet,
		// and goes with the re-INVITE (RFC 3261 14.1). An offer that the
		// peer made after an answer, in an UPDATE, stays open.
		d.offerEvent(OfferRejected)
	case offerIn2xx:
		d.offerEvent(OfferReceived)
	}
	d.answered(final, offers && !reinvite.described)
	if accepted && d.dialog.State == DialogConfirmed {
		d.acknowledge(cseq.Number, offerIn2xx, final.Body)
		d.abandonUnreadable()
	}
	c.mu.Unlock()

	switch {
	case accepted:
		c.ua.spawn(func() { d.acknowledgeAgain(ct, cseq.Number) })
	case ct != nil && (final == nil || final.StatusCode == 408 || final.StatusCode == 481):
		// RFC 3261 14.1: the peer has lost the dialog.
		d.lost(req, final)
	}
	return final, err
}

// reInviteSent is a re-INVITE of this UA, from the time it goes out to
// its final response.
type reInviteSent struct {
	// offers tells that the re-INVITE carried the offer.
	offers      bool
	manualPRACK bool
	// handsOver tells that the user takes the provisional responses
	// (OnProvisional).
	handsOver bool
	// described tells that a reliable provisional response has carried
	// the session description of the re-INVITE: the answer to its
	// offer, or the offer when it had none (RFC 3262 5).
	described bool
	// offerRSeq is the RSeq of that response when it carried the offer,
	// whose answer goes into its PRACK; 0 otherwise.
	offerRSeq uint32

	// ct is the client transaction of the re-INVITE, which CancelReInvite
	// cancels; nil while the re-INVITE waits for its turn (turn), and
	// when it never went out. cancelAsked tells that CancelReInvite was
	// called in that time, with cancelHeaders, so that the CANCEL goes as
	// soon as the request has.
	ct            *ClientTransaction
	cancelAsked   bool
	cancelHeaders []HeaderField
}

// ErrNoReInvite is what CancelReInvite returns when this UA has no
// re-INVITE within the dialog to cancel: it sent none, or the one it
// sent has its final response already.
var ErrNoReInvite = errors.New("sip: no re-INVITE of this UA within the dialog to cancel")

// CancelReInvite cancels the re-INVITE that this UA has in progress
// within the dialog (ReInviteWith). The CANCEL goes out once a
// provisional response to the re-INVITE has come, and not at all once a
// final response has (RFC 3261 9.1): a re-INVITE that still waits for
// its turn or for the first response of the peer gets its CANCEL later,
// and CancelReInvite returns before it goes. ReInviteWith then returns
// the final response of the re-INVITE, normally 487 (Request
// Terminated), and the session stays as it was (RFC 3261 14.1). A peer
// that has made the change of the session already answers 2xx instead,
// and the session is the one of that exchange (RFC 6141 3.3, 3.8).
//
// headers go into the CANCEL, such as a Reason that tells why the UA
// gives the change up (RFC 3326 2): a UE that cannot reserve the
// resources for a session it is changing cancels its re-INVITE (TS
// 24.229 6.1.4.2 item b), and a B2BUA sends one for the CANCEL that it
// took on its other leg.
//
// CancelReInvite returns ErrNoReInvite when there is no re-INVITE of
// this UA in progress within the dialog. The INVITE that created the
// dialog is not one: OutgoingCall.Cancel cancels that.
func (d *CallDialog) CancelReInvite(headers ...HeaderField) error {
	c := d.c
	c.mu.Lock()
	r := d.sentReInvite
	c.mu.Unlock()
	if r == nil {
		return ErrNoReInvite
	}
	return d.cancelReInvite(r, headers)
}

// cancelReInvite is CancelReInvite for r, a re-INVITE of this UA, and
// ErrNoReInvite once r has its final response: a later re-INVITE of the
// dialog is not r, and is not cancelled.
func (d *CallDialog) cancelReInvite(r *reInviteSent, headers []HeaderField) error {
	c := d.c
	c.mu.Lock()
	if d.sentReInvite != r {
		c.mu.Unlock()
		return ErrNoReInvite
	}
	ct := r.ct
	if ct == nil {
		r.cancelAsked, r.cancelHeaders = true, headers
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()
	return d.sendCancel(ct, headers)
}

// cancelWhenAsked cancels r, the re-INVITE that ReInviteWith is sending
// for re, once re.Cancelled has closed (ReInvitation.Cancelled), and
// gives up when r has its final response (over). The two may come
// together, and the dialog may then have a later re-INVITE already, so
// it cancels r alone (cancelReInvite).
func (d *CallDialog) cancelWhenAsked(re ReInvitation, r *reInviteSent, over <-chan struct{}) {
	select {
	case <-re.Cancelled:
	case <-over:
		return
	}
	var headers []HeaderField
	if re.CancelHeaders != nil {
		headers = re.CancelHeaders()
	}
	d.cancelReInvite(r, headers)
}

// sending gives the re-INVITE r the client transaction that carries it,
// ct, and sends the CANCEL that CancelReInvite asked for while the
// re-INVITE had none yet. A nil ct is a re-INVITE that did not go out,
// which no CANCEL follows.
func (d *CallDialog) sending(r *reInviteSent, ct *ClientTransaction) {
	c := d.c
	c.mu.Lock()
	r.ct = ct
	cancel, headers := r.cancelAsked, r.cancelHeaders
	c.mu.Unlock()
	if cancel && ct != nil {
		d.sendCancel(ct, headers)
	}
}

// sendCancel asks the client transaction of the re-INVITE for the
// CANCEL, which it sends once a provisional response has come (RFC 3261
// 9.1).
func (d *CallDialog) sendCancel(ct *ClientTransaction, headers []HeaderField) error {
	err := ct.Cancel(headers...)
	if err != nil {
		d.c.ua.log.Warn("CANCEL for the re-INVITE not sent", "call_id", ct.Request.Get("Call-ID"), "error", err.Error())
	}
	return err
}

// reInviteProvisional is RFC 3262 4 and 5 and RFC 6141 4.7 for resp, a
// 101-199 response to the re-INVITE r. A reliable one gets its PRACK,
// from the UA unless r leaves it to the user; its Contact, if it has
// one, is the remote target from now on; and the first one with a
// session description carries the answer or the offer. One that is not
// reliable changes nothing. A retransmission, or one that comes out of
// order, is discarded. It reports whether to pass resp on to the user.
func (d *CallDialog) reInviteProvisional(resp *Message, r *reInviteSent) bool {
	c := d.c
	c.mu.Lock()
	defer c.mu.Unlock()
	if !resp.Requires(Option100rel) {
		return true
	}
	if d.usable() != nil || !d.reliableInOrder(resp) {
		return false
	}
	rseq := d.reliableTo(resp).last
	// RFC 6141 4.3: the target stays refreshed even when the re-INVITE
	// then fails.
	d.dialog.refreshTarget(resp)
	if HasSessionDescription(resp) && !r.described {
		r.described = true
		if r.offers {
			d.offerEvent(AnswerReceived)
		} else {
			d.offerEvent(OfferReceived)
			r.offerRSeq = rseq
		}
	}
	switch {
	case !r.manualPRACK && rseq != r.offerRSeq:
		d.autoPRACK(resp)
	case !r.handsOver:
		// The PRACK is the user's, for ManualPRACK or for the answer to the
		// offer of resp, but the user never gets resp.
		c.ua.log.Warn("nobody takes the reliable provisional response to the re-INVITE, which gets no PRACK",
			"status", resp.StatusCode, "call_id", resp.Get("Call-ID"), "rseq", rseq, "offer", rseq == r.offerRSeq)
	}
	return true
}

// awaitsACK tells that a 2xx of this UA to an INVITE of the peer
// within the dialog has no ACK yet. c.mu is held.
func (d *CallDialog) awaitsACK() bool {
	// A re-INVITE stays in unacked until the goroutine of its Accept
	// wakes up, which may be after the next request has arrived; the
	// ACK itself is already recorded in r.ack.
	for _, r := range d.unacked {
		if r.ack == nil {
			return true
		}
	}
	return d.in != nil && d.in.final != nil && d.in.final.StatusCode < 300 && d.in.ack == nil
}

// acknowledgeAgain sends the ACK again for each retransmission of the
// 2xx to a re-INVITE, until the client transaction ends 64*T1 after the
// first 2xx (RFC 3261 13.2.2.4, RFC 6026 7.2).
func (d *CallDialog) acknowledgeAgain(ct *ClientTransaction, seq uint32) {
	c := d.c
	for resp := range ct.Responses() {
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			continue
		}
		c.mu.Lock()
		if ack := d.acks[seq]; ack != nil {
			if err := c.sendACK(ack); err != nil {
				c.ua.log.Warn("ACK not sent", "error", err.Error())
			}
		}
		c.mu.Unlock()
	}
}

// receiveReInvite is RFC 3261 14.2 for an INVITE of the peer within the
// dialog. The user of the call answers it; a call without a handler
// cannot change its session and answers 488 (Not Acceptable Here),
// which leaves the session as it was.
func (d *CallDialog) receiveReInvite(st *ServerTransaction) {
	c := d.c
	c.mu.Lock()
	defer c.mu.Unlock()
	switch d.invite {
	case inviteReceived:
		// 14.2: the INVITE before this one has no final response yet.
		d.respond(st, 500, retryAfter())
		return
	case inviteSent:
		// 14.2: it crosses an INVITE of this UA.
		d.respond(st, 491)
		return
	}
	if c.onRequest == nil {
		d.respond(st, 488, c.ua.noSessionChange())
		return
	}
	r := d.admit(st)
	if r == nil {
		return
	}
	cseq, _ := ParseCSeq(st.Request.Get("CSeq"))
	r.cseq, r.settled, r.acked = cseq.Number, make(chan struct{}), make(chan struct{})
	r.reliable = st.Request.Supports(Option100rel)
	d.invite = inviteReceived
	d.receivedInvite(r.cseq, &r.provisionals)
	c.ua.spawn(r.watchCancel)
	c.handOver(r)
}

// Cancelled is closed when the peer cancels the re-INVITE before its
// final response; the UA has answered the CANCEL with 200 (RFC 3261
// 9.2). It is nil for any other request, which a CANCEL does not touch.
//
// Until a reliable provisional response has carried the session
// description of the re-INVITE (Progress), the UA also answers the
// re-INVITE with 487 (Request Terminated) at once. After one has, the
// change of the session may have been made, and only the user can tell
// (RFC 6141 3.3, 3.8): without preconditions the offer and answer made
// it, and the user ends the re-INVITE with Accept, whose 2xx carries the
// session as it is now; while preconditions still hold the change back,
// the user ends it with Reject(487). A B2BUA cancels the re-INVITE that
// it relayed to its other leg, and passes the final response from there
// on in the same way. It has the UA leave the final response to it from
// the start (IncomingCall.RelayReInviteCancel), since only the far end
// can tell whether the change was made.
func (r *InDialogRequest) Cancelled() <-chan struct{} {
	if r.Request.Method != INVITE {
		return nil
	}
	return r.st.Cancelled()
}

// CancelRequest is the CANCEL that cancelled the re-INVITE, once
// Cancelled is closed; nil before that, and for any other request. Its
// Reason tells why the peer gave the change of the session up (RFC 3326
// 2), which a B2BUA passes on in the CANCEL that it sends on its other
// leg (ReInvitation.CancelHeaders).
func (r *InDialogRequest) CancelRequest() *Message {
	if r.Request.Method != INVITE {
		return nil
	}
	return r.st.CancelRequest()
}

// watchCancel answers the re-INVITE with 487 when the peer cancels it
// before any reliable provisional response has carried its session
// description (Cancelled). Like Reject, the 487 does not wait for the
// PRACK of a reliable provisional response (RFC 3262 3). It is decided
// with c.mu held, so that no such response can go between the check
// and the 487. A call whose user relays the re-INVITE answers it itself
// (call.relayReInviteCancel).
func (r *InDialogRequest) watchCancel() {
	c := r.d.c
	select {
	case <-r.st.Cancelled():
	case <-r.settled:
		return
	case <-c.done:
		return
	}
	c.mu.Lock()
	if r.described || c.relayReInviteCancel || r.answerable() != nil {
		c.mu.Unlock()
		return
	}
	resp := NewResponse(r.Request, 487, "")
	r.settle(resp, false)
	c.mu.Unlock()
	c.ua.respondOwn(r.st, resp)
}

var errNoOfferFor2xx = errors.New("sip: the 2xx to a re-INVITE without an offer needs the offer")

// acceptReInvite is Accept for a re-INVITE (RFC 3261 14.2).
func (r *InDialogRequest) acceptReInvite(body Body, headers []HeaderField) (*Message, error) {
	d := r.d
	c := d.c
	ok := NewResponse(r.Request, 200, "")
	ok.Add("Contact", c.contactValue())
	ok.Add("Allow", c.ua.allowHeader())
	ok.Add("Supported", c.ua.supportedHeader())
	if r.session != nil {
		addHeaders(ok, r.session.Headers)
	}
	addHeaders(ok, headers)
	body.addTo(ok)

	c.mu.Lock()
	for r.unacked != nil && HasSessionDescription(r.unacked) && r.answerable() == nil {
		// RFC 3262 3 and 5: the 2xx goes once the PRACK has come, or not
		// at all when the re-INVITE gets another final response meanwhile.
		pracked := r.pracked
		c.mu.Unlock()
		select {
		case <-pracked:
		case <-r.settled:
		case <-c.done:
			return nil, ErrCallEnded
		}
		c.mu.Lock()
	}
	err := r.answerable()
	if err == nil {
		// Only a session description is an offer or an answer (RFC 3261
		// 13.2.1).
		switch sdp := HasSessionDescription(ok); {
		case r.described:
			// The session description went in a reliable provisional
			// response, so the 2xx carries none that counts (RFC 3262 5).
		case r.Offer && !sdp:
			err = ErrNoAnswer
		case r.Offer:
			err = d.offerEvent(AnswerSent)
		case !sdp:
			err = errNoOfferFor2xx
		default:
			err = d.offerEvent(OfferSent)
		}
	}
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	r.answered = true
	d.inviteOver(r.cseq)
	d.holdTarget(r)
	d.removePending(r)
	close(r.settled)
	if !r.described {
		d.sent(body)
	}
	if r.session != nil {
		d.setSession(r.session.Timer)
	}
	// The re-INVITE has its final response, so the next one may come
	// (RFC 3261 14.2); the ACK of this 2xx is found by its CSeq.
	d.invite = noInvite
	if d.unacked == nil {
		d.unacked = map[uint32]*InDialogRequest{}
	}
	d.unacked[r.cseq] = r
	c.mu.Unlock()
	if err := r.st.Respond(ok); err != nil {
		c.mu.Lock()
		delete(d.unacked, r.cseq)
		c.mu.Unlock()
		return nil, err
	}

	// RFC 6026 8.1: the UAS core retransmits the 2xx until the ACK.
	err = c.retransmit(r.st, ok, c.stack.cfg.Timers.T2, r.acked, nil, ErrNoACK)
	c.mu.Lock()
	delete(d.unacked, r.cseq)
	ack := r.ack
	c.mu.Unlock()
	if errors.Is(err, ErrNoACK) {
		// RFC 3261 14.2: without an ACK, the UAS SHOULD end the dialog
		// with a BYE.
		if err := d.byeOwn(ErrNoACK); err != nil {
			c.ua.log.Warn("BYE after a missing ACK failed", "call_id", r.Request.Get("Call-ID"), "error", err.Error())
		}
	}
	if err != nil {
		return nil, err
	}
	return ack, nil
}

// Progress sends a provisional response from 101 to 198 to a
// re-INVITE, such as a 183 (Session Progress) whose answer has the peer
// reserve the resources for a change of the session first (RFC 3312),
// or a provisional response of its other leg that a B2BUA passes on.
//
// When the re-INVITE has 100rel in Supported or Require, the response
// goes reliably (RFC 3262 3), with the Contact of the call: the
// re-INVITE is a target refresh request, and a reliable provisional
// response to it gives the peer the local target (RFC 6141 4.5), and
// keeps the remote target that the re-INVITE gave even when the
// re-INVITE then fails (4.6). The UA retransmits the response until its
// PRACK comes, and Progress returns then. After 64*T1 without a PRACK,
// the UA rejects the re-INVITE with 500 and Progress returns
// ErrNoPRACK. Without 100rel, the response goes unreliably, and
// Progress returns once it is sent; ProgressUnreliably sends one that
// does not go reliably although the re-INVITE lists 100rel. Accept
// waits for the PRACK of a reliable response with a session
// description; Reject does not wait, and a Progress that waits for a
// PRACK then returns.
//
// The first reliable response with a session description carries the
// answer to the offer of the re-INVITE, or the offer when the
// re-INVITE had none, whose answer comes in the PRACK (RFC 3262 5): the
// user gets that PRACK like any request within the dialog, and accepts
// it. The 2xx then needs no session description. A session description
// in a response that is not reliable changes nothing. Once the answer
// has gone in a reliable response, the change of the session counts as
// made unless preconditions hold it back, and the user SHOULD accept
// the re-INVITE rather than reject it (RFC 6141 3.3).
//
// headers go into the response. Progress returns ErrRequestAnswered
// once the re-INVITE has its final response, and ErrCallEnded once a
// BYE has answered it.
func (r *InDialogRequest) Progress(code int, body Body, headers ...HeaderField) error {
	return r.progress(code, body, headers, r.reliable)
}

// ProgressUnreliably sends a provisional response to the re-INVITE that
// does not go reliably, although the re-INVITE lists 100rel: the peer
// sends no PRACK for it, and a session description in it changes
// nothing (RFC 3261 13.2.1). RFC 3262 3 leaves it to the UAS which
// provisional responses it sends reliably.
//
// A B2BUA passes a provisional response of its other leg on this way
// when that one came without 100rel. The session description in it is
// no answer there either, and a reliable copy would have the peer take
// it for the answer and leave the answer that follows unread (RFC 3262
// 5).
func (r *InDialogRequest) ProgressUnreliably(code int, body Body, headers ...HeaderField) error {
	return r.progress(code, body, headers, false)
}

// progress sends a provisional response to the re-INVITE, reliably or
// not, and waits for the PRACK of a reliable one.
func (r *InDialogRequest) progress(code int, body Body, headers []HeaderField, reliable bool) error {
	switch {
	case r.Request.Method != INVITE:
		// Provisional responses other than 100 are for INVITE only (RFC
		// 4320).
		return fmt.Errorf("sip: Progress is for a re-INVITE, not for %s", r.Request.Method)
	case code <= 100 || code >= 199:
		// A 199 ends an early dialog (RFC 6228), and a re-INVITE comes
		// in a confirmed one.
		return fmt.Errorf("sip: %d is not a provisional response that Progress can send to a re-INVITE", code)
	}
	r.answering.Lock()
	defer r.answering.Unlock()
	c := r.d.c
	resp := NewResponse(r.Request, code, "")
	c.mu.Lock()
	if err := r.answerable(); err != nil {
		c.mu.Unlock()
		return err
	}
	if reliable {
		resp.Add("Contact", c.contactLocked())
	}
	addHeaders(resp, headers)
	body.addTo(resp)
	if reliable {
		offers, err := r.sessionSent(resp)
		if err != nil {
			c.mu.Unlock()
			return err
		}
		r.makeReliable(resp)
		if offers {
			r.offerRSeq = r.rseq
		}
		// RFC 6141 4.6: the target refresh of the re-INVITE holds from
		// now on, whatever its final response.
		r.d.holdTarget(r)
	}
	err := r.st.Respond(resp)
	pracked := r.pracked
	c.mu.Unlock()
	if err != nil || !reliable {
		return err
	}

	// RFC 3262 3, as for the INVITE of a call (IncomingCall.progress).
	err = c.retransmit(r.st, resp, 64*c.stack.cfg.Timers.T1, pracked, r.settled, ErrNoPRACK)
	switch {
	case errors.Is(err, ErrNoPRACK):
		// RFC 3262 3: the UAS SHOULD reject the re-INVITE with a 5xx.
		r.Reject(500, c.ua.own(INVITE, true, nil)...)
	case errors.Is(err, ErrRequestAnswered):
		c.mu.Lock()
		err = r.answerable()
		c.mu.Unlock()
	}
	return err
}

// RelayPRACK has the UA hand every PRACK of the peer for the reliable
// provisional responses to the re-INVITE to the handler of the call,
// with or without a body, as IncomingCall.RelayPRACK does for the
// INVITE of a call. A B2BUA that passes the reliable provisional
// responses of its other leg on with Progress relays their PRACKs back
// this way (RFC 3262 4). The user calls it before the first Progress.
func (r *InDialogRequest) RelayPRACK() {
	c := r.d.c
	c.mu.Lock()
	defer c.mu.Unlock()
	r.relay = true
}

var errNoOfferInReliable = errors.New("sip: the first reliable provisional response to a re-INVITE without an offer needs the offer")

// sessionSent is RFC 3262 5 for resp, a reliable provisional response
// to the re-INVITE: the first session description is the answer to the
// offer of the re-INVITE, or, when it had none, the offer, which the
// first reliable response MUST carry. A later one changes nothing, and
// a body of another type is no session description (RFC 3261 13.2.1).
// It reports whether resp carries that offer. c.mu is held.
func (r *InDialogRequest) sessionSent(resp *Message) (offers bool, err error) {
	sdp := HasSessionDescription(resp)
	switch {
	case r.described:
		return false, nil
	case !sdp && !r.Offer:
		return false, errNoOfferInReliable
	case !sdp:
		return false, nil
	}
	event := OfferSent
	if r.Offer {
		event = AnswerSent
	}
	if err := r.d.offerEvent(event); err != nil {
		return false, err
	}
	r.described = true
	r.d.sent(BodyOf(resp))
	return !r.Offer, nil
}
