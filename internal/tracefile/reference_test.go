package tracefile

import (
	"encoding/json"
	"testing"
)

// The worked examples of TS 32.423 B.1 are the test vectors for the
// order of the digits. For MCC 405 B.1 gives only the octets of the
// PLMN, so the Trace ID is zero there.
func TestTraceReferenceMatchesTheExamplesOfB1(t *testing.T) {
	for _, c := range []struct {
		ref  TraceReference
		want string
	}{
		{TraceReference{MCC: "405", MNC: "139"}, "041593000000"},
		{TraceReference{MCC: "405", MNC: "39"}, "04F593000000"},
		{TraceReference{MCC: "312", MNC: "23", TraceID: [3]byte{0x00, 0x00, 0x56}}, "13F232000056"},
		{TraceReference{MCC: "348", MNC: "570", TraceID: [3]byte{0x00, 0x34, 0xD7}}, "4358070034D7"},
		{TraceReference{MCC: "624", MNC: "25", TraceID: [3]byte{0x55, 0x00, 0x21}}, "26F452550021"},
	} {
		if got := c.ref.String(); got != c.want {
			t.Errorf("%+v is %s, want %s", c.ref, got, c.want)
		}
		back, err := ParseTraceReference(c.want)
		if err != nil {
			t.Errorf("%s: %v", c.want, err)
		} else if back != c.ref {
			t.Errorf("%s reads as %+v, want %+v", c.want, back, c.ref)
		}
	}
}

// The filler tells a two-digit MNC from a three-digit one, so MNC 01
// and MNC 001 stay different networks.
func TestTraceReferenceKeepsTheLengthOfTheMNC(t *testing.T) {
	id := [3]byte{0x00, 0x01, 0x2A}
	for _, c := range []struct {
		ref  TraceReference
		want string
	}{
		{TraceReference{MCC: "001", MNC: "01", TraceID: id}, "00F11000012A"},
		{TraceReference{MCC: "001", MNC: "001", TraceID: id}, "00011000012A"},
	} {
		if got := c.ref.String(); got != c.want {
			t.Errorf("%+v is %s, want %s", c.ref, got, c.want)
		}
		back, err := ParseTraceReference(c.want)
		if err != nil || back != c.ref {
			t.Errorf("%s reads as %+v, %v; want %+v", c.want, back, err, c.ref)
		}
	}
}

func TestTraceReferenceValidateTurnsDownOtherDigits(t *testing.T) {
	for _, r := range []TraceReference{
		{MCC: "01", MNC: "01"},
		{MCC: "0011", MNC: "01"},
		{MCC: "00A", MNC: "01"},
		{MCC: "001", MNC: "1"},
		{MCC: "001", MNC: "0001"},
		{MCC: "001", MNC: "0F"},
	} {
		if err := r.Validate(); err == nil {
			t.Errorf("%+v is valid", r)
		}
	}
	if err := (TraceReference{MCC: "001", MNC: "01"}).Validate(); err != nil {
		t.Error(err)
	}
}

// JSON carries a Trace Reference as the 12 hex digits of String, and
// reads no other spelling back.
func TestTraceReferenceInJSON(t *testing.T) {
	ref := TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0x00, 0x01, 0x2A}}
	b, err := json.Marshal(ref)
	if err != nil || string(b) != `"00F11000012A"` {
		t.Fatalf("Marshal = %s, %v; want \"00F11000012A\"", b, err)
	}
	var back TraceReference
	if err := json.Unmarshal(b, &back); err != nil || back != ref {
		t.Errorf("Unmarshal = %+v, %v; want %+v", back, err, ref)
	}
	if err := json.Unmarshal([]byte(`"00f11000012a"`), &back); err == nil {
		t.Errorf("lower-case hex reads as %+v", back)
	}
	if b, err := json.Marshal(TraceReference{MCC: "1", MNC: "01"}); err == nil {
		t.Errorf("an MCC of one digit marshals as %s", b)
	}
}

func TestParseTraceReferenceTurnsDownOtherSpellings(t *testing.T) {
	for _, s := range []string{
		"00F11000012a",  // a lower-case hex letter
		"13F23200056",   // 11 digits, as the first example of B.1 prints it
		"00F11000012A0", // 13 digits
		"F0F11000012A",  // a filler in the MCC
		"00011F00012A",  // a filler inside the MNC
		"0AF11000012A",  // a hex letter in the MCC
		"",
	} {
		if r, err := ParseTraceReference(s); err == nil {
			t.Errorf("%q reads as %+v", s, r)
		}
	}
}
