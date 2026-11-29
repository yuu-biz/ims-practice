package diameter

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/dict"
)

// Timers are the durations behind SetTimer.
type Timers struct {
	// Watchdog is Tw before jitter, Twinit in RFC 3539 3.4.1 [1]. It
	// also bounds a connection attempt, as RFC 3539 3.4.1 [5] allows.
	Watchdog time.Duration
	// WatchdogJitter spreads each Tw evenly over Watchdog plus or minus
	// this much. RFC 3539 3.4.1 [1] uses 2 seconds.
	WatchdogJitter time.Duration
	// Reconnect is Tc (RFC 6733 2.1 and 12).
	Reconnect time.Duration
	// Answer bounds the wait for the CER on a new connection, for a CEA,
	// for a DPA, and for the peer to disconnect after a DPA, and the wait
	// for the answer to an application request that carries no timeout of
	// its own (WithAnswerTimeout). RFC 6733 5.6.2 leaves this timer to the
	// application.
	Answer time.Duration
}

// PeerConfig is a peer that this node connects to.
type PeerConfig struct {
	Address    string // host:port
	OriginHost string // the Origin-Host the peer must send in its CEA
}

// Handler answers a request that a peer sent to this node, such as a
// UAR arriving at the HSS. It runs on its own goroutine and must return
// an answer; RFC 6733 6.2 requires one for every request.
type Handler func(request *diam.Message) *diam.Message

// Capture is one message as it went out on, or came in on, a
// connection.
type Capture struct {
	Sent        bool // false for a received message
	Source      netip.AddrPort
	Destination netip.AddrPort
	Message     *diam.Message
}

// Observer sees every message that a node sends or receives, for
// example to copy it to a HEP collector. It runs on the
// goroutine of the connection, so it must not block.
type Observer func(Capture)

// Node is one Diameter node: its identity, its timers, its handler for
// incoming requests, and the End-to-End Identifiers and Session-Ids
// shared by all of its connections.
type Node struct {
	identity Identity
	// applications are the Application-Ids that the node advertises in
	// its CER and CEA, and that a peer must share (RFC 6733 5.3).
	applications []uint32
	timers       Timers
	log          *slog.Logger
	handler      Handler
	observe      Observer // nil when nothing observes
	// followUps holds, by request, what AfterAnswer asked to run once the
	// request's answer is on its way.
	followUps sync.Map // *diam.Message -> func()
	// receivedFrom holds, by request, the Origin-Host of the CER of the
	// peer that the request came from, while the handler answers it
	// (ReceivedFrom).
	receivedFrom sync.Map // *diam.Message -> string
	// forwarding holds the requests that Forward is sending on, which
	// keep the End-to-End Identifier they came with.
	forwarding sync.Map // *diam.Message -> struct{}
	endToEnd   atomic.Uint32
	// sessionHigh and sessionLow are the two counters of a Session-Id
	// (RFC 6733 8.8).
	sessionHigh uint32
	sessionLow  atomic.Uint32
}

// NewNode makes a node that supports the given applications, such as
// ApplicationIDCx.
func NewNode(identity Identity, applications []uint32, timers Timers, log *slog.Logger) *Node {
	n := &Node{identity: identity, applications: slices.Clone(applications), timers: timers, log: log}
	// RFC 6733 3: the high-order 12 bits come from the current time and
	// the low-order 20 bits are random, so identifiers stay unique across
	// restarts.
	n.endToEnd.Store(uint32(time.Now().Unix())<<20 | rand.Uint32()&0xfffff)
	// RFC 6733 8.8 suggests the boot time for the high 32 bits, so that
	// Session-Ids stay unique across restarts.
	n.sessionHigh = uint32(time.Now().Unix())
	return n
}

// relays says whether the node is a relay agent, which advertises the
// Relay Application Id (RFC 6733 2.4).
func (n *Node) relays() bool { return slices.Contains(n.applications, ApplicationIDRelay) }

// Handle sets the handler for requests from peers. Call it before
// Listen and Connect. Without a handler every request is answered with
// DIAMETER_COMMAND_UNSUPPORTED.
func (n *Node) Handle(h Handler) { n.handler = h }

// AfterAnswer runs f once the answer to request has been written to its
// connection, so that whatever f sends goes out after that answer, on
// the same connection or on another one to another peer. A
// handler calls it for the request it is answering: an AF, for example,
// must answer an ASR before it ends the session with an STR (TS 29.214
// 4.4.6.1). f runs on the handler's goroutine and may wait for answers.
// One f per request: a second call for the same request replaces the
// first. f runs once the connection has written the answer, and also
// when the connection closed before that, so a counter that f brings
// down is never left standing.
func (n *Node) AfterAnswer(request *diam.Message, f func()) { n.followUps.Store(request, f) }

