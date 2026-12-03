// Package recorder records the signalling of the users that the Trace
// Sessions of a role trace, as the Trace Recording Sessions of TS 32.422
// 5.1, and sends each one, once it has ended, to the Trace Collection
// Entity as a trace file of TS 32.423 (internal/tracefile). An S-CSCF or
// a P-CSCF has one Recorder per instance. Every instance of the role
// keeps the recordings in the store of the role, so that any instance
// records the messages of a call, whichever started its recording, and
// any instance exports a recording that has ended.
//
// # What a recording holds
//
// The trace is at depth Maximum: each message as it crossed the wire
// (TS 32.421 4.1), on the interfaces that the Trace Session names. A
// Trace Recording Session is one SIP session or standalone transaction
// of one Call-ID at this network element, from the first request that
// starts it to its end. TS 32.422 5.1 gives the one triggering event of
// IMS and names when a recording ends, and leaves to the network element
// which requests match; the rules here are this implementation's:
//
//   - A request starts a recording when the role received it without a
//     To tag, it is not an ACK or a CANCEL, and the role serves it for a
//     user that a Trace Session traces. The role says which users it
//     serves the request for (Begin); a user who only appears as the
//     other party is not one of them.
//   - A recording that INVITE started ends with the final response that
//     the node sends to a BYE, or a final response other than 2xx to that
//     INVITE. Any other recording is its transaction, and ends with the
//     final response to its request. Every recording ends when its guard
//     timer runs out (Config.Guard).
//   - Which recordings take a message depends on its CSeq, its time and
//     the recordings of its Call-ID alone (member.go), never on the state
//     of the role or of this process.
//
// # How a message gets there
//
// The transports of the role hand every message to Observer, which
// never waits: it puts the message in the queue of the writer, a
// goroutine that stores the messages in the order of the queue. A
// request that may start a recording is not queued there. The role hands
// it to Begin once it knows whom it serves the request for, and before
// it sends anything for it, so that Begin can start the recordings that
// the request calls for and then queue the request. Meanwhile the
// messages of its Call-ID wait in a hold in this process, so that none
// reaches the writer before the recordings it belongs to exist: the 100
// (Trying) that the stack sends while the role works, say, or the other
// leg of a call that crosses the node twice.
//
// A recording that a response has ended still takes the messages of its
// Call-ID until linger after the end. Over TCP the observer sees a
// message once its write is over, which is not the order of the wire;
// and when the node serves both users of a call, the second leg's final
// response comes after the first has ended the recording.
//
// # The items in the store
//
// The keys, after the prefix of the store and the name of the role, are
// those of the items of internal/trace beside these:
//
//	trace-guide:<Call-ID>                           the recordings of the Call-ID that have not been exported, each with a copy of its item and the version of that copy
//	trace-recording:<Trace Reference>:<reference>   the recording: the parameters it needs of its Trace Session, the time of its first message, and the count of failed sends
//	trace-messages:<Trace Reference>:<reference>    sorted index: one element per message, by time, then instance and a number of that instance
//	trace-message:<Trace Reference>:<reference>:<element>   one message, with a time to live
//	trace-export                                    time index: the recordings, due at their guard timer and, once ended, at their end
//
// A message is looked up by its Call-ID: the writer reads the guide once
// for each message, and Begin reads it once for its request. Nothing
// walks the store or holds a lock over the role.
//
// # Exporting a recording
//
// One instance at a time claims a recording that is due (ims.Sweep),
// takes it out of the guide, writes its file, sends it to the TCE over
// FTP (TS 32.421 5.5), and then removes its messages and, last, the
// recording. An instance that stops on the way leaves the recording to
// another one, which does it all again once the claim runs out: the
// name and the file come from the store alone, so the TCE gets the same
// file again (226), or turns down a file with fewer messages under the
// same name (552) and keeps the first.
package recorder
