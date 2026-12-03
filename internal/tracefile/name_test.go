package tracefile

import (
	"strings"
	"testing"
	"time"
)

// maxSenderName is the longest sender name that a name of 255 octets
// leaves room for, with the sender type SCSCF and a Trace Recording
// Session Reference of four digits: 255 - len("A20261203.101500+0900-SCSCF.") - len(".00F11000012A.FFFF").
const maxSenderName = 255 - 28 - 18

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
			SenderType: "SCSCF", SenderName: "scscf-1",
			TraceReference:                 testPLMN,
			TraceRecordingSessionReference: 0x1F,
		}, "A20261203.101500-0300-SCSCF.scscf-1.00F11000012A.1F"},
		{Name{
			Start:      time.Date(2026, 12, 3, 1, 15, 0, 0, time.UTC),
			SenderType: "PCSCF", SenderName: "pcscf_a",
			TraceReference:                 testPLMN,
			TraceRecordingSessionReference: 0,
		}, "A20261203.011500+0000-PCSCF.pcscf_a.00F11000012A.0"},
		{Name{
			Start:      time.Date(2026, 12, 3, 10, 15, 0, 0, time.FixedZone("", 9*60*60+30*60)),
			SenderType: "PCSCF", SenderName: "pcscf",
			TraceReference:                 testPLMN,
			TraceRecordingSessionReference: 0xFFFF,
		}, "A20261203.101500+0930-PCSCF.pcscf.00F11000012A.FFFF"},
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
	plus, err := ParseName("A20261203.011500+0000-PCSCF.pcscf.00F11000012A.1")
	if err != nil {
		t.Fatal(err)
	}
	minus, err := ParseName("A20261203.011500-0000-PCSCF.pcscf.00F11000012A.1")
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
		SenderType: "PCSCF", SenderName: "pcscf",
		TraceReference: TraceReference{MCC: "001", MNC: "01"},
	}
	if got, want := n.String(), "A20261203.101500+0000-PCSCF.pcscf.00F110000000.0"; got != want {
		t.Errorf("name is %s, want %s", got, want)
	}
}

func TestNameValidateTurnsDownSenderFieldsThatBreakTheName(t *testing.T) {
	valid := Name{
		Start:      time.Date(2026, 12, 3, 10, 15, 0, 0, time.UTC),
		SenderType: "SCSCF", SenderName: "scscf-1",
		TraceReference: TraceReference{MCC: "001", MNC: "01"},
	}
	for _, c := range []struct{ senderType, senderName string }{
		{"SCSCF", "scscf.ims.example"}, // a dot would add a field
		{"S.CSCF", "scscf-1"},
		{"SCSCF", "../scscf"}, // a path out of the directory
		{"SCSCF", `scscf\1`},
		{"SCSCF", "scscf 1"},
		{"SCSCF", ""},
		{"", "scscf-1"},
	} {
		n := valid
		n.SenderType, n.SenderName = c.senderType, c.senderName
		if err := n.Validate(); err == nil {
			t.Errorf("sender type %q and name %q are valid", c.senderType, c.senderName)
		}
		if CheckSender(c.senderType) == nil && CheckSender(c.senderName) == nil {
			t.Errorf("CheckSender takes both %q and %q", c.senderType, c.senderName)
		}
	}
	if err := CheckSender("pcscf_1-A"); err != nil {
		t.Errorf("CheckSender(pcscf_1-A) = %v, want nil", err)
	}
	n := valid
	n.TraceReference.MCC = "01"
	if err := n.Validate(); err == nil {
		t.Error("a name with MCC 01 is valid")
	}
}