// ReceivedFrom is the peer that request came from, while a handler of
// this node answers it: the Origin-Host that the peer sent in the
// Capabilities Exchange of its connection, which an agent that sends the
// request on records in Route-Record (RFC 6733 6.1.9, 6.7.1). It is ""
// for a request that did not come over a connection of this node.
func (n *Node) ReceivedFrom(request *diam.Message) string {
	host, _ := n.receivedFrom.Load(request)
	s, _ := host.(string)
	return s
}

// Observe sets the observer of every message on every connection. Call
// it before Listen and Connect.
func (n *Node) Observe(o Observer) { n.observe = o }

// Identity is how this node names itself in its messages.
func (n *Node) Identity() Identity { return n.identity }

// NewSessionID returns a new Session-Id in the format of RFC 6733 8.8:
// <DiameterIdentity>;<high 32 bits>;<low 32 bits>.
func (n *Node) NewSessionID() string {
	return fmt.Sprintf("%s;%d;%d", n.identity.OriginHost, n.sessionHigh, n.sessionLow.Add(1))
}

// errNotSent is carried by every error of a request that never reached
// a connection, whatever kept it from one. Nothing of such a request
// went out, so there is no transmitted request to count
// (measurements.go), and the next peer of a group gets a first attempt
// rather than a retransmission. A new way for a request not to reach a
// connection wraps this one too.
var errNotSent = errors.New("the request did not reach the connection")

// ErrPeerUnavailable means the connection to the peer is not open, or
// is SUSPECT, so the request was not sent.
var ErrPeerUnavailable = fmt.Errorf("diameter: peer is not available, so %w", errNotSent)

// errConnectionClosed means the connection closed before the answer
// arrived.
var errConnectionClosed = errors.New("diameter: connection closed before the answer arrived")

// outgoing is an application message on its way to the loop. A request
// carries the channel its answer goes to. An answer carries the
// connection its request came on, so it is never sent on a newer one.
type outgoing struct {
	message *diam.Message
	answer  chan answerResult // requests only
	gen     uint64            // answers only
	// hopByHop is what the loop gave a request it sent. Only the loop
	// reads and writes it.
	hopByHop uint32
	// written, for an answer, is closed once the loop has written the
	// answer to its connection, or has dropped it (Node.AfterAnswer).
	written chan struct{}
}

func (o *outgoing) isRequest() bool { return o.answer != nil }

// settled tells whoever waits on written that the loop is done with the
// answer. Only the loop calls it, once per answer.
func (o *outgoing) settled() {
	if o.written != nil {
		close(o.written)
	}
}

type answerResult struct {
	message *diam.Message
	err     error
}

// Peer runs the state machine for one peer in its own goroutine.
type Peer struct {
	node     *Node
	address  string // initiator only
	host     string // the peer's Origin-Host
	log      *slog.Logger
	inbox    chan input
	outbox   chan *outgoing
	stop     chan struct{}
	stopOnce sync.Once
	done     chan struct{}
	// abandoned holds the requests whose caller stopped waiting, for the
	// loop to forget, and abandonedReady tells the loop that it holds
	// some. A caller adds to it without waiting for the loop, which may
	// be stuck in a write to a peer that stopped reading.
	abandonedMu    sync.Mutex
	abandoned      []*outgoing
	abandonedReady chan struct{}
	// available is what State.TakesRequests says of the state the loop
	// is in, for Available.
	available atomic.Bool
	// advertised are the Application-Ids that the peer sent in the
	// capabilities exchange of the latest of its connections that opened,
	// nil before one has (serves).
	advertised atomic.Pointer[[]uint32]
	// reachMu guards reach and watchers, of this peer only.
	reachMu  sync.Mutex
	reach    Reachability
	watchers []func(Reachability)
}

// input is what the dialer and reader goroutines hand to the loop. gen
// names the connection it belongs to, so that input from a connection
// the loop has already given up on is dropped.
type input struct {
	gen   uint64
	event Event         // RcvConnAck, RcvConnNack or PeerDisc; nil for msg
	conn  net.Conn      // with RcvConnAck
	msg   *diam.Message // a received message
	// failedAVP names the AVP of msg, a request, whose length does not
	// fit the message, which the node answers itself (avplength.go).
	failedAVP *diam.AVP
	err       error // why the dial or the read failed
}

// Connect starts an initiator peer. It connects, retries every Tc, and
// keeps going until Stop.
func (n *Node) Connect(peer PeerConfig) *Peer {
	p := n.newPeer(peer.OriginHost)
	p.address = peer.Address
	go p.run(NewInitiatorState(peer.OriginHost, n.applications), Start{}, nil)
	return p
}

func (n *Node) newPeer(peerHost string) *Peer {
	return &Peer{
		node:           n,
		host:           peerHost,
		log:            n.log.With("peer", peerHost),
		inbox:          make(chan input),
		outbox:         make(chan *outgoing),
		abandonedReady: make(chan struct{}, 1),
		stop:           make(chan struct{}),
		done:           make(chan struct{}),
	}
}

