package agw

import (
	"net/netip"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/rtptest"
)

// TestThePortFilterOfAUEBehindNATKeepsTheLatchedPort: two UEs behind the
// same NAT reach the relay from the same outside address, so the address
// filter passes both. A termination towards one of them that also has
// Remote Source Port Filtering (TS 23.334 6.2.4) latches onto the first
// packet, from any port, and from then on passes only the port that it
// latched onto (H.248.37 (06/2008) 6.6.2): a stale UE behind the same
// NAT, which starts sending to the port after the latch, reaches nobody,
// and does not take the latch.
func TestThePortFilterOfAUEBehindNATKeepsTheLatchedPort(t *testing.T) {
	r := newRelay(t, 4)
	ue, stale, network := udp(t), udp(t), udp(t)
	nat := addr(ue).Addr()
	inside := netip.MustParseAddrPort("10.0.0.5:4000")
	call, err := r.Add(TerminationRequest{ID: Access, Remote: inside, Latch: NAPTLatch,
		RemoteSourceAddressFiltering: filtering(true), RemoteSourceAddress: nat, RemoteSourcePortFiltering: filtering(true)},
		TerminationRequest{ID: Core, Remote: addr(network), Latch: NAPTOff, RemoteSourceAddressFiltering: filtering(true), RemoteSourcePortFiltering: filtering(true)})
	if err != nil {
		t.Fatal(err)
	}
	access, core := call.Terminations[Access].Local, call.Terminations[Core].Local
	if !call.Terminations[Access].RemoteSourcePortFiltering || !call.Terminations[Core].RemoteSourcePortFiltering {
		t.Error("the terminations do not show the port filter")
	}

	ue.WriteToUDPAddrPort([]byte("from the UE"), access)
	if got, _ := read(t, network); string(got) != "from the UE" {
		t.Errorf("the network got %q", got)
	}
	stale.WriteToUDPAddrPort([]byte("a stale UE behind the same NAT"), access)
	if heard(network, 200*time.Millisecond) {
		t.Error("a packet from another port than the latched one passed")
	}
	network.WriteToUDPAddrPort([]byte("to the UE"), core)
	if got, _ := read(t, ue); string(got) != "to the UE" {
		t.Errorf("the UE got %q", got)
	}
	if heard(stale, 200*time.Millisecond) {
		t.Error("the stale UE got the audio of the call")
	}
	if v := viewOf(t, r, call.ID, Access); !v.Latched || v.Remote != addr(ue) || v.Discarded != 1 {
		t.Errorf("the access termination sends to %v (latched %v) and discarded %d, want the UE's port, a latch and 1", v.Remote, v.Latched, v.Discarded)
	}

	// A UE that moves tells it in a new SDP, and the P-CSCF asks for
	// NAPTRelatch: the port filter lets the first packet from another
	// port through, to be latched onto, and then keeps the new port.
	if _, err := r.Modify(call.ID, Access, TerminationRequest{Latch: NAPTRelatch}); err != nil {
		t.Fatal(err)
	}
	stale.WriteToUDPAddrPort([]byte("the UE from its new port"), access)
	if got, _ := read(t, network); string(got) != "the UE from its new port" {
		t.Errorf("the network got %q", got)
	}
	ue.WriteToUDPAddrPort([]byte("from the port before"), access)
	if heard(network, 200*time.Millisecond) {
		t.Error("a packet from the port before the relatch passed")
	}
}

// TestThePortFilterPassesThePortOfTheSDP: a termination that does not
// latch, with a port filter and without an address filter, as the one
// of a TrGW towards another network, passes what comes from the port of
// its SDP whatever the address, since the peer need not send from the
// address it receives on. A packet from another port, as one that the
// peer still sends for a call that a restarted TrGW lost, is discarded.
// RTCP is filtered on its own port, the one above that of the SDP.
func TestThePortFilterPassesThePortOfTheSDP(t *testing.T) {
	peer, otherPort := otherHost(t), udp(t)
	r := newRelay(t, 4)
	home, sdp := udp(t), udp(t)
	call, err := r.Add(TerminationRequest{ID: Access, Latch: NAPTOff, RemoteSourcePortFiltering: filtering(true)},
		TerminationRequest{ID: Core, Remote: addr(home), Latch: NAPTOff})
	if err != nil {
		t.Fatal(err)
	}
	access := call.Terminations[Access]
	sdp.WriteToUDPAddrPort([]byte("before the SDP"), access.Local)
	if heard(home, 200*time.Millisecond) {
		t.Error("a packet passed before the termination had a remote address")
	}
	// The SDP names the port of peer, on the address of sdp.
	remote := netip.AddrPortFrom(addr(sdp).Addr(), addr(peer).Port())
	if _, err := r.Modify(call.ID, Access, TerminationRequest{Remote: remote}); err != nil {
		t.Fatal(err)
	}
	peer.WriteToUDPAddrPort([]byte("from the port of the SDP"), access.Local)
	if got, _ := read(t, home); string(got) != "from the port of the SDP" {
		t.Errorf("the home side got %q", got)
	}
	otherPort.WriteToUDPAddrPort([]byte("from another port"), access.Local)
	if heard(home, 200*time.Millisecond) {
		t.Error("a packet from another port than the SDP's passed")
	}
	// RTCP from the RTP port of the peer is from another port than the
	// one above it.
	peer.WriteToUDPAddrPort([]byte("RTCP from the RTP port"), access.RTCPLocal)
	if heard(home, 200*time.Millisecond) {
		t.Error("RTCP from another port than the one above the SDP's passed")
	}
	if v := viewOf(t, r, call.ID, Access); v.Discarded != 3 || v.OtherSources != 1 {
		t.Errorf("the termination discarded %d and passed %d from other addresses, want 3 and 1", v.Discarded, v.OtherSources)
	}
}

// TestARecreatedRelayKeepsThePortFilter: the port filter is stored with
// the context, and a relay created again filters on the port that the
// reopened termination latches onto anew.
func TestARecreatedRelayKeepsThePortFilter(t *testing.T) {
	store := NewMemoryContextStore()
	minPort, maxPort := rtptest.PortRange(t, 8)
	first := relayOn(t, minPort, maxPort, store)
	ue, stale, network := udp(t), udp(t), udp(t)
	c, err := first.Add(TerminationRequest{ID: Access, RemoteSourcePortFiltering: filtering(true)},
		TerminationRequest{ID: Core, Remote: addr(network), Latch: NAPTOff})
	if err != nil {
		t.Fatal(err)
	}
	access := c.Terminations[Access].Local
	first.Close()
	if got := contextsOf(t, store); len(got) != 1 || !got[0].Terminations[0].PortFiltering {
		t.Fatalf("the store holds %+v, want the access termination with its port filter", got)
	}

	again := relayOn(t, minPort, maxPort, store)
	ue.WriteToUDPAddrPort([]byte("latches again"), access)
	if got, _ := read(t, network); string(got) != "latches again" {
		t.Fatalf("the network got %q", got)
	}
	stale.WriteToUDPAddrPort([]byte("from another port"), access)
	if heard(network, 200*time.Millisecond) {
		t.Error("a packet from another port than the latched one passed")
	}
	if v := viewOf(t, again, c.ID, Access); !v.RemoteSourcePortFiltering {
		t.Error("the reopened termination does not show the port filter")
	}
}
