package sip

import (
	"errors"
	"net"
	"testing"
	"time"
)

// unreadableContacts are sip URIs that MalformedSIPURI reports: a host in
// brackets that is no IPv6 address, an IPv6 reference without its
// closing bracket, and a port above 65535.
var unreadableContacts = []string{
	"sip:callee@[192.0.2.10]:5060",
	"sip:callee@[2001:db8::1:5060",
	"sip:callee@192.0.2.10:99999",
}

// answer2xx has the raw peer answer invite with a 200 that carries
// contact, with no Contact when contact is "", and a Record-Route of the
// peer itself when routed. It returns the 200, which the test sends again
// as a retransmission.
func answer2xx(t *testing.T, peer *net.UDPConn, ua *UA, invite *Message, contact string, routed bool) *Message {
	t.Helper()
	ok := NewResponse(invite, 200, "callee")
	if contact != "" {
		ok.Add("Contact", "<"+contact+">")
	}
	if routed {
		ok.Add("Record-Route", peerRoute(peer))
	}
	answer.addTo(ok)
	send(t, peer, ok, ua.Stack())
	return ok
}

// peerRoute is a Record-Route value that names the raw peer as a loose
// router, as the last proxy on the way to the callee would put in.
func peerRoute(peer *net.UDPConn) string { return "<sip:" + addrOf(peer).String() + ";lr>" }

// inviteRaw has callerUA call the raw peer, and returns the call and the
// INVITE as the peer read it.
func inviteRaw(t *testing.T, callerUA *UA, peer *net.UDPConn) (*OutgoingCall, *Message) {
	t.Helper()
	out, err := callerUA.Invite(Invitation{RequestURI: "sip:" + callee + "@" + addrOf(peer).String(), From: caller, Body: offer})
	if err != nil {
		t.Fatal(err)
	}
	return out, readDatagram(t, peer)
}

// TestA2xxWhoseContactDoesNotReadIsAcknowledgedAndThenEndedWithABYE: the
// remote target is the Contact URI of the 2xx, and every request within
// the dialog carries it as its Request-URI (RFC 3261 12.1.2, 12.2.1.1).
// With a route set whose first URI has lr, the request goes to that
// Route, so the ACK that the UAC MUST send for the 2xx goes out with the
// Contact's URI as written (13.2.2.4). A dialog whose later requests no
// proxy can route is no dialog to go on with, so a BYE follows the ACK
// (13.2.2.4) and the call ends at once with ErrUnreadableTarget. A
// retransmission of the 2xx gets the ACK again, and no second BYE.
func TestA2xxWhoseContactDoesNotReadIsAcknowledgedAndThenEndedWithABYE(t *testing.T) {
	for _, contact := range unreadableContacts {
		t.Run(contact, func(t *testing.T) {
			callerUA := newUA(t, testTimers, "001010000000001", noCalls)
			peer := rawSocket(t)
			out, invite := inviteRaw(t, callerUA, peer)
			ok := answer2xx(t, peer, callerUA, invite, contact, true)
			for _, method := range []Method{ACK, BYE} {
				m := readDatagram(t, peer)
				if m.Method != method || m.RequestURI != contact || m.Get("Route") != peerRoute(peer) {
					t.Fatalf("got %s with Route %q, want %s %s with Route %q", startLine(m), m.Get("Route"), method, contact, peerRoute(peer))
				}
				if method == BYE {
					// The last proxy cannot route by that Request-URI.
					send(t, peer, NewResponse(m, 400, ""), callerUA.Stack())
				}
			}
			waitDone(t, out.Done(), "caller")
			if !errors.Is(out.Err(), ErrUnreadableTarget) {
				t.Errorf("the call ended with %v, want ErrUnreadableTarget", out.Err())
			}
			if got := responses(t, out); len(got) != 1 || got[0].StatusCode != 200 {
				t.Errorf("the caller got %v, want the 200", codes(got))
			}
			send(t, peer, ok, callerUA.Stack())
			if again := readDatagram(t, peer); again.Method != ACK || again.RequestURI != contact {
				t.Fatalf("the retransmitted 200 got %s, want the ACK again", startLine(again))
			}
			expectSilence(t, peer, 200*time.Millisecond, "the retransmitted 200 needs only its ACK")
		})
	}
}

