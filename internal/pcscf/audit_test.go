package pcscf

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/sip"
)

// auditInterval is the RelayAuditInterval of the tests of watchRelay:
// short, so that a test sees several audits within its wait.
const auditInterval = 20 * time.Millisecond

// newAuditedCall is a rawCall whose P-CSCF audits the relay context of
// the call every auditInterval, and stops when the test ends.
func newAuditedCall(t *testing.T) *rawCall {
	t.Helper()
	relay := newFakeRelay()
	c := newRawCallConfigured(t, only(relay), coreMedia, nil, func(cfg *Config) { cfg.RelayAuditInterval = auditInterval })
	c.relay = relay
	t.Cleanup(c.p.Close)
	c.ack()
	return c
}

// wantReleaseBYEs checks that each party of the call got a BYE of the
// release (TS 24.229 5.2.8.1.2).
func wantReleaseBYEs(t *testing.T, c *rawCall) {
	t.Helper()
	for what, requests := range map[string]<-chan *sip.Message{"the other party": c.toFar, "the UE": c.toUE} {
		m := nextRequest(t, what, requests)
		if m.Method != sip.BYE {
			t.Fatalf("%s got %s, want BYE", what, m.Method)
		}
		if got, want := m.Get("Reason"), reasonServiceUnavailable; got != want {
			t.Errorf("BYE to %s: Reason = %q, want %q", what, got, want)
		}
	}
}

// waitAudits waits until the relay has answered n more Audits than
// before.
func waitAudits(t *testing.T, relay *fakeRelay, before, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for relay.audited() < before+n {
		if time.Now().After(deadline) {
			t.Fatalf("the relay got %d audits, want %d", relay.audited()-before, n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestCallWhoseRelayLostTheContextIsReleased is TS 23.334 6.1.5.1: a
// relay that restarted without the contexts that it kept in its process
// answers the audit of the context of an answered call that it does not
// have it (agw.ErrNoContext), and the P-CSCF releases the call with a
// BYE to each party.
func TestCallWhoseRelayLostTheContextIsReleased(t *testing.T) {
	c := newAuditedCall(t)
	waitAudits(t, c.relay, 0, 2)
	noRequest(t, "the other party", c.toFar)

	c.relay.lose()
	wantReleaseBYEs(t, c)
	c.pcrf.waitReleased(t, "session-1")
}

// TestCallWhoseRelayMovedTheContextIsReleased: a relay that came back at
// another address with the contexts of its store has the context of the
// call, but the parties send to the address that their SDP names, where
// no relay is. The P-CSCF releases the call as one whose context is
// gone.
func TestCallWhoseRelayMovedTheContextIsReleased(t *testing.T) {
	c := newAuditedCall(t)
	waitAudits(t, c.relay, 0, 2)

	c.relay.moveTo(netip.MustParseAddr("127.0.0.2"))
	wantReleaseBYEs(t, c)
	c.relay.waitHeld(t, 0, time.Second)
}

// TestCallWhoseRelayDoesNotAnswerTheAuditGoesOn is TS 23.334 6.1.2 item
// 3: while the relay does not answer, the audits go on and the call
// stays, since a relay with a store may come back with the context.
func TestCallWhoseRelayDoesNotAnswerTheAuditGoesOn(t *testing.T) {
	c := newAuditedCall(t)
	c.relay.failAudits(errors.New("the relay does not answer"))
	before := c.relay.audited()
	waitAudits(t, c.relay, before, 3)
	noRequest(t, "the other party", c.toFar)
	noRequest(t, "the UE", c.toUE)

	c.relay.failAudits(nil)
	waitAudits(t, c.relay, c.relay.audited(), 2)
	noRequest(t, "the other party", c.toFar)
	c.relay.waitHeld(t, 1, time.Second)
}

// TestAuditEndsWithTheCall: the instance that subtracts the context of
// a call that has ended stops its audits first, so that no audit asks
// the relay for a context that the P-CSCF took away.
func TestAuditEndsWithTheCall(t *testing.T) {
	c := newAuditedCall(t)
	waitAudits(t, c.relay, 0, 1)
	c.send(c.ue, byeOf(c))
	if m := nextRequest(t, "the other party", c.toFar); m.Method != sip.BYE {
		t.Fatalf("the other party got %s, want the BYE of the UE", m.Method)
	}
	c.relay.waitHeld(t, 0, time.Second)
	after := c.relay.audited()
	time.Sleep(5 * auditInterval)
	if got := c.relay.audited(); got != after {
		t.Errorf("the relay got %d audits after the P-CSCF subtracted the context, want none", got-after)
	}
	noRequest(t, "the UE", c.toUE)
}

// TestAuditOfACallThatAnotherInstanceEndedStops: when another instance
// ends the call and subtracts its context, the next audit finds no
// context, the release finds no dialog, and no BYE goes out.
func TestAuditOfACallThatAnotherInstanceEndedStops(t *testing.T) {
	c := newAuditedCall(t)
	waitAudits(t, c.relay, 0, 1)
	key := DialogKey{CallID: c.invite.Get("Call-ID"), UETag: tagOf(c.invite.Get("From"))}
	d, ok, err := c.store.TakeDialog(context.Background(), key)
	if err != nil || !ok {
		t.Fatalf("TakeDialog = %v, %v", ok, err)
	}
	c.relay.Subtract(context.Background(), d.Relay.ID)

	waitAudits(t, c.relay, c.relay.audited(), 1)
	settled := c.relay.audited()
	time.Sleep(5 * auditInterval)
	if got := c.relay.audited(); got != settled {
		t.Errorf("the relay got %d audits after one found no context, want none", got-settled)
	}
	noRequest(t, "the other party", c.toFar)
	noRequest(t, "the UE", c.toUE)
}

// byeOf is the BYE of the UE in the call of c.
func byeOf(c *rawCall) *sip.Message {
	bye := &sip.Message{Method: sip.BYE, RequestURI: c.farContact}
	for _, name := range []string{"Call-ID", "From"} {
		bye.Set(name, c.invite.Get(name))
	}
	bye.Set("To", c.invite.Get("To")+";tag=callee")
	bye.Set("CSeq", "2 BYE")
	bye.Set("Max-Forwards", "70")
	return bye
}
