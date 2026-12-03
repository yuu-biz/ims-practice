package tracefile

import (
	"encoding/hex"
	"fmt"
	"strings"
)

// TraceReference names a Trace Session in all networks: the MCC and
// MNC of the PLMN whose management system started it, and a Trace ID
// of 3 octets that the management system chose (TS 32.422 5.6).
type TraceReference struct {
	// MCC is three decimal digits, and MNC two or three (TS 32.423
	// B.1). The digits stay as written, so that MNC 01 and MNC 001 are
	// different networks.
	MCC, MNC string
	TraceID  [3]byte
}

// Validate reports whether the MCC is three decimal digits and the MNC
// two or three.
func (r TraceReference) Validate() error {
	if err := r.check(); err != nil {
		return fmt.Errorf("tracefile: %w", err)
	}
	return nil
}

func (r TraceReference) check() error {
	if len(r.MCC) != 3 || !isDigits(r.MCC) {
		return fmt.Errorf("MCC %q is not three digits", r.MCC)
	}
	if len(r.MNC) != 2 && len(r.MNC) != 3 || !isDigits(r.MNC) {
		return fmt.Errorf("MNC %q is not two or three digits", r.MNC)
	}
	return nil
}

// String writes a valid Trace Reference as a file name carries it (TS
// 32.423 B.1): 12 upper-case hex digits, the PLMN in 3 octets of BCD
// and then the Trace ID.
//
// The PLMN is the digits of the MCC, then a filler F and the two digits
// of a two-digit MNC, or the three digits of a three-digit MNC. Each
// octet holds two of these digits, the first one in its low half. Hex
// writes the high half of an octet first, so each pair of digits shows
// swapped: MCC 001 and MNC 01 become 00 F1 10.
//
// The worked examples of B.1 decide this order: MCC 405 with MNC 139
// gives 04 15 93, and with MNC 39 gives 04 F5 93. B.1 also labels the
// two halves of each octet, and for a two-digit MNC those labels do
// not match the bytes of its own example.
func (r TraceReference) String() string {
	digits := r.MCC + r.MNC
	if len(r.MNC) == 2 {
		digits = r.MCC + "F" + r.MNC
	}
	var b strings.Builder
	for i := 0; i+1 < len(digits); i += 2 {
		b.WriteByte(digits[i+1])
		b.WriteByte(digits[i])
	}
	fmt.Fprintf(&b, "%X", r.TraceID[:])
	return b.String()
}

// MarshalText writes the Trace Reference as String does, so that JSON
// carries it as those 12 hex digits. It fails for one that Validate
// turns down, whose String would not read back.
func (r TraceReference) MarshalText() ([]byte, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return []byte(r.String()), nil
}

// UnmarshalText reads what MarshalText writes, as ParseTraceReference
// does.
func (r *TraceReference) UnmarshalText(text []byte) error {
	parsed, err := ParseTraceReference(string(text))
	if err != nil {
		return err
	}
	*r = parsed
	return nil
}

// ParseTraceReference reads the 12 hex digits that String writes. It
// reads capitals only, as B.1 writes them in its examples, so that a
// Trace Reference has one spelling.
func ParseTraceReference(s string) (TraceReference, error) {
	r, err := parseTraceReference(s)
	if err != nil {
		return TraceReference{}, fmt.Errorf("tracefile: %w", err)
	}
	return r, nil
}

func parseTraceReference(s string) (TraceReference, error) {
	if len(s) != 12 || !isUpperHex(s) {
		return TraceReference{}, fmt.Errorf("Trace Reference %q is not 12 upper-case hex digits", s)
	}
	var digits []byte
	for i := 0; i < 6; i += 2 {
		digits = append(digits, s[i+1], s[i])
	}
	r := TraceReference{MCC: string(digits[:3]), MNC: string(digits[3:])}
	if digits[3] == 'F' {
		r.MNC = string(digits[4:])
	}
	if err := r.check(); err != nil {
		return TraceReference{}, fmt.Errorf("Trace Reference %q: %w", s, err)
	}
	if _, err := hex.Decode(r.TraceID[:], []byte(s[6:])); err != nil {
		return TraceReference{}, fmt.Errorf("Trace Reference %q: %w", s, err)
	}
	return r, nil
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isUpperHex(s string) bool {
	for i := 0; i < len(s); i++ {
		if !('0' <= s[i] && s[i] <= '9' || 'A' <= s[i] && s[i] <= 'F') {
			return false
		}
	}
	return true
}
