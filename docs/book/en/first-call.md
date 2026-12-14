# One call

From a registered phone, you call someone's number. You hear ringing, you can talk once they answer, and the call ends when either of you hangs up. This chapter follows that one call on the side of the signalling and on the side of the voice. How the [first chapter](phone-call.md)'s "the signalling decides the path of the voice" happens in real messages is the centre of this chapter.

In this chapter, UE 1 (+1 202 555 0101) calls UE 2 (+1 202 555 0102) by number. Both are users of the same network and are already registered in IMS.

## Signalling is made of requests and responses

SIP, the signalling of IMS, is made of requests and responses. The party that receives a request returns progress in provisional responses, 1xx, and the outcome in a final response, 2xx or above. The main ones of a call are these:

| Message | Kind | Meaning |
| --- | --- | --- |
| INVITE | Request | I want to talk to the user of this number. It carries a proposal of how to receive the voice (the offer) |
| 100 Trying | Provisional response | The next piece of equipment has the INVITE; no need to resend it |
| 180 Ringing | Provisional response | The callee's phone is ringing |
| 200 OK | Final response | The callee answered. It carries the reply on how to receive the voice (the answer) |
| ACK | Request | The 200 OK arrived |
| BYE | Request | End the call. The other party answers with a 200 OK |

One request and the responses to it make a transaction (RFC 3261 17). The relation of one call between two phones, from INVITE to BYE, is called a dialog (RFC 3261 12). ACK and BYE are requests within the dialog that the INVITE made.

## From ringing to talking

![A sequence diagram with three vertical lines, UE 1, IMS and UE 2. UE 1 sends an INVITE with the offer, IMS returns 100 Trying and delivers the INVITE to UE 2. UE 2's 180 Ringing comes back to UE 1, and when UE 2 answers a 200 OK with the answer comes back. When UE 1 sends the ACK, the voice flows both ways between the two phones. A BYE from UE 1 and UE 2's 200 OK end it. The voice lines do not go through the line of IMS](illustrations/call-sequence.svg)

1. **INVITE.** UE 1 sends an INVITE addressed to the callee's number. In it are the IP address and port at which UE 1 receives voice, and the codecs it can use, written in a format called SDP in the body of the INVITE. This is the offer (RFC 3264 5).
2. **100 Trying.** Equipment that receives the INVITE returns 100 Trying at once, so that UE 1 does not resend the INVITE even if finding the callee takes time.
3. **Finding the callee.** IMS carries the INVITE to UE 2. The next section looks at the way it goes.
4. **180 Ringing.** When UE 2 starts ringing, a 180 Ringing comes back to UE 1, and the user of UE 1 hears ringing.
5. **200 OK.** When the user of UE 2 answers, UE 2 returns a 200 OK. In it are the address and port at which UE 2 receives voice, and the codec it chose from the offer. This is the answer (RFC 3264 6).
6. **ACK.** UE 1 sends an ACK to say the 200 OK arrived.
7. **Voice.** Each phone starts sending RTP, in the chosen codec, to the address and port that the other wrote in its SDP.

What decided where the voice goes was the offer and answer of steps 1 and 5. The `c=` line of SDP gives the address that receives (RFC 8866 5.7), the `m=` line the port and codecs (RFC 8866 5.14). "The signalling decides the path of the voice" means these two values.

## The way the INVITE goes

The INVITE does not go straight to the other phone: UE 1 knows only the callee's number. Inside IMS, the two routes that registration prepared are used.

- **The caller's side.** UE 1 sends the INVITE along the Service-Route it received at registration, from the P-CSCF to its own S-CSCF. If the caller has services to add, the S-CSCF passes the INVITE through the application server that provides them.
- **The entry of the callee's network.** From the callee's number, the S-CSCF finds the network the callee is registered with. The I-CSCF, the entry of the callee's network, asks the HSS which S-CSCF serves the callee, and sends the INVITE there.
- **The callee's side.** The callee's S-CSCF addresses the INVITE to the Contact stored at the callee's registration and, along the Path, delivers it to UE 2 through the P-CSCF that the callee registered through.

The responses retrace the way the INVITE came, back to UE 1. In this configuration, the INVITE passes these nodes:

