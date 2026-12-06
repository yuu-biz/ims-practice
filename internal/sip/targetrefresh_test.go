package sip

import (
	"testing"
	"time"
)

// refreshAnswer is how the user of the call answers one of two target
// refresh requests of the peer in TestOverlappingTargetRefreshes.
type refreshAnswer struct {
	// reinvite tells which request: the re-INVITE with Contact A, or
	// the UPDATE with Contact B.
	reinvite bool
	// answer is "2xx", "error", or, for the re-INVITE, "reliable": a
	// reliable provisional response, after which the re-INVITE waits
	// for its final response still.
	answer string
}

// RFC 6141 4.6 with two target refresh requests of the peer pending at
// once: a re-INVITE with Contact A and an UPDATE with Contact B, which
// RFC 3311 5.1 lets the peer send while the re-INVITE is pending, and
// the other way round. Each takes hold when the UA sends a reliable
// provisional response or a 2xx to it; one that the UA answers with an
// error instead changes nothing. A target that has taken hold stays, and
// of two that do, the one of the request that came later stays (RFC
// 3261 12.2.2 orders the requests by CSeq).
func TestOverlappingTargetRefreshes(t *testing.T) {
	a := func(answer string) refreshAnswer { return refreshAnswer{true, answer} }
	b := func(answer string) refreshAnswer { return refreshAnswer{false, answer} }
	for _, tc := range []struct {
		name        string
		updateFirst bool
		answers     []refreshAnswer
		// mid is the remote target after the first answer, and want the
		// one at the end: "A", "B", or "O" for the one before both.
		mid, want string
	}{
		{name: "B 2xx then A error", answers: []refreshAnswer{b("2xx"), a("error")}, mid: "B", want: "B"},
		{name: "A error then B 2xx", answers: []refreshAnswer{a("error"), b("2xx")}, mid: "B", want: "B"},
		{name: "A error then B error", answers: []refreshAnswer{a("error"), b("error")}, mid: "B", want: "O"},
		{name: "B error then A 2xx", answers: []refreshAnswer{b("error"), a("2xx")}, mid: "A", want: "A"},
		{name: "B error then A error", answers: []refreshAnswer{b("error"), a("error")}, mid: "A", want: "O"},
		{name: "A 2xx then B error", answers: []refreshAnswer{a("2xx"), b("error")}, mid: "B", want: "A"},
		{name: "A 2xx then B 2xx", answers: []refreshAnswer{a("2xx"), b("2xx")}, mid: "B", want: "B"},
		{name: "B 2xx then A 2xx", answers: []refreshAnswer{b("2xx"), a("2xx")}, mid: "B", want: "B"},
		{name: "A reliable then B error then A error", answers: []refreshAnswer{a("reliable"), b("error"), a("error")}, mid: "B", want: "A"},
		{name: "B error then A reliable then A error", answers: []refreshAnswer{b("error"), a("reliable"), a("error")}, mid: "A", want: "A"},
		{name: "B 2xx then A reliable then A error", answers: []refreshAnswer{b("2xx"), a("reliable"), a("error")}, mid: "B", want: "B"},
		{name: "A reliable then B 2xx then A error", answers: []refreshAnswer{a("reliable"), b("2xx"), a("error")}, mid: "B", want: "B"},
		// The UPDATE comes first, so the re-INVITE is the later request.
		{name: "B first: A error then B 2xx", updateFirst: true, answers: []refreshAnswer{a("error"), b("2xx")}, mid: "B", want: "B"},
		{name: "B first: B 2xx then A error", updateFirst: true, answers: []refreshAnswer{b("2xx"), a("error")}, mid: "A", want: "B"},
		{name: "B first: A 2xx then B 2xx", updateFirst: true, answers: []refreshAnswer{a("2xx"), b("2xx")}, mid: "A", want: "A"},
		{name: "B first: B error then A error", updateFirst: true, answers: []refreshAnswer{b("error"), a("error")}, mid: "A", want: "O"},
		{name: "B first: A error then B error", updateFirst: true, answers: []refreshAnswer{a("error"), b("error")}, mid: "B", want: "O"},
		{name: "B first: A reliable then B 2xx then A error", updateFirst: true, answers: []refreshAnswer{a("reliable"), b("2xx"), a("error")}, mid: "A", want: "A"},
		{name: "B first: A reliable then B error then A error", updateFirst: true, answers: []refreshAnswer{a("reliable"), b("error"), a("error")}, mid: "A", want: "A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handed := make(chan *InDialogRequest, 2)
			in, p := rawCall(t, testTimers, func(r *InDialogRequest) { handed <- r })
			original := p.target
			targetA := "sip:a@" + addrOf(p.peer).String()
			targetB := "sip:b@" + addrOf(p.peer).String()
			next := func(what string) *InDialogRequest {
				t.Helper()
				select {
				case r := <-handed:
					return r
				case <-time.After(2 * time.Second):
					t.Fatalf("the user did not get the %s", what)
					return nil
				}
			}
			var reinvite, update *Message
			var rA, rB *InDialogRequest
			sendA := func() {
				reinvite = p.request(INVITE, holdOffer, HeaderField{Name: "Contact", Value: "<" + targetA + ">"}, supports100rel)
				rA = next("re-INVITE")
			}
			sendB := func() {
				update = p.request(UPDATE, Body{}, HeaderField{Name: "Contact", Value: "<" + targetB + ">"})
				rB = next("UPDATE")
			}
			if tc.updateFirst {
				sendB()
				sendA()
			} else {
				sendA()
				sendB()
			}

			remoteTarget := func() string {
				d, _ := in.Dialog()
				return d.RemoteTarget
			}
			name := map[string]string{original: "O", targetA: "A", targetB: "B"}
			for i, ans := range tc.answers {
				switch {
				case ans.reinvite && ans.answer == "2xx":
					acked := make(chan error, 1)
					go func() {
						_, err := rA.Accept(holdAnswer)
						acked <- err
					}()
					if ok := readFinal(t, p, reinvite.Get("CSeq")); ok.StatusCode != 200 {
						t.Fatalf("re-INVITE got %s, want 200", startLine(ok))
					}
					ackFrom(p, reinvite)
					if err := returned(t, acked, "Accept"); err != nil {
						t.Fatalf("Accept: %v", err)
					}
				case ans.reinvite && ans.answer == "reliable":
					progressed := make(chan error, 1)
					go func() { progressed <- rA.Progress(180, Body{}) }()
					prov := readProvisional(t, p)
					prack := prackFrom(p, prov, Body{})
					readFinal(t, p, prack.Get("CSeq"))
					if err := returned(t, progressed, "Progress"); err != nil {
						t.Fatalf("Progress: %v", err)
					}
				case ans.reinvite:
					if err := rA.Reject(488); err != nil {
						t.Fatalf("Reject: %v", err)
					}
					if final := readFinal(t, p, reinvite.Get("CSeq")); final.StatusCode != 488 {
						t.Fatalf("re-INVITE got %s, want 488", startLine(final))
					}
					ackNonOK(t, p, reinvite)
				case ans.answer == "2xx":
					if _, err := rB.Accept(Body{}); err != nil {
						t.Fatalf("Accept: %v", err)
					}
					readFinal(t, p, update.Get("CSeq"))
				default:
					if err := rB.Reject(403); err != nil {
						t.Fatalf("Reject: %v", err)
					}
					readFinal(t, p, update.Get("CSeq"))
				}
				if got := name[remoteTarget()]; i == 0 && got != tc.mid {
					t.Errorf("after the first answer the remote target is %s, want %s", got, tc.mid)
				}
			}
			if got := name[remoteTarget()]; got != tc.want {
				t.Errorf("at the end the remote target is %s, want %s", got, tc.want)
			}
		})
	}
}
