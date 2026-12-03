package tracefile

import (
	"testing"
	"time"
)

func sameTime(a, b time.Time) bool {
	_, aOffset := a.Zone()
	_, bOffset := b.Zone()
	return a.Equal(b) && aOffset == bOffset
}

func sameName(a, b Name) bool {
	return sameTime(a.Start, b.Start) && a.SenderType == b.SenderType && a.SenderName == b.SenderName &&
		a.TraceReference == b.TraceReference && a.TraceRecordingSessionReference == b.TraceRecordingSessionReference
}

func TestNameRoundTrips(t *testing.T) {
	testPLMN := TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0x00, 0x01, 0x2A}}
	for _, c := range []struct {
		name Name
		want string
	}{
		// The first example of TS 32.423 B.1, with the Trace Reference
		// that its explanation gives: the file name it prints has 11
		// digits.
		{Name{
			Start:      time.Date(2009, 9, 28, 23, 15, 0, 0, time.FixedZone("", 2*60*60)),
			SenderType: "MME", SenderName: "MME5",
			TraceReference:                 TraceReference{MCC: "312", MNC: "23", TraceID: [3]byte{0x00, 0x00, 0x56}},
			TraceRecordingSessionReference: 0x125,
		}, "A20090928.231500+0200-MME.MME5.13F232000056.125"},
		// A negative offset puts two hyphens in a row of fields, and the
		// sender type has a hyphen of its own.
		{Name{
			Start:      time.Date(2026, 12, 3, 10, 15, 0, 0, time.FixedZone("", -3*60*60)),
			SenderType: "S-CSCF", SenderName: "scscf-1",
			TraceReference:                 testPLMN,
			TraceRecordingSessionReference: 0x1F,
		}, "A20261203.101500-0300-S-CSCF.scscf-1.00F11000012A.1F"},
		{Name{
			Start:      time.Date(2026, 12, 3, 1, 15, 0, 0, time.UTC),
			SenderType: "P-CSCF", SenderName: "pcscf_a",
			TraceReference:                 testPLMN,
			TraceRecordingSessionReference: 0,
		}, "A20261203.011500+0000-P-CSCF.pcscf_a.00F11000012A.0"},
		{Name{
			Start:      time.Date(2026, 12, 3, 10, 15, 0, 0, time.FixedZone("", 9*60*60+30*60)),
			SenderType: "P-CSCF", SenderName: "pcscf",
			TraceReference:                 testPLMN,
			TraceRecordingSessionReference: 0xFFFF,
		}, "A20261203.101500+0930-P-CSCF.pcscf.00F11000012A.FFFF"},
	} {
		if err := c.name.Validate(); err != nil {
			t.Errorf("%s: %v", c.want, err)
		}
		if got := c.name.String(); got != c.want {
			t.Errorf("name is %s, want %s", got, c.want)
		}
		back, err := ParseName(c.want)
		if err != nil {
			t.Errorf("%s: %v", c.want, err)
		} else if !sameName(back, c.name) {
			t.Errorf("%s reads as %+v, want %+v", c.want, back, c.name)
		}
	}
}

// B.1 lets a zero offset have either sign.
func TestParseNameTakesAZeroOffsetWithEitherSign(t *testing.T) {
	plus, err := ParseName("A20261203.011500+0000-P-CSCF.pcscf.00F11000012A.1")
	if err != nil {
		t.Fatal(err)
	}
	minus, err := ParseName("A20261203.011500-0000-P-CSCF.pcscf.00F11000012A.1")
	if err != nil {
		t.Fatal(err)
	}
	if !sameName(plus, minus) {
		t.Errorf("+0000 reads as %+v and -0000 as %+v", plus, minus)
	}
}

func TestNameCarriesTheTimeToTheSecond(t *testing.T) {
	n := Name{
		Start:      time.Date(2026, 12, 3, 10, 15, 0, 999_000_000, time.UTC),
		SenderType: "P-CSCF", SenderName: "pcscf",
		TraceReference: TraceReference{MCC: "001", MNC: "01"},
	}
	if got, want := n.String(), "A20261203.101500+0000-P-CSCF.pcscf.00F110000000.0"; got != want {
		t.Errorf("name is %s, want %s", got, want)
	}
}

func TestNameValidateTurnsDownSenderFieldsThatBreakTheName(t *testing.T) {
	valid := Name{
		Start:      time.Date(2026, 12, 3, 10, 15, 0, 0, time.UTC),
		SenderType: "S-CSCF", SenderName: "scscf-1",
		TraceReference: TraceReference{MCC: "001", MNC: "01"},
	}
	for _, c := range []struct{ senderType, senderName string }{
		{"S-CSCF", "scscf.ims.example"}, // a dot would add a field
		{"S.CSCF", "scscf-1"},
		{"S-CSCF", "../scscf"}, // a path out of the directory
		{"S-CSCF", `scscf\1`},
		{"S-CSCF", "scscf 1"},
		{"S-CSCF", ""},
		{"", "scscf-1"},
	} {
		n := valid
		n.SenderType, n.SenderName = c.senderType, c.senderName
		if err := n.Validate(); err == nil {
			t.Errorf("sender type %q and name %q are valid", c.senderType, c.senderName)
		}
	}
	n := valid
	n.TraceReference.MCC = "01"
	if err := n.Validate(); err == nil {
		t.Error("a name with MCC 01 is valid")
	}
}

func TestParseNameTurnsDownOtherNames(t *testing.T) {
	for _, s := range []string{
		// Type B, several Trace Recording Sessions: the third example of
		// B.1.
		"B20030115.170000-0300-RNC.RNC02.4358070034D7",
		"A20261203.101500+0900-S-CSCF.scscf-1.00F11000012A.1f",    // a lower-case hex letter
		"A20261203.101500+0900-S-CSCF.scscf-1.00F11000012A.01F",   // a filler digit
		"A20261203.101500+0900-S-CSCF.scscf-1.00F11000012A.10000", // more than 2 octets
		"A20261203.101500+0900-S-CSCF.scscf-1.00F11000012A.",
		"A20261203.101500+0900-S-CSCF.scscf-1.00F11000012A",
		"A20261203.101500+0900-S-CSCF.scscf.ims.00F11000012A.1F",
		"A20261203.101500+0900-S-CSCF.a/b.00F11000012A.1F",
		"A20261203.101500+0900-S-CSCF..00F11000012A.1F",
		"A20261203.101500+0900-S-CSCF.scscf-1.13F23200056.1F",  // 11 digits
		"A20261303.101500+0900-S-CSCF.scscf-1.00F11000012A.1F", // month 13
		"A20261203.101500+09:00-S-CSCF.scscf-1.00F11000012A.1F",
		"A20261203.101500+0900S-CSCF.scscf-1.00F11000012A.1F",
		"A20261203.101500+0900‑S-CSCF.scscf-1.00F11000012A.1F", // U+2011 of the pattern of B.1
		"A20261203.101500",
		"",
	} {
		if n, err := ParseName(s); err == nil {
			t.Errorf("%q reads as %+v", s, n)
		}
	}
}
