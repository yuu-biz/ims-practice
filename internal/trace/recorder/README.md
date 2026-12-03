# Recorder of a subscriber trace

[日本語](README.ja.md)

This package records the signalling of the users that a Trace Session traces, at an S-CSCF or a P-CSCF, and sends each Trace Recording Session to the Trace Collection Entity as a trace file of TS 32.423. The role tells the recorder two things that only the role knows: whom it serves a request for, and which interface each message crossed. Everything else is the same for both roles.

- `Observer` is the observer of the transports of the role. It sees every message that the role sends and receives, and never waits: it hands the message to one goroutine, the writer, which stores it in the recordings of its Call-ID.
- `Begin` takes each request without a To tag that the role received, other than ACK and CANCEL, with the public user identities that the role serves it for. The role calls it before it sends anything for the request. When one of those identities is the target of a Trace Session, `Begin` starts a Trace Recording Session and gives it a Trace Recording Session Reference of its own.
- Until the role has called `Begin` for such a request, the other messages of its Call-ID wait in the process. The 100 (Trying) that the stack sends while the role is still working is one of them. Such requests come from any source, before any screen, so the waits are bounded: at most 1024 requests hold their Call-ID at once, beyond which a request holds nothing, and a hold keeps at most 64 messages, beyond which the messages count as lost.
- A recording that an INVITE started ends with the final response to the BYE, which the node sends, or receives when it releases the call itself, or with a final response other than 2xx that the node sends to that INVITE. A CSeq is that of the request that started a recording only with its From tag too, since each side of a dialog numbers its own requests. Any other recording is one transaction, and ends with the final response to its request. Every recording ends one hour after it started at the latest.
- A recording that a response has ended goes on taking the messages of its transaction for T4, 5 seconds (RFC 3261 17.1.2.2): over TCP the order in which the node sees its messages is not quite the order of the wire, and a call between two users of the same node crosses it twice.
- The recordings are in the store of the role, so that every instance of the role adds to them, and any one instance writes the file of a recording that has ended and sends it over FTP. An instance that stops on the way leaves the file to another instance.
- The values of the `ck` and `ik` parameters of WWW-Authenticate, the keys of IMS AKA, are written as zeros of the same length (TS 32.423 4.1).

The tests play calls and registrations to recorders on one store and read the files that a TCE takes:

```sh
go test ./internal/trace/recorder
go doc ./internal/trace/recorder
```

## What this package simplifies

The code has a `SIMPLIFIED:` comment at each of these places.

| Where | What is left out | Why |
| --- | --- | --- |
| `Recorder.open`, TS 32.421 5.1 | Recording a request that the client sent again and that the transaction layer took in, although at depth Maximum a trace takes every signalling message of the traced user whole. | Such a copy never reaches the role, and a request without a To tag reaches a recording only through the role, which alone can tell whom it is for. |
| `guide.cseqTakes`, TS 32.421 5.1, TS 24.229 4.8.2 | Recording the requests of the dialog that a SUBSCRIBE or a REFER creates, such as the NOTIFYs, although the maximum of TS 24.229 4.8.2 records every request and response of the dialog. A recording that one of them started holds its transaction alone. | To tell when that dialog ends, the recorder would need the state of the subscription. |
| `Recorder.sessionsOf`, the implicit registration set | Starting a recording for another identity of the implicit registration set of the target. A request that the role serves for such an identity starts nothing. | The role names the identities that it uses for the request, and the recorder looks up those alone, so that each lookup is a key of one request. |
| `Recorder.send`, TS 32.422 4.12, TS 32.421 5.3.1 | The Trace failure notification file, which tells the TCE that a recording failed to start or that its file is lost. | A recording that does not start and a file that is dropped show in the metrics and the log of the node. |
