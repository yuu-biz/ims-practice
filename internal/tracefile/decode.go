package tracefile

import (
	"bytes"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Decode reads a file that Encode writes, and so checks it. It turns
// down a file that breaks a constraint of the schema of A.2.2: the
// order of the child elements, the attributes the schema requires, and
// the form of the values, such as the hex of rawMsg, the three digits
// of the MCC, the range of the MNC, the 3 octets of the Trace ID and
// the 2 octets of traceRecSessionRef. It also turns down what Encode
// does not write, so that all a file holds is in the File that Decode
// returns. The error names the element and says which constraint the
// file breaks. A file of more elements than one for each 32 octets,
// more than a trace file holds, is turned down as soon as the decoder
// comes to the element past that bound.
//
// SIMPLIFIED: TS 32.423 A.1 and A.2.2. Decode reads only the form of
// the file that Encode writes, although the schema allows more. It
// turns down a file that leaves out an optional part that Encode always
// writes: the traceRecSession, the elementType of fileSender, the stime
// of traceRecSession, and the initiator, target and rawMsg of each msg.
// It turns down a file with more than one traceRecSession, another
// fileFormatVersion, a time without its UTC offset, a msg with
// vendorSpecific true or a rawMsg of another protocol than SIP 2.0, the
// optional ue, pOPLMN, proxy, ie, ieGroup or meas elements, or the
// optional vendorName, elementDn, dnPrefix or NumOfTargets attributes.
// Encode writes the file in this one form, and so all of a file that
// Decode accepts is in the File that it returns.
func Decode(b []byte) (File, error) {
	root, err := parseDocument(b)
	if err != nil {
		return File{}, fmt.Errorf("tracefile: %w", err)
	}
	f, err := decodeFile(root)
	if err != nil {
		return File{}, fmt.Errorf("tracefile: %w", err)
	}
	return f, nil
}

// node is an element as Decode reads it.
type node struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Children []node     `xml:",any"`
	Text     string     `xml:",chardata"`
	// path locates the element in the file, for the errors.
	path string
}

func (n *node) errorf(format string, a ...any) error {
	return fmt.Errorf("%s: %s", n.path, fmt.Sprintf(format, a...))
}

// octetsPerElement bounds the elements of a file that Decode builds
// before it checks them: at most one for each 32 octets of the file. A
// file that Decode takes has fewer. Its shortest msg, four elements with
// a SIP message of one character of method and one of URI, takes 163
// octets, and the rest of the file, nine elements, at least 420. The
// decoder stops at the element past the bound, so that a file of many
// small elements costs memory in proportion to its size, and not to the
// number of its elements.
const octetsPerElement = 32

// errTooManyElements is the element past the bound.
var errTooManyElements = errors.New("too many elements")

// elementBound hands on the tokens of d, and fails at the start of the
// element after the left that it may hand on.
type elementBound struct {
	d    *xml.Decoder
	left int
}

func (e *elementBound) Token() (xml.Token, error) {
	// RawToken leaves the names as they are written: the decoder that
	// reads from elementBound translates them, and checks that the
	// elements nest.
	t, err := e.d.RawToken()
	if _, ok := t.(xml.StartElement); ok {
		if e.left == 0 {
			return nil, errTooManyElements
		}
		e.left--
	}
	return t, err
}

// parseDocument reads b into a tree of elements. It checks that b is
// one root element with nothing but whitespace, comments and processing
// instructions around it: xml.Unmarshal reads the first element and
// skips what comes before and after it.
func parseDocument(b []byte) (*node, error) {
	limit := len(b) / octetsPerElement
	d := xml.NewTokenDecoder(&elementBound{d: xml.NewDecoder(bytes.NewReader(b)), left: limit})
	tooMany := func() error {
		return fmt.Errorf("more than %d elements in %d octets, one for each %d octets, more than a trace file holds", limit, len(b), octetsPerElement)
	}
	var root *node
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if errors.Is(err, errTooManyElements) {
			return nil, tooMany()
		}
		if err != nil {
			return nil, fmt.Errorf("not well-formed XML: %w", err)
		}
		switch t := token.(type) {
		case xml.StartElement:
			if root != nil {
				return nil, fmt.Errorf("a second root element %s", t.Name.Local)
			}
			root = new(node)
			err := d.DecodeElement(root, &t)
			if errors.Is(err, errTooManyElements) {
				return nil, tooMany()
			}
			if err != nil {
				return nil, fmt.Errorf("not well-formed XML: %w", err)
			}
			root.path = t.Name.Local
		case xml.CharData:
			if !isSpace(string(t)) {
				return nil, errors.New("text outside the root element")
			}
		}
	}
	if root == nil {
		return nil, errors.New("no root element")
	}
	return root, nil
}

