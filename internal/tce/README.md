# Trace Collection Entity

[日本語](README.ja.md)

This package is the TCE (Trace Collection Entity) of TS 32.421 4.2, which runs as the role `tce` of the `ims` command (`deploy/compose/tce.yaml`). A network element that traces a user records the signalling messages of that user, and sends each Trace Recording Session as one trace file of TS 32.423 to the TCE. The file is the XML of Annex A, and its name follows B.1 (package `tracefile`). The TCE checks each file, keeps it, and serves it back to whoever reads the trace.

- The network elements send the files over FTP (package `ftp`), as TS 32.421 5.5 asks for file-based reporting: they log in with the one account of `tce.ftp_user` and `tce.ftp_password` on port 21, and send each file with `STOR` under its own name, with no directory. The TCE checks the file against the schema of TS 32.423 A.2.2, and checks that its name gives the Trace Reference, the Trace Recording Session Reference and the sender type that the file holds. Whatever carries a file, it goes through the same step of the TCE, which checks it, stores it, and tells what came of it.
- The reply that ends the `STOR` tells the sender what to do. 226 means that the TCE has the file: it stored it, or it held the same octets under that name already, as when a sender sends a file again. 451 means to send it again later: the storage failed, or the operator has the TCE locked. 551 (the name or the file is not one that the TCE takes), 552 (another file has that name, and stays; or the file is over 4194304 octets) and 553 (the name holds a path separator) mean that sending it again will not help.
- `STOR` replaces a file of the same name in FTP. The TCE keeps the first file of a name instead and turns down the `STOR` of another one, so that a file once stored stays as it came.
- The files are in one directory per Trace Reference, `<Trace Reference>/<file name>` in the directory `tce.data_dir` of the configuration. A file is written whole to a temporary file and then linked to its name, which never replaces a file. Of two instances that store the same name at once, the first wins, so several instances of the TCE can share one directory. When it starts, the TCE checks that it can create a file in the directory and link the file to a name, and does not start when it cannot do either.
- The HTTP API reads the files: `GET /tce/v1/trace-sessions` lists the Trace References that the TCE keeps files of, a page at a time, `GET /tce/v1/trace-sessions/{traceReference}/files` lists the files of a Trace Reference, `.../files/{fileName}` gives a file as it was received, and `.../files/{fileName}/messages` gives its messages as JSON, each with its SIP text. `DELETE /tce/v1/trace-sessions/{traceReference}` removes the files of a Trace Reference. A file that another instance stores while the delete runs, after the delete has read the files, stays, whole, and the delete still answers 204: the file came after the delete, as one sent a moment later would. [`openapi.yaml`](openapi.yaml) describes the API, and the tests check the handler against it.

The node of the TCE has the maintenance API, and the OAM lists it in its inventory. The TCE carries no call and no registration, so there is nothing to drain: a shut down locks it at once. While it is locked it takes no file and ends each `STOR` with 451, and it goes on serving the files it holds.

```sh
go test ./internal/tce
go doc ./internal/tce
```

## What this package simplifies

The code has a `SIMPLIFIED:` comment at each of these places.

| Where | What is left out | Why |
| --- | --- | --- |
| Package `tce`, TS 32.422 4.12, TS 32.421 5.3.1 | Taking the Trace failure notification file, which a network element sends the TCE when a Trace Session or a Trace Recording Session fails to start or stop. TS 32.421 5.3.1 has the TCE told of a failed activation with its cause. | No node here sends one. A failure to activate or deactivate goes back to the OAM in the answer of the maintenance API, and a failure to start a recording shows only in the metrics and the log of the node. |
| Package `tce`, TS 32.600 4.2.1.1 | Authentication and authorisation on the HTTP API, although only operators with the right authorisation may change the configuration of a network, and the files hold the signalling of the users that the network traces. Any client that reaches the listener of the API reads a file and deletes the files of a Trace Session. | The listener is on the network of the nodes alone and on no address of the host, as that of the maintenance API of a node is, and every interface of this project runs in the clear so that a capture can be read. The FTP server asks for its account; FTP sends the password in the clear. |
