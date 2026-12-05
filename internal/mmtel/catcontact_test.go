package mmtel_test

import (
	"net/netip"
	"slices"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/mmtel"
	"github.com/yuu-biz/ims-practice/internal/sdp"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// TestNoToneWhenThe200OfTheMRFCSetsUpNoDialog: the 200 of the MRFC for
// the tone has a Contact that does not read, and no Record-Route, so the
// AS can send it neither the ACK nor a BYE, and its UA ends that call
// (sip.ErrUnreadableTarget). The AS has no tone then, and the caller
// gets the 180 and the 200 of the callee as without CAT.
func TestNoToneWhenThe200OfTheMRFCSetsUpNoDialog(t *testing.T) {
	mrfc := newUA(t, "mrfc", func(c *sip.IncomingCall) {
		c.SetContact(sip.NameAddr{URI: "sip:mrfc@[192.0.2.9]:5060"}, false)
		o, _ := sdp.AudioOffer("9", netip.MustParseAddrPort("192.0.2.9:40000"), []sdp.Codec{{PayloadType: sdp.PCMU, Name: sdp.NamePCMU, ClockRate: 8000}})
		o.AudioMedia().SetDirection("sendonly")
		c.Accept(sip.Body{Type: "application/sdp", Content: o.Bytes()})
	})
	as := startAS(t, toneHSS{}, mmtel.Config{MRFC: "sip:" + contactOf(t, mrfc)})
	callee := newUA(t, "bob", func(c *sip.IncomingCall) {
		if err := c.Progress(180, sip.Body{}); err != nil {
			return
		}
		offer, _ := sdp.Parse(c.Request.Body)
		a, _ := sdp.AudioAnswer(offer, "2", netip.MustParseAddrPort("192.0.2.2:4000"), pcmuOnly)
		c.Accept(sip.Body{Type: "application/sdp", Content: a.Bytes()})
	})
	caller := newUA(t, "alice", func(c *sip.IncomingCall) { c.Reject(480) })
	out, err := caller.Invite(viaAS(t, as, callee, "term", pcmuOffer(t, netip.MustParseAddrPort("192.0.2.1:4000"), pcmuOnly)))
	if err != nil {
		t.Fatal(err)
	}
	got := readAll(t, out)
	if !slices.Equal(statuses(got), []int{180, 200}) || len(got[0].Body) != 0 || len(got[1].Body) == 0 {
		t.Fatalf("the caller got %v, the 180 with body %q; want the 180 without SDP and the 200 with the callee's", statuses(got), got[0].Body)
	}
	out.Bye()
}
