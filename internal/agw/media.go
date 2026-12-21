package agw

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuu-biz/ims-practice/internal/g711"
	"github.com/yuu-biz/ims-practice/internal/mixer"
	"github.com/yuu-biz/ims-practice/internal/rtp"
	"github.com/yuu-biz/ims-practice/internal/sdp"
)

// relayContext is a context and its terminations. mu guards terms,
// closed and what each termination keeps under it, and covers this
// context only: packets of other contexts never wait for it.
type relayContext struct {
	id    string
	relay *Relay

	// writes orders the store writes of this context: an operation takes
	// it before it changes the context and gives it back once the change
	// is in the store, so that two changes cannot reach the store the
	// other way round. The media path takes mu alone, and no store
	// call is made under mu, so a store that is slow holds up the
	// controller of this context and never its packets.
	writes sync.Mutex

	mu     sync.Mutex
	terms  map[TerminationID]*relayTermination
	closed bool
	// chosen counts the termination IDs that the relay chose itself.
	chosen int
	// ticking is true while the clock of the context runs.
	ticking bool
	// ticks numbers the ticks of the clock: each step counts one, and
	// a clock that starts again counts the ticks that it missed since
	// it stopped, at stopped. The timestamps of the node's own media
	// count in these ticks.
	ticks   uint64
	stopped time.Time
	// mix is the mixer of the context, with every termination as a
	// participant. It mixes while the context is a conference.
	mix *mixer.Conference
}

// relayTermination is one termination with its two sockets.
type relayTermination struct {
	id        TerminationID
	ctx       *relayContext
	rtp, rtcp *channel
	// Guarded by ctx.mu.
	mode Mode
	// latchOff tells that the termination latches no more: it was
	// added or modified with NAPTOff or StopLatching.
	latchOff bool
	signals  *Signals
	events   *Events
	// playback is the announcement that plays, or nil.
	playback *mixer.Playback
	// own is the RTP source of what the node sends itself.
	own *source
	// receivePT and sendPT are the payload types of PCMU in what the
	// termination receives and in what it sends: those of its own SDP,
	// the Local descriptor, and of its party's SDP, the Remote
	// descriptor. Each side of a session receives with the payload types
	// of its own SDP, and sends with those of the other side's (RFC 3264
	// 5.1, 6.1). Until a descriptor says otherwise, PCMU has its static
	// payload type 0 (RFC 3551 6).
	receivePT, sendPT uint8
	// heard holds the PCMU samples of a conference that arrived and are
	// not mixed yet, oldest first, one byte a sample. due is how many
	// of them the pace of the party accounts for (hear); the rest came
	// early, as a burst does. last is the number of samples in the
	// packet that came last, and quiet the samples of the ticks that
	// have gone by since it came.
	heard            []byte
	due, last, quiet int
}

// channel is one socket of a termination, with the address it sends to.
type channel struct {
	conn  *net.UDPConn
	local netip.AddrPort
	mu    sync.Mutex
	// remote is the address of the SDP, and latched the source that the
	// channel latched onto, or the zero address. latching is NAPTLatch
	// or NAPTRelatch while it waits for its packet, and empty otherwise.
	remote, latched netip.AddrPort
	latching        Latch
	// confirm is how many packets a source sends before a latching that
	// waits takes it, and candidates holds the packets of each source
	// that has sent fewer, unsent, while the latching waits. Below 2 the
	// latching takes the first packet, as H.248.37 (06/2008) 6.6.2 says
	// (Relay.latchConfirmation). heldBytes is the size of all the held
	// packets, arrivals counts the packets that came to be held, and
	// evicted tells that the latching that waits has let a candidate go.
	confirm    int
	candidates map[netip.AddrPort]*candidate
	heldBytes  int
	arrivals   uint64
	evicted    bool
	// ssrc is the SSRC of the RTP packet that an RTP channel latched on,
	// while hasSSRC tells that it latched on one since the latching was
	// last asked for. The RTCP channel of the termination takes the
	// source whose reports carry that SSRC at once (RFC 3550 6.1).
	ssrc    uint32
	hasSSRC bool
	// filtering tells that the channel passes only the packets whose
	// source address is source, or that of remote while source is the
	// zero address (TS 23.334 6.2.4).
	filtering bool
	source    netip.Addr
	// portFiltering tells that the channel passes only the packets whose
	// source port is the port of its destination, once it has one and
	// no latching waits (TS 23.334 6.2.4, Remote Source Port Filtering).
	portFiltering bool
	// received and sent count packets, discarded those that the filter
	// discarded, and otherSources those that a channel without filter
	// and without latching passed from another address than remote's.
	received, sent, discarded, otherSources atomic.Uint64
}

// The channels in logs.
const (
	rtpChannel  = "rtp"
	rtcpChannel = "rtcp"
)

