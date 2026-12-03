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
)

// The values of the reply label of a send that failed: the class of the
// FTP reply that refused it (RFC 959 4.2), or none when no reply came,
// because the TCE could not be reached or did not answer in time.
const (
	replyTransient = "4xx"
	replyPermanent = "5xx"
	replyNone      = "none"
)

// measures are what the recorders of a node count, by role. The
// recorders of an S-CSCF and a P-CSCF in one node share them.
type measures struct {
	started, recorded, sent, usedUp *metrics.Counter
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
		"Messages that no recording got, by why: the queue of the writer was full, the store failed (a recording that did not start counts its request here), the interface of the message could not be told, or the request never reached the role and its hold ran out.",
		roles, metrics.Label{Name: "reason", Values: []string{lostQueueFull, lostStore, lostUnclassified, lostHoldExpired}}); err != nil {
		return nil, err
	}
	if m.sent, err = reg.NewCounter("ims_trace_files_sent_total",
		"Trace files that the Trace Collection Entity took (226 to STOR).", roles); err != nil {
		return nil, err
	}
	if m.failed, err = reg.NewCounter("ims_trace_file_sends_failed_total",
		"Sends of a trace file that failed, by the class of the FTP reply that refused it, or none when no reply came; a 4xx or none is sent again, a 5xx is not.",
		roles, metrics.Label{Name: "reply", Values: []string{replyTransient, replyPermanent, replyNone}}); err != nil {
		return nil, err
	}
	if m.usedUp, err = reg.NewCounter("ims_trace_recordings_used_up_total",
		"Trace Recording Sessions that did not start because the Trace Session had given out every Trace Recording Session Reference (TS 32.422 5.7).", roles); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *measures) lost(role, reason string) { m.lostMessages.Inc(role, reason) }