// TestA2xxWhoseContactDoesNotReadWithoutARouteSetSendsNothing: with an
// empty route set the request goes where its Request-URI says (RFC 3261
// 12.2.1.1, 8.1.2), and that URI does not read. Neither the ACK nor a
// BYE can go out, and the call ends at once with ErrUnreadableTarget.
// The UAS, which gets no ACK, ends the session itself (13.3.1.4).
func TestA2xxWhoseContactDoesNotReadWithoutARouteSetSendsNothing(t *testing.T) {
	for _, contact := range unreadableContacts {
		t.Run(contact, func(t *testing.T) {
			callerUA := newUA(t, testTimers, "001010000000001", noCalls)
			peer := rawSocket(t)
			out, invite := inviteRaw(t, callerUA, peer)
			ok := answer2xx(t, peer, callerUA, invite, contact, false)
			waitDone(t, out.Done(), "caller")
			if !errors.Is(out.Err(), ErrUnreadableTarget) {
				t.Errorf("the call ended with %v, want ErrUnreadableTarget", out.Err())
			}
			send(t, peer, ok, callerUA.Stack())
			expectSilence(t, peer, 200*time.Millisecond, "nothing can be sent to a target that does not read")
		})
	}
}

// TestA2xxWhoseContactReadsKeepsTheCall: a Contact that reads, a sip or
// sips URI, with an IPv6 reference or without a user part, is the remote
// target of a call that goes on: the ACK and the later BYE go to the
// first Route with that URI as their Request-URI.
func TestA2xxWhoseContactReadsKeepsTheCall(t *testing.T) {
	for _, contact := range []string{
		"sip:callee@192.0.2.10:5060",
		"sips:callee@callee.example.org",
		"sip:callee@[2001:db8::1]:5060",
		"sip:192.0.2.10:5060",
	} {
		t.Run(contact, func(t *testing.T) {
			callerUA := newUA(t, testTimers, "001010000000001", noCalls)
			peer := rawSocket(t)
			out, invite := inviteRaw(t, callerUA, peer)
			answer2xx(t, peer, callerUA, invite, contact, true)
			if ack := readDatagram(t, peer); ack.Method != ACK || ack.RequestURI != contact {
				t.Fatalf("got %s, want ACK %s", startLine(ack), contact)
			}
			expectSilence(t, peer, 200*time.Millisecond, "the call goes on")
			select {
			case <-out.Done():
				t.Fatalf("the call ended with %v", out.Err())
			default:
			}
			done := make(chan error, 1)
			go func() { done <- out.Bye() }()
			bye := readDatagram(t, peer)
			if bye.Method != BYE || bye.RequestURI != contact {
				t.Fatalf("got %s, want BYE %s", startLine(bye), contact)
			}
			send(t, peer, NewResponse(bye, 200, ""), callerUA.Stack())
			if err := <-done; err != nil {
				t.Errorf("Bye: %v", err)
			}
		})
	}
}

// TestA2xxWithoutAContactCreatesNoDialog: the UAS MUST put a Contact in
// a 2xx that creates a dialog (RFC 3261 12.1.1). Without one there is no
// remote target, so no ACK goes out and the call ends at once with an
// error, after the user has the 2xx.
func TestA2xxWithoutAContactCreatesNoDialog(t *testing.T) {
	callerUA := newUA(t, testTimers, "001010000000001", noCalls)
	peer := rawSocket(t)
	out, invite := inviteRaw(t, callerUA, peer)
	answer2xx(t, peer, callerUA, invite, "", true)
	waitDone(t, out.Done(), "caller")
	if err := out.Err(); err == nil || errors.Is(err, ErrUnreadableTarget) {
		t.Errorf("the call ended with %v, want the error of a 2xx without a Contact", err)
	}
	if got := responses(t, out); len(got) != 1 || got[0].StatusCode != 200 {
		t.Errorf("the caller got %v, want the 200", codes(got))
	}
	expectSilence(t, peer, 200*time.Millisecond, "a 2xx without a dialog gets no ACK")
}