// add opens a termination for req and starts reading its sockets.
// rc.mu is held.
func (rc *relayContext) add(req TerminationRequest) (*relayTermination, error) {
	id, err := rc.terminationID(req.ID)
	if err != nil {
		return nil, err
	}
	mode := req.Mode
	if mode == "" {
		mode = SendReceive
	}
	if !mode.valid() {
		return nil, fmt.Errorf("%w: mode %q", ErrBadRequest, mode)
	}
	latch := req.Latch
	if latch == "" {
		// SIMPLIFIED: RFC 4961. A termination added without a latching
		// latches once, and follows its party afterwards only when the
		// controller asks it to latch again. Such a termination faces a
		// UE, and the P-CSCF asks for NAPTRelatch for each move that a
		// new SDP of the UE announces. A UE that moves without telling
		// the network, as one whose NAT gives its media another port,
		// is not followed. A termination whose party changes within a
		// call, as on the network side of the P-CSCF, and one whose
		// controller has no latching to ask for, as on both sides of a
		// TrGW, is added with NAPTOff.
		latch = NAPTLatch
	}
	if !latch.valid() {
		return nil, fmt.Errorf("%w: latching %q", ErrBadRequest, latch)
	}
	if err := req.Events.check(); err != nil {
		return nil, err
	}
	var playback *mixer.Playback
	if req.Signals != nil {
		if playback, err = rc.relay.playback(req.Signals); err != nil {
			return nil, err
		}
	}
	rtp, rtcp, err := rc.relay.open()
	if err != nil {
		return nil, err
	}
	t := &relayTermination{id: id, ctx: rc, rtp: rtp, rtcp: rtcp, mode: mode, events: req.Events, own: newSource()}
	t.setSignals(req.Signals, playback)
	t.setPayloadTypes(req.LocalMedia, req.RemoteMedia)
	t.setRemote(req.Remote)
	t.setLatch(latch)
	t.latchOff = latch == NAPTOff || latch == StopLatching
	if f := req.RemoteSourceAddressFiltering; f != nil {
		t.setFiltering(*f, req.RemoteSourceAddress)
	}
	if f := req.RemoteSourcePortFiltering; f != nil {
		t.setPortFiltering(*f)
	}
	rc.terms[id] = t
	rc.mix.Join(string(id))
	go t.read(rtpChannel, t.rtp)
	go t.read(rtcpChannel, t.rtcp)
	return t, nil
}

// reopen makes a termination of a stored context again, on the port it
// had, and starts reading its sockets. It sends where the stored
// address says, which is the address the earlier process latched onto
// only if a change of the context was stored after the latch. A
// termination that latched latches again as one added without a
// latching does: the first packet that arrives is answered where it
// comes from, so a party behind NAT is found again whatever was stored.
// One that had latching off keeps it off, and goes on following the
// SDP that its controller gives. rc.mu is held.
func (rc *relayContext) reopen(saved SavedTermination) error {
	if !saved.Mode.valid() {
		return fmt.Errorf("%w: mode %q", ErrBadRequest, saved.Mode)
	}
	rtp, rtcp, err := rc.relay.reopenPorts(saved.LocalRTP)
	if err != nil {
		return err
	}
	t := &relayTermination{id: saved.ID, ctx: rc, rtp: rtp, rtcp: rtcp, mode: saved.Mode, own: newSource(), latchOff: saved.Latch == NAPTOff,
		receivePT: saved.ReceivePT, sendPT: saved.SendPT}
	t.setRemote(saved.Remote)
	if t.latchOff {
		t.setLatch(NAPTOff)
	} else {
		t.setLatch(NAPTLatch)
	}
	t.setFiltering(saved.Filtering, saved.SourceAddress)
	t.setPortFiltering(saved.PortFiltering)
	rc.terms[saved.ID] = t
	rc.mix.Join(string(saved.ID))
	go t.read(rtpChannel, t.rtp)
	go t.read(rtcpChannel, t.rtcp)
	return nil
}

// remove takes a termination out of the context and closes its ports,
// undoing an add. rc.mu is held.
func (rc *relayContext) remove(t *relayTermination) {
	delete(rc.terms, t.id)
	rc.mix.Leave(string(t.id))
	t.giveUp()
}

// terminationID checks the ID that a controller asks for, or chooses
// one. rc.mu is held.
func (rc *relayContext) terminationID(asked TerminationID) (TerminationID, error) {
	if asked == "" {
		for {
			rc.chosen++
			id := TerminationID(fmt.Sprintf("t%d", rc.chosen))
			if _, taken := rc.terms[id]; !taken {
				return id, nil
			}
		}
	}
	for _, c := range asked {
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '-' || c == '_') {
			return "", fmt.Errorf("%w: termination ID %q may hold letters, digits, - and _ only", ErrBadRequest, asked)
		}
	}
	if _, taken := rc.terms[asked]; taken {
		return "", fmt.Errorf("%w: the context has a termination %q already", ErrBadRequest, asked)
	}
	return asked, nil
}

