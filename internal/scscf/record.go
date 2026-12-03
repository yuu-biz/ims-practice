package scscf

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"slices"
	"time"

	"github.com/yuu-biz/ims-practice/internal/ims"
	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/trace/recorder"
)

// This file holds what the S-CSCF tells its recorder of a subscriber
// trace (internal/trace/recorder): whom it serves each request without
// a To tag for, and which interface a message crossed.

// The interfaces of the S-CSCF that a trace leaves out, ISC to an
// application server and Mx to an IBCF (TS 23.002): TS 32.422 5.5 lists
// Mw, Mg, Mr and Mi for the S-CSCF, so no Trace Session names these and
// no recording takes a message on them. The S-CSCF still tells them
// apart, so that such a message is not taken for one on Mw.
const (
	isc trace.Interface = "ISC"
	mx  trace.Interface = "Mx"
)

// applicationServerMargin is how long beyond the guard timer of a
// recording the S-CSCF keeps an address of an application server: the
// T4 that a recording takes messages after its end, and the wait of a
// message in the queue of the writer, with room to spare.
const applicationServerMargin = time.Minute

// applicationServer is the item that names an address as that of an
// application server, under the key trace-application-server:<address>
// beside the recordings. Its being there is all it says.
type applicationServer struct{}

// startRecorder starts the recorder of cfg.Recording, with the Trace
// Sessions and the metrics of the S-CSCF; none without both.
func (s *SCSCF) startRecorder() error {
	if s.cfg.Recording == nil || s.cfg.TraceSessions == nil {
		return nil
	}
	rc := *s.cfg.Recording
	rc.NE, rc.Sessions, rc.Interface = trace.SCSCF, s.cfg.TraceSessions, s.recordedInterface
	rc.Metrics, rc.Log = s.cfg.Metrics, s.log
	guard := rc.Guard
	if guard == 0 {
		guard = recorder.DefaultGuard
	}
	s.peers = kvjson.New(rc.Store, rc.KV, role)
	s.peerLifetime = guard + applicationServerMargin
	r, err := recorder.New(rc)
	if err != nil {
		return err
	}
	s.recorder = r
	return nil
}

// TraceObserver is the observer that the transport of the S-CSCF hands
// every message to, so that the recorder sees them; nil when the S-CSCF
// records nothing.
func (s *SCSCF) TraceObserver() sip.Observer {
	if s.recorder == nil {
		return nil
	}
	return s.recorder.Observer()
}

// record hands the recorder a request without a To tag of st, with the
// public user identities that the S-CSCF serves it for: none when it
// answers the request before it knows them. The S-CSCF calls it on
// every path of such a request, before it sends anything for it.
func (s *SCSCF) record(st *sip.ServerTransaction, served ...string) {
	if s.recorder == nil || ims.IsInDialog(st.Request) {
		return
	}
	if c, ok := st.Received(); ok {
		s.recorder.Begin(c, served)
	}
}

// recordedInterface tells the interface that the message of c crossed
// by the kind of the node at its other end: Mx when the node is the IBCF
// of the configuration, ISC when it is an application server, and Mw
// otherwise, since every other SIP peer of an S-CSCF is a CSCF; a UE
// never talks to an S-CSCF. This S-CSCF has neither an MRFC, a BGCF nor
// an MGCF to reach, so Mr, Mi and Mg do not arise.
//
// The node is named by addresses (peerAddresses). The IBCF is the host
// of Config.IBCF as DNS resolves it. An application server is named only
// by the filter criteria of each user, in the profiles from the HSS, so
// no list of them exists that a lookup would not have to walk; instead
// every instance keeps in the store the addresses of the servers it
// reaches and that reach it (reachingApplicationServer,
// heardFromApplicationServer), each by its own key, and this reads the
// key of each address. Every instance thus tells alike, whichever of
// them invoked the server, and a response that comes to another
// instance than the request left from is told as well.
//
// It returns false when the store or DNS fails, as the recorder then
// counts the message.
func (s *SCSCF) recordedInterface(ctx context.Context, c sip.Capture) (trace.Interface, bool) {
	peers, err := s.peerAddresses(ctx, c)
	if err != nil {
		s.log.Warn("trace: the interface of a message is not known: the node at the other end could not be resolved", "error", err.Error())
		return "", false
	}
	if s.cfg.IBCF.Host != "" {
		ibcf, err := ims.Targets(ctx, s.resolver, s.cfg.IBCF)
		if err != nil {
			s.log.Warn("trace: the interface of a message is not known: the IBCF could not be resolved", "ibcf", s.cfg.IBCF.String(), "error", err.Error())
			return "", false
		}
		if slices.ContainsFunc(peers, func(at netip.AddrPort) bool {
			return slices.ContainsFunc(ibcf, func(d sip.Destination) bool { return unmapped(d.Addr) == at })
		}) {
			return mx, true
		}
	}
	for _, at := range peers {
		var as applicationServer
		_, err := kvjson.Read(ctx, s.peers, s.peers.Key("trace-application-server", at.String()), &as)
		switch {
		case err == nil:
			return isc, true
		case !errors.Is(err, kvstore.ErrNotFound):
			s.log.Warn("trace: the interface of a message is not known: the store failed", "toward", at.String(), "error", err.Error())
			return "", false
		}
	}
	return trace.Mw, true
}

