package pcscf

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"time"

	"github.com/yuu-biz/ims-practice/internal/agw"
	"github.com/yuu-biz/ims-practice/internal/ims"
	"github.com/yuu-biz/ims-practice/internal/imsalg"
	"github.com/yuu-biz/ims-practice/internal/policy"
	"github.com/yuu-biz/ims-practice/internal/sdp"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// Relay is the media relay that the P-CSCF, as the IMS-ALG, controls
// over Iq (TS 23.334, TS 29.334). The operations carry the names of the
// H.248 commands, on the types of internal/agw, and each is a call
// related procedure of Iq. The P-CSCF adds a context with the two
// terminations agw.Access, which faces the UE, and agw.Core, which faces
// the rest of the network, tells each where to send, and subtracts the
// context. Two values implement it: *agw.Client, over the HTTP API of
// the media node, and the H.248 Controller of internal/h248/mediactl.
type Relay interface {
	// Add is Reserve AGW Connection Point (TS 29.334 5.17.2.2) for the
	// terminations of one new context. The context it returns has, for
	// each termination, the address on which it receives RTP, which the
	// SDP that its party receives is to show.
	Add(ctx context.Context, terminations ...agw.TerminationRequest) (agw.Context, error)
	// Modify is Configure AGW Connection Point (TS 29.334 5.17.2.3): it
	// tells a termination where its party takes the media, as the SDP
	// of that party gives it.
	Modify(ctx context.Context, id string, termination agw.TerminationID, change agw.TerminationRequest) error
	// Subtract is Release AGW Termination (TS 29.334 5.17.2.5) for both
	// terminations of the context.
	Subtract(ctx context.Context, id string) error
	// Audit is Audit Value of the terminations of the context id (TS
	// 29.334 5.17.3.10), which tells whether the relay still has it: a
	// relay that does not answers with an error that errors.Is matches
	// with agw.ErrNoContext. The context it returns may have no
	// terminations, as over Iq, where an empty Audit descriptor asks for
	// none of their values.
	Audit(ctx context.Context, id string) (agw.Context, error)
}

// MediaRelay is a media relay that the P-CSCF can use. Name is how a
// Dialog remembers it (RelayContext.Relay), the same in every P-CSCF
// instance, such as the URL of its control API.
type MediaRelay struct {
	Name    string
	Control Relay
}

// HostAccess is for UEs that reach the P-CSCF through the NAT of the
// container host, such as a softphone on the same machine. Their
// requests come from Gateway, and they can reach the relay's published
// ports only at Address, not at the relay's own address.
type HostAccess struct {
	Gateway netip.Addr
	Address netip.Addr
}

// leg is which way a request passes the P-CSCF (TS 24.229 5.2.6.2).
type leg string

const (
	originating leg = "originating" // from the UE
	terminating leg = "terminating" // to the UE
)

// direction is the direction of a session that an initial INVITE on l
// sets up, in the session measurements (TS 32.409 4.1.2.9, 4.1.2.11).
func (l leg) direction() ims.SessionDirection {
	if l == terminating {
		return ims.TerminatingSession
	}
	return ims.OriginatingSession
}

func (p *PCSCF) ownURI() sip.URI {
	u, _ := ims.LooseRoute(fmt.Sprintf("sip:%s:%d", p.cfg.Host, p.cfg.Port))
	return u
}

// session handles every request but REGISTER. A NOTIFY of the
// P-CSCF's own reg event subscription is for the P-CSCF; any other
// request it routes.
//
// An initial INVITE is a session establishment, which the P-CSCF counts
// on receipt and with the final response that it sends to it, under the
// direction that the leg gives (TS 32.409 4.1.2, metrics.go). The
// response that tells of a success is counted as it goes out, in
// proxyInvite.
func (p *PCSCF) session(st *sip.ServerTransaction) {
	if p.ownRegEventNotify(st.Request) {
		p.receiveRegEvent(st)
		return
	}
	req := st.Request
	out := req.Clone()
	top, popped := sip.PopOwnRoute(out, p.ownURIs()...)
	// The Path URI that the P-CSCF put in the REGISTER marks requests to
	// the UE (5.2.6.2).
	l := originating
	if popped && top.User == "term" {
		l = terminating
	}
	inDialog := ims.IsInDialog(req)
	if req.Method == sip.INVITE && !inDialog {
		p.measurements.sessions.Started(role, l.direction())
		defer func() {
			if status := st.FinalStatus(); status >= 300 {
				p.measurements.sessions.Failed(role, l.direction(), status)
			}
		}()
	}
	if err := sip.DecrementMaxForwards(out); err != nil {
		p.record(st)
		st.Respond(sip.NewResponse(req, 483, sip.NewTag()))
		return
	}
	log := p.log.With("method", string(req.Method), "call_id", req.Get("Call-ID"))
	if inDialog {
		p.subsequent(st, out, log)
		return
	}
	p.initial(st, out, l, log)
}

// initial is TS 24.229 5.2.6.3.3 for an initial request from the UE,
// and 5.2.6.4.3 for one to the UE. A request for a standalone
// transaction, such as a MESSAGE, takes the same steps but the
// Record-Route (5.2.6.3.7, 5.2.6.4.7).
func (p *PCSCF) initial(st *sip.ServerTransaction, out *sip.Message, l leg, log *slog.Logger) {
	req := st.Request
	var targets []sip.Destination
	var ue Association
	// icid is the icid-value of the request as it leaves the P-CSCF.
	var icid string
	if l == originating {
		a, ok, err := p.association(st, "")
		if err != nil {
			p.record(st)
			st.Respond(storeFailed(req, err, log))
			return
		}
		if !ok {
			p.record(st)
			// screen let the request in, so the association was there when
			// the request arrived. It has ended since, or the Admit of the
			// stack is not the P-CSCF's; either way the P-CSCF cannot serve
			// it.
			log.Warn("the IP association of the request is gone", "source", st.Source.String())
			st.Respond(sip.NewResponse(req, 500, sip.NewTag()))
			return
		}
		ue = a
		// The caller is the user whom the P-CSCF asserts.
		p.record(st, assertedIdentities(req, a)...)
		crossBoundary(out, requestFromUE)
		// Step 1 has already removed the P-CSCF's own Route. Step 2 ii:
		// the rest must be the Service-Route of the registration; option
		// b puts it there when the UE did not preload it right.
		if !equalRoutes(out.GetAll("Route"), a.ServiceRoute) {
			log.Info("replaced the preloaded Route with the Service-Route", "route", out.GetAll("Route"))
			out.Remove("Route")
			for _, r := range a.ServiceRoute {
				out.Add("Route", r)
			}
		}
		// Step 6: the P-CSCF asserts who the caller is, as
		// 5.2.6.3.1 identifies the caller.
		out.Remove("P-Asserted-Identity")
		for _, id := range assertedIdentities(req, a) {
			out.Add("P-Asserted-Identity", "<"+id+">")
		}
		// Step 7.
		icid = sip.NewCallID()
		p.chargeRequest(out, icid)
		u, err := sip.NextHop(out)
		if err == nil {
			targets, err = ims.Targets(context.Background(), p.locator, u)
		}
		if err != nil {
			// Every Route is now the Service-Route that the P-CSCF stored,
			// so of what the request is routed by only the Request-URI is
			// the UE's. One that does not read gets 400 as in unroutable;
			// a stored Service-Route that does not read is no fault of the
			// UE, and gets the 504 of any next hop that cannot be reached.
			// With no Service-Route, the P-CSCF routes by the Request-URI,
			// and one of a scheme that it does not route gets 416 as in
			// unroutable.
			log.Warn("cannot route the request", "error", err.Error())
			code := 504
			switch {
			case sip.MalformedRequestURI(out.RequestURI):
				code = 400
			case out.Get("Route") == "" && ims.UnsupportedScheme(out.RequestURI):
				code = 416
			}
			st.Respond(sip.NewResponse(req, code, sip.NewTag()))
			return
		}
	} else {
		// The Request-URI of a request to the UE is a contact that the UE
		// registered. A SIP URI there that does not read is none, nor is
		// text with no scheme, and either gets 400 as in unroutable. A UE
		// registers SIP URIs only (TS 24.229 5.1.1.2.1 item c), which is
		// all that the P-CSCF finds a registration by, so a URI of
		// another scheme gets 416 (RFC 3261 16.3 item 2).
		code := 0
		switch {
		case sip.MalformedRequestURI(out.RequestURI):
			code = 400
		case ims.UnsupportedScheme(out.RequestURI):
			code = 416
		}
		if code != 0 {
			p.record(st)
			log.Info("the Request-URI is no contact that the P-CSCF can read", "request_uri", out.RequestURI)
			st.Respond(sip.NewResponse(req, code, sip.NewTag()))
			return
		}
		a, ok, err := p.associationOfContact(out.RequestURI)
		if err != nil {
			p.record(st)
			st.Respond(storeFailed(req, err, log))
			return
		}
		if !ok {
			p.record(st)
			log.Info("no registration for the contact", "contact", out.RequestURI)
			st.Respond(sip.NewResponse(req, 480, sip.NewTag()))
			return
		}
		p.recordTerminating(st)
		if a.SignallingLost {
			// 5.2.6.4.3 item 1, 5.2.6.4.7 item 1.
			log.Info("the signalling bearer of the UE is lost", "contact", out.RequestURI)
			st.Respond(sip.NewResponse(req, 500, sip.NewTag()))
			return
		}
		ue = a
		// The UE is behind NAT, so the request goes to where its REGISTER
		// came from, not to its Contact.
		targets = []sip.Destination{a.Source}
		// The P-CSCF has read P-Asserted-Service for the PCRF from the
		// request it received (communicationService), and reads the
		// charging vector there when the UE answers (chargeResponse).
		charging, _ := sip.ChargingVectorOf(req)
		icid = charging.ICID
		crossBoundary(out, requestToUE)
	}
	// Step 5 of 5.2.6.3.3, and 5.2.6.4.3: later requests of the dialog
	// come through the P-CSCF. A request for a standalone transaction
	// has no dialog to stay on (5.2.6.3.7, 5.2.6.4.7).
	if ims.CreatesDialog(out.Method) {
		own, err := p.ownURIToward(ue.Source)
		if err != nil {
			st.Respond(storeFailed(req, err, log))
			return
		}
		sip.AddRecordRoute(out, own)
	}

	if out.Method != sip.INVITE {
		log.Info("forwarding", "leg", string(l), "to", targets[0].String())
		identity := func(resp *sip.Message) { p.ueResponse(l, req, resp) }
		final, err := st.ProxyWith(out, identity, targets...)
		if final != nil {
			identity(final)
		}
		ims.Finish(st, final, err)
		return
	}
	// Every target of one next hop is on the same side, the UE's or the
	// network's.
	stack, err := p.stackToward(targets[0])
	if err != nil {
		st.Respond(storeFailed(req, err, log))
		return
	}
	call := p.newSetup(st, l, ue, icid, log)
	if err := call.offer(out); err != nil {
		log.Warn("the SDP of the INVITE is not pointed at the media relay", "error", err.Error())
		st.Respond(p.refusalOf(req, err, sip.NewTag()))
		// The 500 ends the call, so a context already added goes too.
		call.end()
		return
	}
	log.Info("forwarding", "leg", string(l), "to", targets[0].String())
	call.forward(st, out, targets, stack)
}

