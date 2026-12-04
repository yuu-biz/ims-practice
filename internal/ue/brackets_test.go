package ue_test

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/ue"
)

// Brackets hold an IPv6 address alone (RFC 3261 25.1, IPv6reference), so
// a URI with a name or an IPv4 address in brackets is no SIP URI. These
// are such hosts: one is the home domain, so that the URI would name a
// user of the network if the brackets were dropped.
var notIPv6References = []string{"[" + domain + "]", "[192.0.2.1]"}

// unreadableHosts are the hostports of notIPv6References and the home
// domain with a colon that no port follows, which hostport = host [ ":"
// port ] with port = 1*DIGIT (RFC 3261 25.1) does not hold either. Read
// as the home domain without a port, that URI would name a user of the
// network.
var unreadableHosts = append([]string{domain + ":"}, notIPv6References...)

// finalResponse sends req from s to dst and returns the status code of
// its final response.
func finalResponse(t *testing.T, s *sip.Stack, dst netip.AddrPort, req *sip.Message) int {
	t.Helper()
	ct, err := s.SendRequest(req, sip.Destination{Transport: sip.UDP, Addr: dst})
	if err != nil {
		t.Fatal(err)
	}
	code := 0
	for r := range ct.Responses() {
		if r.StatusCode >= 200 {
			code = r.StatusCode
		}
	}
	if code == 0 {
		t.Fatalf("%s got no final response: %v", req.Method, ct.Err())
	}
	return code
}

// TestARegisterWithAHostInBracketsThatIsNoIPv6AddressGets400: each CSCF
// takes the public identity from the To URI, as the I-CSCF and the
// S-CSCF are to (TS 24.229 5.3.1.2, 5.4.1.2.1), and the P-CSCF finds the
// I-CSCF from the Request-URI. A
// REGISTER that has a host in brackets there that is no IPv6 address
// cannot be understood, and gets 400 (RFC 3261 21.4.1) where the same
// REGISTER with the host out of brackets is challenged.
func TestARegisterWithAHostInBracketsThatIsNoIPv6AddressGets400(t *testing.T) {
	n := networkWith(t, time.Second, time.Hour)
	c := stack(t, func(*sip.ServerTransaction) {})
	nodes := []struct {
		name string
		addr netip.AddrPort
		// requestURI tells whether the node reads the Request-URI.
		requestURI bool
	}{
		{"P-CSCF", n.pcscf, true},
		{"I-CSCF", n.dns.hosts[domain], false},
		{"S-CSCF", n.dns.hosts["scscf."+domain], false},
	}
	register := func(requestURI, to string) *sip.Message {
		m := &sip.Message{Method: sip.REGISTER, RequestURI: requestURI}
		m.Add("Max-Forwards", "70")
		m.Add("From", "<"+to+">;tag="+sip.NewTag())
		m.Add("To", "<"+to+">")
		m.Add("Call-ID", sip.NewCallID())
		m.Add("CSeq", "1 REGISTER")
		m.Add("Contact", "<sip:ue@"+c.LocalAddr().String()+">;expires=600")
		m.Add("P-Visited-Network-ID", domain)
		return m
	}
	for _, node := range nodes {
		t.Run(node.name, func(t *testing.T) {
			if got := finalResponse(t, c, node.addr, register("sip:"+domain, impu)); got != 401 {
				t.Fatalf("REGISTER for %s got %d, want 401", impu, got)
			}
			for _, host := range notIPv6References {
				to := "sip:001010000000001@" + host
				if got := finalResponse(t, c, node.addr, register("sip:"+domain, to)); got != 400 {
					t.Errorf("REGISTER with To %s got %d, want 400", to, got)
				}
				if !node.requestURI {
					continue
				}
				if got := finalResponse(t, c, node.addr, register("sip:"+host, impu)); got != 400 {
					t.Errorf("REGISTER with Request-URI sip:%s got %d, want 400", host, got)
				}
			}
		})
	}
}

