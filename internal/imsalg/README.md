# IMS-ALG offer and answer

[日本語](README.ja.md)

This package holds what an IMS-ALG decides when a request within a dialog puts an offer through its media relay (TS 24.229 6.7.1, 6.7.2). `Answer` says how far the answer to the offer of the request has come: not yet, only shown by a provisional response that is not reliable, carried by a 2xx or a reliable provisional response, or carried by a reliable provisional response with preconditions, which only makes the new media ready to be used (RFC 6141 3.3). For a re-INVITE without an offer it says how far the offer of a response has come: an offer in a reliable provisional response is not done until the PRACK of that response brings the answer (RFC 3262 5). `Rollback` says which terminations of the relay go back when the request then gets no 2xx (RFC 3261 14.1), and whether the last offer and answer go back to those before the request. The relay, the record of the dialog and the PCRF stay with each node, and nothing in this package touches the network.

The P-CSCF and the IBCF each keep an `Answer` for each such request. They move it on each response with `Next`, and with `AnswerInPRACK` when the PRACK answers the offer of a reliable provisional response. When the request fails, `Rollback` names the terminations that it moved, and each node has them send where the last offer and answer that are done say, as the node holds them at that moment. Another request may have done an offer and answer in the meantime, such as a re-INVITE whose 2xx crossed an UPDATE from the other side (RFC 6337 4.1); that one stays (RFC 3311 5.3). When `Rollback` undoes the offer and answer of a re-INVITE, after an answer with preconditions, the offers and answers of the requests within that re-INVITE go too, such as that of an UPDATE: after the error response the UAC has the session parameters before the re-INVITE again, though offers and answers were done in between (RFC 3261 14.1, RFC 6337 3.4, RFC 6141 3.1), and after a change that was executed it offers them anew (RFC 6141 3.4). An UPDATE with preconditions has executed nothing (RFC 6141 3.3); after one without, a UAS that follows that clause would have sent a 2xx, so the error comes from a UAS that does not, or after messages that crossed (RFC 6141 3.7). Each termination then goes back from where it sends at that moment, also one that only the UPDATE moved. The P-CSCF reads the addresses from the record of the dialog in the store that its instances share, and the IBCF from its call.

```sh
go test ./internal/imsalg
go doc ./internal/imsalg
```

## What this package simplifies

The code has a `SIMPLIFIED:` comment at each of these places.

| Where | What is left out | Why |
| --- | --- | --- |
| `Answer.Rollback`, RFC 6141 3.3 | With preconditions, the change also counts as executed once a party has sent or received media with the new parameters, or once an offer and answer without preconditions are done in another request within the re-INVITE. `Answer` has no input for either, so an error response after a reliable provisional response with preconditions puts both terminations and the last offer and answer back. A re-INVITE without an offer whose offer came in such a response puts nothing back once the PRACK has answered that offer. | A UAS that has executed a change answers the re-INVITE with a 2xx (RFC 6141 3.3), so an error response after it comes only from a UAS that does not, or after messages that crossed. Either way the UAC has the session before the re-INVITE again (RFC 6337 3.4), and the UEs decide the same way. No node of this project sends a re-INVITE without an offer. |
