package recorder

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"time"

	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The kinds of item of the recorder, after the prefix of the store and
// the name of the role (doc.go).
const (
	recordingKind = "trace-recording"
	guideKind     = "trace-guide"
	messageKind   = "trace-message"
	messagesIndex = "trace-messages"
	exportIndex   = "trace-export"
)

// name names one Trace Recording Session: the Trace Session that it
// belongs to and its Trace Recording Session Reference.
type name struct {
	TraceReference tracefile.TraceReference `json:"trace_reference"`
	Reference      uint16                   `json:"trace_recording_session_reference"`
}

// String is how the log names n: the Trace Reference and the Trace
// Recording Session Reference in hex, as the file name writes them.
func (n name) String() string { return n.TraceReference.String() + "-" + n.hex() }

func (n name) hex() string { return fmt.Sprintf("%X", n.Reference) }

// member is the member of the time index of exports that stands for n.
func (n name) member() string {
	return kvjson.Member(n.TraceReference.String(), n.hex())
}

// nameOf reads back a member of the time index of exports.
func nameOf(member string) (name, error) {
	parts := kvjson.SplitMember(member)
	if len(parts) != 2 {
		return name{}, fmt.Errorf("recorder: %q is no member of the export index", member)
	}
	ref, err := tracefile.ParseTraceReference(parts[0])
	if err != nil {
		return name{}, fmt.Errorf("recorder: %q: %w", member, err)
	}
	n, err := strconv.ParseUint(parts[1], 16, 16)
	if err != nil {
		return name{}, fmt.Errorf("recorder: %q: %w", member, err)
	}
	return name{TraceReference: ref, Reference: uint16(n)}, nil
}

// recording is the item of one Trace Recording Session. It holds a copy
// of what it needs of the parameters of its Trace Session, so that it
// goes on to its end once the Trace Session has been deactivated (TS
// 32.422 4.1.3.4).
type recording struct {
	name
	CallID string `json:"call_id"`
	// Method and CSeq are those of the request that started it, which
	// decide which messages it holds and which response ends it
	// (member.go).
	Method sip.Method `json:"method"`
	CSeq   uint32     `json:"cseq"`
	// FromTag is the tag of the From of that request, which tells the
	// CSeq numbers of its UA from those of the other (member.go).
	FromTag                        string            `json:"from_tag,omitzero"`
	TraceCollectionEntityIPAddress netip.Addr        `json:"trace_collection_entity_ip_address"`
	TraceDepth                     trace.Depth       `json:"trace_depth"`
	ListOfInterfaces               []trace.Interface `json:"list_of_interfaces"`
	// Started is when the request that started it crossed the wire, the
	// stime of the file.
	Started time.Time `json:"started"`
	// FirstMessage is the time of the message that was stored first,
	// which names the file; zero until one is stored.
	FirstMessage time.Time `json:"first_message,omitzero"`
	// Guard is when the guard timer ends it, if no response has.
	Guard time.Time `json:"guard"`
	// Retries counts the sends of its file that failed and that the
	// recorder tries again.
	Retries int `json:"retries,omitzero"`
}

// entry is one Trace Recording Session in the guide of a Call-ID: its
// item as it was written when the recording started, with the version
// that the write gave, once a response has ended it, when it ends, and
// once an instance has begun to export it, when.
//
// An exported entry stays for linger, so that a writer that comes to a
// message of the recording late counts the message as lost; the next
// write of the guide after that leaves it out.
type entry struct {
	Recording  recording `json:"recording"`
	Version    string    `json:"version"`
	EndsAt     time.Time `json:"ends_at,omitzero"`
	ExportedAt time.Time `json:"exported_at,omitzero"`
}

// guide is what the store holds for a Call-ID: the Trace Recording
// Sessions of the Call-ID that have not been exported.
type guide struct {
	Entries []entry `json:"entries"`
}

// message is one recorded message, as it crossed the wire.
type message struct {
	Sent        bool            `json:"sent"`
	Transport   sip.Transport   `json:"transport"`
	Source      netip.AddrPort  `json:"source"`
	Destination netip.AddrPort  `json:"destination"`
	Interface   trace.Interface `json:"interface"`
	Time        time.Time       `json:"time"`
	Raw         []byte          `json:"raw"`
}

func (r *Recorder) recordingKey(n name) string {
	return r.c.Key(recordingKind, n.TraceReference.String(), n.hex())
}

func (r *Recorder) guideKey(callID string) string { return r.c.Key(guideKind, callID) }

func (r *Recorder) messagesIndex(n name) string {
	return messagesIndex + ":" + n.member()
}

func (r *Recorder) messageKey(n name, element string) string {
	return r.c.Key(messageKind, n.TraceReference.String(), n.hex(), element)
}

// readGuide reads the guide of callID and its version; an empty guide
// and "" when there is none.
func (r *Recorder) readGuide(ctx context.Context, callID string) (guide, string, error) {
	var g guide
	version, err := kvjson.Read(ctx, r.c, r.guideKey(callID), &g)
	if errors.Is(err, kvstore.ErrNotFound) {
		return guide{}, "", nil
	}
	return g, version, err
}

// writeGuide writes g as the guide of callID if the guide is still at
// version, "" for none, without the entries exported more than linger
// ago, and removes it when that leaves nothing. It returns
// kvstore.ErrConflict when another write came first.
func (r *Recorder) writeGuide(ctx context.Context, callID, version string, g guide) (string, error) {
	g.Entries = slices.DeleteFunc(slices.Clone(g.Entries), func(e entry) bool {
		return !e.ExportedAt.IsZero() && time.Since(e.ExportedAt) > r.t.linger
	})
	if len(g.Entries) == 0 {
		if version == "" {
			return "", nil
		}
		return "", r.c.RemoveIf(ctx, r.guideKey(callID), version)
	}
	return kvjson.CompareAndSwap(ctx, r.c, r.guideKey(callID), version, g, r.keep())
}

// changeGuide reads the guide of callID, lets change change it, and
// writes it back if no other write came in between, reading it again
// otherwise. change returns false to leave the guide as it is.
func (r *Recorder) changeGuide(ctx context.Context, callID string, change func(*guide) bool) error {
	for range maxAttempts {
		g, version, err := r.readGuide(ctx, callID)
		if err != nil {
			return err
		}
		if !change(&g) {
			return nil
		}
		_, err = r.writeGuide(ctx, callID, version, g)
		if !errors.Is(err, kvstore.ErrConflict) {
			return err
		}
	}
	return kvjson.ErrGaveUp
}

// index is where the guide holds n, or -1.
func (g guide) index(n name) int {
	return slices.IndexFunc(g.Entries, func(e entry) bool { return e.Recording.name == n })
}
