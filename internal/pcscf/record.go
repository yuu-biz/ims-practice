package pcscf

import (
	"context"
	"net/netip"
	"slices"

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
// it is a port of the moment, which is why the Via counts too: a node
// of the network that opened the connection names its listening port
// there. The port does not tell either: the protected server port
// carries Mw too, the REGISTER and its responses to the I-CSCF.
//
// The recorder asks on its writer or in Begin, where the P-CSCF may
// wait for the store. A UE that registered through another instance of
// the P-CSCF, as is usual with several, has its association in the
// store and not in what this one holds (admissions), so a node at the
// other end that admissions does not know is looked up in the store by
// its address, the key of an association, which is what screen does for
// a request of such a UE; one found there stays in admissions.
//
// This rests on how the screen of the P-CSCF tells the UEs from the
// network, with both on one address and port (screen): a request from a
// UE that the screen discards before the UE has an association counts
// as Mw.
func (p *PCSCF) recordedInterface(_ context.Context, c sip.Capture) (trace.Interface, bool) {
	m := c.Message
	// The top Via names the node at the other end for these.
	viaNamesPeer := m.IsRequest() != c.Sent
	if cseq, err := sip.ParseCSeq(m.Get("CSeq")); err == nil && cseq.Method == sip.REGISTER && viaNamesPeer {
		return trace.Gm, true
	}
	ends := []netip.AddrPort{c.Source}
	if c.Sent {
		ends[0] = c.Destination
	}
	if viaNamesPeer {
		if v, err := sip.ParseVia(m.Get("Via")); err == nil {
			if sentBy, err := netip.ParseAddrPort(v.SentBy()); err == nil {
				ends = append(ends, netip.AddrPortFrom(sentBy.Addr().Unmap(), sentBy.Port()))
			}
		}
	}
	if slices.ContainsFunc(ends, p.admissions.isSource) {
		return trace.Gm, true
	}
	for _, at := range ends {
		source := sip.Destination{Transport: sip.UDP, Addr: at}
		err := p.admissions.lookUp("source "+source.String(), func() (Association, bool, error) {
			return p.store.Association(context.Background(), source)
		})
		if err != nil {
			p.log.Warn("trace: the interface of a message is not known: the store failed", "toward", at.String(), "error", err.Error())
			return "", false
		}
		if p.admissions.isSource(at) {
			return trace.Gm, true
		}
	}
	return trace.Mw, true
}
