package recorder_test

import (
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/trace/recorder"
)

// options is a request without a To tag from a source of its own, as a
// flood from anywhere brings them before any screen.
func options(t *testing.T, i int) *sip.Message {
	t.Helper()
	m, err := sip.Parse(fmt.Appendf(nil, "OPTIONS sip:%s SIP/2.0\r\nVia: SIP/2.0/UDP 192.0.2.200:%d;branch=%s\r\n"+
		"From: <sip:x@%s>;tag=x\r\nTo: <sip:%s>\r\nCall-ID: flood-%d\r\nCSeq: 1 OPTIONS\r\nContent-Length: 0\r\n\r\n",
		domain, 1024+i%60000, sip.NewBranch(), domain, domain, i))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestTheHoldsAreBounded: requests without a To tag that no role takes
// up, however many, open no more holds than the bound, and remember no
// more requests; the ones beyond it are counted. A request whose hold
// did not open is still recorded when the role hands it over, and a
// hold keeps no more messages than its own bound, counting the rest as
// lost.
func TestTheHoldsAreBounded(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	w.activate(t, aliceTrace, alice)
	// No hold runs out within the test.
	timing := still()
	timing.HoldLimit = time.Minute
	n := w.node(t, "a", nil, timing)
	flood := 2 * recorder.MaxSeen
	for i := range flood {
		m := options(t, i)
		n.r.Observer()(sip.Capture{Transport: sip.UDP, Source: netip.MustParseAddrPort("192.0.2.200:5060"), Destination: pcscfAt,
			Message: m, Wire: m.Bytes(), Time: w.now()})
	}
	requests, calls, seen := recorder.Holds(n.r)
	if requests > recorder.MaxHolds || calls > recorder.MaxHolds || seen > recorder.MaxSeen {
		t.Errorf("after %d requests the holds keep %d requests of %d Call-IDs and remember %d; want at most %d, %d and %d",
			flood, requests, calls, seen, recorder.MaxHolds, recorder.MaxHolds, recorder.MaxSeen)
	}
	if got, want := n.count(t, "ims_trace_holds_not_opened_total", `role="pcscf"`), float64(flood-recorder.MaxHolds); got != want {
		t.Errorf("holds not opened = %v, want %v", got, want)
	}

	// With every hold taken, the INVITE of the traced user opens none,
	// and is recorded all the same.
	c := newCall()
	want := w.originating(t, n, c, alice)
	want = append(want, w.bye(t, n, c, 2)...)
	if got := n.count(t, "ims_trace_recordings_started_total", `role="pcscf"`); got != 1 {
		t.Fatalf("recordings started = %v, want 1", got)
	}
	n.await(t, "ims_trace_messages_recorded_total", `role="pcscf"`, float64(len(want)))
}

// TestAHoldKeepsABoundedNumberOfMessages: the messages that come while
// a hold is open beyond its bound are lost, and counted so.
func TestAHoldKeepsABoundedNumberOfMessages(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	w.activate(t, aliceTrace, alice)
	n := w.node(t, "a", nil, w.timing)
	c := newCall()
	invite := c.request(t, sip.INVITE, 1, aliceUE, false)
	start := w.receive(n, aliceUE, invite)
	extra := 10
	for range recorder.MaxHeld + extra {
		w.send(n, aliceUE, c.response(invite, 100))
	}
	n.r.Begin(start, []string{alice})
	n.await(t, "ims_trace_messages_lost_total", `role="pcscf",reason="hold_full"`, float64(extra))
	n.await(t, "ims_trace_messages_recorded_total", `role="pcscf"`, float64(1+recorder.MaxHeld))
}