// modify applies req, all of it or none. ctx.mu is held.
func (t *relayTermination) modify(req TerminationRequest) error {
	if req.Mode != "" && !req.Mode.valid() {
		return fmt.Errorf("%w: mode %q", ErrBadRequest, req.Mode)
	}
	if req.Latch != "" && !req.Latch.valid() {
		return fmt.Errorf("%w: latching %q", ErrBadRequest, req.Latch)
	}
	if err := req.Events.check(); err != nil {
		return err
	}
	var playback *mixer.Playback
	if req.Signals != nil {
		var err error
		if playback, err = t.ctx.relay.playback(req.Signals); err != nil {
			return err
		}
	}
	if req.Mode != "" {
		t.mode = req.Mode
	}
	if req.Events != nil {
		t.events = req.Events
	}
	if req.Signals != nil {
		t.setSignals(req.Signals, playback)
	}
	t.setPayloadTypes(req.LocalMedia, req.RemoteMedia)
	t.setRemote(req.Remote)
	t.setLatch(req.Latch)
	if f := req.RemoteSourceAddressFiltering; f != nil {
		t.setFiltering(*f, req.RemoteSourceAddress)
	}
	if f := req.RemoteSourcePortFiltering; f != nil {
		t.setPortFiltering(*f)
	}
	switch req.Latch {
	case NAPTOff, StopLatching:
		// After StopLatching the termination sends where it does now,
		// and a relay created again sends there too.
		t.latchOff = true
	case NAPTLatch, NAPTRelatch:
		t.latchOff = false
	}
	return nil
}

// setSignals replaces what the termination plays. An empty Signals
// descriptor stops it. ctx.mu is held.
func (t *relayTermination) setSignals(s *Signals, playback *mixer.Playback) {
	t.signals, t.playback = nil, playback
	if playback != nil {
		t.signals = s
		t.own.talkspurt = true
	}
}

// setPayloadTypes takes the payload types of PCMU from the media of the
// Local and the Remote descriptor. Media without PCMU keeps what the
// termination has. ctx.mu is held.
func (t *relayTermination) setPayloadTypes(local, remote Media) {
	if pt, ok := local.pcmu(); ok {
		t.receivePT = pt
	}
	if pt, ok := remote.pcmu(); ok {
		t.sendPT = pt
	}
}

// setRemote takes the RTP address of the SDP, and the RTCP address one
// port above it. Nothing changes for a zero address. A channel that has
// latched keeps sending to the address it latched (H.248.37 (06/2008)
// 6.6.2).
//
// SIMPLIFIED: RFC 3605 and RFC 5761. RTCP is taken to be on the port
// above RTP (RFC 3550 11, RFC 3264 6.1); a=rtcp and rtcp-mux are not
// read. No UE of this project sends either.
func (t *relayTermination) setRemote(remote netip.AddrPort) {
	if !remote.IsValid() {
		return
	}
	t.rtp.setRemote(remote)
	t.rtcp.setRemote(netip.AddrPortFrom(remote.Addr(), remote.Port()+1))
}

// setLatch sets the latching of RTP and RTCP alike. An empty l keeps
// it.
func (t *relayTermination) setLatch(l Latch) {
	dropped := t.rtp.setLatch(l) + t.rtcp.setLatch(l)
	t.ctx.relay.guards.unconfirmedPackets.Add(uint64(dropped))
}

// setPortFiltering turns the port filter of RTP and RTCP on or off
// alike. Each channel filters on the port that it sends to, so RTCP is
// filtered on its own port.
func (t *relayTermination) setPortFiltering(on bool) {
	for _, c := range []*channel{t.rtp, t.rtcp} {
		c.mu.Lock()
		c.portFiltering = on
		c.mu.Unlock()
	}
}

// setFiltering turns the filter of RTP and RTCP on or off alike, with
// the address that it passes: source, or that of the Remote descriptor
// when source is the zero address.
func (t *relayTermination) setFiltering(on bool, source netip.Addr) {
	if source.IsValid() {
		source = source.Unmap()
	}
	for _, c := range []*channel{t.rtp, t.rtcp} {
		c.mu.Lock()
		c.filtering, c.source = on, source
		c.mu.Unlock()
	}
}