// subsequent forwards a request within a dialog along its route set
// (RFC 3261 16.12), and keeps the Dialog up to date with it. A BYE that
// ends the dialog ends what the dialog holds (TS 24.229 5.2.8.2).
func (p *PCSCF) subsequent(st *sip.ServerTransaction, out *sip.Message, log *slog.Logger) {
	targets, toUE, err := p.nextHop(out)
	if errors.Is(err, errStore) {
		st.Respond(storeFailed(st.Request, err, log))
		return
	}
	if err != nil {
		log.Warn("cannot route the request", "error", err.Error())
		st.Respond(sip.NewResponse(st.Request, unroutable(out, err, 404), sip.NewTag()))
		return
	}
	request, response := requestFromUE, responseToUE
	if toUE {
		request, response = requestToUE, responseFromUE
	}
	crossBoundary(out, request)
	if toUE && isTargetRefresh(out.Method) {
		// 5.2.6.4.5 item 4. For a NOTIFY this is what keeps the P-CSCF
		// on the route of the subscription: the subscriber takes the
		// route set from the first NOTIFY (RFC 6665 4.3, 4.4.1).
		own, err := p.ownURIToward(targets[0])
		if err != nil {
			st.Respond(storeFailed(st.Request, err, log))
			return
		}
		sip.AddRecordRoute(out, own)
	}
	// Only the dialogs of INVITEs are kept, so a request of another
	// dialog, such as a NOTIFY, finds none. A request of another dialog
	// of a forked INVITE finds the Dialog of the dialog that its 2xx
	// confirmed, and changes nothing of it (ofAnotherDialog) but the
	// CSeq of its sender. That CSeq is the highest of the sender's
	// requests in any dialog of the INVITE, so that a BYE of the P-CSCF
	// in either dialog takes a number above all of them: the one that
	// ends a later 2xx of the other dialog (crossedCancel) as much as one
	// that releases the call, where a higher number is still in order
	// (RFC 3261 12.2.2).
	//
	// A PRACK may answer the offer of a reliable provisional response to
	// a re-INVITE without one, which the Dialog keeps (answeringPRACK).
	// Taking that offer is one step with the note of the CSeq, so that
	// however many times the PRACK comes the PCRF gets the answer once.
	key := subsequentKey(st.Request, toUE)
	var offered *ResponseOffer
	first := false
	d, known, err := p.store.UpdateDialog(context.Background(), key, func(d *Dialog) {
		d.noteRequest(st.Request, toUE)
		offered, first = nil, false
		if !d.ofAnotherDialog(st.Request, toUE) {
			offered, first = d.answeringPRACK(st.Request, toUE)
		}
	})
	if err != nil {
		// Without the Dialog the P-CSCF could not release the session
		// with the right CSeq, nor end what it holds after a BYE.
		st.Respond(storeFailed(st.Request, err, log))
		return
	}
	if known && d.Released {
		// TS 24.229 5.2.8.1.3: the P-CSCF is releasing the dialog itself.
		log.Info("answered a request within a dialog that the P-CSCF releases")
		st.Respond(sip.NewResponse(st.Request, 481, ""))
		return
	}
	// The icid-value of every request of the dialog and of its responses
	// is that of the INVITE.
	//
	// SIMPLIFIED: TS 24.229 5.2.6.3.5 step 7 and 5.2.6.3.9 step 3. A
	// request that the UE sends in a dialog other than that of an
	// INVITE, such as the refresh of its subscription, goes on without a
	// P-Charging-Vector: the P-CSCF keeps no such dialog, and so has no
	// icid-value of the request that started it. A response from the UE
	// in such a dialog takes the icid-value of the request it answers.
	charging, _ := sip.ChargingVectorOf(st.Request)
	if known && d.ICID != "" {
		charging.ICID = d.ICID
		if !toUE {
			p.chargeRequest(out, d.ICID)
		}
	}
	other := known && d.ofAnotherDialog(st.Request, toUE)
	if other && carriesSDP(out, d.Relay) {
		// The relay context and the policy session of the Dialog serve
		// the dialog that the 2xx confirmed. This SDP cannot go through
		// them without moving the media of that call, and as it came it
		// would take the media past the relay. So the P-CSCF answers the
		// request itself, as for an SDP that the relay does not take
		// (notRelayed), with 500 (RFC 3261 21.5.1), and leaves the
		// Dialog as it is.
		log.Warn("an SDP within another dialog of the forked INVITE: the request goes no further")
		st.Respond(sip.NewResponse(st.Request, 500, ""))
		return
	}
	kept := known && !other
	answer, unanswered, answered := func(*sip.Message) {}, func(*sip.Message, error) {}, func(*sip.Message, error) {}
	// ue is the address of the served UE as the P-CSCF sees it in this
	// request: where a request from the UE came from, or where one to the
	// UE goes.
	ue := st.Source.Addr.Addr()
	if toUE {
		ue = targets[0].Addr.Addr()
	}
	switch {
	case kept && offered != nil:
		if err := p.answerInRequest(out, d, *offered, first, toUE, log); err != nil {
			p.notRelayed(st, d, err, log)
			return
		}
	case kept && carriesSDP(out, d.Relay):
		answer, unanswered, answered, err = p.renegotiate(out, d, toUE, ue, log)
		if err != nil {
			p.notRelayed(st, d, err, log)
			return
		}
	case kept && withoutOffer(out, d.Relay):
		answer, unanswered, answered = p.offerInResponse(out, d, toUE, ue, log)
	}
	if kept && isTargetRefresh(out.Method) {
		renegotiated := answer
		answer = func(resp *sip.Message) {
			if resp.StatusCode < 300 {
				_, _, err := p.store.UpdateDialog(context.Background(), key, func(d *Dialog) { d.noteTargetRefresh(st.Request, resp, toUE) })
				if err != nil {
					// The response goes on; a release would send its BYE
					// to the targets that the dialog had before.
					log.Warn("the dialog keeps its old targets: the store failed", "error", err.Error())
				}
			}
			renegotiated(resp)
		}
	}
	relay := func(resp *sip.Message) {
		crossBoundary(resp, response)
		if toUE {
			p.chargeResponse(resp, charging)
		}
		answer(resp)
	}
	final, err := st.ProxyWith(out, relay, targets...)
	if final != nil {
		// Proxy passes on a 2xx to an INVITE itself, and leaves every
		// other final response to its user.
		relay(final)
	}
	unanswered(final, err)
	ims.Finish(st, final, err)
	answered(final, err)
	if kept && out.Method == sip.BYE && byeEndsDialog(final, err) {
		p.endDialog(key, d, log)
	}
}

