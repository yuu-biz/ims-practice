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

// maxNameLength bounds a name, in octets. B.1 sets no length, but the
// name is the name of a file, and the file systems of Linux (ext4, XFS,
// Btrfs, tmpfs) take at most 255 octets for one. A longer name could
// not be stored under its own name anywhere, however often it was sent.
const maxNameLength = 255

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
	if err := checkOffset(n.Start); err != nil {
		return err
	}
	if err := n.TraceReference.check(); err != nil {
		return err
	}
	if l := len(n.String()); l > maxNameLength {
		return fmt.Errorf("the name is %d octets long; a file name is at most %d", l, maxNameLength)
	}
	return nil
}

// checkOffset reports whether the UTC offset of t is one that B.1
// writes: hours 00 to 23 and minutes 00 to 59, and so a whole number of
// minutes under a day.
func checkOffset(t time.Time) error {
	_, offset := t.Zone()
	if offset%60 != 0 || offset <= -24*60*60 || offset >= 24*60*60 {
		return fmt.Errorf("the UTC offset %s is not hours 00 to 23 and minutes 00 to 59", time.Duration(offset)*time.Second)
	}
	return nil
}

// CheckSender reports whether v may be the SenderType or the SenderName
// of a name: letters, digits, "-" and "_", at least one. A node checks
// its own name with it before it sends any file under that name.
func CheckSender(v string) error {
	if err := checkSender("sender", v); err != nil {
		return fmt.Errorf("tracefile: %w", err)
	}
	return nil
}

// checkSender allows a sender field letters, digits, "-" and "_". A dot
// would split the field in two, since dots separate the fields of the
// name, and a "/" or "\" would take the file out of its directory. The
// Starttime has a fixed length, so a hyphen in a sender field is not
// mistaken for the one that ends the Starttime.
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
	// In UTC for the same reason as parseDateTime.
	start, err := time.ParseInLocation(startLayout, rest[:len(startLayout)], time.UTC)
	if err != nil {
		return Name{}, fmt.Errorf("no YYYYMMDD.HHMMSS+hhmm followed by -: %w", err)
	}
	// time.Parse takes 24 for the hours of the offset and 60 for its
	// minutes, which B.1 does not.
	if hhmm := rest[len(startLayout)-4 : len(startLayout)]; hhmm[:2] > "23" || hhmm[2:] > "59" {
		return Name{}, fmt.Errorf("the UTC offset %s is not hours 00 to 23 and minutes 00 to 59", rest[len(startLayout)-5:len(startLayout)])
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