// read takes the packets that arrive on one socket of the termination,
// and latches onto the source of a packet as the latching of the
// channel asks.
//
// SIMPLIFIED: H.248.37 (06/2008) 6.6.7.1, TS 29.162 10.2.0 and 10.2.2.
// A packet is discarded for its source only by a termination whose
// controller asked for Remote Source Address Filtering or Remote Source
// Port Filtering (TS 23.334 6.2.4). The P-CSCF asks for the address
// filter on both of its terminations, and for the port filter on the
// one towards the network and on the one towards a UE behind NAT. The
// IBCF asks for both on the termination of the TrGW towards its own
// network, and for the port filter only on the one towards another
// network. Without a port filter, the packets of other sources that
// the address filter passes go through after a latch as well, where
// H.248.37 has them discarded (6.6.2, 6.6.3); the address filter of a
// latching termination decides which sources it may latch onto at all,
// and the port filter keeps out every other port once it has latched.
// A termination without address filter and without latching, as the one
// of a TrGW towards another network, counts the packets from an address
// other than that of the SDP. On a lab network the source that a filter
// keeps out is a UE that still sends to a port after its call has left
// the relay, or a relay or TrGW that still sends for such a call, and
// the relay also keeps that port from a new termination until the
// sender stops (holdback.go). A latch onto a source whose address is
// not that of the SDP is logged and counted.
func (t *relayTermination) read(kind string, in *channel) {
	log := t.ctx.relay.log
	// A read gives a datagram only as far as the buffer goes, and drops
	// the rest of it unseen. A packet of 240 ms of PCMU, which the
	// a=maxptime of the SDP lets a party send (sdp.MaxPtime), is already
	// longer than an Ethernet frame, so the buffer takes the largest
	// datagram that UDP has room for.
	buf := make([]byte, 65535)
	for {
		n, src, err := in.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			return
		}
		src = netip.AddrPortFrom(src.Addr().Unmap(), src.Port())
		// A packet that the filter discards is neither latched onto nor
		// passed on (TS 23.334 6.2.4).
		sdp, passes, other := in.passes(src)
		if !passes {
			t.ctx.relay.guards.filteredPackets.Add(1)
			// The first one is logged; the count of the termination
			// tells the rest.
			if in.discarded.Add(1) == 1 {
				log.Warn("discarded a packet whose source the filter of the termination does not pass", "context", t.ctx.id,
					"termination", string(t.id), "channel", kind, "sdp", sdp.String(), "source", src.String())
			}
			continue
		}
		// Packets that come to a termination without filter from another
		// address than its SDP names are counted, and pass: the party, as
		// one in another network, may send from another address than the
		// one it receives on.
		if other {
			t.ctx.relay.guards.otherSourcePackets.Add(1)
			if in.otherSources.Add(1) == 1 {
				log.Info("passed a packet whose source address is not the one of the SDP", "context", t.ctx.id,
					"termination", string(t.id), "channel", kind, "sdp", sdp.String(), "source", src.String())
			}
		}
		var partner uint32
		var hasPartner bool
		if in == t.rtcp {
			partner, hasPartner = t.rtp.latchedSSRC()
		}
		l := in.latch(src, buf[:n], partner, hasPartner)
		t.ctx.relay.guards.unconfirmedPackets.Add(uint64(l.dropped))
		// A latch logs what it dropped, once, and a latching that waits
		// logs the first candidate that it lets go for want of room; the
		// rest is counted.
		if len(l.evicted) > 0 {
			log.Warn("let a source go whose packets the latching held, for want of room", "context", t.ctx.id,
				"termination", string(t.id), "channel", kind, "sources", fmt.Sprint(l.evicted), "source", src.String())
		}
		if l.latched && l.dropped > 0 {
			log.Warn("dropped the packets of sources that the latching did not take", "context", t.ctx.id,
				"termination", string(t.id), "channel", kind, "packets", l.dropped, "sources", fmt.Sprint(l.others), "source", src.String())
		}
		if l.held {
			continue
		}
		if before, sdp := l.before, l.sdp; l.latched && before != src {
			log.Info("latched", "context", t.ctx.id, "termination", string(t.id), "channel", kind, "before", before.String(), "source", src.String(),
				"confirmed_after", len(l.earlier)+1)
			// A UE behind NAT sends from another address than its SDP
			// names, which is what latching is for, so such a latch is
			// not refused. On a network without NAT it is the sign of a
			// packet that came from another party, and it is counted.
			if sdp.IsValid() && sdp.Addr() != src.Addr() {
				t.ctx.relay.guards.foreignLatches.Add(1)
				log.Warn("latched onto a source whose address is not the one of the SDP", "context", t.ctx.id,
					"termination", string(t.id), "channel", kind, "sdp", sdp.String(), "source", src.String())
			}
		}
		for _, p := range l.earlier {
			t.ctx.receive(t, kind, in, p)
		}
		t.ctx.receive(t, kind, in, buf[:n])
	}
}

// conference tells that the context mixes: it has three or more
// terminations (TS 23.333 6.2.9.1). rc.mu is held.
func (rc *relayContext) conference() bool { return len(rc.terms) >= 3 }

// maxHeard is the most samples of PCMU that a packet to a termination
// of a conference may carry: as much as the a=maxptime of the SDP of
// the network allows (sdp.MaxPtime), at one byte a sample. A party
// may put any number of samples in a packet up to that (RFC 8866 6.5).
// Without such a bound, a receiver is to take packets of up to 200 ms
// (RFC 3551 4.2).
const maxHeard = mixer.SampleRate * sdp.MaxPtime / 1000

// heardJitter is how much audio a termination of a conference keeps
// beyond what the pace of the party accounts for (hear): enough for
// packets that come in a burst after a short delay, and little enough
// that a party heard late is not heard much later than it spoke. For
// packets of 20 ms that come at their pace, it is two packets besides
// the one that came last.
const heardJitter = 2 * mixer.FrameSize

