# Trace files

[日本語](README.ja.md)

This package names, writes and reads the trace files of TS 32.423. A network element that traces a user at depth Maximum records the signalling messages of that user as they crossed the wire (TS 32.421 4.1). It puts the messages of each Trace Recording Session into one file and sends the file to the Trace Collection Entity. The file is the XML of TS 32.423 Annex A, and its name follows B.1.

- `Encode` writes a `File` as that XML. The same `File` always gives the same bytes. `Encode` writes nothing that `Decode` would not read back to the same `File`: a time whose year is outside 1 to 9999, a time whose UTC offset is outside the hours and minutes of B.1, a message whose time in UTC is outside the years 1 to 9999, or text with a character that XML cannot hold. The time of a message is written to the millisecond after the begin time, as A.1 gives `changeTime`.
- `Decode` reads the XML back into a `File`, and is also the check of a file. It turns down a file that breaks the schema of A.2.2, and its error names the element and the constraint that the file breaks.
- `Name` and `ParseName` build and read the file name. A name is at most 255 octets: B.1 sets no length, but the file systems of Linux, such as ext4 and tmpfs, take no longer name for a file. The UTC offset of its time is hours 00 to 23 and minutes 00 to 59, as B.1 gives it. `TraceReference` writes the Trace Reference of TS 32.422 5.6 as the 12 hex digits of the name, in the order of the examples of B.1.
- `Message.Raw` holds a SIP message as it crossed the wire. `Message.Name` reads its method, or its status code and reason phrase, which the file writes as the name of the message.

The tests and the examples write files and read them back:

```sh
go test ./internal/tracefile
go doc ./internal/tracefile
```

## What this package simplifies

The code has a `SIMPLIFIED:` comment at each of these places.

| Where | What is left out | Why |
| --- | --- | --- |
| `Encode`, TS 32.441 5.1, TS 32.421 5.3.2 | The identity of the traced user in the file, although TS 32.441 5.1 asks the trace record files of a subscriber trace to identify the subscriber, and TS 32.421 5.3.2 has the trace data correlated by the Trace Reference and the Public User Identity. The file has no `ue` element. | The `ue` element of TS 32.423 A.1 is for that identity, but the schema of A.2.2 makes its value a number, which a SIP URI is not. Whoever reads the files finds the user from the Trace Reference, through the activation of the Trace Session that named the user. |
| `Endpoint`, TS 32.423 A.1 | The LDN of the element in `initiator` and `target`. A.1 gives the content of `initiator` as the LDN of the element that sent the message, and the content of `target` as the LDN or the IP address of the element it was sent to. The file gives both by the IP address and port of the element. | The network elements here are named by no Network Resource Model, and so have no LDN. |
| `Decode`, TS 32.423 A.1, A.2.2 | Reading the forms of the file that `Encode` does not write, although the schema allows them. `Decode` turns down a file that leaves out an optional part that `Encode` always writes: the `traceRecSession`, the `elementType` of `fileSender`, the `stime` of `traceRecSession`, and the `initiator`, `target` and `rawMsg` of each `msg`. It also turns down a file with more than one `traceRecSession`, another `fileFormatVersion`, a time without its UTC offset, a `msg` with `vendorSpecific` true or a `rawMsg` of another protocol than SIP 2.0, the optional elements `ue`, `pOPLMN`, `proxy`, `ie`, `ieGroup` and `meas`, or the optional attributes `vendorName`, `elementDn`, `dnPrefix` and `NumOfTargets`. | `Encode` writes the file in this one form, and so all of a file that `Decode` accepts is in the `File` that it returns. |