// renegotiate handles the SDP in out, a request within the dialog d on
// its way to the next hop, such as an UPDATE that tells of reserved
// resources (RFC 3311, RFC 3312) or a re-INVITE that puts the call on
// hold (RFC 3261 14). The SDP of an UPDATE or a re-INVITE is an offer,
// which the 2xx answers (RFC 3311 3, RFC 3261 14.1). That of a PRACK is
// an offer too, unless the reliable response that the PRACK acknowledges
// carried an offer of a re-INVITE without one: the PRACK then has the
// answer (RFC 3262 5), which answerInRequest handles. An initial INVITE
// without an offer has no relay context, so the answer in its PRACK
// comes here and is left as it is (setup.offer). The SDP goes through
// the relay context of the dialog like the
// first offer. The first function it returns takes each response on its
// way back: with the answer the PCRF gets the changed service
// information in the policy session of the dialog (TS 29.214 A.1,
// 4.4.2), and the Dialog keeps where the relay now sends to each party
// (RelayContext.AccessRemote). An answer in a provisional response that
// is not reliable is no answer (RFC 3261 13.2.1), and moves the relay
// alone. What the PCRF gets is the service information of a session
// whose media are negotiated (TS 29.214 A.1), and the network reserves
// the resources of the media it names; were this SDP sent as that, a
// request that then fails would leave the bearer with the media of an
// offer that the session never took. The INVITE has no earlier media of
// its own to keep, so the P-CSCF does send the answer of an unreliable
// 183 to it (setup.authorize), which gives the early media of the call
// a bearer. The second and the third one are for subsequent to call
// with what ProxyWith returned, before the final response goes on and
// once it has gone. ue is the address of the served UE.
//
// A final response other than 2xx, or none, leaves the session as it was
// before the request (RFC 3261 14.1, RFC 3311 5.3): the party that
// offered takes its media where the last offer and answer said, though
// the P-CSCF told the relay where the offer says when it passed the offer
// on. So the second function has the termination that faces that party
// send there again (goBack). It does so before the response goes on, so
// that the party finds the relay as it was when it sends its next offer,
// which may follow the response at once. An answer that showed in a
// provisional response that is not reliable is no answer (RFC 3261
// 13.2.1), and the termination that faces the other party goes back
// too. When the relay does not take the change back, the termination
// keeps sending where the party no longer takes the media, and the
// P-CSCF releases the dialog once the response has gone, as for an
// answer that the relay did not take. An answer that the relay took in a
// reliable provisional response is done, and the Dialog and the PCRF
// have it (imsalg.Answered). An error to the re-INVITE all the same
// leaves the session before the re-INVITE, with preconditions or
// without, and though an UPDATE within the re-INVITE has done an offer
// and answer since (RFC 3261 14.1, RFC 6337 3.4, RFC 6141 3.1, 3.2). The
// UAC holds that session again (RFC 6141 3.7), and the P-CSCF follows
// it, as imsalg.Rollback.Undo has it. So the offer and answer before the
// request are the last again: takeBack has the Dialog keep those again
// and the PCRF get their service information again, and both
// terminations go back there from where the Dialog had them send until
// then. A termination that sends for the offer of another request that
// has no answer yet, such as an UPDATE that the UAS sent before its
// error or one of the UAC that crossed it, stays. That offer has done no
// offer and answer (RFC 3264 4), so the error has none of it to undo,
// and the party that sent it is ready to receive where it says as well
// as where the last offer and answer said (RFC 3264 8.3.1). Staying
// keeps the relay in step with the Dialog when the 2xx of that request
// then completes an offer and answer after the re-INVITE has ended,
// which the relay, the Dialog and the PCRF take as any other; its
// failure puts its own termination back where the Dialog says, which is
// then before the re-INVITE. RFC 6141 3.5 leaves such a crossing to the
// new offer of the UAC (RFC 6141 3.4), so letting that offer and answer
// stand is the choice of this implementation: a party may as well take
// the UPDATE as gone with the re-INVITE, until that new offer. The
// Dialog names that request (RelayContext.AccessOffer) from the moment
// the P-CSCF passes its offer on until its answer is done or it has
// ended, since the error may pass another instance. A UAS that did not
// go back after a change that it executed is brought in line by the new
// offer of the UAC (RFC 6141 3.4), which goes through the relay as any
// other. Which terminations go back, and when
// the offer and answer are undone, imsalg.Answer.Rollback says.
//
// When the SDP is not pointed at the relay, renegotiate returns the
// error, and the request goes no further: the P-CSCF, as an IMS-ALG, is
// to pass on an SDP of its own with the address of the relay (TS 24.229
// 6.7.2.1), and has none. notRelayed answers the request.
//
// When the relay does not take the answer, the response goes on as it
// came, since it is the final response of the request and the party
// that answered has taken the offer already. The PCRF does not get that
// answer, and the P-CSCF then releases the dialog (TS 24.229 5.2.8.1).
// TS 24.229 names no procedure for this. The nearest is that of 6.2 for
// a 200 whose SDP offer has media that the local policy does not allow:
// the P-CSCF passes it on and, once the ACK with the answer has come,
// releases the session with the BYEs of 5.2.8.1.2. Those carry the
// Reason 488 (5.2.8.1.2 items 1 d, 2, 3 c and 4), as the parties asked
// for media that the network does not allow. Here they asked for
// nothing wrong, and the BYEs carry the 503 of lost resources. As in
// 6.2, the release of a re-INVITE waits for the ACK of its 2xx, at most
// ackWait; that of an UPDATE, which has no ACK, starts once the 2xx has
// gone. Either way no BYE can overtake the 2xx. When the answer that the
// relay did not take came in a 1xx and the re-INVITE then ends with a
// final response other than 2xx, or with none, no ACK passes the P-CSCF
// (RFC 3261 17.1.1.3: the ACK of such a response goes hop by hop), and
// the release goes on once that response has gone. A failure after the
// relay took the answer of the request, in a 2xx or a reliable
// provisional response, is that of a retransmitted 2xx to a re-INVITE,
// and changes nothing. One after it took the SDP of a provisional
// response that is not reliable is not: that SDP is no answer (RFC 3261
// 13.2.1), so the answer of the request is the one that the relay did
// not take, and the P-CSCF releases the dialog. Once the release is
// under way, the P-CSCF leaves the responses alone.
//
// SIMPLIFIED: TS 29.214 4.4.2. When the PCRF refuses the changed
// service information, the P-CSCF only logs it, and the session stays
// authorised as it was: the far end has given its answer by then. TS
// 24.229 V20.1.0 has a procedure for refused resources only for the
// initial INVITE (5.2.7.2).
func (p *PCSCF) renegotiate(out *sip.Message, d Dialog, toUE bool, ue netip.Addr, log *slog.Logger) (answer func(*sip.Message), unanswered, answered func(final *sip.Message, err error), err error) {
	received := out.Body
	cseq, _ := sip.ParseCSeq(out.Get("CSeq"))
	mine := RequestOffer{CSeq: cseq.Number, ToUE: toUE}
	// The Dialog names this request from here until its answer is done
	// or it has ended, whichever comes first (RelayContext.AccessOffer):
	// the write that keeps a done answer forgets it, and settle does
	// otherwise. settled is set once the Store has forgotten it.
	p.noteOffer(d, mine, log)
	settled := false
	settle := func() {
		if !settled {
			settled = p.settle(d, mine, log)
		}
	}
	offered, err := p.relaySDP(out, d.Relay, toUE)
	if err != nil {
		settle()
		return nil, nil, nil, err
	}
	offer := ueSide(received, out.Body, toUE)
	// releasing is the release of the dialog that this request has called
	// for: for an answer that the relay did not take, or once the relay
	// has not gone back after a response other than 2xx. stage is how far
	// the answer that the relay took has come: only a 2xx or a reliable
	// provisional response carries it (RFC 3261 13.2.1). The SDP of a
	// provisional response that is not reliable may show that answer
	// before it comes, and previewed is where the relay then sends to the
	// party that answers. carried is where it sends to that party once a
	// reliable provisional response has carried the answer. unrecorded is
	// set when the Store failed to keep that answer.
	authorized, unrecorded := false, false
	releasing := noRelease
	stage := imsalg.Unanswered
	var previewed, carried netip.AddrPort
	// told is the relay context as the responses of this request have
	// left it: where each termination was last told to send. A response
	// that tells it the same again, such as the 2xx after a 183 with the
	// same SDP or a retransmitted 2xx, moves nothing, and so asks for no
	// latching again (relatching): that would let a late packet from where
	// the UE sent before take the termination back there.
	var told *RelayContext
	if d.Relay != nil {
		c := *d.Relay
		told = &c
	}
	unanswered = func(final *sip.Message, err error) {
		// The request has ended. A final response has had answer forget
		// its offer already; this is for a request that ended without one,
		// such as one that timed out.
		settle()
		if releasing != noRelease || answeredWith2xx(final, err) {
			return
		}
		// The session is as it was before the request (RFC 3261 14.1), on
		// both sides once a provisional response has shown or carried an
		// answer.
		back := stage.Rollback(true)
		moved := previewed
		if stage.Done() {
			moved = carried
		}
		// The last offer and answer that are done are those that the
		// Dialog keeps now: another request, such as a re-INVITE whose
		// answer crossed this UPDATE (RFC 6337 4.1), may have done one
		// since this request came. Only an Undo goes back to the Dialog as
		// it was then, before the offer and answer of this request, and
		// takeBack has the Dialog keep that again. The offers and answers
		// of other requests within this one go with it, such as those of
		// an UPDATE (imsalg.Rollback.Undo), so each termination goes from
		// where it sends now (sendingFrom).
		//
		// A termination that sends for the offer of another request that
		// has no answer yet, such as an UPDATE within this one that the UAS
		// sent before its error, stays where that offer has it send, so that
		// the answer of that request or its failure moves it later. That
		// offer has done no offer and answer (RFC 3264 4), so this failure
		// has none of it to undo. now is the Dialog that tells it.
		rc, uac, uas := d.Relay, offered, moved
		var now *RelayContext
		switch {
		case back.Undo:
			if now = p.takeBack(d, log); now != nil {
				uac = sendingFrom(d.Relay, now, facingSender(toUE), offered, unrecorded)
				uas = sendingFrom(d.Relay, now, facingSender(!toUE), moved, unrecorded)
			}
		default:
			rc = p.relayNow(d, log)
			now = rc
		}
		if now != nil {
			back.FacingUAC = back.FacingUAC && !now.awaitsOther(facingSender(toUE), mine)
			back.FacingUAS = back.FacingUAS && !now.awaitsOther(facingSender(!toUE), mine)
		}
		if (back.FacingUAC && !p.goBack(rc, facingSender(toUE), uac, log)) ||
			(back.FacingUAS && !p.goBack(rc, facingSender(!toUE), uas, log)) {
			releasing = releaseWhenEnded
		}
	}
	answered = func(final *sip.Message, err error) {
		p.finishRelease(releasing, d.Key, final, err, log)
	}
	answer = func(resp *sip.Message) {
		if resp.StatusCode >= 200 {
			// The final response ends the request, whatever it carries: a
			// 2xx without an answer, or after an answer that only a
			// provisional response that is not reliable showed, ends the
			// offer as much as an error does. The Dialog forgets the offer
			// before the response goes on, so that the next offer of that
			// party finds the termination free (RelayContext.offering).
			defer settle()
		}
		if releasing != noRelease || resp.StatusCode >= 300 || !carriesSDP(resp, d.Relay) {
			return
		}
		received := resp.Body
		sent, err := p.relaySDP(resp, told, !toUE)
		if err == nil && told != nil {
			told = told.agreeing(facingSender(!toUE), sent)
		}
		if err != nil {
			log.Warn("media relay refused the answer", "error", err.Error())
			if !stage.Done() {
				releasing = releaseWhenEnded
				if out.Method == sip.INVITE {
					// The mark is in the Store before the 2xx goes on, so
					// the ACK cannot pass the P-CSCF first.
					releasing = releaseAfterACK
					p.release(d.Key, SDPNotRelayed, true, log)
				}
			}
			return
		}
		kind := imsalg.ResponseOf(resp)
		done := stage.Done()
		stage = stage.Next(kind, true)
		if kind == imsalg.Unreliable {
			// The SDP of a provisional response that is not reliable is no
			// answer (RFC 3261 13.2.1). The relay sends where it says, so
			// that early media of the session being renegotiated reaches the
			// party that offered, and goBack takes that back when the request
			// fails. Nothing else of the session follows it: the media that
			// the dialog keeps and that the PCRF has authorised stay those of
			// the last offer and answer that are done, which is what the
			// session carries until this offer is answered.
			previewed = sent
			return
		}
		// Once the answer is done, the SDP of a later response repeats it
		// (RFC 6337 3.1.1). A UAS sends every SDP of its responses the
		// same, or none after the answer in a reliable one (the UAS
		// behavior there). One whose later SDP differs has had it go
		// through the relay above all the same, so the termination facing
		// that UAS sends where the later SDP says, while the Dialog keeps
		// the first one, which is the one that the UAC holds to.
		if !done && d.Relay != nil {
			_, _, err := p.store.UpdateDialog(context.Background(), d.Key, func(d *Dialog) {
				if d.Relay != nil {
					d.Relay = d.Relay.agreeing(facingSender(toUE), offered).agreeing(facingSender(!toUE), sent).settling(mine)
				}
			})
			if err != nil {
				// The response goes on; a later offer that gets no 2xx puts
				// the relay back where the offer and answer before this one
				// said.
				log.Warn("the dialog keeps the offer and answer before this one: the store failed", "error", err.Error())
				unrecorded = true
			} else {
				settled = true
			}
		}
		if !done {
			carried = sent
		}
		// A 2xx to a re-INVITE comes again until its ACK arrives.
		if authorized || d.PolicySession == "" || p.policy == nil {
			return
		}
		authorized = true
		media := AuthorizedMedia{UE: ue, SDP: policy.OfferAnswer{Offer: offer, Answer: ueSide(received, resp.Body, !toUE), UEOffered: !toUE}}
		_, err = p.policy.AuthorizeMedia(context.Background(), policy.MediaRequest{
			Session:   d.PolicySession,
			UE:        media.UE,
			SDP:       media.SDP,
			Subscribe: mediaEvents,
		})
		if err != nil {
			log.Warn("the PCRF refused the changed media", "policy_session", string(d.PolicySession), "error", err.Error())
			return
		}
		log.Info("changed media authorised", "policy_session", string(d.PolicySession))
		p.noteAuthorized(d.Key, media, log)
	}
	return answer, unanswered, answered, nil
}