// receive takes a packet that arrived on channel in of termination
// from, and sends it on as it is where it goes: the same channel of the
// other termination of a context of two. RTP goes only from a termination that receives
// to one that sends (H.248.1 (03/2013) 7.1.7.1.1), and not to one that
// plays a signal; RTCP goes whatever the modes. In a conference the RTP
// payload waits for the mixer instead, and RTCP goes nowhere.
//
// The packet is counted, and sent on, while rc.mu is held. A
// controller that reads the counts and then changes the mode knows
// that the packets counted went by the mode it had set before, and the
// counts that a Subtract reports are the packets that went on the
// wire, as a capture shows them, with none still on its way.
//
// SIMPLIFIED: TS 23.333 5.10 and RFC 3550 6 and 7.1. The mixer takes
// PCMU only and drops other payloads, telephone-event among them. For
// jitter it keeps no more than 40 ms of a party beyond what the pace of
// its packets accounts for (heardJitter), and mixes a frame as soon as
// it is whole, with no delay
// that would let a late packet catch up. It writes no CSRC list of the
// parties it mixed, and sends no RTCP of its own. That is enough for a
// conference of a few UEs on one bridge.
func (rc *relayContext) receive(from *relayTermination, kind string, in *channel, packet []byte) {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	// A packet read from the socket of a termination just before a
	// Subtract took it out waits here for rc.mu, and arrives after the
	// Subtract has returned. It belongs to the context no more. A
	// Subtract of the whole context leaves the terminations in it and
	// marks it closed, before it closes the sockets.
	if rc.closed || rc.terms[from.id] != from {
		return
	}
	in.received.Add(1)
	if out := rc.forwardTo(from, kind, packet); out != nil {
		out.send(packet)
	}
}

// forwardTo tells where a packet that arrived on termination from goes
// on as it is, if anywhere. rc.mu is held.
func (rc *relayContext) forwardTo(from *relayTermination, kind string, packet []byte) *channel {
	if rc.conference() {
		if kind == rtpChannel && from.mode.receives() {
			from.hear(packet)
		}
		return nil
	}
	if len(rc.terms) != 2 {
		return nil
	}
	var to *relayTermination
	for _, t := range rc.terms {
		if t != from {
			to = t
		}
	}
	if kind == rtcpChannel {
		return to.rtcp
	}
	if !from.mode.receives() || !to.mode.sends() || to.playback != nil {
		return nil
	}
	return to.rtp
}

// The media that the node makes itself goes out on a clock of 20 ms,
// one packet of PCMU each tick. A context has its clock only
// while it needs one.
const tick = mixer.Ptime * time.Millisecond

// hear keeps the samples of an RTP packet of PCMU for the mixer, after
// those that came before. The length of the packet is the sender's
// choice, and the mixer takes them 20 ms at a time (nextFrame).
//
// A party sends a packet once it has the last sample of it, so a packet
// comes as long after the one before as it lasts itself. Of the
// samples that were due before it, that much has had time to be mixed,
// and the rest is still due: after a packet of 240 ms, packets of 10 ms
// find most of it here, and it stays. Only what lies beyond the due
// samples by more than heardJitter came too early, as a burst after a
// pause does, and the oldest of it goes. ctx.mu is held.
func (t *relayTermination) hear(packet []byte) {
	p, err := rtp.Unmarshal(packet)
	if err != nil || p.PayloadType != t.receivePT || len(p.Payload) == 0 || len(p.Payload) > maxHeard {
		return
	}
	// The samples that are left cap what is due: a party that paused, or
	// whose packets came late, has had them mixed, or silence in their
	// place.
	t.due = min(max(0, t.due-len(p.Payload)), len(t.heard)) + len(p.Payload)
	t.heard = append(t.heard, p.Payload...)
	if keep := t.due + heardJitter; len(t.heard) > keep {
		t.heard = t.heard[len(t.heard)-keep:]
	}
	t.last, t.quiet = len(p.Payload), 0
}

// nextFrame takes the next 20 ms that the termination heard, for one
// tick of a conference, or nil when it has none for this tick. A frame
// waits until all its samples are there, since a packet of 10 or 30 ms
// fills only a part of one and the next packet the rest. Once no packet
// has come for as long as the last one lasted, the party has stopped
// sending, and the samples left go out with silence after them.
// ctx.mu is held.
func (t *relayTermination) nextFrame() []byte {
	var frame []byte
	switch {
	case len(t.heard) >= mixer.FrameSize:
		frame, t.heard = t.heard[:mixer.FrameSize], t.heard[mixer.FrameSize:]
	case len(t.heard) > 0 && t.quiet >= t.last:
		frame = g711.Encode(make([]int16, mixer.FrameSize))
		copy(frame, t.heard)
		t.heard = nil
	}
	t.quiet += mixer.FrameSize
	return frame
}

// needsClock tells whether the context mixes, or a termination of it
// plays a signal. rc.mu is held.
func (rc *relayContext) needsClock() bool {
	if rc.conference() {
		return true
	}
	for _, t := range rc.terms {
		if t.playback != nil {
			return true
		}
	}
	return false
}

// tick starts the clock once a change is in the store, so that a change
// which was given up for a store that failed sends nothing. The caller
// holds neither lock.
func (rc *relayContext) tick() {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	rc.startClock()
}

// startClock starts the clock of the context if it needs one and has
// none. rc.mu is held.
func (rc *relayContext) startClock() {
	if rc.ticking || rc.closed || !rc.needsClock() {
		return
	}
	if !rc.stopped.IsZero() {
		// No clock counts the ticks while none runs, so the time of day
		// does, once.
		rc.ticks += uint64(time.Since(rc.stopped) / tick)
	}
	rc.ticking = true
	go rc.run()
}

