package lab

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/tce"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/trace/recorder"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The overlay marks, on the copies of a ladder, those that a trace file
// of the TCE holds. The ladder and the state of the calls and the
// registrations are still built from the copies alone: the overlay
// adds no copy, removes none and moves none.
//
// The S-CSCF and the P-CSCF record the messages of a traced user and
// send each Trace Recording Session as one file to the TCE, once the
// recording has ended (TS 32.422 5.1, 7.1.1). A HEP copy and a message
// of a file come from the same capture of the same node: the octets
// that crossed the wire and the addresses of its two ends. So a copy
// is held by a file when the node that sent the copy is the network
// element that wrote the file, the copy goes the same way between the
// same two ends, and its octets are those of the message. The one
// difference is that the file holds zeros in place of the values of ck
// and ik (TS 32.423 4.1), which the copy carries, so the copy is
// compared with the same zeros put in (recorder.ZeroKeys).
//
// Time is no key. The file gives the time of each message to the
// millisecond, and the copy to the microsecond. A node may send the
// same octets twice between the same two ends, as when it retransmits
// a request; the copies and the messages of such octets then pair in
// their order of time.

// traceWindowMargin widens the times of the copies of the Call-IDs to
// the times at which a file of them can start. A file is named by the
// time of its first message, to the second (TS 32.423 B.1), which the
// clock of the node that recorded it gave; its HEP copy, if the Lab
// has one, carries the same time. The Lab may lack that copy, and then
// has the copy that the node at the other end made of the same message,
// whose clock may differ and which crossed the network up to T4 (RFC
// 3261 17.1.2.2) apart from it. T4 and the second of the name are the
// margin on either side.
var traceWindowMargin = sip.DefaultTimers().T4 + time.Second

// longestRecording is the longest a file can run, from its first message
// to its last: the guard timer ends a recording that no response has
// ended (TS 32.422 5.1), recorder.DefaultGuard after it starts. The
// nodes run with that default, which no setting of a node changes. A
// file that holds a message of the time t so starts no earlier than t
// less this, and the Lab, which keeps only its latest copies, may have
// dropped the first copies of a long call.
const longestRecording = recorder.DefaultGuard

// overlayWithin bounds the whole of one request for an overlay.
const overlayWithin = 10 * time.Second

// TraceOverlay is what the trace files of the TCE hold of the copies of
// some Call-IDs.
type TraceOverlay struct {
	// Files are the trace files that hold a message of the Call-IDs,
	// the earliest first, as the TCE lists them. Empty when no file
	// does: no recording of them has ended yet, or none of their users
	// is traced.
	Files []tce.StoredFile `json:"files"`
	// Copies says of each copy of the Call-IDs, in the order of
	// /api/messages, whether a file holds it. Empty with Files.
	Copies []CopyInTrace `json:"copies"`
	// Unmatched are the messages of Files that no copy is, such as one
	// whose copy the node lost on its way to the Lab, or one that the
	// Lab no longer keeps.
	Unmatched []RecordedMessage `json:"unmatched"`
	// Incomplete says that a bound of one overlay stopped the Lab
	// before it read every file that may hold a message of the
	// Call-IDs, and which one; "" when it read them all.
	Incomplete string `json:"incomplete,omitempty"`
}

// CopyInTrace is what the trace files hold of one copy.
type CopyInTrace struct {
	// ID is the id of the copy in /api/messages.
	ID uint64 `json:"id"`
	// Recorded are the files that hold the copy, each with the interface
	// the node recorded it on. Two files of different Trace Sessions
	// hold the same copy when the node records the call for two traced
	// users.
	Recorded []Recording `json:"recorded"`
	// Reason says why no file holds the copy, where the Lab can tell
	// without guessing; "" where it cannot. A node records no message of
	// an interface that its Trace Session leaves out, and loses one when
	// its queue is full or its store fails, and neither shows in a file.
	Reason string `json:"reason,omitempty"`
}

// Recording is one file that holds a copy.
type Recording struct {
	FileName string `json:"file_name"`
	// Index is the place of the message in the file, from 0, as the
	// messages of the file are listed by the TCE.
	Index int `json:"index"`
	// Interface is the interface that the node recorded the message
	// on, such as Gm or Mw (TS 32.422 5.5).
	Interface string `json:"interface"`
}

// RecordedMessage is a message of a file that no copy is.
type RecordedMessage struct {
	FileName string `json:"file_name"`
	// Index is the place of the message in its file, from 0.
	Index     int    `json:"index"`
	Interface string `json:"interface"`
	// Name is the method of a request, or the status code and reason
	// phrase of a response.
	Name      string    `json:"name"`
	Time      time.Time `json:"time"`
	Initiator string    `json:"initiator"`
	Target    string    `json:"target"`
}

