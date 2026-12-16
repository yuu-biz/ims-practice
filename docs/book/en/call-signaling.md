# Transactions, dialogs and media negotiation in a call

The 183 comes back through the I-CSCF. The PRACK that acknowledges it skips that node, because the 183 is a response to the initial INVITE and the PRACK is a new request within a dialog. For the requests and responses of one call, this chapter answers three questions.

- Which requests and responses pass which nodes, and what each node keeps during the call.
- How the reliable 183, the PRACK and the SDP offer and answer settle the media, and where the P-CSCF rewrites the SDP.
- When a call fails or ends, which node decides the response, and what is freed.

Here are the answers first. A request and its responses form a transaction, and each response retraces the request’s path using Via. The PRACK is a new request within the dialog between two UAs. Of the proxies along the way, those that added Record-Route to the initial INVITE stay on the route for subsequent requests. The ACK that confirms an accepted call and the BYE that ends it also use that route.

A call of this implementation has three dialogs, because the MMTel AS is a B2BUA: it answers the INVITE it gets itself, and sends a new INVITE with a Call-ID of its own. The P-CSCF and the S-CSCF are proxies, which stay on the way of the dialogs by adding Record-Route. The I-CSCF adds no Record-Route, so it carries only the first INVITE and its responses.

The media is settled by the offer in the INVITE and the answer in a reliable 183. A PRACK confirms the 183, and this UE sends the 200 OK without SDP. Each time an offer or an answer passes, the P-CSCF rewrites the addresses of the SDP to those of the media relay. A call ended before the 200 OK ends with CANCEL; after the 200 OK, with BYE. When a call fails, the node that makes the response and the condition that decides it differ from case to case. In every case the P-CSCF frees the context in the relay once it sees the INVITE fail or a BYE end the dialog.

This chapter builds on [From a number to the other phone](call.md). It ties the way and the jobs of the nodes seen there to the conditions of the specifications, to the functions that decide, and to the tests that check them.

## The setup and the legs of this chapter