// peerAddresses are the addresses of the node at the other end of the
// message of c: the address that the transport sent it to or received
// it from, and for a received request and a sent response the address
// of the node that the top Via names too, by its sent-by: an address,
// with the port of SIP when it has none, or a host name, which DNS
// resolves as for a response (RFC 3263 5). Over
// TCP the address of the peer is a port of the moment when the node at
// the other end opened the connection, and behind the NAT of a service
// address it is that of the node itself, so the Via counts too.
func (s *SCSCF) peerAddresses(ctx context.Context, c sip.Capture) ([]netip.AddrPort, error) {
	peers := []netip.AddrPort{unmapped(c.Source)}
	if c.Sent {
		peers[0] = unmapped(c.Destination)
	}
	m := c.Message
	if m.IsRequest() == c.Sent {
		return peers, nil
	}
	v, err := sip.ParseVia(m.Get("Via"))
	if err != nil {
		return nil, err
	}
	if addr, err := netip.ParseAddr(v.Host); err == nil {
		port := v.Port
		if port == 0 {
			port = 5060
		}
		return append(peers, netip.AddrPortFrom(addr.Unmap(), uint16(port))), nil
	}
	targets, err := s.resolver.Locate(ctx, v.Host, v.Port, sip.Transport(v.Transport))
	if err != nil {
		return nil, err
	}
	for _, d := range targets {
		peers = append(peers, unmapped(d.Addr))
	}
	return peers, nil
}

func unmapped(at netip.AddrPort) netip.AddrPort {
	return netip.AddrPortFrom(at.Addr().Unmap(), at.Port())
}

// reachingApplicationServer keeps the addresses of server, the server
// name of a filter criterion, as those of an application server
// (recordedInterface), before the S-CSCF sends the request there: the
// responses of the server may come before the writer of the recorder
// sees the request go out. It looks the name up in DNS as the S-CSCF
// does to send the request, and a failure leaves the request to fail
// there.
func (s *SCSCF) reachingApplicationServer(server sip.URI, log *slog.Logger) {
	if s.recorder == nil {
		return
	}
	targets, err := ims.Targets(context.Background(), s.resolver, server)
	if err != nil {
		log.Warn("trace: the address of an application server is not kept: it could not be resolved", "error", err.Error())
		return
	}
	for _, d := range targets {
		s.keepApplicationServer(unmapped(d.Addr))
	}
}

// heardFromApplicationServer keeps the addresses of the node that sent
// st as those of an application server: the request carries the URI of
// the S-CSCF on top of Route with an original dialog identifier that the
// store holds, one that the S-CSCF gave only to an application server
// (TS 24.229 5.4.3.4). It runs before record, which tells the interface
// of the request.
//
// The parameter "orig" does not tell an application server: an I-CSCF,
// and an IBCF at the entry of the network, put it on the URI of the
// S-CSCF too (TS 24.229 5.3.2.1A, 7.2A.6.3).
func (s *SCSCF) heardFromApplicationServer(st *sip.ServerTransaction) {
	if s.recorder == nil {
		return
	}
	c, ok := st.Received()
	if !ok {
		return
	}
	peers, err := s.peerAddresses(context.Background(), c)
	if err != nil {
		s.log.Warn("trace: the address of an application server is not kept: it could not be resolved", "error", err.Error())
		return
	}
	for _, at := range peers {
		s.keepApplicationServer(at)
	}
}

func (s *SCSCF) keepApplicationServer(at netip.AddrPort) {
	key := s.peers.Key("trace-application-server", at.String())
	if err := kvjson.Write(context.Background(), s.peers, key, applicationServer{}, s.peerLifetime); err != nil {
		s.log.Warn("trace: the address of an application server is not kept: the store failed; a message with it may be taken for one on Mw",
			"address", at.String(), "error", err.Error())
	}
}
