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
// The network elements send the files over FTP, as TS 32.421 5.5 asks
// for file-based reporting (internal/ftp). The TCE has one account, that
// of the tce section of the configuration. A network element logs in,
// sends each file with STOR under its own name, the name of B.1 without
// a directory, and quits. A file that comes whole goes to take, the one
// way into the TCE whatever carries the file: take checks the name and
// the file, stores the file, and tells what came of it. The reply that
// ends the STOR is one that RFC 959 5.4 lists for STOR, and its first
// digit tells the sender what to do (RFC 959 4.2): 2, the file is there;
// 4, send it again later; 5, sending it again will not help.
//
//	226  stored, or held with the same octets already
//	451  not stored now: the storage failed, or the operator has the TCE
//	     out of service
//	551  not a trace file that the TCE takes: the name is not that of a
//	     file of type A, or its time in UTC is outside the years 1 to
//	     9999, which the API can give; tracefile.Decode turns the file
//	     down; or the Trace Reference, the Trace Recording Session
//	     Reference or the sender type of the name is not that of the file
//	552  the TCE holds another file under the name, which stays as it
//	     is, or the file is larger than MaxFileSize
//	553  before 150: the name holds a path separator
//
// STOR replaces a file of the same name (RFC 959 4.1.3). The TCE keeps
// the first file of a name instead, and turns down the STOR of another
// one, so that the action does not take place.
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
// share one directory. The file and then its directory are written to
// the disk before the reply that the TCE has the file, so that a loss
// of power does not take away a file that its sender was told is there.
// Listing the files of a Trace Reference reads one directory and no
// other.
//
// An HTTP API serves the files, to the OAM and to the Lab, and deletes
// them. Its bodies are JSON but for the file itself, which is
// application/xml as it was received. Every error is
// maintenance.ErrorBody, {"error": "..."}. Times are RFC 3339 in UTC.
// openapi.yaml, next to this file, describes each path with its bodies
// and answers in OpenAPI 3.1, and the tests check the handler against
// it.
//
//	GET    /tce/v1/trace-sessions[?after=<Trace Reference>][&limit=<n>]
//	       TraceReferenceList: one page of the Trace References that the
//	       TCE keeps files of, in their order, at most limit of them (1
//	       to maintenance.MaxTraceSessionsLimit, which is also the page
//	       without a limit). A page of as many as its limit names the
//	       next, which starts after it. Listing them reads the names of
//	       the directory that holds a directory per Trace Reference, and
//	       none of those directories.
//	GET    /tce/v1/trace-sessions/{traceReference}/files
//	       FileList: the files of the Trace Reference, the earliest
//	       first. A Trace Reference with no file has an empty list, since
//	       a Trace Session that has recorded nothing yet is no error.
//	DELETE /tce/v1/trace-sessions/{traceReference}
//	       Removes every file of the Trace Reference -> 204, also when
//	       there was none. A file that another instance stores after
//	       the delete read the files stays, whole.
//	GET    /tce/v1/trace-sessions/{traceReference}/files/{fileName}
//	       The file as it was received, application/xml.
//	GET    /tce/v1/trace-sessions/{traceReference}/files/{fileName}/messages
//	       MessageList: the messages of the file in their order, each
//	       with its SIP text.
//
// A Trace Reference in a path is the 12 upper-case hex digits of the
// file name, and a malformed one is 400, as is a path whose file name is
// not that of a trace file. A file that the Trace Reference does not
// hold is 404. An unknown path under /tce/v1/ is 404 and a method that a
// path does not take is 405 with Allow.
//
// The TCE keeps the files until they are deleted with their Trace
// Reference. TS 32.423 B.2 leaves how the trace data is retrieved and
// stored to the product, and this TCE has no rule of its own for how
// long it keeps the files.
//
// SIMPLIFIED: TS 32.422 4.12, TS 32.421 5.3.1. The TCE takes trace
// files only, and not the Trace failure notification file, which a
// network element sends it when a Trace Session or a Trace Recording
// Session fails to start or stop; TS 32.421 5.3.1 has the TCE told of a
// failed activation with its cause. No node here sends one: a failure
// to activate or deactivate goes back to the OAM in the answer of the
// maintenance API, and a failure to start a recording shows only in
// the metrics and the log of the node.
//
// SIMPLIFIED: TS 32.600 4.2.1.1. Only operators with the right
// authorisation may change the configuration of the network, and the
// files of the TCE hold the signalling of the users it traces. The HTTP
// API of the TCE has no authentication and no authorisation, and runs
// over cleartext HTTP like every interface here, so that a capture shows
// the requests, as the maintenance API does. It relies on its listener
// being reachable from the internal network of the nodes only, never
// published on the host or to the internet: any client that reaches it
// reads the signalling of a traced user and deletes the files of a
// Trace Session. The FTP server asks for its account, whose password
// crosses the network in the clear, as FTP sends it.
package tce
