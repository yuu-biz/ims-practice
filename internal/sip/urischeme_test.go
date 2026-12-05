package sip

import (
	"errors"
	"testing"
)

// TestTextWithNoSchemeIsNoRequestURI: a Request-URI is a SIP-URI, a
// SIPS-URI or an absoluteURI, which is scheme ":" and a part of at least
// one character (RFC 3261 25.1). Text without that is no URI of any
// scheme, so ParseURI does not report it as a URI of another scheme, and
// MalformedRequestURI and NextHop take it as a Request-URI that does not
// read. It is no sip or sips URI either, which MalformedSIPURI is about.
// A URI of another scheme reads, and NextHop reports its scheme.
func TestTextWithNoSchemeIsNoRequestURI(t *testing.T) {
	for _, s := range []string{"foo", "", "*", ":foo", "1foo:bar", "fo_o:bar", "mailto:"} {
		if _, err := ParseURI(s); err == nil || errors.Is(err, ErrNotSIPURI) {
			t.Errorf("ParseURI(%q): err = %v, want an error that is not ErrNotSIPURI", s, err)
		}
		if !MalformedRequestURI(s) {
			t.Errorf("MalformedRequestURI(%q) = false, want true", s)
		}
		if MalformedSIPURI(s) {
			t.Errorf("MalformedSIPURI(%q) = true, want false", s)
		}
		if _, err := NextHop(&Message{Method: INVITE, RequestURI: s}); !errors.Is(err, ErrMalformedNextHop) {
			t.Errorf("NextHop with Request-URI %q: err = %v, want ErrMalformedNextHop", s, err)
		}
	}
	for _, s := range []string{"tel:+12025550102", "mailto:alice@example.com", "im:alice@example.com", "http://example.com/", "z39.50r://example.com/", "a+b-c.d:x"} {
		if _, err := ParseURI(s); !errors.Is(err, ErrNotSIPURI) {
			t.Errorf("ParseURI(%q): err = %v, want ErrNotSIPURI", s, err)
		}
		if MalformedRequestURI(s) {
			t.Errorf("MalformedRequestURI(%q) = true, want false", s)
		}
		if _, err := NextHop(&Message{Method: INVITE, RequestURI: s}); !errors.Is(err, ErrNotSIPURI) {
			t.Errorf("NextHop with Request-URI %q: err = %v, want ErrNotSIPURI", s, err)
		}
	}
	for _, s := range []string{"sip:", "sip:ue@[192.0.2.1]"} {
		if !MalformedRequestURI(s) {
			t.Errorf("MalformedRequestURI(%q) = false, want true", s)
		}
	}
}