// offerInResponse handles the SDP of the responses to out, a re-INVITE
// within the dialog d that carries no offer of its own. The offer then
// comes in the 2xx and the answer in the ACK (RFC 3261 13.2.1, 14.1),
// or in a reliable provisional response and the answer in its PRACK
// (RFC 3262 5): the other way round from a re-INVITE that offers, which
// renegotiate handles. ue is the address of the served UE.
//
// The function it returns takes each response on its way back. The offer
// goes through the relay context of the dialog like any other SDP
// (relaySDP): the termination that faces the party that offered learns
// where that party now takes its media, and the party that receives the
// offer hears the address of the other termination (TS 24.229 6.7.2.1).
// That party is already listening where it offered (RFC 3264 8.3.1), so
// the Dialog keeps where the relay now sends to it at once, as such an
// offer is answered rather than turned down. The offer stays in the
// Dialog until the ACK or the PRACK brings the answer, which forwardACK
// or subsequent then puts through the relay and sends to the PCRF with
// this offer (answerInRequest, TS 29.214 A.1). A 2xx that repeats the
// offer of a reliable provisional response leaves the offer that the
// Dialog keeps as it was, so that its ACK does not have the PCRF get the
// answer again.
//
// When the relay does not take the offer, the P-CSCF has no SDP of its
// own with the relay's address to pass on (TS 24.229 6.7.2.1). The 2xx
// is the final response of the request and goes on as it came, as a
// response whose answer the relay did not take does (renegotiate), and
// the P-CSCF releases the dialog (TS 24.229 5.2.8.1) once the ACK of
// that 2xx has passed, so that no BYE overtakes it. The Dialog then
// keeps no offer, and the answer of that ACK goes neither to the relay
// nor to the PCRF. For an offer in a reliable provisional response, the
// Dialog keeps that the relay did not take it (keepNotRelayed): the SDP
// of the PRACK of that response is the answer to the offer (RFC 3262 5)
// and no offer of its own (RFC 6337 2.2), and it goes on as it came, to
// neither the relay nor the PCRF (answerInRequest), as that of the ACK
// does. A failure after the relay took the offer of
// this request is that of a retransmitted response, and changes nothing.
// When the offer that the relay did not take came in a provisional
// response, reliable or not, and the re-INVITE then ends with a final
// response other than 2xx, or with none, no such ACK comes (RFC 3261
// 17.1.1.2, 17.2.1), and the release goes on once that response has
// gone (sdpRelease).
//
// The SDP of a provisional response that is not reliable only shows the
// offer before it comes (RFC 3261 13.2.1), and moves the relay all the
// same, so that early media of the session being changed passes. When
// the request then gets no 2xx, the session is as it was before it
// (14.1): the termination that faces the party that offered goes back
// where the last offer and answer said (goBack), and the P-CSCF
// releases the dialog when the relay does not take it back. The offer of
// a reliable provisional response is no offer and answer either until
// its PRACK brings the answer (RFC 3262 5), and a final response other
// than 2xx before that PRACK takes it back the same way (RFC 3261 14.1,
// RFC 6141 3.3): the Dialog keeps again where the termination sent
// before it. Once the PRACK has answered the offer of a reliable
// provisional response, that offer and answer are done, and an error
// response after it takes the session back to that before the
// re-INVITE all the same (RFC 6141 3.1, RFC 6337 3.4), as after an
// answer in a reliable provisional response to a re-INVITE that offers:
// takeBack puts the Dialog and the PCRF back, and both terminations go
// back with them (imsalg.Rollback.Undo). When the Store failed to keep
// the answer of the PRACK, the Dialog shows no move of the termination
// facing the party that answered, and that termination keeps sending
// where the PRACK said. An error response that passes while the PRACK
// is still on its way through the P-CSCF, between the step of the Store
// that notes its answer and the writes of answerInRequest, leaves the
// offer and answer of the PRACK in the relay, the Dialog and the PCRF:
// the UAS sent that error before it had the answer.
func (p *PCSCF) offerInResponse(out *sip.Message, d Dialog, toUE bool, ue netip.Addr, log *slog.Logger) (answer func(*sip.Message), unanswered, answered func(final *sip.Message, err error)) {
	cseq, _ := sip.ParseCSeq(out.Get("CSeq"))
	// told is the relay context as the responses of this request have
	// left it, which keeps a response that tells it the same again from
	// asking for latching again (renegotiate).
	var told *RelayContext
	if d.Relay != nil {
		c := *d.Relay
		told = &c
	}
	// stage is how far the offer of a response has come, moved is where
	// the SDP of the responses has had the relay send to the party that
	// offers, and releasing is the release of the dialog that this
	// request has called for (renegotiate).
	stage := imsalg.Unanswered
	releasing := noRelease
	var moved netip.AddrPort
	unanswered = func(final *sip.Message, err error) {
		if releasing != noRelease || answeredWith2xx(final, err) || stage.Rollback(false) == (imsalg.Rollback{}) {
			return
		}
		// The request got no 2xx, so the session is as it was before it
		// (RFC 3261 14.1). An offer that no PRACK has answered yet is no
		// offer and answer, and the Dialog keeps the address that the
		// termination facing the party that offered sent to before it, if
		// no other request has done an offer and answer on that side
		// since. Once the PRACK has answered the offer of a reliable
		// provisional response, that offer and answer are done
		// (imsalg.Answer.AnswerInPRACK), and they go as those of a
		// re-INVITE that offers do (renegotiate).
		side := facingSender(!toUE)
		rc := d.Relay
		//
		// Whether the PRACK has answered, and the withdrawal of the offer
		// when it has not, are one step in the Store: a PRACK that crosses
		// the final response either answered first, and its offer and
		// answer go back with the re-INVITE, or finds the offer Withdrawn,
		// and changes nothing.
		now, known, err := p.store.UpdateDialog(context.Background(), d.Key, func(now *Dialog) {
			if stage != imsalg.Offered || now.answeredInPRACK(cseq.Number, toUE) {
				return
			}
			now.withdraw(cseq.Number, toUE)
			if now.Relay != nil && d.Relay != nil && now.Relay.agreed(side) == moved {
				now.Relay = now.Relay.agreeing(side, d.Relay.agreed(side))
			}
		})
		switch {
		case err != nil:
			log.Warn("the relay goes back where the last offer and answer said when the request came: the store failed", "error", err.Error())
		case known:
			if stage == imsalg.Offered && now.answeredInPRACK(cseq.Number, toUE) {
				stage = stage.AnswerInPRACK()
			}
			rc = now.Relay
		}
		back := stage.Rollback(false)
		if back.Undo {
			// takeBack has the Dialog and the PCRF have the offer and answer
			// before the re-INVITE again, and both terminations go back
			// there from where the Dialog had them send until then: the one
			// facing the party that offered from its offer, the other from
			// the answer of the PRACK. A termination that sends for the
			// offer of another request that has no answer yet stays
			// (renegotiate).
			failed := RequestOffer{CSeq: cseq.Number, ToUE: toUE}
			if kept := p.takeBack(d, log); kept != nil {
				rc = kept
			}
			uac := facingSender(toUE)
			if rc != nil && ((!rc.awaitsOther(uac, failed) && !p.goBack(d.Relay, uac, rc.agreed(uac), log)) ||
				(!rc.awaitsOther(side, failed) && !p.goBack(d.Relay, side, rc.agreed(side), log))) {
				releasing = releaseWhenEnded
			}
			return
		}
		if back.FacingUAS && !p.goBack(rc, side, moved, log) {
			releasing = releaseWhenEnded
		}
	}
	answered = func(final *sip.Message, err error) {
		p.finishRelease(releasing, d.Key, final, err, log)
	}
	answer = func(resp *sip.Message) {
		if releasing != noRelease || resp.StatusCode >= 300 || !carriesSDP(resp, d.Relay) {
			return
		}
		received := resp.Body
		sent, err := p.relaySDP(resp, told, !toUE)
		if err != nil {
			log.Warn("media relay refused the offer of the response", "status", resp.StatusCode, "error", err.Error())
			if !stage.Done() {
				releasing = releaseAfterACK
				if resp.StatusCode < 200 && resp.Requires(sip.Option100rel) {
					p.keepNotRelayed(d.Key, cseq.Number, toUE, resp, log)
				}
				p.release(d.Key, SDPNotRelayed, true, log)
			}
			return
		}
		if told != nil {
			told = told.agreeing(facingSender(!toUE), sent)
		}
		// Only a 2xx or a reliable provisional response carries the offer
		// (RFC 3261 13.2.1); the SDP of one that is not reliable shows it
		// before it comes, and a refusal of the offer after it still
		// releases the dialog.
		kind := imsalg.ResponseOf(resp)
		stage = stage.Next(kind, false)
		moved = sent
		if kind == imsalg.Unreliable {
			return
		}
		offer := ResponseOffer{CSeq: cseq.Number, ToUE: toUE, SDP: ueSide(received, resp.Body, !toUE), UE: ue}
		if resp.StatusCode < 200 {
			// The offer of a reliable provisional response is answered in
			// the PRACK of that response (RFC 3262 5), not in the ACK.
			offer.RSeq, _ = sip.ParseRSeq(resp.Get("RSeq"))
		}
		_, _, err = p.store.UpdateDialog(context.Background(), d.Key, func(d *Dialog) {
			// A response that comes again carries the same offer: a 2xx
			// until its ACK comes (RFC 3261 13.3.1.4), a reliable
			// provisional response until its PRACK does (RFC 3262 3). So
			// does a 2xx or a later reliable provisional response that
			// repeats the offer that the PRACK has answered (RFC 3262 5).
			// Each leaves the offer that the Dialog keeps, and whether the
			// PCRF has its answer, as they were (Dialog.answering). The
			// address of the termination facing the UAS follows each of
			// them, so a later SDP that differs, which a UAS does not send
			// (RFC 6337 3.1.1, UAS behavior), moves it in the Dialog too.
			if d.PendingOffer == nil || d.PendingOffer.CSeq != offer.CSeq || d.PendingOffer.ToUE != offer.ToUE {
				d.PendingOffer = &offer
			}
			if d.Relay != nil {
				d.Relay = d.Relay.agreeing(facingSender(!toUE), sent)
			}
		})
		if err == nil {
			return
		}
		// Without the offer the answer of the ACK or the PRACK cannot reach
		// the PCRF, and the ACK goes on as it came, which would take the
		// media of the party that answers past the relay. So the P-CSCF
		// releases the dialog, as for an offer that the relay did not take.
		log.Warn("the answer to the offer of the response cannot reach the PCRF: the store failed", "status", resp.StatusCode, "error", err.Error())
		releasing = releaseAfterACK
		p.release(d.Key, SDPNotRelayed, true, log)
	}
	return answer, unanswered, answered
}

