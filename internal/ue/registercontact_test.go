package ue_test

import (
	"context"
	"fmt"
	"slices"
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
	// final is the last final response to a REGISTER.
	final *sip.Message
}

// register sends a REGISTER with contact and, if it is challenged,
// answers the challenge, and returns the status code of the final
// response.
func (u *digestUA) register(contact string) int {
	u.t.Helper()
	return u.registerWith(sip.HeaderField{Name: "Contact", Value: contact})
}

// registerWith is register with fields in place of the Contact, so that
// a test can leave the Contact out or add an Expires.
func (u *digestUA) registerWith(fields ...sip.HeaderField) int {
	u.t.Helper()
	code := u.send(fields)
	if code == 401 {
		code = u.send(fields)
	}
	return code
}

func (u *digestUA) send(fields []sip.HeaderField) int {
	u.t.Helper()
	u.cseq++
	m := &sip.Message{Method: sip.REGISTER, RequestURI: "sip:" + domain}
	m.Add("Max-Forwards", "70")
	m.Add("From", "<"+u.public+">;tag="+sip.NewTag())
	m.Add("To", "<"+u.public+">")
	m.Add("Call-ID", u.callID)
	m.Add("CSeq", strconv.Itoa(u.cseq)+" REGISTER")
	for _, f := range fields {
		m.Add(f.Name, f.Value)
	}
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
	u.final = final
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
// read as a SIP URI gets 400 from the S-CSCF, which the P-CSCF and the
// I-CSCF pass back. A user who is not registered stays so at the HSS
// and gets no IP association at the P-CSCF. A registered user keeps the
// binding of the contact that it registered, so that a MESSAGE to the
// user still reaches the UE there.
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

// TestAMalformedExpiresParameterRegistersForAnHour runs the whole IMS:
// an expires parameter of the Contact that does not read counts as 3600
// (RFC 3261 10.2), so the I-CSCF asks the HSS for a REGISTRATION and the
// S-CSCF binds the contact for an hour, whether the user was registered
// or not, and says so in the expires of the Contact of the 200.
func TestAMalformedExpiresParameterRegistersForAnHour(t *testing.T) {
	for _, value := range []string{"abc", "-5"} {
		t.Run(value, func(t *testing.T) {
			n := networkWith(t, time.Second, 2*time.Hour)
			device := stack(t, func(*sip.ServerTransaction) {})
			pcscf := sip.Destination{Transport: sip.UDP, Addr: n.pcscf}
			contact := "<sip:ue@192.0.2.10:5060>"
			granted := func(u *digestUA) string {
				na, err := sip.ParseNameAddr(u.final.Get("Contact"))
				if err != nil {
					t.Fatalf("Contact of the 200: %v", err)
				}
				v, _ := na.Params.Get("expires")
				return v
			}

			unregistered := &digestUA{t: t, s: device, pcscf: pcscf, private: impi2, public: impu2, password: password2, callID: sip.NewCallID()}
			if got := unregistered.register(contact + ";expires=" + value); got != 200 {
				t.Fatalf("initial registration got %d, want 200", got)
			}
			if got := granted(unregistered); got != "3600" {
				t.Errorf("the 200 grants expires=%s, want 3600", got)
			}
			if state := registrationState(t, n, impi2); state != "Registered" {
				t.Errorf("the HSS has the user as %q", state)
			}

			registered := &digestUA{t: t, s: device, pcscf: pcscf, private: impi, public: impu, password: password, callID: sip.NewCallID()}
			if got := registered.register(contact + ";expires=600"); got != 200 {
				t.Fatalf("registration got %d, want 200", got)
			}
			if got := registered.register(contact + ";expires=" + value); got != 200 {
				t.Fatalf("re-registration got %d, want 200", got)
			}
			if got := granted(registered); got != "3600" {
				t.Errorf("the 200 of the re-registration grants expires=%s, want 3600", got)
			}
			if state := registrationState(t, n, impi); state != "Registered" {
				t.Errorf("the HSS has the registered user as %q", state)
			}
		})
	}
}

// TestARegisterWhoseIntervalDoesNotReadGetsTheSame400WhetherRegisteredOrNot
// runs the whole IMS: a REGISTER whose interval cannot be read, from a
// Contact with no URI, a "*" without Expires or an Expires that does not
// read, gets 400 from the I-CSCF before it asks the HSS, so the answer
// does not depend on whether the user is registered, and the
// registration state of the user does not change.
func TestARegisterWhoseIntervalDoesNotReadGetsTheSame400WhetherRegisteredOrNot(t *testing.T) {
	contact := "<sip:ue@192.0.2.10:5060>"
	for _, form := range []struct {
		name   string
		fields []sip.HeaderField
	}{
		{"a Contact with no URI", []sip.HeaderField{{Name: "Contact", Value: "<>;expires=600"}}},
		{"* without Expires", []sip.HeaderField{{Name: "Contact", Value: "*"}}},
		{"an Expires that is no number", []sip.HeaderField{{Name: "Contact", Value: contact}, {Name: "Expires", Value: "abc"}}},
	} {
		t.Run(form.name, func(t *testing.T) {
			n := networkWith(t, time.Second, time.Hour)
			device := stack(t, func(*sip.ServerTransaction) {})
			pcscf := sip.Destination{Transport: sip.UDP, Addr: n.pcscf}

			unregistered := &digestUA{t: t, s: device, pcscf: pcscf, private: impi2, public: impu2, password: password2, callID: sip.NewCallID()}
			if got := unregistered.registerWith(form.fields...); got != 400 {
				t.Errorf("REGISTER of a user who is not registered got %d, want 400", got)
			}
			if state := registrationState(t, n, impi2); state != "Not Registered" {
				t.Errorf("the HSS has the user who was not registered as %q", state)
			}

			registered := &digestUA{t: t, s: device, pcscf: pcscf, private: impi, public: impu, password: password, callID: sip.NewCallID()}
			if got := registered.register(contact + ";expires=600"); got != 200 {
				t.Fatalf("registration got %d, want 200", got)
			}
			if got := registered.registerWith(form.fields...); got != 400 {
				t.Errorf("REGISTER of a registered user got %d, want 400", got)
			}
			if state := registrationState(t, n, impi); state != "Registered" {
				t.Errorf("the HSS has the registered user as %q", state)
			}
		})
	}
}

// TestARegisterThatFetchesOrRemovesEveryBindingThroughTheWholeIMS: a
// REGISTER without a Contact fetches the bindings and changes none (RFC
// 3261 10.2.3), so it gets 200 whether the user is registered or not. A
// "*" with an Expires of 0 removes every binding (10.2.2): it deregisters
// a registered user, and for a user who is not registered the HSS
// answers the DE_REGISTRATION of the I-CSCF that the user is not
// registered, which gets 403 (TS 29.228 6.1.1.1, TS 24.229 5.3.1.3).
// The removal comes before the fetch: the challenge of the fetch leaves
// the S-CSCF at the HSS with authentication pending, and the HSS then
// answers a DE_REGISTRATION with that S-CSCF.
func TestARegisterThatFetchesOrRemovesEveryBindingThroughTheWholeIMS(t *testing.T) {
	n := networkWith(t, time.Second, time.Hour)
	device := stack(t, func(*sip.ServerTransaction) {})
	pcscf := sip.Destination{Transport: sip.UDP, Addr: n.pcscf}
	removeAll := []sip.HeaderField{{Name: "Contact", Value: "*"}, {Name: "Expires", Value: "0"}}

	unregistered := &digestUA{t: t, s: device, pcscf: pcscf, private: impi2, public: impu2, password: password2, callID: sip.NewCallID()}
	if got := unregistered.registerWith(removeAll...); got != 403 {
		t.Errorf("removal of every binding of a user who is not registered got %d, want 403", got)
	}
	if got := unregistered.registerWith(); got != 200 {
		t.Errorf("fetch of a user who is not registered got %d, want 200", got)
	}
	if state := registrationState(t, n, impi2); state != "Not Registered" {
		t.Errorf("the HSS has the user who was not registered as %q", state)
	}

	registered := &digestUA{t: t, s: device, pcscf: pcscf, private: impi, public: impu, password: password, callID: sip.NewCallID()}
	if got := registered.register("<sip:ue@192.0.2.10:5060>;expires=600"); got != 200 {
		t.Fatalf("registration got %d, want 200", got)
	}
	if got := registered.registerWith(); got != 200 {
		t.Errorf("fetch of a registered user got %d, want 200", got)
	}
	if state := registrationState(t, n, impi); state != "Registered" {
		t.Errorf("after the fetch the HSS has the user as %q", state)
	}
	if got := registered.registerWith(removeAll...); got != 200 {
		t.Errorf("removal of every binding of a registered user got %d, want 200", got)
	}
	if state := registrationState(t, n, impi); state != "Not Registered" {
		t.Errorf("after the removal the HSS has the user as %q", state)
	}
}

// TestAFetchByAUserWhoIsNotRegisteredLeavesTheSCSCFAtTheHSS runs the
// whole IMS. The S-CSCF challenges a REGISTER without a Contact from a
// user who is not registered as any unprotected REGISTER (TS 24.229
// 5.4.1.2.1): its MAR has the HSS store the S-CSCF name and set the
// authentication pending flag (TS 29.228 6.3.1 step 5). After the
// challenge response the fetch gets 200 and no SAR follows, since no
// binding was made (RFC 3261 10.3 step 6), so the HSS keeps that name
// with the user Not Registered. A "*" with an Expires of 0 then gets the
// stored S-CSCF name in the UAA of the I-CSCF (TS 29.228 6.1.1.1 step
// 6), and the S-CSCF, which has no contact to remove, answers 481 (TS
// 24.229 5.4.1.4.1 item 1), where the same REGISTER before the fetch
// got 403. A registration afterwards goes to that S-CSCF as usual.
func TestAFetchByAUserWhoIsNotRegisteredLeavesTheSCSCFAtTheHSS(t *testing.T) {
	n := networkWith(t, time.Second, time.Hour)
	device := stack(t, func(*sip.ServerTransaction) {})
	pcscf := sip.Destination{Transport: sip.UDP, Addr: n.pcscf}
	removeAll := []sip.HeaderField{{Name: "Contact", Value: "*"}, {Name: "Expires", Value: "0"}}
	u := &digestUA{t: t, s: device, pcscf: pcscf, private: impi2, public: impu2, password: password2, callID: sip.NewCallID()}
	if got := u.registerWith(removeAll...); got != 403 {
		t.Errorf("removal before the fetch got %d, want 403", got)
	}
	if state, name := subscriptionState(t, n, impi2); state != "Not Registered" || name != "" {
		t.Errorf("before the fetch the HSS has the user as %q at %q, want Not Registered and no S-CSCF", state, name)
	}
	if got := u.registerWith(); got != 200 {
		t.Fatalf("fetch got %d, want 200", got)
	}
	state, name := subscriptionState(t, n, impi2)
	if state != "Not Registered" || name == "" {
		t.Errorf("after the fetch the HSS has the user as %q at %q, want Not Registered with the S-CSCF of the challenge", state, name)
	}
	if got := u.registerWith(removeAll...); got != 481 {
		t.Errorf("removal after the fetch got %d, want 481", got)
	}
	if got := u.register("<sip:ue@192.0.2.10:5060>;expires=600"); got != 200 {
		t.Fatalf("registration after the fetch got %d, want 200", got)
	}
	if state, after := subscriptionState(t, n, impi2); state != "Registered" || after != name {
		t.Errorf("after the registration the HSS has the user as %q at %q, want Registered at %q", state, after, name)
	}
}

// TestAFetchDoesNotReadItsExpiresThroughTheWholeIMS: a REGISTER without
// a Contact fetches the bindings and changes none (RFC 3261 10.2.3), and
// asks for no interval, so neither the I-CSCF nor the S-CSCF reads its
// Expires (10.3 step 6). With an Expires of 0, one that does not read,
// or none, it gets 200 whether the user is registered or not, and the
// registration state stays as it was.
func TestAFetchDoesNotReadItsExpiresThroughTheWholeIMS(t *testing.T) {
	n := networkWith(t, time.Second, time.Hour)
	device := stack(t, func(*sip.ServerTransaction) {})
	pcscf := sip.Destination{Transport: sip.UDP, Addr: n.pcscf}
	unregistered := &digestUA{t: t, s: device, pcscf: pcscf, private: impi2, public: impu2, password: password2, callID: sip.NewCallID()}
	registered := &digestUA{t: t, s: device, pcscf: pcscf, private: impi, public: impu, password: password, callID: sip.NewCallID()}
	if got := registered.register("<sip:ue@192.0.2.10:5060>;expires=600"); got != 200 {
		t.Fatalf("registration got %d, want 200", got)
	}
	// The Expires of 0 comes first: the challenge of any fetch leaves the
	// S-CSCF at the HSS with authentication pending, which the HSS would
	// then give a DE_REGISTRATION too (TS 29.228 6.1.1.1).
	for _, expires := range [][]sip.HeaderField{{{Name: "Expires", Value: "0"}}, {{Name: "Expires", Value: "abc"}}, nil} {
		if got := unregistered.registerWith(expires...); got != 200 {
			t.Errorf("fetch with %v of a user who is not registered got %d, want 200", expires, got)
		}
		if state := registrationState(t, n, impi2); state != "Not Registered" {
			t.Errorf("after the fetch with %v the HSS has the user who was not registered as %q", expires, state)
		}
		if got := registered.registerWith(expires...); got != 200 {
			t.Errorf("fetch with %v of a registered user got %d, want 200", expires, got)
		}
		if state := registrationState(t, n, impi); state != "Registered" {
			t.Errorf("after the fetch with %v the HSS has the registered user as %q", expires, state)
		}
	}
}

// TestRouteValuesThatAUEWritesInItsREGISTERDecideNoRoute runs the whole
// IMS: a UE writes in its REGISTER a Path and a Service-Route that do
// not read. The routes that the CSCFs store come from their own SIP
// URIs, which the configuration has checked: the P-CSCF puts its Path
// on top of what the UE wrote (TS 24.229 5.2.2.1 item 1, RFC 3327 5.2),
// so the stored Path takes the next hop from it, and the S-CSCF answers
// with its own URI as the Service-Route, the only one that the P-CSCF
// stores (5.4.1.2.2F item c, 5.2.2.1). A MESSAGE that the UE sends to itself along
// the Service-Route goes out through the P-CSCF and the S-CSCF and
// comes back along the Path, and gets the UE's 200.
func TestRouteValuesThatAUEWritesInItsREGISTERDecideNoRoute(t *testing.T) {
	n := networkWith(t, time.Second, time.Hour)
	received := make(chan *sip.Message, 1)
	device := stack(t, func(st *sip.ServerTransaction) {
		received <- st.Request
		st.Respond(sip.NewResponse(st.Request, 200, sip.NewTag()))
	})
	pcscf := sip.Destination{Transport: sip.UDP, Addr: n.pcscf}
	u := &digestUA{t: t, s: device, pcscf: pcscf, private: impi, public: impu, password: password, callID: sip.NewCallID()}
	bad := "<sip:ue@[192.0.2.1];lr>"
	if got := u.registerWith(
		sip.HeaderField{Name: "Contact", Value: "<sip:ue@" + device.LocalAddr().String() + ">;expires=600"},
		sip.HeaderField{Name: "Path", Value: bad},
		sip.HeaderField{Name: "Service-Route", Value: bad},
	); got != 200 {
		t.Fatalf("registration got %d, want 200", got)
	}
	serviceRoute := u.final.GetAll("Service-Route")
	if want := []string{"<sip:orig@scscf." + domain + ":5060;lr>"}; !slices.Equal(serviceRoute, want) {
		t.Fatalf("Service-Route of the 200 = %q, want %q", serviceRoute, want)
	}
	m := &sip.Message{Method: sip.MESSAGE, RequestURI: impu}
	m.Add("Max-Forwards", "70")
	for _, r := range serviceRoute {
		m.Add("Route", r)
	}
	m.Add("From", "<"+impu+">;tag="+sip.NewTag())
	m.Add("To", "<"+impu+">")
	m.Add("Call-ID", sip.NewCallID())
	m.Add("CSeq", "1 MESSAGE")
	m.Add("Content-Type", "text/plain")
	m.Body = []byte("hello")
	if got := finalResponse(t, device, n.pcscf, m); got != 200 {
		t.Errorf("MESSAGE from the UE to itself got %d, want the 200 of the UE", got)
	}
	select {
	case got := <-received:
		if got.Method != sip.MESSAGE {
			t.Errorf("the UE got %s, want the MESSAGE", got.Method)
		}
	default:
		t.Error("the MESSAGE did not reach the UE")
	}
}
