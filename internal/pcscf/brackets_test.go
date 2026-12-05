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
// brackets that is no IPv6 address, or text with no scheme, which is no
// Request-URI at all (25.1), the P-CSCF cannot proxy the request (16.3
// item 1) and answers 400 (21.4.1), sending nothing on. A next hop
// that reads still goes on, or gets 504, 404 or 480 when it leads
// nowhere.
func TestARequestWhoseNextHopDoesNotReadGets400(t *testing.T) {
	h := newRegisteredUE(t)
	const unreadable = "sip:001010000000002@[192.0.2.1]"
	for _, tt := range []nextHopCase{
		{"a MESSAGE from the UE whose Request-URI does not read", h.ue, message(unreadable), 400},
		{"an INVITE from the UE whose Request-URI does not read", h.ue, invite(unreadable), 400},
		{"a BYE from the UE whose Request-URI does not read", h.ue, byeTo(unreadable, ""), 400},
		{"a BYE from the UE whose top Route does not read", h.ue, byeTo("sip:001010000000002@"+domain, "<sip:[192.0.2.1];lr>"), 400},
		{"a MESSAGE to the UE whose Request-URI does not read", h.network, message(unreadable, pathToUE), 400},
		{"a MESSAGE from the UE whose Request-URI has no scheme", h.ue, message("foo"), 400},
		{"an INVITE from the UE whose Request-URI has no scheme", h.ue, invite("foo"), 400},
		{"a MESSAGE to the UE whose Request-URI has no scheme", h.network, message("foo", pathToUE), 400},
		{"a MESSAGE from the UE to a user of the home domain", h.ue, message("sip:001010000000002@" + domain), 200},
		{"a MESSAGE from the UE to a domain that DNS does not find", h.ue, message("sip:001010000000002@nowhere.invalid"), 504},
		{"a BYE from the UE to a domain that DNS does not find", h.ue, byeTo("sip:001010000000002@nowhere.invalid", ""), 404},
		{"a MESSAGE to a contact that no UE registered", h.network, message("sip:001010000000009@192.0.2.9", pathToUE), 480},
		{"a MESSAGE to the contact of the UE", h.network, message(h.contact, pathToUE), 200},
	} {
		h.check(t, tt)
	}
}

// TestARequestURIOfAnotherSchemeGets416AtThePCSCF: where the P-CSCF
// routes by the Request-URI, a URI of a scheme that it does not route
// gets 416 (RFC 3261 16.3 item 2), and nothing goes on. That is a request
// from the UE when the registration gave no Service-Route, or one within
// a dialog that has no Route. A request to the UE is for a contact that
// the UE registered, which is a SIP URI (TS 24.229 5.1.1.2.1 item c), so
// one of another scheme gets 416 too. A tel URI is no such scheme: it
// keeps the 504, 404 or 480 of a request that leads nowhere. With a
// Route, the request goes along the Route whatever its Request-URI.
func TestARequestURIOfAnotherSchemeGets416AtThePCSCF(t *testing.T) {
	h := newRegisteredUE(t)
	const other, tel = "mailto:001010000000002@" + domain, "tel:+12025550102"
	for _, tt := range []nextHopCase{
		{"a MESSAGE from the UE to another scheme", h.ue, message(other), 416},
		{"an INVITE from the UE to another scheme", h.ue, invite(other), 416},
		{"a BYE from the UE to another scheme", h.ue, byeTo(other, ""), 416},
		{"a MESSAGE to the UE for another scheme", h.network, message(other, pathToUE), 416},
		{"a MESSAGE from the UE to a tel URI", h.ue, message(tel), 504},
		{"a BYE from the UE to a tel URI", h.ue, byeTo(tel, ""), 404},
		{"a MESSAGE to the UE for a tel URI", h.network, message(tel, pathToUE), 480},
		{"a BYE from the UE to another scheme along a Route", h.ue, byeTo(other, "<sip:"+domain+";lr>"), 200},
	} {
		h.check(t, tt)
	}
}

// pathToUE is the top Route of a request from the network to the UE: the
// entry of the P-CSCF in the Path of the registration.
const pathToUE = "<sip:term@pcscf." + domain + ":5060;lr>"

// registeredUE is a P-CSCF with one UE registered and no Service-Route,
// with the stacks that send to it: the UE, and a node of the network.
// The UE and the node that DNS gives for the home domain answer 200 to
// what reaches them, and forwarded gets each such request.
type registeredUE struct {
	pcscf, ue, network *sip.Stack
	contact            string
	forwarded          chan *sip.Message
}