// A file name is at most 255 octets, and the UTC offset of the time is
// hours 00 to 23 and minutes 00 to 59 (B.1), which String writes
// without seconds. Validate turns down a name that String would write
// otherwise, and ParseName reads the longest one back.
func TestNameValidateTurnsDownALongNameAndAnOffsetOutsideB1(t *testing.T) {
	valid := Name{
		Start:      time.Date(2026, 12, 3, 10, 15, 0, 0, time.FixedZone("", 9*60*60)),
		SenderType: "SCSCF", SenderName: strings.Repeat("s", maxSenderName),
		TraceReference:                 TraceReference{MCC: "001", MNC: "01"},
		TraceRecordingSessionReference: 0xFFFF,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("a name of %d octets: %v", len(valid.String()), err)
	}
	if back, err := ParseName(valid.String()); err != nil || !sameName(back, valid) {
		t.Errorf("a name of %d octets reads as %+v, %v", len(valid.String()), back, err)
	}
	for name, change := range map[string]func(n *Name){
		"a name of 256 octets":   func(n *Name) { n.SenderName += "s" },
		"an offset with seconds": func(n *Name) { n.Start = n.Start.In(time.FixedZone("", 9*60*60+30)) },
		"an offset of 24 hours":  func(n *Name) { n.Start = n.Start.In(time.FixedZone("", 24*60*60)) },
		"an offset of -24 hours": func(n *Name) { n.Start = n.Start.In(time.FixedZone("", -24*60*60)) },
		"an offset of 25 hours":  func(n *Name) { n.Start = n.Start.In(time.FixedZone("", 25*60*60)) },
	} {
		n := valid
		change(&n)
		if err := n.Validate(); err == nil {
			t.Errorf("%s is valid: %s", name, n)
		}
	}
	for _, offset := range []int{23*60*60 + 59*60, -(23*60*60 + 59*60)} {
		n := valid
		n.Start = n.Start.In(time.FixedZone("", offset))
		if err := n.Validate(); err != nil {
			t.Errorf("the offset %s: %v", n.Start.Format("-0700"), err)
		}
	}
}

func TestParseNameTurnsDownOtherNames(t *testing.T) {
	for _, s := range []string{
		// Type B, several Trace Recording Sessions: the third example of
		// B.1.
		"B20030115.170000-0300-RNC.RNC02.4358070034D7",
		"A20261203.101500+0900-SCSCF.scscf-1.00F11000012A.1f",    // a lower-case hex letter
		"A20261203.101500+0900-SCSCF.scscf-1.00F11000012A.01F",   // a filler digit
		"A20261203.101500+0900-SCSCF.scscf-1.00F11000012A.10000", // more than 2 octets
		"A20261203.101500+0900-SCSCF.scscf-1.00F11000012A.",
		"A20261203.101500+0900-SCSCF.scscf-1.00F11000012A",
		"A20261203.101500+0900-SCSCF.scscf.ims.00F11000012A.1F",
		"A20261203.101500+0900-SCSCF.a/b.00F11000012A.1F",
		"A20261203.101500+0900-SCSCF..00F11000012A.1F",
		"A20261203.101500+0900-SCSCF.scscf-1.13F23200056.1F",  // 11 digits
		"A20261303.101500+0900-SCSCF.scscf-1.00F11000012A.1F", // month 13
		"A20261203.101500+09:00-SCSCF.scscf-1.00F11000012A.1F",
		// B.1 gives the hours of the offset as 00 to 23 and its minutes as
		// 00 to 59.
		"A20261203.101500+2400-SCSCF.scscf-1.00F11000012A.1F",
		"A20261203.101500-2400-SCSCF.scscf-1.00F11000012A.1F",
		"A20261203.101500+0060-SCSCF.scscf-1.00F11000012A.1F",
		// One octet longer than a file name may be.
		"A20261203.101500+0900-SCSCF." + strings.Repeat("s", maxSenderName+1) + ".00F11000012A.FFFF",
		"A20261203.101500+0900SCSCF.scscf-1.00F11000012A.1F",
		"A20261203.101500+0900‑SCSCF.scscf-1.00F11000012A.1F", // U+2011 of the pattern of B.1
		"A20261203.101500",
		"",
	} {
		if n, err := ParseName(s); err == nil {
			t.Errorf("%q reads as %+v", s, n)
		}
	}
}