// Request sends an application request to the peer and waits for its
// answer, at most the Answer timer, or the timeout that
// WithAnswerTimeout put in ctx. The peer sets the Hop-by-Hop and
// End-to-End Identifiers.
func (p *Peer) Request(ctx context.Context, request *diam.Message) (*diam.Message, error) {
	ctx, cancel := context.WithTimeout(ctx, answerTimeout(ctx, p.node.timers))
	defer cancel()
	out := &outgoing{message: request, answer: make(chan answerResult, 1)}
	select {
	case p.outbox <- out:
	case <-p.done:
		return nil, ErrPeerUnavailable
	case <-ctx.Done():
		// The loop never took the request, so it is still here and nothing
		// of it went out on the connection.
		return nil, fmt.Errorf("diameter: the peer did not take the %s, so %w: %w", commandName(request), errNotSent, ctx.Err())
	}
	select {
	case r := <-out.answer:
		return r.message, r.err
	case <-ctx.Done():
		p.abandon(out)
		return nil, fmt.Errorf("no answer to %s: %w", commandName(request), ctx.Err())
	}
}

// Forward sends a request that this node has received to the peer, as
// a relay or a proxy agent sends one on, and waits for its answer as
// Request does. request is what Forwarded made of the request received:
// the peer gives it a Hop-by-Hop Identifier of this connection, and its
// End-to-End Identifier stays the one of its originator (RFC 6733 3,
// 6.1.9). ForwardedAnswer turns the answer into the one for the hop the
// request came on.
func (p *Peer) Forward(ctx context.Context, request *diam.Message) (*diam.Message, error) {
	p.node.forwarding.Store(request, struct{}{})
	defer p.node.forwarding.Delete(request)
	return p.Request(ctx, request)
}

// abandon hands the loop a request whose caller stopped waiting, so that
// the loop forgets it. It never waits for the loop.
func (p *Peer) abandon(out *outgoing) {
	p.abandonedMu.Lock()
	p.abandoned = append(p.abandoned, out)
	p.abandonedMu.Unlock()
	select {
	case p.abandonedReady <- struct{}{}:
	default: // the loop has been told already
	}
}

// takeAbandoned returns the requests that abandon handed over since the
// last call.
func (p *Peer) takeAbandoned() []*outgoing {
	p.abandonedMu.Lock()
	defer p.abandonedMu.Unlock()
	out := p.abandoned
	p.abandoned = nil
	return out
}

// Host is the Origin-Host of the peer.
func (p *Peer) Host() string { return p.host }

// Available says whether the connection to the peer takes requests
// now: it is open, and the watchdog does not suspect it.
func (p *Peer) Available() bool { return p.available.Load() }

// serves says whether the peer advertised application, or the Relay
// Application Id, in the capabilities exchange of its latest connection
// that opened. A relay supports every application (RFC 6733 2.4), and
// only a peer that advertised the application of a request, or relays,
// may be sent it (2.7). A peer whose connection has never opened serves
// nothing yet.
func (p *Peer) serves(application uint32) bool {
	advertised := p.advertised.Load()
	return advertised != nil && (slices.Contains(*advertised, application) || slices.Contains(*advertised, ApplicationIDRelay))
}

// relays says whether the peer advertised the Relay Application Id:
// it is a relay agent, which sends a request on to the host that its
// Destination-Host names (RFC 6733 2.4, 6.1.5, 6.1.6).
func (p *Peer) relays() bool {
	advertised := p.advertised.Load()
	return advertised != nil && slices.Contains(*advertised, ApplicationIDRelay)
}

// opened keeps what the peer advertised in the capabilities exchange
// that ev, the event that opened its connection, carried.
func (p *Peer) opened(ev Event) {
	var applications []uint32
	switch e := ev.(type) {
	case RcvCEA:
		applications = e.ApplicationIDs
	case RConnCER:
		applications = e.ApplicationIDs
	}
	p.advertised.Store(&applications)
}

// Stop sends a DPR if the connection is open, waits for the DPA, and
// returns once the peer has finished.
func (p *Peer) Stop() {
	p.stopOnce.Do(func() { close(p.stop) })
	<-p.done
}

func (p *Peer) post(in input) bool {
	select {
	case p.inbox <- in:
		return true
	case <-p.done:
		return false
	}
}

func (p *Peer) dial(gen uint64) {
	d := net.Dialer{Timeout: p.node.timers.Watchdog}
	conn, err := d.Dial("tcp", p.address)
	if err != nil {
		p.post(input{gen: gen, event: RcvConnNack{}, err: err})
		return
	}
	if !p.post(input{gen: gen, event: RcvConnAck{}, conn: conn}) {
		conn.Close()
	}
}

func (p *Peer) read(gen uint64, conn net.Conn) {
	for {
		in, err := p.readMessage(conn)
		if err != nil {
			resetIfUnparseable(conn, err)
			p.post(input{gen: gen, event: PeerDisc{}, err: err})
			return
		}
		in.gen = gen
		if !p.post(in) {
			return
		}
	}
}