// use says when an attribute or a child element has to be there.
type use int

const (
	// required: the schema requires it.
	required use = iota
	// written: the schema makes it optional, and Encode always writes it.
	written
	// optional: Encode writes it when it has a value.
	optional
)

func (u use) missing(what, name string) string {
	if u == required {
		return fmt.Sprintf("%s %s is missing, which the schema requires", what, name)
	}
	return fmt.Sprintf("%s %s is missing, which this implementation always writes", what, name)
}

type attribute struct {
	name string
	use  use
}

// attributes returns the attributes of n by name. It turns down an
// attribute given twice, one that the list does not name, and a missing
// one that has to be there. The attributes of the schema are in no
// namespace. A namespace declaration is not an attribute here.
func (n *node) attributes(list ...attribute) (map[string]string, error) {
	values := make(map[string]string)
	for _, a := range n.Attrs {
		if a.Name.Space == "xmlns" || a.Name.Space == "" && a.Name.Local == "xmlns" {
			continue
		}
		listed := slices.ContainsFunc(list, func(l attribute) bool { return l.name == a.Name.Local })
		if a.Name.Space != "" || !listed {
			return nil, n.errorf("attribute %s is not one this implementation writes", describe(a.Name, ""))
		}
		if _, twice := values[a.Name.Local]; twice {
			return nil, n.errorf("attribute %s is given twice", a.Name.Local)
		}
		values[a.Name.Local] = a.Value
	}
	for _, l := range list {
		if _, ok := values[l.name]; !ok && l.use != optional {
			return nil, n.errorf("%s", l.use.missing("attribute", l.name))
		}
	}
	return values, nil
}

// describe names an element or attribute for an error, with its
// namespace when that is not space.
func describe(name xml.Name, space string) string {
	switch name.Space {
	case space:
		return name.Local
	case "":
		return name.Local + " of no namespace"
	}
	return name.Local + " of the namespace " + name.Space
}

// children are the child elements of an element, taken in order.
type children struct {
	parent *node
	rest   []node
}

// children returns the child elements of n, whose content the schema
// makes elements only. Text between them may only be whitespace.
func (n *node) children() (*children, error) {
	if !isSpace(n.Text) {
		return nil, n.errorf("holds text, where the schema allows only elements")
	}
	return &children{parent: n, rest: n.Children}, nil
}

// next takes the next child, which has to be the element name.
func (c *children) next(name string, u use) (*node, error) {
	if len(c.rest) == 0 {
		return nil, c.parent.errorf("%s", u.missing("element", name))
	}
	n := &c.rest[0]
	if n.XMLName != (xml.Name{Space: namespace, Local: name}) {
		return nil, c.parent.errorf("expected element %s, found %s", name, describe(n.XMLName, namespace))
	}
	c.rest = c.rest[1:]
	n.path = c.parent.path + "/" + name
	return n, nil
}

// all takes the children from here on that are the element name.
func (c *children) all(name string) []*node {
	var taken []*node
	for len(c.rest) > 0 && c.rest[0].XMLName == (xml.Name{Space: namespace, Local: name}) {
		n := &c.rest[0]
		n.path = fmt.Sprintf("%s/%s[%d]", c.parent.path, name, len(taken)+1)
		taken = append(taken, n)
		c.rest = c.rest[1:]
	}
	return taken
}

// end turns down a child that is left: one out of the order of the
// schema, or one that this implementation does not write.
func (c *children) end() error {
	if len(c.rest) > 0 {
		return c.parent.errorf("element %s is out of order, or not one this implementation writes", describe(c.rest[0].XMLName, namespace))
	}
	return nil
}

