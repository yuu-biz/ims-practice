# Trace files

[日本語](README.ja.md)

This package names, writes and reads the trace files of TS 32.423. A network element that traces a user at depth Maximum records the signalling messages of that user as they crossed the wire (TS 32.421 4.1). It puts the messages of each Trace Recording Session into one file and sends the file to the Trace Collection Entity. The file is the XML of TS 32.423 Annex A, and its name follows B.1.

- `Encode` writes a `File` as that XML. The same `File` always gives the same bytes.
- `Decode` reads the XML back into a `File`, and is also the check of a file. It turns down a file that breaks the schema of A.2.2, and its error names the element and the constraint that the file breaks.
- `Name` and `ParseName` build and read the file name. `TraceReference` writes the Trace Reference of TS 32.422 5.6 as the 12 hex digits of the name, in the order of the examples of B.1.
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
| `Decode`, TS 32.423 A.1, A.2.2 | Reading the forms of the file that `Encode` does not write, although the schema allows them. `Decode` turns down a file that leaves out an optional part that `Encode` always writes: the `traceRecSession`, the `elementType` of `fileSender`, the `stime` of `traceRecSession`, and the `initiator`, `target` and `rawMsg` of each `msg`. It also turns down a file with more than one `traceRecSession`, another `fileFormatVersion`, a time without its UTC offset, a `msg` with `vendorSpecific` true or a `rawMsg` of another protocol than SIP 2.0, the optional elements `ue`, `pOPLMN`, `proxy`, `ie`, `ieGroup` and `meas`, or the optional attributes `vendorName`, `elementDn`, `dnPrefix` and `NumOfTargets`. | `Encode` writes the file in this one form, and so all of a file that `Decode` accepts is in the `File` that it returns. |
