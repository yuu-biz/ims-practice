package ue_test

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/hss"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/ue"
)

// telURI2 is the number of the second test user, an alias of impu2 in
// the subscriptions of requestURIsThroughEachCSCF.
const telURI2 = "tel:+12025550102"

// requestURICase is a Request-URI and the final response that an
// initial request to it gets.
type requestURICase struct {
	uri  string
	want int
}

// requestURIsThroughEachCSCF sends an INVITE and a MESSAGE to each case's
// Request-URI from a UE through its P-CSCF, and from another network to
// the I-CSCF and to the S-CSCF, and checks the final response and that
// the callee saw nothing of it. As controls, a SIP URI of no user gets
// 404, and the callee's SIP URI reaches the callee, as its tel URI does
// where no ENUM lookup comes first.
func requestURIsThroughEachCSCF(t *testing.T, cases []requestURICase) {
	t.Helper()
	n := startNetwork(t, networkConfig{minExpires: time.Second, maxExpires: time.Hour, subscriptions: []hss.Subscription{
		{PrivateIdentity: impi, PublicIdentities: []string{impu}, Password: password},
		{PrivateIdentity: impi2, PublicIdentities: []string{impu2, telURI2}, Password: password2},
	}})
	caller := newParty(t, n.pcscf, impi, impu, password)
	callee := newParty(t, n.pcscf, impi2, impu2, password2)
	go func() {
		for ic := range callee.calls {
			go callee.ue.Answer(context.Background(), ic, callee.media, ue.Speech{}, ue.AnswerOptions{Reject: 486})
		}
	}()
	peer := stack(t, func(*sip.ServerTransaction) {})
	entries := []struct {
		name   string
		from   *sip.Stack
		addr   netip.AddrPort
		routes []string
		// tel tells whether the tel URI reaches the callee from here. The
		// originating S-CSCF looks a tel URI up in ENUM first, which has no
		// records in this network.
		tel bool
	}{
		{"from the caller's P-CSCF", caller.ua.Stack(), n.pcscf, append([]string{"<sip:pcscf." + domain + ":5060;lr>"}, caller.reg.ServiceRoute...), false},
		{"at the I-CSCF", peer, n.dns.hosts[domain], nil, true},
		{"at the S-CSCF", peer, n.dns.hosts["scscf."+domain], nil, true},
	}
	reached := func(callID string) bool {
		for _, m := range callee.wire.calls() {
			if m.message.Get("Call-ID") == callID {
				return true
			}
		}
		return false
	}
	for _, entry := range entries {
		t.Run(entry.name, func(t *testing.T) {
			for _, method := range []sip.Method{sip.INVITE, sip.MESSAGE} {
				request := func(requestURI string) *sip.Message {
					m := &sip.Message{Method: method, RequestURI: requestURI}
					m.Add("Max-Forwards", "70")
					for _, r := range entry.routes {
						m.Add("Route", r)
					}
					m.Add("From", "<"+impu+">;tag="+sip.NewTag())
					m.Add("To", "<"+impu2+">")
					m.Add("Call-ID", sip.NewCallID())
					m.Add("CSeq", "1 "+string(method))
					if method == sip.INVITE {
						m.Add("Contact", "<"+caller.contact.URI()+">")
					} else {
						m.Add("Content-Type", "text/plain")
						m.Body = []byte("hello")
					}
					return m
				}
				callees := []string{impu2}
				if entry.tel {
					callees = append(callees, telURI2)
				}
				for _, uri := range callees {
					m := request(uri)
					finalResponse(t, entry.from, entry.addr, m)
					if !reached(m.Get("Call-ID")) {
						t.Errorf("%s to %s did not reach the callee", method, uri)
					}
				}
				nobody := "sip:001010000000009@" + domain
				if got := finalResponse(t, entry.from, entry.addr, request(nobody)); got != 404 {
					t.Errorf("%s to %s, who is no user, got %d, want 404", method, nobody, got)
				}
				for _, tt := range cases {
					m := request(tt.uri)
					if got := finalResponse(t, entry.from, entry.addr, m); got != tt.want {
						t.Errorf("%s to %s got %d, want %d", method, tt.uri, got, tt.want)
					}
					if reached(m.Get("Call-ID")) {
						t.Errorf("%s to %s reached the callee", method, tt.uri)
					}
				}
			}
		})
	}
}