// text returns the content of n, whose content the schema makes text.
func (n *node) text() (string, error) {
	if len(n.Children) > 0 {
		return "", n.errorf("holds element %s, where the schema allows only text", describe(n.Children[0].XMLName, namespace))
	}
	return n.Text, nil
}

// simple returns the content of n, whose type the schema makes a
// simple type, which has no attributes.
func (n *node) simple() (string, error) {
	if _, err := n.attributes(); err != nil {
		return "", err
	}
	return n.text()
}

// empty checks n, whose content the schema makes empty: not even
// whitespace.
func (n *node) empty() error {
	if len(n.Children) > 0 || n.Text != "" {
		return n.errorf("has content, where the schema allows none")
	}
	return nil
}

// xmlSpace is the whitespace of XML 1.0.
const xmlSpace = " \t\r\n"

func isSpace(s string) bool { return strings.Trim(s, xmlSpace) == "" }

// collapse trims the whitespace around a value of a type that collapses
// whitespace in XML Schema, such as hexBinary, dateTime, float, boolean,
// positiveInteger and NCName. A string keeps its whitespace. The
// examples of Annex D write traceRecSessionRef=" A1".
func collapse(s string) string { return strings.Trim(s, xmlSpace) }

func decodeFile(root *node) (File, error) {
	if root.XMLName != (xml.Name{Space: namespace, Local: "traceCollecFile"}) {
		return File{}, fmt.Errorf("the root element is %s, not traceCollecFile of the namespace %s", describe(root.XMLName, namespace), namespace)
	}
	if _, err := root.attributes(); err != nil {
		return File{}, err
	}
	c, err := root.children()
	if err != nil {
		return File{}, err
	}
	header, err := c.next("fileHeader", required)
	if err != nil {
		return File{}, err
	}
	// The schema allows any number of traceRecSession elements. A file
	// of type A holds one (B.1).
	session, err := c.next("traceRecSession", written)
	if err != nil {
		return File{}, err
	}
	if err := c.end(); err != nil {
		return File{}, err
	}
	var f File
	if f.SenderType, f.BeginTime, err = decodeFileHeader(header); err != nil {
		return File{}, err
	}
	if f.Session, err = decodeTraceRecSession(session, f.BeginTime); err != nil {
		return File{}, err
	}
	return f, nil
}

func decodeFileHeader(n *node) (senderType string, begin time.Time, err error) {
	a, err := n.attributes(attribute{"fileFormatVersion", required})
	if err != nil {
		return "", time.Time{}, err
	}
	if v := a["fileFormatVersion"]; v != fileFormatVersion {
		return "", time.Time{}, n.errorf("fileFormatVersion is %q; this implementation reads %q", v, fileFormatVersion)
	}
	c, err := n.children()
	if err != nil {
		return "", time.Time{}, err
	}
	sender, err := c.next("fileSender", required)
	if err != nil {
		return "", time.Time{}, err
	}
	collec, err := c.next("traceCollec", required)
	if err != nil {
		return "", time.Time{}, err
	}
	if err := c.end(); err != nil {
		return "", time.Time{}, err
	}
	s, err := sender.attributes(attribute{"elementType", written})
	if err != nil {
		return "", time.Time{}, err
	}
	if err := sender.empty(); err != nil {
		return "", time.Time{}, err
	}
	t, err := collec.attributes(attribute{"beginTime", required})
	if err != nil {
		return "", time.Time{}, err
	}
	if err := collec.empty(); err != nil {
		return "", time.Time{}, err
	}
	begin, err = parseDateTime(collec, "beginTime", t["beginTime"])
	if err != nil {
		return "", time.Time{}, err
	}
	return s["elementType"], begin, nil
}

