package sip

import (
	"errors"
	"strconv"
	"strings"
)

// NoExpires is what RequestedExpires returns when a REGISTER asks for no
// interval, which leaves the choice to the registrar (RFC 3261 10.3
// step 7).
const NoExpires = -1

// malformedExpires is the interval of a Contact expires parameter that
// does not read (RFC 3261 10.2).
const malformedExpires = 3600

// RequestedExpires reads the interval a REGISTER asks for, in seconds:
// the expires parameter of the Contact, or else the Expires header (RFC
// 3261 10.2.1.1, 10.3 step 7). wildcard reports "Contact: *", which RFC
// 3261 10.3 step 6 allows only with Expires 0.
//
// An expires parameter whose value is not delta-seconds (RFC 3261 25.1:
// digits only, so an empty value, a sign or any other character) is
// malformed and counts as 3600 (RFC 3261 10.2). One above 2**32-1 counts
// as 2**32-1, which 10.2 allows (ParseDeltaSeconds). The 3600 is written
// for the parameter only: neither 10.3 nor 20.19 gives a rule for an
// Expires header that does not read, so that one is an error, which the
// registrar answers with 400. When the parameter is there, the header is
// not read at all.
func RequestedExpires(req *Message) (seconds int, wildcard bool, err error) {
	contact := strings.TrimSpace(req.Get("Contact"))
	if contact == "*" {
		wildcard = true
	} else if contact != "" {
		na, err := ParseNameAddr(contact)
		if err != nil {
			return 0, false, err
		}
		if v, ok := na.Params.Get("expires"); ok {
			n, err := ParseDeltaSeconds(v)
			if err != nil {
				return malformedExpires, false, nil
			}
			return int(n), false, nil
		}
	}
	if v := req.Get("Expires"); v != "" {
		n, err := ParseDeltaSeconds(v)
		if err == nil && wildcard && n != 0 {
			err = errors.New("sip: Contact: * with a non-zero Expires")
		}
		return int(n), wildcard, err
	}
	if wildcard {
		return 0, false, errors.New("sip: Contact: * without Expires")
	}
	return NoExpires, false, nil
}

// ErrTooManyHops means Max-Forwards reached zero (RFC 3261 16.3 step 3).
var ErrTooManyHops = errors.New("sip: Max-Forwards is zero")

// DecrementMaxForwards is RFC 3261 16.6 step 3. A request without
// Max-Forwards gets 70 (RFC 3261 8.1.1.6) less one.
func DecrementMaxForwards(m *Message) error {
	n := 70
	if v := m.Get("Max-Forwards"); v != "" {
		var err error
		if n, err = ParseMaxForwards(v); err != nil {
			return err
		}
	}
	if n <= 0 {
		return ErrTooManyHops
	}
	m.Set("Max-Forwards", strconv.Itoa(n-1))
	return nil
}