// recordingNEs are the network elements that record a trace here, by
// the role that names their HEP copies.
var recordingNEs = map[string]trace.NEType{
	trace.PCSCF.Role: trace.PCSCF,
	trace.SCSCF.Role: trace.SCSCF,
}

// neOfSender is the network element of a file, by its SenderType.
func neOfSender(senderType string) (trace.NEType, bool) {
	for _, ne := range recordingNEs {
		if ne.ElementType == senderType {
			return ne, true
		}
	}
	return trace.NEType{}, false
}

func (l *Lab) getTraceOverlay(w http.ResponseWriter, r *http.Request) {
	if l.tce == nil {
		writeJSON(w, http.StatusServiceUnavailable, apiError{"no TCE is configured"})
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, apiError{err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), overlayWithin)
	defer cancel()
	o, err := l.traceOverlay(ctx, q["call_id"])
	if err != nil {
		l.log.Warn("trace overlay failed", "error", err.Error())
		writeJSON(w, http.StatusBadGateway, apiError{err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, o)
}

// heldFile is a file of the TCE that holds messages of the Call-IDs.
type heldFile struct {
	stored tce.StoredFile
	file   tracefile.File
	// messages are the places in file of the messages of the Call-IDs.
	messages []int
}

// traceOverlay reads the files that may hold a message of callIDs and
// marks the copies of callIDs that they hold. With no copy it reads
// nothing from the TCE.
func (l *Lab) traceOverlay(ctx context.Context, callIDs []string) (TraceOverlay, error) {
	out := TraceOverlay{Files: []tce.StoredFile{}, Copies: []CopyInTrace{}, Unmatched: []RecordedMessage{}}
	copies := l.store.messages(func(m Message) bool { return slices.Contains(callIDs, m.CallID) })
	if len(copies) == 0 {
		return out, nil
	}
	held, incomplete, err := l.readTraceFiles(ctx, callIDs, copies[0].Time, copies[len(copies)-1].Time)
	if err != nil {
		return TraceOverlay{}, err
	}
	out.Incomplete = incomplete
	if len(held) == 0 {
		return out, nil
	}
	recorded, unmatched := matchCopies(copies, held)
	out.Unmatched = unmatched
	for _, h := range held {
		out.Files = append(out.Files, h.stored)
	}
	for i, c := range copies {
		ct := CopyInTrace{ID: c.ID, Recorded: recorded[i]}
		if ct.Recorded == nil {
			ct.Recorded = []Recording{}
			ct.Reason = notRecorded(c)
		}
		out.Copies = append(out.Copies, ct)
	}
	return out, nil
}

// readTraceFiles reads the files of the TCE that may hold a message of
// the copies between first and last, and keeps those that hold a
// message of callIDs. Those are the files that start among the copies,
// widened by traceWindowMargin, and the files of a recording that began
// before the first copy that the Lab keeps, up to longestRecording
// earlier. It reads them the nearest first, so that the files of the
// copies come before those of copies that the Lab may have dropped. It
// says which bound stopped it, if one did.
func (l *Lab) readTraceFiles(ctx context.Context, callIDs []string, first, last time.Time) ([]heldFile, string, error) {
	refs, more, err := l.tce.traceReferences(ctx)
	if err != nil {
		return nil, "", err
	}
	var incomplete []string
	if more {
		incomplete = append(incomplete, fmt.Sprintf("The TCE keeps the files of more than %d Trace Sessions; the Lab looked at the first %d in the order of their Trace References, which is not the order in which they were made.", maxTraceSessions, maxTraceSessions))
	}
	among, to := first.Add(-traceWindowMargin), last.Add(traceWindowMargin)
	from := among.Add(-longestRecording)
	var candidates []tce.StoredFile
	for _, ref := range refs {
		files, err := l.tce.files(ctx, ref)
		if errors.Is(err, errTooLong) {
			incomplete = append(incomplete, fmt.Sprintf("The list of the files of the Trace Reference %s is longer than the %d KiB that the Lab reads of one; the Lab read none of its files.", ref, maxFileListBody>>10))
			continue
		}
		if err != nil {
			return nil, "", err
		}
		for _, f := range files {
			if !f.Start.Before(from) && !f.Start.After(to) {
				candidates = append(candidates, f)
			}
		}
	}
	before := func(f tce.StoredFile) time.Duration { return max(0, among.Sub(f.Start)) }
	slices.SortFunc(candidates, func(a, b tce.StoredFile) int {
		return cmp.Or(cmp.Compare(before(a), before(b)), a.Start.Compare(b.Start), strings.Compare(a.FileName, b.FileName))
	})

	var held []heldFile
	budget := int64(maxTraceOctets)
	for i, f := range candidates {
		if i == maxTraceFiles {
			incomplete = append(incomplete, fmt.Sprintf("%d files may hold messages of this ladder; the Lab read the %d that start nearest to its copies.", len(candidates), maxTraceFiles))
			break
		}
		ref, err := tracefile.ParseTraceReference(f.TraceReference)
		if err != nil {
			return nil, "", fmt.Errorf("the TCE lists the file %s under %q: %v", f.FileName, f.TraceReference, err)
		}
		b, err := l.tce.file(ctx, ref, f.FileName, min(tce.MaxFileSize, budget))
		if errors.Is(err, errOverBudget) {
			incomplete = append(incomplete, fmt.Sprintf("The files that may hold messages of this ladder come to more than %d MiB; the Lab read the %d that start nearest to its copies.", maxTraceOctets>>20, i))
			break
		}
		// A file that the TCE listed and no longer holds, as when the OAM
		// has deleted its job since, is no file of the TCE.
		if errors.Is(err, errGone) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		budget -= int64(len(b))
		file, err := tracefile.Decode(b)
		if err != nil {
			return nil, "", fmt.Errorf("the TCE gave the file %s, which does not read: %v", f.FileName, err)
		}
		h := heldFile{stored: f, file: file}
		for j, m := range file.Session.Messages {
			if s, err := sip.Parse(m.Raw); err == nil && slices.Contains(callIDs, s.Get("Call-ID")) {
				h.messages = append(h.messages, j)
			}
		}
		if len(h.messages) > 0 {
			held = append(held, h)
		}
	}
	return held, strings.Join(incomplete, " "), nil
}

// copyKey is what a copy and a message of a file share when the file
// holds the copy: the node, by its role, the two ends, and the octets,
// with the values of ck and ik as zeros.
type copyKey struct {
	role     string
	src, dst string
	octets   string
}

// matchCopies pairs the messages of the files with the copies, which
// are in their order of capture. Each file pairs on its own, so a copy
// that two files hold is in both. It returns, for each copy, the files
// that hold it, and the messages that pair with no copy.
func matchCopies(copies []Message, held []heldFile) ([][]Recording, []RecordedMessage) {
	byKey := map[copyKey][]int{}
	for i, c := range copies {
		if c.Protocol != ProtocolSIP {
			continue
		}
		k := copyKey{c.Node, c.Src, c.Dst, string(recorder.ZeroKeys([]byte(c.Payload)))}
		byKey[k] = append(byKey[k], i)
	}
	recorded := make([][]Recording, len(copies))
	unmatched := []RecordedMessage{}
	for _, h := range held {
		ne, known := neOfSender(h.file.SenderType)
		paired := map[int]bool{}
		for _, j := range h.messages {
			m := h.file.Session.Messages[j]
			// The node writes its own type beside its own end.
			sent := m.Initiator.Type == h.file.SenderType
			at := -1
			if known {
				for _, i := range byKey[copyKey{ne.Role, m.Initiator.Address, m.Target.Address, string(m.Raw)}] {
					if !paired[i] && sameWay(copies[i].Direction, sent) {
						at = i
						break
					}
				}
			}
			if at < 0 {
				name, _ := m.Name()
				unmatched = append(unmatched, RecordedMessage{FileName: h.stored.FileName, Index: j, Interface: m.Interface,
					Name: name, Time: m.Time.UTC(), Initiator: m.Initiator.Address, Target: m.Target.Address})
				continue
			}
			paired[at] = true
			recorded[at] = append(recorded[at], Recording{FileName: h.stored.FileName, Index: j, Interface: m.Interface})
		}
	}
	return recorded, unmatched
}

// sameWay tells whether a copy of direction d can be a message that the
// node sent (sent) or received. A copy whose direction the Lab cannot
// tell, as when both ends are addresses of the node, can be either.
func sameWay(d Direction, sent bool) bool {
	switch d {
	case DirectionSend:
		return sent
	case DirectionRecv:
		return !sent
	}
	return true
}

// notRecorded is why no file holds the copy c, where the Lab can tell
// from the copy alone, or "".
func notRecorded(c Message) string {
	ne, records := recordingNEs[c.Node]
	switch {
	case !records:
		return "Here only the S-CSCF and the P-CSCF record a trace, and another node made this copy."
	case c.Protocol == ProtocolDiameter:
		return fmt.Sprintf("TS 32.422 5.5 lists %s for the %s, and no Diameter interface.", listed(ne.Interfaces), ne.Name)
	}
	return ""
}

// listed writes interfaces as "Gm and Mw" or "Mw, Mg, Mr and Mi".
func listed(interfaces []trace.Interface) string {
	names := make([]string, len(interfaces))
	for i, in := range interfaces {
		names[i] = string(in)
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