// readMessage reads the next message of conn. A message that go-diameter
// cannot read is an error, which ends the connection, except at a relay
// agent (avplength.go). A relay sends on a message of which go-diameter
// read every AVP, also when some of them did not decode as the
// dictionary of this node has them: it reads the header and the routing
// AVPs alone (RFC 6733 6.1.9), and leaves the other AVPs to the node
// they are for (2.7). It answers a request of which go-diameter could
// not read every AVP with DIAMETER_INVALID_AVP_LENGTH (7.1.5).
func (p *Peer) readMessage(conn net.Conn) (input, error) {
	frame, err := readFrame(conn)
	if err != nil {
		return input{}, err
	}
	m, err := diam.ReadMessage(bytes.NewReader(frame), dict.Default)
	switch {
	case err == nil:
		return input{msg: m}, nil
	case !p.node.relays():
		return input{}, err
	case framed(m, frame):
		return input{msg: m}, nil
	case m != nil && m.Header != nil && isRequest(m):
		p.log.Warn("request with an AVP whose length does not fit the message", "error", err.Error())
		return input{msg: m, failedAVP: failedAVPOfLength(m, frame)}, nil
	}
	return input{}, err
}

// resetIfUnparseable makes the coming Close send a TCP RST when the
// stream held bytes that are not a Diameter message. RFC 6733 2.1: such
// a stream cannot be recovered and is closed with a reset. EOF and
// network errors mean the connection is already gone.
func resetIfUnparseable(conn net.Conn, err error) {
	var netErr net.Error
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &netErr) {
		return
	}
	if tcp, ok := conn.(*net.TCPConn); ok {
		tcp.SetLinger(0)
	}
}

// loop is the state the I/O loop owns. Only the peer's goroutine
// touches it.
type loop struct {
	peer  *Peer
	stop  <-chan struct{}
	timer *time.Timer
	conn  net.Conn
	gen   uint64
	// hopByHop is the last Hop-by-Hop Identifier sent. RFC 6733 3: it
	// normally increases by one from a random start.
	hopByHop uint32
	// outstanding maps the Hop-by-Hop Identifier of each request sent
	// on the current connection to what is waiting for its answer.
	outstanding map[uint32]pending
}

type pending struct {
	command string
	answer  chan answerResult // nil for CER, DWR and DPR
}

func (p *Peer) run(s State, first Event, conn net.Conn) {
	defer close(p.done)
	defer p.available.Store(false)
	l := &loop{
		peer:        p,
		stop:        p.stop,
		timer:       time.NewTimer(time.Hour),
		hopByHop:    rand.Uint32(),
		outstanding: map[uint32]pending{},
	}
	l.timer.Stop()
	defer l.disconnect()
	if conn != nil {
		l.gen++
		l.adopt(conn)
	}
	ev := first
	for {
		next, actions := Transition(s, ev)
		// Before the log line, so that whoever reads the line finds the
		// peer as it says.
		if next.Phase == Open && s.Phase != Open {
			p.opened(ev)
		}
		p.available.Store(next.TakesRequests())
		if next.Phase != s.Phase || next.Watchdog != s.Watchdog {
			p.log.Info("peer state", "event", ev.eventName(), "from", describe(s), "to", describe(next))
		}
		p.setReachability(s, ev, next)
		s = next
		for _, a := range actions {
			if _, finish := a.(Finish); finish {
				return
			}
			l.do(a)
		}
		ev = l.wait()
	}
}

func describe(s State) string {
	if s.Phase == Open {
		return s.String() + " (" + s.Watchdog.String() + ")"
	}
	return s.String()
}

func (l *loop) wait() Event {
	for {
		select {
		case <-l.stop:
			l.stop = nil
			return Stop{}
		case <-l.timer.C:
			return Timeout{}
		case out := <-l.peer.outbox:
			if !out.isRequest() && out.gen != l.gen {
				// The connection the request came on is gone, and with
				// it the peer that waits for this answer.
				out.settled()
				continue
			}
			return SendMessage{Outgoing: out}
		case <-l.peer.abandonedReady:
			for _, out := range l.peer.takeAbandoned() {
				l.forget(out)
			}
		case in := <-l.peer.inbox:
			if in.gen != l.gen {
				if in.conn != nil {
					in.conn.Close()
				}
				continue
			}
			if in.msg != nil {
				if ev, ok := l.received(in.msg); ok {
					if rcv, isMessage := ev.(RcvMessage); isMessage {
						rcv.FailedAVP = in.failedAVP
						return rcv
					}
					return ev
				}
				continue
			}
			switch in.event.(type) {
			case RcvConnAck:
				l.adopt(in.conn)
			case RcvConnNack:
				l.peer.log.Info("connection failed", "address", l.peer.address, "error", in.err.Error())
			case PeerDisc:
				l.peer.log.Info("connection lost", "error", in.err.Error())
			}
			return in.event
		}
	}
}

