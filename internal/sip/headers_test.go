package sip

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestParseURI(t *testing.T) {
	tests := []struct {
		in   string
		want URI
	}{
		{"sip:" + imsDomain, URI{Scheme: "sip", Host: imsDomain}},
		{"sip:001010000000001@192.0.2.10:5060", URI{Scheme: "sip", User: "001010000000001", Host: "192.0.2.10", Port: 5060}},
		{"SIPS:alice@example.org", URI{Scheme: "sips", User: "alice", Host: "example.org"}},
		{"sip:[2001:db8::1]:5070;transport=udp;lr", URI{Scheme: "sip", Host: "2001:db8::1", Port: 5070,
			Params: Params{{"transport", "udp"}, {"lr", ""}}}},
		{"sip:+0010000000001@" + imsDomain + ";user=phone", URI{Scheme: "sip", User: "+0010000000001", Host: imsDomain,
			Params: Params{{"user", "phone"}}}},
		// RFC 3261 19.1.3: a ";" before "@" belongs to the user.
		{"sip:alice;day=tuesday@atlanta.com", URI{Scheme: "sip", User: "alice;day=tuesday", Host: "atlanta.com"}},
		{"sip:bob@biloxi.com?subject=project%20x&priority=urgent", URI{Scheme: "sip", User: "bob", Host: "biloxi.com",
			Headers: "subject=project%20x&priority=urgent"}},
		// RFC 3261 25.1: user-unreserved allows "?", so only a "?" after
		// the host starts the headers.
		{"sip:alice?day=tuesday@atlanta.com", URI{Scheme: "sip", User: "alice?day=tuesday", Host: "atlanta.com"}},
		{"sip:alice?day=tuesday@atlanta.com?subject=hello", URI{Scheme: "sip", User: "alice?day=tuesday", Host: "atlanta.com",
			Headers: "subject=hello"}},
		// A name of one label, such as a Compose service, one in upper
		// case and one with the dot of the root after it (hostname in RFC
		// 3261 25.1), and one with an underscore, which the grammar does
		// not hold but DNS resolves, all read as they are.
		{"sip:pcscf:5060", URI{Scheme: "sip", Host: "pcscf", Port: 5060}},
		{"sip:alice@ATLANTA.example.COM.", URI{Scheme: "sip", User: "alice", Host: "ATLANTA.example.COM."}},
		{"sip:pcscf_1.example.com", URI{Scheme: "sip", Host: "pcscf_1.example.com"}},
		// user-unreserved allows "," (RFC 3261 25.1), and the user is cut
		// off before the host is read.
		{"sip:alice,bob@atlanta.com", URI{Scheme: "sip", User: "alice,bob", Host: "atlanta.com"}},
	}
	for _, tt := range tests {
		got, err := ParseURI(tt.in)
		if err != nil {
			t.Errorf("ParseURI(%q): %v", tt.in, err)
			continue
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("ParseURI(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

func TestURIString(t *testing.T) {
	for _, s := range []string{
		"sip:001010000000001@192.0.2.10:5060",
		"sip:[2001:db8::1]:5070;transport=udp;lr",
		"sip:[2001:db8::1]",
		"sip:alice;day=tuesday@atlanta.com",
		"sips:bob@biloxi.com?subject=project%20x",
		"sip:alice?day=tuesday@atlanta.com?subject=hello",
		// An IPv6 reference keeps the text it came in, and an IPv4
		// address in its last 32 bits is an IPv6 address (RFC 5954 4.1).
		"sip:alice@[2001:DB8:0::A]:5060",
		"sip:alice@[::ffff:192.0.2.1]",
		"sip:[::1]",
	} {
		u, err := ParseURI(s)
		if err != nil {
			t.Fatalf("ParseURI(%q): %v", s, err)
		}
		if got := u.String(); got != s {
			t.Errorf("String() = %q, want %q", got, s)
		}
	}
}

func TestParseURIRejects(t *testing.T) {
	if _, err := ParseURI("tel:+0010000000001"); !errors.Is(err, ErrNotSIPURI) {
		t.Errorf("tel URI: err = %v, want ErrNotSIPURI", err)
	}
	// port = 1*DIGIT (RFC 3261 25.1), so a colon needs a digit after it,
	// and a port has no sign.
	for _, s := range []string{"sip:", "sip:host:0", "sip:host:99999", "sip:[2001:db8::1",
		"sip:host:", "sip:alice@host:;transport=tcp", "sip:[2001:db8::1]:", "sip:host:+5060"} {
		if _, err := ParseURI(s); err == nil {
			t.Errorf("ParseURI(%q) succeeded", s)
		}
	}
}

// TestParseURIRejectsCharactersNoHostHas: no hostname or IPv4address
// (RFC 3261 25.1) has whitespace, a control character, "<", ">", a
// quote or a comma, and each would change how the message around the
// URI reads.
func TestParseURIRejectsCharactersNoHostHas(t *testing.T) {
	for _, s := range []string{
		"sip:alice@atlanta com", "sip:alice@atlanta\tcom:5060", "sip:alice@atlanta.com\r\n", "sip:alice@atl\x00anta.com",
		"sip:alice@atl\x7fanta.com", "sip:alice@atlanta.com>", "sip:alice@<atlanta.com", `sip:alice@atlanta".com`,
		"sip:atlanta,biloxi.com", "sip:alice@atlanta.com,:5060",
	} {
		if u, err := ParseURI(s); err == nil {
			t.Errorf("ParseURI(%q) = %+v, want an error", s, u)
		}
	}
}

// TestParseURIRejectsBracketsWithoutAnIPv6Address: IPv6reference is
// "[" IPv6address "]" (RFC 3261 25.1), with the IPv6address of RFC 3986
// (RFC 5954 4.1), so neither a name, nor an IPv4 address, nor an
// address with a zone goes in brackets.
func TestParseURIRejectsBracketsWithoutAnIPv6Address(t *testing.T) {
	for _, s := range []string{
		"sip:alice@[192.0.2.1]", "sip:alice@[192.0.2.1]:5060", "sip:alice@[" + imsDomain + "]", "sip:[" + imsDomain + "]:5060",
		"sip:alice@[]", "sip:alice@[12345..01]", "sip:alice@[2001:db8:::192.0.2.1]", "sip:alice@[::ffff:192.0.2.256]",
		"sip:alice@[fe80::1%eth0]", "sip:alice@[fe80::1%25eth0]", "sip:alice@[2001:db8::1]x", "sip:alice@[2001:db8::1]]",
	} {
		if u, err := ParseURI(s); err == nil {
			t.Errorf("ParseURI(%q) = %+v, want an error", s, u)
		}
	}
}

func TestParseNameAddr(t *testing.T) {
	tests := []struct {
		in   string
		want NameAddr
	}{
		{`"UE, test" <sip:ue@192.0.2.10>;expires=600000`,
			NameAddr{DisplayName: "UE, test", URI: "sip:ue@192.0.2.10", Params: Params{{"expires", "600000"}}}},
		{`Alice <sip:alice@atlanta.com;transport=udp>;tag=1928301774`,
			NameAddr{DisplayName: "Alice", URI: "sip:alice@atlanta.com;transport=udp", Params: Params{{"tag", "1928301774"}}}},
		{`<tel:+0010000000001>`, NameAddr{URI: "tel:+0010000000001"}},
		// RFC 3261 20: without <>, the parameters belong to the header.
		{`sip:ue@192.0.2.10;expires=60`, NameAddr{URI: "sip:ue@192.0.2.10", Params: Params{{"expires", "60"}}}},
		{`<sip:pcscf.example;lr>;+g.3gpp.icsi-ref="urn%3Aurn-7%3A3gpp-service.ims.icsi.mmtel"`,
			NameAddr{URI: "sip:pcscf.example;lr", Params: Params{{"+g.3gpp.icsi-ref", `"urn%3Aurn-7%3A3gpp-service.ims.icsi.mmtel"`}}}},
		{`"say \"hi\"" <sip:a@b>`, NameAddr{DisplayName: `say "hi"`, URI: "sip:a@b"}},
		// Schemes other than sip, with the characters RFC 3986 3.1 allows
		// after the first letter, in any case.
		{`<tel:+81312345678>`, NameAddr{URI: "tel:+81312345678"}},
		{`<urn:service:sos>`, NameAddr{URI: "urn:service:sos"}},
		{`<a+b-c.d:x>`, NameAddr{URI: "a+b-c.d:x"}},
		{`<SIP:a@b>`, NameAddr{URI: "SIP:a@b"}},
		// Colons after the scheme, in an IPv6 host or in a display name.
		{`<sip:[2001:db8::1]>`, NameAddr{URI: "sip:[2001:db8::1]"}},
		{`"A:B" <sip:a@b>`, NameAddr{DisplayName: "A:B", URI: "sip:a@b"}},
	}
	for _, tt := range tests {
		got, err := ParseNameAddr(tt.in)
		if err != nil {
			t.Errorf("ParseNameAddr(%q): %v", tt.in, err)
			continue
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("ParseNameAddr(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
	// The scheme of a URI starts with a letter (RFC 3261 25.1), so text
	// that has a colon but no scheme before it is no URI.
	for _, bad := range []string{"", "*", "<sip:a@b", "<sip:a@b> junk", "<1:2>", "1:2", "<:x>", "<-a:b>", "<a_b:c>", "<a b:c>", "<[2001:db8::1]:5060>"} {
		if _, err := ParseNameAddr(bad); err == nil {
			t.Errorf("ParseNameAddr(%q) succeeded", bad)
		}
	}
}

func TestNameAddrString(t *testing.T) {
	na := NameAddr{DisplayName: `say "hi"`, URI: "sip:a@b;lr", Params: Params{{"tag", "x"}, {"lr", ""}}}
	if got, want := na.String(), `"say \"hi\"" <sip:a@b;lr>;tag=x;lr`; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestParseVia(t *testing.T) {
	tests := []struct {
		in   string
		want Via
	}{
		{"SIP/2.0/UDP 192.0.2.10:5060;branch=z9hG4bKnashds7;rport",
			Via{Transport: "UDP", Host: "192.0.2.10", Port: 5060, Params: Params{{"branch", "z9hG4bKnashds7"}, {"rport", ""}}}},
		{"SIP/2.0/UDP 192.0.2.10;received=203.0.113.9;rport=40000;branch=z9hG4bK1",
			Via{Transport: "UDP", Host: "192.0.2.10", Params: Params{{"received", "203.0.113.9"}, {"rport", "40000"}, {"branch", "z9hG4bK1"}}}},
		{"SIP / 2.0 / tcp  pcscf.example : 5060 ; branch=z9hG4bK2",
			Via{Transport: "TCP", Host: "pcscf.example", Port: 5060, Params: Params{{"branch", "z9hG4bK2"}}}},
		{"SIP/2.0/UDP [2001:db8::10]:5060;branch=z9hG4bK3",
			Via{Transport: "UDP", Host: "2001:db8::10", Port: 5060, Params: Params{{"branch", "z9hG4bK3"}}}},
		// COLON = SWS ":" SWS, after an IPv6 reference too, and LWS may be
		// a tab.
		{"SIP/2.0/UDP [2001:db8::10] :\t5060;branch=z9hG4bK4",
			Via{Transport: "UDP", Host: "2001:db8::10", Port: 5060, Params: Params{{"branch", "z9hG4bK4"}}}},
		{"SIP/2.0/UDP\tpcscf.example\t: 5060;branch=z9hG4bK5",
			Via{Transport: "UDP", Host: "pcscf.example", Port: 5060, Params: Params{{"branch", "z9hG4bK5"}}}},
		{"SIP/2.0/UDP [2001:db8::10];received=2001:db8::99;branch=z9hG4bK6",
			Via{Transport: "UDP", Host: "2001:db8::10", Params: Params{{"received", "2001:db8::99"}, {"branch", "z9hG4bK6"}}}},
		// An IPv6 address in received is taken in brackets too, and kept
		// without them (RFC 5118 4.5).
		{"SIP/2.0/UDP 192.0.2.10;received=[2001:db8::99];branch=z9hG4bK7",
			Via{Transport: "UDP", Host: "192.0.2.10", Params: Params{{"received", "2001:db8::99"}, {"branch", "z9hG4bK7"}}}},
	}
	for _, tt := range tests {
		got, err := ParseVia(tt.in)
		if err != nil {
			t.Errorf("ParseVia(%q): %v", tt.in, err)
			continue
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("ParseVia(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
	// sent-by = host [ COLON port ] (RFC 3261 25.1), so its brackets
	// hold an IPv6 address alone, as those of a SIP URI do.
	for _, bad := range []string{"", "SIP/2.0/UDP", "SIP/1.0/UDP host", "HTTP/2.0/UDP host",
		"SIP/2.0/UDP [192.0.2.10]:5060;branch=z9hG4bK1", "SIP/2.0/TCP [pcscf.example];branch=z9hG4bK2",
		"SIP/2.0/UDP pcscf.example:;branch=z9hG4bK3", "SIP/2.0/UDP [2001:db8::10]:;branch=z9hG4bK4",
		"SIP/2.0/UDP ue@192.0.2.10:5060;branch=z9hG4bK5", "SIP/2.0/UDP <pcscf.example>;branch=z9hG4bK6",
		// Whitespace goes around the colon before the port alone, not
		// into a host, an IPv6 reference or a port.
		"SIP/2.0/UDP pcscf .example:5060;branch=z9hG4bK7", "SIP/2.0/UDP [2001:db8:: 10]:5060;branch=z9hG4bK8",
		"SIP/2.0/UDP [ 2001:db8::10 ];branch=z9hG4bK9", "SIP/2.0/UDP pcscf.example:50 60;branch=z9hG4bKa",
		// via-received is an IPv4address or an IPv6address, which has no
		// zone (RFC 5954 4.1). Brackets are taken around an IPv6 address
		// alone (RFC 5118 4.5).
		"SIP/2.0/UDP 192.0.2.10;received=fe80::1%eth0", "SIP/2.0/UDP 192.0.2.10;received=fe80::1%25eth0",
		"SIP/2.0/UDP 192.0.2.10;received=[fe80::1%eth0]", "SIP/2.0/UDP 192.0.2.10;received=ue.example",
		"SIP/2.0/UDP 192.0.2.10;received=[ue.example]", "SIP/2.0/UDP 192.0.2.10;received=[192.0.2.99]",
		"SIP/2.0/UDP 192.0.2.10;received=[]", "SIP/2.0/UDP 192.0.2.10;received=[2001:db8::99",
		"SIP/2.0/UDP 192.0.2.10;received"} {
		if _, err := ParseVia(bad); err == nil {
			t.Errorf("ParseVia(%q) succeeded", bad)
		}
	}
}

func TestViaString(t *testing.T) {
	v, err := ParseVia("SIP/2.0/UDP [2001:db8::10]:5060;branch=z9hG4bK3;rport")
	if err != nil {
		t.Fatal(err)
	}
	if v.Branch() != "z9hG4bK3" {
		t.Errorf("Branch() = %q", v.Branch())
	}
	v.Params.Set("rport", "40000")
	v.Params.Set("received", "2001:db8::99")
	if got, want := v.String(), "SIP/2.0/UDP [2001:db8::10]:5060;branch=z9hG4bK3;rport=40000;received=2001:db8::99"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

// Stacks write an IPv6 address in received with brackets or without
// (RFC 5118 4.5). Both read as the same Via, which goes out again
// without them.
func TestViaWithReceivedIPv6InEitherForm(t *testing.T) {
	want := "SIP/2.0/UDP [2001:db8::9:1];received=2001:db8::9:255;branch=z9hG4bKas3"
	for _, in := range []string{
		"SIP/2.0/UDP [2001:db8::9:1];received=[2001:db8::9:255];branch=z9hG4bKas3",
		"SIP/2.0/UDP [2001:db8::9:1];received=2001:db8::9:255;branch=z9hG4bKas3",
	} {
		v, err := ParseVia(in)
		if err != nil {
			t.Errorf("ParseVia(%q): %v", in, err)
			continue
		}
		if got := v.String(); got != want {
			t.Errorf("ParseVia(%q).String() = %q, want %q", in, got, want)
		}
	}
}

func TestParseCSeq(t *testing.T) {
	got, err := ParseCSeq(" 4711   REGISTER ")
	if err != nil || got != (CSeq{4711, REGISTER}) {
		t.Errorf("ParseCSeq = %+v, %v", got, err)
	}
	if got.String() != "4711 REGISTER" {
		t.Errorf("String() = %q", got.String())
	}
	for _, bad := range []string{"", "REGISTER", "x REGISTER", "1 REGISTER extra", "4294967296 REGISTER"} {
		if _, err := ParseCSeq(bad); err == nil {
			t.Errorf("ParseCSeq(%q) succeeded", bad)
		}
	}
}

func TestParseDeltaSeconds(t *testing.T) {
	for in, want := range map[string]uint32{"0": 0, "600000": 600000, "99999999999": math.MaxUint32} {
		if got, err := ParseDeltaSeconds(in); err != nil || got != want {
			t.Errorf("ParseDeltaSeconds(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "-1", "1.5", "60s"} {
		if _, err := ParseDeltaSeconds(bad); err == nil {
			t.Errorf("ParseDeltaSeconds(%q) succeeded", bad)
		}
	}
}

func TestParseMaxForwards(t *testing.T) {
	if n, err := ParseMaxForwards("70"); err != nil || n != 70 {
		t.Errorf("ParseMaxForwards(70) = %d, %v", n, err)
	}
	for _, bad := range []string{"256", "-1", "x"} {
		if _, err := ParseMaxForwards(bad); err == nil {
			t.Errorf("ParseMaxForwards(%q) succeeded", bad)
		}
	}
}

func TestCredentialsWithEmptyNonceRoundTrip(t *testing.T) {
	c, err := ParseCredentials(initialRegisterAuthorization)
	if err != nil {
		t.Fatal(err)
	}
	want := Credentials{
		Username: "001010000000001@" + imsDomain,
		Realm:    imsDomain,
		URI:      "sip:" + imsDomain,
	}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("ParseCredentials = %+v, want %+v", c, want)
	}
	if got := c.String(); got != initialRegisterAuthorization {
		t.Errorf("String() =\n%s\nwant\n%s", got, initialRegisterAuthorization)
	}
}

func TestCredentialsWithQOP(t *testing.T) {
	// RFC 2617 3.5, with an extra auth-param of the kind IMS adds.
	in := `Digest username="Mufasa", realm="testrealm@host.com", nonce="dcd98b7102dd2f0e8b11d0f600bfb0c093", ` +
		`uri="/dir/index.html", qop=auth, nc=00000001, cnonce="0a4f113b", ` +
		`response="6629fae49393a05397450978507c4ef1", opaque="5ccc069c403ebaf9f0171e9517f40e41", integrity-protected="no"`
	c, err := ParseCredentials(in)
	if err != nil {
		t.Fatal(err)
	}
	want := Credentials{
		Username: "Mufasa", Realm: "testrealm@host.com", Nonce: "dcd98b7102dd2f0e8b11d0f600bfb0c093",
		URI: "/dir/index.html", Response: "6629fae49393a05397450978507c4ef1",
		CNonce: "0a4f113b", Opaque: "5ccc069c403ebaf9f0171e9517f40e41", QOP: "auth", NC: "00000001",
		AuthParams: Params{{"integrity-protected", `"no"`}},
	}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("ParseCredentials = %+v, want %+v", c, want)
	}
	again, err := ParseCredentials(c.String())
	if err != nil || !reflect.DeepEqual(again, c) {
		t.Errorf("String() does not parse back: %q", c.String())
	}
}

func TestChallenge(t *testing.T) {
	in := `Digest realm="testrealm@host.com", qop="auth,auth-int", nonce="dcd98b7102dd2f0e8b11d0f600bfb0c093", ` +
		`opaque="5ccc069c403ebaf9f0171e9517f40e41", stale=TRUE, ck="00112233", ik="44556677"`
	c, err := ParseChallenge(in)
	if err != nil {
		t.Fatal(err)
	}
	want := Challenge{
		Realm: "testrealm@host.com", Nonce: "dcd98b7102dd2f0e8b11d0f600bfb0c093",
		Opaque: "5ccc069c403ebaf9f0171e9517f40e41", Stale: true, QOP: []string{"auth", "auth-int"},
		AuthParams: Params{{"ck", `"00112233"`}, {"ik", `"44556677"`}},
	}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("ParseChallenge = %+v, want %+v", c, want)
	}
	wantString := `Digest realm="testrealm@host.com", nonce="dcd98b7102dd2f0e8b11d0f600bfb0c093", ` +
		`opaque="5ccc069c403ebaf9f0171e9517f40e41", stale=true, qop="auth,auth-int", ck="00112233", ik="44556677"`
	if got := c.String(); got != wantString {
		t.Errorf("String() =\n%s\nwant\n%s", got, wantString)
	}
	if _, err := ParseChallenge(`Basic realm="x"`); err == nil {
		t.Error("ParseChallenge accepted Basic")
	}
}

// TS 24.229 7.2A.1: the S-CSCF adds IK and CK for the P-CSCF, which
// takes them out again.
func TestChallengeKeys(t *testing.T) {
	c := Challenge{Realm: "scscf." + imsDomain, Nonce: "bm9uY2U=", Algorithm: AlgorithmAKAv1MD5, QOP: []string{"auth"}}
	if _, _, ok := c.Keys(); ok {
		t.Error("a challenge without keys has them")
	}
	c.SetKeys("0123456789abcdef0123456789abcdef", "fedcba9876543210fedcba9876543210")
	want := `Digest realm="scscf.` + imsDomain + `", nonce="bm9uY2U=", algorithm=AKAv1-MD5, qop="auth", ` +
		`ik="0123456789abcdef0123456789abcdef", ck="fedcba9876543210fedcba9876543210"`
	if got := c.String(); got != want {
		t.Errorf("String() =\n%s\nwant\n%s", got, want)
	}
	parsed, err := ParseChallenge(want)
	if err != nil {
		t.Fatal(err)
	}
	if ik, ck, ok := parsed.Keys(); !ok || ik != "0123456789abcdef0123456789abcdef" || ck != "fedcba9876543210fedcba9876543210" {
		t.Errorf("Keys() = %s, %s, %v", ik, ck, ok)
	}
	parsed.RemoveKeys()
	if got := parsed.String(); strings.Contains(got, "ik=") || strings.Contains(got, "ck=") {
		t.Errorf("after RemoveKeys: %s", got)
	}
}

func TestIntegrityProtectedAndAUTS(t *testing.T) {
	c, err := ParseCredentials(`Digest username="u", realm="r", nonce="n", uri="sip:r", response="", ` +
		`auts="CjkyMzRfOiwg5CfkJ2UK=", integrity-protected=no`)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.IntegrityProtected(); got != IntegrityProtectedNo {
		t.Errorf("IntegrityProtected() = %q, want no", got)
	}
	if auts, ok := c.AUTS(); !ok || auts != "CjkyMzRfOiwg5CfkJ2UK=" {
		t.Errorf("AUTS() = %q, %v", auts, ok)
	}
	c.SetIntegrityProtected(IntegrityProtectedYes)
	if !strings.HasSuffix(c.String(), `auts="CjkyMzRfOiwg5CfkJ2UK=", integrity-protected="yes"`) {
		t.Errorf("String() = %s", c.String())
	}
	c.SetIntegrityProtected("")
	if strings.Contains(c.String(), "integrity-protected") || c.IntegrityProtected() != "" {
		t.Errorf("after removing: %s", c.String())
	}
	var fresh Credentials
	fresh.SetAUTS("5PYxMuX2NOT2NeQ=")
	if !strings.HasSuffix(fresh.String(), `auts="5PYxMuX2NOT2NeQ="`) {
		t.Errorf("String() = %s", fresh.String())
	}
}

// TestMalformedSIPURI: the sip and sips URIs that ParseURI refuses are
// reported, whatever the case of the scheme; a URI that reads, and one
// of another scheme, are not.
func TestMalformedSIPURI(t *testing.T) {
	for uri, want := range map[string]bool{
		"sip:ue@[192.0.2.1]":                true,
		"sip:ue@[example.com]":              true,
		"sip:ue@[2001:db8::1":               true,
		"sip:ue@[2001:db8::1]x":             true,
		"sip:ue@[fe80::1%25eth0]":           true,
		"sip:ue@192.0.2.1:0":                true,
		"sip:ue@192.0.2.1:65536":            true,
		"sip:ue@192.0.2.1:abc":              true,
		"sip:ue@example.com:":               true,
		"sip:ue@[2001:db8::1]:":             true,
		"sip:ue@example.com>":               true,
		"sip:ue@pcscf,scscf.example.com":    true,
		"sip:ue@pcscf_1.example.com":        false,
		"sip:":                              true,
		"sip:ue@":                           true,
		"SIPS:ue@[192.0.2.1]":               true,
		"sip:ue@192.0.2.1:5060":             false,
		"sip:ue@[2001:db8::1]:5060":         false,
		"sips:ue@example.com;transport=tls": false,
		"SIP:ue@192.0.2.1":                  false,
		"sip:192.0.2.1:65535":               false,
		"tel:+12025550100":                  false,
		"mailto:ue@example.com":             false,
		"urn:service:sos":                   false,
		"":                                  false,
		"*":                                 false,
	} {
		if got := MalformedSIPURI(uri); got != want {
			t.Errorf("MalformedSIPURI(%q) = %v, want %v", uri, got, want)
		}
	}
}
