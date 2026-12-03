package tracefile

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Name is the name of a trace file of type A, which holds one Trace
// Recording Session from one sender (TS 32.423 B.1).
type Name struct {
	// Start is the time of the first record in the file. The name
	// carries it to the second, with the UTC offset of its location.
	Start time.Time
	// SenderType is the type of the network element that recorded and
	// sent the file, and SenderName tells that element apart from the
	// others of its type.
	SenderType                     string
	SenderName                     string
	TraceReference                 TraceReference
	TraceRecordingSessionReference uint16
}

// startLayout is the Startdate and the Starttime of B.1: YYYYMMDD, a
// dot, and HHMMSS with the sign, hours and minutes of the offset from
// UTC.
const startLayout = "20060102.150405-0700"

// String writes a valid name in the form of B.1:
//
//	A<Startdate>.<Starttime>-<SenderType>.<SenderName>.<TraceReference>.<TraceRecordingSessionReference>
//
// The Trace Recording Session Reference is upper-case hex without
// leading zeros, as B.1 asks. The pattern of B.1 puts a non-breaking
// hyphen (U+2011) after the Starttime and brackets around the optional
// fields; its examples use an ASCII hyphen and no brackets, and so does
// this name.
func (n Name) String() string {
	return fmt.Sprintf("A%s-%s.%s.%s.%X", n.Start.Format(startLayout),
		n.SenderType, n.SenderName, n.TraceReference, n.TraceRecordingSessionReference)
}

// Validate reports whether String writes a name that ParseName reads
// back to n.
func (n Name) Validate() error {
	if err := n.check(); err != nil {
		return fmt.Errorf("tracefile: %w", err)
	}
	return nil
}

func (n Name) check() error {
	if err := checkSender("sender type", n.SenderType); err != nil {
		return err
	}
	if err := checkSender("sender name", n.SenderName); err != nil {
		return err
	}
	return n.TraceReference.check()
}

// checkSender allows a sender field letters, digits, "-" and "_". A dot
// would split the field in two, since dots separate the fields of the
// name, and a "/" or "\" would take the file out of its directory. The
// Starttime has a fixed length, so the hyphen in a type such as S-CSCF
// is not mistaken for the one that ends the Starttime.
func checkSender(what, v string) error {
	if v == "" {
		return fmt.Errorf("the %s is empty", what)
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '-' || c == '_') {
			return fmt.Errorf("the %s %q holds %q; it may hold only letters, digits, - and _", what, v, c)
		}
	}
	return nil
}

// ParseName reads a name that String writes.
func ParseName(s string) (Name, error) {
	n, err := parseName(s)
	if err != nil {
		return Name{}, fmt.Errorf("tracefile: file name %q: %w", s, err)
	}
	return n, nil
}

func parseName(s string) (Name, error) {
	rest, ok := strings.CutPrefix(s, "A")
	if !ok {
		return Name{}, errors.New("not of type A, one Trace Recording Session from one sender")
	}
	if len(rest) <= len(startLayout) || rest[len(startLayout)] != '-' {
		return Name{}, errors.New("no YYYYMMDD.HHMMSS+hhmm followed by -")
	}
	start, err := time.Parse(startLayout, rest[:len(startLayout)])
	if err != nil {
		return Name{}, fmt.Errorf("no YYYYMMDD.HHMMSS+hhmm followed by -: %w", err)
	}
	fields := strings.Split(rest[len(startLayout)+1:], ".")
	if len(fields) != 4 {
		return Name{}, errors.New("not four fields SenderType.SenderName.TraceReference.TraceRecordingSessionReference after the time")
	}
	ref, err := parseTraceReference(fields[2])
	if err != nil {
		return Name{}, err
	}
	session, err := parseNameSessionReference(fields[3])
	if err != nil {
		return Name{}, err
	}
	n := Name{
		Start:                          start,
		SenderType:                     fields[0],
		SenderName:                     fields[1],
		TraceReference:                 ref,
		TraceRecordingSessionReference: session,
	}
	if err := n.check(); err != nil {
		return Name{}, err
	}
	return n, nil
}

func parseNameSessionReference(s string) (uint16, error) {
	if s == "" || len(s) > 4 || !isUpperHex(s) || len(s) > 1 && s[0] == '0' {
		return 0, fmt.Errorf("Trace Recording Session Reference %q is not 1 to 4 upper-case hex digits without leading zeros", s)
	}
	v, err := strconv.ParseUint(s, 16, 16)
	if err != nil {
		return 0, err
	}
	return uint16(v), nil
}
