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

// lookupWithin bounds the DNS lookups and the store operations with
// which the S-CSCF tells the interface of a message, and those with
// which it keeps the address of an application server. Those of the
// signalling run while the hold of the request is open, which closes
// after 5 s whatever the role still has to do, and those of the writer
// hold up every message behind them. A DNS server and a store that
// answer at all answer in milliseconds; one second leaves most of the
// hold to the role and to the start of the recording.
const lookupWithin = time.Second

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
// of Config.IBCF as DNS resolves it; when it does not resolve, no
// message is told, since one with the IBCF would be taken for Mw. An
// application server is named only by the filter criteria of each user,
// in the profiles from the HSS, so no list of them exists that a lookup
// would not have to walk; instead every instance keeps in the store the
// addresses of the servers it reaches and that reach it
// (reachingApplicationServer, heardFromApplicationServer), each by its
// own key, and this reads the key of each address. Every instance thus
// tells alike, whichever of them invoked the server, and a response that
// comes to another instance than the request left from is told as well.
//
// The store keeps addresses at which a server listens alone, and one
// of them is among the peer addresses of every message with the server.
// A request that the S-CSCF sends goes to one. Its responses come from
// it: over TCP on the connection that the S-CSCF opened, and over UDP
// from the address and port that took the request, since the S-CSCF
// asks for rport (RFC 3581 4). A request that the server sends, and the
// response to it, carry the Via of the server, from whatever port of
// the moment a TCP connection that the server opened comes. Such a port
// is never kept: another node may come from it later.
//
// Its lookups take lookupWithin at most, all of them together. It
// returns false when the store or DNS fails or takes longer, as the
// recorder then counts the message.
func (s *SCSCF) recordedInterface(ctx context.Context, c sip.Capture) (trace.Interface, bool) {
	ctx, cancel := context.WithTimeout(ctx, lookupWithin)
	defer cancel()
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
// it from, and for a received request and a sent response those of the
// node that the top Via names too (viaAddresses). Over TCP the address
// of the peer is a port of the moment when the node at the other end
// opened the connection, and behind the NAT of a service address it is
// that of the node itself, so the Via counts too.
func (s *SCSCF) peerAddresses(ctx context.Context, c sip.Capture) ([]netip.AddrPort, error) {
	peers := []netip.AddrPort{unmapped(c.Source)}
	if c.Sent {
		peers[0] = unmapped(c.Destination)
	}
	if c.Message.IsRequest() == c.Sent {
		return peers, nil
	}
	named, err := s.viaAddresses(ctx, c.Message)
	if err != nil {
		return nil, err
	}
	return append(peers, named...), nil
}

// viaAddresses are the addresses at which the node that the top Via of
// m names listens, by its sent-by: an address, with the port of SIP
// when it has none, or a host name, which DNS resolves as for a
// response (RFC 3263 5).
func (s *SCSCF) viaAddresses(ctx context.Context, m *sip.Message) ([]netip.AddrPort, error) {
	v, err := sip.ParseVia(m.Get("Via"))
	if err != nil {
		return nil, err
	}
	if addr, err := netip.ParseAddr(v.Host); err == nil {
		port := v.Port
		if port == 0 {
			port = 5060
		}
		return []netip.AddrPort{netip.AddrPortFrom(addr.Unmap(), uint16(port))}, nil
	}
	targets, err := s.resolver.Locate(ctx, v.Host, v.Port, sip.Transport(v.Transport))
	if err != nil {
		return nil, err
	}
	var named []netip.AddrPort
	for _, d := range targets {
		named = append(named, unmapped(d.Addr))
	}
	return named, nil
}

func unmapped(at netip.AddrPort) netip.AddrPort {
	return netip.AddrPortFrom(at.Addr().Unmap(), at.Port())
}

// reachingApplicationServer keeps the addresses of server, the server
// name of a filter criterion, as those of an application server
// (recordedInterface), before the S-CSCF sends the request there: the
// responses of the server may come before the writer of the recorder
// sees the request go out. It looks the name up in DNS as the S-CSCF
// does to send the request, within lookupWithin, as this is the
// signalling of the request, and a failure leaves the request to fail
// there.
func (s *SCSCF) reachingApplicationServer(server sip.URI, log *slog.Logger) {
	if s.recorder == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), lookupWithin)
	defer cancel()
	targets, err := ims.Targets(ctx, s.resolver, server)
	if err != nil {
		log.Warn("trace: the address of an application server is not kept: it could not be resolved", "error", err.Error())
		return
	}
	for _, d := range targets {
		s.keepApplicationServer(ctx, unmapped(d.Addr))
	}
}

// heardFromApplicationServer keeps the addresses of the node that sent
// st as those of an application server: the request carries the URI of
// the S-CSCF on top of Route with an original dialog identifier that the
// store holds, one that the S-CSCF gave only to an application server
// (TS 24.229 5.4.3.4). It keeps the addresses that the top Via names,
// not the source of the request: over TCP that is a port of the moment.
// It runs before record, which tells the interface of the request, and
// within lookupWithin, as this is the signalling of the request.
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
	ctx, cancel := context.WithTimeout(context.Background(), lookupWithin)
	defer cancel()
	named, err := s.viaAddresses(ctx, c.Message)
	if err != nil {
		s.log.Warn("trace: the address of an application server is not kept: it could not be resolved", "error", err.Error())
		return
	}
	for _, at := range named {
		s.keepApplicationServer(ctx, at)
	}
}

func (s *SCSCF) keepApplicationServer(ctx context.Context, at netip.AddrPort) {
	key := s.peers.Key("trace-application-server", at.String())
	if err := kvjson.Write(ctx, s.peers, key, applicationServer{}, s.peerLifetime); err != nil {
		s.log.Warn("trace: the address of an application server is not kept: the store failed; a message with it may be taken for one on Mw",
			"address", at.String(), "error", err.Error())
	}
}
