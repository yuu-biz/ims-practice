# When a media renegotiation fails

Suppose a UE moves its audio receive port from A to B during a call. Before forwarding the re-INVITE offer, the P-CSCF sets the media relay to send to B. If the peer rejects the offer with 488 before answering it, the agreed port is still A, but the relay sends to B (RFC 3261 14.1, RFC 3311 5.3 for UPDATE).

![The relay acknowledges the restore before the P-CSCF forwards 488 to UE 1](figures/05-call.rollback.forwarded.svg)

Only the access side is shown. A and B are example ports. After the P-CSCF receives 488, the relay confirms the change back to A with HTTP 200. Only then does the P-CSCF forward 488 to UE 1.

When a renegotiation fails, which state does the relay go back to, and does the call go on or end? This chapter answers that question.

The conclusion for this implementation comes first. The P-CSCF keeps the call only when it knows that the setting of the relay matches the last offer and answer that were done. So before it passes a non-2xx response on to the party that offered, it puts the relay back. When it cannot put the relay back, or cannot tell whether the relay carried out its change, the SIP agreement and the media path stay apart. The P-CSCF then ends the call with a BYE to each party. Where the relay goes back to depends on whether a reliable provisional response within the re-INVITE carried an answer.

This chapter splits the failures into four: the offer is turned down, no response comes, the relay may or may not have made the change, and the change back itself fails. A re-INVITE without an offer, whose 2xx carries the offer and whose ACK carries the answer, gets a section of its own. The chapter goes through what the standards fix, the properties kept, the decision for each failure, the ways one could choose, and the choice of this implementation and its limits. It compares three ways: put the relay back first, end the call, and keep the new setting.

## The setup and what this chapter assumes

The example is the `deploy/compose` setup, where the P-CSCF is the IMS-ALG, the function of the P-CSCF that controls the media relay (the IMS-AGW). The P-CSCF has the relay make a context per call with `Add`, tells each termination where to send with `Modify`, and has the relay release the context with `Subtract`. The access termination faces the UE, and the core termination faces the network. The IBCF and the TrGW of `deploy/interconnect` follow the same rules; the second half of the chapter says where they differ.

Offer and answer, re-INVITE, reliable provisional responses and PRACK are in [Transactions, dialogs and media negotiation in a call](call-signaling.md). The IBCF and the TrGW are in [Interconnection between networks](interconnect.md), and the store that the P-CSCF instances share is in [What several nodes and failures hand over](design-shared-state.md).

The specifications this chapter cites are RFC 3261, RFC 3262, RFC 3264, RFC 3311, RFC 3312, RFC 6141, RFC 6337, TS 24.229 V18.11.0 and TS 29.214 V20.0.0. The ports A and B in the tables are made up for the explanation, not values of a capture.

## What the standards fix, and what they leave open

What the standards fix is the state of the session.

- After a final response other than 2xx, the session is as it was before the request (RFC 3261 14.1 for a re-INVITE, RFC 3311 5.3 for an UPDATE).
- After a 408 or a 481, or when no response comes at all, the UAC should end the dialog (RFC 3261 12.2.1.2, repeated in 14.1 and RFC 3311 5.3).
- The answer comes in a 2xx or in a reliable provisional response. The same answer may also be in provisional responses before it (RFC 3261 13.2.1).
- A UAS that has already carried out changes within a re-INVITE should return a 2xx, not an error response (RFC 6141 3.3). A change counts as carried out when an offer and answer without preconditions for the stream are done, or when media with the new parameters has been sent or received; an offer and answer with preconditions that are done do not by themselves count (the same clause). An error response to a re-INVITE whose changes were carried out all the same asks, in effect, for the session to change back, and the UAC has no means to refuse that (RFC 6141 3.2): it takes the session before the re-INVITE again (RFC 6141 3.7), and sends a new offer, so that both parties surely have one view of the session (RFC 6141 3.4).
- After an error response to a re-INVITE, the session parameters before it stay, even when several offers and answers, such as that of an UPDATE, were done between the re-INVITE and its failure, and even when media has been exchanged with the changes (RFC 3261 14.1, RFC 6337 3.4). The error covers the transactions within the re-INVITE as well (RFC 6141 3.1). An offer and answer with preconditions within it, such as that of the UPDATE with which a UE tells that its resources are reserved (RFC 3312 7), carry nothing out (RFC 6141 3.3). After one without preconditions, a UAS that follows RFC 6141 3.3 would have answered with a 2xx, so the error comes from a UAS that does not, or after messages that crossed (RFC 6141 3.7). In that case the UAC offers the session before the re-INVITE anew (RFC 6141 3.4, RFC 6337 3.4).
- An UPDATE whose offer has gone out before the error response to the re-INVITE and whose answer comes after it is left open. The rules on crossing requests do not cover an UPDATE that crosses a final response other than 2xx to a re-INVITE, and leave it to the new offer of the UAC (RFC 6141 3.5, 3.4). RFC 6141 3.7 shows one such race (Figure 5): the UAS fails the re-INVITE and then sends an UPDATE, which overtakes the error on the way, and the two parties end with different views of the session until that new offer.
- A UE that uses preconditions gives up a change of the session with a CANCEL when the network cannot reserve the resources it needs (TS 24.229 6.1.4.2 item b). A cancelled re-INVITE also ends with a response other than 2xx. That cancel may come after a reliable provisional response carried an answer with preconditions; such an answer alone does not count as a change carried out (RFC 6141 3.3), and after the 487 the session is the one before the re-INVITE.

What they leave open is the handling of the relay. TS 24.229 6.7.2.1 has the IMS-ALG make a new offer with the address of the relay when it receives one, but names no step for an offer that is then turned down. Nor does it say whether the relay is told on the offer or on the answer, or what to do when the relay does not answer. These are choices of this implementation.

The way to end a call is in TS 24.229. How the P-CSCF builds the BYEs that release an existing session is in 5.2.8.1.2. But 5.2.8.1.2 names three triggers for the release: radio or bearer resources that are lost, a signalling bearer that is lost, and an SDP offer in a response that the local policy does not allow. A failure of the relay is not among them. Using the BYEs of 5.2.8.1.2 in this case is the choice of this implementation. The IBCF has a clause of its own: an IBCF that controls the transport plane may send a BYE to each side when the TrGW or another node tells it of an error of the transport plane (5.10.2.4, 5.10.3.4).

## Why the agreement and the setting of the relay do not settle together

The SIP agreement is made when the answer arrives. The answer to the offer of a re-INVITE comes in a 2xx or in a reliable provisional response (RFC 3261 13.2.1, 14.1, RFC 3262 5). The setting of the relay changes when the P-CSCF sends `Modify`, which is another request to another node. The two happen at different nodes and at different times.

The P-CSCF does not pass the offer on as it came. The IMS-ALG makes an offer of its own that names the address of the relay (TS 24.229 6.7.2.1). At that point this implementation also tells the termination that faces the party that offered, with `Modify`, to send to the address of the offer. So from the moment the offer passes the P-CSCF until the response comes back, the relay is one step ahead of the agreement.

For the party that offered, this lead does no harm. RFC 3264 8.3.1 has a party that offers a new port be ready to receive on both the old and the new port from the moment it sends the offer. The trouble starts when the offer is turned down. A final response other than 2xx leaves the session as if the request had not been sent (RFC 3261 14.1, RFC 3311 5.3), so the party that offered takes its media where the last offer and answer said, and nothing has it stay ready on the new port. For a stream that the answer rejects, the same clause of RFC 3264 says outright that the offerer may stop being ready on the new port as soon as it receives the rejection. If the relay goes on sending to the new port after the rejection reaches the UE, the UE may not take that media. One direction of the audio is lost, with no error in the signalling.

## Three states kept apart

Just after port B is offered, A is still the last port agreed in SIP. The relay may already be sending to B. The table shows which values the controller can consult to tell these states apart.

| State | What it is | Where the P-CSCF keeps it | Where the IBCF keeps it |
| --- | --- | --- | --- |
| The last offer and answer that are done | Where each party takes its media, as far as SIP is concerned | `AccessRemote` and `CoreRemote` in the record of the dialog, in the store that the instances share, and for the PCRF `Authorized`, the offer and answer whose media it got last | `agreed` of the call, in the memory of the instance |
| The offer in progress | The address of an offer that has gone out and has no answer yet | `offered` in the handling of that request; the SDP of a provisional response that is not reliable in `previewed`. The offer that a re-INVITE without an offer gets in its 2xx or in a reliable provisional response in `PendingOffer` of the record of the dialog. It stays there, with `Authorized`, after the ACK or the PRACK that answers it, for a message that comes again, and goes when an ACK of that re-INVITE without SDP comes, or when the offer in a response to the next re-INVITE takes its place | `requests` of the call: for each request, how far its answer has come (`imsalg.Answer`) |
| The current setting of the relay | Where each termination really sends | Only inside the relay; the P-CSCF cannot ask | Inside the TrGW; the IBCF keeps a copy in `sends` |

Take a call in which the UE takes its media at port A. The UE sends a re-INVITE that moves it to port B, and the far end sends 488 before answering the offer. In time order, for the access termination only:

| Moment | Last done | In progress | Setting of the relay |
| --- | --- | --- | --- |
| Before the re-INVITE | A | none | A |
| The re-INVITE has passed the P-CSCF | A | B | B (`Modify` for the offer) |
| The 488 has reached the P-CSCF | A | B (ends here) | B → A (`Modify` back) |
| The 488 has reached the UE | A | none | A |

After the 488 reaches the UE, the UE can stop listening on the proposed port B and send its next offer.

## The properties this implementation keeps

The P-CSCF and the IBCF of this implementation are built so that the following properties hold wherever a renegotiation fails. Each decision in the sections that follow keeps one of them.

