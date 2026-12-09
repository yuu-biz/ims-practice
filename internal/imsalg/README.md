# IMS-ALG offer and answer

[日本語](README.ja.md)

This package holds what an IMS-ALG decides when a request within a dialog puts an offer through its media relay (TS 24.229 6.7.1, 6.7.2). `Answer` says how far the answer to the offer of the request has come: not yet, only shown by a provisional response that is not reliable, carried by a 2xx or a reliable provisional response, or carried by a reliable provisional response with preconditions, which only makes the new media ready to be used (RFC 6141 3.3). For a re-INVITE without an offer it says how far the offer of a response has come: an offer in a reliable provisional response is not done until the PRACK of that response brings the answer (RFC 3262 5). `Rollback` says which terminations of the relay go back when the request then gets no 2xx (RFC 3261 14.1), and whether the last offer and answer go back to those before the request. The relay, the record of the dialog and the PCRF stay with each node, and nothing in this package touches the network.

The P-CSCF keeps an `Answer` for each such request, and moves it on each response with `Next` and `Done`. The IBCF uses only `Rollback`. It keeps no `Answer`, calls neither `Next` nor `Done`, and reads the stage when the request fails from what its call keeps: `Ready` while it holds the last offer and answer from before an answer with preconditions, `Previewed` while a provisional response that is not reliable has moved its relay, and `Unanswered` otherwise. It never reads `Answered`. A request whose answer came without preconditions in a reliable provisional response reads `Unanswered` there, and `Rollback` then names the termination that faces the side that offered. The IBCF puts back the same terminations as the P-CSCF only because it has already made that offer and answer the last ones, so that termination sends where they said and does not move.

```sh
go test ./internal/imsalg
go doc ./internal/imsalg
```

## What this package simplifies

The code has a `SIMPLIFIED:` comment at each of these places.

| Where | What is left out | Why |
| --- | --- | --- |
| `Answer.Rollback`, RFC 6141 3.3 | With preconditions, the change also counts as executed once a party has sent or received media with the new parameters, or once an offer and answer without preconditions are done in another request within the re-INVITE. `Answer` has no input for either, so an error response after a reliable provisional response with preconditions puts both terminations and the last offer and answer back. A re-INVITE without an offer whose offer came in such a response puts nothing back once the PRACK has answered that offer. | A UAS that has executed a change answers the re-INVITE with a 2xx (RFC 6141 3.3), so its error response says that nothing was executed, and the UEs decide the same way. No node of this project sends a re-INVITE without an offer. |
