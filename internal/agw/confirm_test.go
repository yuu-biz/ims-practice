package agw

import (
	"bytes"
	"encoding/binary"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/rtp"
	"github.com/yuu-biz/ims-practice/internal/rtptest"
)

// confirmingRelay is a relay on loopback with n ports of its own, on
// store, whose terminations latch only after confirm packets from one
// source.
func confirmingRelay(t *testing.T, minPort, maxPort uint16, store ContextStore, confirm int) *Relay {
	t.Helper()
	r, err := NewRelay(netip.MustParseAddr("127.0.0.1"), minPort, maxPort, nil, store, confirm, quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r
}

func rtpFrom(ssrc uint32, seq uint16) []byte {
	return rtp.Packet{SSRC: ssrc, SequenceNumber: seq, Payload: []byte{0xff}}.Marshal()
}

// receiverReport is an RTCP receiver report without report blocks from
// ssrc (RFC 3550 6.4.2).
func receiverReport(ssrc uint32) []byte {
	b := []byte{2 << 6, 201, 0, 1, 0, 0, 0, 0}
	binary.BigEndian.PutUint32(b[4:], ssrc)
	return b
}

// nothingFor checks that conn gets no packet for a while.
func nothingFor(t *testing.T, conn *net.UDPConn, why string) {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	buf := make([]byte, 1500)
	if n, src, err := conn.ReadFromUDPAddrPort(buf); err == nil {
		t.Fatalf("%s: %v got %x from %v", why, addr(conn), buf[:n], src)
	}
}

// TestAConfirmingRelayIgnoresASingleStalePacket: a phone of a call that
// the network has released, behind the same NAT as the party of a new
// call on the same port, wakes up and sends one packet before it
// handles the BYE. That packet comes first, but a relay that confirms
// latches takes the source that goes on sending, passes on every packet
// of it, and never passes the stale one on.
func TestAConfirmingRelayIgnoresASingleStalePacket(t *testing.T) {
	minPort, maxPort := rtptest.PortRange(t, 8)
	r := confirmingRelay(t, minPort, maxPort, nil, 3)
	stale, ue, network := udp(t), udp(t), udp(t)
	c, err := r.Add(
		TerminationRequest{ID: Access, Remote: netip.MustParseAddrPort("192.0.2.10:4000")},
		TerminationRequest{ID: Core, Remote: addr(network), Latch: NAPTOff})
	if err != nil {
		t.Fatal(err)
	}
	access, core := c.Terminations[Access].Local, c.Terminations[Core].Local

	stale.WriteToUDPAddrPort(rtpFrom(1, 100), access)
	nothingFor(t, network, "a packet that the latching holds went on")
	for seq := range uint16(3) {
		ue.WriteToUDPAddrPort(rtpFrom(2, seq), access)
	}
	for seq := range uint16(3) {
		if got, _ := read(t, network); !bytes.Equal(got, rtpFrom(2, seq)) {
			t.Fatalf("the network got %x, want packet %d of the UE", got, seq)
		}
	}
	nothingFor(t, network, "the stale packet went on after the latch")

	network.WriteToUDPAddrPort([]byte("to the party"), core)
	if got, _ := read(t, ue); string(got) != "to the party" {
		t.Errorf("the UE got %q", got)
	}
	nothingFor(t, stale, "the stale phone got the media of the new call")
	if got := r.GuardCounts().UnconfirmedPackets; got != 1 {
		t.Errorf("UnconfirmedPackets = %d, want the one stale packet", got)
	}
	if v := r.Contexts()[0].Terminations[Access]; v.Remote != addr(ue) || !v.Latched {
		t.Errorf("access sends to %v (latched %v), want %v", v.Remote, v.Latched, addr(ue))
	}
}

// TestRTCPLatchesOnTheSSRCOfTheLatchedRTP: once the RTP channel has
// taken its source, the RTCP channel takes at once the source of a
// report from the same SSRC (RFC 3550 6.1), while the report of
// another SSRC waits for the count.
func TestRTCPLatchesOnTheSSRCOfTheLatchedRTP(t *testing.T) {
	minPort, maxPort := rtptest.PortRange(t, 8)
	r := confirmingRelay(t, minPort, maxPort, nil, 3)
	ue, ueRTCP, stale, network := udp(t), udp(t), udp(t), udp(t)
	c, err := r.Add(
		TerminationRequest{ID: Access, Remote: netip.MustParseAddrPort("192.0.2.10:4000")},
		TerminationRequest{ID: Core, Remote: addr(network), Latch: NAPTOff})
	if err != nil {
		t.Fatal(err)
	}
	access := c.Terminations[Access]

	stale.WriteToUDPAddrPort(receiverReport(1), access.RTCPLocal)
	for seq := range uint16(3) {
		ue.WriteToUDPAddrPort(rtpFrom(2, seq), access.Local)
	}
	for range 3 {
		read(t, network)
	}
	ueRTCP.WriteToUDPAddrPort(receiverReport(2), access.RTCPLocal)
	deadline := time.Now().Add(2 * time.Second)
	for {
		v := r.Contexts()[0].Terminations[Access]
		// The count goes up just after the latch.
		if v.RTCPLatched && v.RTCPPackets > 0 {
			if v.RTCPRemote != addr(ueRTCP) || v.RTCPPackets != 1 {
				t.Errorf("RTCP latched onto %v with %d packets, want %v with the one report of the UE", v.RTCPRemote, v.RTCPPackets, addr(ueRTCP))
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the RTCP channel did not latch onto the report of the SSRC of the RTP")
		}
		time.Sleep(time.Millisecond)
	}
}

// TestRTCPWithoutRTPLatchesAfterTheCount: a party that sends no RTP, as
// one that holds the call does, still has its RTCP latched onto, after
// as many reports as the RTP would take.
func TestRTCPWithoutRTPLatchesAfterTheCount(t *testing.T) {
	minPort, maxPort := rtptest.PortRange(t, 8)
	r := confirmingRelay(t, minPort, maxPort, nil, 2)
	ueRTCP, network := udp(t), udp(t)
	c, err := r.Add(
		TerminationRequest{ID: Access, Remote: netip.MustParseAddrPort("192.0.2.10:4000")},
		TerminationRequest{ID: Core, Remote: addr(network), Latch: NAPTOff})
	if err != nil {
		t.Fatal(err)
	}
	access := c.Terminations[Access]
	ueRTCP.WriteToUDPAddrPort(receiverReport(7), access.RTCPLocal)
	ueRTCP.WriteToUDPAddrPort(receiverReport(7), access.RTCPLocal)
	deadline := time.Now().Add(2 * time.Second)
	for v := r.Contexts()[0].Terminations[Access]; !v.RTCPLatched || v.RTCPPackets < 2; v = r.Contexts()[0].Terminations[Access] {
		if time.Now().After(deadline) {
			t.Fatal("the RTCP channel did not latch after two reports")
		}
		time.Sleep(time.Millisecond)
	}
	if v := r.Contexts()[0].Terminations[Access]; v.RTCPRemote != addr(ueRTCP) || v.RTCPPackets != 2 {
		t.Errorf("RTCP latched onto %v with %d packets, want %v with both reports", v.RTCPRemote, v.RTCPPackets, addr(ueRTCP))
	}
}

// TestRelatchConfirmsTheNewSourceToo: a relatch keeps sending to the
// address the termination has, and passes on what comes from it, while
// it waits for its count from a new source.
func TestRelatchConfirmsTheNewSourceToo(t *testing.T) {
	minPort, maxPort := rtptest.PortRange(t, 8)
	r := confirmingRelay(t, minPort, maxPort, nil, 2)
	ue, moved, stale, network := udp(t), udp(t), udp(t), udp(t)
	c, err := r.Add(
		TerminationRequest{ID: Access, Remote: addr(ue)},
		TerminationRequest{ID: Core, Remote: addr(network), Latch: NAPTOff})
	if err != nil {
		t.Fatal(err)
	}
	access, core := c.Terminations[Access].Local, c.Terminations[Core].Local
	for seq := range uint16(2) {
		ue.WriteToUDPAddrPort(rtpFrom(2, seq), access)
	}
	for range 2 {
		read(t, network)
	}
	if _, err := r.Modify(c.ID, Access, TerminationRequest{Latch: NAPTRelatch}); err != nil {
		t.Fatal(err)
	}
	stale.WriteToUDPAddrPort(rtpFrom(1, 50), access)
	ue.WriteToUDPAddrPort(rtpFrom(2, 2), access)
	if got, _ := read(t, network); !bytes.Equal(got, rtpFrom(2, 2)) {
		t.Fatalf("the network got %x, want the packet from the address the termination sends to", got)
	}
	moved.WriteToUDPAddrPort(rtpFrom(2, 3), access)
	moved.WriteToUDPAddrPort(rtpFrom(2, 4), access)
	for seq := uint16(3); seq <= 4; seq++ {
		if got, _ := read(t, network); !bytes.Equal(got, rtpFrom(2, seq)) {
			t.Fatalf("the network got %x, want packet %d from the new source", got, seq)
		}
	}
	network.WriteToUDPAddrPort([]byte("to the new source"), core)
	if got, _ := read(t, moved); string(got) != "to the new source" {
		t.Errorf("the new source got %q", got)
	}
	nothingFor(t, stale, "the stale source got media")
}

// TestARecreatedRelayConfirmsItsLatches: the terminations that a relay
// opens again from the store latch anew, and confirm the latch as new
// ones do, so a stale phone that sends once to such a port while the
// party of the call is silent does not take it.
func TestARecreatedRelayConfirmsItsLatches(t *testing.T) {
	store := NewMemoryContextStore()
	minPort, maxPort := rtptest.PortRange(t, 8)
	first := confirmingRelay(t, minPort, maxPort, store, 3)
	stale, ue, network := udp(t), udp(t), udp(t)
	c, err := first.Add(
		TerminationRequest{ID: Access, Remote: netip.MustParseAddrPort("192.0.2.10:4000")},
		TerminationRequest{ID: Core, Remote: addr(network), Latch: NAPTOff})
	if err != nil {
		t.Fatal(err)
	}
	access, core := c.Terminations[Access].Local, c.Terminations[Core].Local
	first.Close()

	again := confirmingRelay(t, minPort, maxPort, store, 3)
	stale.WriteToUDPAddrPort(rtpFrom(1, 100), access)
	nothingFor(t, network, "a packet that the latching holds went on")
	for seq := range uint16(3) {
		ue.WriteToUDPAddrPort(rtpFrom(2, seq), access)
	}
	for seq := range uint16(3) {
		if got, _ := read(t, network); !bytes.Equal(got, rtpFrom(2, seq)) {
			t.Fatalf("the network got %x, want packet %d of the UE", got, seq)
		}
	}
	network.WriteToUDPAddrPort([]byte("to the party"), core)
	if got, _ := read(t, ue); string(got) != "to the party" {
		t.Errorf("the UE got %q", got)
	}
	nothingFor(t, stale, "the stale phone got the media of the call")
	if got := again.GuardCounts().UnconfirmedPackets; got != 1 {
		t.Errorf("UnconfirmedPackets = %d, want the one stale packet", got)
	}
}

// TestALatchHoldsTheSourcesItHasRoomFor: a latching that waits holds
// the packets of up to maxCandidates sources, and drops, without
// holding, those of any other source; when it takes one, the packets of
// the others are dropped as well.
func TestALatchHoldsTheSourcesItHasRoomFor(t *testing.T) {
	c := &channel{confirm: 2}
	c.setLatch(NAPTLatch)
	source := func(i int) netip.AddrPort {
		return netip.AddrPortFrom(netip.MustParseAddr("192.0.2.1"), uint16(4000+i))
	}
	for i := range maxCandidates {
		if l := c.latch(source(i), rtpFrom(uint32(i), 0), 0, false); !l.held || l.dropped != 0 {
			t.Fatalf("source %d: %+v, want its packet held", i, l)
		}
	}
	if l := c.latch(source(maxCandidates), rtpFrom(9, 0), 0, false); !l.held || l.dropped != 1 {
		t.Fatalf("a source beyond the room: %+v, want its packet dropped", l)
	}
	l := c.latch(source(0), rtpFrom(0, 1), 0, false)
	if !l.latched || l.held || len(l.earlier) != 1 || l.dropped != maxCandidates-1 || len(l.others) != maxCandidates-1 {
		t.Fatalf("the second packet of source 0: %+v, want the latch, its first packet, and the %d others dropped", l, maxCandidates-1)
	}
	if ssrc, ok := c.latchedSSRC(); !ok || ssrc != 0 {
		t.Errorf("latchedSSRC = %d, %v, want the SSRC 0 of source 0", ssrc, ok)
	}
	if l := c.latch(source(1), rtpFrom(1, 1), 0, false); l.latched || l.held {
		t.Errorf("a packet after the latch: %+v, want it to pass without a latch", l)
	}
}