1. **The call goes on only when the setting of the relay is known to match the last offer and answer that are done.** When they cannot be made to match, or it is not known whether they match, the call ends.
2. **A non-2xx response goes on only after the relay is back.** After that response the session is the one before the request (RFC 3261 14.1, RFC 3311 5.3), and nothing has the party that receives it stay ready on the new address.
3. **A request is refused with the call kept only when nothing is known to have changed.** That is when the relay answered with an error, and when the P-CSCF asked the relay nothing. A missing answer is not taken for a change that did not happen.
4. **The PCRF hears of the media of offers and answers that are done.** When a re-INVITE whose answer came in a reliable provisional response then ends with an error response, the PCRF gets the media from before the re-INVITE again.
5. **The P-CSCF passes on a 2xx final response that the relay did not take, and ends the call only after it.** Nobody can refuse an answer or an offer in a 2xx. The BYEs do not overtake the 2xx. The IBCF does not pass on a 2xx whose SDP the TrGW did not take, since that SDP names the address of the side that sent the 2xx, past the TrGW. It answers the request that waits for the response with 500, and ends the call with a BYE to each side.
6. **The address to go back to is kept where the instance that handles the next request can read it.** The P-CSCF keeps the addresses that are done in the record of the dialog, in the store that the instances share. At the IBCF the requests within a call always come back to the same instance, so its memory holds them.

## What the P-CSCF records when an answer is done

The decisions of the sections that follow read what the P-CSCF recorded when an answer came. At the P-CSCF the addresses of the last offer and answer are in the record of the dialog, `RelayContext`.

[internal/pcscf/dialog.go](../../../internal/pcscf/dialog.go)

```go
	// AccessRemote and CoreRemote are where the access and the core
	// termination send for the last offer and answer that are done: where
	// the UE, and the party on the network side, take their media. A
	// request whose offer gets no 2xx leaves the session as it was before
	// the request (RFC 3261 14.1, RFC 3311 5.3), and the termination that
	// the offer moved goes back there (goBack). After an answer in a
	// reliable provisional response, such a failure takes both
	// terminations back, save one that sends for the offer of another
	// request on its way (AccessOffer), and the Dialog keeps the addresses
	// before the re-INVITE again (takeBack). The relay cannot be asked,
	// and the next request of the dialog may pass another P-CSCF
	// instance, so the Dialog keeps them. Not valid in a Dialog of a
	// P-CSCF that kept neither.
	AccessRemote netip.AddrPort
	CoreRemote   netip.AddrPort
	// AccessOffer and CoreOffer name the request whose offer the access
	// and the core termination send for, from the moment the P-CSCF
	// passes that offer on until its answer is done or the request has
	// ended (renegotiate), or nil. AccessRemote or CoreRemote stay those
	// of the last offer and answer that are done meanwhile. The party
	// that offered is ready to receive both there and where its offer
	// says from the moment it sent it (RFC 3264 8.3.1), so the
	// termination may send for the offer. A re-INVITE whose error undoes
	// its offer and answer leaves such a termination as it is, so that
	// the relay is where the Dialog says once the 2xx of the other
	// request brings its answer. That offer has done no offer and answer
	// yet (RFC 3264 4), so the error has none of it to undo. A party is
	// not to offer again before its last offer has its answer (RFC 3264
	// 4), so each termination has at most one (offering).
	AccessOffer *RequestOffer
	CoreOffer   *RequestOffer
```