func (l *loop) adopt(conn net.Conn) {
	l.conn = conn
	l.peer.log.Info("connection up", "local_addr", conn.LocalAddr().String(), "remote_addr", conn.RemoteAddr().String())
	go l.peer.read(l.gen, conn)
}

func (l *loop) received(m *diam.Message) (Event, bool) {
	l.peer.node.record(l.peer.log, l.conn, false, m)
	if !isRequest(m) {
		p, ok := l.outstanding[m.Header.HopByHopID]
		if !ok {
			// RFC 6733 3: an answer with an unknown Hop-by-Hop
			// Identifier MUST be discarded.
			l.peer.log.Warn("discarded answer with unknown Hop-by-Hop Identifier",
				"hop_by_hop", fmt.Sprintf("0x%08x", m.Header.HopByHopID))
			return nil, false
		}
		if p.answer == nil {
			delete(l.outstanding, m.Header.HopByHopID)
		}
	}
	return parseEvent(m), true
}

func (l *loop) do(a Action) {
	local, applications := l.peer.node.identity, l.peer.node.applications
	switch a := a.(type) {
	case Connect:
		l.gen++
		go l.peer.dial(l.gen)
	case SendCER:
		l.sendRequest(capabilitiesExchangeRequest(local, applications, l.localIP(), l.nextIDs()))
	case SendCEA:
		l.send(capabilitiesExchangeAnswer(local, applications, l.localIP(), a.Request, a.ResultCode))
	case SendDWR:
		l.sendRequest(deviceWatchdogRequest(local, l.nextIDs()))
	case SendDWA:
		l.send(deviceWatchdogAnswer(local, a.Request))
	case SendDPR:
		l.sendRequest(disconnectPeerRequest(local, l.nextIDs(), a.Cause))
	case SendDPA:
		l.send(disconnectPeerAnswer(local, a.Request))
	case Process:
		l.process(a.Message, a.FailedAVP)
	case SndMessage:
		if a.Outgoing.isRequest() {
			ids := l.nextIDs()
			a.Outgoing.message.Header.HopByHopID = ids.HopByHop
			// The Hop-by-Hop Identifier belongs to the connection, so every
			// attempt gets a new one. A retransmission to another peer, the
			// T flag of RFC 6733 5.5.4, keeps the End-to-End Identifier it
			// came with: that and the Origin-Host are what tell the
			// receiver that it is a duplicate. So does a request that an
			// agent forwards: the identifier is the originator's, and only the
			// Hop-by-Hop Identifier belongs to this hop (RFC 6733 3, 6.1.9).
			_, forwarded := l.peer.node.forwarding.Load(a.Outgoing.message)
			if a.Outgoing.message.Header.CommandFlags&diam.RetransmittedFlag == 0 && !forwarded {
				a.Outgoing.message.Header.EndToEndID = ids.EndToEnd
			}
			a.Outgoing.hopByHop = ids.HopByHop
			l.outstanding[ids.HopByHop] = pending{command: commandName(a.Outgoing.message), answer: a.Outgoing.answer}
		}
		l.send(a.Outgoing.message)
		a.Outgoing.settled()
	case RefuseMessage:
		if a.Outgoing.isRequest() {
			a.Outgoing.answer <- answerResult{err: ErrPeerUnavailable}
		} else {
			l.peer.log.Info("dropped answer, connection is closing", "command", commandName(a.Outgoing.message))
			a.Outgoing.settled()
		}
	case Disconnect:
		l.disconnect()
	case SetTimer:
		l.timer.Reset(l.duration(a.Timer))
	}
}

// process gives an answer to the request waiting for it, and a request
// to the handler. The handler runs on its own goroutine so that a slow
// answer never holds up the watchdog.
func (l *loop) process(m *diam.Message, failedAVP *diam.AVP) {
	if !isRequest(m) {
		p, ok := l.outstanding[m.Header.HopByHopID]
		if !ok || p.answer == nil {
			// The Hop-by-Hop Identifier named a CER, DWR or DPR, but the
			// command code is an application's: nothing waits for it.
			l.peer.log.Warn("discarded answer that does not match its request",
				"command", commandName(m), "hop_by_hop", fmt.Sprintf("0x%08x", m.Header.HopByHopID))
			return
		}
		delete(l.outstanding, m.Header.HopByHopID)
		p.answer <- answerResult{message: m}
		return
	}
	node, gen, outbox, done := l.peer.node, l.gen, l.peer.outbox, l.peer.done
	node.receivedFrom.Store(m, l.peer.host)
	go func() {
		var answer *diam.Message
		switch {
		case failedAVP != nil:
			answer = invalidAVPLengthAnswer(node.identity, m, failedAVP)
		case node.handler == nil:
			answer = CommandUnsupportedAnswer(node.identity, m)
		default:
			answer = node.handler(m)
		}
		node.receivedFrom.Delete(m)
		out := &outgoing{message: answer, gen: gen, written: make(chan struct{})}
		select {
		case outbox <- out:
			// What f sends, on this connection or on another, goes out
			// after the answer has been written.
			select {
			case <-out.written:
			case <-done:
			}
		case <-done:
		}
		if f, ok := node.followUps.LoadAndDelete(m); ok {
			f.(func())()
		}
	}()
}