As in [From a number to the other phone](call.md#the-setup-of-this-chapter), the example is the `deploy/compose` setup, where UE 1 calls UE 2 by number. One P-CSCF and one S-CSCF serve both UEs, and the MMTel AS joins once on the caller's side and once on the callee's.

The three dialogs are these.

| Dialog | The UAs at its ends | Who made its Call-ID |
| --- | --- | --- |
| 1 | UE 1 and the MMTel AS on the caller's side | UE 1 |
| 2 | The MMTel AS on the caller's side and the MMTel AS on the callee's side | The MMTel AS on the caller's side |
| 3 | The MMTel AS on the callee's side and UE 2 | The MMTel AS on the callee's side |

A capture of one leg does not show the whole call: it shows the dialogs that cross that leg.

| Leg of the capture | Dialogs it shows |
| --- | --- |
| UE 1 and the P-CSCF | 1 |
| The P-CSCF and the S-CSCF | 1 and 3 |
| The S-CSCF and the MMTel AS | 1, 2, 3 |
| The S-CSCF and the I-CSCF | Only the INVITE of 2 and its responses (and the CANCEL when it is cancelled) |
| The P-CSCF and UE 2 | 3 |

A capture next to UE 1, for example, has only one Call-ID. The call still has three dialogs; the other two show between the S-CSCF and the MMTel AS. In this chapter, "three dialogs" is the number for the whole call, ASs included. The number comes from the AS joining on both sides in this setup; a call in another network does not always have three.

The editions of the specifications in this chapter are TS 24.229 V18.11.0, TS 29.228 V18.0.0, TS 23.003 V20.1.0 and GSMA IR.92 v24.0, and RFC 3261, RFC 3262, RFC 3264, RFC 3312, RFC 3326 and RFC 6141.

## A response follows Via, and a request within a dialog follows the route set

By RFC 3261 17, a transaction is a request with its responses, provisional and final. For an INVITE, the ACK for a final response other than 2xx belongs to the transaction too. The ACK for a 2xx does not: it is another request, which the UAC sends itself.

There is one transaction per hop. A proxy makes a server transaction when it gets a request, and a client transaction when it sends it on. A response goes back over the same nodes in reverse, taking off one Via of the request at each.

A dialog is a relation between two UAs. A Call-ID and the tags of both ends identify it (RFC 3261 12). On the UAC's side, a response to the INVITE makes the dialog when it has a tag in To and is a 101 to 199 or a 2xx (RFC 3261 12.1). A failure such as 486 or 404 makes no dialog, even with a tag in To.

[internal/sip/dialog.go](../../../internal/sip/dialog.go)

```go
	routes, err := recordRouteURIs(resp)
	if err != nil {
		return Dialog{}, err
	}
	// The response lists the proxies from the UAS to the UAC; the UAC's
	// route set starts with the proxy nearest to it.
	slices.Reverse(routes)
	return Dialog{
		ID:           DialogID{CallID: invite.Get("Call-ID"), LocalTag: tagOf(invite.Get("From")), RemoteTag: tagOf(resp.Get("To"))},
		State:        state,
		LocalSeq:     cseq.Number,
		LocalURI:     from.URI,
		RemoteURI:    to.URI,
		RemoteTarget: target,
		RouteSet:     routes,
	}, nil
}
```

This is the end of `NewUACDialog`. Its inputs are the INVITE that the UAC sent and the response `resp` that arrived. The ID of the dialog is made of the Call-ID of the INVITE, the tag of From (its own) and the tag of To of the response (the other end's). The route set is the Record-Route of the response. The Record-Route of a response lists the proxies starting from the one nearest the UAS (the side that answers the request), so the UAC reverses it to put the proxy nearest to it first (RFC 3261 12.1.2). `RemoteTarget` is the Contact of the other end. The later requests within the dialog go with the other end's Contact as their Request-URI and this route set as their Route (RFC 3261 12.2.1.1).

So a request within a dialog passes only the nodes that added Record-Route. The I-CSCF adds none, so it is in no route set. The next figure draws the 183 and its PRACKs together.

![The 183 retraces the way of the INVITE and passes the I-CSCF, but each PRACK ends at the far end of its dialog, and none passes the I-CSCF](figures/05-call.shape.prack-next.svg)

The upper 10 rows are the 183. It is a response to the INVITE, so it retraces the nodes that the INVITE passed, the I-CSCF included. The lower 16 rows are the PRACKs and their 200s, and nothing reaches the line of the I-CSCF. A PRACK from UE 1 ends at the AS on the caller's side, and the AS sends a PRACK of its own in the next dialog. The order of messages of different dialogs is not fixed, so the order of the rows is one example.

## The nodes that add Record-Route, and what each keeps during the call

Some nodes only forward requests; others are the ends of dialogs.

| Node | Its part | Record-Route | What it keeps during the call |
| --- | --- | --- | --- |
| UE 1, UE 2 | UA | Adds none (an end of a dialog) | Its own dialog (ID, route set, the other end's Contact, CSeq) |
| P-CSCF | Proxy | Adds it | A record of the dialog for each pass: the context in the relay, and the values that let it send a BYE |
| S-CSCF | Proxy | Adds it | A record of the original dialog identifier for each INVITE it sent to an AS |
| MMTel AS | B2BUA | Adds none (an end of a dialog) | The two dialogs of the side it got and the side it sent, and how they match |
| I-CSCF | Proxy | Adds none | Nothing. When the INVITE transaction is over, nothing is left |

The P-CSCF is no UA, but for each pass it stores a record of the dialog, `Dialog`. TS 24.229 has the P-CSCF store the Contact, the CSeq and the Record-Route of the INVITE and its response, and the ID of the dialog, so that it can release the session if needed. The P-CSCF also keeps the ID of the relay context in this record. The record is in the store (Store), so that any instance of the P-CSCF can handle the next request.

The S-CSCF keeps no dialog state. What it keeps is an `OriginalDialog` for each INVITE that it sent to an AS: when the INVITE comes back from the AS, it tells for which user, and after which iFC, to go on (TS 24.229 5.4.3.4). This record goes after 4 minutes. When the S-CSCF sends to an AS, it builds the Route and the Record-Route as follows.

[internal/scscf/services.go](../../../internal/scscf/services.go)

```go
	own := s.ownURI()
	own.Params.Set(odiParam, d.ID)
	toAS.Prepend("Route", sip.NameAddr{URI: own.String()}.String())
	toAS.Prepend("Route", sip.NameAddr{URI: server.String()}.String())
	// 5.4.3.2 step 5 b and 5.4.3.3 step 4 c: whom the server serves, and
	// in which session case, so that one server can tell its originating
	// services from its terminating ones (5.7.1.3A). Those steps leave
	// sescase and regstate to operator policy; this S-CSCF always adds
	// them.
	// There is one value, never two (RFC 8498 5).
	toAS.Set("P-Served-User", d.pServedUser().String())
	// Step 13 leaves it to the operator whether a request to an
	// application server in the trust domain is record-routed. This
	// S-CSCF stays on the path of every dialog it creates.
	if ims.CreatesDialog(toAS.Method) {
		sip.AddRecordRoute(toAS, s.ownURI())
	}
```

`d.ID` is the original dialog identifier made for this INVITE. The S-CSCF adds it to its own URI as `odi`, and puts that under the URI of the AS. So the new INVITE of the AS comes back to the S-CSCF with the `odi`. Whether to record-route an INVITE to an AS is up to the operator, and this S-CSCF always adds Record-Route. So the requests of dialogs 1, 2 and 3 alike pass the S-CSCF.

The MMTel AS is a routeing B2BUA of TS 24.229 5.7.5. It answers the INVITE it got (the side it got) as a UAS, and sends a new INVITE (the side it sent) as a UAC. The two sides are separate dialogs, and the AS copies a response or a request that it gets on one side onto the dialog of the other. That is why a PRACK, an ACK or a BYE ends at the AS in each dialog, and the AS sends it again in the next.

## A PRACK confirms the 183 that carries the answer

A provisional response (1xx) is not normally confirmed. UE 2's 183 carries the SDP of the answer, so if it got lost, UE 1 could not settle the media. That is why RFC 3262 defines reliable provisional responses. The procedure uses four header fields: Supported, Require, RSeq and RAck. The next three excerpts come from the record, from the INVITE that UE 1 sent, the 183 that UE 2 sent and the PRACK that UE 1 sent. First, UE 1 puts `100rel` in the Supported of the INVITE.

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
INVITE tel:+12025550102 SIP/2.0
…
CSeq: 1 INVITE
…
Supported: 100rel, timer, 199, precondition, replaces
```

`100rel` in Supported tells that UE 1 can take reliable provisional responses. UE 1 does not put `100rel` in Require, so whether a provisional response is sent reliably is UE 2's choice (RFC 3262 3). UE 2 sends the 183 as a reliable provisional response.

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
SIP/2.0 183 Session Progress
…
CSeq: 1 INVITE
…
Require: precondition
Content-Type: application/sdp
Require: 100rel
RSeq: 1960728177
```

The same `100rel` means different things in different header fields. In the Supported of the INVITE it tells that UE 1 can take such responses; in the Require of the 183 it tells that this response needs a PRACK. A reliable provisional response must have `100rel` in Require and an RSeq (RFC 3262 3). The RSeq is the number of the response. The UAS picks the first value of the transaction from 1 to 2^31−1, and adds one for each later reliable provisional response (RFC 3262 3, 7.1). RFC 3262 3 recommends picking the first value uniformly from that range, so the RSeq changes from run to run. `Require: precondition` belongs to preconditions, which [the VoLTE chapter](volte.md#no-ringing-until-the-resources-are-there) reads.

UE 1 points at the 183 it got with the RAck of the PRACK.

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
PRACK sip:ab6af11f-a43e-860e-9064-207615ae1f12@172.28.0.101:5060 SIP/2.0
…
CSeq: 2 PRACK
…
RAck: 1960728177 1 INVITE
```

The RAck has three values. The first, 1960728177, is the RSeq of the 183; the second, 1, and the third, INVITE, are the number and the method of the 183's CSeq, `1 INVITE` (RFC 3262 7.2). The PRACK's own CSeq is `2 PRACK`, which is not the second value of the RAck. Once UE 2 gets a PRACK in the dialog of the 183 whose three RAck values match the RSeq and the CSeq of the 183, it stops sending that 183 again (RFC 3262 3). The RSeq alone is not enough, because RSeq numbers are counted for each INVITE apart.

The test network that takes this record has no MMTel AS, so the 183 that UE 1 got is the 183 that UE 2 sent, and the RSeq and the RAck hold the same value. In the setup of this chapter, the AS makes the 183 again for each dialog and gives it its own RSeq number in that dialog, because the UA of each dialog writes RSeq and RAck itself. So UE 1's RAck points at the RSeq of the 183 that the AS sent in dialog 1.

Until the PRACK arrives, UE 2 sends the 183 again.

[internal/sip/uas.go](../../../internal/sip/uas.go)

```go
	// RFC 3262 3: the interval doubles without the T2 cap of a 2xx,
	// since a PRACK is not sent again for each retransmission. 64*T1
	// passes before the interval could reach it.
	t := c.stack.cfg.Timers
	err = c.retransmit(c.st, resp, 64*t.T1, pracked, nil, ErrNoPRACK)
	if errors.Is(err, ErrNoPRACK) {
		// RFC 3262 3: the UAS SHOULD reject the INVITE with a 5xx.
		c.mu.Lock()
		if c.final == nil {
			c.sendFailure(500, "no PRACK", ErrNoPRACK, nil)
		}
		c.mu.Unlock()
	}
```

`retransmit` sends the 183 again, doubling the interval, until `pracked` closes (the PRACK arrives). When 64×T1 has passed without a PRACK, UE 2 turns the INVITE down with 500. RFC 3262 3 recommends that the UAS reject it with a 5xx then.

A PRACK is a request within a dialog, so it follows the route set, not the way of the transaction. As the figure above shows, a PRACK from UE 1 passes the P-CSCF and the S-CSCF, and ends at the AS on the caller's side, the far end of dialog 1. The AS answers 200 at once, and sends a PRACK of its own in dialog 2. Each of the three dialogs has one pair of PRACK and 200. Once the PRACK of dialog 3 arrives, UE 2 stops sending the 183 again.

180 Ringing is a reliable provisional response too, so a PRACK comes back for the 180 as well. It is the second reliable provisional response to the same INVITE, so the RSeq of the 180 in the record is one more than that of the 183: 1960728178. Both UEs of this setup have their resources, so UE 2 sends the 180 and alerts its user as soon as the PRACK of the 183 arrives. A callee without resources yet sends no 180 until they are there (RFC 3312 6, IR.92 2.4.1).

The only provisional responses in the record are the 183 and the 180; there is no 100 Trying. A node that gets an INVITE sends 100 Trying itself only when it has sent no other response within 200 ms (RFC 3261 17.2.1), and a proxy does not pass on a 100 Trying that it gets (RFC 3261 16.7 step 5). A 100 Trying goes only between two neighbouring nodes, and whether it is sent depends on how fast a run is. The test that compares the messages with the record leaves 100 Trying out, so a fast run and a slow run pass against the same record.

## The offer goes in the INVITE, the answer in a reliable 183

The two UEs settle the media with the offer and answer of RFC 3264. UE 1 puts an offer in the INVITE, and UE 2 an answer in the 183 (RFC 3264 5.1, 6.1). Here is the offer in the INVITE that UE 1 sent. It comes from the record that the tests compare with the messages the UEs send and receive, with the lines not read here left out as `…`.

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
INVITE tel:+12025550102 SIP/2.0
…
Content-Type: application/sdp
…
c=IN IP4 172.28.0.100
…
m=audio 46382 RTP/AVP 0 101
…
a=rtpmap:0 PCMU/8000
a=rtpmap:101 telephone-event/8000
…
a=sendrecv
```

UE 2 puts its answer to this offer in the 183.

[internal/ue/testdata/messages/softphone.txt](../../../internal/ue/testdata/messages/softphone.txt)

```text
SIP/2.0 183 Session Progress
…
Content-Type: application/sdp
…
c=IN IP4 172.28.0.101
…
m=audio 42158 RTP/AVP 0 101
…
a=rtpmap:0 PCMU/8000
a=rtpmap:101 telephone-event/8000
…
a=sendrecv
```

Three lines of the two SDPs are worth reading.

- `c=` and the port of `m=`: the address and port where the side that sent the SDP receives the voice (RFC 8866 5.7, 5.14). Those of the offer are where UE 1 receives, and those of the answer where UE 2 receives. The answer does not copy the offer's values; it gives UE 2's own place (RFC 3264 5.1, 6.1). The UE gets a free port for each call, so the port changes from run to run.
- `0 101` of `m=`, and `a=rtpmap`: the end of `m=` is the list of RTP payload type numbers, and each `a=rtpmap` gives the encoding name and clock rate of one number (RFC 8866 5.14, 6.6). 0 is PCMU, and 101 is telephone-event, which carries the digits of the keys pressed (RFC 4733). TS 24.229 6.1.1 has a UE that supports in-band DTMF add a telephone-event number for each clock rate of its voice codecs. The numbers of the answer are those UE 2 chose from the offer, with the offer's numbering (RFC 3264 6.1): one voice codec, PCMU, and telephone-event with it. TS 24.229 6.1.3 has the terminating UE choose exactly one codec for each media line, and lets it add the in-band DTMF codec.
- `a=sendrecv`: the stream both sends and receives (RFC 8866 6.7.2). When the offer is `sendrecv`, the answer may be any of `sendrecv`, `sendonly`, `recvonly` and `inactive` (RFC 3264 6.1). UE 2 answers `sendrecv`.

From the answer UE 1 learns which codec to use and where to send the voice. These are the lines as the UE sent them, though. Each time an SDP passes the P-CSCF, the P-CSCF rewrites `c=` and the port of `m=` to the relay's, so the other UE gets other values. The next section shows how.

The SDP in the reliable 183 is the answer: RFC 3262 5 lets the UAS put the answer in a reliable provisional response. The answer is settled there, so this UE sends the 200 OK without SDP. Leaving the 200 OK without SDP is not something the standard asks for; it is what this UE does. The UE decides it as follows.

[internal/ue/call.go](../../../internal/ue/call.go)

```go
	// RFC 3262 5: the SDP of a reliable 183 counts; the 200 repeats it
	// only when the 183 went unreliably, or when there was none.
	body := sip.Body{}
	if !reliable {
		body = sdpBody
	}
	ack, err := ic.Accept(body, s.responseHeaders...)
```

`reliable` tells whether the INVITE supports `100rel`. If it does, the 183 has arrived as a reliable provisional response, and the body of the 200 is empty. If it does not, nothing ensures that the 183 arrived, and the 200 carries the SDP again. UE 1 uses the first answer it gets, and ignores any that comes later (RFC 3261 13.2.1).

## The P-CSCF rewrites the addresses to the relay's each time an SDP passes

The P-CSCF rewrites both the offer and the answer. Each time an SDP passes the P-CSCF, this part works.

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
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
	change := agw.TerminationRequest{Remote: sender, Latch: relatching(side, rc.agreed(side), sender)}
	if err := relay.Modify(ctx, rc.ID, side, change); err != nil {
		return netip.AddrPort{}, err
	}
	if err := description.SetAudio(shown); err != nil {
		return netip.AddrPort{}, err
	}
	m.Body = description.Bytes()
	return sender, nil
}
```

This is the second half of `relaySDP`. Its three inputs are the message `m` with the SDP, the context of that pass `rc`, and whether the message goes to the UE `toUE`. `sender` is the sender's address, which the first half of the function takes from the SDP of `m`. The P-CSCF first tells the termination that faces the sender, with `Modify`, where the sender receives. Then it rewrites the address of the SDP to that of the termination that faces where the message goes: the access side when it goes to the UE, the core side when it goes to the network (TS 24.229 6.7.2.1).

The `Modify` can also carry an order about latching. The access termination latches onto the source of the first packet that reaches it, and sends there. Once it has latched, a new address in `Remote` does not change where it sends. So only when the UE moves its media in the SDP (when `rc.agreed(side)` and `sender` differ) does `relatching` return `NAPTRelatch`, which asks the termination to latch again onto the new source. A response that tells the same address again, and the core termination, get no such order: the core termination does not latch, and sends to the address of the SDP. `TestOfferThatMovesTheUEAsksTheAccessTerminationToLatchAgain` and `TestOfferThatLeavesTheUEWhereItIsAsksForNoRelatch` in `internal/pcscf/latch_test.go` check this.

| Message | Pass of the P-CSCF | Where the relay is told to send | Address written in the SDP |
| --- | --- | --- | --- |
| Offer of the INVITE | Caller's side (context 1) | Access side: UE 1's address | Core side of context 1 |
| Offer of the INVITE | Callee's side (context 2) | Core side: the core side of context 1 | Access side of context 2 |
| Answer of the 183 | Callee's side (context 2) | Access side: UE 2's address | Core side of context 2 |
| Answer of the 183 | Caller's side (context 1) | Core side: the core side of context 2 | Access side of context 1 |

![The SDP of the 183 that reaches UE 1, rewritten twice by the P-CSCF, names the access termination of context 1](figures/05-call.answer.ue1-sdp.svg)

The address in the SDP that UE 1 gets is not UE 2's but that of the access side of context 1 in the media relay. Each UE exchanges voice with the relay only. When the `Modify` fails, the P-CSCF cannot make the SDP to pass on. [When a media renegotiation fails](design-media-rollback.md) shows what becomes of the call then.

## The 200 OK and the ACK confirm the call

When the user of UE 2 answers, UE 2 answers the INVITE with 200 OK, and UE 1 sends an ACK. The call is up.

![UE 2's 200 OK retraces the way of the INVITE to UE 1, and the ACK goes dialog by dialog without passing the I-CSCF](figures/05-call.shape-confirm.confirm-last.svg)

The figure draws the 200 OK and the ACKs only. The 183, the PRACK and the 180 go the same way. The 200 OK is a response to the INVITE, so it retraces the nodes of the INVITE and passes the I-CSCF too. The ACK for a 2xx is another request, outside the INVITE transaction, and follows the route set built from Record-Route, so it does not pass the I-CSCF. When the MMTel AS gets the 200 OK, it sends an ACK in its own dialog and the 200 OK on in the next dialog. The order of messages of different dialogs is not fixed, so the order of the rows is one example.

## CANCEL before the 200 OK, BYE after it

The request that ends a call early differs before and after the 200 OK.

| | CANCEL | BYE |
| --- | --- | --- |
| When | Before the INVITE has a final response | Once the 200 OK has confirmed the dialog |
| What it ends | The INVITE transaction under way | The dialog |
| Its way | Hop by hop over the legs of the INVITE. It passes the I-CSCF too | Along the route set. It does not pass the I-CSCF |
| Who answers | At each hop, the node that gets it answers 200 | The far end of the dialog answers 200 |
| What becomes of the INVITE | 487 Request Terminated | It has already ended with 200 OK |

A CANCEL is a transaction of its own, with the same Call-ID, From, To and CSeq number as the INVITE it cancels, and with its top Via (RFC 3261 9.1). When the user of UE 1 hangs up before the answer, UE 1 sends a CANCEL. The P-CSCF, the S-CSCF and the I-CSCF answer the CANCEL they get with 200 at once, and send a CANCEL for the INVITE transaction that they sent on (RFC 3261 16.10). A CANCEL must go to the same address, port and transport as the INVITE (RFC 3261 9.1). So a CANCEL passes the I-CSCF too.

At the MMTel AS, when the dialog of the side it got ends with a CANCEL, the AS cancels the INVITE of the side it sent as well.

[internal/b2bua/call.go](../../../internal/b2bua/call.go)

```go
	go func() {
		select {
		case <-c.in.Done():
			if !c.answered.Load() {
				out.Cancel(c.reasons(c.in.EndedBy(), ToCallee)...)
			}
		case <-out.Done():
		}
	}()
```

`c.in` is the side it got, `out` the side it sent. When the side it got has ended and the callee has not answered yet (`answered` is false), it sends a CANCEL on the side it sent. The Reason of the CANCEL is copied, as it was, from the request that ended the side it got (RFC 3326 2). A UA that gets a CANCEL ends the INVITE with 487 (RFC 3261 9.2). In this way UE 1's INVITE, both INVITEs of the ASs, and the INVITE to UE 2 each end with 487.

The other way round, when the callee's side hangs up while it rings, the UE of this implementation turns the INVITE down with 603 Decline.

To hang up after the 200 OK, a UE sends a BYE. A BYE is a request within a dialog, so it follows the route set, and the far end of the dialog answers 200 (RFC 3261 15.1.1, 15.1.2). The UE of this implementation puts `Reason: RELEASE_CAUSE;cause=1;text="User ends call"` in the BYE (TS 24.229 5.1.5).

A call that rings with nobody answering is normally ended by the caller who gives up, with a CANCEL. The proxies have a timer to end it too. A proxy starts Timer C when it sends the INVITE, extends it at each provisional response other than 100 (101 to 199), and cancels the INVITE when it runs out (RFC 3261 16.6 step 11, 16.7 step 2, 16.8). Timer C of this implementation is 3 minutes 30 seconds. A UE that keeps ringing sends a 180 every minute, so that the proxies do not end the INVITE (RFC 3261 13.3.1.1). A service that forwards a call nobody answers belongs to the MMTel AS ([iFC and the supplementary services of the MMTel AS](mmtel.md)).

## The node that decides a failure

When a call fails, which node makes the response, and on what condition, differs from case to case.

| Case | Deciding function | Condition | Response | Test that checks it |
| --- | --- | --- | --- | --- |
| Busy | `Answer` of UE 2 | UE 2 turns it down as busy | 486 Busy Here | `TestBusyCallee` |
| The caller hangs up before the answer | The handling of CANCEL at each node | The INVITE has no final response | 487 Request Terminated | `TestCallerGivesUpOnACalleeThatDoesNotAnswer` |
| A number without an ENUM record | `routeOriginating` of the S-CSCF | `ENUM` returns no SIP URI | 404 Not Found | `TestOriginatingCallToANumberWithoutENUMGets404` |
| A callee that the HSS does not know | `session` of the I-CSCF | The LIA is no success | 404 Not Found | `TestCallToAnUnknownCalleeGets404` |
| Not registered, with no services for that state | `session` of the I-CSCF | The LIA is DIAMETER_ERROR_IDENTITY_NOT_REGISTERED | 480 Temporarily Unavailable | `TestCallToAnUnregisteredCalleeGets480` |
| Not registered, with services for that state | `routeUnregistered` of the S-CSCF | No AS takes the call | 480 Temporarily Unavailable | `TestUnregisteredCalleeServices` |

A call can also fail because a Request-URI or a Contact does not read, or because the Request-URI is of a scheme that the CSCFs do not route. Those cases are in [URIs that do not read, and URIs of other schemes](#uris-that-do-not-read-and-uris-of-other-schemes).

For ENUM, the part of `routeOriginating` quoted in [The number becomes a SIP URI (ENUM)](call.md#the-number-becomes-a-sip-uri-enum) answers 404 when `ENUM` returns an error. A callee that the HSS does not know and one that is not registered are told apart by this part of the I-CSCF.

[internal/icscf/session.go](../../../internal/icscf/session.go)

```go
	lia, err := cx.ParseLocationInfoAnswer(answer)
	switch {
	case err != nil:
		st.Respond(sip.NewResponse(req, 500, sip.NewTag()))
		return
	case lia.Result == diameter.Experimental(cx.DiameterErrorIdentityNotRegistered):
		// 5.3.2.1: a known user who is not registered and has no services
		// for that state.
		log.Info("callee is not registered", "callee", callee)
		st.Respond(sip.NewResponse(req, 480, sip.NewTag()))
		return
	case !lia.Result.Success():
		// 5.3.2.1 and 5.3.2.2: the user does not exist, or the query
		// failed.
		log.Info("HSS does not know the callee", "callee", callee, "result", lia.Result.String())
		st.Respond(sip.NewResponse(req, 404, sip.NewTag()))
		return
	}
	// Step 2 of "upon successful user location query".
```

The input is the LIA of the HSS. For a registered callee, the HSS answers DIAMETER_SUCCESS with the Server-Name. For a callee that is not registered, its answer depends on whether the user has services for the unregistered state: iFCs whose session case is TERMINATING_UNREGISTERED. Without them it is DIAMETER_ERROR_IDENTITY_NOT_REGISTERED, and the I-CSCF answers 480. When the HSS does not know the user, it is DIAMETER_ERROR_USER_UNKNOWN, and the I-CSCF answers 404 (TS 24.229 5.3.2.1). When the LIA cannot be read, the I-CSCF answers 500.

For a callee with services for the unregistered state, the HSS answers DIAMETER_UNREGISTERED_SERVICE (2003) with the capabilities that the S-CSCF needs (TS 29.228 6.1.4.1). Then the I-CSCF leaves the `switch`, and picks an S-CSCF by the capabilities as for a first registration. Every test subscriber of `deploy/compose` has such a service: an iFC that calls the MMTel AS for TERMINATING_UNREGISTERED. A call to `tel:+12025550103`, which does not register, goes as follows.

![For an INVITE to an unregistered callee, the LIA gives capabilities, the S-CSCF that the I-CSCF picks takes the profile with a SAR, and it answers 480 to the INVITE that the MMTel AS sent back unchanged](figures/05-call.unregistered.refuse.svg)

The chosen S-CSCF takes the user's profile with a SAR whose Server-Assignment-Type is UNREGISTERED_USER, and with the iFC of the unregistered state sends the INVITE to the MMTel AS (TS 24.229 5.4.3.3). No call forwarding is set, so the AS sends the INVITE back as it was. There is no registration to send it to, so `routeUnregistered` of the S-CSCF answers 480.

The node that made a response is the source of the first packet that carries it. The MMTel AS needs care here. The AS copies a response it gets onto the dialog of the side it got, and sends it again. So a 480 that a capture shows leaving the AS was not always made by the AS. In the example above, the first to send the 480 is the packet from the S-CSCF to the AS. The 404 of ENUM, too, is the S-CSCF's answer to the new INVITE of the AS.

![For a number without an ENUM record, the S-CSCF answers the new INVITE of the AS with 404](figures/05-call.unknown-number.r404.svg)

## The P-CSCF frees the context when the INVITE fails or a BYE ends the dialog

The context that the P-CSCF had the relay make has to be freed however the call ends. The P-CSCF does this in two places.

The first is when the INVITE does not succeed.

[internal/pcscf/setup.go](../../../internal/pcscf/setup.go)

```go
func (s *setup) forward(st *sip.ServerTransaction, out *sip.Message, targets []sip.Destination, stack *ims.StackRef) {
	final, err := s.p.proxyInvite(st, out, targets, stack, s)
	s.settle()
	if final != nil {
		s.p.ueResponse(s.leg, s.invite, final)
	}
	ims.Finish(st, final, err)
	// Freeing may wait for the relay and the PCRF, so the response goes
	// on first.
	if err != nil || s.givenUp || (final != nil && final.StatusCode >= 300) {
		s.end()
	}
}
```

`proxyInvite` sends the INVITE on and waits for the final response `final`. After `ims.Finish` has given the final response back to the sender, `end` frees the context and the policy session of this pass when the final response is 300 or more, when the INVITE could not be sent, or when the P-CSCF gave the INVITE up itself. A 486, 480, 404 or 487 is freed here. The response goes first, because freeing may wait for the answers of the relay and the PCRF.

The second is when a BYE ends the dialog. The P-CSCF reads the response to the BYE to decide whether the dialog has really ended.

[internal/pcscf/session.go](../../../internal/pcscf/session.go)

```go
func byeEndsDialog(final *sip.Message, err error) bool {
	if err != nil || final == nil {
		return true
	}
	code := final.StatusCode
	return code < 300 || code == 481 || code == 408
}
```

By RFC 3261 15.1.1, a UAC that sent a BYE considers the dialog ended not only on a 2xx, but also on a 481 or a 408, and when no response comes. Then no other BYE will come, so the P-CSCF frees the context. On any other response, such as the 500 to a BYE out of order (RFC 3261 12.2.2), the dialog stays. The voice of the call goes on, so the P-CSCF keeps the context and waits for the right BYE that will come later. A BYE can be refused, so the P-CSCF waits for the response before it deletes.

![Answered 200 by the far end of each dialog, the BYE reaches UE 2; each time a 200 passes the P-CSCF, the P-CSCF deletes from the relay the context of that pass](figures/05-call.shape-bye.bye-last.svg)

The MMTel AS ends its two dialogs too. It answers UE 1's BYE with 200, and sends a BYE of its own in dialog 2. The AS on the callee's side does the same in dialog 3. So the BYE reaches UE 2 dialog by dialog, and the last 200 comes from UE 2. The dialogs differ, so the 200 to UE 1 and the BYE to UE 2 may come in either order. The S-CSCF and the I-CSCF have nothing to free for the call. The S-CSCF's record of the original dialog goes when it expires.

## Conditions and outcomes

The cases of a failure response are in the tables of [The node that decides a failure](#the-node-that-decides-a-failure) and [URIs that do not read, and URIs of other schemes](#uris-that-do-not-read-and-uris-of-other-schemes). This table gathers the other conditions.

| Condition | Deciding function | Change of state | Outcome | Basis |
| --- | --- | --- | --- | --- |
| A response to the INVITE (183, 180, 200 OK) | The transactions of the SIP stack | Each hop takes off one Via | Retraces the nodes of the INVITE. Passes the I-CSCF too | RFC 3261 17 |
| A request within a dialog (PRACK, ACK for a 2xx, BYE) | `NewUACDialog` | The UAC stores the Record-Route of the response, reversed, as its route set | Passes only the P-CSCF and the S-CSCF, which added Record-Route, and ends at the far end of the dialog | RFC 3261 12.1.2, 12.2.1.1 |
| A reliable provisional response or the 2xx comes on an early dialog | `receiveProvisional` and `confirmByUAC` of the SIP stack | The UAC replaces the other end's Contact (the `RemoteTarget` of the dialog) with the URI of the response's Contact, if it has one | The PRACK for that response, and the requests after it, carry the new URI as their Request-URI ([The target of an early dialog](#the-target-of-an-early-dialog)) | RFC 6141 4.7, 4.9, RFC 3262 4, RFC 3261 12.2.1.1, 13.2.2.4 |
| The S-CSCF sends an INVITE to an AS | `invoke` of the S-CSCF | Stores an `OriginalDialog` (gone after 4 minutes) | Puts the AS and its own URI with the `odi` in the Route; adds Record-Route and P-Served-User | TS 24.229 5.4.3.2 step 5, 5.4.3.4 |
| The INVITE has `100rel` in Supported | `progress` of the SIP stack | Sends the 183 again until the PRACK arrives | The 183 has `Require: 100rel` and an RSeq; UE 1 sends a PRACK with a RAck | RFC 3262 3, 4 |
| No PRACK for 64×T1 | `progress` of the SIP stack | Stops sending the 183 again | Turns the INVITE down with 500 | RFC 3262 3 |
| The answer went in a reliable 183 | `Answer` of UE 2 | The answer is settled in the 183 | The 200 OK carries no SDP | RFC 3262 5 |
| The INVITE does not support `100rel` | `Answer` of UE 2 | Nothing ensures that the 183 arrived | The 200 OK carries the SDP again | RFC 3262 5, RFC 3261 13.2.1 |
| An SDP passes the P-CSCF | `relaySDP` of the P-CSCF | `Modify` changes where the termination that faces the sender sends | The address of the SDP becomes the access side toward the UE, the core side toward the network | TS 24.229 6.7.2.1 |
| The UE moved its media in the SDP | `relatching` of the P-CSCF | Tells the access side `NAPTRelatch` | Latches again onto the new source | What this implementation does |
| The caller hangs up before the 200 OK | The handling of CANCEL at each node, `Attempt` of the AS | Cancels the INVITE transaction under way | 200 at each hop; every INVITE ends with 487 | RFC 3261 9.1, 9.2, 16.10, RFC 3326 2 |
| The callee's side hangs up while it rings | UE 2 | — | 603 Decline | What this implementation does |
| A UE hangs up after the 200 OK | The UE | Ends the dialog | A BYE with a Reason; the far end of the dialog answers 200 | RFC 3261 15.1.1, 15.1.2, TS 24.229 5.1.5 |
| It keeps ringing with nobody answering | Timer C of the proxies | Each provisional response other than 100 (101 to 199) extends Timer C | When it runs out, the proxy cancels the INVITE; the UE sends a 180 every minute | RFC 3261 16.6 step 11, 16.7 step 2, 16.8, 13.3.1.1 |
| The final response of the INVITE is 300 or more, it could not be sent, or the P-CSCF gave it up | `setup.forward` of the P-CSCF | Frees the context and the policy session | Gives the final response back first, then frees | What this implementation does |
| The response to a BYE is a 2xx, a 481 or a 408, or none comes | `byeEndsDialog` of the P-CSCF | Frees the context | The dialog ends | RFC 3261 15.1.1 |
| Any other response to a BYE (a 500 and so on) | `byeEndsDialog` of the P-CSCF | Keeps the context | The dialog stays, and waits for the right BYE | RFC 3261 12.2.2 |

### The target of an early dialog

When a reliable provisional response or the 2xx comes on an early dialog, the UAC replaces the other end's Contact (the `RemoteTarget` of the dialog) with the URI of the response's Contact, if it has one. An unreliable provisional response replaces nothing. RFC 6141 4.7 gives this rule for the responses to a target refresh request, and 4.9 applies it to the early dialogs of an initial INVITE; of the provisional responses, 4.9 names only the unreliable ones in so many words.

The PRACK for that response, and the requests after it, carry the new URI as their Request-URI. No clause says this in these words. It follows from two: the PRACK is a request within the dialog of the response (RFC 3262 4), and a request within a dialog carries the remote target as its Request-URI (RFC 3261 12.2.1.1). A 2xx without a Contact confirms the dialog with the Contact of the early dialog, and the ACK goes there.

## What the standards leave open, and what this implementation chose

Where the standards leave a choice to the operator or the implementation, here is what this implementation chose.

| Matter | Standard | This implementation |
| --- | --- | --- |
| Record-Route of an INVITE to an AS | TS 24.229 leaves it to the operator whether a request to an AS in the trust domain is record-routed | The S-CSCF always adds it. So the requests of dialogs 1, 2 and 3 all pass the S-CSCF |
| sescase and regstate of P-Served-User | TS 24.229 5.4.3.2 step 5 b and 5.4.3.3 step 4 c leave them to operator policy | The S-CSCF always adds them |
| The 200 OK after a reliable 183 | RFC 3262 5 lets the answer go in a reliable provisional response | The UE sends the 200 OK without SDP |
| When no PRACK comes | RFC 3262 3 recommends that the UAS reject the INVITE with a 5xx | The UE rejects it with 500 |
| A UE that keeps ringing | RFC 3261 13.3.1.1 has a UAS that takes long to answer send a provisional response every minute, so that the proxies do not end the INVITE | The UE sends a 180 every minute |
| Timer C of a proxy | RFC 3261 16.6 step 11 has Timer C larger than 3 minutes | 3 minutes 30 seconds |
| The response to a request whose Request-URI does not read | RFC 3261 16.3 item 1 has a proxy turn such a request away with an error, and names no response code | The CSCF that routes by that Request-URI answers 400 Bad Request ([The response to a request whose Request-URI does not read](#the-response-to-a-request-whose-request-uri-does-not-read)) |
| When the S-CSCF checks the scheme of the Request-URI | RFC 3261 16.3 has a proxy check the scheme (item 2) before it forwards a request. TS 24.229 5.4.3.2 has the S-CSCF deal with the outgoing Request-URI in step 10 only when no AS takes the request (step 5 and NOTE 11), and names no check of the scheme | The originating S-CSCF checks the scheme after the iFCs, in `forward`, so that an AS can take a request to a scheme that the S-CSCF does not route. An AS that sends the request back unchanged gets the 416 and passes it back to the caller |
| A 2xx whose Contact does not read as a SIP URI | RFC 3261 12.1.2, and RFC 6141 4.7 and 4.9, make the URI of the Contact of the 2xx the remote target; the RFC names nothing for a Contact that the UAC cannot read | The UAC sends the ACK and then at once the BYE, and ends the call with `sip.ErrUnreadableTarget` ([A 2xx whose Contact does not read as a SIP URI](#a-2xx-whose-contact-does-not-read-as-a-sip-uri)) |
| A tel URI in a Contact | RFC 3261 8.1.1.8, 12.1.1 and 12.1.2 have the sender put a SIP or SIPS URI in its Contact, and give the receiver no check of the scheme | The UA takes the tel URI as the remote target ([A tel URI in a Contact](#a-tel-uri-in-a-contact)) |

Choices of this implementation too are that the P-CSCF keeps its records of the dialogs in the store, that the `OriginalDialog` of the S-CSCF goes after 4 minutes, and that hanging up on the callee's side while it rings gives 603 Decline. The figures are diagrams of how this setup behaves, drawn from the guide, and the order of their rows is one example.

## URIs that do not read, and URIs of other schemes

This section covers four cases: a Request-URI that does not read (400), a Request-URI of a scheme that the CSCFs do not route (416), a 2xx whose Contact does not read as a SIP URI, and a tel URI in a Contact. The ordinary call and the failures of [The node that decides a failure](#the-node-that-decides-a-failure) do not depend on them, and a first reading can skip this section.

| Case | Deciding function | Condition | Response | Test that checks it |
| --- | --- | --- | --- | --- |
| A Request-URI that does not read as a SIP URI | `session` of the I-CSCF, `terminating` and `forward` of the S-CSCF, `initial` and `subsequent` of the P-CSCF | The Request-URI is one that `sip.MalformedRequestURI` reports (a SIP URI that does not read, or text with no scheme), or the top Route or the Request-URI that the sender of the request wrote does not read, and `sip.NextHop` returns `sip.ErrMalformedNextHop` | 400 Bad Request | `TestARequestURIWithAHostInBracketsThatIsNoIPv6AddressGets400`, `TestARequestWhoseNextHopDoesNotReadGets400`, `TestARequestURIWithNoSchemeGets400` |
| A Request-URI of a scheme that the CSCFs do not route | `session` of the I-CSCF, `terminating` and `forward` of the S-CSCF, `initial` and `subsequent` of the P-CSCF | The Request-URI is one that `ims.UnsupportedScheme` reports: it reads as a URI, but is neither a SIP, a SIPS nor a tel URI. `forward`, `subsequent`, and `initial` for a request from the UE, give this response only when no Route is left, so that they route by the Request-URI | 416 Unsupported URI Scheme | `TestARequestURIOfAnotherSchemeGets416`, `TestACallToAnotherSchemeThroughTheAS`, `TestARequestURIOfAnotherSchemeGets416AtThePCSCF` |
| A 2xx whose Contact does not read as a SIP URI | `receive2xx` and `abandonUnreadable` of the UAC in the SIP stack; `Answer` of the B2BUA | The 2xx gives the dialog a remote target that `sip.MalformedSIPURI` reports | The caller's UA sends the ACK and a BYE, and its call ends with `sip.ErrUnreadableTarget`. A B2BUA, such as the MMTel AS, answers its caller 500 Server Internal Error in the place of the 2xx | `TestA2xxWhoseContactDoesNotReadIsAcknowledgedAndThenEndedWithABYE`, `TestA2xxWhoseContactDoesNotReadThroughTheWholeIMS`, `TestA2xxWhoseContactDoesNotReadReleasesTheCall` |

The 416 for a Request-URI of another scheme passes the AS in the same way as the 480 and the 404 of [The node that decides a failure](#the-node-that-decides-a-failure). This S-CSCF checks the scheme after the iFCs, so UE 1's INVITE to `mailto:` reaches the MMTel AS. That order is this implementation's choice, and the table in [What the standards leave open, and what this implementation chose](#what-the-standards-leave-open-and-what-this-implementation-chose) gives the reason. That 416 is the S-CSCF's answer to the new INVITE of the AS, and the response that RFC 3261 16.3 item 2 says a proxy `SHOULD` give for a scheme it does not understand. The CSCFs route SIP, SIPS and tel URIs only; a public user identity is a SIP or a tel URI (TS 23.003 13.4).

### The response to a request whose Request-URI does not read

RFC 3261 16.3 item 1 has a proxy turn away with an error a request that is malformed in a part it forwards the request by, and names no response code. Text with no scheme is no Request-URI (25.1).

In this implementation, the CSCF that routes by that Request-URI answers 400 Bad Request (RFC 3261 21.4.1). A Request-URI that reads but names no user still gets 404 Not Found (21.4.5). One of a scheme that the CSCFs do not route gets the 416 that 16.3 item 2 says a proxy `SHOULD` give.

### A 2xx whose Contact does not read as a SIP URI

RFC 3261 12.1.2 has the UAC take the URI of the Contact of the 2xx as the remote target; for a 2xx that confirms an early dialog, RFC 6141 4.7 and 4.9 have that Contact refresh the target. RFC 3261 12.2.1.1 puts the remote target in the Request-URI of every request within the dialog. With a route set whose first URI has `lr`, such a request goes to that first Route (8.1.2), so the UA does not read the Request-URI to send it. 13.2.2.4 has the UAC send an ACK for each 2xx, and, when it does not want to go on with the dialog, a BYE after the ACK. The RFC names nothing for a Contact that the UAC cannot read.

In this implementation, the UAC sends the ACK and then at once the BYE, both with the URI as the Contact wrote it, and ends the call with `sip.ErrUnreadableTarget`. A retransmission of the 2xx gets the ACK again, and no second BYE.

With an empty route set the only destination is that URI, so neither goes out, and the call ends all the same; the callee, which gets no ACK, sends its 2xx again and ends the session with a BYE after 64×T1 (13.3.1.4).

With a route set whose first URI has `lr` the two pass the proxies by their Route values, up to the last proxy, which has no Route left and cannot route by that Request-URI (16.3 item 1). In this setup the last proxy is the callee's P-CSCF: the URI is the contact of no UE that it serves, so it discards both without a response, as it does any request that maps to no IP association. A proxy that routes by the Request-URI answers such a request 400 instead, as [The response to a request whose Request-URI does not read](#the-response-to-a-request-whose-request-uri-does-not-read) says. Either way the callee gets no ACK, and the 481 of the caller answers its BYE.

A 2xx to a re-INVITE or an UPDATE of the UA in a confirmed dialog does the same. 12.2.1.2 replaces the remote target with the URI of the Contact of that 2xx "if present", and this implementation reads a Contact whose SIP URI does not read as present: the UA takes the URI and ends the dialog. A Contact that is no name-addr at all holds no URI, and the target stays as it was.

A 2xx that confirms an early dialog is read the same way: without a Contact, or with one that holds no URI, the dialog keeps the target of the early dialog and the call goes on; a 2xx like that which finds no early dialog creates none.

A reliable provisional response whose Contact does not read gives the early dialog that URI too (RFC 6141 4.7 and 4.9). With a route set whose first URI has `lr`, its PRACK goes to the first Route with that URI as its Request-URI. With an empty route set the PRACK cannot go out: the UA logs that it failed and sends nothing. The callee, which gets no PRACK, sends the response again, and after 64×T1 without a PRACK it should reject the INVITE with a 5xx (RFC 3262 3). The UA ends nothing then: the 2xx that confirms the dialog sets the target again, and the call ends only when that leaves a target that does not read.

### A tel URI in a Contact

RFC 3261 8.1.1.8, 12.1.1 and 12.1.2 have the sender of a request or a response that creates a dialog put a SIP or SIPS URI in its Contact. The receiver is given no check of the scheme: it takes the URI of the Contact as the remote target.

In this implementation, the UA takes the tel URI as the remote target, at the UAS from the INVITE and at the UAC from the 2xx. With a route set, the later requests within the dialog go to the first Route with the tel URI as their Request-URI, and the proxy that has no Route left decides what becomes of them. The S-CSCF, for one, answers 404 Not Found to a request within a dialog whose Request-URI is a tel URI. Without a route set the tel URI names no host to send to, so the ACK of a 2xx and the later requests do not go out, and a BYE ends the call locally only.

## What the tests check

This account was checked against the following code and tests. Each test passes as a Go test of this repository. The figures are diagrams of how this setup behaves, drawn from the guide. They are not captures.

### The ordinary call and its common failures

- `TestUACDialogFromAProvisionalResponse` in `internal/sip/dialog_test.go`. It checks that a 183 with a tag in To makes the early dialog of the UAC, whose ID is the Call-ID and the tags of both ends, and whose route set is the Record-Route of the response reversed.
- `TestUASRetransmitsAReliableProvisionalUntilThePRACK` in `internal/sip/prack_test.go`. It checks that a 183 to an INVITE that supports `100rel` has `Require: 100rel` and an RSeq, that the same 183 is sent again after T1 and then 2×T1 until the PRACK comes, and that a PRACK for another RSeq gets 481. In the same file, `TestUASRejectsTheINVITEWithoutAPRACK` checks that the INVITE ends with 500 when no PRACK comes for 64×T1.
- `TestAnswerInTheReliable183` in `internal/ue/call_test.go`. It checks that the caller can send voice when the callee sends the answer in a reliable 183 and answers with a 200 without SDP.
- `TestOriginatingCallGoesThroughTheRelay` in `internal/pcscf/session_test.go`. It checks that the P-CSCF points the offer to the network at the core side and the answer to the UE at the access side, and that the context in the relay is gone once a 486 ends the INVITE. In the same file, `TestBYEThatIsRejectedKeepsTheMedia` checks that the context stays after a BYE turned down with 500, and `TestBYEAnswered481EndsTheMedia` that it is gone after a BYE answered 481.
- `TestOfferThatMovesTheUEAsksTheAccessTerminationToLatchAgain` and `TestOfferThatLeavesTheUEWhereItIsAsksForNoRelatch` in `internal/pcscf/latch_test.go`. They check that only an offer that moves the media of the UE asks the access termination to latch again.
- `TestCallThroughTheAS` in `internal/mmtel/relay_test.go`. It checks that the INVITE the MMTel AS sends back has a Call-ID of its own and a Route to the S-CSCF with the `odi`, and that the caller gets 183, 180 and 200. In the same file, `TestCancelThroughTheAS` checks that when the caller cancels, the caller gets 487, and the callee's INVITE ends too, with a CANCEL that has the caller's Reason.
- `TestBusyCallee`, `TestCallToAnUnregisteredCallee` and `TestCallerGivesUpOnACalleeThatDoesNotAnswer` in `internal/ue/call_test.go`. They run the whole IMS in one process, and check that the call ends with 486, with 480, and with 487 after the CANCEL. The network of these tests has no MMTel AS, and its unregistered callee has no services for that state, so the I-CSCF is the one that answers 480.
- `TestCallToAnUnregisteredCalleeGets480` and `TestCallToAnUnknownCalleeGets404` in `internal/icscf/icscf_test.go`. They check 480 when the LIA says not registered, and 404 when the user does not exist.
- `TestUnregisteredCalleeServices` in `internal/scscf/unregistered_test.go`. It checks that the S-CSCF answers 480 when the AS of a TERMINATING_UNREGISTERED iFC sends the INVITE back unchanged. `TestOriginatingCallToANumberWithoutENUMGets404` in `internal/scscf/session_test.go` checks that a number without an ENUM record gets 404.

### The target and the route set of an early dialog

- `TestAReliableProvisionalResponseRefreshesTheTargetOfTheEarlyDialog` in `internal/sip/earlytarget_test.go`. After a reliable 180 with a Record-Route has created the early dialog, it checks that the PRACK for a reliable 183 goes to the first Route with the URI of the 183's Contact as its Request-URI, with the URI of the 180's Contact when the 183 has none, and with the URI as written when it does not read, and that a 200 whose Contact reads then keeps the call. In the same file, `TestAnUnreliableProvisionalResponseLeavesTheTargetOfTheEarlyDialog` checks that a second unreliable 180 with another Contact leaves the target, and `TestA2xxWithoutAContactKeepsTheTargetOfTheEarlyDialog` that a 200 without a Contact, or with one that is no name-addr, confirms the early dialog of a 180: the ACK and the BYE go to the 180's Contact. `TestARepeatedOrOutOfOrderReliableProvisionalResponseRefreshesNothing` checks that a retransmitted reliable 180 and a 183 out of order get no PRACK and leave the target, `TestAReliableProvisionalResponseRefreshesOnlyItsOwnEarlyDialog` that of the two early dialogs of a forked INVITE only the one of the 183 changes its target, and `TestAPRACKToATargetThatDoesNotReadWithoutARouteSetDoesNotGoOut` that without a route set the PRACK for a 183 whose Contact does not read does not go out, and that the call goes on to the ACK of a 200 whose Contact reads.
- `TestA2xxRecomputesTheRouteSetAndTheTarget` and `TestA2xxWhoseRecordRouteDoesNotReadLeavesTheEarlyDialog` in `internal/sip/dialog_test.go`. They check that the 2xx that confirms an early dialog gives it the Record-Route of the 2xx, reversed, as its route set, which the next request carries as its Route, and the URI of its Contact as the target, and that a 2xx whose Record-Route does not parse leaves the early dialog as it was. `TestA2xxWhoseRecordRouteDoesNotReadEndsTheCall` in `internal/sip/earlytarget_test.go` checks that such a 2xx gets no ACK and ends the call.

### URIs that do not read, and other schemes

- `TestARequestURIWithAHostInBracketsThatIsNoIPv6AddressGets400` in `internal/ue/brackets_test.go`. It runs the whole IMS in one process, and checks that an INVITE or a MESSAGE whose Request-URI has a host in brackets that is no IPv6 address gets 400 wherever it is turned away, at the caller's S-CSCF, the I-CSCF or the callee's S-CSCF, and does not reach the callee, and that a Request-URI that names no user gets 404. `TestARequestWhoseNextHopDoesNotReadGets400` in `internal/pcscf/brackets_test.go` checks the same 400 at the P-CSCF, for a request from the UE, a request within a dialog and a request to the UE.
- `TestARequestURIOfAnotherSchemeGets416` and `TestARequestURIWithNoSchemeGets400` in `internal/ue/requesturischeme_test.go`. They run the whole IMS in one process, and check at the caller's S-CSCF, the I-CSCF and the callee's S-CSCF that an INVITE or a MESSAGE whose Request-URI is `mailto:`, `im:`, `pres:` or `http:` gets 416, and one whose Request-URI is text with no scheme gets 400. None of them reaches the callee. They check that a BYE within a dialog sent to the S-CSCF gets the same responses. `TestACallToAnotherSchemeThroughTheAS` in `internal/mmtel/requesturischeme_network_test.go` checks with the iFCs of `deploy/compose/hss.yaml` that UE 1's INVITE to `mailto:` reaches the MMTel AS, and that the 416 comes back to UE 1.
- `TestA2xxWhoseContactDoesNotReadIsAcknowledgedAndThenEndedWithABYE` in `internal/sip/contact2xx_test.go`. With a route set, it checks that the ACK and then the BYE for a 2xx whose Contact does not read go to the first Route with that Contact's URI as their Request-URI, that the call ends with `sip.ErrUnreadableTarget`, and that a retransmitted 2xx gets the ACK again and no second BYE. In the same file, `TestA2xxWhoseContactDoesNotReadWithoutARouteSetSendsNothing` checks that without a route set nothing goes out and the call ends all the same, `TestA2xxToATargetRefreshWhoseContactDoesNotReadEndsTheCall` the same as the first for the 2xx to a re-INVITE and to an UPDATE, `TestA2xxWhoseContactReadsKeepsTheCall` and `TestA2xxWithoutAContactCreatesNoDialog` that a Contact that reads keeps the call and that a 2xx without a Contact and without an early dialog gets no ACK, and `TestThe2xxSetsTheTargetOfTheEarlyDialog` that the Contact of the 2xx, not that of a 180 before it, decides.
- `TestA2xxWithATelContact` and `TestAnInviteWithATelContact` in `internal/sip/telcontact_test.go`. They check at the UAC and at the UAS that a tel URI in the Contact becomes the remote target: with a route set the later requests, the ACK of the UAC and the BYE of either, go to the first Route with the tel URI as their Request-URI, and without one nothing goes out and the BYE ends the call locally. `TestARequestURIWithNoSchemeGets400` in `internal/ue/requesturischeme_test.go` checks that the S-CSCF answers 404 to a BYE within a dialog whose Request-URI is a tel URI and which has no Route.
- `TestA2xxWhoseContactDoesNotReadThroughTheWholeIMS` in `internal/ue/contact2xx_test.go`. It runs the whole IMS in one process. The caller's call fails with `sip.ErrUnreadableTarget`. Neither its ACK nor its BYE reaches the callee. The callee ends its call after 64×T1 with a BYE, which the caller answers 481, and by then the caller's BYE still has no response. `TestA2xxWhoseContactDoesNotReadReleasesTheCall` in `internal/b2bua/contact_test.go` checks that the caller of a B2BUA gets 500 for such a 2xx, and that the callee's call ends.

## Seeing it in the guides and slides

To see the same call in a real capture, the guide's [Make a call](../../guide/en/call.md#make-a-call) shows how to try busy, unregistered and unknown numbers. The headers to look at in each step are in [8. UE 2 answers the offer: a reliable 183](../../guide/en/call.md#8-ue-2-answers-the-offer-a-reliable-183) to [13. UE 1 hangs up: BYE](../../guide/en/call.md#13-ue-1-hangs-up-bye). A CANCEL before the answer shows when you hang up while it rings, with the steps of [Drive a UE over HTTP](../../guide/en/call.md#drive-a-ue-over-http). In the slides, the scenes of the [call deck](../../../slides/decks/en/05-call.md) from "The shape of the 183 and the PRACKs" to "Watching it fail: an unknown number" show the figures of this chapter in steps.

The next chapter looks at the supplementary services that the MMTel AS, the B2BUA of this chapter, runs for each user of a call, and at the conditions that decide their results. [iFC and the supplementary services of the MMTel AS](mmtel.md)
