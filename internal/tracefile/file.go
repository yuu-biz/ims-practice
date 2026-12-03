// Package tracefile names, writes and reads the trace files of TS
// 32.423: the XML file of Annex A that holds the messages of one Trace
// Recording Session, and its name of B.1.
//
// A network element traced at depth Maximum records the signalling
// messages of the traced user as they crossed the wire (TS 32.421 4.1),
// and sends the Trace Collection Entity one file per Trace Recording
// Session. Encode writes such a file and Decode reads it back. Decode
// is also the check of a file: it turns down a file that breaks the
// schema of A.2.2, or that holds what Encode does not write.
package tracefile

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/yuu-biz/ims-practice/internal/sip"
)

// namespace is the target namespace of the schema (A.2.2).
const namespace = "http://www.3gpp.org/ftp/specs/archive/32_series/32.423#traceData"

// fileFormatVersion is the abridged number and version of TS 32.423
// V20.1.0, made by the rule that A.1 gives for fileFormatVersion: the
// third number of the version is dropped with its dot.
const fileFormatVersion = "32.423 V20.1"

// protocol and version name SIP 2.0 (RFC 3261 7.1) in rawMsg. TS 32.423
// gives no values for SIP, so these are this implementation's choice.
const (
	protocol = "SIP"
	version  = "2.0"
)

// File is the content of one trace file of type A: the messages of one
// Trace Recording Session that one network element recorded.
type File struct {
	// SenderType is the type of the network element that recorded the
	// messages and sends the file, such as SCSCF. B.1 takes it from the
	// managedElementType of TS 32.622 6.1.5.1: the name of the IOC of the
	// element without "Function", which makes SCSCF of SCSCFFunction and
	// PCSCF of PCSCFFunction (TS 28.622 4.4.1). The file writes it as the
	// elementType of fileSender too.
	SenderType string
	// BeginTime is the time of the first record in the file. The file
	// writes the time of each message as the seconds after it.
	BeginTime time.Time
	Session   TraceRecordingSession
}

// TraceRecordingSession is what one network element records of one SIP
// session or standalone transaction of the traced user (TS 32.422 5.1).
type TraceRecordingSession struct {
	// Reference is the Trace Recording Session Reference, 2 octets (TS
	// 32.422 5.7). It tells the recording apart from the others of the
	// same Trace Session.
	Reference uint16
	// Start is the start time of the call.
	Start    time.Time
	Messages []Message
	// TraceReference names the Trace Session that the recording belongs
	// to.
	TraceReference TraceReference
}

// Message is one recorded signalling message.
type Message struct {
	// Interface is the interface the message crossed, such as Gm or Mw
	// (TS 32.422 5.5). The file writes it in the function attribute.
	Interface string
	// Time is when the message crossed the wire. The file carries it to
	// the millisecond, as A.1 gives changeTime in seconds and
	// milliseconds.
	Time      time.Time
	Initiator Endpoint
	Target    Endpoint
	// Raw is the message as it was sent or received, so string(Raw) is
	// its SIP text. At depth Maximum the file holds it in encoded form
	// (A.1).
	Raw []byte
}

// Endpoint is the network element that sent the message (the
// initiator) or the one it was sent to (the target).
//
// SIMPLIFIED: TS 32.423 A.1. A.1 gives the content of initiator as the
// LDN of the element that sent the message, and the content of target
// as the LDN or the IP address of the element it was sent to; either
// may be empty when it is the sender of the file or the mobile. The
// network elements here are named by no Network Resource Model and so
// have no LDN, and an Endpoint gives the element by its IP address and
// port for both.
type Endpoint struct {
	// Address is the IP address and port of the element, such as
	// 192.0.2.20:5060.
	Address string
	// Type is the type of the element, such as PCSCF, or empty when it
	// is not known. The schema makes it an NCName.
	Type string
}

// Name is the message name of the file (msg/@name): the method of a
// request, or the status code and reason phrase of a response, as the
// start line of Raw gives them.
func (m Message) Name() (string, error) {
	p, err := sip.Parse(m.Raw)
	if err != nil {
		return "", fmt.Errorf("the raw message is not a SIP message: %w", err)
	}
	if p.IsRequest() {
		return string(p.Method), nil
	}
	if p.Reason == "" {
		return strconv.Itoa(p.StatusCode), nil
	}
	return strconv.Itoa(p.StatusCode) + " " + p.Reason, nil
}

// The types below are the elements of the schema of A.2.2 that Encode
// writes, with the names of the schema, in its order. The elements are
// in the namespace of the schema and the attributes in none: the root
// declares the namespace as the default, and the elements below take it
// from there.
type traceCollecFile struct {
	XMLName         xml.Name        `xml:"http://www.3gpp.org/ftp/specs/archive/32_series/32.423#traceData traceCollecFile"`
	FileHeader      fileHeader      `xml:"fileHeader"`
	TraceRecSession traceRecSession `xml:"traceRecSession"`
}

