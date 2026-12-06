package sip

import (
	"errors"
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
	// for its final response still. "info" is no answer but an INFO
	// that the UA sends within the dialog, to the remote target of the
	// moment, while both requests wait (reinvite does not count then).
	answer string
}

// RFC 6141 4.6 with two target refresh requests of the peer pending at
// once: a re-INVITE with Contact A and an UPDATE with Contact B, which
// RFC 3311 5.1 lets the peer send while the re-INVITE is pending, and
// the other way round. Each takes hold when the UA sends a reliable
// provisional response or a 2xx to it; one that the UA answers with an
// error instead changes nothing. A target that has taken hold stays. RFC
// 6141 names no rule for two that both take hold; the UA keeps the
// Contact of the later request, the last one that the peer sent,
// whatever the order of the answers.
func TestOverlappingTargetRefreshes(t *testing.T) {
	a := func(answer string) refreshAnswer { return refreshAnswer{true, answer} }
	b := func(answer string) refreshAnswer { return refreshAnswer{false, answer} }
	info := refreshAnswer{answer: "info"}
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
		// An INFO goes to the Contact of the later request, B, and makes
		// both final.
		{name: "INFO then A error then B error", answers: []refreshAnswer{info, a("error"), b("error")}, mid: "B", want: "B"},
		{name: "INFO then B error then A 2xx", answers: []refreshAnswer{info, b("error"), a("2xx")}, mid: "B", want: "B"},
		// The UPDATE comes first, so the re-INVITE is the later request.
		{name: "B first: INFO then B error then A error", updateFirst: true, answers: []refreshAnswer{info, b("error"), a("error")}, mid: "A", want: "A"},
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
				case ans.answer == "info":
					sent := make(chan error, 1)
					go func() {
						_, err := rA.Dialog().Send("INFO", Body{})
						sent <- err
					}()
					m := readRequest(t, p, "INFO")
					if got := name[m.RequestURI]; got != tc.mid {
						t.Errorf("the INFO went to %s, want %s", got, tc.mid)
					}
					p.respond(m, 200, Body{})
					if err := returned(t, sent, "Send"); err != nil {
						t.Fatalf("Send: %v", err)
					}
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

// While a target refresh request of the peer waits for its final
// response, the remote target can change by another way: a SUBSCRIBE of
// the peer with its own Contact, a target refresh request too (RFC 6665
// 3.1), which the UA takes at once, or a 2xx to an UPDATE of this UA,
// whose Contact refreshes the target (RFC 3261 12.2.1.2). An error
// response to the pending request then leaves that newer target.
func TestATargetThatChangesWhileARefreshWaitsStays(t *testing.T) {
	t.Run("SUBSCRIBE of the peer", func(t *testing.T) {
		handed := make(chan *InDialogRequest, 2)
		in, p := rawCall(t, testTimers, func(r *InDialogRequest) { handed <- r })
		target1 := "sip:t1@" + addrOf(p.peer).String()
		target3 := "sip:t3@" + addrOf(p.peer).String()
		reinvite := p.request(INVITE, holdOffer, HeaderField{Name: "Contact", Value: "<" + target1 + ">"})
		r := handedWithin(t, handed, "re-INVITE")
		subscribe := p.request(SUBSCRIBE, Body{}, HeaderField{Name: "Contact", Value: "<" + target3 + ">"}, HeaderField{Name: "Event", Value: "dialog"})
		sub := handedWithin(t, handed, "SUBSCRIBE")
		if err := r.Reject(488); err != nil {
			t.Fatalf("Reject: %v", err)
		}
		readFinal(t, p, reinvite.Get("CSeq"))
		ackNonOK(t, p, reinvite)
		if d, _ := in.Dialog(); d.RemoteTarget != target3 {
			t.Errorf("remote target is %s after the 488, want %s of the SUBSCRIBE", d.RemoteTarget, target3)
		}
		if err := sub.Reject(489); err != nil {
			t.Fatalf("Reject of the SUBSCRIBE: %v", err)
		}
		readFinal(t, p, subscribe.Get("CSeq"))
	})
	t.Run("SUBSCRIBE of the peer, then an UPDATE", func(t *testing.T) {
		// The UPDATE comes after the SUBSCRIBE, so the target of the
		// SUBSCRIBE is the one that an error to the UPDATE goes back to.
		handed := make(chan *InDialogRequest, 3)
		in, p := rawCall(t, testTimers, func(r *InDialogRequest) { handed <- r })
		target1 := "sip:t1@" + addrOf(p.peer).String()
		target3 := "sip:t3@" + addrOf(p.peer).String()
		target4 := "sip:t4@" + addrOf(p.peer).String()
		reinvite := p.request(INVITE, holdOffer, HeaderField{Name: "Contact", Value: "<" + target1 + ">"})
		r := handedWithin(t, handed, "re-INVITE")
		subscribe := p.request(SUBSCRIBE, Body{}, HeaderField{Name: "Contact", Value: "<" + target3 + ">"}, HeaderField{Name: "Event", Value: "dialog"})
		sub := handedWithin(t, handed, "SUBSCRIBE")
		update := p.request(UPDATE, Body{}, HeaderField{Name: "Contact", Value: "<" + target4 + ">"})
		u := handedWithin(t, handed, "UPDATE")
		if err := u.Reject(403); err != nil {
			t.Fatalf("Reject of the UPDATE: %v", err)
		}
		readFinal(t, p, update.Get("CSeq"))
		if d, _ := in.Dialog(); d.RemoteTarget != target3 {
			t.Errorf("remote target is %s after the 403, want %s of the SUBSCRIBE", d.RemoteTarget, target3)
		}
		if err := r.Reject(488); err != nil {
			t.Fatalf("Reject: %v", err)
		}
		readFinal(t, p, reinvite.Get("CSeq"))
		ackNonOK(t, p, reinvite)
		if d, _ := in.Dialog(); d.RemoteTarget != target3 {
			t.Errorf("remote target is %s after the 488, want %s of the SUBSCRIBE", d.RemoteTarget, target3)
		}
		if err := sub.Reject(489); err != nil {
			t.Fatalf("Reject of the SUBSCRIBE: %v", err)
		}
		readFinal(t, p, subscribe.Get("CSeq"))
	})
	t.Run("2xx to an UPDATE of the UA", func(t *testing.T) {
		handed := make(chan *InDialogRequest, 1)
		callerUA := newUA(t, testTimers, "001010000000001", noCalls)
		out, p := rawAnswer(t, callerUA, Invitation{OnRequest: func(r *InDialogRequest) { handed <- r }})
		target1 := "sip:t1@" + addrOf(p.peer).String()
		target5 := "sip:t5@" + addrOf(p.peer).String()
		done := make(chan error, 1)
		go func() {
			_, err := out.Update(Body{})
			done <- err
		}()
		update := readDatagram(t, p.peer)
		if update.Method != UPDATE {
			t.Fatalf("got %s, want the UPDATE", startLine(update))
		}
		reinvite := p.request(INVITE, holdOffer, HeaderField{Name: "Contact", Value: "<" + target1 + ">"})
		r := handedWithin(t, handed, "re-INVITE")
		p.respond(update, 200, Body{}, HeaderField{Name: "Contact", Value: "<" + target5 + ">"})
		if err := returned(t, done, "Update"); err != nil {
			t.Fatalf("Update: %v", err)
		}
		if err := r.Reject(488); err != nil {
			t.Fatalf("Reject: %v", err)
		}
		readFinal(t, p, reinvite.Get("CSeq"))
		ackNonOK(t, p, reinvite)
		if d, _ := out.Dialog(); d.RemoteTarget != target5 {
			t.Errorf("remote target is %s after the 488, want %s of the 2xx", d.RemoteTarget, target5)
		}
	})
}

// handedWithin waits for the next request that the user of the call got.
func handedWithin(t *testing.T, handed <-chan *InDialogRequest, what string) *InDialogRequest {
	t.Helper()
	select {
	case r := <-handed:
		return r
	case <-time.After(2 * time.Second):
		t.Fatalf("the user did not get the %s", what)
		return nil
	}
}

// RFC 6141 4.6 for a PRACK of this UA (RFC 3262 4): an UPDATE of the peer
// with Contact B waits for the user while the re-INVITE of the UA is
// pending, and a reliable 180 without a Contact comes, which leaves the
// target that the UPDATE gave. Its PRACK goes to B, so B holds when the
// user then rejects the UPDATE.
func TestAPRACKToTheNewTargetKeepsTheTargetRefresh(t *testing.T) {
	updates := make(chan *InDialogRequest, 1)
	ua := newUA(t, slowTimers, "001010000000001", noCalls)
	out, p := rawAnswer(t, ua, Invitation{OnRequest: func(r *InDialogRequest) { updates <- r }})
	targetB := "sip:b@" + addrOf(p.peer).String()
	done := reInvite(out, holdOffer)
	reinvite := readRequest(t, p, INVITE)
	update := p.request(UPDATE, Body{}, HeaderField{Name: "Contact", Value: "<" + targetB + ">"})
	r := handedWithin(t, updates, "UPDATE")
	progress := reliable(reinvite, 180, 1, p.target)
	progress.Remove("Contact")
	send(t, p.peer, progress, ua.Stack())
	prack := readRequest(t, p, PRACK)
	if prack.RequestURI != targetB {
		t.Fatalf("the PRACK went to %s, want %s", prack.RequestURI, targetB)
	}
	p.respond(prack, 200, Body{})
	if err := r.Reject(403); err != nil {
		t.Fatalf("Reject: %v", err)
	}
	readFinal(t, p, update.Get("CSeq"))
	if d, _ := out.Dialog(); d.RemoteTarget != targetB {
		t.Errorf("remote target is %s after the 403, want %s", d.RemoteTarget, targetB)
	}
	p.respond(reinvite, 500, Body{})
	finalOf(t, done)
}

// A CANCEL of this UA is no request to the new target: it goes to the
// Request-URI of the re-INVITE it cancels (RFC 3261 9.1), which the UA
// sent before an UPDATE of the peer moved the target. An error response
// to that UPDATE then leaves the target as it was.
func TestACANCELLeavesTheTargetRefreshOfThePeerOpen(t *testing.T) {
	updates := make(chan *InDialogRequest, 1)
	ua := newUA(t, slowTimers, "001010000000001", noCalls)
	out, p := rawAnswer(t, ua, Invitation{OnRequest: func(r *InDialogRequest) { updates <- r }})
	targetB := "sip:b@" + addrOf(p.peer).String()
	done := reInvite(out, holdOffer)
	reinvite := readRequest(t, p, INVITE)
	p.respond(reinvite, 180, Body{})
	update := p.request(UPDATE, Body{}, HeaderField{Name: "Contact", Value: "<" + targetB + ">"})
	r := handedWithin(t, updates, "UPDATE")
	if err := out.CancelReInvite(); err != nil {
		t.Fatalf("CancelReInvite: %v", err)
	}
	cancel := readRequest(t, p, CANCEL)
	if cancel.RequestURI != reinvite.RequestURI {
		t.Fatalf("the CANCEL went to %s, want %s of the re-INVITE", cancel.RequestURI, reinvite.RequestURI)
	}
	p.respond(cancel, 200, Body{})
	p.respond(reinvite, 487, Body{})
	if res := finalOf(t, done); res.resp == nil || res.resp.StatusCode != 487 {
		t.Fatalf("ReInvite returned %v, %v; want the 487", res.resp, res.err)
	}
	if err := r.Reject(403); err != nil {
		t.Fatalf("Reject: %v", err)
	}
	readFinal(t, p, update.Get("CSeq"))
	if d, _ := out.Dialog(); d.RemoteTarget != p.target {
		t.Errorf("remote target is %s after the 403, want %s", d.RemoteTarget, p.target)
	}
}

// A BYE of the peer answers the target refresh requests that wait for
// the user with 487 (RFC 3261 15.1.2), which are error responses: the
// target is then the one that had taken hold, the Contact of an UPDATE
// whose 2xx went before the BYE, or else the one from before both.
func TestABYEOfThePeerLeavesTheTargetThatHasTakenHold(t *testing.T) {
	for _, updateAccepted := range []bool{false, true} {
		name := "both waiting"
		if updateAccepted {
			name = "after a 2xx to the UPDATE"
		}
		t.Run(name, func(t *testing.T) {
			handed := make(chan *InDialogRequest, 2)
			in, p := rawCall(t, testTimers, func(r *InDialogRequest) { handed <- r })
			targetA := "sip:a@" + addrOf(p.peer).String()
			targetB := "sip:b@" + addrOf(p.peer).String()
			reinvite := p.request(INVITE, holdOffer, HeaderField{Name: "Contact", Value: "<" + targetA + ">"})
			rA := handedWithin(t, handed, "re-INVITE")
			update := p.request(UPDATE, Body{}, HeaderField{Name: "Contact", Value: "<" + targetB + ">"})
			rB := handedWithin(t, handed, "UPDATE")
			want := p.target
			if updateAccepted {
				want = targetB
				if _, err := rB.Accept(Body{}); err != nil {
					t.Fatalf("Accept: %v", err)
				}
				readFinal(t, p, update.Get("CSeq"))
			}
			bye := p.request(BYE, Body{})
			cseqs := []string{bye.Get("CSeq"), reinvite.Get("CSeq")}
			if !updateAccepted {
				cseqs = append(cseqs, update.Get("CSeq"))
			}
			got := finalByCSeq(t, p, cseqs...)
			if got[bye.Get("CSeq")] != 200 || got[reinvite.Get("CSeq")] != 487 || (!updateAccepted && got[update.Get("CSeq")] != 487) {
				t.Fatalf("got %v, want 200 to the BYE and 487 to each request that waited", got)
			}
			ackNonOK(t, p, reinvite)
			if err := rA.Reject(488); !errors.Is(err, ErrCallEnded) {
				t.Errorf("Reject after the BYE: %v, want ErrCallEnded", err)
			}
			if d, _ := in.Dialog(); d.RemoteTarget != want {
				t.Errorf("remote target is %s after the BYE, want %s", d.RemoteTarget, want)
			}
		})
	}
}