// TestARequestURIWithAHostInBracketsThatIsNoIPv6AddressGets400: an INVITE
// or a MESSAGE whose Request-URI has a host in brackets that is no IPv6
// address, or a colon after its host that no port follows
// (unreadableHosts), does not read as a SIP URI. Whether it comes from a
// UE through its P-CSCF, or from another network to the I-CSCF or the
// S-CSCF, the CSCF that routes by the Request-URI cannot proxy it (RFC
// 3261 16.3 item 1) and turns it away with 400 (21.4.1), and the callee
// sees nothing of it. A Request-URI that reads but names no user still
// gets 404, and the same request to the callee's identity reaches the
// callee.
func TestARequestURIWithAHostInBracketsThatIsNoIPv6AddressGets400(t *testing.T) {
	n := networkWith(t, time.Second, time.Hour)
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
	}{
		{"from the caller's P-CSCF", caller.ua.Stack(), n.pcscf, append([]string{"<sip:pcscf." + domain + ":5060;lr>"}, caller.reg.ServiceRoute...)},
		{"at the I-CSCF", peer, n.dns.hosts[domain], nil},
		{"at the S-CSCF", peer, n.dns.hosts["scscf."+domain], nil},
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
					m.Add("To", "<"+requestURI+">")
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
				m := request(impu2)
				finalResponse(t, entry.from, entry.addr, m)
				if !reached(m.Get("Call-ID")) {
					t.Fatalf("%s to %s did not reach the callee", method, impu2)
				}
				nobody := "sip:001010000000009@" + domain
				if got := finalResponse(t, entry.from, entry.addr, request(nobody)); got != 404 {
					t.Errorf("%s to %s, who is no user, got %d, want 404", method, nobody, got)
				}
				for _, host := range unreadableHosts {
					uri := "sip:001010000000002@" + host
					m := request(uri)
					if got := finalResponse(t, entry.from, entry.addr, m); got != 400 {
						t.Errorf("%s to %s got %d, want 400", method, uri, got)
					}
					if reached(m.Get("Call-ID")) {
						t.Errorf("%s to %s reached the callee", method, uri)
					}
				}
			}
		})
	}
}

// TestTheSCSCFAnswers400WhenTheNextHopDoesNotRead: the S-CSCF routes a
// request by its top Route, or by its Request-URI when there is no Route
// (RFC 3261 16.6 step 7), and that URI must read (16.3 item 1). An
// initial request or a request within a dialog whose next hop has a host
// in brackets that is no IPv6 address gets 400 (21.4.1). A next hop that
// reads but that DNS does not find still gets 404.
func TestTheSCSCFAnswers400WhenTheNextHopDoesNotRead(t *testing.T) {
	n := networkWith(t, time.Second, time.Hour)
	newParty(t, n.pcscf, impi2, impu2, password2)
	peer := stack(t, func(*sip.ServerTransaction) {})
	const unreadable, nowhere = "[192.0.2.1]", "nowhere.invalid"
	for _, tt := range []struct {
		name       string
		inDialog   bool
		requestURI string
		route      string
		want       int
	}{
		{"an initial INVITE whose top Route does not read", false, impu2, "<sip:" + unreadable + ";lr>", 400},
		{"a BYE whose Request-URI does not read", true, "sip:ue@" + unreadable, "", 400},
		{"a BYE whose top Route does not read", true, "sip:ue@" + nowhere, "<sip:" + unreadable + ";lr>", 400},
		{"an initial INVITE whose top Route DNS does not find", false, impu2, "<sip:" + nowhere + ";lr>", 404},
		{"a BYE whose Request-URI DNS does not find", true, "sip:ue@" + nowhere, "", 404},
	} {
		t.Run(tt.name, func(t *testing.T) {
			method, to := sip.INVITE, "<"+impu2+">"
			if tt.inDialog {
				method, to = sip.BYE, to+";tag="+sip.NewTag()
			}
			m := &sip.Message{Method: method, RequestURI: tt.requestURI}
			m.Add("Max-Forwards", "70")
			if tt.route != "" {
				m.Add("Route", tt.route)
			}
			m.Add("From", "<"+impu+">;tag="+sip.NewTag())
			m.Add("To", to)
			m.Add("Call-ID", sip.NewCallID())
			m.Add("CSeq", "1 "+string(method))
			m.Add("Contact", "<sip:peer@"+peer.LocalAddr().String()+">")
			if got := finalResponse(t, peer, n.dns.hosts["scscf."+domain], m); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}
