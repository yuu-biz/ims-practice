package sip

import (
	"strconv"
	"testing"
	"time"
)

// TestAReliableProvisionalResponseRefreshesTheTargetOfTheEarlyDialog: a
// reliable 180 creates the early dialog with its Contact as the remote
// target (RFC 3261 12.1.2). A later reliable 183 on that dialog replaces
// the target with the URI of its Contact, if it has one (RFC 6141 4.7
// and 4.9), and the PRACK for the 183, a request within the dialog that
// the UAC creates on receiving it (RFC 3262 4), already goes there. A
// Contact whose sip URI does not read is taken as written, as the 180
// that creates the dialog would be; the 2xx that confirms the dialog
// sets the target again, and one whose Contact reads keeps the call.
func TestAReliableProvisionalResponseRefreshesTheTargetOfTheEarlyDialog(t *testing.T) {
	for _, tt := range []struct {
		name    string
		contact string // "" for none; "moved" for a URI at the peer
		want    string // "" for the Contact of the 180
	}{
		{"a Contact", "moved", "moved"},
		{"no Contact", "", ""},
		{"a Contact that does not read", "sip:moved@[192.0.2.10]:5060", "sip:moved@[192.0.2.10]:5060"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			callerUA := newUA(t, testTimers, "001010000000001", noCalls)
			peer := rawSocket(t)
			out, invite := inviteRaw(t, callerUA, peer)
			at := "sip:" + callee + "@" + addrOf(peer).String()
			moved := "sip:moved@" + addrOf(peer).String()
			contact, want := tt.contact, tt.want
			if contact == "moved" {
				contact = moved
			}
			switch want {
			case "":
				want = at
			case "moved":
				want = moved
			}

			ring := forked(invite, 180, "callee", at, 1)
			ring.Add("Record-Route", peerRoute(peer))
			send(t, peer, ring, callerUA.Stack())
			prack := readDatagram(t, peer)
			if prack.Method != PRACK || prack.RequestURI != at {
				t.Fatalf("got %s %s, want PRACK %s for the 180", startLine(prack), prack.RequestURI, at)
			}
			send(t, peer, NewResponse(prack, 200, ""), callerUA.Stack())

			progress := NewResponse(invite, 183, "callee")
			if contact != "" {
				progress.Add("Contact", "<"+contact+">")
			}
			progress.Add("Require", "100rel")
			progress.Add("RSeq", strconv.Itoa(2))
			send(t, peer, progress, callerUA.Stack())
			prack = readDatagram(t, peer)
			if prack.Method != PRACK || prack.Get("RAck") != "2 1 INVITE" || prack.RequestURI != want || prack.Get("Route") != peerRoute(peer) {
				t.Fatalf("got %s %s with RAck %q and Route %q, want PRACK %s with 2 1 INVITE and Route %q",
					startLine(prack), prack.RequestURI, prack.Get("RAck"), prack.Get("Route"), want, peerRoute(peer))
			}
			send(t, peer, NewResponse(prack, 200, ""), callerUA.Stack())

			answer2xx(t, peer, callerUA, invite, at, true)
			if ack := readDatagram(t, peer); ack.Method != ACK || ack.RequestURI != at {
				t.Fatalf("got %s %s, want ACK %s", startLine(ack), ack.RequestURI, at)
			}
			select {
			case <-out.Done():
				t.Fatalf("the call ended with %v", out.Err())
			default:
			}
		})
	}
}