// forget drops the request that out sent, once nothing waits for its
// answer. An answer that comes later then has a Hop-by-Hop Identifier
// that the peer does not know, and is discarded (RFC 6733 3). The
// request may have had its answer already, or have gone with its
// connection.
func (l *loop) forget(out *outgoing) {
	if p, ok := l.outstanding[out.hopByHop]; ok && p.answer == out.answer {
		delete(l.outstanding, out.hopByHop)
	}
}

func (l *loop) nextIDs() MessageIDs {
	l.hopByHop++
	return MessageIDs{HopByHop: l.hopByHop, EndToEnd: l.peer.node.endToEnd.Add(1)}
}

// localIP is the address this end of the connection uses, which is the
// Host-IP-Address to advertise. A wildcard listen address such as
// 0.0.0.0 never appears here.
func (l *loop) localIP() net.IP {
	return l.conn.LocalAddr().(*net.TCPAddr).IP
}

func (l *loop) sendRequest(m *diam.Message) {
	l.outstanding[m.Header.HopByHopID] = pending{command: commandName(m)}
	l.send(m)
}

func (l *loop) send(m *diam.Message) {
	l.peer.node.record(l.peer.log, l.conn, true, m)
	if _, err := m.WriteTo(l.conn); err != nil {
		// Closing without bumping gen lets the reader report PeerDisc,
		// so the state machine sees the failure.
		l.peer.log.Info("write failed", "error", err.Error())
		l.conn.Close()
	}
}

func (l *loop) disconnect() {
	if l.conn == nil {
		return
	}
	l.conn.Close()
	l.conn = nil
	l.gen++
	for _, p := range l.outstanding {
		if p.answer != nil {
			p.answer <- answerResult{err: errConnectionClosed}
		}
	}
	clear(l.outstanding)
	l.peer.log.Info("connection closed")
}

func (l *loop) duration(t Timer) time.Duration {
	timers := l.peer.node.timers
	switch t {
	case TimerWatchdog:
		if timers.WatchdogJitter <= 0 {
			return timers.Watchdog
		}
		jitter := rand.N(2*timers.WatchdogJitter+1) - timers.WatchdogJitter
		return timers.Watchdog + jitter
	case TimerReconnect:
		return timers.Reconnect
	}
	return timers.Answer
}

// record logs m and hands it to the node's observer, if there is one.
// conn is the connection that m came in on or goes out on.
func (n *Node) record(log *slog.Logger, conn net.Conn, sent bool, m *diam.Message) {
	direction := "recv"
	if sent {
		direction = "send"
	}
	logMessage(log, direction, m)
	if n.observe == nil {
		return
	}
	c := Capture{Sent: sent, Message: m, Source: addrPort(conn.RemoteAddr()), Destination: addrPort(conn.LocalAddr())}
	if sent {
		c.Source, c.Destination = c.Destination, c.Source
	}
	n.observe(c)
}

// addrPort is the address of one end of a TCP connection. A dual-stack
// socket reports an IPv4 peer as ::ffff:a.b.c.d.
func addrPort(a net.Addr) netip.AddrPort {
	tcp, ok := a.(*net.TCPAddr)
	if !ok {
		return netip.AddrPort{}
	}
	ap := tcp.AddrPort()
	return netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())
}

func logMessage(log *slog.Logger, direction string, m *diam.Message) {
	attrs := []any{
		"direction", direction,
		"command", commandName(m),
		"r", isRequest(m),
		"hop_by_hop", fmt.Sprintf("0x%08x", m.Header.HopByHopID),
		"end_to_end", fmt.Sprintf("0x%08x", m.Header.EndToEndID),
	}
	if !isRequest(m) {
		attrs = append(attrs, "result_code", resultCode(m))
	}
	log.Info("diameter message", attrs...)
}

// Server accepts connections from peers. It is the responder side.
type Server struct {
	node *Node
	// address is the address of the first listener, so that a server
	// that stopped accepting comes back on the same port.
	address string
	wg      sync.WaitGroup // the accept loops and connections still waiting for a CER

	mu sync.Mutex
	// listener is nil while the server does not accept connections.
	listener net.Listener
	// refusedBy holds the roles of the node that have the server accept
	// no connection (SetAccepting).
	refusedBy map[string]bool
	closed    bool
	peers     map[string]connected // by lower-case Origin-Host
	// admit is the local policy over the peers the server takes, nil for
	// a server that takes every peer (ListenAdmitting).
	admit Admission
}

// Admission is the local policy by which a server decides whether it
// takes a peer whose CER has arrived on a new connection. RFC 6733 5.3
// leaves to that policy whether a node takes a CER from a peer that is
// not in its peer table (2.6). An Admission returns nil to take the
// peer, and otherwise why the node does not know it.
type Admission func(Candidate) error