The comment gives two reasons for keeping these values in the store. The operations that control the relay are only `Add`, `Modify` and `Subtract`, and none of them reads the current setting. And the next request of the same dialog may pass another P-CSCF instance. So that whichever instance handles the response can put the relay back, the target of the change back lives outside the instance. `AccessOffer` and `CoreOffer` name the request whose offer a termination sends for while that offer has no answer yet; [An UPDATE whose answer comes after the error](#an-update-whose-answer-comes-after-the-error) below uses them.

For a request that carries the offer, these values change only when an answer is done, right after the P-CSCF has put the SDP of a response through the relay. That is also the only time at which the PCRF hears of the changed media. A re-INVITE without an offer turns the order round; it is in [A re-INVITE without an offer](#a-re-invite-without-an-offer) below.

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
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
```

The inputs are the response to the request, `resp`, and `sent`, where the party that answers takes its media, as the relay was told. `imsalg.ResponseOf` tells what kind of response it is, and `stage.Next` moves `stage`, how far the answer has come (`imsalg.Answer`), for a request that carries its offer (`true`); `done` is whether the answer was done before this response. The SDP of a provisional response that is not reliable (`imsalg.Unreliable`) is no answer (RFC 3261 13.2.1, 14.1); it only shows the answer early, and brings the stage no further than `Previewed`. The relay already sends where it says, so that early media of the session being renegotiated reach the party that offered, and the address goes into `previewed`, so that it can be taken back. Nothing else follows it: the function returns there, the addresses that are done stay those of the last offer and answer, and the PCRF hears nothing. For a 2xx or a reliable provisional response, the address of the offer, `offered`, and that of the party that answered, `sent`, are written to the store as the ones that are done, unless the answer was done already. The stage is then `Answered`, and `carried` keeps `sent` for the way back. When that write fails, the response still goes on, and `unrecorded` keeps that the record of the dialog missed this answer, though the relay took it. A later offer that is turned down then puts the relay back where the offer and answer before this one said. That is one limit of this implementation.

Only after that does the PCRF get the changed service information, in the policy session of the dialog (TS 29.214 A.1, 4.4.2). That information describes the media of a session whose offer and answer are done, and the network reserves the resources of the media it names. If the P-CSCF sent it for the SDP of a 183 that is not reliable, a request that then fails would leave the bearer reserved for the media of an offer that the session never took. `authorized` keeps the 2xx of a re-INVITE, which comes again until its ACK arrives, from sending the same information twice. Once the PCRF has the media, `noteAuthorized` keeps them in the record of the dialog as `Authorized`, for `takeBack`. The initial INVITE is different: it has no earlier media to keep, so there the P-CSCF does send the answer of a 183 that is not reliable to the PCRF, which gives the early media of the call a bearer ([Registration and calls over VoLTE](volte.md#the-aar-for-the-media-of-a-call)).

## When the offer is turned down

A far end that turns the offer down with 488, and a UE that cancels so that the far end answers 487, look the same to the P-CSCF: a final response other than 2xx. After it has forwarded a request within a dialog, the P-CSCF handles the final response in this order.

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
	final, err := st.ProxyWith(out, relay, targets...)
	if final != nil {
		// Proxy passes on a 2xx to an INVITE itself, and leaves every
		// other final response to its user.
		relay(final)
	}
	unanswered(final, err)
	ims.Finish(st, final, err)
	answered(final, err)
```

`unanswered` puts the relay back, `ims.Finish` passes the response on to the party that offered, and `answered` releases the call when it has to. The change back comes before the response goes on.

### Putting the relay back before the response goes on

`unanswered` is:

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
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
```

It does nothing when the request ended with a 2xx, or when the P-CSCF had already decided to release the call (`releasing` is no longer `noRelease`). `answeredWith2xx` reads the first from what `ProxyWith` returned: a 2xx comes as `final`, or, for a re-INVITE, goes through `ProxyWith`, which then returns neither a final response nor an error. Otherwise `stage.Rollback(true)` says what goes back for a request that carries its offer, as `back`. After an answer that a reliable provisional response carried (`Answered`), both terminations go back and the offer and answer are undone; that is the subject of a subsection below.

Before such an answer, the termination that faces the party that offered, the UAC of the request, goes back from `offered` (`FacingUAC`). The other termination, which the SDP of a provisional response that is not reliable may have moved, goes back from `previewed` (`FacingUAS`). The PCRF was told nothing of the offer or of that SDP, so nothing goes back there: what the P-CSCF last gave the PCRF is still the media of the last offer and answer that are done. When either termination does not go back, `releasing` becomes `releaseWhenEnded`: the call is released once the response has gone.

A termination goes back to the address that is done as the record of the dialog has it when the request fails, which `relayNow` reads from the store, not to that of `d`, the record as it was when the request came. The two differ when another request has done an offer and answer in the meantime. RFC 6337 4.1 shows one such order: the far end has sent a 2xx with the answer to a re-INVITE of the UE, and then an UPDATE with an offer of its own, and the two cross. The UE turns the UPDATE down with 491, since its re-INVITE has no ACK yet. RFC 3311 5.3 has the session parameters after a failed UPDATE be as if no UPDATE had been sent, which is the session of the re-INVITE and its 2xx. So the core termination, which the offer of the UPDATE moved, goes back to the answer of that 2xx, not to the address before the re-INVITE (`TestUPDATEThatCrossedTheAnswerOfAReINVITEAndFailsKeepsThatAnswer` in `internal/pcscf/interleave_test.go`). The P-CSCF cannot ask the relay where the termination sends now, so it may send a `Modify` to the address where the termination sends already. Only an `Undo` goes back to `d`: the offer and answer of this request count for nothing, and those before it are the last again. The offers and answers of other requests within it count for nothing either, so each termination goes from where the record had it send until then, which `takeBack` returns, as a subsection below shows.

The rule is that of `imsalg`. The IBCF keeps the same stage for each request and takes the same `Rollback` ([What this implementation chooses, and its limits](#what-this-implementation-chooses-and-its-limits)):

[internal/imsalg/answer.go](../../../internal/imsalg/answer.go)

```go
func (a Answer) Rollback(offerInRequest bool) Rollback {
	switch {
	case a == Answered:
		return Rollback{FacingUAC: true, FacingUAS: true, Undo: true}
	case !offerInRequest:
		return Rollback{FacingUAS: a == Previewed || a == Offered}
	}
	return Rollback{FacingUAC: true, FacingUAS: a != Unanswered}
}
```

Before any answer (`Unanswered`) only the offer of the request has moved the relay, so only the termination that faces the UAC goes back. After a 183 that is not reliable (`Previewed`) the other one goes back too. After an answer that is done (`Answered`) both go back, and `Undo` says that the offer and answer that are done count for nothing. A re-INVITE without an offer puts back only the termination that a response moved while no offer and answer is done: after a 183 that is not reliable (`Previewed`), and after a reliable 183 whose offer no PRACK has answered yet (`Offered`). Once the PRACK has answered that offer, the offer and answer are done (`Answered`), and they go back as those of a request that offers do. It is in [A re-INVITE without an offer](#a-re-invite-without-an-offer) below.

The change back is `goBack`.

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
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
		err = relay.Modify(ctx, rc.ID, side, agw.TerminationRequest{Remote: agreed, Latch: relatching(side, offered, agreed)})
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
```

The inputs are the relay context of the dialog's record, `rc`, the termination to put back, `side`, and the address the offer moved it to, `offered`. The first condition leaves out the cases with nothing to undo. When the offer did not change the address, as for a hold that keeps the port, `offered` equals the address that is done, and no `Modify` goes out. Only when it is needed does the P-CSCF send one `Modify` with the address that is done as `Remote`. Going back moves the address as much as the offer did, so for the access termination it asks for latching again too, as for the offer (`relatching`): a termination that has latched does not change where it sends for a new `Remote` alone. It follows the packets of the UE, which is back on the address from before the offer (`TestRejectedOfferAsksTheAccessTerminationToLatchBack` in `internal/pcscf/latch_test.go`). Like the `Modify` of the offer, it waits for its answer within the bound on each request to the relay, `agw.RequestTimeout`, 2 seconds.

### Putting both sides and the PCRF back after an answer in a reliable provisional response

When a reliable 183 to the re-INVITE carried an answer, the relay takes that answer, the record of the dialog and the PCRF get it, and `stage` becomes `Answered`. `Rollback` then names both terminations and `Undo`. That offer and answer are done, with preconditions or without, yet the error response leaves the session as it was before the re-INVITE (RFC 3261 14.1, RFC 6337 3.4).

What the answer means differs with preconditions, and so does the UAS that sends the error. An answer with preconditions only makes the new media ready (RFC 6141 3.3). A UAS that then answers 580 because its network cannot reserve the resources (TS 24.229 6.1.4.3), or 487 after the CANCEL of a UE whose own network cannot (6.1.4.2 item b), has carried nothing out. An answer without preconditions has carried the change out (the same clause), and RFC 6141 3.3 has such a UAS return a 2xx, but the re-INVITE may still end with 488: the UAS does not follow that clause, or messages crossed (RFC 6141 3.7). That error asks in effect for the session to change back, which the UAC cannot refuse (RFC 6141 3.2), and the UAC takes the session before the re-INVITE again. Since the change was carried out, it then sends a new offer as close to that session as it can (RFC 6141 3.4); the UE of this implementation does so with a re-INVITE. Either way, the error leaves the session before the re-INVITE, and the UAC takes its media where that session says from then on. That is the session the P-CSCF follows, so the relay goes back there before the response goes on. Whether the UAS has gone back as well, the P-CSCF cannot tell. Messages that crossed, or a UAS that ignores RFC 6141 3.3, can leave it on other parameters, which is why the UAC sends its new offer (RFC 6141 3.4). That offer brings the UAS in line, and goes through the relay as any other.

An UPDATE within the re-INVITE may have done an offer and answer since. One with preconditions, such as the UPDATE with which the UE tells that its resources are reserved (RFC 3312 7), carries nothing out (RFC 6141 3.3). One without preconditions, such as an UPDATE that moves the media again, has carried the change out, and a UAS that follows that clause would have answered the re-INVITE with a 2xx. Either way the UAC has the session parameters before the re-INVITE again (RFC 6337 3.4, RFC 6141 3.1).

So `takeBack` first sets the record of the dialog and the PCRF back to `d`, the record as it was when the re-INVITE came, and returns the relay context as the record had it until then: where each termination sends for the last offer and answer that the re-INVITE, or an UPDATE within it, did. Both terminations then go back from there. The record shows no move of a termination when the write for the answer of the 183 failed (`unrecorded`) and no other request moved it since. That termination then goes back from where the re-INVITE had it send (`sendingFrom`), since the record does not tell where the relay sends (`TestReINVITEAnsweredInAReliable183ThatFailsAfterTheStoreMissedItsAnswerGoesBack`). When the store fails as the re-INVITE fails, they go back from `offered` and `carried`, where the offer and the answer of the 183 had them send. A termination that only an UPDATE within the re-INVITE moved is then not told to go back, and keeps sending where that UPDATE said; the record of the dialog keeps the offer and answer of that UPDATE, and the PCRF, which `takeBack` asks before it writes the record, gets the media before the re-INVITE all the same (`TestReINVITEAnsweredInAReliable183ThatFailsWhileTheStoreFailsGoesBackFromItsOwnAddresses` in `internal/pcscf/interleave_test.go`).

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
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
```

`d.Authorized` is the offer and answer whose service information the PCRF got last before the re-INVITE. The PCRF did get that of the answer of the 183: the P-CSCF sends it for every SIP message with an SDP answer (TS 29.214 A.1), and with preconditions that is when the UEs need the bearer of the new media, to reserve its resources. After the error that bearer would carry media that the session does not have, so the PCRF gets the media before the re-INVITE again; the P-CSCF may change the service information of a session at any time (TS 29.214 4.4.2). The record of the dialog then keeps the addresses and the media before the re-INVITE, so that a later offer that fails goes back to them. When the PCRF refuses, the record keeps the media that the PCRF still has. Reading where the terminations send and writing the addresses back are one `UpdateDialog`, against the record as the store has it when the re-INVITE fails. The UPDATE may have passed another instance, which wrote its addresses and its media into that record, so neither the memory of this instance nor `d` would tell where the relay sends.

### An UPDATE whose answer comes after the error

The UPDATE may also still wait for its answer when the error response to the re-INVITE passes the P-CSCF. The UAS sent the UPDATE and then failed the re-INVITE, or the UPDATE of the UAC crossed the error. The 200 of the UPDATE, or its failure, then comes after the error.

An offer and answer is atomic (RFC 3264 4): until the answer comes, the offer has changed nothing of the session. So when the error passes, the UPDATE has no offer and answer of its own yet that the error would have to undo. Its 200 completes an offer and answer after the re-INVITE has ended, and the offer and the answer each describe the whole session, not only the change (RFC 3261 14.1). What becomes of an UPDATE that crosses the error, the standards do not say. RFC 6141 3.5 leaves such a crossing to the new offer of the UAC (RFC 6141 3.4), and in Figure 5 of RFC 6141 3.7 the parties end with different views until that offer, which goes through the relay as any other. Letting the UPDATE stand is therefore a choice of this implementation, not a rule of the RFC. A party may as well take the UPDATE as gone with the re-INVITE, and the two parties may disagree until the new offer. The P-CSCF follows the order in which the messages pass it: the error first, and then the offer and answer of the UPDATE.

The party that sent the UPDATE is ready to receive both where the last offer and answer said and where its offer says, from the moment it sent it (RFC 3264 8.3.1), so the termination that faces it may go on sending where the offer says. It stays there so that the relay is in step with the record when the 200 of the UPDATE comes. The error thus leaves that termination where the offer has it send, and puts the other termination, the record of the dialog and the PCRF back to before the re-INVITE. When the 200 of the UPDATE then comes, the other termination moves to its answer, and the record and the PCRF take the offer and the answer of the UPDATE, as for any offer and answer. When the UPDATE fails instead, its own `unanswered` puts its termination back where the record says, which is now before the re-INVITE (RFC 3311 5.3). Either way the relay sends where the record says once the UPDATE has its final response. When the 200 of the UPDATE passes before the error, the offer and answer of the UPDATE are done within the re-INVITE, and the error undoes them as above.

The error may pass another instance than the UPDATE, so the record of the dialog says which termination sends for an offer on its way. `noteOffer` writes the request into `AccessOffer` or `CoreOffer` before `renegotiate` tells the relay of the offer. The write that keeps its answer clears it (`settling`), and `settled` then records that the store has done so. A request that ends without such a write has `settle` clear it: as its final response passes, whatever that response carries, or in `unanswered` for a request that ended without one. So a 2xx without an answer leaves no trace of its request either (`TestReINVITEThatFailsAfterAnUPDATEWhose2xxHadNoAnswerGoesBack`). In `unanswered`, `awaitsOther` keeps `goBack` away from a termination that sends for the offer of another request. A party is not to offer again before its last offer has its answer (RFC 3264 4), so one request per termination is enough. When a party offers again all the same, the record keeps the first request (`offering`), since the other party turns the second one down (RFC 3311 5.2, `TestSecondOfferOfTheUEWhileItsUPDATEWaitsLeavesThatUPDATEOnItsWay`).

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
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
```

The record names the request by its CSeq number and its direction, since each party numbers its own requests (RFC 3261 12.2.1.1). The re-INVITE without an offer of [A re-INVITE without an offer](#a-re-invite-without-an-offer) leaves such a termination alone in the same way. The IBCF keeps the request in `offering` of its call, and `rollBack` leaves out a termination that sends for the offer of another request (`TestUPDATEAnsweredAfterTheErrorOfItsReINVITE` in `internal/pcscf/interleave_test.go` and `internal/ibcf/interleave_internal_test.go`). `answers` clears it under the same lock in which `agreed` takes the answer. A second offer of the same side does not reach the call: the dialog on that side answers it 500 (RFC 3311 5.2).

### When the relay itself refuses the offer

There is a second way for an offer to be turned down: the relay itself refuses the `Modify` of the offer while the offer passes the P-CSCF. What an error answer of the relay means is fixed by the control API.

[internal/agw/api.go](../../../internal/agw/api.go)

```go
// ErrRejected marks the error with which a media node answered a
// request, over the control API or in an H.248 Error descriptor. A
// media node of this project carries out none of a request that it
// answers with an error, so its controller knows that nothing changed.
// Any other error, such as a request that got no answer in time, leaves
// the controller unable to tell whether the node carried it out.
var ErrRejected = errors.New("agw: the media node rejected the request")
```

A media node of this project carries out nothing of a request that it answers with an error. So after an `ErrRejected` error, the controller knows that nothing changed. The P-CSCF cannot make an offer that names the relay, so it does not pass the request on and answers it 500 itself (RFC 3261 21.5.1). The relay changed nothing, so there is nothing to put back either. The call goes on with the last offer and answer.

## When no response comes

When a re-INVITE or an UPDATE gets no final response, the session is also as it was before the request. At the P-CSCF, `unanswered` gets the error `err` in place of a final response. `answeredWith2xx` is false, so the relay goes back as it does for a rejection. Then `ims.Finish` answers the party that offered with 504 (Server Time-out). The CSCFs of this implementation answer 504 to a request that the next node never answered.

Whether the call goes on depends on what the party that offered receives.

- A 504 is an ordinary response other than 2xx. The session is as before, and the dialog goes on.
- When its own transaction times out before the 504 reaches it, or when it receives a 408 or a 481, the UAC ends the dialog (RFC 3261 12.2.1.2). The UA of this implementation then sends a BYE (`lost` in `internal/sip/indialog.go`).

Either way, the P-CSCF has already put the relay back. When the call goes on, the media flow as the last offer and answer said. When it ends, the P-CSCF releases the context as the BYE passes it.

## When it is not known whether the relay made the change

The relay may not answer the `Modify` of an offer in time, or give an answer that the P-CSCF cannot read. The relay may then have carried the `Modify` out. If it did, the termination now sends to an address that the party that offered will no longer take. The relay may also answer that it has lost the context or the termination of the call, as a relay that restarted without its store does. The media of the call then no longer pass through the relay at all.

The P-CSCF decides how to answer the request, and whether the call stays, in `notRelayed`.

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
	resp := refusalOf(st.Request, err, "")
	keep := errors.Is(err, errBody) || agw.MediaAsBefore(err)
	if keep && st.Request.Method != sip.PRACK {
		log.Warn("the SDP of the request is not pointed at the media relay: the request goes no further", "status", resp.StatusCode, "error", err.Error())
		st.Respond(resp)
		return
	}
	log.Warn("the SDP of the request is not pointed at the media relay: the P-CSCF releases the dialog", "status", resp.StatusCode, "error", err.Error())
	st.Respond(resp)
	p.release(d.Key, SDPNotRelayed, false, log)
```

The input is why the offer could not be put through the relay, `err`. The call stays (`keep`) only when the relay is known to have changed nothing: when the P-CSCF could not read the SDP and asked the relay nothing (`errBody`), or when the relay answered with an error (`ErrRejected`) and still holds the media of the call (`agw.MediaAsBefore`). An error that says the context or the termination is gone is left out, even when the relay answered with it, and so is a context in a relay that this P-CSCF does not list (`errRelayNotListed`): the media are gone, and every later offer would fail the same way. A PRACK is left out too. When the UAS sends the reliable response again, the UAC should not send another PRACK for it (RFC 3262 4), so the reliable response would stay unacknowledged.

In every other case the P-CSCF answers the request, with 500 or the like, and then releases the call: a BYE to each party, and the release of the PCRF session and of the relay context.

When the relay does not take the answer in a response, the call ends too, but in another order. Nobody can refuse an answer: the party that answered has already taken the offer. The P-CSCF passes the 2xx on as it came, and sends the BYEs after the ACK for a re-INVITE, or after the 2xx for an UPDATE. The part of `renegotiate` that decides this is:

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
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
```

`stage.Done()` becomes true only once the relay has taken the SDP of a 2xx or of a reliable provisional response, the responses that carry the answer (RFC 3261 13.2.1, 14.1). An SDP that the relay took from a 183 that is not reliable leaves it false. So when the relay took such an SDP and then does not take that of the 2xx, the answer of the request is the one that it did not take, and the P-CSCF releases the dialog as it does without the 183 before it. Once the answer is done, the SDP that fails can only repeat it: that of the 2xx after the reliable provisional response that carried the answer, with preconditions or without, or that of a 2xx that comes again until its ACK arrives. The relay has that answer already, so nothing changes, and the call goes on. For a re-INVITE, `release` with `true` marks the dialog in the store before the 2xx goes on, and the instance that passes the ACK, which may be another one, sends the BYEs after it.

`releasing` keeps what is left of the release for the end of the request. Once the final response has gone, `answered` hands it to `finishRelease`:

[internal/pcscf/release.go](../../../internal/pcscf/release.go)

```go
func (p *PCSCF) finishRelease(r sdpRelease, key DialogKey, final *sip.Message, err error, log *slog.Logger) {
	switch r {
	case releaseWhenEnded:
		p.release(key, SDPNotRelayed, false, log)
	case releaseAfterACK:
		if !answeredWith2xx(final, err) {
			p.releaseNow(key, log)
		}
	}
}
```

An UPDATE has no ACK, so its release starts once its 2xx has gone (`releaseWhenEnded`). After a 2xx to a re-INVITE, `finishRelease` leaves the release to the ACK. The answer that the relay did not take may also have come in a 183, and the re-INVITE may then end with a final response other than 2xx, or with none. No ACK of a 2xx comes then: the ACK of such a response goes hop by hop (RFC 3261 17.1.1.3), and the server transaction of the P-CSCF takes it (17.2.1). So `finishRelease` sends the BYEs at once, rather than after the wait for the ACK.

The IBCF draws the same line, with the same `agw.MediaAsBefore`.

[internal/ibcf/call.go](../../../internal/ibcf/call.go)

```go
func callStays(err error) bool {
	return errors.Is(err, errMalformedSDP) || errors.Is(err, errNotKept) || agw.MediaAsBefore(err)
}
```

What only the IBCF has is `errNotKept`: the TrGW reserved the context, but the IBCF could not write the record of the call that keeps it to the store. The context stays with the call, so the call can go on.

## When the change back itself fails

The far end turns the offer down, and the P-CSCF sends the `Modify` that puts the relay back, but the relay does not take it. The termination keeps sending to an address that the party that offered no longer takes. `goBack` returns false, and `unanswered` sets `releasing` to `releaseWhenEnded`.

The P-CSCF first passes the non-2xx response on to the party that offered, since the response itself is right. Then `finishRelease` sees `releaseWhenEnded` and releases the call. Each party gets a BYE, and the PCRF session and the relay context are released.

## A re-INVITE without an offer

A re-INVITE may carry no body. It then asks the other party for an offer: the 2xx carries the offer, and the ACK carries the answer (RFC 3261 13.2.1, 14.1). The offer and the answer cross the P-CSCF the other way round from a re-INVITE that offers, and `subsequent` hands such a request to `offerInResponse` in place of `renegotiate`. The rules of the sections above still hold: the relay moves with the offer, the PCRF hears of the media with the answer, and a request without a 2xx leaves the session as it was. What differs is where each step falls.

- **The offer of the 2xx moves the termination that faces the party that offered.** It goes through the relay like any other SDP, and the party that gets the offer hears the address of the other termination (TS 24.229 6.7.2.1). The party that offered is already listening where its offer says (RFC 3264 8.3.1), and the offer of a 2xx is answered in the ACK, not turned down. So the record of the dialog takes that address as done at once.
- **The answer of the ACK moves the other termination**, and only then does the PCRF get the service information, with the offer of the 2xx and this answer (TS 29.214 A.1).
- **The offer waits in the record of the dialog.** The ACK of a 2xx is a request of its own, not part of the INVITE transaction, and may pass another P-CSCF instance than the re-INVITE.

The other party may also answer the re-INVITE with its offer in a reliable provisional response. The answer is then in the PRACK of that response (RFC 3262 5), and the same three steps fall on the 183 and the PRACK: the offer of the 183 moves the termination that faces the party that offered, waits in the record of the dialog, and the answer of the PRACK moves the other termination and reaches the PCRF with the offer. The PRACK is a request within the dialog like the ACK, and may pass another instance too.

[internal/pcscf/dialog.go](../../../internal/pcscf/dialog.go)

```go
// ResponseOffer is the SDP offer that a response to a re-INVITE without
// an offer carried, as a Dialog keeps it until the request that answers
// it: the ACK of a 2xx (RFC 3261 13.2.1, 14.1), or the PRACK of a
// reliable provisional response (RFC 3262 5). That request may pass
// another P-CSCF instance than the re-INVITE, so the offer is in the
// Store rather than in the transaction.
type ResponseOffer struct {
	// CSeq is the sequence number of the re-INVITE, and ToUE is true
	// when it went towards the UE. Its ACK carries the same number (RFC
	// 3261 13.2.2.4), and so does the RAck of its PRACK (RFC 3262 7.2).
	// Both go the same way as the re-INVITE, which tells the request that
	// answers this offer from one of another request: each party numbers
	// its own requests (12.2.1.1), so the number alone does not.
	CSeq uint32
	ToUE bool
	// RSeq is that of the reliable provisional response that carried the
	// offer, which the RAck of its PRACK names (RFC 3262 7.2), or zero
	// for an offer in the 2xx.
	RSeq uint32
	// SDP is the offer as the UE sees it, and UE the address of the UE,
	// for the service information that the PCRF gets with the answer (TS
	// 29.214 A.1).
	SDP []byte
	UE  netip.Addr
	// Authorized is true once the ACK or the PRACK has brought the
	// answer. The PCRF gets that answer once (TS 29.214 A.1), when the
	// session has a policy session, though the same ACK comes again
	// while the far end sends its 2xx again, and a PRACK may come again
	// too (RFC 3262 4). For a PRACK it also tells that the offer and
	// answer are done, which answeredInPRACK reads.
	Authorized bool
	// Withdrawn is true for the offer of a reliable provisional
	// response whose re-INVITE got a final response other than 2xx
	// before the PRACK brought the answer. The session is as it was
	// before the re-INVITE (RFC 3261 14.1), and the P-CSCF has put the
	// relay back (offerInResponse). The UAS still processes a PRACK for
	// that response that comes after the final response (RFC 3262 3),
	// and the UAC may have sent it with the answer before it saw the
	// final response. That PRACK still finds this offer
	// (answeringPRACK), so that its SDP is not taken for an offer of its
	// own, and it goes on with the relay's address in its SDP, without
	// moving the relay or reaching the PCRF (answerInRequest).
	Withdrawn bool
	// NotRelayed is true for the offer of a reliable provisional response
	// that the relay did not take. That response went on as it came, and
	// the P-CSCF releases the dialog (offerInResponse). Its PRACK still
	// carries the answer to the offer (RFC 3262 5), and no offer of its
	// own (RFC 6337 2.2). That answer goes on as it came, to neither the
	// relay nor the PCRF (answerInRequest), as does the answer in the
	// ACK of a 2xx whose offer the relay did not take. SDP and UE are
	// then empty.
	NotRelayed bool
}
```

The ACK that answers the offer carries the CSeq number of the re-INVITE (RFC 3261 13.2.2.4), but the number alone does not tell it: each party numbers its own requests (12.2.1.1), so an ACK of the other party may carry the same number. `CSeq` and `ToUE` together pick the ACK out. The party that sent the 2xx sends it again until the ACK arrives (13.3.1.4), and the other party answers each 2xx with the ACK again. Each of those ACKs reaches the relay, which moves nothing, and `Authorized` has the answer reach the PCRF once. A 2xx that comes again leaves the offer that the record keeps, and `Authorized`, as they were.

For an offer in a reliable provisional response, `RSeq` keeps the RSeq of that response. The RAck of the PRACK names it with the CSeq of the re-INVITE (RFC 3262 7.2), and only a PRACK whose RAck names both answers the offer. The SDP of any other PRACK, such as one for a later reliable response, is a new offer, which goes to `renegotiate`. The UAC should not send the PRACK again when the 183 comes again, though doing so is no error (RFC 3262 4), and `Authorized` has such a PRACK reach the PCRF no more. The 2xx that ends the re-INVITE may repeat the offer. The record then keeps the offer of the 183, with `Authorized` set, and the ACK of that 2xx, which carries no answer, ends it.

The responses of the re-INVITE go through this part of `offerInResponse`:

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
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
```

`stage` plays the same part for the offer of a response, with `false` for a request that carries no offer: only a 2xx or a reliable provisional response carries the offer (RFC 3261 13.2.1, 14.1), and only such an offer goes into the record of the dialog, as `offer`. A 183 that is not reliable only shows it. The relay follows its SDP all the same, so that early media of the changed session pass, and `moved` keeps where the relay now sends. When the re-INVITE then gets no 2xx, the session is as it was before it (14.1). The `unanswered` of `offerInResponse` has that termination go back with `goBack`, as `stage.Rollback(false)` names it (`FacingUAS`), before the response goes on, and when the relay does not take it back, the P-CSCF releases the dialog once the response has gone, as for a re-INVITE that offers.

The offer of a reliable 183 brings the stage to `Offered`, and no further until its PRACK brings the answer (RFC 3262 5). The UAS may end the re-INVITE with an error response before that PRACK has come (RFC 3262 3). The offer then has no answer, so no offer and answer is done, and nothing of the change has been carried out (RFC 6141 3.3). The session is the one before the re-INVITE (RFC 3261 14.1). Sending to the old address again takes nothing from the party that offered: it has been ready to receive there as well as at the new address since it sent the offer (RFC 3264 8.3.1). So `Rollback` names the termination that faces that party, as after a 183 that is not reliable. The PRACK may pass another instance, so `unanswered` reads from the record of the dialog whether it has answered the offer (`answeredInPRACK`):

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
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
```

The record took the address of the offer as done when the reliable 183 passed. When no PRACK has answered the offer, the same step of the store has the record keep again the address from before the re-INVITE, unless another request has done an offer and answer on that side since, and `goBack` then puts the termination back there (`TestReINVITEWithoutAnOfferThatFailsBeforeThePRACKGoesBack` in `internal/pcscf/interleave_test.go`). When the PRACK has answered it, `AnswerInPRACK` makes the stage `Answered`: that offer and answer are done, with preconditions or without, yet the error leaves the session before the re-INVITE all the same (RFC 3261 14.1, RFC 6141 3.1). `Rollback` then names both terminations and `Undo`, as after an answer in a reliable 183 to a re-INVITE that offers. `takeBack` sets the record of the dialog and the PCRF back to `d`, and each termination goes back from where the record had it send: the one that faces the far end from its offer, the other from the answer of the PRACK (`TestFailedReINVITEWithoutAnOfferAfterAPreviewAndAReliableOfferGoesBack` in `internal/pcscf/offerless_test.go`). One crossing is left. The step of the store that `answeringPRACK` is part of notes the answer before `answerInRequest` moves the relay, writes the record and tells the PCRF. An error response that passes in between undoes the offer and answer, and the writes of the PRACK then set them again. The UAS sent such an error before it had the answer.

The same step marks the offer that the record keeps as `Withdrawn`, and keeps it there. The UE may have sent its PRACK with the answer before the error response reached it, and the far end still processes a PRACK of that 183 that comes after its final response (RFC 3262 3), so that PRACK goes on. `answeringPRACK` still finds the offer for it, so its SDP is not taken for an offer of its own, which would go to `renegotiate`. That SDP answers nothing, since the session is the one before the re-INVITE. `answerInRequest` has it name the relay rather than the UE (`showRelay`), and neither moves the relay, nor changes the record, nor tells the PCRF (`TestPRACKAfterTheFailureOfItsReINVITEChangesNothing`). Whether the PRACK answered and the withdrawal are one step of the store, so a PRACK that crosses the error response has either answered first, and its offer and answer go back with the re-INVITE, or finds the offer withdrawn, and changes nothing.

When the relay does not take the offer of the 2xx before an offer is done (`stage.Done()` is false), after such a 183 too, the P-CSCF has no SDP of its own with the address of the relay to pass on. The 2xx is the final response of the request and goes on as it came, and `release` with `true` waits for its ACK, so that no BYE overtakes the 2xx. The record then keeps no offer, and the answer of that ACK reaches neither the relay nor the PCRF. The P-CSCF releases the dialog in the same way when the store does not take the offer: the answer of the ACK or the PRACK could then not reach the PCRF, and the ACK would go on as it came. Either way `releasing` is `releaseAfterACK`. When the offer came in a 183 and the re-INVITE then ends without a 2xx, no ACK of a 2xx comes, and `finishRelease` sends the BYEs once that response has gone, as it does after an answer in a 183.

The ACK is handled in `forwardACK`:

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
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
```

`answering` gives the kept offer when this ACK is the one that answers it, and `first` is true only the first time. `answerInRequest` puts the answer through the relay, writes the new address to the record of the dialog, and, when `first` is true, sends the offer and this answer to the PCRF. When the relay does not take the answer, the P-CSCF has no answer of its own to pass on, and no response to an ACK is allowed. An ACK sent on as it came would take the media of the other party past the relay. So the ACK goes no further, and the P-CSCF releases the dialog at once. The other party, which got no ACK, sends its 2xx again until the BYE arrives, or ends the session itself when it has sent it for 64×T1 (32 seconds) without an ACK (RFC 3261 13.3.1.4). T1 is the estimate of the round-trip time in RFC 3261, 500 milliseconds by default (17.1.1.1).

The PRACK is handled in `subsequent`, which takes the offer that it answers in the same step of the store as the note of its CSeq (`answeringPRACK`), and hands it to the same function:

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
	case kept && offered != nil:
		if err := p.answerInRequest(out, d, *offered, first, toUE, log); err != nil {
			p.notRelayed(st, d, err, log)
			return
		}
```

The PCRF gets the offer and the answer as the PRACK passes, before the PRACK has its 200. Once the answer has been sent, the parties set the session up as the offer and the answer say, even before the INVITE has its final response (RFC 3262 5), and the 200 to the PRACK carries no SDP to wait for. A PRACK can be answered, unlike an ACK, so when the relay does not take its answer, `notRelayed` answers it 500 and releases the dialog, as for any SDP of a PRACK that the relay does not take. A 2xx to the PRACK would tell the party that answered that the offer and the answer are done, though the answer never reached the party that offered.

A PRACK may also answer an offer that the relay did not take. When the relay does not take the offer of a reliable 183, the 183 goes on as it came, and the P-CSCF releases the dialog as for an offer of the 2xx that the relay does not take. The UE still answers that offer in the PRACK (RFC 3262 5), and the SDP of that PRACK is no offer of its own: a PRACK carries an offer only when the reliable response that it acknowledges carried an answer (RFC 6337 2.2). So, before the 183 goes on, `keepNotRelayed` has the record keep the offer with `NotRelayed` set and without its SDP. `answeringPRACK` finds it as it finds any offer of a 183, and `answerInRequest` leaves the PRACK as it came:

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
	switch {
	case offered.NotRelayed:
		return nil
	case offered.Withdrawn:
		return showRelay(out, d.Relay, toUE)
	}
```

The answer names the media of the UE as the offer of the far end reached the UE, past the relay. Were the SDP taken for an offer of its own and handed to `renegotiate`, the access termination would latch onto the UE again, and the far end would get the address of the core termination: an answer at the relay to an offer that went past it. So the PRACK reaches the far end as it came, as the ACK of a 2xx whose offer the relay did not take does, and the far end answers it 200 (RFC 3262 3). The PCRF gets nothing for that offer and answer, and the BYEs go once the ACK of the 2xx has passed.

Neither the offer of a 2xx nor the answer of an ACK can be refused: the first is the final response of the request, and no response to an ACK is allowed. So with a re-INVITE without an offer, a relay that fails at either step leaves the P-CSCF nothing but ending the call. The 500 that turns down an offer in a request and keeps the call has no counterpart here, nor with an offer in a reliable 183: the PRACK with the answer can be answered 500, but the call ends with it.

## The failure cases side by side

The table lists the four failures and the cases close to them.

| Failure | Setting of the relay | Where it goes back to | The call |
| --- | --- | --- | --- |
| The far end rejected the offer before answering it (488, the 487 of a cancel, ...) | Moved to the address of the offer | The last that is done, before the response goes on | Goes on |
| The far end returns 488 or 580, or 487 after a cancel, after answering in a reliable 183, with preconditions or without | Moved to the addresses of the offer and of that answer | The last that is done before the re-INVITE, on both sides, before the response goes on; the PCRF gets those media again | Goes on |
| The far end returns 580 after answering in a reliable 183, and a later reliable 183 differs | Where the responses last said | The last that is done before the re-INVITE, from where the later 183 left each termination; the first answer is the one that was done (RFC 6337 3.1.1) | Goes on |
| As above, with an UPDATE within the re-INVITE whose offer and answer are done before the error | Moved to the addresses of that UPDATE | The last that is done before the re-INVITE, from where the UPDATE left each termination; the PCRF gets the media before the re-INVITE, not those of the UPDATE (RFC 6141 3.1, RFC 6337 3.4) | Goes on |
| As above, with an UPDATE within the re-INVITE whose answer has not come when the error passes | The termination facing the party that sent the UPDATE at the address of its offer | The other termination, the record and the PCRF go back to before the re-INVITE, and that termination stays. The 200 of the UPDATE then moves the other termination, the record and the PCRF to its offer and answer; its failure puts that termination back too | Goes on |
| The relay refused the `Modify` of the offer (not a PRACK) | Unchanged | Nothing; the P-CSCF answers 500 and the request goes no further | Goes on |
| An UPDATE turned down after its offer crossed the 2xx of a re-INVITE from the other party | Moved to the address of the offer of the UPDATE | The answer of that 2xx, which the record of the dialog keeps when the UPDATE fails | Goes on |
| No final response | Moved to the address of the offer | The last that is done; then 504 | Goes on after a 504; the UAC ends it after its own timeout, a 408 or a 481 |
| The relay did not answer in time, or its answer cannot be read | Not known | Cannot be decided | The P-CSCF answers 500 and sends a BYE to each party |
| The relay has lost the context | No media | Nothing | The P-CSCF answers 500 and sends a BYE to each party |
| The relay does not take the answer in a response, also after a 183 that is not reliable showed it | Not known on the side that answered | Cannot be decided | The 2xx goes on, then a BYE to each party: after the ACK for a re-INVITE, after the 2xx for an UPDATE |
| A re-INVITE without an offer gets no 2xx after a 183 that is not reliable showed the offer | Moved to the address of that SDP | The last that is done, before the response goes on | Goes on |
| A re-INVITE without an offer gets no 2xx before the PRACK has answered the offer of a reliable 183, also after a 183 that is not reliable showed one | Moved to the address of that offer | The last that is done, before the response goes on | Goes on |
| A re-INVITE without an offer gets no 2xx after the PRACK has answered the offer of a reliable 183 | Matches that offer and answer | The last that is done before the re-INVITE, on both sides, before the response goes on; the PCRF gets those media again | Goes on |
| The PRACK with the answer to the offer of a reliable 183 passes after the error response to its re-INVITE | Back where the last offer and answer said | Nothing; the PRACK goes on with the address of the relay | Goes on |
| The relay does not take the offer in the 2xx of a re-INVITE without an offer, also after such a 183 | Not known on the side that offered | Cannot be decided | The 2xx and its ACK go on, then a BYE to each party |
| The relay does not take the offer of a 183 to a re-INVITE without an offer, reliable or not, and the re-INVITE then gets no 2xx | Not known on the side that offered | Cannot be decided | The final response goes on, then at once a BYE to each party |
| The relay does not take the offer of a reliable 183 to a re-INVITE without an offer, and the re-INVITE then gets its 2xx | Not known on the side that offered | Cannot be decided | The 183, its PRACK with the answer, the 2xx and its ACK go on as they came, then a BYE to each party |
| The relay does not take the answer in the ACK | Not known on the side that answered | Cannot be decided | The ACK goes no further; a BYE to each party |
| The relay does not take the answer in the PRACK of a reliable 183 that carried the offer | Not known on the side that answered | Cannot be decided | The P-CSCF answers the PRACK 500 and sends a BYE to each party |
| The `Modify` that puts the relay back fails | Still at the address of the offer | Could not go back | The non-2xx goes on, then a BYE to each party |

Every row of the table follows the first property. The call goes on when the P-CSCF knows that the setting of the relay matches the last offer and answer. When it cannot make them match, or cannot tell whether they match, it ends the call.

## Three ways compared

There are several ways to handle the relay after an offer is turned down. None of them breaks the rules of the standards above. They differ in what they keep and what they give up.

| Way | What it keeps | What it gives up or needs | When it fits |
| --- | --- | --- | --- |
| Put the relay back first (this implementation) | The call, with the media as SIP agreed | One more request to the relay on a failure, and the response waits for its answer (at most 2 s). The addresses that are done, readable by whichever instance handles the response | The relay answers, and says so when it did nothing. The controller can keep the addresses that are done per dialog |
| End the call | Media never stay apart from the agreement. No addresses to keep | An ordinary rejection or cancel drops the call: a response that in SIP means "nothing changed" becomes a hang-up | Only when the setting of the relay is not known, or cannot be put back |
| Keep the new setting | No more requests to the relay | When the party that offered stops taking media at the new address, one direction of the audio is lost silently | When the offer did not change the address, or when the termination sends to the source of the packets it gets rather than to the SDP |

**Ending the call** does not suit every failure. A UE that uses preconditions cancels a re-INVITE whose resources could not be reserved (TS 24.229 6.1.4.2 item b). If each such 487 dropped the call, a lack of resources would reach the user as a call cut off. Even when the cancel comes after an answer in a reliable provisional response, the 487 leaves the session as it was before the re-INVITE (RFC 3261 14.1), and the P-CSCF puts the relay and the PCRF back. A UAS that has already carried out a change answers a CANCEL with a 2xx rather than a 487 (RFC 6141 3.8), so a 487 after an answer comes from a UAS that has carried nothing out, as with preconditions, or from one that does not follow that clause. This implementation ends the call only when the state of the relay does not match the agreement, or when it cannot tell.

**Keeping the new setting** is safe only in a few cases. When the offer did not change the address, there is nothing to undo, and `goBack` sends no `Modify`. A relay that sends to the source of the packets it gets (latching) depends less on the address in the SDP. Even so, the access termination does not move to a new source by itself once it has latched; it moves only when the P-CSCF asks it to latch again. And the core termination of this implementation does not latch: it sends to the address of the latest SDP. On that termination, which faces the network, putting the relay back is what keeps the audio right.

After an answer in a reliable provisional response, one more way is to **keep that answer until the UAC offers anew**. The relay, the record of the dialog and the PCRF would stay at the answer of the 183 after the error, and the new offer of the UAC would move them to the session before the re-INVITE. No request is needed to go back. But it follows neither party. From the error on, the UAC takes its media where the session before the re-INVITE says (RFC 3261 14.1, RFC 6141 3.7). Until the new offer, the relay sends the media of the other party to the address of the failed offer, where the UAC no longer has to take it, and the PCRF keeps authorised media that the session does not have. With preconditions no new offer comes at all: the answer only made the new media ready and nothing was carried out (RFC 6141 3.3), and the UAC offers anew only after a change that was carried out (RFC 6141 3.4). The UE of this implementation does the same (`resynchronize` in `internal/ue/session.go`). The relay and the PCRF would then keep the media of the failed re-INVITE until the call ends.

A further way is to **change the relay only when the answer comes**. The relay is left alone on the offer, and both terminations change as the answer passes. Nothing has to go back after a rejection. RFC 3264 8.3.1 has the party that offered keep taking media at the old port until it has the answer and media arrive at the new one, so sending to the old address in the meantime also follows the rules. In exchange, the failures of the relay all fall on the moment the answer passes. Nobody can refuse an answer, so a relay that fails then leaves nothing but ending the call. When the relay moves on the offer, most of its failures cost only a 500 to the offer. This implementation does not do this for the relay, but it does for the PCRF: the P-CSCF tells the PCRF of the changed media neither on the offer nor on the SDP of a provisional response that is not reliable, but only when the answer comes in a 2xx or a reliable provisional response, or, for a re-INVITE without an offer, in the ACK or the PRACK. So an offer that is turned down leaves nothing to undo at the PCRF, even after a 183 that showed its answer early. An answer in a reliable provisional response is the one case that does: that answer is done, so the PCRF gets it, and with preconditions the UEs reserve the resources of the new media with it. After an error response the P-CSCF gives the PCRF the media before the re-INVITE again (`takeBack`). For the PCRF the trade differs from that of the relay. Moving the relay early lets the early media of the renegotiated session through and leaves most failures of the relay at the offer, while telling the PCRF early would reserve resources for media that nobody has agreed.

The controller could also ask the relay for its setting before it decides, which would leave fewer cases unknown. But the control operations of this implementation have none that reads the setting of a termination, and the response would wait for the question as well.

## What this implementation chooses, and its limits

**The P-CSCF.** It moves the relay when the offer passes, and puts it back before a non-2xx response goes on. It tells the PCRF of the changed media only once the answer is done, in a 2xx, in a reliable provisional response, or in the ACK or the PRACK of a re-INVITE without an offer, so a failed renegotiation leaves the PCRF with the media of the last offer and answer that are done; after an answer in a reliable provisional response, it gives the PCRF those media again. It keeps the addresses that are done with the record of the dialog, in the store that the instances share. When a re-INVITE passes the first instance and the next UPDATE the second, the second can put the relay back. The limits are these.

- When the addresses that are done cannot be written to the store, a later offer that is turned down puts the relay back where the offer and answer before them said. The same holds when `takeBack` cannot write them after a re-INVITE whose answer came in a reliable provisional response.
- When the store cannot keep that an offer is on its way (`noteOffer`), an error response to a re-INVITE that passes before the answer to that offer takes the termination back all the same. Once the answer has come, that termination sends where the offer and answer before the re-INVITE said, while the record of the dialog has it send where the offer said, until the next offer.
- An error response to a re-INVITE that passes while the 200 of an UPDATE within it is on its way through another P-CSCF instance, after the relay has taken the answer and before the record of the dialog has, puts the termination that faces the party that answered back, and the record then takes the answer of the UPDATE all the same.
- An error response to a re-INVITE without an offer that passes while the PRACK with the answer to the offer of its reliable 183 is still on its way through the P-CSCF, after the store has noted that answer and before `answerInRequest` has written it, leaves the relay, the record of the dialog and the PCRF at that offer and answer. The UAS sent such an error before it had the answer.
- When the offer in the 2xx or the reliable provisional response of a re-INVITE without an offer cannot be written to the store, the P-CSCF releases the dialog, since the answer of the ACK or the PRACK could then not reach the PCRF, and the ACK would take the media past the relay.
- When the relay does not answer, the P-CSCF has no way to check the state of the relay. It ends the call.
- The BYEs that end a call for a failure of the relay follow 5.2.8.1.2, but that clause does not name this trigger. It is the choice of this implementation. The Reason of the BYE is `SIP;cause=503;text="Service Unavailable"`.
- When the PCRF refuses the changed media, the P-CSCF only logs it, and the call stays authorised as before (a `SIMPLIFIED:` in the code; TS 29.214 4.4.2).

**The IBCF.** Like the P-CSCF with its relay, it puts the TrGW back before a non-2xx response goes on, and releases the call when it cannot. Where it puts the TrGW back follows these rules.

- It keeps an `imsalg.Answer` for each request in `requests` of the call (`answering`), and moves it with `Next` as the responses pass and with `AnswerInPRACK` when the PRACK answers the offer of a reliable provisional response. When the request fails, `rollBack` takes the terminations that `Rollback` names.
- Once a response has carried the answer, or the offer of a re-INVITE without one, `answering` also keeps `agreed` as it was before it, and when the answer is done, `rollBack` puts `agreed` back and both terminations with it; for a re-INVITE without an offer that is once the PRACK has answered (`TestReINVITEWithoutAnOfferThatFailsAfterThePRACKGoesBack`).
- Each termination goes back where `agreed` says when the request fails, so an offer and answer that another request has done in the meantime stays, as at the P-CSCF. Those that an UPDATE did within a re-INVITE that `rollBack` undoes go with it, and `goBack` has each termination go from where it sends (`sends`) back to `agreed`, whichever request moved it (`TestReINVITEAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt`).
- A termination that sends for the offer of a request that has no answer yet, which `offering` of the call names from the moment the IBCF puts the offer through the TrGW, is left where it is, with an undo or without (`TestUPDATEAnsweredAfterTheErrorOfItsReINVITE`).
- The SDP of a response after the one that carried the answer, or the offer, repeats it (RFC 6337 3.1.1), and changes neither `agreed` nor the stage; when the request then fails, the terminations go back from where that later SDP left them (`TestReINVITEAnsweredInAReliable183ThatFailsGoesBackToBeforeIt` in `internal/ibcf/interleave_internal_test.go`).
- When the request fails before the PRACK has answered the offer of a reliable 183, `rollBack` marks that offer `withdrawn` rather than dropping it. A PRACK with the answer that reaches the call after that, because the caller sent it before the error response reached it, still finds the offer in `prackAnswers`, so its SDP is not taken for an offer of its own. It goes on with the address of the TrGW (`showTrGW`), and the TrGW is told nothing. `prackAnswers` reads and claims the offer under the lock of the call before the TrGW is told anything, so a PRACK that crosses the error response has either answered first, and its offer and answer go back with the re-INVITE, or finds the offer withdrawn, and changes nothing (`TestReINVITEWithoutAnOfferThatFailsAfterThePRACKGoesBack` and `TestPRACKAfterTheFailureOfItsReINVITEChangesNothing` in `internal/ibcf/interleave_internal_test.go`).

It differs from the P-CSCF in two ways.

- When the TrGW does not take the SDP of a 2xx, the IBCF does not pass that 2xx on, since its SDP names the address of the side that sent it, past the TrGW. The request that waits for the response gets 500 in the place of the 2xx, and each side a BYE (`notPassedOn` in `internal/ibcf/call.go`, `TestRefusedAnswerWithinTheCallEndsTheCall` in `internal/ibcf/refusedanswer_test.go`).
- The addresses that are done are kept elsewhere. The IBCF is a B2BUA, and the two dialogs of a call are in the process of the instance that took its INVITE. The requests within the call always come back to that instance, so its memory is enough for those addresses too. When the instance stops, the call stops with it, and as long as the store remains, the instance that starts again under the same name ends the call from its record there ([Interconnection between networks](interconnect.md) and [Taking a node out for maintenance, and losing it](design-maintenance.md)).

The limit is this.

- One crossing of a PRACK remains. Between `prackAnswers` letting the PRACK answer and `agree` writing `agreed` once its SDP has gone through the TrGW, there is a gap. An error response that passes in that gap has `rollBack` undo the offer and answer, and `agree` then writes them back to `agreed`. Such an error response is one that the UAS sent before it had the answer. A PRACK that comes after the IBCF has passed the error response on does not reach the call: the IBCF is the UAS of that leg, and its UA answers it 200 itself.

**Offers at the same time.** The two parties may each send an offer, in two requests. When one request fails, the IBCF puts back only the terminations that this request moved (`rollBack`). A termination that the other request moved waits for the outcome of that request, also when the request that fails is a re-INVITE whose offer and answer are undone.

## What the tests check

The explanation of this chapter was checked against the following code and tests. Each test was run and passes as a Go test of this repository. The parties and the relays of the tests are test doubles, and the tests drive the flow with the responses those give.

- `TestRejectedOfferPutsTheRelayBack` in `internal/pcscf/rollback_test.go`. For an UPDATE and a re-INVITE, and an offer from either party, the termination sends to the old address again after the 488, and the call stays up.
- `TestCancelledReInvitePutsTheRelayBack` in the same file. While the re-INVITE is pending the relay sends to the address of the offer; after the 487 of the cancel it is back at the old address; the Reason of the CANCEL reaches the far end.
- `TestRejectedOfferGoesBackToTheLastOfferAndAnswer` in the same file. The relay goes back to the offer and answer of the last re-INVITE that got a 2xx, not to those of the INVITE.
- `TestRejectedOfferAfterAPreviewPutsBothSidesBack` in the same file. Both terminations go back, the one that a 183 that is not reliable moved included.
- `TestRejectedOfferEndsTheCallWhenTheRelayDoesNotGoBack` in the same file. When the `Modify` back fails, each party gets a BYE after the 488 has gone on, and the PCRF session and the context are released.
- `TestRejectedOfferAfterAPreviewKeepsTheAuthorisedMedia` in `internal/pcscf/renegotiate_test.go`. The far end shows its answer to a re-INVITE in a 183 that is not reliable and then answers 488. The PCRF still authorises the media of the INVITE, and the relay holds the one context of the call. The next offer, answered in a 200, has the PCRF authorise the media of that answer.
- `TestAnswerAfterAPreviewIsAuthorisedOnce` in the same file. After a 183 that is not reliable, the far end answers in its 200. The PCRF gets nothing for the 183, and the media of the 200 once.
- `TestRejectedOfferAfterAReliableAnswerGoesBack` in the same file. The UE offers in a re-INVITE, the far end answers in a reliable 183, which the UE acknowledges with a PRACK, and then answers 488 without preconditions, or 488 or 580 with them, or the UE cancels the re-INVITE and the far end answers 487, with preconditions or without. Both terminations go back to the media of the INVITE, the record of the dialog keeps those addresses and media again, and the PCRF gets two pieces of service information for the re-INVITE: the answer of the 183, and the media of the INVITE again. The UE then offers the media of the INVITE anew in a re-INVITE, and its 200 leaves the relay, the record and the PCRF at those media.
- `TestRefusedAnswerOfThe2xxAfterAPreviewReleasesTheDialog` in the same file. The relay takes the SDP of a 183 that is not reliable and then not the answer of the 200. The 200 and its ACK go on, each party then gets a BYE, and the PCRF gets nothing for that answer.
- `TestRefusedAnswerOfThe2xxAfterAReliableAnswerWithPreconditionsKeepsTheCall` in the same file. The far end answers a re-INVITE with preconditions in a reliable 183, which the UE acknowledges with a PRACK, and the relay then does not take the SDP of the 200. That answer was done already, so the 200 and its ACK go on, nobody gets a BYE, and the relay keeps the context of the call.
- `TestReINVITEAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt` in `internal/pcscf/interleave_test.go` and `internal/ibcf/interleave_internal_test.go`. As above with preconditions, but before the 580 an UPDATE of either party has done an offer and answer within the re-INVITE: one that moves both sides, also after a re-INVITE and a 183 without preconditions, one that moves only the side that the re-INVITE left, or the UPDATE of the UE or the caller that confirms its preconditions. After the 580 each termination is back at the media of the INVITE, the record of the dialog and the call keep those addresses, and the PCRF gets the media of the INVITE once more, not those of the UPDATE.
- `TestUPDATEAnsweredAfterTheErrorOfItsReINVITE` in `internal/pcscf/interleave_test.go` and `internal/ibcf/interleave_internal_test.go`. As above, with preconditions or without, or after a re-INVITE without an offer whose offer the PRACK answered, but the 580 passes while an UPDATE of either party still waits for its final response. The 580 tells the termination facing the party that sent the UPDATE nothing, and puts the other one, the record of the dialog or `agreed` of the call, and at the P-CSCF the PCRF, back to the INVITE. A 200 of the UPDATE after it leaves both terminations, the record and the PCRF at the offer and answer of the UPDATE; a 488 puts that termination back to the INVITE too, and the PCRF gets nothing for it.
- `TestReINVITEThatFailsAfterAnUPDATEWhose2xxHadNoAnswerGoesBack` in `internal/pcscf/interleave_test.go`. The far end sends an UPDATE with an offer, and the UE ends it with a 200 without an answer. The UE then offers in a re-INVITE, which the far end answers in a reliable 183 and ends with 580. The 200 ended the UPDATE, so the record names no request whose offer is on its way, and both terminations go back to the addresses of the INVITE.
- `TestSecondOfferOfTheUEWhileItsUPDATEWaitsLeavesThatUPDATEOnItsWay` in the same file. While an UPDATE of the UE waits for its final response within a re-INVITE answered in a reliable 183, the UE sends a second UPDATE with the same offer, which the far end answers 500. The record still names the first UPDATE, so the 580 of the re-INVITE leaves the access termination where its offer has it send, and the 200 of the first UPDATE then completes the offer and answer.
- `TestReINVITEOfTheFarEndAnsweredInAReliable183ThatFailsAfterAnUPDATEGoesBackToBeforeIt` in `internal/pcscf/interleave_test.go`. As above with a re-INVITE of the far end, whose UAC faces the core termination: after an UPDATE that takes the UE back to the address of the INVITE, the 580 of the UE has the core termination go back and tells the access termination nothing.
- `TestReINVITEAnsweredInAReliable183ThatFailsAfterTheStoreMissedItsAnswerGoesBack` in the same file. With preconditions or without, the store fails only while the reliable 183 passes, so the record keeps the addresses of the INVITE while the relay sends where the re-INVITE and its 183 said. After the 580 both terminations go back to the addresses of the INVITE, also after an UPDATE of the far end that the store kept, and the record and the PCRF end with the media of the INVITE.
- `TestReINVITEAnsweredInAReliable183ThatFailsWhileTheStoreFailsGoesBackFromItsOwnAddresses` in the same file. The store fails as the 580 comes, after an UPDATE of the far end that moved only the core termination. The access termination goes back from the offer of the re-INVITE, the core termination keeps sending where the UPDATE said, the record keeps the offer and answer of the UPDATE, and the PCRF gets the media of the INVITE.
- `TestOfferInThe2xxOfAReINVITEWithoutAnOfferIsRelayedAndAuthorised` and `TestOfferInThe2xxOfTheUEIsRelayedAndAuthorised` in `internal/pcscf/offerless_test.go`. Whichever party gets the re-INVITE without an offer, the offer of its 2xx moves the termination that faces it and names the other termination, the answer of the ACK moves the other termination, and the PCRF gets the service information once the ACK has passed, not before.
- `TestACKWithTheAnswerSentAgainReachesThePCRFOnce`, `TestOfferInThe2xxSentAgainReachesThePCRFOnce` and `TestACKOfAnotherRequestLeavesTheOfferOfThe2xxWaiting` in the same file. An ACK or a 2xx that comes again reaches the PCRF no more. The ACK of the INVITE sent again, and an ACK of the far end with the CSeq number of the re-INVITE, leave the offer waiting for its own ACK.
- `TestOfferOfTheNextUPDATEThatFailsGoesBackToTheOfferOfThe2xx` in the same file. The offer of the 2xx and the answer of the ACK are the last that are done: an UPDATE turned down after them puts the relay back there.
- `TestFailedReINVITEWithoutAnOfferAfterAPreviewGoesBack` and `TestFailedReINVITEWithoutAnOfferEndsTheCallWhenTheRelayDoesNotGoBack` in the same file. After a 183 that is not reliable showed the offer, a 488 puts the core termination back, the call goes on, and the PCRF gets nothing. When the relay does not go back, each party gets a BYE after the 488.
- `TestFailedReINVITEWithoutAnOfferAfterAPreviewAndAReliableOfferGoesBack` in the same file. A 183 that is not reliable shows an offer, a reliable 183 then carries the offer, with preconditions or without, the UE answers it in the PRACK, and the re-INVITE ends with 488. Both terminations go back where the INVITE and its answer said, the record of the dialog keeps those addresses and media again, the PCRF gets the media of the INVITE again after it got those of the PRACK, and nobody gets a BYE.
- `TestRefusedOfferInThe2xxReleasesTheDialog` and `TestRefusedOfferInThe2xxAfterAPreviewReleasesTheDialog` in the same file. When the relay does not take the offer of the 2xx, with or without a 183 before it, the 2xx goes on, the BYEs come after its ACK, and the PCRF gets nothing.
- `TestRefusedOfferOfA183ToAReINVITEWithoutAnOfferThatFailsIsReleasedAtOnce` and `TestRefusedOfferOfA183ToAReINVITEWithoutAnOfferThatSucceedsIsReleasedAfterTheACK` in the same file. When the relay does not take the offer of a 183, reliable or not, and the re-INVITE then ends with 486, with the 487 of a cancel, or with no final response, each party gets a BYE once that response has gone, and the context and the PCRF session are released. When the re-INVITE gets its 2xx instead, the BYEs wait for its ACK.
- `TestPRACKOfARefusedOfferInAReliable183GoesOnAsItCame` in the same file. When the relay does not take the offer of a reliable 183, the PRACK with the answer reaches the far end as the UE sent it, with the same SDP, `Content-Type` and `RAck`. The access termination does not move and is not asked to latch again, the PCRF gets nothing, and each party gets a BYE after the ACK of the 2xx.
- `TestOfferInAReliable183AndTheAnswerInThePRACKAreRelayedAndAuthorised` in the same file. The far end offers in a reliable 183 and the UE answers in the PRACK. The offer moves the core termination, the answer the access termination, the record of the dialog keeps both addresses, and the PCRF gets the offer and the answer once the PRACK has passed. The 2xx that repeats the offer and its ACK without an answer change nothing, and reach the PCRF no more.
- `TestPRACKWithTheAnswerSentAgainReachesThePCRFOnce` in the same file. A PRACK sent again for the same 183 moves nothing, asks for no latching again, and reaches the PCRF no more.
- `TestRefusedAnswerInThePRACKReleasesTheDialog` in the same file. When the relay does not take the answer of the PRACK, the PRACK gets 500 and goes no further, each party gets a BYE, and the PCRF gets nothing.
- `TestRefusedAnswerInTheACKReleasesTheDialog` in the same file. When the relay does not take the answer of the ACK, the far end gets a BYE and no ACK, the UE gets a BYE, and the PCRF gets nothing.
- `TestRefusedOfferWithinTheDialogIsRejected` in `internal/pcscf/refusedoffer_test.go`. When the relay refuses the `Modify`, the P-CSCF answers 500 and passes nothing on, the call stays up, and the next offer goes through.
- `TestOfferWithinTheDialogEndsTheCallWhenTheRelayMayHaveTakenIt` in the same file. When the relay does not answer in time (the test relay has carried the change out), or answers that it has lost the context, the request gets 500 and each party a BYE.
- `TestRefusedAnswerWithinTheDialogReleasesTheCall` in `internal/pcscf/refusedanswer_test.go`. When the relay does not take the answer of a response, the BYEs come after the 200 has gone on (after the ACK for a re-INVITE).
- `TestRejectedOfferPutsTheTrGWBack`, `TestRejectedOfferEndsTheCallWhenTheTrGWDoesNotGoBack`, `TestCancelledReInvitePutsTheTrGWBack`, `TestRejectedOfferAfterAPreviewGoesBackToTheLastOfferAndAnswer` and `TestRejectedOfferAfterAReliableAnswerGoesBack` in `internal/ibcf/rollback_test.go`. The same rules hold for the IBCF and the TrGW: a 488 after an answer without preconditions in a reliable 183, a 580 after an answer with preconditions, and the 487 that the callee answers when UE A1 cancels after either answer, put both terminations of each TrGW back where they sent before the re-INVITE.
- `TestReINVITEAnsweredInAReliable183ThatFailsGoesBackToBeforeIt` in `internal/ibcf/interleave_internal_test.go`. After an answer in a reliable 183, with preconditions or without, or after a second reliable 183 at another port, a 488 puts both terminations of the TrGW and `agreed` back to the INVITE and its 200; the re-INVITE with which the caller then offers that session anew leaves them there.
- `TestUPDATEThatCrossedTheAnswerOfAReINVITEAndFailsKeepsThatAnswer` and `TestReINVITEWithoutAnOfferThatFailsBeforeThePRACKGoesBack` in `internal/pcscf/interleave_test.go` and `internal/ibcf/interleave_internal_test.go`, `TestReINVITEThatFailsAfterASecondReliable183GoesBackToBeforeIt` in the former, and `TestReINVITEWithoutAnOfferThatFailsAfterThePRACKGoesBack` in the latter. An UPDATE whose offer crossed the 2xx of a re-INVITE and that gets 491 leaves the termination at the answer of that 2xx. A re-INVITE without an offer that fails before the PRACK has answered the offer of a reliable 183, with a 183 that is not reliable before it or without, puts the termination that faces the party that offered back where the INVITE said, and the record of the dialog with it; after that PRACK both terminations go back, and the call keeps the addresses of the INVITE again. After a reliable 183 that answered, a later reliable 183 at another port and a 580 leave the relay and the record of the dialog back at the INVITE.
- `TestPRACKAfterTheFailureOfItsReINVITEChangesNothing` in `internal/pcscf/interleave_test.go` and `internal/ibcf/interleave_internal_test.go`. A PRACK with the answer that passes after the error response to its re-INVITE goes on with the address of the relay or the TrGW, and moves neither it nor the addresses that are done; at the P-CSCF it does not reach the PCRF either.
- `TestA481WithinTheDialogEndsTheCall` in `internal/sip/indialog_test.go` and `TestPRACKOfAReINVITEThatGets481EndsTheCall` in `internal/sip/reinviteprack_test.go`. A request within a dialog that gets 481 has the UA end the call with a BYE. No test times out a re-INVITE itself; what the UA does then is read from the code that calls `lost`, cited above.

## Seeing it in the guides and slides

The usual setup of the guides has no far end that turns an offer down and no relay that fails to answer. The tests above run these flows, for example `go test ./internal/pcscf -run 'TestRejectedOffer|TestRefusedOffer|TestCancelledReInvite'`. Sequence diagrams of the signalling are in the guide sections [When the relay does not take an offer](../../guide/en/call.md#when-the-relay-does-not-take-an-offer), [When the far end turns an offer down](../../guide/en/call.md#when-the-far-end-turns-an-offer-down) and [A re-INVITE that asks for an offer](../../guide/en/call.md#a-re-invite-that-asks-for-an-offer), and for interconnection in [A re-INVITE within the call](../../guide/en/interconnect.md#a-re-invite-within-the-call) and [When the TrGW does not take an SDP](../../guide/en/interconnect.md#when-the-trgw-does-not-take-an-sdp).

The next chapter looks at what happens to the work in progress when a node is taken out of service, and when it is lost. [Taking a node out for maintenance, and losing it](design-maintenance.md)