![The INVITE goes from UE 1 through the P-CSCF to the S-CSCF, visits the MMTel AS, asks the I-CSCF for the callee's S-CSCF, visits the MMTel AS again, and reaches UE 2 through the P-CSCF](figures/05-call.overview.path.svg)

In this configuration both users are in the same network, so one S-CSCF takes both the caller's and the callee's side, and the call passes the MMTel AS, which provides supplementary services, twice. Which header each node uses to decide its part is in [From a number to the other phone](call.md).

## Voice does not go through the CSCFs

The INVITE went from CSCF to application server and on, but the voice does not take that way. RTP is sent to the addresses written in the SDP.

![RTP goes from UE 1 to the media relay node, through two contexts inside the relay node, to UE 2; it does not go through any CSCF](figures/05-call.media.deliver.svg)

In this configuration, the P-CSCF rewrites the address in the SDP of the INVITE and the 200 OK to that of a media relay node it controls. RTP therefore flows between the UEs and the media relay node, and through no CSCF. Each time an INVITE with an offer passes a P-CSCF, the P-CSCF makes one relay context in the relay node: a setting that joins a way in and out towards the phone with one towards the network. The INVITE passes a P-CSCF once on the caller's side and once on the callee's side, so the RTP in the figure goes through two contexts. In a network without a relay node, RTP flows directly between the two phones. Either way, the SDP decides the path of the voice and the CSCFs handle only signalling.

In a VoLTE network there is one more preparation. The P-CSCF reads the flow of voice from the SDP and makes the packet core set up a dedicated bearer for it ([The path from a phone to the other end](network-layers.md)). In a call between two VoLTE phones, the callee is not rung until these paths are in place on both sides, so that the voice does not break up after the ringing. 2.4.1 of GSMA IR.92 (v24.0) covers the SIP procedure for that, preconditions.

## Ending the call

When either user hangs up, that phone sends a BYE. The BYE is a request within the dialog that the INVITE made, so it does not retrace the way of the INVITE. The P-CSCFs and the S-CSCF wrote themselves into the INVITE in a header called Record-Route, so that later requests pass them too. The BYE passes these P-CSCFs and the S-CSCF, and the MMTel AS, which relays the call as two dialogs, one on the caller's side and one on the callee's, and reaches the other party, which answers with a 200 OK (RFC 3261 15). The I-CSCF does not write itself into Record-Route, so the BYE does not pass it ([Transactions, dialogs and media negotiation in a call](call-signaling.md)). Both phones stop their RTP, and the P-CSCF releases the relay contexts it made in the media relay node and, for VoLTE, the dedicated bearer for the voice. The registration stays after the call ends.

## When the callee is not registered

If the callee is not registered, IMS has nowhere to deliver to the callee's phone. This implementation's I-CSCF asks the HSS who serves the callee and, when the HSS answers "not registered", answers with 480 Temporarily Unavailable.

The appendix [Go for reading the code](go-reading.md) explains how to read the code, and the story can be followed with the code skipped.

[internal/icscf/session.go](../../../internal/icscf/session.go)

```go
	case lia.Result == diameter.Experimental(cx.DiameterErrorIdentityNotRegistered):
		// 5.3.2.1: a known user who is not registered and has no services
		// for that state.
		log.Info("callee is not registered", "callee", callee)
		st.Respond(sip.NewResponse(req, 480, sip.NewTag()))
		return
```

`lia` is the HSS's answer to the question (LIR) with which the I-CSCF asked who serves the callee. When the result is "this identity is not registered", the I-CSCF sends the INVITE nowhere and returns 480: the subscriber exists, but cannot be reached now. A call after the callee's registration has expired gets the same 480 from the callee's S-CSCF. In both cases the exchange of signalling alone settles the outcome, and no path for the voice is made. `TestCallToAnUnregisteredCalleeGets480` in `internal/icscf/icscf_test.go` and `TestTerminatingCallAfterTheExpiryDoesNotGoToTheContact` in `internal/scscf/session_test.go` check these two cases.

## Registration and a call are different procedures

Finally, how registration and a call relate:

| | Registration | Call |
| --- | --- | --- |
| The request that starts it | REGISTER | INVITE |
| What it makes | The binding of user, phone and routes; lasts until its expiry | A dialog between two phones; lasts until BYE |
| Voice | Does not flow | Flows along the path the offer and answer settled |
| What it uses | The long-term key, the subscription in the HSS | The Contact, Path and Service-Route that registration prepared |

Registration is the preparation that lets the network find the callee when a call comes, and lays out the way for making calls. A call is the procedure in which, on that preparation, the signalling decides the path of the voice and the voice flows along it. `TestCallThroughTheWholeIMS` in `internal/ue/call_test.go` runs the whole of IMS in one process, registers two UEs, has one call the other, the other answer, and checks that the RTP packets the caller sent reach the callee. The network of this test has no supplementary services and no media relay node, and RTP flows directly between the two UEs.

This is the end of the introduction. From here, the part "Following the flows in this implementation" follows the same registration and call through the nodes, headers and captures of this configuration, starting with [What IMS does](overview.md). Readers who want first to know what changes when a condition changes can start with the intermediate [Which request follows Path and which follows Service-Route](registration-routes.md).