func newRegisteredUE(t *testing.T) *registeredUE {
	t.Helper()
	h := &registeredUE{forwarded: make(chan *sip.Message, 16)}
	scscf := newStack(t, func(st *sip.ServerTransaction) {
		h.forwarded <- st.Request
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
	h.pcscf = newPCSCFStack(t, p)
	p.SetStack(h.pcscf)
	h.ue = newStack(t, func(st *sip.ServerTransaction) {
		h.forwarded <- st.Request
		st.Respond(sip.NewResponse(st.Request, 200, sip.NewTag()))
	})
	h.contact = "sip:001010000000001@" + h.ue.LocalAddr().String()
	store.PutAssociation(context.Background(), Association{
		Source:           sip.Destination{Transport: sip.UDP, Addr: h.ue.LocalAddr()},
		SentBy:           h.ue.LocalAddr().String(),
		Contact:          h.contact,
		PrivateIdentity:  impi,
		PublicIdentities: []string{impu},
		Expires:          time.Now().Add(time.Hour),
	})
	h.network = newStack(t, func(*sip.ServerTransaction) {})
	return h
}

// nextHopCase is a request that from sends to the P-CSCF, and the final
// response that it gets. A request that gets 200 is one that the P-CSCF
// sent on; any other is one that it did not.
type nextHopCase struct {
	name string
	from *sip.Stack
	m    *sip.Message
	want int
}

func (h *registeredUE) check(t *testing.T, tt nextHopCase) {
	t.Helper()
	t.Run(tt.name, func(t *testing.T) {
		ct, err := tt.from.SendRequest(tt.m, sip.Destination{Transport: sip.UDP, Addr: h.pcscf.LocalAddr()})
		if err != nil {
			t.Fatal(err)
		}
		if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != tt.want {
			t.Errorf("got %d, want %d", r.StatusCode, tt.want)
		}
		sent := false
		for len(h.forwarded) > 0 {
			sent = sent || (<-h.forwarded).Get("Call-ID") == tt.m.Get("Call-ID")
		}
		if sent != (tt.want == 200) {
			t.Errorf("the P-CSCF sent the request on: %v, want %v", sent, tt.want == 200)
		}
	})
}

// byeTo is a BYE of a dialog to requestURI, with route as its only Route
// when route is not empty.
func byeTo(requestURI, route string) *sip.Message {
	m := byeRequest(sip.NewCallID(), 2)
	m.RequestURI = requestURI
	m.Remove("Route")
	if route != "" {
		m.Add("Route", route)
	}
	return m
}

// TestAStoredServiceRouteThatDoesNotReadIsNoFaultOfTheUE: the P-CSCF
// routes a request from the UE along the Service-Route that it stored
// at registration, whatever Route the UE put in. When that Service-Route
// does not read, the request is not malformed: a request with a
// Request-URI that reads gets the 504 of a next hop that cannot be
// reached, and only one whose own Request-URI does not read gets 400.
func TestAStoredServiceRouteThatDoesNotReadIsNoFaultOfTheUE(t *testing.T) {
	scscf := newStack(t, func(st *sip.ServerTransaction) {
		t.Errorf("the S-CSCF got %s %s", st.Request.Method, st.Request.RequestURI)
		st.Respond(sip.NewResponse(st.Request, 200, sip.NewTag()))
	})
	locate := locatorFunc(func(string) []sip.Destination {
		return []sip.Destination{{Transport: sip.UDP, Addr: scscf.LocalAddr()}}
	})
	store := NewMemoryStore()
	p := newPCSCF(t, Config{Host: "pcscf." + domain, Port: 5060, VisitedNetworkID: domain}, locate, store, nil, quiet())
	pcscfStack := newPCSCFStack(t, p)
	p.SetStack(pcscfStack)
	ue := newStack(t, func(*sip.ServerTransaction) {})
	store.PutAssociation(context.Background(), Association{
		Source:           sip.Destination{Transport: sip.UDP, Addr: ue.LocalAddr()},
		SentBy:           ue.LocalAddr().String(),
		Contact:          "sip:001010000000001@" + ue.LocalAddr().String(),
		PrivateIdentity:  impi,
		PublicIdentities: []string{impu},
		ServiceRoute:     []string{"<sip:orig@[192.0.2.1];lr>"},
		Expires:          time.Now().Add(time.Hour),
	})
	own := "<sip:pcscf." + domain + ":5060;lr>"
	for _, tt := range []struct {
		name string
		m    *sip.Message
		want int
	}{
		{"a MESSAGE to a user of the home domain", message("sip:001010000000002@"+domain, own), 504},
		{"an INVITE to a user of the home domain", invite("sip:001010000000002@"+domain, own), 504},
		{"a MESSAGE whose Request-URI does not read", message("sip:001010000000002@[192.0.2.1]", own), 400},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ct, err := ue.SendRequest(tt.m, sip.Destination{Transport: sip.UDP, Addr: pcscfStack.LocalAddr()})
			if err != nil {
				t.Fatal(err)
			}
			if r := final(t, ct.Responses(), 3*time.Second); r.StatusCode != tt.want {
				t.Errorf("got %d, want %d", r.StatusCode, tt.want)
			}
		})
	}
}
