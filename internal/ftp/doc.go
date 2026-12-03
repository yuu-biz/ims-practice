// Package ftp is the part of FTP (RFC 959) that uploads a file: a
// Server that takes files in for one account, and a Client that logs in,
// stores files by name and quits. TS 32.421 5.5 asks for FTP or secure
// FTP to carry the trace files of file-based reporting, and the TCE of
// internal/tce takes its files through this server.
//
// FTP has two connections. The control connection, to port 21 of the
// server, carries the commands, each one line of text, and the replies,
// each a code of three digits and a line of text. The file goes over a
// data connection of its own, which closes at the end of the file in
// stream mode (RFC 959 3.4.1).
//
// An upload, as the Client sends it:
//
//	220  greeting
//	USER name           331  need password
//	PASS password       230  logged in
//	TYPE I              200  every octet as it is
//	EPSV                229  Entering Extended Passive Mode (|||30001|)
//	                         the client opens the data connection to port 30001
//	STOR file-name      150  about to open data connection
//	                         the client sends the file and closes the data connection
//	                    226  the file is there
//	QUIT                221
//
// The server opens no data connection itself. After PASV (RFC 959 4.1.2)
// or EPSV (RFC 2428 3) it listens on a port of its own, on the address
// of the control connection, for one data connection, which has to come
// from the address of the user. The ports are those of
// Server.PassivePorts, so that whatever stands in front of the server
// can pass exactly those, or ports that the system picks. EPSV ALL
// leaves EPSV the only way to a data connection (RFC 2428 3).
//
// Beyond the commands of an upload, the server carries out those of the
// minimum implementation of RFC 959 5.1 that it builds: NOOP,
// MODE S, STRU F, and TYPE A N, the default type, in which a file comes
// as NVT-ASCII with CRLF at the end of each line (RFC 959 3.1.1.1). The
// server hands on the octets of a file as they came, whatever the type.
// ALLO is answered 202. The other
// commands of RFC 959 4.1 and of RFC 2428 are answered 502, command not
// implemented, and every other word 500. A command other than USER,
// PASS, QUIT and NOOP before the login is answered 530, and PASS that
// does not follow USER at once 503. USER is answered 331 whatever the name (RFC 2577 7), and
// PASS 530 unless the name and the password are those of the account.
// The third wrong PASS on a control connection is answered 421, and the
// server closes the connection (RFC 2577 5). A control connection above
// Server.MaxSessions is answered 421 in place of the greeting, and
// closed.
//
// STOR takes a bare file name: the server has no directories, so a name
// with / or \ is answered 553, file name not allowed, before 150. A STOR
// that no PASV or EPSV came before is answered 425, can't open data
// connection, before 150 as well, since no data connection can come.
// After 150 the server waits for the data connection and reads the
// file. The STOR then ends in one of the replies that RFC 959 5.4 lists
// for it after 150:
//
//	425  no data connection came in time
//	426  the data connection broke, no data came for a while, or the
//	     file did not come whole in time
//	552  the file is larger than Server.MaxFileSize
//	     otherwise the reply of Server.Store for the whole file
//
// Every wait of the server is bounded by Server.Timeout: for the login,
// from the connect on, however many commands come before it, and for
// the next command, after either of which it answers 421 and closes the
// control connection; for the data connection, and for each read on
// it. The whole file has to come within Server.Timeout and the time
// that a file of Server.MaxFileSize octets takes at 64 KiB a second.
// Every step of the Client is bounded by the timeout of Dial, and with
// DialContext the whole session by the deadline of the context.
package ftp
