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
	s := &staleUE{conn: udp(t), stop: make(chan struct{})}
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
	counts := again.HoldBackCounts()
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
	if counts := r.HoldBackCounts(); counts.StrayPorts != 1 || counts.StrayPackets == 0 {
		t.Errorf("counts %+v, want one stray port and its packets", counts)
	}
}