// keepNotRelayed has the Dialog of key keep that the relay did not take
// the offer of resp, a reliable provisional response to the re-INVITE
// with the CSeq number cseq, which went towards the UE when toUE is set
// (ResponseOffer.NotRelayed). The PRACK of resp then carries the answer
// to that offer (RFC 3262 5), which answeringPRACK finds, rather than an
// SDP that renegotiate would take for an offer of its own.
func (p *PCSCF) keepNotRelayed(key DialogKey, cseq uint32, toUE bool, resp *sip.Message, log *slog.Logger) {
	rseq, _ := sip.ParseRSeq(resp.Get("RSeq"))
	offer := ResponseOffer{CSeq: cseq, ToUE: toUE, RSeq: rseq, NotRelayed: true}
	_, _, err := p.store.UpdateDialog(context.Background(), key, func(d *Dialog) { d.PendingOffer = &offer })
	if err != nil {
		// The PRACK then goes to renegotiate, which puts its answer
		// through the relay as an offer. The release is under way all the
		// same.
		log.Warn("the answer in the PRACK of the response may reach the media relay: the store failed", "status", resp.StatusCode, "error", err.Error())
	}
}

// answerInRequest points the SDP answer in out at the relay context of
// the dialog d, and gives the PCRF the service information of the media
// that the offer and this answer agree on (TS 29.214 A.1). out is the
// request that answers the offer of a response to a re-INVITE without
// one: the ACK of the 2xx (RFC 3261 14.1), or the PRACK of a reliable
// provisional response (RFC 3262 5). offered is what the Dialog kept of
// that offer, and first is false for a request that comes again, whose
// answer the PCRF has already (Dialog.answering, Dialog.answeringPRACK).
// The PCRF gets it as the request passes, as it gets the answer of a
// response: once the answer has been sent, the UAs set the session up
// as the offer and the answer say, even before the INVITE has its final
// response (RFC 3262 5). It returns the error of the relay when the
// relay did not take the answer.
//
// The P-CSCF then has no answer of its own with the relay's address to
// pass on (TS 24.229 6.7.2.1), and the request goes no further. For an
// ACK, which takes no response, forwardACK releases the dialog (TS
// 24.229 5.2.8.1), as the P-CSCF does for an answer in a response that
// the relay did not take (renegotiate). The party that offered sends its
// 2xx again until the BYE comes, or until it gives up waiting for the
// ACK (RFC 3261 13.3.1.4). A PRACK gets the response of notRelayed,
// which releases the dialog.
//
// An offer that the relay did not take (ResponseOffer.NotRelayed) went
// on as it came, and the P-CSCF is releasing the dialog. The answer to
// it names the media of the party that answered as that offer got
// there, so out goes on as it came too: put through the relay, it would
// pair an offer past the relay with an answer at the relay, and the
// PCRF would get media that the session is ending without.
//
// The answer to an offer that the re-INVITE's final response withdrew
// (ResponseOffer.Withdrawn) is no answer: that final response left the
// session as it was before the re-INVITE (RFC 3261 14.1). The relay and
// the Dialog stay as the rollback left them, and the PCRF gets nothing.
// out still names the relay rather than the party that answered, as
// every SDP that the P-CSCF passes on does (TS 24.229 6.7.2.1).
func (p *PCSCF) answerInRequest(out *sip.Message, d Dialog, offered ResponseOffer, first, toUE bool, log *slog.Logger) error {
	switch {
	case offered.NotRelayed:
		return nil
	case offered.Withdrawn:
		return showRelay(out, d.Relay, toUE)
	}
	received := out.Body
	sent, err := p.relaySDP(out, d.Relay, toUE)
	if err != nil {
		log.Warn("media relay refused the answer in the request", "error", err.Error())
		return err
	}
	if d.Relay != nil {
		_, _, err := p.store.UpdateDialog(context.Background(), d.Key, func(d *Dialog) {
			if d.Relay != nil {
				d.Relay = d.Relay.agreeing(facingSender(toUE), sent)
			}
		})
		if err != nil {
			// A later offer that gets no 2xx puts the relay back where the
			// offer and answer before this one said (goBack).
			log.Warn("the dialog keeps the offer and answer before this one: the store failed", "error", err.Error())
		}
	}
	if !first || d.PolicySession == "" || p.policy == nil {
		return nil
	}
	media := AuthorizedMedia{UE: offered.UE, SDP: policy.OfferAnswer{Offer: offered.SDP, Answer: ueSide(received, out.Body, toUE), UEOffered: toUE}}
	_, err = p.policy.AuthorizeMedia(context.Background(), policy.MediaRequest{
		Session:   d.PolicySession,
		UE:        media.UE,
		SDP:       media.SDP,
		Subscribe: mediaEvents,
	})
	if err != nil {
		log.Warn("the PCRF refused the changed media", "policy_session", string(d.PolicySession), "error", err.Error())
		return nil
	}
	log.Info("changed media authorised", "policy_session", string(d.PolicySession))
	p.noteAuthorized(d.Key, media, log)
	return nil
}

