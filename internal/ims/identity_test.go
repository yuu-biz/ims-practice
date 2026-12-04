package ims

import (
	"testing"

	"github.com/yuu-biz/ims-practice/internal/sip"
)

const domain = "ims.mnc001.mcc001.3gppnetwork.org"

func TestIdentities(t *testing.T) {
	publicID, err := PublicIdentity(`"UE" <sip:001010000000001@` + domain + `:5060;user=phone>;tag=1`)
	if err != nil {
		t.Fatal(err)
	}
	if publicID != "sip:001010000000001@"+domain {
		t.Errorf("public identity = %q", publicID)
	}

	// Without Authorization the private identity is derived from To.
	req := &sip.Message{Method: sip.REGISTER, RequestURI: "sip:" + domain}
	privateID, creds, err := PrivateIdentity(req, publicID)
	if err != nil || creds != nil || privateID != "001010000000001@"+domain {
		t.Errorf("derived private identity = %q, %v, %v", privateID, creds, err)
	}

	req.Add("Authorization", `Digest username="impi@`+domain+`", realm="`+domain+`", nonce="", uri="sip:`+domain+`", response=""`)
	privateID, creds, err = PrivateIdentity(req, publicID)
	if err != nil || creds == nil || privateID != "impi@"+domain {
		t.Errorf("private identity from Authorization = %q, %v", privateID, err)
	}
}