// dateTimeForm is the part of the forms of an XML Schema dateTime that
// Encode writes: a year of four digits, and a UTC offset, which A.1
// gives beginTime, of hours 00 to 23 and minutes 00 to 59, as B.1 gives
// it. time.Parse takes an offset of 24 hours, and one of 60 minutes,
// which it reads as an hour.
var dateTimeForm = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)$`)

func parseDateTime(n *node, name, v string) (time.Time, error) {
	v = collapse(v)
	if !dateTimeForm.MatchString(v) {
		return time.Time{}, n.errorf("%s %q is not a date and time with its UTC offset of hours 00 to 23 and minutes 00 to 59", name, v)
	}
	// time.Parse names the time by the zone of the host when that zone
	// has the offset of the file. In UTC, no zone has it, so the time
	// keeps only its offset and reads the same on every host.
	t, err := time.ParseInLocation(time.RFC3339Nano, v, time.UTC)
	if err != nil {
		return time.Time{}, n.errorf("%s %q: %v", name, v, err)
	}
	if err := checkDateTime(name, t); err != nil {
		return time.Time{}, n.errorf("%v", err)
	}
	return t, nil
}

func decodeTraceRecSession(n *node, begin time.Time) (TraceRecordingSession, error) {
	var s TraceRecordingSession
	a, err := n.attributes(attribute{"traceRecSessionRef", required}, attribute{"stime", written})
	if err != nil {
		return s, err
	}
	// The schema makes the reference hexBinary of at most 2 octets, and
	// Encode writes both octets. A.1 asks for capitals.
	ref := collapse(a["traceRecSessionRef"])
	if len(ref) != 4 || !isUpperHex(ref) {
		return s, n.errorf("traceRecSessionRef %q is not 4 upper-case hex digits, the 2 octets of the reference", ref)
	}
	v, _ := strconv.ParseUint(ref, 16, 16)
	s.Reference = uint16(v)
	if s.Start, err = parseDateTime(n, "stime", a["stime"]); err != nil {
		return s, err
	}
	c, err := n.children()
	if err != nil {
		return s, err
	}
	msgs := c.all("msg")
	traceRef, err := c.next("traceSessionRef", required)
	if err != nil {
		return s, err
	}
	if err := c.end(); err != nil {
		return s, err
	}
	if s.TraceReference, err = decodeTraceSessionRef(traceRef); err != nil {
		return s, err
	}
	for _, m := range msgs {
		message, err := decodeMsg(m, begin)
		if err != nil {
			return s, err
		}
		s.Messages = append(s.Messages, message)
	}
	return s, nil
}

func decodeTraceSessionRef(n *node) (TraceReference, error) {
	if _, err := n.attributes(); err != nil {
		return TraceReference{}, err
	}
	c, err := n.children()
	if err != nil {
		return TraceReference{}, err
	}
	var values [3]string
	for i, name := range []string{"MCC", "MNC", "TRACE_ID"} {
		child, err := c.next(name, required)
		if err != nil {
			return TraceReference{}, err
		}
		if values[i], err = child.simple(); err != nil {
			return TraceReference{}, err
		}
	}
	if err := c.end(); err != nil {
		return TraceReference{}, err
	}
	// The MCC is a string, which keeps its whitespace.
	r := TraceReference{MCC: values[0], MNC: collapse(values[1])}
	if len(r.MCC) != 3 || !isDigits(r.MCC) {
		return TraceReference{}, n.errorf("MCC %q is not three digits, which the schema requires", r.MCC)
	}
	// The schema makes the MNC a positive integer below 1000, and reads
	// 01 and 001 as the same number. Encode writes the digits of the
	// MNC, which tell a two-digit MNC from a three-digit one.
	if len(r.MNC) != 2 && len(r.MNC) != 3 || !isDigits(r.MNC) {
		return TraceReference{}, n.errorf("MNC %q is not two or three digits", r.MNC)
	}
	if m, _ := strconv.Atoi(r.MNC); m == 0 {
		return TraceReference{}, n.errorf("MNC %q is not a positive integer, which the schema requires", r.MNC)
	}
	// The schema makes the Trace ID hexBinary of 3 octets, and A.1 asks
	// for capitals.
	id := collapse(values[2])
	if len(id) != 6 || !isUpperHex(id) {
		return TraceReference{}, n.errorf("TRACE_ID %q is not 6 upper-case hex digits, the 3 octets of the Trace ID", id)
	}
	if _, err := hex.Decode(r.TraceID[:], []byte(id)); err != nil {
		return TraceReference{}, n.errorf("TRACE_ID %q: %v", id, err)
	}
	return r, nil
}

func decodeMsg(n *node, begin time.Time) (Message, error) {
	a, err := n.attributes(
		attribute{"function", required},
		attribute{"name", required},
		attribute{"changeTime", required},
		attribute{"vendorSpecific", required},
	)
	if err != nil {
		return Message{}, err
	}
	switch v := collapse(a["vendorSpecific"]); v {
	case "false", "0":
	case "true", "1":
		return Message{}, n.errorf("vendorSpecific is %s; this implementation records no vendor-specific message", v)
	default:
		return Message{}, n.errorf("vendorSpecific %q is not a boolean", v)
	}
	since, err := parseChangeTime(n, a["changeTime"])
	if err != nil {
		return Message{}, err
	}
	c, err := n.children()
	if err != nil {
		return Message{}, err
	}
	initiator, err := c.next("initiator", written)
	if err != nil {
		return Message{}, err
	}
	target, err := c.next("target", written)
	if err != nil {
		return Message{}, err
	}
	raw, err := c.next("rawMsg", written)
	if err != nil {
		return Message{}, err
	}
	if err := c.end(); err != nil {
		return Message{}, err
	}
	m := Message{Interface: a["function"], Time: begin.Add(since)}
	if err := checkMessageTime(m.Time); err != nil {
		return Message{}, n.errorf("%v", err)
	}
	if m.Initiator, err = decodeEndpoint(initiator); err != nil {
		return Message{}, err
	}
	if m.Target, err = decodeEndpoint(target); err != nil {
		return Message{}, err
	}
	if m.Raw, err = decodeRawMsg(raw); err != nil {
		return Message{}, err
	}
	name, err := m.Name()
	if err != nil {
		return Message{}, raw.errorf("%v", err)
	}
	if a["name"] != name {
		return Message{}, n.errorf("name is %q, but the start line of rawMsg gives %q", a["name"], name)
	}
	return m, nil
}

// floatForm is the form of an XML Schema float, but for INF, -INF and
// NaN, which are no time difference.
var floatForm = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`)

