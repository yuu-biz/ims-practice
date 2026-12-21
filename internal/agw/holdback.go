package agw

import (
	"errors"
	"net"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// A party goes on sending RTP to a port for a while after its call has
// left the relay: the packets on their way when the BYE crossed them,
// and, for as long as its call lasts, a UE whose call the relay lost
// with its process. A relay that kept its contexts in memory and was
// created again under the same address hands out the ports from the
// bottom of its range again, where the calls it lost had theirs. A
// new termination on such a port latches onto the first packet that
// arrives (H.248.37 (06/2008) 6.6.2), the one of the UE of the lost
// call, and the audio of the new call goes to that UE.
//
// So a port goes to a new termination only once nothing has been sent
// to it for a while. The relay holds back the pair of a termination it
// closes, and at its start every pair of its range: it keeps both
// sockets open, reads what arrives and passes none of it on, and gives
// the pair back once its RTP port has been quiet for portCooldown. A
// pair that is still sent to stays held back until its sender stops.
const (
	// portCooldown is how long the RTP port of a pair that a termination
	// had, or that was sent to while the relay held it back, has to be
	// quiet. It is eight times the longest packet interval that the SDP
	// of this network lets a party use (a=maxptime, sdp.MaxPtime), so
	// that a sender that is still there is not taken for gone between
	// two of its packets, and short enough that a pair goes back to the
	// range a few seconds after its call.
	portCooldown = 2 * time.Second
	// portProbe is how long a relay listens on the ports of its range
	// when it starts, before it serves: two of the longest packet
	// intervals, in which a party that still sends to a port shows
	// itself. Nothing tells a relay that lost its contexts which ports
	// they had, so it learns them from what arrives. A port that nothing
	// is sent to in that time is free at once.
	portProbe = 500 * time.Millisecond
)

// heldPair is a pair of ports that the relay holds back.
type heldPair struct{ rtp, rtcp *net.UDPConn }

// GuardCounts are the events of the guards that keep the media of one
// call out of another: what an operator would count and raise an alarm
// on.
type GuardCounts struct {
	// StrayPorts counts the pairs that were sent to while the relay held
	// them back, and StrayPackets the RTP and RTCP packets that arrived
	// on them then, which the relay passed on to nobody.
	StrayPorts, StrayPackets uint64
	// ForeignLatches counts the latches onto a source whose address is
	// not the one of the SDP (read).
	ForeignLatches uint64
	// FilteredPackets counts the RTP and RTCP packets that the filter of
	// a termination discarded (TerminationRequest).
	FilteredPackets uint64
	// OtherSourcePackets counts the RTP and RTCP packets that a
	// termination without filter and without latching passed from
	// another address than the one of its SDP.
	OtherSourcePackets uint64
	// UnboundPorts counts the times that a pair which the relay was to
	// hold back could not be bound and stayed out of the range
	// (holdUnbound).
	UnboundPorts uint64
	// UnconfirmedPackets counts the RTP and RTCP packets that a latching
	// held and that went on to nobody: those of the sources it did not
	// take, those of the candidates it let go for want of room, those
	// that did not fit (channel.latch), and those that a controller's
	// change of the latching dropped (channel.setLatch).
	UnconfirmedPackets uint64
}

// guardCounts are the counts of a relay.
type guardCounts struct {
	strayPorts, strayPackets, foreignLatches, filteredPackets, otherSourcePackets, unboundPorts, unconfirmedPackets atomic.Uint64
}

// GuardCounts reads the counts of the guards of the relay.
func (r *Relay) GuardCounts() GuardCounts {
	return GuardCounts{
		StrayPorts:         r.guards.strayPorts.Load(),
		StrayPackets:       r.guards.strayPackets.Load(),
		ForeignLatches:     r.guards.foreignLatches.Load(),
		FilteredPackets:    r.guards.filteredPackets.Load(),
		OtherSourcePackets: r.guards.otherSourcePackets.Load(),
		UnboundPorts:       r.guards.unboundPorts.Load(),
		UnconfirmedPackets: r.guards.unconfirmedPackets.Load(),
	}
}

// probePorts holds back every pair of the range that no context has,
// for portProbe, and returns once each of them is free again or known
// to be sent to.
func (r *Relay) probePorts() {
	var probed sync.WaitGroup
	for _, port := range r.ports.takeAll() {
		probed.Add(1)
		r.holdPort(port, portProbe, probed.Done)
	}
	probed.Wait()
}

// releasePort holds back the pair of a termination that has closed its
// sockets.
func (r *Relay) releasePort(port uint16) {
	r.holdPort(port, portCooldown, func() {})
}

// holdPort binds the pair of port and gives it back to the range once
// its RTP port has been quiet for wait, or for portCooldown after the
// last packet that arrived. decided is called once: when the pair goes
// back, when the first packet arrives, or when the pair cannot be bound
// (holdUnbound).
func (r *Relay) holdPort(port uint16, wait time.Duration, decided func()) {
	rtp, rtcp, err := r.listenPair(port)
	if err != nil {
		r.holdUnbound(port, err)
		decided()
		return
	}
	p := &heldPair{rtp: rtp.conn, rtcp: rtcp.conn}
	r.heldMu.Lock()
	if r.stopped {
		r.heldMu.Unlock()
		p.rtp.Close()
		p.rtcp.Close()
		decided()
		return
	}
	r.held[port] = p
	again := r.unbound[port]
	delete(r.unbound, port)
	r.heldMu.Unlock()
	if again {
		r.log.Info("the relay holds back a port it could not bind before", "port", port,
			"quiet_for", wait.String())
	}
	go r.hold(port, p, wait, sync.OnceFunc(decided))
}

// holdUnbound keeps a pair out of the range when the relay cannot bind
// it to hold it back: another process on the host has one of its
// ports, or the relay has run out of file descriptors. A pair that is
// not bound cannot be listened on, so the relay does not know whether a
// party still sends to it, and it is not free. The relay tries to bind
// it again every portCooldown, and from then on holds it back as it
// holds the pair of a closed termination, for a full portCooldown.
func (r *Relay) holdUnbound(port uint16, err error) {
	r.heldMu.Lock()
	if r.stopped {
		r.heldMu.Unlock()
		return
	}
	first := !r.unbound[port]
	r.unbound[port] = true
	r.heldMu.Unlock()
	if first {
		r.guards.unboundPorts.Add(1)
		r.log.Warn("the relay cannot bind a port to hold it back: it goes to no new call until the relay can",
			"port", port, "error", err.Error(), "retry_every", portCooldown.String())
	}
	time.AfterFunc(portCooldown, func() {
		r.heldMu.Lock()
		stopped := r.stopped
		r.heldMu.Unlock()
		if !stopped {
			r.holdPort(port, portCooldown, func() {})
		}
	})
}

// hold reads the pair until its RTP port has been quiet long enough.
// The RTCP port is read so that what arrives there is counted and goes
// nowhere; a party sends RTCP every few seconds only (RFC 3550 6.2),
// so it does not decide when the pair is quiet.
func (r *Relay) hold(port uint16, p *heldPair, wait time.Duration, decided func()) {
	var packets atomic.Uint64
	go func() {
		buf := make([]byte, 1500)
		for {
			if _, _, err := p.rtcp.ReadFromUDPAddrPort(buf); err != nil {
				return
			}
			packets.Add(1)
		}
	}()
	// What arrives is only counted, so the end of a long datagram is
	// left unread.
	buf := make([]byte, 1500)
	since := time.Now()
	var first netip.AddrPort
	p.rtp.SetReadDeadline(since.Add(wait))
	for {
		_, src, err := p.rtp.ReadFromUDPAddrPort(buf)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			break
		}
		if err != nil {
			// The relay is closing (Close).
			decided()
			return
		}
		packets.Add(1)
		if !first.IsValid() {
			first = netip.AddrPortFrom(src.Addr().Unmap(), src.Port())
			r.guards.strayPorts.Add(1)
			r.log.Warn("stray RTP on a port the relay holds back: it goes to no new call until it is quiet",
				"port", port, "source", first.String(), "quiet_for", portCooldown.String())
			decided()
		}
		p.rtp.SetReadDeadline(time.Now().Add(portCooldown))
	}
	r.heldMu.Lock()
	stopped := r.stopped
	delete(r.held, port)
	r.heldMu.Unlock()
	p.rtp.Close()
	p.rtcp.Close()
	if !stopped {
		r.ports.give(port)
	}
	decided()
	if first.IsValid() {
		n := packets.Load()
		r.guards.strayPackets.Add(n)
		r.log.Info("a port the relay held back is quiet again", "port", port, "source", first.String(),
			"stray_packets", n, "held_for", time.Since(since).Round(time.Millisecond).String())
	}
}

// stopHolding closes the pairs that the relay holds back, as a process
// that stops does, and keeps it from holding any more.
func (r *Relay) stopHolding() {
	r.heldMu.Lock()
	r.stopped = true
	held := r.held
	r.held = map[uint16]*heldPair{}
	r.heldMu.Unlock()
	for _, p := range held {
		p.rtp.Close()
		p.rtcp.Close()
	}
}
