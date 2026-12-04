package ue_test

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/sip"
)

// digestUA registers a contact for one user by hand over SIP Digest, so
// that a test can write the Contact as it likes.
type digestUA struct {
	t                *testing.T
	s                *sip.Stack
	pcscf            sip.Destination
	private, public  string
	password, callID string
	cseq, nc         int
	challenge        *sip.Challenge
}

// register sends a REGISTER with contact and, if it is challenged,
// answers the challenge, and returns the status code of the final
// response.
func (u *digestUA) register(contact string) int {
	u.t.Helper()
	code := u.send(contact)
	if code == 401 {
		code = u.send(contact)
	}
	return code
}

func (u *digestUA) send(contact string) int {
	u.t.Helper()
	u.cseq++
	m := &sip.Message{Method: sip.REGISTER, RequestURI: "sip:" + domain}
	m.Add("Max-Forwards", "70")
	m.Add("From", "<"+u.public+">;tag="+sip.NewTag())
	m.Add("To", "<"+u.public+">")
	m.Add("Call-ID", u.callID)
	m.Add("CSeq", strconv.Itoa(u.cseq)+" REGISTER")
	m.Add("Contact", contact)
	c := sip.Credentials{Username: u.private, Realm: domain, URI: "sip:" + domain}
	if u.challenge != nil {
		u.nc++
		c.Realm, c.Nonce, c.Opaque = u.challenge.Realm, u.challenge.Nonce, u.challenge.Opaque
		c.Algorithm, c.QOP, c.CNonce, c.NC = "MD5", "auth", "0a4f113b", fmt.Sprintf("%08x", u.nc)
		c.Response, _ = sip.DigestResponse(sip.HA1("MD5", u.private, u.challenge.Realm, u.password), sip.REGISTER, c)
	}
	m.Add("Authorization", c.String())
	ct, err := u.s.SendRequest(m, u.pcscf)
	if err != nil {
		u.t.Fatal(err)
	}
	var final *sip.Message
	for r := range ct.Responses() {
		if r.StatusCode >= 200 {
			final = r
		}
	}
	if final == nil {
		u.t.Fatalf("REGISTER got no final response: %v", ct.Err())
	}
	if final.StatusCode == 401 {
		ch, err := sip.ParseChallenge(final.Get("WWW-Authenticate"))
		if err != nil {
			u.t.Fatal(err)
		}
		u.challenge, u.nc = &ch, 0
	}
	return final.StatusCode
}

// TestARegisterWhoseContactIsNoSIPURIChangesNoRegistration runs the
// whole IMS: a REGISTER whose Contact names the sip scheme but does not
// read as a SIP URI gets 400 from the S-CSCF (RFC 3261 21.4.1), which the
// P-CSCF and the I-CSCF pass back. A user who is not registered stays so
// at the HSS and gets no IP association at the P-CSCF. A registered
// user keeps the binding of the contact that it registered, so that a
// MESSAGE to the user still reaches the UE there.
func TestARegisterWhoseContactIsNoSIPURIChangesNoRegistration(t *testing.T) {
	for _, form := range []struct {
		name    string
		contact func(port string) string
	}{
		{"a host in brackets that is no IPv6 address", func(port string) string { return "<sip:ue@[192.0.2.10]:" + port + ">" }},
		{"a bracket left open", func(port string) string { return "<sip:ue@[2001:db8::1:" + port + ">" }},
		{"a port above 65535", func(string) string { return "<sip:ue@192.0.2.10:99999>" }},
	} {
		t.Run(form.name, func(t *testing.T) {
			n := networkWith(t, time.Second, time.Hour)
			device := stack(t, func(st *sip.ServerTransaction) {
				st.Respond(sip.NewResponse(st.Request, 200, sip.NewTag()))
			})
			pcscf := sip.Destination{Transport: sip.UDP, Addr: n.pcscf}
			port := strconv.Itoa(int(device.LocalAddr().Port()))
			bad := form.contact(port) + ";expires=600"

			unregistered := &digestUA{t: t, s: device, pcscf: pcscf, private: impi2, public: impu2, password: password2, callID: sip.NewCallID()}
			if got := unregistered.register(bad); got != 400 {
				t.Errorf("initial registration with Contact %s got %d, want 400", bad, got)
			}
			if state := registrationState(t, n, impi2); state != "Not Registered" {
				t.Errorf("the HSS has the user as %q after the refused registration", state)
			}
			if _, ok, _ := n.pcscfStore.Association(context.Background(), sip.Destination{Transport: sip.UDP, Addr: device.LocalAddr()}); ok {
				t.Error("the P-CSCF made an IP association for the refused registration")
			}

			registered := &digestUA{t: t, s: device, pcscf: pcscf, private: impi, public: impu, password: password, callID: sip.NewCallID()}
			if got := registered.register("<sip:ue@" + device.LocalAddr().String() + ">;expires=600"); got != 200 {
				t.Fatalf("registration got %d, want 200", got)
			}
			if got := registered.register(bad); got != 400 {
				t.Errorf("re-registration with Contact %s got %d, want 400", bad, got)
			}
			m := &sip.Message{Method: sip.MESSAGE, RequestURI: impu}
			m.Add("Max-Forwards", "70")
			m.Add("From", "<"+impu2+">;tag="+sip.NewTag())
			m.Add("To", "<"+impu+">")
			m.Add("Call-ID", sip.NewCallID())
			m.Add("CSeq", "1 MESSAGE")
			m.Add("Content-Type", "text/plain")
			m.Body = []byte("hello")
			peer := stack(t, func(*sip.ServerTransaction) {})
			if got := finalResponse(t, peer, n.dns.hosts["scscf."+domain], m); got != 200 {
				t.Errorf("MESSAGE to the registered user got %d, want the 200 of the UE", got)
			}
		})
	}
}