// Candidate is a peer as a server sees it when its CER arrives: the
// Origin-Host of the CER, which is the identity of the peer (5.6.1), and
// the address that the connection comes from.
type Candidate struct {
	OriginHost string
	Source     netip.Addr
}

// connected is a peer that has connected to a server, with what the CER
// of its connection said of it.
type connected struct {
	peer *Peer
	// realm and applications are the Origin-Realm and the Application-Ids
	// of the CER, which tell the peers of a realm that serve an
	// application from the others (Server.Hosts).
	realm        string
	applications []uint32
}

// Listen starts accepting connections on address, e.g. ":3868" (RFC
// 6733 2.1).
//
// SIMPLIFIED: TS 29.229 5.4 and TS 29.329 5. Cx, and Sh by the clause
// of TS 29.329 that applies those of TS 29.229 to it, are to run over
// SCTP. Here every Diameter connection runs over TCP, as Peer.dial
// opens it: RFC 6733 2.1 lets the base protocol run over either, and
// TCP works on every machine that runs the containers of this project,
// which SCTP does not. Rx leaves nothing out this way, as TS 29.214 5.2
// leaves its connections to the base protocol.
//
// The server takes every peer that sends a CER, the local policy that
// RFC 6733 5.3 allows: a node that does not know beforehand which nodes
// connect to it has no peer table to look them up in. The entry of such
// a peer lives as long as its connection.
func (n *Node) Listen(address string) (*Server, error) {
	return n.ListenAdmitting(address, nil)
}

// ListenAdmitting is Listen for a server that takes only the peers that
// admit lets in. It answers the CER of any other peer with
// DIAMETER_UNKNOWN_PEER and closes the connection (RFC 6733 5.3). A nil
// admit takes every peer, as Listen does.
func (n *Node) ListenAdmitting(address string, admit Admission) (*Server, error) {
	ln, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	s := &Server{node: n, address: ln.Addr().String(), listener: ln, refusedBy: map[string]bool{}, peers: map[string]connected{},
		admit: admit}
	n.log.Info("listening", "address", s.address)
	s.wg.Add(1)
	go s.accept(ln)
	return s, nil
}

// Addr is the address the server listens on, and the one it comes back
// on after it has stopped accepting.
func (s *Server) Addr() string { return s.address }

// SetAccepting says whether role, a role of the node that its peers
// reach on this server, lets the server take new connections. The
// server accepts while no role refuses: the roles of one node share
// its listener, so a node that runs two such roles, the HSS and the
// Service Centre, accepts again only once both of them do. A server that
// does not accept has no listening socket at all, so a peer that
// connects is refused by the transport and, if it is an initiator,
// gives that attempt up and makes another after Tc (RFC 6733 2.1;
// I-Rcv-Conn-Nack in Wait-Conn-Ack, 5.6). It is how a node that an
// operator has taken out of service turns peers away.
//
// Holding no socket departs from RFC 6733 2.1, which requires a node to
// be ready for connections on port 3868 at all times (a MUST). It is
// chosen because it is what the peer of such a node is already told to
// expect: the node leaves with a DPR whose Disconnect-Cause is
// REBOOTING, which says the node is about to reboot and that the
// receiver MAY connect again (5.4.3), and a node that is rebooting
// holds no listening socket either. The refused connections and the
// attempt every Tc are then what 2.1 has the peer do until the node is
// back.
//
// The alternatives are worse. An error CEA has no Result-Code that says
// a node is out of service: 5.3 gives DIAMETER_NO_COMMON_APPLICATION,
// DIAMETER_NO_COMMON_SECURITY and DIAMETER_UNKNOWN_PEER, and none of
// them is true of this node. Accepting the connection and answering
// with another DPR repeats the CER, the CEA, the DPR and the DPA every
// Tc for as long as the node is out of service.
//
// The connections the server already has are untouched; DisconnectPeers
// ends those. Accepting again binds the address of Listen once more,
// and fails when something else holds it by then; the next call that
// leaves no role refusing tries again. A server that Stop has closed
// accepts nothing again.
func (s *Server) SetAccepting(role string, accepting bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if accepting {
		delete(s.refusedBy, role)
	} else {
		s.refusedBy[role] = true
	}
	accept := len(s.refusedBy) == 0
	if s.closed || accept == (s.listener != nil) {
		return nil
	}
	if !accept {
		// The accept loop ends on net.ErrClosed; the connections it has
		// handed on stay open.
		s.listener.Close()
		s.listener = nil
		s.node.log.Info("stopped accepting connections", "address", s.address, "role", role)
		return nil
	}
	ln, err := net.Listen("tcp", s.address)
	if err != nil {
		return err
	}
	s.listener = ln
	s.node.log.Info("listening", "address", s.address)
	s.wg.Add(1)
	go s.accept(ln)
	return nil
}

// Accepting reports whether the server takes new connections now.
func (s *Server) Accepting() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listener != nil
}

