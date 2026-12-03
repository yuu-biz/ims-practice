package recorder_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// fromCallee is a request of the call that the callee sends in its
// dialog, with its own tag in From and CSeq numbers of its own (RFC 3261
// 12).
func (c call) fromCallee(t *testing.T, method sip.Method, cseq int) *sip.Message {
	t.Helper()
	m, err := sip.Parse(fmt.Appendf(nil, "%s %s SIP/2.0\r\nVia: SIP/2.0/UDP %s;branch=%s\r\nMax-Forwards: 70\r\n"+
		"From: <%s>;tag=%s\r\nTo: <%s>;tag=caller\r\nCall-ID: %s\r\nCSeq: %d %s\r\nContent-Length: 0\r\n\r\n",
		method, alice, scscfAt, sip.NewBranch(), bob, c.toTag, alice, c.id, cseq, method))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestARefusedReInviteOfTheCalleeEndsNothing: the callee keeps CSeq
// numbers of its own, so its re-INVITE may have the number of the
// INVITE that started the recording. Refused, it ends nothing; the BYE
// later does.
func TestARefusedReInviteOfTheCalleeEndsNothing(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	w.activate(t, aliceTrace, alice)
	n := w.node(t, "a", nil, w.timing)
	c := newCall()
	want := cat(w.originating(t, n, c, alice), w.ack(t, n, c, 1))
	reinvite := c.fromCallee(t, sip.INVITE, 1)
	want = append(want,
		w.receive(n, scscfAt, reinvite),
		w.send(n, aliceUE, reinvite.Clone()),
		w.receive(n, aliceUE, sip.NewResponse(reinvite, 488, "")),
		w.send(n, scscfAt, sip.NewResponse(reinvite, 488, "")),
	)
	time.Sleep(2 * w.timing.Linger)
	want = append(want, w.bye(t, n, c, 2)...)
	holds(t, w.files(t, aliceTrace, 1)[0], want)
}

// TestACallThatTheNodeReleasesEnds: a node that releases a call itself
// sends the BYE both ways and receives the final responses; the final
// response to a BYE ends the recording whichever way it went.
func TestACallThatTheNodeReleasesEnds(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	w.activate(t, aliceTrace, alice)
	n := w.node(t, "a", nil, w.timing)
	c := newCall()
	want := cat(w.originating(t, n, c, alice), w.ack(t, n, c, 1))
	toCaller := c.fromCallee(t, sip.BYE, 1)
	toCallee := c.request(t, sip.BYE, 2, pcscfAt, true)
	want = append(want,
		w.send(n, aliceUE, toCaller),
		w.send(n, scscfAt, toCallee),
		w.receive(n, aliceUE, sip.NewResponse(toCaller, 200, "")),
		w.receive(n, scscfAt, sip.NewResponse(toCallee, 200, "")),
	)
	holds(t, w.files(t, aliceTrace, 1)[0], want)
}