// withinADialogAtTheSCSCF sends the S-CSCF a BYE to each case's
// Request-URI with no Route, which it routes by that URI (RFC 3261 16.6
// step 7), and checks the final response.
func withinADialogAtTheSCSCF(t *testing.T, cases []requestURICase) {
	t.Helper()
	n := networkWith(t, time.Second, time.Hour)
	peer := stack(t, func(*sip.ServerTransaction) {})
	for _, tt := range cases {
		t.Run(tt.uri, func(t *testing.T) {
			m := &sip.Message{Method: sip.BYE, RequestURI: tt.uri}
			m.Add("Max-Forwards", "70")
			m.Add("From", "<"+impu+">;tag="+sip.NewTag())
			m.Add("To", "<"+impu2+">;tag="+sip.NewTag())
			m.Add("Call-ID", sip.NewCallID())
			m.Add("CSeq", "1 BYE")
			if got := finalResponse(t, peer, n.dns.hosts["scscf."+domain], m); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

// TestARequestURIOfAnotherSchemeGets416: a Request-URI is a SIP or SIPS
// URI or an absoluteURI of any scheme (RFC 3261 25.1). The CSCFs route
// SIP, SIPS and tel URIs only; a public user identity is a SIP or a tel
// URI (TS 23.003 13.4). An INVITE or a MESSAGE to a URI of another
// scheme, pres: and im: among them, gets 416 from the CSCF that would
// route by it, as RFC 3261 16.3 item 2 says a proxy SHOULD answer
// (21.4.14): the caller's S-CSCF for a request
// from the UE, and the I-CSCF or the callee's S-CSCF for a request from
// another network. A request within a dialog to such a URI gets 416 from
// the S-CSCF as well.
func TestARequestURIOfAnotherSchemeGets416(t *testing.T) {
	requestURIsThroughEachCSCF(t, []requestURICase{
		{"mailto:001010000000002@" + domain, 416},
		{"im:001010000000002@" + domain, 416},
		{"pres:001010000000002@" + domain, 416},
		{"http://" + domain + "/", 416},
	})
	withinADialogAtTheSCSCF(t, []requestURICase{{"mailto:ue@" + domain, 416}})
}

// TestARequestURIWithNoSchemeGets400: a Request-URI is a SIP or SIPS URI
// or an absoluteURI, and all three start with a scheme (RFC 3261 25.1).
// Text with no scheme is no Request-URI at all, which the CSCF that
// routes by it cannot proxy (16.3 item 1): it gets 400 (21.4.1), as a
// SIP URI that does not read does, initial or within a dialog. A tel URI
// within a dialog still gets 404.
func TestARequestURIWithNoSchemeGets400(t *testing.T) {
	requestURIsThroughEachCSCF(t, []requestURICase{{"foo", 400}})
	withinADialogAtTheSCSCF(t, []requestURICase{{"foo", 400}, {telURI2, 404}})
}

// TestARequestWithinADialogWithARouteGoesAlongItWhateverItsRequestURI:
// with a Route, the S-CSCF routes a request by the top Route, not by the
// Request-URI (RFC 3261 16.6 step 7). A Request-URI of another scheme, a
// tel URI or text with no scheme does not decide the next hop then: the
// request goes on to the node that the Route names, with its Request-URI
// as it came, and when DNS does not find that node, the request gets the
// 404 of a next hop that leads nowhere, not the 416 of a scheme.
func TestARequestWithinADialogWithARouteGoesAlongItWhateverItsRequestURI(t *testing.T) {
	n := networkWith(t, time.Second, time.Hour)
	got := make(chan *sip.Message, 1)
	next := stack(t, func(st *sip.ServerTransaction) {
		got <- st.Request
		st.Respond(sip.NewResponse(st.Request, 200, sip.NewTag()))
	})
	n.dns.add("next."+domain, next.LocalAddr())
	peer := stack(t, func(*sip.ServerTransaction) {})
	bye := func(requestURI, route string) *sip.Message {
		m := &sip.Message{Method: sip.BYE, RequestURI: requestURI}
		m.Add("Max-Forwards", "70")
		m.Add("Route", route)
		m.Add("From", "<"+impu+">;tag="+sip.NewTag())
		m.Add("To", "<"+impu2+">;tag="+sip.NewTag())
		m.Add("Call-ID", sip.NewCallID())
		m.Add("CSeq", "1 BYE")
		return m
	}
	for _, uri := range []string{"mailto:ue@" + domain, "urn:service:sos", "tel:+12025550199", "foo"} {
		t.Run(uri, func(t *testing.T) {
			if code := finalResponse(t, peer, n.dns.hosts["scscf."+domain], bye(uri, "<sip:next."+domain+";lr>")); code != 200 {
				t.Fatalf("got %d, want the 200 of the next hop", code)
			}
			select {
			case r := <-got:
				if r.RequestURI != uri {
					t.Errorf("the next hop got Request-URI %q, want %q", r.RequestURI, uri)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("the BYE did not reach the next hop")
			}
		})
	}
	t.Run("a Route that DNS does not find", func(t *testing.T) {
		if code := finalResponse(t, peer, n.dns.hosts["scscf."+domain], bye("mailto:ue@"+domain, "<sip:nowhere.invalid;lr>")); code != 404 {
			t.Errorf("got %d, want 404", code)
		}
	})
}
