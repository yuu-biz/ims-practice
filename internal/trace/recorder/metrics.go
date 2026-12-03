package recorder

import (
	"github.com/yuu-biz/ims-practice/internal/metrics"
)

// Why a message is lost to the recordings, the values of the reason
// label.
const (
	lostQueueFull    = "queue_full"
	lostStore        = "store"
	lostUnclassified = "unclassified"
	lostHoldExpired  = "hold_expired"
	lostHoldFull     = "hold_full"
	lostLate         = "late"
)

// The values of the reply label of a send that failed: the class of the
// FTP reply that refused it (RFC 959 4.2), unexpected for a reply of
// another class where another one was due, such as a 3xx in place of
// 226, or none when no reply came, because the TCE could not be reached
// or did not answer in time.
const (
	replyTransient  = "4xx"
	replyPermanent  = "5xx"
	replyUnexpected = "unexpected"
	replyNone       = "none"
)

// measures are what the recorders of a node count, by role. The
// recorders of an S-CSCF and a P-CSCF in one node share them.
type measures struct {
	started, recorded, sent, usedUp *metrics.Counter
	holdsNotOpened                  *metrics.Counter
	lostMessages, failed            *metrics.Counter
}

var roles = metrics.Label{Name: "role", Values: []string{"pcscf", "scscf"}}

func newMeasures(reg *metrics.Registry) (*measures, error) {
	m := &measures{}
	var err error
	if m.started, err = reg.NewCounter("ims_trace_recordings_started_total",
		"Trace Recording Sessions that the node started (TS 32.422 5.1).", roles); err != nil {
		return nil, err
	}
	if m.recorded, err = reg.NewCounter("ims_trace_messages_recorded_total",
		"Messages that the node stored in a Trace Recording Session, once for each recording that takes the message.", roles); err != nil {
		return nil, err
	}
	if m.lostMessages, err = reg.NewCounter("ims_trace_messages_lost_total",
		"Messages that no recording got, by why: the queue of the writer was full, the store failed (a recording that did not start counts its request here), the interface of the message could not be told, the request never reached the role and its hold ran out, the hold of its Call-ID kept as many messages as it may, or the writer came to it after its recording had been exported.",
		roles, metrics.Label{Name: "reason", Values: []string{lostQueueFull, lostStore, lostUnclassified, lostHoldExpired, lostHoldFull, lostLate}}); err != nil {
		return nil, err
	}
	if m.sent, err = reg.NewCounter("ims_trace_files_sent_total",
		"Trace files that the Trace Collection Entity took (226 to STOR).", roles); err != nil {
		return nil, err
	}
	if m.failed, err = reg.NewCounter("ims_trace_file_sends_failed_total",
		"Sends of a trace file that failed, by the class of the FTP reply that refused it, unexpected for a 1xx, 2xx or 3xx where another reply was due, or none when no reply came; a 5xx is not sent again, the others are.",
		roles, metrics.Label{Name: "reply", Values: []string{replyTransient, replyPermanent, replyUnexpected, replyNone}}); err != nil {
		return nil, err
	}
	if m.usedUp, err = reg.NewCounter("ims_trace_recordings_used_up_total",
		"Trace Recording Sessions that did not start because the Trace Session had given out every Trace Recording Session Reference (TS 32.422 5.7).", roles); err != nil {
		return nil, err
	}
	if m.holdsNotOpened, err = reg.NewCounter("ims_trace_holds_not_opened_total",
		"Requests that may start a recording and opened no hold, since as many holds were open as the node keeps; the messages of their Call-ID went to the writer without waiting for the role.", roles); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *measures) lost(role, reason string) { m.lostMessages.Inc(role, reason) }