func TestCanonicalURI(t *testing.T) {
	tests := map[string]string{
		"tel:+1-202-555-0101;phone-context=example": "tel:+12025550101",
		"TEL:+12025550101":                          "tel:+12025550101",
		"sip:alice@EXAMPLE.org:5060;transport=udp":  "sip:alice@example.org",
		"SIP:%61lice@example.org":                   "sip:alice@example.org",
		"sip:a%40b@example.org":                     "sip:a%40b@example.org",
	}
	for in, want := range tests {
		if got, err := CanonicalURI(in); err != nil || got != want {
			t.Errorf("CanonicalURI(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := CanonicalURI("tel:5550101"); err == nil {
		t.Error("a local number without + was accepted")
	}
}

// TestCanonicalURIOfAnIPv6Host: the host keeps its brackets (RFC 3261
// 25.1) and the address is in the text of RFC 5952 4, whose examples
// these are.
func TestCanonicalURIOfAnIPv6Host(t *testing.T) {
	tests := map[string]string{
		"sip:alice@[2001:db8::1]":                    "sip:alice@[2001:db8::1]",
		"sip:alice@[2001:db8::1]:5060":               "sip:alice@[2001:db8::1]",
		"sip:+12025550101@[2001:db8::1];user=phone":  "sip:+12025550101@[2001:db8::1]",
		"sips:alice@[2001:db8::1];transport=tcp?x=y": "sips:alice@[2001:db8::1]",
		"SIP:%41lice@[2001:DB8::A]":                  "sip:Alice@[2001:db8::a]",
		"sip:alice@[2001:0db8::0001]":                "sip:alice@[2001:db8::1]",   // 4.1
		"sip:alice@[2001:db8:0:0:0:0:2:1]":           "sip:alice@[2001:db8::2:1]", // 4.2.1
		"sip:alice@[2001:db8::0:1]":                  "sip:alice@[2001:db8::1]",
		"sip:alice@[2001:db8::1:1:1:1:1]":            "sip:alice@[2001:db8:0:1:1:1:1:1]", // 4.2.2
		"sip:alice@[2001:0:0:1:0:0:0:1]":             "sip:alice@[2001:0:0:1::1]",        // 4.2.3
		"sip:alice@[2001:db8:0:0:1:0:0:1]":           "sip:alice@[2001:db8::1:0:0:1]",
		"sip:alice@[0:0:0:0:0:FFFF:192.0.2.1]":       "sip:alice@[::ffff:192.0.2.1]", // 5
		"sip:alice@[::ffff:c000:201]":                "sip:alice@[::ffff:192.0.2.1]",
		"sip:alice@[::ffff:192.0.2.1]":               "sip:alice@[::ffff:192.0.2.1]",
		// Only an IPv4-mapped address has the dotted form: 64:ff9b::/96
		// and ::/96 embed an IPv4 address too, and are in hexadecimal.
		"sip:alice@[64:ff9b::192.0.2.33]":             "sip:alice@[64:ff9b::c000:221]",
		"sip:alice@[::192.0.2.1]":                     "sip:alice@[::c000:201]",
		"sip:alice@[::1]":                             "sip:alice@[::1]",
		"sip:001010000000001@[2001:db8::1]:5060;lr=1": "sip:001010000000001@[2001:db8::1]",
	}
	for in, want := range tests {
		if got, err := CanonicalURI(in); err != nil || got != want {
			t.Errorf("CanonicalURI(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

// TestCanonicalURIOfAnotherHost pins the canonical form, and so the
// key of the stores, of an identity with a domain name or an IPv4
// address: writing an IPv6 host with brackets leaves them as they were.
func TestCanonicalURIOfAnotherHost(t *testing.T) {
	tests := map[string]string{
		"sip:001010000000001@" + domain:            "sip:001010000000001@" + domain,
		"sip:Alice@IMS.Example:5060;transport=tcp": "sip:Alice@ims.example",
		"sips:alice@host.example?x=y":              "sips:alice@host.example",
		"sip:+12025550101@host.example;user=phone": "sip:+12025550101@host.example",
		"sip:%41lice@host.example.":                "sip:Alice@host.example.",
		"sip:a%3Ab@host.example":                   "sip:a%3Ab@host.example",
		"sip:a:pw@host.example":                    "sip:a:pw@host.example",
		"sip:alice@192.0.2.1":                      "sip:alice@192.0.2.1",
		"SIP:alice@192.0.2.1:5060;transport=udp":   "sip:alice@192.0.2.1",
		"sips:001010000000001@192.0.2.1":           "sips:001010000000001@192.0.2.1",
		"sip:example.com":                          "sip:@example.com",
		"tel:+1-202-555-0101":                      "tel:+12025550101",
	}
	for in, want := range tests {
		if got, err := CanonicalURI(in); err != nil || got != want {
			t.Errorf("CanonicalURI(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

// TestCanonicalURIOfAMalformedIPv6Reference: a host in brackets that
// holds ":" but is no IPv6 address of RFC 3986 (RFC 5954 4.1) has no
// canonical form, nor has one with a zone, which the IPv6reference of a
// SIP URI does not hold. Nor has a URI that sip.ParseURI refuses.
func TestCanonicalURIOfAMalformedIPv6Reference(t *testing.T) {
	for _, in := range []string{
		"sip:alice@[]", "sip:alice@[2001:db8::1", "sip:alice@[2001:db8::1]x", "sip:alice@2001:db8::1",
		"sip:alice@[1:2:3:4:5:6:7:8:9]", "sip:alice@[2001:db8:::1]", "sip:alice@[2001:db8::g]",
		"sip:alice@[2001:db8:::192.0.2.1]", "sip:alice@[::ffff:192.0.2.256]", "sip:alice@[fe80::1%25eth0]",
	} {
		if got, err := CanonicalURI(in); err == nil {
			t.Errorf("CanonicalURI(%q) = %q, want an error", in, got)
		}
		if PublicIdentityKey(in) != in {
			t.Errorf("PublicIdentityKey(%q) = %q, want the identity itself", in, PublicIdentityKey(in))
		}
	}
}

// TestCanonicalURIOfBracketsWithoutAColon pins what a host in brackets
// without ":" gives. It is no IPv6reference (RFC 3261 25.1), but
// sip.ParseURI takes it and drops the brackets, so CanonicalURI sees a
// name or an IPv4 address and writes it as one.
func TestCanonicalURIOfBracketsWithoutAColon(t *testing.T) {
	tests := map[string]string{
		"sip:alice@[192.0.2.1]":   "sip:alice@192.0.2.1",
		"sip:alice@[example.com]": "sip:alice@example.com",
	}
	for in, want := range tests {
		if got, err := CanonicalURI(in); err != nil || got != want {
			t.Errorf("CanonicalURI(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

// TestCanonicalURIIsItsOwnCanonicalForm runs a spread of public
// identities through CanonicalURI twice: the canonical form is a SIP or
// tel URI whose canonical form is itself, the same identity as the one
// it came from.
func TestCanonicalURIIsItsOwnCanonicalForm(t *testing.T) {
	var ids []string
	for _, scheme := range []string{"sip:", "SIP:", "sips:"} {
		for _, user := range []string{"001010000000001", "+12025550101", "alice", "Alice", "a%3Ab", "a%2Bb", "%41lice", "a;b", "a:pw", ""} {
			for _, host := range []string{domain, "IMS.Example", "192.0.2.1", "192.0.2.1:5060", "[2001:db8::1]",
				"[2001:db8::1]:5060", "[2001:DB8:0:0::1]", "[::ffff:192.0.2.1]", "[::FFFF:c000:201]", "[::1]",
				"host.example;transport=tcp", "host.example;user=phone", "host.example?x=y", "[2001:db8::1];user=phone"} {
				ids = append(ids, scheme+user+"@"+host)
			}
		}
	}
	ids = append(ids, "tel:+12025550101", "tel:+1-202-555-0101", "TEL:+1.202.555.0101;phone-context=x")
	for _, id := range ids {
		c, err := CanonicalURI(id)
		if err != nil {
			t.Errorf("CanonicalURI(%q): %v", id, err)
			continue
		}
		if again, err := CanonicalURI(c); err != nil || again != c {
			t.Errorf("CanonicalURI(%q) = %q, whose canonical form is %q, %v", id, c, again, err)
		}
		if !SamePublicIdentity(id, c) {
			t.Errorf("%q and its canonical form %q are not the same identity", id, c)
		}
	}
}

// TestSamePublicIdentity takes its pairs from the examples of RFC 3261
// 19.1.4 and RFC 3966. The canonical form of a public identity has no
// port and no parameters, so URIs that differ only in those name one
// identity, although as SIP URIs they are not equivalent.
func TestSamePublicIdentity(t *testing.T) {
	same := [][2]string{
		{"sip:%61lice@atlanta.com;transport=TCP", "sip:alice@AtLanTa.CoM;Transport=tcp"},
		{"sip:carol@chicago.com", "sip:carol@chicago.com;newparam=5"},
		{"sip:carol@chicago.com", "sip:carol@chicago.com;security=on"},
		{"sip:bob@biloxi.com", "sip:bob@biloxi.com:5060"},
		{"tel:+1-201-555-0123", "tel:+12015550123"},
		{"tel:+12015550123", "TEL:+1.201.555.0123"},
		// RFC 5954 4.2: the texts of one IPv6 address are one host.
		{"sip:bob@[::ffff:192.0.2.128]", "sip:bob@[::ffff:c000:280]"},
		{"sip:bob@[2001:db8::9:1]", "sip:bob@[2001:db8::9:01]"},
		{"sip:bob@[0:0:0:0:0:FFFF:129.144.52.38]", "sip:bob@[::FFFF:129.144.52.38]"},
	}
	for _, p := range same {
		if !SamePublicIdentity(p[0], p[1]) {
			t.Errorf("%s and %s are not the same identity", p[0], p[1])
		}
		if PublicIdentityKey(p[0]) != PublicIdentityKey(p[1]) {
			t.Errorf("%s and %s have the keys %q and %q", p[0], p[1], PublicIdentityKey(p[0]), PublicIdentityKey(p[1]))
		}
	}
	different := [][2]string{
		// 19.1.4: different usernames, since the userinfo compares with case.
		{"SIP:ALICE@AtLanTa.CoM;Transport=udp", "sip:alice@AtLanTa.CoM;Transport=UDP"},
		{"sip:bob@phone21.boxesbybob.com", "sip:bob@192.0.2.4"},
		{"sip:alice@atlanta.com", "sips:alice@atlanta.com"},
		{"sip:+12015550123@atlanta.com;user=phone", "tel:+12015550123"},
		{"sip:alice@atlanta.com", "not a URI"},
		{"sip:bob@[2001:db8::1]", "sip:bob@[2001:db8::2]"},
	}
	for _, p := range different {
		if SamePublicIdentity(p[0], p[1]) {
			t.Errorf("%s and %s are the same identity", p[0], p[1])
		}
		if PublicIdentityKey(p[0]) == PublicIdentityKey(p[1]) {
			t.Errorf("%s and %s have the same key %q", p[0], p[1], PublicIdentityKey(p[0]))
		}
	}
}

// TestTelNumber: the number of a tel URI comes without its parameters.
// A tel URI with no telephone-subscriber, a form that RFC 3966 3 does
// not have, carries no number.
func TestTelNumber(t *testing.T) {
	numbers := map[string]string{
		"tel:+12025550101":                 "+12025550101",
		"TEL:+1-202-555-0101":              "+1-202-555-0101",
		"tel:+12025550101;npdi":            "+12025550101",
		"tel:5550101;phone-context=+1-202": "5550101",
	}
	for uri, want := range numbers {
		if got, ok := TelNumber(uri); !ok || got != want {
			t.Errorf("TelNumber(%q) = %q, %v; want %q", uri, got, ok, want)
		}
	}
	none := []string{"tel:", "tel:;phone-context=+1-202", "sip:+12025550101@" + domain + ";user=phone", "+12025550101", ""}
	for _, uri := range none {
		if got, ok := TelNumber(uri); ok {
			t.Errorf("TelNumber(%q) = %q, true; want no number", uri, got)
		}
	}
}
