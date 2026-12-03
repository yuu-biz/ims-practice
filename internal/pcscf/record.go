package pcscf

import (
	"net/netip"

	"github.com/yuu-biz/ims-practice/internal/ims"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/trace/recorder"
)

// This file holds what the P-CSCF tells its recorder of a subscriber
// trace (internal/trace/recorder): whom it serves each request without
// a To tag for, and whether a message crossed Gm or Mw.

// startRecorder starts the recorder of cfg.Recording, with the Trace
// Sessions and the metrics of the P-CSCF; none without both.
func (p *PCSCF) startRecorder() error {
	if p.cfg.Recording == nil || p.cfg.TraceSessions == nil {
		return nil
	}
	rc := *p.cfg.Recording
	rc.NE, rc.Sessions, rc.Interface = trace.PCSCF, p.cfg.TraceSessions, p.recordedInterface
	rc.Metrics, rc.Log = p.cfg.Metrics, p.log
	r, err := recorder.New(rc)
	if err != nil {
		return err
	}
	p.recorder = r
	return nil
}

// TraceObserver is the observer that the transports of both ports of
// the P-CSCF hand every message to, so that the recorder sees them; nil
// when the P-CSCF records nothing.
func (p *PCSCF) TraceObserver() sip.Observer {
	if p.recorder == nil {
		return nil
	}
	return p.recorder.Observer()
}

// record hands the recorder a request without a To tag of st, with the
// public user identities that the P-CSCF serves it for: none when it
// answers the request before it knows them. The P-CSCF calls it on
// every path of such a request, before it sends anything for it.
func (p *PCSCF) record(st *sip.ServerTransaction, served ...string) {
	if p.recorder == nil || ims.IsInDialog(st.Request) {
		return
	}
	if c, ok := st.Received(); ok {
		p.recorder.Begin(c, served)
	}
}

// recordTerminating is record for a request towards the UE, which the
// P-CSCF serves for the user that its P-Called-Party-ID names. Without
// one the request starts no recording: the
// identities of the IP association of the UE would stand for the
// implicit registration set of the user, which is more than the request
// is for. It still joins the recordings of its Call-ID, and is counted.
func (p *PCSCF) recordTerminating(st *sip.ServerTransaction) {
	if p.recorder == nil || ims.IsInDialog(st.Request) {
		return
	}
	called, err := sip.ParseNameAddr(st.Request.Get("P-Called-Party-ID"))
	if err != nil || called.URI == "" {
		p.measurements.withoutCalledParty.Inc(role)
		p.record(st)
		return
	}
	p.record(st, called.URI)
}

// recordedInterface tells the interface that the message of c crossed,
// Gm or Mw, by the node at its other end: the sent-by of the top Via
// for a request that the P-CSCF received and for a response that it
// sent, and the address at the other end for the rest. A node that is
// the source of an IP association is a UE, which makes the message Gm,
// and so does every message of a REGISTER transaction from the UE, which
// there is no association for yet. Any other node is in the network.
//
// The address at the other end counts for a received request and a sent
// response too, since that is where a UE behind NAT sends from. Over TCP
// it is a port of the moment, which is why the Via comes first: a node
// of the network that opened the connection names its listening port
// there. The port does not tell either: the protected server port
// carries Mw too, the REGISTER and its responses to the I-CSCF.
//
// This rests on how the screen of the P-CSCF tells the UEs from the
// network, with both on one address and port (screen): a request from a
// UE that the screen discards before the UE has an association counts
// as Mw. So do the messages of a UE whose association this instance has
// never read, as when another instance registered it.
func (p *PCSCF) recordedInterface(c sip.Capture) (trace.Interface, bool) {
	m := c.Message
	toward := c.Source
	if c.Sent {
		toward = c.Destination
	}
	// The top Via names the node at the other end for these.
	viaNamesPeer := m.IsRequest() != c.Sent
	if cseq, err := sip.ParseCSeq(m.Get("CSeq")); err == nil && cseq.Method == sip.REGISTER && viaNamesPeer {
		return trace.Gm, true
	}
	if p.admissions.isSource(toward) {
		return trace.Gm, true
	}
	if viaNamesPeer {
		if v, err := sip.ParseVia(m.Get("Via")); err == nil {
			if sentBy, err := netip.ParseAddrPort(v.SentBy()); err == nil && p.admissions.isSource(netip.AddrPortFrom(sentBy.Addr().Unmap(), sentBy.Port())) {
				return trace.Gm, true
			}
		}
	}
	return trace.Mw, true
}