// noteAuthorized keeps media in the Dialog of key as the offer and
// answer whose service information the PCRF got last
// (Dialog.Authorized). When the Store fails, the Dialog keeps the media
// before them, which the PCRF gets again only after a re-INVITE whose
// answer came in a reliable provisional response and that then fails
// (takeBack).
func (p *PCSCF) noteAuthorized(key DialogKey, media AuthorizedMedia, log *slog.Logger) {
	_, _, err := p.store.UpdateDialog(context.Background(), key, func(d *Dialog) { d.Authorized = &media })
	if err != nil {
		log.Warn("the dialog keeps the media authorised before these: the store failed", "error", err.Error())
	}
}

// takeBack puts the Dialog and the PCRF back to d, the Dialog as it was
// before a re-INVITE whose answer came in a reliable provisional
// response, or whose offer came in one and was answered in its PRACK,
// and that then got no 2xx (renegotiate, offerInResponse). The session is as it
// was before the request (RFC 3261 14.1), so the last offer and answer
// are again those before it. That holds
// though other offers and answers were done within the re-INVITE, such
// as that of an UPDATE: the UAC has the session parameters before the
// re-INVITE again after the error all the same (RFC 6337 3.4,
// imsalg.Rollback.Undo). takeBack returns the relay context as the
// Store kept it until then, where each termination sends for the last
// offer and answer that this request or another one within it did, from
// which goBack has each go back; nil when the Store failed or no longer
// has the dialog. The UPDATE may have passed another instance, so only
// the Store tells where the relay sends. The offer of another request
// that has no answer yet stays in the Dialog (RelayContext.AccessOffer),
// and the relay context that takeBack returns names it.
//
// So takeBack runs before the relay is told anything, and the PCRF and
// the Dialog have the media before the re-INVITE before the relay does.
// When the relay then does not take a termination back, the P-CSCF
// releases the dialog (renegotiate): the release frees the policy
// session and the relay context that the Dialog names, which takeBack
// does not change, so nothing of what it wrote outlives the call.
//
// The PCRF got the service information of that answer, as the P-CSCF
// sends it for every SIP message with an SDP answer (TS 29.214 A.1).
// With preconditions that is when it is needed: the UE reserves the
// resources of the new media before it can use them, and gives the
// change up when it cannot (TS 24.229 6.1.4.2 item b, 6.1.4.3). After the
// error the bearer would carry the media of a change that the session
// no longer has, so the PCRF gets the service information of the offer
// and answer before it again, as the P-CSCF may change the service
// information of the session at any time (TS 29.214 4.4.2). When the PCRF
// refuses it, the P-CSCF only logs it, as for any changed service
// information, and the Dialog keeps the media that the PCRF still has.
// When the Dialog keeps no media from before the re-INVITE, as when the
// Store missed them, the PCRF keeps those of the failed answer until the
// next answer or the end of the call: the P-CSCF has no service
// information of that session to send, and so cannot tell which flows
// to disable either (TS 29.214 4.4.3).
func (p *PCSCF) takeBack(d Dialog, log *slog.Logger) (now *RelayContext) {
	authorized := d.Authorized
	if d.Authorized != nil && d.PolicySession != "" && p.policy != nil {
		_, err := p.policy.AuthorizeMedia(context.Background(), policy.MediaRequest{
			Session:   d.PolicySession,
			UE:        d.Authorized.UE,
			SDP:       d.Authorized.SDP,
			Subscribe: mediaEvents,
		})
		if err != nil {
			log.Warn("the PCRF refused the media before the re-INVITE", "policy_session", string(d.PolicySession), "error", err.Error())
			authorized = nil
		} else {
			log.Info("the media before the re-INVITE authorised again", "policy_session", string(d.PolicySession))
		}
	}
	_, _, err := p.store.UpdateDialog(context.Background(), d.Key, func(kept *Dialog) {
		now = kept.Relay
		if kept.Relay != nil && d.Relay != nil {
			kept.Relay = kept.Relay.agreeing(agw.Access, d.Relay.AccessRemote).agreeing(agw.Core, d.Relay.CoreRemote)
		}
		if authorized != nil {
			kept.Authorized = authorized
		}
	})
	if err != nil {
		// A later offer that gets no 2xx puts the relay back where the
		// offer and answer of the failed re-INVITE said.
		log.Warn("the dialog keeps the offer and answer of the failed re-INVITE: the store failed", "error", err.Error())
		return nil
	}
	return now
}

// sendingFrom is where side, a termination of a re-INVITE that takeBack
// undoes, sends now. That is where the Dialog that the Store kept until
// then, kept, had it send: another request within the re-INVITE, such
// as an UPDATE through another instance, may have moved it since, which
// only the Store tells. When the Store failed to keep the answer of this
// request (unrecorded), though the relay took it, a Dialog that still
// has side where it sent before the re-INVITE, before, shows no move
// since, and side sends where this request had it send, own. That is
// also where it sent before when this request did not move it, from
// which goBack tells it nothing.
func sendingFrom(before, kept *RelayContext, side agw.TerminationID, own netip.AddrPort, unrecorded bool) netip.AddrPort {
	now := kept.agreed(side)
	if unrecorded && before != nil && now == before.agreed(side) {
		return own
	}
	return now
}

// noteOffer has the Dialog of d keep that the termination facing the
// party that sent the request o sends for its offer
// (RelayContext.AccessOffer), before renegotiate tells the relay so. The
// error of a re-INVITE that o is within may pass another instance, and
// only the Store tells it that this termination is not its own to put
// back. When the Store fails, such an error takes the termination back
// all the same: once the answer to o has come, it sends where the
// offer and answer before the re-INVITE said, while the Dialog has it
// send where o offered, until the next offer.
//
// settle has the Dialog forget o again once o has ended. When the Store
// fails then as well, both for the answer of o and for its end, the
// Dialog keeps naming o: a later re-INVITE whose error undoes its offer
// and answer then leaves that termination as it is, and a later offer
// of that party takes no note of its own (RelayContext.offering), until
// the dialog ends.
func (p *PCSCF) noteOffer(d Dialog, o RequestOffer, log *slog.Logger) {
	if d.Relay == nil {
		return
	}
	_, _, err := p.store.UpdateDialog(context.Background(), d.Key, func(d *Dialog) {
		if d.Relay != nil {
			d.Relay = d.Relay.offering(o)
		}
	})
	if err != nil {
		log.Warn("the dialog does not keep the offer on its way: the store failed", "error", err.Error())
	}
}

// settle has the Dialog of d forget that a termination sends for the
// offer of o (noteOffer), as o has ended. It reports whether the Dialog
// no longer names o: false when the Store failed.
func (p *PCSCF) settle(d Dialog, o RequestOffer, log *slog.Logger) bool {
	if d.Relay == nil {
		return true
	}
	_, _, err := p.store.UpdateDialog(context.Background(), d.Key, func(d *Dialog) {
		if d.Relay != nil {
			d.Relay = d.Relay.settling(o)
		}
	})
	if err != nil {
		log.Warn("the dialog still names the offer of a request that has ended: the store failed", "error", err.Error())
		return false
	}
	return true
}

// relayNow is the relay context of the dialog d as the Store keeps it
// now, with the addresses of the last offer and answer that are done,
// for the request of d that has failed. When the Store fails, or no
// longer has the dialog, it is that of d, the Dialog as it was when the
// request came. The Store has no plain read of a dialog, so relayNow
// reads it with an UpdateDialog that changes nothing.
func (p *PCSCF) relayNow(d Dialog, log *slog.Logger) *RelayContext {
	now, known, err := p.store.UpdateDialog(context.Background(), d.Key, func(*Dialog) {})
	if err != nil || !known {
		if err != nil {
			log.Warn("the relay goes back where the last offer and answer said when the request came: the store failed", "error", err.Error())
		}
		return d.Relay
	}
	return now.Relay
}

// goBack has side, the termination of rc that faces the party of an
// offer that got no 2xx, send where the last offer and answer said, when
// that offer told it to send elsewhere, to offered (renegotiate). It is
// Configure AGW Connection Point (TS 29.334 5.17.2.3) like the Modify of
// the offer, and reports false when the relay did not take the change
// back. A Dialog that keeps no last offer and answer, as one of a P-CSCF
// that kept none, leaves the relay as it is.
//
// The way back is a move like the way out, so it asks the termination
// that faces the UE to latch again as well (relatching). A UE that had
// already moved its media takes it where the last offer and answer said
// again (RFC 3261 14.1), and the termination follows it there.
func (p *PCSCF) goBack(rc *RelayContext, side agw.TerminationID, offered netip.AddrPort, log *slog.Logger) bool {
	if rc == nil {
		return true
	}
	agreed := rc.agreed(side)
	if !offered.IsValid() || !agreed.IsValid() || offered == agreed {
		return true
	}
	relay, err := p.relayOf(*rc)
	if err == nil {
		ctx, cancel := relayContext()
		err = relay.Modify(ctx, rc.ID, side, agw.TerminationRequest{Remote: agreed, Latch: relatching(rc, side, offered, agreed),
			RemoteSourceAddressFiltering: filtering(rc, side, agreed)})
		cancel()
	}
	if err != nil {
		log.Warn("the media relay does not go back to the last offer and answer: the P-CSCF releases the dialog",
			"context", rc.ID, "termination", string(side), "error", err.Error())
		return false
	}
	log.Info("the media relay sends where the last offer and answer said again", "context", rc.ID, "termination", string(side), "remote", agreed.String())
	return true
}

