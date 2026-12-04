package recorder_test

import (
	"context"
	"net/netip"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/metrics"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/trace/recorder"
)

// TestEachEndIsAnAddressOfItsHost: a node whose UDP socket listens on
// every interface sees its own end as 0.0.0.0, which names no host, and
// may send to an IPv4 address in its IPv6 form. The file gives each end
// as the address of its host: the node's own end is the address that
// it sends from toward the other end, with the port of its socket.
func TestEachEndIsAnAddressOfItsHost(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	w.activate(t, aliceTrace, alice)
	// The peers are on the loopback address, which the host always has
	// a route to; their port tells the interface.
	listening := netip.MustParseAddrPort("0.0.0.0:5060")
	own := netip.MustParseAddrPort("127.0.0.1:5060")
	ue := netip.MustParseAddrPort("127.0.0.1:5061")
	core := netip.MustParseAddrPort("127.0.0.1:5062")
	coreMapped := netip.AddrPortFrom(netip.AddrFrom16(core.Addr().As16()), core.Port())
	byPort := func(_ context.Context, c sip.Capture) (trace.Interface, bool) {
		peer := c.Source
		if c.Sent {
			peer = c.Destination
		}
		switch peer.Port() {
		case ue.Port():
			return trace.Gm, true
		case core.Port():
			return trace.Mw, true
		}
		return "", false
	}
	r, err := recorder.NewWithTiming(recorder.Config{
		NE: trace.PCSCF, SenderName: sender, Instance: "a",
		Sessions: trace.New(w.kv, w.cfg, trace.PCSCF), Store: w.kv, KV: w.cfg,
		FTPUser: ftpUser, FTPPassword: ftpPassword, FTPPort: w.ftpPort, Interface: byPort,
		Metrics: metrics.NewRegistry(), Log: quiet(),
	}, w.timing)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	observe := func(sent bool, peer netip.AddrPort, m *sip.Message) sip.Capture {
		c := sip.Capture{Transport: sip.UDP, Sent: sent, Source: peer, Destination: listening, Message: m, Wire: m.Bytes(), Time: w.now()}
		if sent {
			c.Source, c.Destination = listening, peer
		}
		r.Observer()(c)
		return c
	}

	call := newCall()
	register := call.request(t, sip.REGISTER, 1, ue, false)
	r.Begin(observe(false, ue, register), []string{alice})
	observe(true, coreMapped, register.Clone())
	observe(false, core, call.response(register, 200))
	observe(true, ue, call.response(register, 200))

	f := w.files(t, aliceTrace, 1)[0]
	want := [][2]string{{ue.String(), own.String()}, {own.String(), core.String()}, {core.String(), own.String()}, {own.String(), ue.String()}}
	if len(f.Session.Messages) != len(want) {
		t.Fatalf("the file holds %d messages, want %d", len(f.Session.Messages), len(want))
	}
	for i, m := range f.Session.Messages {
		if got := [2]string{m.Initiator.Address, m.Target.Address}; got != want[i] {
			t.Errorf("message %d goes from %s to %s, want from %s to %s", i+1, got[0], got[1], want[i][0], want[i][1])
		}
	}
}