type fileHeader struct {
	FileFormatVersion string      `xml:"fileFormatVersion,attr"`
	FileSender        fileSender  `xml:"fileSender"`
	TraceCollec       traceCollec `xml:"traceCollec"`
}

type fileSender struct {
	ElementType string `xml:"elementType,attr"`
}

type traceCollec struct {
	BeginTime string `xml:"beginTime,attr"`
}

type traceRecSession struct {
	TraceRecSessionRef string          `xml:"traceRecSessionRef,attr"`
	Stime              string          `xml:"stime,attr"`
	Msg                []msg           `xml:"msg"`
	TraceSessionRef    traceSessionRef `xml:"traceSessionRef"`
}

type msg struct {
	Function       string   `xml:"function,attr"`
	Name           string   `xml:"name,attr"`
	ChangeTime     string   `xml:"changeTime,attr"`
	VendorSpecific bool     `xml:"vendorSpecific,attr"`
	Initiator      endpoint `xml:"initiator"`
	Target         endpoint `xml:"target"`
	RawMsg         rawMsg   `xml:"rawMsg"`
}

type endpoint struct {
	Type    string `xml:"type,attr,omitempty"`
	Content string `xml:",chardata"`
}

type rawMsg struct {
	Protocol string `xml:"protocol,attr"`
	Version  string `xml:"version,attr"`
	Hex      string `xml:",chardata"`
}

type traceSessionRef struct {
	MCC     string `xml:"MCC"`
	MNC     string `xml:"MNC"`
	TraceID string `xml:"TRACE_ID"`
}

// Encode writes f as the XML of A.2.2 in UTF-8. The same File always
// gives the same bytes, so a collector can tell a file that is sent
// again from a different one by comparing them. Encode refuses a File
// that Decode would turn down, or would read back as another File, so
// that Decode reads back all that Encode writes: the time of a message
// to the millisecond after the begin time, as A.1 gives changeTime,
// and in the UTC offset of the begin time.
//
// SIMPLIFIED: TS 32.441 5.1, TS 32.421 5.3.2. The file does not name
// the traced user, although TS 32.441 5.1 asks the trace record files of
// a subscriber trace to identify the subscriber, and TS 32.421 5.3.2 has
// the trace data correlated by the Trace Reference and the Public User
// Identity. The ue element of TS 32.423 A.1 is for that identity, and
// A.1 lists the Public User Identity among its types, but the schema of
// A.2.2 makes its value a long, which a SIP URI is not. Encode writes no
// ue element. Whoever reads the files finds the user from the Trace
// Reference, through the activation of the Trace Session that named
// the user.
func Encode(f File) ([]byte, error) {
	s := f.Session
	if err := checkText("sender type", f.SenderType); err != nil {
		return nil, fmt.Errorf("tracefile: %w", err)
	}
	if err := checkDateTime("begin time", f.BeginTime); err != nil {
		return nil, fmt.Errorf("tracefile: %w", err)
	}
	if err := checkDateTime("start time", s.Start); err != nil {
		return nil, fmt.Errorf("tracefile: %w", err)
	}
	if err := s.TraceReference.check(); err != nil {
		return nil, fmt.Errorf("tracefile: %w", err)
	}
	// The schema makes the MNC a positive integer, so an MNC of zeros
	// cannot be written.
	if n, _ := strconv.Atoi(s.TraceReference.MNC); n == 0 {
		return nil, fmt.Errorf("tracefile: MNC %q is not a positive integer, which the schema requires", s.TraceReference.MNC)
	}
	file := traceCollecFile{
		FileHeader: fileHeader{
			FileFormatVersion: fileFormatVersion,
			FileSender:        fileSender{ElementType: f.SenderType},
			TraceCollec:       traceCollec{BeginTime: formatDateTime(f.BeginTime)},
		},
		TraceRecSession: traceRecSession{
			// The schema makes the reference hexBinary of at most 2
			// octets, which takes an even number of hex digits; A.1
			// writes it without filler digits. The file follows the
			// schema with all 4 digits, and the file name follows A.1
			// and B.1.
			TraceRecSessionRef: fmt.Sprintf("%04X", s.Reference),
			Stime:              formatDateTime(s.Start),
			TraceSessionRef: traceSessionRef{
				MCC: s.TraceReference.MCC,
				// A.1 writes the MNC without a filler digit, and the
				// schema reads it as a number, for which 01 and 001 are
				// the same. The digits are written as they are, so that a
				// reader knows a two-digit MNC from a three-digit one.
				MNC:     s.TraceReference.MNC,
				TraceID: fmt.Sprintf("%X", s.TraceReference.TraceID[:]),
			},
		},
	}
	for i, m := range s.Messages {
		x, err := encodeMsg(f.BeginTime, m)
		if err != nil {
			return nil, fmt.Errorf("tracefile: message %d: %w", i+1, err)
		}
		file.TraceRecSession.Msg = append(file.TraceRecSession.Msg, x)
	}
	body, err := xml.MarshalIndent(file, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("tracefile: %w", err)
	}
	return append([]byte(xml.Header), append(body, '\n')...), nil
}

