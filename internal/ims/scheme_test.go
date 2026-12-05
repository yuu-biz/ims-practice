package ims

import "testing"

// TestUnsupportedScheme: a public user identity is a SIP or a tel URI
// (TS 23.003 13.4), so the CSCFs route by those schemes and by SIPS. A
// tel URI of any number is one of them, whether the CSCF can route it or
// not. Text that is no URI, or a SIP URI that does not read, gets the
// 400 of a Request-URI that does not read instead.
func TestUnsupportedScheme(t *testing.T) {
	for uri, want := range map[string]bool{
		"sip:alice@example.com":                 false,
		"SIPS:alice@example.com":                false,
		"tel:+12025550102":                      false,
		"TEL:+12025550102":                      false,
		"tel:5550102;phone-context=example.com": false,
		"sip:alice@[192.0.2.1]":                 false,
		"foo":                                   false,
		"mailto:alice@example.com":              true,
		"im:alice@example.com":                  true,
		"pres:alice@example.com":                true,
		"urn:service:sos":                       true,
		"http://example.com/":                   true,
	} {
		if got := UnsupportedScheme(uri); got != want {
			t.Errorf("UnsupportedScheme(%q) = %v, want %v", uri, got, want)
		}
	}
}
