package b2bua_test

import (
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/sip"
)

// A 2xx of the callee whose Contact does not read leaves the leg toward
// the callee with no dialog to go on in: the UA acknowledges it along
// the route set, sends a BYE after, and ends that leg
// (sip.ErrUnreadableTarget). The caller then gets 500 in the place of
// the 2xx, as for a 2xx that the role cannot pass on, and its call ends
// with that 500. The callee record-routed itself, so the ACK and the
// BYE reach it along the route set, and its call ends too.
func TestA2xxWhoseContactDoesNotReadReleasesTheCall(t *testing.T) {
	calls := make(chan *sip.IncomingCall, 1)
	callee := newUA(t, "callee", func(in *sip.IncomingCall) {
		calls <- in
		in.SetContact(sip.NameAddr{URI: "sip:callee@[192.0.2.10]:5060"}, true)
		in.Accept(answer)
	})
	b2b := newB2BUA(t, &hooks{}, contactOf(t, callee))
	caller := newUA(t, "caller", func(in *sip.IncomingCall) { in.Reject(480) })
	out, err := caller.Invite(invitation(t, b2b, nil))
	if err != nil {
		t.Fatal(err)
	}
	if _, final := finalOf(t, out); final.StatusCode != 500 {
		t.Errorf("the INVITE got %d, want 500", final.StatusCode)
	}
	select {
	case <-out.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the caller's call did not end")
	}
	in := within(t, "call at the callee", calls)
	endedByBYE(t, "the callee's call", in.Done(), in.EndedBy)
}
