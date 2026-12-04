package pcscf

import (
	"context"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/sip"
)

// TestARequestWhoseNextHopDoesNotReadGets400: the P-CSCF routes a request
// from the UE by its top Route, or by its Request-URI when the
// registration gave no Service-Route, and a request within a dialog the
// same way (RFC 3261 16.6 step 7). A request to the UE goes to the
// contact in its Request-URI. When that URI is a SIP URI with a host in
// brackets that is no IPv6 address, the P-CSCF cannot proxy the request
// (16.3 item 1) and answers 400 (21.4.1), sending nothing on. A next hop
// that reads still goes on, or gets 504, 404 or 480 when it leads
// nowhere.
func TestARequestWhoseNextHopDoesNotReadGets400(t *testing.T) {
	forwarded := make(chan *sip.Message, 16)
	scscf := newStack(t, func(st *sip.ServerTransaction) {
		forwarded <- st.Request
		st.Respond(sip.NewResponse(st.Request, 200, sip.NewTag()))
	})
	locate := locatorFunc(func(host string) []sip.Destination {
		if host != domain {
			return nil
		}
		return []sip.Destination{{Transport: sip.UDP, Addr: scscf.LocalAddr()}}
	})
	store := NewMemoryStore()
	p := newPCSCF(t, Config{Host: "pcscf." + domain, Port: 5060, VisitedNetworkID: domain}, locate, store, nil, quiet())
	pcscfStack := newPCSCFStack(t, p)
	p.SetStack(pcscfStack)
	ue := newStack(t, func(st *sip.ServerTransaction) {
		forwarded <- st.Request
		st.Respond(sip.NewResponse(st.Request, 200, sip.NewTag()))
	})
	contact := "sip:001010000000001@" + ue.LocalAddr().String()
	store.PutAssociation(context.Background(), Association{
		Source:           sip.Destination{Transport: sip.UDP, Addr: ue.LocalAddr()},
		SentBy:           ue.LocalAddr().String(),
		Contact:          contact,
		PrivateIdentity:  impi,
		PublicIdentities: []string{impu},
		Expires:          time.Now().Add(time.Hour),
	})
	network := newStack(t, func(*sip.ServerTransaction) {})
	const unreadable = "sip:001010000000002@[192.0.2.1]"
	bye := func(requestURI, route string) *sip.Message {
		m := byeRequest(sip.NewCallID(), 2)
		m.RequestURI = requestURI
		m.Remove("Route")
		if route != "" {
			m.Add("Route", route)
		}
		return m
	}
	toUE := "<sip:term@pcscf." + domain + ":5060;lr>"
	for _, tt := range []struct {
		name string
		from *sip.Stack
		m    *sip.Message
		want int
	}{
		{"a MESSAGE from the UE whose Request-URI does not read", ue, message(unreadable), 400},
		{"an INVITE from the UE whose Request-URI does not read", ue, invite(unreadable), 400},
		{"a BYE from the UE whose Request-URI does not read", ue, bye(unreadable, ""), 400},
		{"a BYE from the UE whose top Route does not read", ue, bye("sip:001010000000002@"+domain, "<sip:[192.0.2.1];lr>"), 400},
		{"a MESSAGE to the UE whose Request-URI does not read", network, message(unreadable, toUE), 400},
		{"a MESSAGE from the UE to a user of the home domain", ue, message("sip:001010000000002@" + domain), 200},
		{"a MESSAGE from the UE to a domain that DNS does not find", ue, message("sip:001010000000002@nowhere.invalid"), 504},
		{"a BYE from the UE to a domain that DNS does not find", ue, bye("sip:001010000000002@nowhere.invalid", ""), 404},
		{"a MESSAGE to a contact that no UE registered", network, message("sip:001010000000009@192.0.2.9", toUE), 480},
		{"a MESSAGE to the contact of the UE", network, message(contact, toUE), 200},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ct, err := tt.from.SendRequest(tt.m, sip.Destination{Transport: sip.UDP, Addr: pcscfStack.LocalAddr()})
			if err != nil {
				t.Fatal(err)
			}
			if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != tt.want {
				t.Errorf("got %d, want %d", r.StatusCode, tt.want)
			}
			sent := false
			for len(forwarded) > 0 {
				sent = sent || (<-forwarded).Get("Call-ID") == tt.m.Get("Call-ID")
			}
			if sent != (tt.want == 200) {
				t.Errorf("the P-CSCF sent the request on: %v, want %v", sent, tt.want == 200)
			}
		})
	}
}
