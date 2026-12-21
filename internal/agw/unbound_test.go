package agw

import (
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/rtptest"
)

// unboundPorts reads how many pairs the relay keeps out of its range
// because it could not bind them.
func unboundPorts(r *Relay) int {
	r.heldMu.Lock()
	defer r.heldMu.Unlock()
	return len(r.unbound)
}

// newRelayOn starts a relay on a range that the test has chosen, and
// closes it at the end of the test.
func newRelayOn(t *testing.T, minPort, maxPort uint16) *Relay {
	t.Helper()
	r, err := NewRelay(netip.MustParseAddr("127.0.0.1"), minPort, maxPort, nil, nil, 0, quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, c := range r.Contexts() {
			r.Subtract(c.ID)
		}
		r.Close()
	})
	return r
}

// freePorts reads how many pairs the range of the relay has free.
func freePorts(r *Relay) int { return r.ports.size() }

// waitForFreePorts fails unless the range of the relay has n free pairs
// within limit.
func waitForFreePorts(t *testing.T, r *Relay, n int, limit time.Duration) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for freePorts(r) != n {
		if time.Now().After(deadline) {
			t.Fatalf("%d free pairs after %v, want %d (%d unbound)", freePorts(r), limit, n, unboundPorts(r))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestAPortThatCannotBeBoundGoesToNoNewCall: a pair that the relay
// cannot bind when it starts is not taken for free. The relay cannot
// listen on it, so it does not know whether a UE still sends to it.
// The pair serves a new call only once the relay has bound it and it
// has been quiet for portCooldown.
func TestAPortThatCannotBeBoundGoesToNoNewCall(t *testing.T) {
	minPort, maxPort := rtptest.PortRange(t, 4) // two pairs, one call
	blocker, err := net.ListenUDP("udp4", &net.UDPAddr{Port: int(minPort)})
	if err != nil {
		t.Fatal(err)
	}
	r := newRelayOn(t, minPort, maxPort)
	if got := unboundPorts(r); got != 1 {
		t.Fatalf("%d unbound pairs, want 1", got)
	}
	if got := freePorts(r); got != 1 {
		t.Fatalf("%d free pairs, want only the one that the relay could bind", got)
	}
	if _, err := r.Add(TerminationRequest{ID: Access}, TerminationRequest{ID: Core}); !errors.Is(err, ErrNoPort) {
		t.Fatalf("Add with a pair unbound: %v, want ErrNoPort", err)
	}

	blocker.Close()
	if _, err := r.Add(TerminationRequest{ID: Access}, TerminationRequest{ID: Core}); !errors.Is(err, ErrNoPort) {
		t.Fatalf("Add right after the port is free on the host: %v, want ErrNoPort until it has been held back", err)
	}
	waitForAdd(t, r, 2*portCooldown+time.Second, TerminationRequest{ID: Access}, TerminationRequest{ID: Core})
	if got := unboundPorts(r); got != 0 {
		t.Errorf("%d unbound pairs once the relay has bound them, want 0", got)
	}
	if counts := r.GuardCounts(); counts.UnboundPorts != 1 {
		t.Errorf("counts %+v, want one unbound pair", counts)
	}
}
