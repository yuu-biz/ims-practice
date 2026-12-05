package mmtel_test

import (
	"testing"

	"github.com/yuu-biz/ims-practice/internal/ims"
	"github.com/yuu-biz/ims-practice/internal/mmtel"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// unreadableContact is a sip URI with a host in brackets that is no IPv6
// address, which does not read (sip.MalformedSIPURI).
var unreadableContact = sip.NameAddr{URI: "sip:x@[192.0.2.9]:5060"}

// TestNoConferenceWhenThe200OfTheMRFCSetsUpNoDialog: the 200 of the MRFC
// for the creator's media has a Contact that does not read, and no
// Record-Route, so the UA of the focus can send the MRFC neither the
// ACK nor a BYE, and ends that call (sip.ErrUnreadableTarget). The focus
// has no mixer for the creator, who gets the 503 of a conference that
// the MRFC did not set up.
func TestNoConferenceWhenThe200OfTheMRFCSetsUpNoDialog(t *testing.T) {
	mrfc := newUA(t, "mrfc", func(c *sip.IncomingCall) {
		c.SetContact(unreadableContact, false)
		c.Accept(audio("40000", "sendrecv"))
	})
	as := startAS(t, noServices{}, mmtel.Config{MRFC: "sip:" + contactOf(t, mrfc)})
	callee := newUA(t, "bob", func(c *sip.IncomingCall) { c.Reject(480) })
	alice := newParticipant(t, as, "alice", func(c *sip.IncomingCall) { c.Reject(480) })
	inv := viaAS(t, as, callee, "orig", audio("42000", "sendrecv"))
	inv.RequestURI, inv.To = ims.ConferenceFactoryURI(domain), ims.ConferenceFactoryURI(domain)
	out, err := alice.Invite(inv)
	if err != nil {
		t.Fatal(err)
	}
	if got := statuses(readAll(t, out)); len(got) != 1 || got[0] != 503 {
		t.Errorf("the creator got %v, want 503", got)
	}
}

// TestReferEndsWith500WhenThe200OfTheInvitedUserSetsUpNoDialog: the
// invited user's 200 has a Contact that does not read, and no
// Record-Route, so the UA of the focus ends that call (sip.ErrUnreadableTarget)
// and the user never joins. The last NOTIFY of the REFER says 500, a
// failure of the focus, and not the 200 of a user who is in.
func TestReferEndsWith500WhenThe200OfTheInvitedUserSetsUpNoDialog(t *testing.T) {
	mrfc := startConferenceMRFC(t)
	as := startAS(t, noServices{}, mmtel.Config{MRFC: "sip:" + contactOf(t, mrfc.ua)})
	conf, _, _ := aliceConference(t, as, func(c *sip.IncomingCall) {
		c.SetContact(unreadableContact, false)
		c.Accept(audio("41000", "sendrecv"))
	})
	r, err := conf.Refer(sip.ReferTo{URI: "sip:bob@" + domain})
	if err != nil || r.Response.StatusCode != 200 {
		t.Fatalf("REFER got %v, %v; want 200", r, err)
	}
	if got := referStatuses(t, r); len(got) == 0 || got[len(got)-1] != 500 {
		t.Errorf("REFER got NOTIFYs %v, want the last with 500", got)
	}
}
