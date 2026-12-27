package ue_test

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/sdp"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/ue"
)

// TestA2xxWhoseContactDoesNotReadThroughTheWholeIMS: the callee answers
// with a 200 whose Contact has a host in brackets that is no IPv6
// address. The caller takes that URI as the remote target (RFC 3261
// 12.1.2), acknowledges the 200 and sends a BYE, both to the first Route
// with that URI as their Request-URI (12.2.1.1, 13.2.2.4), and its call
// fails with sip.ErrUnreadableTarget. The CSCFs pass the two along the
// route set, by its Route values, up to the last proxy, the callee's
// P-CSCF. There the Route is used up, and a request from the network
// is let in only when its Request-URI reads and leads to a UE that the
// P-CSCF serves: that URI does not read, so the P-CSCF discards the ACK and the BYE without a
// response, as it does any request that maps to no IP association. The
// callee, which never gets its ACK, ends the session itself after 64*T1
// with a BYE (13.3.1.4), which the caller, whose dialog is over, answers
// with 481.
func TestA2xxWhoseContactDoesNotReadThroughTheWholeIMS(t *testing.T) {
	const unreadable = "sip:001010000000002@[192.0.2.10]:5060"
	addr := network(t, time.Second)
	caller := newPartyWith(t, addr, impi, impu, password, ue.CallConfig{NoPreconditions: true})
	// A short T1 has the callee give up on the ACK after 64*T1 = 1.28 s.
	fast := sip.Timers{T1: 20 * time.Millisecond, T2: 160 * time.Millisecond, T4: 100 * time.Millisecond}
	callee := newPartyTweaked(t, addr, impi2, impu2, password2, ue.CallConfig{NoPreconditions: true},
		func(cfg *sip.UAConfig) { cfg.Timers = fast })
	answered := make(chan *sip.IncomingCall, 1)
	go func() {
		ic := <-callee.calls
		offer, err := sdp.Parse(ic.Request.Body)
		if err != nil {
			ic.Reject(488)
			return
		}
		answer, err := sdp.Answer(offer, "1", netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), callee.media.Port()))
		if err != nil {
			ic.Reject(488)
			return
		}
		ic.SetContact(sip.NameAddr{URI: unreadable}, false)
		answered <- ic
		ic.Accept(sip.Body{Type: "application/sdp", Content: answer.Bytes()})
	}()
	err := caller.ue.Call(context.Background(), caller.ua, caller.reg, impu2, caller.media, ue.ToneSpeech(time.Second), ue.CallOptions{})
	if !errors.Is(err, sip.ErrUnreadableTarget) {
		t.Fatalf("the call ended with %v, want sip.ErrUnreadableTarget", err)
	}
	for _, label := range []string{"> ACK", "> BYE"} {
		if m := caller.wire.find(t, label); m.RequestURI != unreadable || m.Get("Route") == "" {
			t.Errorf("%s went to %s with Route %q, want the Contact of the 200 behind the route set", label, m.RequestURI, m.Get("Route"))
		}
	}
	var in *sip.IncomingCall
	select {
	case in = <-answered:
	case <-time.After(5 * time.Second):
		t.Fatal("the callee got no call")
	}
	select {
	case <-in.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the callee's call did not end")
	}
	if !errors.Is(in.Err(), sip.ErrNoACK) {
		t.Errorf("the callee's call ended with %v, want sip.ErrNoACK", in.Err())
	}
	for _, m := range callee.wire.calls() {
		if m.label == "< ACK" || m.label == "< BYE" {
			t.Errorf("the callee got %s %s", m.label, m.message.RequestURI)
		}
	}
	caller.wire.find(t, "< BYE")
	caller.wire.find(t, "> 481 BYE")
	for _, m := range caller.wire.calls() {
		if cseq, _ := sip.ParseCSeq(m.message.Get("CSeq")); m.label[0] == '<' && m.message.StatusCode != 0 && cseq.Method == sip.BYE {
			t.Errorf("the caller's BYE got %d", m.message.StatusCode)
		}
	}
}
