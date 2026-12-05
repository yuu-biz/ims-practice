package sip

import (
	"errors"
	"testing"
	"time"
)

// telContact is a tel URI, which the Contact of a message that creates a
// dialog MUST NOT carry (RFC 3261 8.1.1.8, 12.1.1, 12.1.2): the sender
// is to give a SIP or SIPS URI.
const telContact = "tel:+12025550100"

// TestA2xxWithATelContact: the UAC takes the URI of the Contact of the
// 2xx as the remote target (RFC 3261 12.1.2), and nothing tells the
// receiver to check its scheme, so a tel URI is taken. With a route set
// the ACK and the later BYE go to the first Route with the tel URI as
// their Request-URI (12.2.1.1), and the call goes on until the BYE.
// Without one the request would go where the tel URI says, which names
// no host: the ACK does not go out and the call stays up, and the BYE
// that hangs up does not go out either; the call ends locally.
func TestA2xxWithATelContact(t *testing.T) {
	t.Run("with a route set", func(t *testing.T) {
		callerUA := newUA(t, testTimers, "001010000000001", noCalls)
		peer := rawSocket(t)
		out, invite := inviteRaw(t, callerUA, peer)
		answer2xx(t, peer, callerUA, invite, telContact, true)
		if ack := readDatagram(t, peer); ack.Method != ACK || ack.RequestURI != telContact || ack.Get("Route") != peerRoute(peer) {
			t.Fatalf("got %s with Route %q, want ACK %s with Route %q", startLine(ack), ack.Get("Route"), telContact, peerRoute(peer))
		}
		done := make(chan error, 1)
		go func() { done <- out.Bye() }()
		bye := readDatagram(t, peer)
		if bye.Method != BYE || bye.RequestURI != telContact || bye.Get("Route") != peerRoute(peer) {
			t.Fatalf("got %s with Route %q, want BYE %s with Route %q", startLine(bye), bye.Get("Route"), telContact, peerRoute(peer))
		}
		send(t, peer, NewResponse(bye, 200, ""), callerUA.Stack())
		if err := <-done; err != nil {
			t.Errorf("Bye: %v", err)
		}
	})
	t.Run("without a route set", func(t *testing.T) {
		callerUA := newUA(t, testTimers, "001010000000001", noCalls)
		peer := rawSocket(t)
		out, invite := inviteRaw(t, callerUA, peer)
		answer2xx(t, peer, callerUA, invite, telContact, false)
		expectSilence(t, peer, 200*time.Millisecond, "a tel URI names no host to send the ACK to")
		select {
		case <-out.Done():
			t.Fatalf("the call ended with %v, want it up", out.Err())
		default:
		}
		if err := out.Bye(); !errors.Is(err, ErrNotSIPURI) {
			t.Errorf("Bye: %v, want ErrNotSIPURI", err)
		}
		waitDone(t, out.Done(), "caller")
		expectSilence(t, peer, 200*time.Millisecond, "the BYE does not go out")
	})
}

// TestAnInviteWithATelContact is the same at the UAS: the remote target
// is the tel URI of the INVITE's Contact (RFC 3261 12.1.1). With a route
// set the callee's BYE goes to the first Route with that URI as its
// Request-URI; without one it does not go out, and the call ends
// locally.
func TestAnInviteWithATelContact(t *testing.T) {
	for _, routed := range []bool{true, false} {
		name := "without a route set"
		if routed {
			name = "with a route set"
		}
		t.Run(name, func(t *testing.T) {
			calls := make(chan *IncomingCall, 1)
			calleeUA := newUA(t, testTimers, callee, func(c *IncomingCall) {
				calls <- c
				c.Accept(answer)
			})
			peer := rawSocket(t)
			invite := rawInvite(peer)
			invite.RequestURI = calleeUA.cfg.Contact
			invite.Set("Contact", "<"+telContact+">")
			if routed {
				invite.Add("Record-Route", peerRoute(peer))
			}
			offer.addTo(invite)
			send(t, peer, invite, calleeUA.Stack())
			ok := readDatagram(t, peer)
			if ok.StatusCode != 200 {
				t.Fatalf("got %s, want 200", startLine(ok))
			}
			ack := ackFor2xx(invite, ok)
			via := Via{Transport: "UDP", Host: "127.0.0.1", Port: int(addrOf(peer).Port()), Params: Params{{Name: "branch", Value: NewBranch()}}}
			ack.Prepend("Via", via.String())
			send(t, peer, ack, calleeUA.Stack())
			in := <-calls
			if d, _ := in.Dialog(); d.RemoteTarget != telContact {
				t.Fatalf("remote target %q, want %q", d.RemoteTarget, telContact)
			}
			done := make(chan error, 1)
			go func() { done <- in.Bye() }()
			if !routed {
				if err := <-done; !errors.Is(err, ErrNotSIPURI) {
					t.Errorf("Bye: %v, want ErrNotSIPURI", err)
				}
				waitDone(t, in.Done(), "callee")
				expectSilence(t, peer, 200*time.Millisecond, "the BYE does not go out")
				return
			}
			bye := readDatagram(t, peer)
			if bye.Method != BYE || bye.RequestURI != telContact || bye.Get("Route") != peerRoute(peer) {
				t.Fatalf("got %s with Route %q, want BYE %s with Route %q", startLine(bye), bye.Get("Route"), telContact, peerRoute(peer))
			}
			send(t, peer, NewResponse(bye, 200, ""), calleeUA.Stack())
			if err := <-done; err != nil {
				t.Errorf("Bye: %v", err)
			}
		})
	}
}
