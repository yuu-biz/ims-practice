// Package tce is the Trace Collection Entity of TS 32.421 4.2: the node
// that a network element sends the trace files of a Trace Session to.
// A network element traced at depth Maximum records the messages of the
// traced user, and sends each Trace Recording Session as one XML file of
// TS 32.423 Annex A, under a name of B.1 (internal/tracefile). The TCE
// checks each file, keeps it, and serves it back to whoever reads the
// trace, such as the OAM.
//
// Where the TCE runs is the operator's to decide (TS 32.421 4.2), and
// the activation of a Trace Session names it by its IP address (TS
// 32.422 5.9), so it is a role of its own and not a part of the OAM,
// which activates the Trace Sessions. It carries no call and no
// registration.
//
// The files are in the directory that New is given, data_dir of the tce
// section of the node's configuration, one directory per Trace
// Reference:
//
//	<directory>/<Trace Reference>/<file name>
//
// The Trace Reference is the 12 hex digits that the file name carries.
// Each file is written whole to a temporary file in the same directory
// and then given its name, so that a reader never sees part of a file,
// and a file once named is never replaced: the first of two writers
// wins, whichever process it is in. Several instances of the TCE may so
// share one directory. Listing the files of a Trace Reference reads one
// directory and no other.
//
// The bodies of the answers are JSON but for the file itself, which is
// application/xml as it was received. Every error is
// maintenance.ErrorBody, {"error": "..."}. Times are RFC 3339 in UTC.
// openapi.yaml, next to this file, describes each path with its bodies
// and answers in OpenAPI 3.1, and the tests check the handler against
// it.
//
//	PUT    /tce/v1/files/{fileName}
//	       The trace file, application/xml, of at most MaxFileSize
//	       octets -> 201 StoredFile, with Location, when the TCE stores
//	       it; 200 StoredFile when it holds a file of that name with the
//	       same octets already. 409 when it holds a file of that name
//	       with other octets, which stays as it is. 400 for a name that
//	       is not that of a trace file of type A, or holds a path
//	       separator, for a file that tracefile.Decode turns down, and
//	       for a file whose Trace Reference, Trace Recording Session
//	       Reference or sender type is not that of its name; nothing is
//	       stored then. 413 for a larger body, 503 while the operator has
//	       the TCE out of service.
//	GET    /tce/v1/trace-sessions/{traceReference}/files
//	       FileList: the files of the Trace Reference, the earliest
//	       first. A Trace Reference with no file has an empty list, since
//	       a Trace Session that has recorded nothing yet is no error.
//	DELETE /tce/v1/trace-sessions/{traceReference}
//	       Removes every file of the Trace Reference -> 204, also when
//	       there was none.
//	GET    /tce/v1/trace-sessions/{traceReference}/files/{fileName}
//	       The file as it was received, application/xml.
//	GET    /tce/v1/trace-sessions/{traceReference}/files/{fileName}/messages
//	       MessageList: the messages of the file in their order, each
//	       with its SIP text.
//
// A Trace Reference in a path is the 12 upper-case hex digits of the
// file name, and a malformed one is 400. A file that the Trace
// Reference does not hold is 404. An unknown path under /tce/v1/ is 404
// and a method that a path does not take is 405 with Allow.
//
// The TCE keeps the files until they are deleted with their Trace
// Reference. TS 32.423 B.2 leaves how a collector stores the files and
// for how long to the product, and this one has no rule of its own.
//
// SIMPLIFIED: TS 32.421 5.5. The trace files come in an HTTP PUT, and
// not over FTP or secure FTP, which 5.5 asks for in file-based
// reporting. Secure FTP would encrypt each file, which the capture
// would then not show, and FTP moves each file over a second
// connection that the two ends set up for it; a PUT carries the file
// on the one connection to the listener of the TCE, as the other
// interfaces between the nodes and their management here do.
//
// SIMPLIFIED: TS 32.422 4.12. The TCE takes trace files only, and not
// the Trace failure notification file, which a network element sends
// it when a Trace Session or a Trace Recording Session fails to start or
// stop. No node here sends one: a failure to activate or deactivate goes
// back to the OAM in the answer of the maintenance API.
//
// SIMPLIFIED: TS 32.600 4.2.1.1. Only operators with the right
// authorisation may change the configuration of the network, and the
// files of the TCE hold the signalling of the users it traces. The API
// of the TCE has no authentication and no authorisation, and runs over
// cleartext HTTP like every interface here, so that a capture shows the
// requests, as the maintenance API does. It relies on its listener
// being reachable from the internal network of the nodes only, never
// published on the host or to the internet: any client that reaches it
// stores a trace file, reads the signalling of a traced user, and
// deletes the files of a Trace Session.
package tce
