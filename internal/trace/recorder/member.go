package recorder

import (
	"slices"
	"time"

	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/trace"
)

// facts are what decide which Trace Recording Sessions of its Call-ID
// take a message, and whether the message ends one. They come from the
// message and its capture alone, so that every instance decides alike
// whatever it holds and however far behind its writer is.
type facts struct {
	callID string
	cseq   sip.CSeq
	// fromTag is the tag of From, which tells whose CSeq numbers cseq
	// counts in: each UA of a dialog numbers its own requests (RFC 3261
	// 12), and a response carries the From of its request.
	fromTag string
	// starting is a request without a To tag that the node received,
	// other than ACK and CANCEL: one that may start a recording, which
	// the role hands to Begin.
	starting bool
	// final is a final response, the kind of message that ends a
	// recording, and sent tells that the node sent it.
	final  bool
	sent   bool
	status int
	time   time.Time
	iface  trace.Interface
}

// factsOf reads the facts of the message of c but its interface, which
// the role tells only when a recording may take the message (classify);
// false when it has no Call-ID or no CSeq to place it by.
func factsOf(c sip.Capture) (facts, bool) {
	m := c.Message
	callID := m.Get("Call-ID")
	cseq, err := sip.ParseCSeq(m.Get("CSeq"))
	if callID == "" || err != nil {
		return facts{}, false
	}
	from, _ := sip.ParseNameAddr(m.Get("From"))
	fromTag, _ := from.Params.Get("tag")
	return facts{
		callID:   callID,
		cseq:     cseq,
		fromTag:  fromTag,
		starting: mayStart(c),
		final:    !m.IsRequest() && m.StatusCode >= 200,
		sent:     c.Sent,
		status:   m.StatusCode,
		time:     c.Time,
	}, true
}

// mayStart reports whether c is of a request that may start a
// recording: one without a To tag that the node received, other than
// ACK and CANCEL. The stack answers a CANCEL itself and an ACK never
// takes the path of a request through the role, so neither reaches the
// role, and neither starts anything.
func mayStart(c sip.Capture) bool {
	m := c.Message
	if c.Sent || !m.IsRequest() || m.Method == sip.ACK || m.Method == sip.CANCEL {
		return false
	}
	to, err := sip.ParseNameAddr(m.Get("To"))
	if err != nil {
		return true
	}
	_, tagged := to.Params.Get("tag")
	return !tagged
}

// takes reports whether the Trace Recording Session of e takes a message
// with f, e being one of the entries of g: whether the message belongs
// to it (belongs), on an interface that it records.
func (g guide) takes(e entry, f facts) bool {
	return slices.Contains(e.Recording.ListOfInterfaces, f.iface) && g.belongsTo(e, f)
}

// belongs reports whether a message with f belongs to any recording of
// g, live or exported: only then does the role have to tell its
// interface.
func (g guide) belongs(f facts) bool {
	return slices.ContainsFunc(g.Entries, func(e entry) bool { return g.belongsTo(e, f) })
}

// belongsTo reports whether a message with f is of the Trace Recording
// Session of e, whatever interface it crossed: it came at or after the
// request that started the recording, not after its end, and its CSeq
// belongs to it (cseqTakes). The interfaces decide only which of its
// messages a recording holds, so a final response that ends a recording
// ends it on an interface that the recording leaves out too.
//
// A copy of the request that started the recording belongs to it
// whenever it came: another instance may have received one before the
// copy that started the recording, and lost the start to it.
func (g guide) belongsTo(e entry, f facts) bool {
	switch {
	case !e.EndsAt.IsZero() && f.time.After(e.EndsAt):
		return false
	case f.time.Before(e.Recording.Started) && !f.starting:
		return false
	}
	return g.cseqTakes(e, f)
}

// cseqTakes is the part of belongsTo that the CSeq of the message decides.
// A CSeq is that of the request that started a recording only with the
// From tag of that request: the other UA of the dialog counts its own
// requests (RFC 3261 12), and a re-INVITE of the callee may have the
// number of the INVITE of the caller.
//
// A request that may start a recording goes to one that a request of
// its method and CSeq number started, and to no other: a second REGISTER
// of a registration comes with the next CSeq number, and starts a
// recording of its own.
//
// A recording that a request other than INVITE started is one
// transaction: the messages of its CSeq number and method, and the
// CANCEL of that number with its response.
//
// SIMPLIFIED: TS 32.421 5.1, TS 24.229 4.8.2. At depth Maximum the trace
// takes every signalling message, and the maximum of 4.8.2 every request
// and response of the dialog. A recording that SUBSCRIBE or REFER
// started holds its transaction alone, and none of the requests of the
// dialog it creates, such as the NOTIFYs: to tell when that dialog ends,
// the recorder would need the state of the subscription.
//
// Of the recordings that INVITEs of one Trace Session started on the
// Call-ID, an INVITE, ACK or CANCEL goes to the one that an INVITE of
// its CSeq number started, and when there is none, as for a re-INVITE,
// to the newest. Every other message goes to the newest.
func (g guide) cseqTakes(e entry, f facts) bool {
	rec, cs := e.Recording, f.cseq
	if f.starting {
		return cs.Method == rec.Method && rec.numbers(f)
	}
	if rec.Method != sip.INVITE {
		return rec.numbers(f) && (cs.Method == rec.Method || cs.Method == sip.CANCEL)
	}
	if cs.Method == sip.INVITE || cs.Method == sip.ACK || cs.Method == sip.CANCEL {
		if rec.numbers(f) {
			return true
		}
		if slices.ContainsFunc(g.invites(rec), func(o entry) bool { return o.Recording.numbers(f) }) {
			return false
		}
	}
	return g.newestInvite(rec) == rec.name
}

// numbers reports whether the CSeq number of f is that of the request
// that started rec, in the numbers of the same UA.
func (rec recording) numbers(f facts) bool {
	return f.cseq.Number == rec.CSeq && f.fromTag == rec.FromTag
}

// invites are the entries of the recordings that INVITEs of the Trace
// Session of rec started.
func (g guide) invites(rec recording) []entry {
	var es []entry
	for _, e := range g.Entries {
		if e.Recording.TraceReference == rec.TraceReference && e.Recording.Method == sip.INVITE {
			es = append(es, e)
		}
	}
	return es
}

// newestInvite names the recording that the latest INVITE of the Trace
// Session of rec started. Two that started at the same moment are told
// apart by their Trace Recording Session Reference.
func (g guide) newestInvite(rec recording) name {
	newest := rec
	for _, e := range g.invites(rec) {
		o := e.Recording
		if o.Started.After(newest.Started) || (o.Started.Equal(newest.Started) && o.Reference > newest.Reference) {
			newest = o
		}
	}
	return newest.name
}

// ends reports whether a message with f, which belongs to the recording
// rec, ends it. A recording that an INVITE started ends with the final
// response to a BYE, which the node sends or, when it releases the call
// itself, receives; or with a final response other than 2xx to the
// INVITE that started it: a refused re-INVITE does not end it, nor does
// the 2xx that sets the session up. Any other recording ends with the
// final response to the request that started it. Only a response that
// the node sends counts but for a BYE, so a 4xx that a fork receives
// ends nothing.
func ends(rec recording, f facts) bool {
	if !f.final {
		return false
	}
	cs := f.cseq
	if rec.Method == sip.INVITE && cs.Method == sip.BYE {
		return true
	}
	if !f.sent {
		return false
	}
	if rec.Method == sip.INVITE {
		return cs.Method == sip.INVITE && rec.numbers(f) && f.status >= 300
	}
	return cs.Method == rec.Method && rec.numbers(f)
}