// TestAnUnreliableProvisionalResponseLeavesTheTargetOfTheEarlyDialog: the
// first 180 with a To tag creates the early dialog with its Contact as
// the remote target (RFC 3261 12.1.2). A later unreliable 180 with
// another Contact on the same dialog refreshes nothing (RFC 6141 4.7 and
// 4.9), so a request within the early dialog still goes to the first
// Contact.
func TestAnUnreliableProvisionalResponseLeavesTheTargetOfTheEarlyDialog(t *testing.T) {
	callerUA := newUA(t, testTimers, "001010000000001", noCalls)
	peer := rawSocket(t)
	out, invite := inviteRaw(t, callerUA, peer)
	at := "sip:" + callee + "@" + addrOf(peer).String()
	moved := "sip:moved@" + addrOf(peer).String()
	for _, contact := range []string{at, moved} {
		send(t, peer, forked(invite, 180, "callee", contact, 0), callerUA.Stack())
		if r := <-out.Responses(); r.StatusCode != 180 {
			t.Fatalf("got %s, want the 180", startLine(r))
		}
	}
	done := make(chan error, 1)
	go func() {
		_, err := out.Send("INFO", Body{})
		done <- err
	}()
	info := readDatagram(t, peer)
	if info.Method != "INFO" || info.RequestURI != at {
		t.Fatalf("got %s %s, want INFO %s", startLine(info), info.RequestURI, at)
	}
	send(t, peer, NewResponse(info, 200, ""), callerUA.Stack())
	if err := <-done; err != nil {
		t.Errorf("Send: %v", err)
	}
}

// TestA2xxWithoutAContactKeepsTheTargetOfTheEarlyDialog: the 2xx that
// confirms an early dialog replaces its remote target with the URI of
// its Contact only if it has one (RFC 6141 4.7 and 4.9), and otherwise
// confirms the dialog with the target and the route set recomputed as
// RFC 3261 13.2.2.4 says. A Contact that is no name-addr holds no URI,
// and is read the same way. So the call goes on with the target of the
// 180: the ACK and the BYE go to the first Route with that URI as their
// Request-URI. Without an early dialog, such a 2xx creates none
// (TestA2xxWithoutAContactCreatesNoDialog).
func TestA2xxWithoutAContactKeepsTheTargetOfTheEarlyDialog(t *testing.T) {
	for _, tt := range []struct {
		name    string
		contact string
	}{
		{"no Contact", ""},
		{"a Contact that is no name-addr", "<sip:moved@192.0.2.10:5060"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			callerUA := newUA(t, testTimers, "001010000000001", noCalls)
			peer := rawSocket(t)
			out, invite := inviteRaw(t, callerUA, peer)
			at := "sip:" + callee + "@" + addrOf(peer).String()
			ring := forked(invite, 180, "callee", at, 0)
			ring.Add("Record-Route", peerRoute(peer))
			send(t, peer, ring, callerUA.Stack())
			if r := <-out.Responses(); r.StatusCode != 180 {
				t.Fatalf("got %s, want the 180", startLine(r))
			}
			ok := NewResponse(invite, 200, "callee")
			if tt.contact != "" {
				ok.Add("Contact", tt.contact)
			}
			ok.Add("Record-Route", peerRoute(peer))
			answer.addTo(ok)
			send(t, peer, ok, callerUA.Stack())
			if ack := readDatagram(t, peer); ack.Method != ACK || ack.RequestURI != at || ack.Get("Route") != peerRoute(peer) {
				t.Fatalf("got %s %s with Route %q, want ACK %s with Route %q", startLine(ack), ack.RequestURI, ack.Get("Route"), at, peerRoute(peer))
			}
			expectSilence(t, peer, 200*time.Millisecond, "the call goes on")
			select {
			case <-out.Done():
				t.Fatalf("the call ended with %v", out.Err())
			default:
			}
			if got := responses(t, out); len(got) != 1 || got[0].StatusCode != 200 {
				t.Errorf("the caller got %v, want the 200", codes(got))
			}
			done := make(chan error, 1)
			go func() { done <- out.Bye() }()
			bye := readDatagram(t, peer)
			if bye.Method != BYE || bye.RequestURI != at {
				t.Fatalf("got %s %s, want BYE %s", startLine(bye), bye.RequestURI, at)
			}
			send(t, peer, NewResponse(bye, 200, ""), callerUA.Stack())
			if err := <-done; err != nil {
				t.Errorf("Bye: %v", err)
			}
		})
	}
}