func encodeMsg(begin time.Time, m Message) (msg, error) {
	name, err := m.Name()
	if err != nil {
		return msg{}, err
	}
	if m.Time.Before(begin) {
		return msg{}, fmt.Errorf("its time %s is before the begin time %s", formatDateTime(m.Time), formatDateTime(begin))
	}
	since := m.Time.Sub(begin).Truncate(time.Millisecond)
	if since > maxChangeTime {
		return msg{}, fmt.Errorf("its time %s is more than %s after the begin time %s", formatDateTime(m.Time), maxChangeTime, formatDateTime(begin))
	}
	if err := checkMessageTime(begin.Add(since)); err != nil {
		return msg{}, err
	}
	for _, e := range []Endpoint{m.Initiator, m.Target} {
		if e.Type != "" && !isNCName(e.Type) {
			return msg{}, fmt.Errorf("the endpoint type %q is not an NCName", e.Type)
		}
	}
	for _, t := range []struct{ what, text string }{
		{"interface", m.Interface}, {"name", name},
		{"initiator", m.Initiator.Address}, {"target", m.Target.Address},
	} {
		if err := checkText(t.what, t.text); err != nil {
			return msg{}, err
		}
	}
	ms := since.Milliseconds()
	return msg{
		Function:       m.Interface,
		Name:           name,
		ChangeTime:     fmt.Sprintf("%d.%03d", ms/1000, ms%1000),
		VendorSpecific: false,
		Initiator:      endpoint{Type: m.Initiator.Type, Content: m.Initiator.Address},
		Target:         endpoint{Type: m.Target.Type, Content: m.Target.Address},
		RawMsg:         rawMsg{Protocol: protocol, Version: version, Hex: fmt.Sprintf("%X", m.Raw)},
	}, nil
}

// formatDateTime writes an XML Schema dateTime with the UTC offset of
// the time's location, as A.1 gives beginTime ("2001-09-11T09:30:47-05:00").
func formatDateTime(t time.Time) string { return t.Format(time.RFC3339Nano) }

// checkDateTime reports whether a dateTime carries t as it is: the year
// of t in its own UTC offset is 1 to 9999, the four digits of the year
// of a dateTime, which has no year 0; and the offset is one of B.1,
// hours 00 to 23 and minutes 00 to 59, as the name of the file gives
// it, since a dateTime writes the offset in hours and minutes alone.
func checkDateTime(what string, t time.Time) error {
	if y := t.Year(); y < 1 || y > 9999 {
		return fmt.Errorf("the %s %s is not in the years 1 to 9999", what, formatDateTime(t))
	}
	if err := checkOffset(t); err != nil {
		return fmt.Errorf("the %s %s: %w", what, formatDateTime(t), err)
	}
	return nil
}

// checkMessageTime reports whether the time of a message, the begin
// time and the changeTime after it, is in the years 1 to 9999 in UTC.
// A reader gives the time of a message in UTC, as RFC 3339 does, with
// four digits of year; the HTTP API of the TCE does.
func checkMessageTime(t time.Time) error {
	if y := t.UTC().Year(); y < 1 || y > 9999 {
		return fmt.Errorf("its time %s is not in the years 1 to 9999 in UTC", t.UTC().Format(time.RFC3339Nano))
	}
	return nil
}

// checkText reports whether s reads back as it is from the text of an
// XML document: UTF-8 of the characters of the Char production of XML
// 1.0, which leaves out the control characters but tab, line feed and
// carriage return, and U+FFFE and U+FFFF. encoding/xml writes U+FFFD in
// place of an octet that is not UTF-8 and of any other character.
func checkText(what, s string) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf("the %s %q is not UTF-8", what, s)
	}
	for _, r := range s {
		if !(r == 0x09 || r == 0x0A || r == 0x0D || 0x20 <= r && r <= 0xD7FF || 0xE000 <= r && r <= 0xFFFD || 0x10000 <= r && r <= 0x10FFFF) {
			return fmt.Errorf("the %s %q holds %U, which XML does not allow", what, s, r)
		}
	}
	return nil
}

// isNCName tells whether s is a non-colonised name (Namespaces in XML
// 1.0, section 3). The check covers the ASCII range exactly and lets
// other letters through.
func isNCName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r == '_' || unicode.IsLetter(r):
		case i > 0 && (r == '-' || r == '.' || unicode.IsDigit(r)):
		default:
			return false
		}
	}
	return true
}