// notRelayed answers st, a request within the dialog d whose SDP
// renegotiate or answerInRequest could not point at the relay for err, and releases the
// dialog when the call cannot go on as it was.
//
// The P-CSCF answers the request itself, as TS 24.229 6.2 has it answer
// a request whose offer it cannot let through. A final response other
// than 2xx leaves the session as it was before the request (RFC 3261
// 14.1, RFC 3311 5.3), and only a 481 or a 408 ends the dialog (RFC 3261
// 12.2.1.2). The answer is that of refusalOf: for a body that the P-CSCF
// cannot read 400 or 415, and otherwise 500 (21.5.1) rather than the 488
// of 6.2. That one tells of media that the network does not allow, and
// carries the media that it does, and these media are allowed.
//
// The dialog stays only when the call can go on as it was: when the
// relay was not asked, as for a body that cannot be read, or when it
// answered that it carried out nothing and still holds the media of the
// call (agw.MediaAsBefore). The media then still take the path of the
// last offer and answer. Otherwise the P-CSCF releases the dialog, as it
// does when the relay does not take an answer:
//   - The relay has lost the context or its termination, or the P-CSCF
//     lists no relay that holds it (errRelayNotListed). The media of the
//     call are gone already, and every later offer would fail the same
//     way.
//   - The relay did not answer in time, or gave an answer that the P-CSCF
//     cannot read. It may have carried the Modify out, and the
//     termination may now send where the offer said, which the party
//     that offered no longer takes after the non-2xx.
//   - The request is a PRACK. Its UAC does not send it again (RFC 3262
//     4), so the reliable response stays unacknowledged, and the UAS
//     ends the INVITE with a 5xx after 64*T1 (RFC 3262 3). The P-CSCF
//     ends it now, as for a refused answer in the early dialog (TS
//     24.229 5.2.8.1.1). The PRACK gets the 500 too, not the 2xx that
//     RFC 3262 3 asks for a PRACK that matches its reliable response:
//     every INVITE whose call goes through the relay has the offer, and
//     once the UAS has answered it, no response to the INVITE carries an
//     offer (RFC 3261 13.2.1). The SDP of a PRACK in the early dialog is
//     then a new offer, and a 2xx to it would have to carry the answer
//     (RFC 3262 5), which the P-CSCF does not have. A PRACK whose SDP
//     answers the offer of a reliable response to a re-INVITE without
//     one (answerInRequest) ends the call in the same way: a 2xx would
//     tell the UAC of the PRACK that the offer and answer are done,
//     though the answer never reached the UAS, and the P-CSCF has no
//     answer of its own with the relay's address to send it instead.
func (p *PCSCF) notRelayed(st *sip.ServerTransaction, d Dialog, err error, log *slog.Logger) {
	resp := p.refusalOf(st.Request, err, "")
	keep := errors.Is(err, errBody) || agw.MediaAsBefore(err)
	if keep && st.Request.Method != sip.PRACK {
		log.Warn("the SDP of the request is not pointed at the media relay: the request goes no further", "status", resp.StatusCode, "error", err.Error())
		st.Respond(resp)
		return
	}
	log.Warn("the SDP of the request is not pointed at the media relay: the P-CSCF releases the dialog", "status", resp.StatusCode, "error", err.Error())
	st.Respond(resp)
	p.release(d.Key, SDPNotRelayed, false, log)
}

// byeEndsDialog is RFC 3261 15.1.1 as a proxy sees it: the dialog ends
// when the BYE is answered with a 2xx, a 481 or a 408, or not at all.
// Any other answer, such as the 500 to a BYE out of order (12.2.2),
// leaves the dialog up, so the relay context stays for the BYE that
// will end it.
func byeEndsDialog(final *sip.Message, err error) bool {
	if err != nil || final == nil {
		return true
	}
	code := final.StatusCode
	return code < 300 || code == 481 || code == 408
}

// unroutable is the status code for m, a request that the P-CSCF cannot
// route for err. A next hop that does not read makes it a request that a
// proxy cannot proxy (RFC 3261 16.3 item 1), which names no code for it:
// 400 (21.4.1) says what is wrong. With no Route, the Request-URI is the
// next hop, and one of a scheme that the P-CSCF does not route gets 416
// (16.3 item 2). Any other failure gets code.
func unroutable(m *sip.Message, err error, code int) int {
	switch {
	case errors.Is(err, sip.ErrMalformedNextHop):
		return 400
	case m.Get("Route") == "" && ims.UnsupportedScheme(m.RequestURI):
		return 416
	}
	return code
}

// nextHop gives the targets of the top Route or the Request-URI, except
// that a UE is reached at the address its REGISTER came from; toUE
// reports that case. The Request-URI is then the contact that the UE
// registered, or m belongs to a dialog of the UE (associationInDialog).
func (p *PCSCF) nextHop(m *sip.Message) (targets []sip.Destination, toUE bool, err error) {
	return p.nextHopOr(m, func() (Association, bool, error) { return p.associationInDialog(m) })
}

// nextHopOr is nextHop with ofDialog in place of associationInDialog.
func (p *PCSCF) nextHopOr(m *sip.Message, ofDialog func() (Association, bool, error)) (targets []sip.Destination, toUE bool, err error) {
	u, err := sip.NextHop(m)
	if err != nil {
		return nil, false, err
	}
	a, ok, err := p.associationOfContact(u.String())
	if err == nil && !ok {
		a, ok, err = ofDialog()
	}
	if err != nil {
		return nil, false, storeError(err)
	}
	if ok {
		return []sip.Destination{a.Source}, true, nil
	}
	targets, err = ims.Targets(context.Background(), p.locator, u)
	return targets, false, err
}

// associationInDialog is the association of the UE that m, a message
// within a dialog with the P-CSCF's own Route taken off, goes to. The
// Request-URI of m is the Contact that the UE gave in the dialog (RFC
// 3261 12.2.1.1), which need not be the one it registered, so the UE is
// found by the Dialog: its key has the tag of the UE, which a request to
// the UE has in To. A Route that is left leads to another node first.
func (p *PCSCF) associationInDialog(m *sip.Message) (Association, bool, error) {
	key := subsequentKey(m, true)
	if m.Get("Route") != "" || key.UETag == "" {
		return Association{}, false, nil
	}
	d, ok, err := p.store.UpdateDialog(context.Background(), key, func(*Dialog) {})
	if err != nil || !ok || d.UEContact == "" {
		return Association{}, false, err
	}
	return p.associationOfContact(d.UEContact)
}

// isTargetRefresh reports the target refresh requests of this project:
// re-INVITE (RFC 3261 12.2), UPDATE (RFC 3311 5.1), SUBSCRIBE and NOTIFY
// (RFC 6665 3.1, 3.2).
func isTargetRefresh(m sip.Method) bool {
	return m == sip.INVITE || m == sip.UPDATE || m == sip.SUBSCRIBE || m == sip.NOTIFY
}

// OnACK forwards the ACK for a 2xx the same way.
func (p *PCSCF) OnACK(ack *sip.Message) { p.forwardACK(&p.stack, ack) }

// OnCANCEL forwards a CANCEL that matches no transaction statelessly
// (RFC 3261 16.10), the way an ACK goes.
func (p *PCSCF) OnCANCEL(cancel *sip.Message) { p.forwardCANCEL(&p.stack, cancel) }

// withoutTransaction is m, an ACK for a 2xx or a CANCEL, which no
// transaction of the P-CSCF holds, as it goes on to the top Route or
// else the Request-URI, and where that is. toUE reports that it goes to
// the UE.
func (p *PCSCF) withoutTransaction(m *sip.Message) (out *sip.Message, targets []sip.Destination, toUE bool, err error) {
	out = m.Clone()
	if err := sip.DecrementMaxForwards(out); err != nil {
		return nil, nil, false, err
	}
	sip.PopOwnRoute(out, p.ownURIs()...)
	if targets, toUE, err = p.nextHop(out); err != nil {
		return nil, nil, false, err
	}
	if toUE {
		crossBoundary(out, requestToUE)
	} else {
		crossBoundary(out, requestFromUE)
	}
	return out, targets, toUE, nil
}

// forwardCANCEL forwards cancel from the stack it came to.
//
// SIMPLIFIED: RFC 3261 16.10. A CANCEL that the P-CSCF cannot forward is
// dropped, with no response: one whose Max-Forwards is used up (16.3
// step 3), and one whose next hop DNS does not find.
func (p *PCSCF) forwardCANCEL(ref *ims.StackRef, cancel *sip.Message) {
	stack, err := ref.Get()
	if err != nil {
		return
	}
	out, targets, _, err := p.withoutTransaction(cancel)
	if err == nil {
		err = stack.SendCANCEL(out, targets...)
	}
	if err != nil && !errors.Is(err, sip.ErrStackClosed) {
		p.log.Warn("cannot forward CANCEL", "call_id", cancel.Get("Call-ID"), "error", err.Error())
	}
}