// run is the clock of the context. It stops once the context no longer
// needs it, or is gone.
func (rc *relayContext) run() {
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for range ticker.C {
		if !rc.step() {
			return
		}
	}
}

// outgoing is a packet that a tick sends.
type outgoing struct {
	to     *channel
	packet []byte
}

// step sends the packets of one tick and the Notify of each signal that
// has ended, and tells whether the clock goes on.
//
// The packets go out while rc.mu is held, so that once a Modify or a
// Subtract has returned, no packet of what the context did before goes
// out after it: a controller that stops an announcement, or takes a
// party out of a conference, sees the change take effect by the time it
// has the reply. The Notify goes out after, since it waits for the
// controller.
func (rc *relayContext) step() bool {
	rc.mu.Lock()
	if rc.closed {
		rc.ticking = false
		rc.mu.Unlock()
		return false
	}
	rc.ticks++
	now := rc.ticks
	var packets []outgoing
	var notifies []func()
	for _, t := range rc.terms {
		if t.playback == nil {
			continue
		}
		payload, ok := t.playback.Next()
		if !ok {
			t.playback, t.signals = nil, nil
			if t.events.detects(SignalCompleted) {
				url, n := t.events.Notify, Notify{Context: rc.id, Termination: t.id, RequestID: t.events.RequestID, Event: SignalCompleted}
				notifies = append(notifies, func() { rc.relay.notify(url, n) })
			}
			continue
		}
		if t.mode.sends() {
			packets = append(packets, outgoing{t.rtp, t.own.packet(t.sendPT, payload, now)})
		}
	}
	packets = append(packets, rc.mixTick(now)...)
	for _, t := range rc.terms {
		t.own.idle(now)
	}
	more := !rc.closed && rc.needsClock()
	rc.ticking = more
	if !more {
		rc.stopped = time.Now()
	}
	for _, p := range packets {
		p.to.send(p.packet)
	}
	rc.mu.Unlock()
	for _, notify := range notifies {
		notify()
	}
	return more
}

func (c *channel) setRemote(remote netip.AddrPort) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.remote = remote
}

// setLatch carries out what l asks. An empty l changes nothing. The
// packets that wait for a latching that l ends or asks again are
// dropped, as they would be had they come after it; setLatch tells how
// many, which count as packets that the latching did not take.
func (c *channel) setLatch(l Latch) (dropped int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch l {
	case NAPTOff:
		c.latched, c.latching = netip.AddrPort{}, ""
	case NAPTLatch, NAPTRelatch:
		c.latching = l
	case StopLatching:
		c.latching = ""
	default:
		return 0
	}
	for _, held := range c.candidates {
		dropped += len(held.packets)
	}
	c.forgetCandidates()
	if l != StopLatching {
		c.hasSSRC = false
	}
	return dropped
}

// forgetCandidates drops every packet that a latching holds. c.mu is
// held.
func (c *channel) forgetCandidates() {
	c.candidates, c.heldBytes, c.evicted = nil, 0, false
}

// passes tells whether the filter of the channel lets a packet from src
// through, and gives the address of the SDP: without a filter every
// packet passes, and with one only those from the address that the
// filter names, or from the address of the SDP when it names none, which
// is none while the channel has no remote address yet. A port filter
// then also keeps out a packet from another port than that of the
// destination, unless a latching waits to learn the port. other tells
// that a channel without address filter, which neither latched nor
// waits to, passed a packet whose source address is not that of the
// SDP.
func (c *channel) passes(src netip.AddrPort) (sdp netip.AddrPort, passes, other bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.portFiltering && c.latching == "" {
		if dst := c.destination(); !dst.IsValid() || dst.Port() != src.Port() {
			return c.remote, false, false
		}
	}
	if !c.filtering {
		other = c.remote.IsValid() && c.remote.Addr() != src.Addr() && !c.latched.IsValid() && c.latching == ""
		return c.remote, true, other
	}
	if c.source.IsValid() {
		return c.remote, c.source == src.Addr(), false
	}
	return c.remote, c.remote.IsValid() && c.remote.Addr() == src.Addr(), false
}

// maxCandidates bounds the sources whose packets a latching that
// waits for its confirmation holds. A new source beyond them takes the
// place of the one that was heard from least recently, whose packets
// are dropped: a source that sent once and stopped, as a phone of a call
// already released does, cannot keep the party of the call out.
const maxCandidates = 4

// maxHeldBytes bounds the size of the packets that a latching of one
// channel holds, whatever their sources. The packets of a party are of
// the sizes of RTP and RTCP: at the largest packet time that the SDP of
// this network lets a party use (sdp.MaxPtime), a PCMU packet is under
// 2 KB, so the most packets that a party sends before the latch takes
// it fit many times over. Without this bound a channel would hold up to
// 64 KB, the largest datagram, for each packet of each candidate. A
// packet that does not fit makes room by dropping the candidates heard
// from least recently; one that does not fit with the packets of its
// own source alone is dropped.
const maxHeldBytes = 64 << 10

// candidate is a source whose packets a latching holds until it has
// sent enough of them. heard is the arrival of its latest packet, in the
// count of the channel.
type candidate struct {
	packets [][]byte
	bytes   int
	heard   uint64
}