// DisconnectPeers sends every peer of the server a DPR with
// Disconnect-Cause REBOOTING and closes the connection once the DPA
// comes back, or once the Answer timer has passed (RFC 6733 5.4).
// REBOOTING is the cause that lets the peer connect again (5.4.3),
// which an initiator does after Tc (2.1). It returns once the last
// connection is closed.
//
// It goes through the peers the server holds when it is called. The
// server goes on accepting unless SetAccepting says otherwise, so a
// node that disconnects its peers without stopping first takes them
// back as soon as they come.
func (s *Server) DisconnectPeers() {
	s.mu.Lock()
	peers := make([]*Peer, 0, len(s.peers))
	for _, c := range s.peers {
		peers = append(peers, c.peer)
	}
	s.mu.Unlock()
	StopAll(peers)
}

func (s *Server) accept(ln net.Listener) {
	defer s.wg.Done()
	for {
		conn, err := ln.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			s.node.log.Warn("accept failed", "error", err.Error())
			time.Sleep(100 * time.Millisecond)
			continue
		}
		s.wg.Add(1)
		go s.handshake(conn)
	}
}

// handshake is the logic that RFC 6733 5.6.1 puts in front of the state
// machines: wait for the CER, then hand the connection to the state
// machine of the Origin-Host the CER names.
func (s *Server) handshake(conn net.Conn) {
	defer s.wg.Done()
	log := s.node.log.With("remote_addr", conn.RemoteAddr().String())
	conn.SetReadDeadline(time.Now().Add(s.node.timers.Answer))
	m, err := diam.ReadMessage(conn, dict.Default)
	if err != nil {
		log.Info("closed connection that sent no CER", "error", err.Error())
		resetIfUnparseable(conn, err)
		conn.Close()
		return
	}
	conn.SetReadDeadline(time.Time{})
	cer, ok := parseEvent(m).(RConnCER)
	if !ok {
		s.node.record(log, conn, false, m)
		log.Info("closed connection whose first message was not a CER")
		conn.Close()
		return
	}
	s.node.record(log.With("peer", cer.OriginHost), conn, false, m)
	// The policy runs before the lock, since it may wait, for DNS for
	// instance, and the server goes on with its other connections.
	if s.admit != nil {
		if err := s.admit(Candidate{OriginHost: cer.OriginHost, Source: addrPort(conn.RemoteAddr()).Addr()}); err != nil {
			s.refuse(log.With("peer", cer.OriginHost), conn, m, err)
			return
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		conn.Close()
		return
	}
	if s.listener == nil {
		// The connection was accepted while the server still listened and
		// its CER arrived after that. Answering with a CEA would leave a
		// node that is out of service holding a peer that DisconnectPeers
		// has already been through, and that no DPR reaches.
		log.Info("closed connection whose CER arrived after the server stopped accepting", "peer", cer.OriginHost)
		conn.Close()
		return
	}
	key := strings.ToLower(cer.OriginHost)
	if _, exists := s.peers[key]; exists {
		// R-Reject of RFC 6733 5.6: this peer already has a connection.
		log.Warn("rejected second connection from peer", "peer", cer.OriginHost)
		conn.Close()
		return
	}
	p := s.node.newPeer(cer.OriginHost)
	s.peers[key] = connected{peer: p, realm: originRealm(m), applications: cer.ApplicationIDs}
	go func() {
		p.run(NewResponderState(s.node.applications), cer, conn)
		s.mu.Lock()
		delete(s.peers, key)
		s.mu.Unlock()
	}()
}

// refuse answers cer, the CER of a peer that the server does not take,
// with DIAMETER_UNKNOWN_PEER and closes the connection (RFC 6733 5.3).
// The peer gets no state machine: the server knows no such peer. The
// Result-Code is a protocol error, so the CEA has the E bit and the form
// of the answer-message of 7.2 (7.1.3).
func (s *Server) refuse(log *slog.Logger, conn net.Conn, cer *diam.Message, why error) {
	defer conn.Close()
	log.Warn("refused a CER from an unknown peer", "reason", why.Error())
	cea := ProtocolErrorAnswer(s.node.identity, cer, DiameterUnknownPeer)
	s.node.record(log, conn, true, cea)
	conn.SetWriteDeadline(time.Now().Add(s.node.timers.Answer))
	if _, err := cea.WriteTo(conn); err != nil {
		log.Info("write failed", "error", err.Error())
	}
}

// Stop closes the listener for good and stops every peer, each with a
// DPR.
func (s *Server) Stop() {
	s.mu.Lock()
	s.closed = true
	if s.listener != nil {
		s.listener.Close()
		s.listener = nil
	}
	s.mu.Unlock()
	s.wg.Wait()
	s.DisconnectPeers()
}

// StopAll stops peers in parallel, so that their DPR/DPA exchanges
// overlap instead of adding up.
func StopAll(peers []*Peer) {
	var wg sync.WaitGroup
	for _, p := range peers {
		wg.Go(p.Stop)
	}
	wg.Wait()
}