// TestA2xxToATargetRefreshWhoseContactDoesNotReadEndsTheCall: the 2xx to
// a target refresh request replaces the remote target with its Contact
// URI (RFC 3261 12.2.1.2), so after a 2xx whose Contact does not read
// the dialog has the same target as after such a 2xx to the INVITE. The
// 2xx to a re-INVITE gets its ACK (13.2.2.4, 14.1), and then, as for
// the UPDATE, a BYE goes to the first Route and the call ends with
// ErrUnreadableTarget. A retransmission of the 2xx to the re-INVITE gets
// the ACK again, and no second BYE.
func TestA2xxToATargetRefreshWhoseContactDoesNotReadEndsTheCall(t *testing.T) {
	const moved = "sip:moved@[192.0.2.10]:5060"
	for _, method := range []Method{INVITE, UPDATE} {
		t.Run(string(method), func(t *testing.T) {
			callerUA := newUA(t, testTimers, "001010000000001", noCalls)
			peer := rawSocket(t)
			out, invite := inviteRaw(t, callerUA, peer)
			at := "sip:" + callee + "@" + addrOf(peer).String()
			answer2xx(t, peer, callerUA, invite, at, true)
			if ack := readDatagram(t, peer); ack.Method != ACK {
				t.Fatalf("got %s, want the ACK of the INVITE", startLine(ack))
			}
			type result struct {
				resp *Message
				err  error
			}
			done := make(chan result, 1)
			go func() {
				var r result
				if method == INVITE {
					r.resp, r.err = out.ReInvite(offer2)
				} else {
					r.resp, r.err = out.Update(Body{})
				}
				done <- r
			}()
			refresh := readDatagram(t, peer)
			if refresh.Method != method || refresh.RequestURI != at {
				t.Fatalf("got %s, want %s %s", startLine(refresh), method, at)
			}
			ok := NewResponse(refresh, 200, "")
			ok.Add("Contact", "<"+moved+">")
			if method == INVITE {
				answer2.addTo(ok)
			}
			send(t, peer, ok, callerUA.Stack())
			want := []Method{BYE}
			if method == INVITE {
				want = []Method{ACK, BYE}
			}
			for _, w := range want {
				m := readDatagram(t, peer)
				if m.Method != w || m.RequestURI != moved || m.Get("Route") != peerRoute(peer) {
					t.Fatalf("got %s with Route %q, want %s %s with Route %q", startLine(m), m.Get("Route"), w, moved, peerRoute(peer))
				}
				if w == BYE {
					send(t, peer, NewResponse(m, 400, ""), callerUA.Stack())
				}
			}
			if r := <-done; r.err != nil || r.resp.StatusCode != 200 {
				t.Errorf("the %s got %v, %v; want its 200", method, r.resp, r.err)
			}
			waitDone(t, out.Done(), "caller")
			if !errors.Is(out.Err(), ErrUnreadableTarget) {
				t.Errorf("the call ended with %v, want ErrUnreadableTarget", out.Err())
			}
			if method == INVITE {
				send(t, peer, ok, callerUA.Stack())
				if again := readDatagram(t, peer); again.Method != ACK || again.RequestURI != moved {
					t.Fatalf("the retransmitted 200 got %s, want the ACK again", startLine(again))
				}
			}
			expectSilence(t, peer, 200*time.Millisecond, "the call has ended with one BYE")
		})
	}
}

// TestThe2xxSetsTheTargetOfTheEarlyDialog: a 180 creates the early
// dialog with its Contact as the remote target (RFC 3261 12.1.2), and
// the 2xx that confirms the dialog refreshes that target with its own
// Contact (RFC 6141 4.7 and 4.9). So a 180 whose Contact does not read
// followed by a 200 whose Contact reads gives a call that goes on, with
// the ACK and the BYE at the Contact of the 200; the other way round
// the call ends with ErrUnreadableTarget after the ACK and a BYE.
func TestThe2xxSetsTheTargetOfTheEarlyDialog(t *testing.T) {
	const unreadable = "sip:callee@[192.0.2.10]:5060"
	for _, tt := range []struct {
		name      string
		ringing   string
		answering string
		ends      bool
	}{
		{"a 200 that reads after a 180 that does not", unreadable, "", false},
		{"a 200 that does not read after a 180 that does", "", unreadable, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			callerUA := newUA(t, testTimers, "001010000000001", noCalls)
			peer := rawSocket(t)
			out, invite := inviteRaw(t, callerUA, peer)
			at := "sip:" + callee + "@" + addrOf(peer).String()
			ringing, answering := tt.ringing, tt.answering
			if ringing == "" {
				ringing = at
			}
			if answering == "" {
				answering = at
			}
			ring := forked(invite, 180, "callee", ringing, 0)
			ring.Add("Record-Route", peerRoute(peer))
			send(t, peer, ring, callerUA.Stack())
			if r := <-out.Responses(); r.StatusCode != 180 {
				t.Fatalf("got %s, want the 180", startLine(r))
			}
			answer2xx(t, peer, callerUA, invite, answering, true)
			if ack := readDatagram(t, peer); ack.Method != ACK || ack.RequestURI != answering {
				t.Fatalf("got %s %s, want ACK %s", startLine(ack), ack.RequestURI, answering)
			}
			if tt.ends {
				if bye := readDatagram(t, peer); bye.Method != BYE || bye.RequestURI != answering {
					t.Fatalf("got %s %s, want BYE %s", startLine(bye), bye.RequestURI, answering)
				}
				waitDone(t, out.Done(), "caller")
				if !errors.Is(out.Err(), ErrUnreadableTarget) {
					t.Errorf("the call ended with %v, want ErrUnreadableTarget", out.Err())
				}
				return
			}
			select {
			case <-out.Done():
				t.Fatalf("the call ended with %v", out.Err())
			default:
			}
			done := make(chan error, 1)
			go func() { done <- out.Bye() }()
			bye := readDatagram(t, peer)
			if bye.Method != BYE || bye.RequestURI != answering {
				t.Fatalf("got %s %s, want BYE %s", startLine(bye), bye.RequestURI, answering)
			}
			send(t, peer, NewResponse(bye, 200, ""), callerUA.Stack())
			if err := <-done; err != nil {
				t.Errorf("Bye: %v", err)
			}
		})
	}
}