// maxSeconds keeps a changeTime within a time.Duration, some 292 years.
const maxSeconds = float64(math.MaxInt64 / int64(time.Second))

// maxChangeTime is the longest changeTime that Decode reads.
const maxChangeTime = time.Duration(maxSeconds) * time.Second

// parseChangeTime reads the seconds after beginTime, to the millisecond
// as A.1 gives them.
func parseChangeTime(n *node, v string) (time.Duration, error) {
	v = collapse(v)
	if !floatForm.MatchString(v) {
		return 0, n.errorf("changeTime %q is not a number of seconds", v)
	}
	seconds, err := strconv.ParseFloat(v, 64)
	if err != nil || seconds > maxSeconds {
		return 0, n.errorf("changeTime %q is too large", v)
	}
	if seconds < 0 {
		return 0, n.errorf("changeTime %q is before beginTime", v)
	}
	return time.Duration(math.Round(seconds*1000)) * time.Millisecond, nil
}

func decodeEndpoint(n *node) (Endpoint, error) {
	a, err := n.attributes(attribute{"type", optional})
	if err != nil {
		return Endpoint{}, err
	}
	address, err := n.text()
	if err != nil {
		return Endpoint{}, err
	}
	e := Endpoint{Address: address}
	if t, ok := a["type"]; ok {
		e.Type = collapse(t)
		if !isNCName(e.Type) {
			return Endpoint{}, n.errorf("type %q is not an NCName, which the schema requires", t)
		}
	}
	return e, nil
}

func decodeRawMsg(n *node) ([]byte, error) {
	a, err := n.attributes(attribute{"protocol", required}, attribute{"version", required})
	if err != nil {
		return nil, err
	}
	if a["protocol"] != protocol || a["version"] != version {
		return nil, n.errorf("protocol %q version %q is not SIP 2.0, which this implementation records", a["protocol"], a["version"])
	}
	text, err := n.text()
	if err != nil {
		return nil, err
	}
	raw, err := hex.DecodeString(collapse(text))
	var invalid hex.InvalidByteError
	switch {
	case errors.Is(err, hex.ErrLength):
		return nil, n.errorf("has an odd number of hex digits, where hexBinary takes two to an octet")
	case errors.As(err, &invalid):
		return nil, n.errorf("holds %q, which is not a hex digit", rune(invalid))
	case err != nil:
		return nil, n.errorf("%v", err)
	}
	return raw, nil
}