// forwardACK forwards ack from the stack it came to. It notes in the
// Dialog that the 2xx has its ACK, puts the answer of an ACK that
// carries one through the relay and sends it to the PCRF
// (answerInRequest), and sends the BYEs of a release that waited for that
// ACK (release). RFC 3261 16.3 step 3 answers 483 to a request whose
// Max-Forwards is used up, but no response to an ACK is allowed, so such
// an ACK is only dropped.
func (p *PCSCF) forwardACK(ref *ims.StackRef, ack *sip.Message) {
	stack, err := ref.Get()
	if err != nil {
		return
	}
	out, targets, toUE, err := p.withoutTransaction(ack)
	if err != nil {
		p.log.Warn("cannot forward ACK", "call_id", ack.Get("Call-ID"), "error", err.Error())
		return
	}
	key := subsequentKey(ack, toUE)
	// offered is the offer of a 2xx to a re-INVITE without one that this
	// ACK answers, and first tells that the PCRF has not had that answer
	// yet. Taking it is one step with the note of the ACK, so that however
	// many times the ACK comes the PCRF gets the answer once.
	var offered *ResponseOffer
	first := false
	d, known, err := p.store.UpdateDialog(context.Background(), key, func(d *Dialog) {
		d.Acknowledged = true
		offered, first = d.answering(ack, toUE)
	})
	if err != nil {
		// The ACK goes on, without the charging identifier of the dialog.
		// A release that waits for it sends its BYEs after ackWait.
		p.log.Warn("could not note the ACK in the dialog: the store failed", "call_id", ack.Get("Call-ID"), "error", err.Error())
	}
	log := p.log.With("method", string(sip.ACK), "call_id", key.CallID)
	if offered != nil && p.answerInRequest(out, d, *offered, first, toUE, log) != nil {
		// The answer goes no further than the P-CSCF, so neither does the
		// ACK that carries it.
		log.Warn("the answer in the ACK is not pointed at the media relay: the P-CSCF releases the dialog")
		p.releaseNow(key, log)
		return
	}
	if !toUE && known && d.ICID != "" {
		// 5.2.6.3.9 step 3.
		p.chargeRequest(out, d.ICID)
	}
	if err := stack.SendACK(out, targets...); err != nil {
		p.log.Warn("cannot forward ACK", "call_id", ack.Get("Call-ID"), "error", err.Error())
	}
	// The ACK goes on first, so that the callee has it before the BYE.
	// Only a confirmed dialog waits for an ACK, and its BYEs are the
	// same whatever the release is for.
	if known && d.ReleasePending {
		go p.releaseNow(key, log)
	}
}

// relaySDP puts the media of the SDP in m through the relay context rc.
// m passes the P-CSCF towards the UE, or away from it: the termination
// that faces where m came from learns from the SDP where to send, and
// the SDP goes on with the address of the termination that faces where
// m goes. The same holds for an offer and for an answer. Without a
// context, a body, or an audio stream with a port, m is left as it is.
// sender is where the termination was told to send, and is not valid
// when m is left as it is.
//
// An SDP that moves the UE's media also asks the termination that faces
// the UE to latch onto the new source of it (relatching).
func (p *PCSCF) relaySDP(m *sip.Message, rc *RelayContext, toUE bool) (sender netip.AddrPort, err error) {
	if rc == nil || len(m.Body) == 0 {
		return netip.AddrPort{}, nil
	}
	if err := sdpBodyError(m); err != nil {
		return netip.AddrPort{}, err
	}
	if !sip.HasSessionDescription(m) {
		return netip.AddrPort{}, nil
	}
	description, err := sdp.Parse(m.Body)
	if err != nil {
		return netip.AddrPort{}, fmt.Errorf("%w: %w", errMalformedSDP, err)
	}
	sender, _, err = description.Audio()
	if err != nil {
		return netip.AddrPort{}, nil
	}
	shown := rc.Core
	if toUE {
		shown = rc.Access
	}
	relay, err := p.relayOf(*rc)
	if err != nil {
		return netip.AddrPort{}, err
	}
	ctx, cancel := relayContext()
	defer cancel()
	side := facingSender(toUE)
	change := agw.TerminationRequest{Remote: sender, Latch: relatching(rc, side, rc.agreed(side), sender),
		RemoteSourceAddressFiltering: filtering(rc, side, sender)}
	if err := relay.Modify(ctx, rc.ID, side, change); err != nil {
		return netip.AddrPort{}, err
	}
	if err := description.SetAudio(shown); err != nil {
		return netip.AddrPort{}, err
	}
	m.Body = description.Bytes()
	return sender, nil
}

// showRelay has the SDP in m name the termination of rc that faces
// where m goes, as relaySDP does, without telling the relay anything.
// Without a context, a session description, or an audio stream with a
// port, m is left as it is.
func showRelay(m *sip.Message, rc *RelayContext, toUE bool) error {
	if rc == nil || !sip.HasSessionDescription(m) {
		return nil
	}
	description, err := sdp.Parse(m.Body)
	if err != nil {
		return fmt.Errorf("%w: %w", errMalformedSDP, err)
	}
	if _, _, err := description.Audio(); err != nil {
		return nil
	}
	shown := rc.Core
	if toUE {
		shown = rc.Access
	}
	if err := description.SetAudio(shown); err != nil {
		return err
	}
	m.Body = description.Bytes()
	return nil
}

// advertise is the address of a termination as the SDP shows it. A UE
// behind the host's NAT sees the access termination at the published
// address instead.
func (p *PCSCF) advertise(c agw.Context, side agw.TerminationID, ue Association) netip.AddrPort {
	addr := c.Terminations[side].Local
	if side == agw.Access && p.cfg.HostAccess != nil && ue.Source.Addr.Addr() == p.cfg.HostAccess.Gateway {
		return netip.AddrPortFrom(p.cfg.HostAccess.Address, addr.Port())
	}
	return addr
}

// A relay that cannot be reached for a moment, such as one that is
// restarting, still gets its contexts subtracted: subtract tries each
// Subtract this many times, this far apart, before it leaves the
// context in the relay.
const (
	subtractAttempts   = 3
	subtractRetryAfter = time.Second
)

// endDialog ends what the dialog of key holds. A dialog that is gone
// has been ended already, by a request or an event that came first, and
// a Released one has freed what it held when the P-CSCF released it.
//
// When the Store fails, the P-CSCF frees what known holds, the dialog as
// the P-CSCF last read it, since nothing would free it later. The item
// stays in the Store, as that of a dialog whose BYE never passes the
// P-CSCF does.
func (p *PCSCF) endDialog(key DialogKey, known Dialog, log *slog.Logger) {
	d, ok, err := p.store.TakeDialog(context.Background(), key)
	if err != nil {
		log.Warn("the dialog stays in the store: the store failed", "call_id", key.CallID, "error", err.Error())
		d, ok = known, true
	}
	if ok && !d.Released {
		p.free(d, log)
	}
}

// free gives back what a dialog that has ended held outside the
// P-CSCF: its policy session, with which the network frees the bearer
// (TS 29.214 4.4.4), and its relay context.
func (p *PCSCF) free(d Dialog, log *slog.Logger) {
	if d.PolicySession != "" && p.policy != nil {
		p.releasePolicySession(d.PolicySession, log)
	}
	if d.Relay != nil {
		p.subtract(*d.Relay, log)
	}
}

func (p *PCSCF) subtract(rc RelayContext, log *slog.Logger) {
	p.unwatchRelay(rc)
	relay, err := p.relayOf(rc)
	if err != nil {
		log.Warn("the relay context stays", "context", rc.ID, "error", err.Error())
		return
	}
	for attempt := 1; ; attempt++ {
		ctx, cancel := relayContext()
		err := relay.Subtract(ctx, rc.ID)
		cancel()
		if err == nil {
			return
		}
		if errors.Is(err, agw.ErrNoContext) {
			// A relay that lost the context, as when the P-CSCF releases
			// the call for that (watchRelay), has nothing to subtract.
			log.Info("the relay context is gone already", "relay", rc.Relay, "context", rc.ID)
			return
		}
		if attempt == subtractAttempts {
			log.Warn("gave up subtracting the relay context", "relay", rc.Relay, "context", rc.ID, "attempts", attempt, "error", err.Error())
			return
		}
		log.Warn("could not subtract the relay context, trying again", "relay", rc.Relay, "context", rc.ID, "error", err.Error())
		time.Sleep(subtractRetryAfter)
	}
}

// relayOf is the media relay that holds the context rc. A context that
// names no relay was written by a P-CSCF that had one relay only, and so
// is in the one relay, when this P-CSCF lists one. A relay that this
// P-CSCF does not list, such as one taken out of its configuration while
// a call was on it, is an error.
func (p *PCSCF) relayOf(rc RelayContext) (Relay, error) {
	if rc.Relay == "" && len(p.relays) == 1 {
		return p.relays[0].Control, nil
	}
	for _, r := range p.relays {
		if r.Name == rc.Relay {
			return r.Control, nil
		}
	}
	return nil, fmt.Errorf("%w: the context %s is in the media relay %q", errRelayNotListed, rc.ID, rc.Relay)
}

// errRelayNotListed is the error of relayOf for a context in a media
// relay that this P-CSCF does not list.
var errRelayNotListed = errors.New("pcscf: the media relay is not in the list of this P-CSCF")

// relayContext bounds a request to the relay, so that a relay that
// stalls fails the request instead of holding up the call for good.
// The answer comes long after the offer, so each request gets its own.
func relayContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), agw.RequestTimeout)
}

func equalRoutes(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		ua, errA := sip.ParseNameAddr(a[i])
		ub, errB := sip.ParseNameAddr(b[i])
		if errA != nil || errB != nil || !strings.EqualFold(ua.URI, ub.URI) {
			return false
		}
	}
	return true
}