// latching is what latch did with a packet. before is where the channel
// sent before, and sdp the address of the SDP. latched tells that it
// latched onto the source of the packet, and earlier holds the packets
// of that source which waited for it, oldest first, to go on ahead of
// this one. held tells that the packet waits for the latching or was
// dropped by it, and is not to go on now. dropped counts the packets
// that never go on: those that others, the sources not taken, sent
// while the latching waited, those of the candidates that this packet
// took the place of, or this one, when it does not fit with the packets
// of its source. evicted names the candidates that this packet took the
// place of, the first time the latching lets one go.
type latching struct {
	before, sdp netip.AddrPort
	latched     bool
	earlier     [][]byte
	held        bool
	dropped     int
	others      []netip.AddrPort
	evicted     []netip.AddrPort
}

// latch takes src as the address to send to, if the latching that
// waits asks for it: NAPTLatch for any packet, NAPTRelatch for one from
// another source than the address the channel sends to. That latching
// is then done.
//
// SIMPLIFIED: H.248.37 (06/2008) 6.6.2. A channel whose relay confirms
// latches (Relay.latchConfirmation) takes a source only after confirm
// packets from it, rather than on the first packet, and holds those
// packets meanwhile; they go on at once when it latches, and the
// packets of the sources it did not take never go on. An RTCP channel
// takes at once the source whose report carries the SSRC of the RTP
// that its termination latched onto, which partner gives when known.
// The first packet is the one H.248.37 latches on. A node confirms only
// when its configuration asks it to: a party that sends a single packet
// before it stops, such as a phone that the network has released and
// that wakes up from a freeze and sends once before it handles the
// BYE, then cannot take the port of a new call to the same address.
func (c *channel) latch(src netip.AddrPort, packet []byte, partner uint32, hasPartner bool) latching {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := latching{before: c.destination(), sdp: c.remote}
	if c.latching != NAPTLatch && (c.latching != NAPTRelatch || src == l.before) {
		return l
	}
	held := c.candidates[src]
	var earlier [][]byte
	if held != nil {
		earlier = held.packets
	}
	confirmed := c.confirm < 2 || len(earlier)+1 >= c.confirm
	if hasPartner {
		if ssrc, ok := rtcpSSRC(packet); ok && ssrc == partner {
			confirmed = true
		}
	}
	if !confirmed {
		l.held = true
		c.hold(src, held, packet, &l)
		return l
	}
	for other, packets := range c.candidates {
		if other != src {
			l.dropped += len(packets.packets)
			l.others = append(l.others, other)
		}
	}
	c.latched, c.latching = src, ""
	c.forgetCandidates()
	c.ssrc, c.hasSSRC = rtpSSRC(packet)
	l.latched, l.earlier = true, earlier
	return l
}

// hold keeps a copy of packet with the packets of src, held, which is
// nil for a new source, and makes room for it as maxCandidates and
// maxHeldBytes ask. c.mu is held.
func (c *channel) hold(src netip.AddrPort, held *candidate, packet []byte, l *latching) {
	size := len(packet)
	if held != nil && held.bytes+size > maxHeldBytes || held == nil && size > maxHeldBytes {
		l.dropped++
		return
	}
	for held == nil && len(c.candidates) >= maxCandidates || c.heldBytes+size > maxHeldBytes {
		var oldest netip.AddrPort
		for a, cand := range c.candidates {
			if a != src && (!oldest.IsValid() || cand.heard < c.candidates[oldest].heard) {
				oldest = a
			}
		}
		gone := c.candidates[oldest]
		delete(c.candidates, oldest)
		c.heldBytes -= gone.bytes
		l.dropped += len(gone.packets)
		if !c.evicted {
			l.evicted = append(l.evicted, oldest)
		}
	}
	if len(l.evicted) > 0 {
		c.evicted = true
	}
	if held == nil {
		if c.candidates == nil {
			c.candidates = map[netip.AddrPort]*candidate{}
		}
		held = &candidate{}
		c.candidates[src] = held
	}
	c.arrivals++
	held.packets = append(held.packets, bytes.Clone(packet))
	held.bytes += size
	held.heard = c.arrivals
	c.heldBytes += size
}

// latchedSSRC is the SSRC of the RTP packet that the channel latched
// on, if it latched on one since its latching was last asked for.
func (c *channel) latchedSSRC() (uint32, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ssrc, c.hasSSRC
}

// rtpSSRC reads the SSRC of an RTP packet of version 2 (RFC 3550 5.1).
func rtpSSRC(b []byte) (uint32, bool) {
	if len(b) < 12 || b[0]>>6 != 2 {
		return 0, false
	}
	return binary.BigEndian.Uint32(b[8:12]), true
}

// rtcpSSRC reads the SSRC of the sender of the first report of an RTCP
// packet of version 2, a sender or a receiver report (RFC 3550 6.4).
// A compound RTCP packet starts with one of them (RFC 3550 6.1).
func rtcpSSRC(b []byte) (uint32, bool) {
	if len(b) < 8 || b[0]>>6 != 2 || (b[1] != 200 && b[1] != 201) {
		return 0, false
	}
	return binary.BigEndian.Uint32(b[4:8]), true
}

