# IMS-ALG offer and answer

[日本語](README.ja.md)

This package holds what an IMS-ALG decides when a request within a dialog puts an offer through its media relay (TS 24.229 6.7.1, 6.7.2). `Answer` says how far the answer to the offer of the request has come: not yet, only shown by a provisional response that is not reliable, or carried by a 2xx or a reliable provisional response (RFC 3261 13.2.1). For a re-INVITE without an offer it says how far the offer of a response has come: an offer in a reliable provisional response is not done until the PRACK of that response brings the answer (RFC 3262 5). `Rollback` says which terminations of the relay go back when the request then gets no 2xx (RFC 3261 14.1), and whether the last offer and answer go back to those before the request. An answer in a reliable provisional response goes back too, with preconditions or without: an error response after a change that was executed asks in effect for the session to change back, and the UAC cannot refuse it (RFC 6141 3.2, 3.7). The relay, the record of the dialog and the PCRF stay with each node, and nothing in this package touches the network.

The P-CSCF and the IBCF each keep an `Answer` for each such request. They move it on each response with `Next`, and with `AnswerInPRACK` when the PRACK answers the offer of a reliable provisional response. When the request fails, `Rollback` names the terminations that it moved, and each node has them send where the last offer and answer that are done say, as the node holds them at that moment. Another request may have done an offer and answer in the meantime, such as a re-INVITE whose 2xx crossed an UPDATE from the other side (RFC 6337 4.1); that one stays (RFC 3311 5.3). When `Rollback` undoes the offer and answer of a re-INVITE, after an answer in a reliable provisional response, the offers and answers of the requests within that re-INVITE go too, such as that of an UPDATE: after the error response the UAC has the session parameters before the re-INVITE again, though offers and answers were done in between (RFC 3261 14.1, RFC 6337 3.4, RFC 6141 3.1), and after a change that was executed it offers them anew (RFC 6141 3.4). An UPDATE with preconditions has executed nothing (RFC 6141 3.3); after one without, a UAS that follows that clause would have sent a 2xx, so the error comes from a UAS that does not, or after messages that crossed (RFC 6141 3.7). Each termination then goes back from where it sends at that moment, also one that only the UPDATE moved. The P-CSCF reads the addresses from the record of the dialog in the store that its instances share, and the IBCF from its call.

```sh
go test ./internal/imsalg
go doc ./internal/imsalg
```

## What this package simplifies

The code has a `SIMPLIFIED:` comment at each of these places.

| Where | What is left out | Why |
| --- | --- | --- |
| `Answer.Rollback`, RFC 3261 14.1 | A re-INVITE without an offer whose offer came in a reliable provisional response puts nothing back once the PRACK has answered that offer: the terminations, the last offer and answer and the media that the PCRF has stay those of that offer and answer, though the error response leaves the session as it was before the re-INVITE (RFC 6141 3.1). | No node of this project sends a re-INVITE without an offer. Its answer comes in the PRACK, which may pass another instance of the node while the error response passes this one, so undoing it would need the node to order the two in the store. |
