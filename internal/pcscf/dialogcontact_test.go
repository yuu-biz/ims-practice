package pcscf

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/sip"
)

// registeredContact is the contact that the UE of newOtherContactHarness
// registered for the one it gives in its dialogs: with a user part and
// "ob", where the other has neither, as pjsua does it.
func registeredContact(dialogContact string) string {
	_, hostport, _ := strings.Cut(dialogContact, "@")
	return "sip:+12025550104@" + hostport + ";ob"
}

// newOtherContactHarness is a callHarness whose UE gives another Contact
// in its dialogs than the one it registered.
func newOtherContactHarness(t *testing.T, cfg harnessConfig) *callHarness {
	cfg.association = func(a *Association) { a.Contact = registeredContact(a.Contact) }
	return newCallHarness(t, cfg)
}

// callRegisteredUE is callUE to the contact that this UE registered.
func (h *callHarness) callRegisteredUE() (*sip.OutgoingCall, *sip.IncomingCall) {
	h.t.Helper()
	dialogContact := h.ueContact
	h.ueContact = registeredContact(dialogContact)
	defer func() { h.ueContact = dialogContact }()
	return h.callUE()
}

// TestACKAndBYEReachAUEThatAnswersWithAnotherContact: the Request-URI of
// the ACK and the BYE is the Contact of the 200 (OK) (RFC 3261 12.2.1.1),
// which is not the contact that the UE registered. The BYE goes through
// another instance on the same Store, as one that has been recreated,
// and ends the dialog, its answered session and its relay context.
func TestACKAndBYEReachAUEThatAnswersWithAnotherContact(t *testing.T) {
	relay := newFakeRelay()
	h := newOtherContactHarness(t, harnessConfig{relay: relay})
	out, in := h.callRegisteredUE()
	acked := accept(in, answerTo(t, in.Request, ueMedia))
	answered(t, out, 200)
	waitACK(t, acked)
	ueDialog, ok := in.Dialog()
	key := keyOf(t, ueDialog, ok)

	_, recreated := h.instance()
	h.sendTo(recreated)
	if err := out.Bye(); err != nil {
		t.Fatal(err)
	}
	ended(t, "the UE's call", in.Done())
	if got := h.ueGot.request(t, sip.BYE).RequestURI; got != h.ueContact {
		t.Errorf("Request-URI of the BYE = %q, want the Contact of the 200, %q", got, h.ueContact)
	}
	h.waitNoDialog(key)
	relay.waitHeld(t, 0, time.Second)
	if n, err := h.store.AnsweredSessions(context.Background(), "pcscf."+domain); err != nil || n != 0 {
		t.Errorf("answered sessions = %d (%v), want 0", n, err)
	}
}

// TestBYEReachesAUEThatCallsWithAnotherContact is the same for the
// Contact of the INVITE of a calling UE.
func TestBYEReachesAUEThatCallsWithAnotherContact(t *testing.T) {
	h := newOtherContactHarness(t, harnessConfig{})
	out, in := h.call()
	acked := accept(in, answerTo(t, in.Request, coreMedia))
	answered(t, out, 200)
	waitACK(t, acked)
	ueDialog, ok := out.Dialog()
	key := keyOf(t, ueDialog, ok)
	if err := in.Bye(); err != nil {
		t.Fatal(err)
	}
	ended(t, "the UE's call", out.Done())
	h.waitNoDialog(key)
}

// TestReleaseReachesAUEThatAnswersWithAnotherContact: the BYE of TS
// 24.229 5.2.8.1.2 to the served UE.
func TestReleaseReachesAUEThatAnswersWithAnotherContact(t *testing.T) {
	h := newOtherContactHarness(t, harnessConfig{})
	out, in := h.callRegisteredUE()
	acked := accept(in, answerTo(t, in.Request, ueMedia))
	answered(t, out, 200)
	waitACK(t, acked)
	ueDialog, ok := in.Dialog()
	key := keyOf(t, ueDialog, ok)
	h.p.release(key, ResourcesLost, false, quiet())
	ended(t, "the UE's call", in.Done())
	ended(t, "the caller's call", out.Done())
	h.waitNoDialog(key)
}

// Test2xxThatGoesNoFurtherIsEndedAtAUEWithAnotherContact: the dialog was
// released before the UE answered, so the P-CSCF acknowledges the 200
// itself and ends the dialog with a BYE (crossedCancel).
func Test2xxThatGoesNoFurtherIsEndedAtAUEWithAnotherContact(t *testing.T) {
	h := newOtherContactHarness(t, harnessConfig{})
	out, in := h.callRegisteredUE()
	if err := in.Progress(183, answerTo(t, in.Request, ueMedia)); err != nil {
		t.Fatal(err)
	}
	ueDialog, ok := in.Dialog()
	key := keyOf(t, ueDialog, ok)
	if _, ok, _ := h.store.UpdateDialog(context.Background(), key, func(d *Dialog) { d.Released = true }); !ok {
		t.Fatal("no dialog after the 183")
	}
	acked := accept(in, sip.Body{})
	answered(t, out, 500)
	waitACK(t, acked)
	h.ueGot.request(t, sip.BYE)
}

// TestRequestOfNoDialogToAnUnregisteredContactIsDiscarded: a request to
// a contact that no UE registered gets through only within the dialog of
// a UE, towards that UE.
func TestRequestOfNoDialogToAnUnregisteredContactIsDiscarded(t *testing.T) {
	logs := newLogRecords()
	h := newOtherContactHarness(t, harnessConfig{configure: func(p *PCSCF) { p.log = slog.New(logs) }})
	out, in := h.callRegisteredUE()
	acked := accept(in, answerTo(t, in.Request, ueMedia))
	ok200 := answered(t, out, 200)
	waitACK(t, acked)

	stranger := dialRawUE(t, sip.UDP, h.pcscf.LocalAddr())
	bye := func(callID, from, to string, routes ...string) *sip.Message {
		m := &sip.Message{Method: sip.BYE, RequestURI: h.ueContact}
		m.Add("Max-Forwards", "70")
		for _, r := range routes {
			m.Add("Route", r)
		}
		m.Add("From", from)
		m.Add("To", to)
		m.Add("Call-ID", callID)
		m.Add("CSeq", "7 BYE")
		return m
	}
	callID, from, to := out.Request.Get("Call-ID"), out.Request.Get("From"), ok200.Get("To")
	own, scscf := "<sip:pcscf."+domain+":5060;lr>", "<sip:scscf."+domain+":5060;lr>"
	requests := map[string]*sip.Message{
		"another Call-ID":        bye(sip.NewCallID(), from, to, own),
		"another To tag":         bye(callID, from, "<"+impu+">;tag=other", own),
		"from the UE's own side": bye(callID, to, from, own),
		"on to another node":     bye(callID, from, to, own, scscf),
	}
	n := 0
	for name, m := range requests {
		n++
		stranger.send(stranger.request(m))
		logs.waitFor(t, n, discardedWithoutAssociation)
		if got := stranger.barrier(); len(got) != 0 {
			t.Errorf("%s: the P-CSCF answered %d, want nothing", name, got[0].StatusCode)
		}
	}
	select {
	case <-in.Done():
		t.Error("a request of no dialog ended the UE's call")
	default:
	}
}