// destination is where the channel sends: the address it latched, or
// else that of the SDP. c.mu is held.
func (c *channel) destination() netip.AddrPort {
	if c.latched.IsValid() {
		return c.latched
	}
	return c.remote
}

// send writes b to the destination, once the channel has one.
func (c *channel) send(b []byte) {
	c.mu.Lock()
	dst := c.destination()
	c.mu.Unlock()
	if !dst.IsValid() {
		return
	}
	if _, err := c.conn.WriteToUDPAddrPort(b, dst); err == nil {
		c.sent.Add(1)
	}
}

// mixTick mixes one tick of a conference: each termination that sends
// and plays nothing gets the sum of the others that receive, never its
// own voice (mixer.Conference.Mix). rc.mu is held.
func (rc *relayContext) mixTick(now uint64) []outgoing {
	if !rc.conference() {
		for _, t := range rc.terms {
			t.heard, t.due = nil, 0
		}
		return nil
	}
	in := make(map[string][]byte, len(rc.terms))
	for id, t := range rc.terms {
		if frame := t.nextFrame(); frame != nil {
			in[string(id)] = frame
		}
	}
	mixed, err := rc.mix.Mix(in)
	if err != nil {
		rc.relay.log.Warn("mixing failed", "context", rc.id, "error", err.Error())
		return nil
	}
	var packets []outgoing
	for id, t := range rc.terms {
		if t.playback == nil && t.mode.sends() {
			packets = append(packets, outgoing{t.rtp, t.own.packet(t.sendPT, mixed[string(id)], now)})
		}
	}
	return packets
}

// close closes the sockets of a termination whose ports a party may
// still send to, and holds them back (holdback.go).
func (t *relayTermination) close() {
	t.rtp.conn.Close()
	t.rtcp.conn.Close()
	t.ctx.relay.releasePort(t.rtp.local.Port())
}

// giveUp closes the sockets of a termination that its controller never
// heard of, which nobody sends to, and gives its ports back at once.
func (t *relayTermination) giveUp() {
	t.rtp.conn.Close()
	t.rtcp.conn.Close()
	t.ctx.relay.ports.give(t.rtp.local.Port())
}

func (rc *relayContext) close() {
	for _, t := range rc.terms {
		t.close()
	}
}

func (rc *relayContext) giveUp() {
	for _, t := range rc.terms {
		t.giveUp()
	}
}

// view is the context as the API shows it. rc.mu is held.
func (rc *relayContext) view() Context {
	c := Context{ID: rc.id, Terminations: make(map[TerminationID]*Termination, len(rc.terms))}
	for id, t := range rc.terms {
		view := t.view()
		c.Terminations[id] = &view
	}
	return c
}

// saved is the context as the store keeps it, in the order of the
// termination IDs. Of each termination it holds what a relay created
// again under the same name needs to carry the media on: its ports, its
// mode, and the address it sends to now, which is the one it latched
// onto once it has, whether it latches, and the payload types of PCMU
// in what it receives and sends. What a termination plays is
// not kept (see restore).
// rc.mu is held.
func (rc *relayContext) saved() SavedContext {
	c := SavedContext{ID: rc.id, Terminations: make([]SavedTermination, 0, len(rc.terms))}
	for id, t := range rc.terms {
		_, remote, _, _, _ := t.rtp.view()
		saved := SavedTermination{ID: id, LocalRTP: t.rtp.local.Port(), Remote: remote, Mode: t.mode, ReceivePT: t.receivePT, SendPT: t.sendPT}
		if t.latchOff {
			saved.Latch = NAPTOff
		}
		saved.Filtering, saved.SourceAddress = t.rtp.filters()
		saved.PortFiltering = t.rtp.filtersPorts()
		c.Terminations = append(c.Terminations, saved)
	}
	slices.SortFunc(c.Terminations, func(a, b SavedTermination) int { return strings.Compare(string(a.ID), string(b.ID)) })
	return c
}

// view is the termination as the API shows it. ctx.mu is held.
func (t *relayTermination) view() Termination {
	v := Termination{ID: t.id, Mode: t.mode, Signals: t.signals, Events: t.events}
	v.Local, v.Remote, v.Latched, v.Packets, v.PacketsSent = t.rtp.view()
	v.RTCPLocal, v.RTCPRemote, v.RTCPLatched, v.RTCPPackets, _ = t.rtcp.view()
	v.RemoteSourceAddressFiltering, v.RemoteSourceAddress = t.rtp.filters()
	v.RemoteSourcePortFiltering = t.rtp.filtersPorts()
	v.Discarded = t.rtp.discarded.Load() + t.rtcp.discarded.Load()
	v.OtherSources = t.rtp.otherSources.Load() + t.rtcp.otherSources.Load()
	return v
}

func (c *channel) filters() (bool, netip.Addr) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.filtering, c.source
}

func (c *channel) filtersPorts() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.portFiltering
}

func (c *channel) view() (local, remote netip.AddrPort, latched bool, received, sent uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.local, c.destination(), c.latched.IsValid(), c.received.Load(), c.sent.Load()
}
