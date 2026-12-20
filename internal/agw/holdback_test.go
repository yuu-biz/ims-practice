package agw

import (
	"errors"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/rtptest"
)

// waitForAdd adds a context once the relay has the ports for it, and
// fails if it has none within limit.
func waitForAdd(t *testing.T, r *Relay, limit time.Duration, terminations ...TerminationRequest) Context {
	t.Helper()
	deadline := time.Now().Add(limit)
	for {
		c, err := r.Add(terminations...)
		if err == nil {
			return c
		}
		if !errors.Is(err, ErrNoPort) || time.Now().After(deadline) {
			t.Fatalf("no context within %v: %v", limit, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// staleUE sends RTP every 20 ms to a port, as a UE does whose call the
// relay has lost, until the test stops it.
type staleUE struct {
	conn *net.UDPConn
	stop chan struct{}
	done sync.WaitGroup
}

func sendStale(t *testing.T, to netip.AddrPort) *staleUE {
	t.Helper()
	return sendStaleFrom(t, udp(t), to)
}

func sendStaleFrom(t *testing.T, conn *net.UDPConn, to netip.AddrPort) *staleUE {
	t.Helper()
	s := &staleUE{conn: conn, stop: make(chan struct{})}
	s.done.Add(1)
	go func() {
		defer s.done.Done()
		tick := time.NewTicker(20 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-s.stop:
				return
			case <-tick.C:
				s.conn.WriteToUDPAddrPort([]byte("audio of the call that was lost"), to)
			}
		}
	}()
	t.Cleanup(s.halt)
	return s
}

func (s *staleUE) halt() {
	select {
	case <-s.stop:
	default:
		close(s.stop)
	}
	s.done.Wait()
}

// heard tells whether anything reaches conn within d.
func heard(conn *net.UDPConn, d time.Duration) bool {
	conn.SetReadDeadline(time.Now().Add(d))
	buf := make([]byte, 1500)
	_, _, err := conn.ReadFromUDPAddrPort(buf)
	return err == nil
}

// TestARecreatedRelayKeepsAStaleUEOutOfANewCall: a relay that kept its
// contexts in memory loses them with its process. The UE of a call it
// had goes on sending to the port of its termination. The relay created
// again on the same range gives that port to no new call while the UE
// sends, so the audio of the new call does not reach that UE, and what
// that UE sends reaches nobody in the new call.
func TestARecreatedRelayKeepsAStaleUEOutOfANewCall(t *testing.T) {
	minPort, maxPort := rtptest.PortRange(t, 8) // four pairs
	first := relayOn(t, minPort, maxPort, nil)
	lost, err := first.Add(TerminationRequest{ID: Access}, TerminationRequest{ID: Core})
	if err != nil {
		t.Fatal(err)
	}
	stalePort := lost.Terminations[Access].Local
	stale := sendStale(t, stalePort)
	first.Close()

	again := relayOn(t, minPort, maxPort, nil)
	ue, network := udp(t), udp(t)
	call, err := again.Add(TerminationRequest{ID: Access, Remote: addr(ue)}, TerminationRequest{ID: Core, Remote: addr(network)})
	if err != nil {
		t.Fatal(err)
	}
	for id, term := range call.Terminations {
		if term.Local.Port() == stalePort.Port() {
			t.Fatalf("the %s termination of the new call took port %d, which the stale UE sends to", id, stalePort.Port())
		}
	}
	network.WriteToUDPAddrPort([]byte("audio of the new call"), call.Terminations[Core].Local)
	if got, _ := read(t, ue); string(got) != "audio of the new call" {
		t.Errorf("the UE of the new call got %q", got)
	}
	if heard(stale.conn, 200*time.Millisecond) {
		t.Error("the stale UE got audio of the new call")
	}
	if heard(network, 200*time.Millisecond) {
		t.Error("what the stale UE sends reached the network side of the new call")
	}
	counts := again.GuardCounts()
	if counts.StrayPorts != 1 || counts.ForeignLatches != 0 {
		t.Errorf("counts %+v, want one stray port and no latch onto a foreign source", counts)
	}
}

// TestAPortStaysHeldWhileItIsSentTo: the pair of a call that has ended
// serves no new call while its UE goes on sending to it, and does once
// the UE has been quiet for portCooldown.
func TestAPortStaysHeldWhileItIsSentTo(t *testing.T) {
	r := newRelay(t, 4) // two pairs, one call
	pair := []TerminationRequest{{ID: Access}, {ID: Core}}
	c, err := r.Add(pair...)
	if err != nil {
		t.Fatal(err)
	}
	stale := sendStale(t, c.Terminations[Access].Local)
	if _, err := r.Subtract(c.ID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(portCooldown + 500*time.Millisecond)
	if _, err := r.Add(pair...); !errors.Is(err, ErrNoPort) {
		t.Fatalf("an Add while the UE still sends got %v, want ErrNoPort", err)
	}
	stale.halt()
	waitForAdd(t, r, portCooldown+time.Second, pair...)
	if counts := r.GuardCounts(); counts.StrayPorts != 1 || counts.StrayPackets == 0 {
		t.Errorf("counts %+v, want one stray port and its packets", counts)
	}
}

// otherHost is a socket on 127.0.0.2, a source whose address differs
// from that of the sockets on 127.0.0.1. A system that routes only
// 127.0.0.1 to the loopback interface skips the test.
func otherHost(t *testing.T) *net.UDPConn {
	t.Helper()
	c, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.MustParseAddrPort("127.0.0.2:0")))
	if err != nil {
		t.Skipf("no second loopback address: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func filtering(on bool) *bool { return &on }

// TestTheFilterPassesTheAddressOfTheSDPOnly: a termination with Remote
// Source Address Filtering (TS 23.334 6.2.4) discards every packet until
// it has a remote address, and then those from any other address, which
// it neither latches onto nor passes on. The packets of its party pass
// both ways.
func TestTheFilterPassesTheAddressOfTheSDPOnly(t *testing.T) {
	r := newRelay(t, 4)
	ue, network := udp(t), udp(t)
	c, err := r.Add(TerminationRequest{ID: Access, RemoteSourceAddressFiltering: filtering(true)}, TerminationRequest{ID: Core, Remote: addr(network)})
	if err != nil {
		t.Fatal(err)
	}
	access, core := c.Terminations[Access].Local, c.Terminations[Core].Local
	if !c.Terminations[Access].RemoteSourceAddressFiltering || c.Terminations[Core].RemoteSourceAddressFiltering {
		t.Errorf("filtering access %v, core %v; want the access termination only",
			c.Terminations[Access].RemoteSourceAddressFiltering, c.Terminations[Core].RemoteSourceAddressFiltering)
	}

	ue.WriteToUDPAddrPort([]byte("before the SDP"), access)
	if heard(network, 200*time.Millisecond) {
		t.Error("a packet passed before the termination had a remote address")
	}
	// An SDP that names another address than the one the UE sends from.
	if _, err := r.Modify(c.ID, Access, TerminationRequest{Remote: netip.MustParseAddrPort("192.0.2.10:4000")}); err != nil {
		t.Fatal(err)
	}
	ue.WriteToUDPAddrPort([]byte("from another address"), access)
	if heard(network, 200*time.Millisecond) {
		t.Error("a packet from another address than the SDP's passed")
	}
	if v := viewOf(t, r, c.ID, Access); v.Latched || v.Discarded != 2 {
		t.Errorf("the access termination latched %v and discarded %d, want no latch and 2", v.Latched, v.Discarded)
	}

	if _, err := r.Modify(c.ID, Access, TerminationRequest{Remote: addr(ue)}); err != nil {
		t.Fatal(err)
	}
	ue.WriteToUDPAddrPort([]byte("from the UE"), access)
	if got, _ := read(t, network); string(got) != "from the UE" {
		t.Errorf("the network got %q", got)
	}
	network.WriteToUDPAddrPort([]byte("to the UE"), core)
	if got, _ := read(t, ue); string(got) != "to the UE" {
		t.Errorf("the UE got %q", got)
	}
	if got := r.GuardCounts().FilteredPackets; got != 2 {
		t.Errorf("the relay counts %d packets that a filter discarded, want 2", got)
	}

	// A Modify that turns it off lets every source through again.
	if _, err := r.Modify(c.ID, Access, TerminationRequest{Remote: netip.MustParseAddrPort("192.0.2.10:4000"), RemoteSourceAddressFiltering: filtering(false)}); err != nil {
		t.Fatal(err)
	}
	ue.WriteToUDPAddrPort([]byte("without the filter"), access)
	if got, _ := read(t, network); string(got) != "without the filter" {
		t.Errorf("the network got %q", got)
	}
}

func viewOf(t *testing.T, r *Relay, id string, tid TerminationID) Termination {
	t.Helper()
	for _, c := range r.Contexts() {
		if c.ID == id {
			return *c.Terminations[tid]
		}
	}
	t.Fatalf("no context %s", id)
	return Termination{}
}

// TestTheFilterKeepsAStaleUEOutOfANewCall: the UE of a call that a
// relay lost with its process was silent while the relay created again
// listened on its range, so the hold-back did not keep the port of its
// termination from a new call. Once that UE talks again, its packets come
// to the termination of the new call. The filter of that termination discards them: they
// reach nobody, the termination does not latch onto them, and the
// audio of the new call does not reach the stale UE.
func TestTheFilterKeepsAStaleUEOutOfANewCall(t *testing.T) {
	stale := otherHost(t)
	r := newRelay(t, 4)
	ue, network := udp(t), udp(t)
	call, err := r.Add(TerminationRequest{ID: Access, Remote: addr(ue), RemoteSourceAddressFiltering: filtering(true)},
		TerminationRequest{ID: Core, Remote: addr(network)})
	if err != nil {
		t.Fatal(err)
	}
	staleUE := sendStaleFrom(t, stale, call.Terminations[Access].Local)
	time.Sleep(100 * time.Millisecond)

	ue.WriteToUDPAddrPort([]byte("audio of the new call"), call.Terminations[Access].Local)
	for {
		got, _ := read(t, network)
		if string(got) == "audio of the new call" {
			break
		}
		t.Fatalf("the network side of the new call got %q", got)
	}
	network.WriteToUDPAddrPort([]byte("to the UE of the new call"), call.Terminations[Core].Local)
	if got, _ := read(t, ue); string(got) != "to the UE of the new call" {
		t.Errorf("the UE of the new call got %q", got)
	}
	if heard(staleUE.conn, 200*time.Millisecond) {
		t.Error("the stale UE got audio of the new call")
	}
	if counts := r.GuardCounts(); counts.FilteredPackets == 0 || counts.ForeignLatches != 0 {
		t.Errorf("counts %+v, want discarded packets and no latch onto a foreign source", counts)
	}
}

// TestTheFilterOfAUEBehindNATDecidesWhatItLatchesOnto: a termination
// towards a UE behind NAT filters on the address that the controller
// names, the outside address of the NAT, rather than on the address of
// the SDP, which is the UE's address inside it (TS 23.334 6.2.4). It
// latches onto the first packet that the filter passes, so a stale UE of
// another address that sends first takes neither the latch nor the call.
func TestTheFilterOfAUEBehindNATDecidesWhatItLatchesOnto(t *testing.T) {
	stale := otherHost(t)
	r := newRelay(t, 4)
	ue, network := udp(t), udp(t)
	nat := addr(ue).Addr()
	inside := netip.MustParseAddrPort("10.0.0.5:4000")
	call, err := r.Add(TerminationRequest{ID: Access, Remote: inside, Latch: NAPTLatch, RemoteSourceAddressFiltering: filtering(true), RemoteSourceAddress: nat},
		TerminationRequest{ID: Core, Remote: addr(network), Latch: NAPTOff})
	if err != nil {
		t.Fatal(err)
	}
	access, core := call.Terminations[Access].Local, call.Terminations[Core].Local
	if v := call.Terminations[Access]; !v.RemoteSourceAddressFiltering || v.RemoteSourceAddress != nat {
		t.Errorf("the access termination filters %v on %v, want on %v", v.RemoteSourceAddressFiltering, v.RemoteSourceAddress, nat)
	}

	stale.WriteToUDPAddrPort([]byte("a stale UE"), access)
	if heard(network, 200*time.Millisecond) {
		t.Error("a packet from another address than the NAT's passed")
	}
	ue.WriteToUDPAddrPort([]byte("from the NAT"), access)
	if got, _ := read(t, network); string(got) != "from the NAT" {
		t.Errorf("the network got %q", got)
	}
	network.WriteToUDPAddrPort([]byte("to the UE"), core)
	if got, _ := read(t, ue); string(got) != "to the UE" {
		t.Errorf("the UE behind NAT got %q", got)
	}
	if heard(stale, 200*time.Millisecond) {
		t.Error("the stale UE got the audio of the call")
	}
	if v := viewOf(t, r, call.ID, Access); !v.Latched || v.Discarded != 1 {
		t.Errorf("the access termination latched %v and discarded %d, want a latch and 1", v.Latched, v.Discarded)
	}
	if counts := r.GuardCounts(); counts.ForeignLatches != 1 {
		t.Errorf("counts %+v, want the one latch onto the NAT, whose address is not the SDP's", counts)
	}
}

// TestATerminationWithoutFilterCountsOtherSources: a termination that
// neither filters nor latches, as the one of a TrGW towards another
// network, passes a packet from another address than that of its SDP,
// since the peer need not send from where it receives, and counts it.
func TestATerminationWithoutFilterCountsOtherSources(t *testing.T) {
	peer := otherHost(t)
	r := newRelay(t, 4)
	home, sdp := udp(t), udp(t)
	call, err := r.Add(TerminationRequest{ID: Access, Remote: addr(sdp), Latch: NAPTOff},
		TerminationRequest{ID: Core, Remote: addr(home), Latch: NAPTOff})
	if err != nil {
		t.Fatal(err)
	}
	sdp.WriteToUDPAddrPort([]byte("from the address of the SDP"), call.Terminations[Access].Local)
	if got, _ := read(t, home); string(got) != "from the address of the SDP" {
		t.Errorf("the home side got %q", got)
	}
	peer.WriteToUDPAddrPort([]byte("from another address"), call.Terminations[Access].Local)
	if got, _ := read(t, home); string(got) != "from another address" {
		t.Errorf("the home side got %q", got)
	}
	if v := viewOf(t, r, call.ID, Access); v.OtherSources != 1 || v.Discarded != 0 {
		t.Errorf("the termination counts %d packets from other sources and discarded %d, want 1 and 0", v.OtherSources, v.Discarded)
	}
	if got := r.GuardCounts().OtherSourcePackets; got != 1 {
		t.Errorf("the relay counts %d packets from other sources, want 1", got)
	}
}
