# FTP

[日本語](README.ja.md)

This package is the part of FTP (RFC 959) that uploads a file: a server that takes files in for one account, and a client that logs in, stores files by name and quits. TS 32.421 5.5 asks for FTP or secure FTP to carry the trace files of file-based reporting, and the TCE (package `tce`) takes its files through this server.

FTP uses two connections. The control connection, to port 21 of the server, carries the commands and the replies, each one line of text; a reply starts with a code of three digits. The file goes over a data connection of its own, which the sender closes at the end of the file. An upload of the client looks like this in a capture:

| Command | Reply | What it does |
| --- | --- | --- |
| | `220` | The server greets the client. |
| `USER trace` | `331` | The name of the account. The server answers 331 to any name, so that the reply does not tell which names exist. |
| `PASS ...` | `230` or `530` | The password, in the clear. 530 when the name or the password is wrong. The third wrong password on a connection is answered 421, and the server closes the connection. |
| `TYPE I` | `200` | The file goes octet for octet. Without it, the file goes as ASCII text, whose lines end in CRLF; this server keeps the octets as they come all the same. |
| `EPSV` | `229` | The server listens on a port for the data connection and names the port in the reply. The client connects to that port on the address of the control connection. |
| `STOR <name>` | `150`, then `226` | The client sends the file and closes the data connection. The last reply says how the server took the file. |
| `QUIT` | `221` | The server closes the control connection. |

The server also takes `PASV`, the older command for the same thing, whose reply holds the address and the port. In either case the client opens the data connection, never the server. A data connection from another address than that of the control connection is closed.

A `STOR` ends in one of the replies that RFC 959 lists for it. The server itself answers 553 for a name with `/` or `\`, since it has no directories, 425 when no data connection comes, and 426 when the data connection breaks or stalls. When no `PASV` or `EPSV` came before the `STOR`, no data connection can come, so the server answers 425 at once, without 150. The whole file has a time limit too: the time limit of a wait, and the time that a file of the largest size takes at 64 KiB a second. A file that takes longer is answered 426 as well. A file larger than its bound is answered 552. For a file that came whole, the program that runs the server picks the reply: the first digit 2 when it has the file, 4 when the sender may try again later, and 5 when it never will take the file.

Each wait of the server has a time limit: for the login, counted from the connect however many commands come before it, for a command, for the data connection, and for data on it. A control connection that does not log in within the limit, or that stays silent, is answered 421 and closed. The server takes at most 64 control connections at once, and answers one more with 421 in place of the greeting. Each step of the client has a time limit too.

```sh
go test ./internal/ftp
go doc ./internal/ftp
```

## What this package simplifies

The code has a `SIMPLIFIED:` comment at each of these places.

| Where | What is left out | Why |
| --- | --- | --- |
| Package `ftp`, RFC 959 5.1, 3.2 | The commands `PORT` and `RETR`, which the minimum implementation asks of every server, and `EPRT`. With `PORT` the server opens the data connection to the client, as it does to a default port when no `PORT` came; with `RETR` it sends a file. The server answers them 502, command not implemented. | The server takes files in, and the client always opens the data connection, with `EPSV`, which RFC 2428 4 asks of a client whose two connections go between the same two hosts. Whatever stands in front of the server then has to pass the ports of the server alone. Nothing here reads a file back over FTP. |
| Package `ftp`, RFC 959 5.1, 3.1.2.2 | The record structure, `STRU R`, which the minimum implementation asks for ASCII files. The server answers it 504. | A file here is one stream of octets, of the file structure. |
| Package `ftp`, RFC 959 3.1.1.1, 3.4 | The conversion of a file that comes in `TYPE A`, the default type, from ASCII text whose lines end in CRLF to the form of the host, such as LF at the end of each line. The server hands on the octets as they came in either type. | A trace file is kept octet for octet, so that the TCE can tell a file sent again from another one by its octets. The client of this package sends `TYPE I`. |
