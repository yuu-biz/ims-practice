# Trace Collection Entity

[日本語](README.ja.md)

This package is the TCE (Trace Collection Entity) of TS 32.421 4.2, which runs as the role `tce` of the `ims` command (`deploy/compose/tce.yaml`). A network element that traces a user records the signalling messages of that user, and sends each Trace Recording Session as one trace file of TS 32.423 to the TCE. The file is the XML of Annex A, and its name follows B.1 (package `tracefile`). The TCE checks each file, keeps it, and serves it back to whoever reads the trace.

- `PUT /tce/v1/files/{fileName}` takes a file. The TCE checks it against the schema of TS 32.423 A.2.2, and checks that its name gives the Trace Reference, the Trace Recording Session Reference and the sender type that the file holds. The same octets under a name that the TCE holds already are a file sent again, and are answered 200. Other octets under that name are answered 409, and the file of that name stays.
- The files are in one directory per Trace Reference, `<Trace Reference>/<file name>` in the directory `tce.data_dir` of the configuration. A file is written whole to a temporary file and then linked to its name, which never replaces a file. Of two instances that store the same name at once, the first wins, so several instances of the TCE can share one directory.
- `GET /tce/v1/trace-sessions/{traceReference}/files` lists the files of a Trace Reference, `.../files/{fileName}` gives a file as it was received, and `.../files/{fileName}/messages` gives its messages as JSON, each with its SIP text. `DELETE /tce/v1/trace-sessions/{traceReference}` removes the files of a Trace Reference.
- [`openapi.yaml`](openapi.yaml) describes the API, and the tests check the handler against it.

The node of the TCE has the maintenance API, and the OAM lists it in its inventory. The TCE carries no call and no registration, so there is nothing to drain: a shut down locks it at once. While it is locked it takes no file and answers 503, and it goes on serving the files it holds.

```sh
go test ./internal/tce
go doc ./internal/tce
```

## What this package simplifies

The code has a `SIMPLIFIED:` comment at each of these places.

| Where | What is left out | Why |
| --- | --- | --- |
| Package `tce`, TS 32.421 5.5 | Taking the trace files over FTP or secure FTP, which file-based reporting asks for. The files come in an HTTP `PUT`. | Secure FTP would encrypt each file, which the capture would then not show, and FTP moves each file over a second connection that the two ends set up for it. A `PUT` carries the file on the one connection to the listener of the TCE, as the other interfaces between the nodes and their management here do. |
| Package `tce`, TS 32.422 4.12 | Taking the Trace failure notification file, which a network element sends the TCE when a Trace Session or a Trace Recording Session fails to start or stop. | No node here sends one. A failure to activate or deactivate goes back to the OAM in the answer of the maintenance API. |
| Package `tce`, TS 32.600 4.2.1.1 | Authentication and authorisation on the API, although only operators with the right authorisation may change the configuration of a network, and the files hold the signalling of the users that the network traces. Any client that reaches the listener stores a file, reads one, and deletes the files of a Trace Session. | The listener is on the network of the nodes alone and on no address of the host, as that of the maintenance API of a node is, and every interface of this project runs in the clear so that a capture can be read. |
