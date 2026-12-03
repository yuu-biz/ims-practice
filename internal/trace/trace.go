// Package trace is the Trace Session of the subscriber and equipment
// trace (TS 32.421, TS 32.422) as an S-CSCF or a P-CSCF holds it.
//
// In a management based activation the element manager sends an S-CSCF
// or a P-CSCF the trace control and configuration parameters of a Trace
// Session, and the network element starts the Trace Session and saves
// them (TS 32.422 4.1.1.5). When the element manager deactivates the
// Trace Session, the network element deactivates it (4.1.3.4). Here the
// element manager reaches each node through its maintenance API
// (internal/maintenance), and the network element is every instance of
// the role that shares one store: what one instance saves, all of them
// read. A Trace Session names one subscriber, its target, and gives
// each Trace Recording Session of that subscriber's signalling a Trace
// Recording Session Reference of its own (NewTraceRecordingSession).
//
// Sessions keeps the Trace Sessions of one role in its store. The items
// and their keys, after the prefix of the store and the name of the
// role, as the other items of the role have them
// (internal/kvstore/<role>store):
//
//	trace-session:<Trace Reference>   the Trace Session; once it is deactivated, a marker with a time to live
//	trace-target:<public identity>    index: the Trace Reference of the Trace Session of that subscriber
//	trace-sessions                    sorted index: the Trace References of the active Trace Sessions
//
// The target is an index of the Trace Sessions by their subscriber, so
// Sessions writes it before the Trace Session and removes it after,
// and takes a target whose Trace Session is not there, has been
// deactivated, or names another subscriber for a miss. No operation
// walks the store or holds a lock over the role: each one reads and
// writes the keys of one Trace Session and one subscriber, and the list
// is read a page at a time.
package trace

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"unicode"

	"github.com/yuu-biz/ims-practice/internal/ims"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The names of the parameters in JSON are those of the attributes of TS
// 28.622 in lower case with "_", as the other attributes of the
// maintenance API have them. Each type below says whose spelling its
// values take.

// TargetType is the traceTargetType of TS 28.622 4.3.76. A management
// based activation to an S-CSCF or a P-CSCF traces a public user
// identity, PUBLIC_ID (4.4.1), and this package takes no other.
type TargetType string

const PublicID TargetType = "PUBLIC_ID"

// Target is whom a Trace Session traces: the traceTarget of TS 28.622
// 4.3.30, with the attributes of 4.3.76. The value list holds one public
// user identity, in the form ims.CanonicalURI gives once the role has
// taken the Trace Session.
type Target struct {
	TraceTargetType      TargetType `json:"trace_target_type"`
	TraceTargetValueList []string   `json:"trace_target_value_list"`
}

// Depth is the Trace Depth of TS 32.422 5.3, with the names of that
// clause. Both values that this package takes record whole signalling
// messages in their encoded form; the second leaves out the extensions
// of the vendor, which no node here has, so the two record the same.
type Depth string

const (
	Maximum                               Depth = "Maximum"
	MaximumWithoutVendorSpecificExtension Depth = "MaximumWithoutVendorSpecificExtension"
)

// Interface is an interface of TS 32.422 5.5, with the name of that
// clause, whose messages a Trace Recording Session records.
type Interface string

const (
	Gm Interface = "Gm"
	Mw Interface = "Mw"
	Mg Interface = "Mg"
	Mr Interface = "Mr"
	Mi Interface = "Mi"
)

// TriggeringEvent is a Triggering Event of TS 32.422 5.1. An IMS network
// element has one, a SIP session or a standalone transaction, which
// TS 28.623 spells SIPSESSION_STANDALONETRANSACTION.
type TriggeringEvent string

const SIPSessionOrStandaloneTransaction TriggeringEvent = "SIPSESSION_STANDALONETRANSACTION"

// JobType is the Job Type of TS 32.422 5.9a. A Trace Session here traces
// signalling only, TRACE_ONLY.
type JobType string

const TraceOnly JobType = "TRACE_ONLY"

// ReportingFormat is the traceReportingFormat of TS 28.622 4.3.30, in
// the spelling of TS 28.623. The recordings go to the Trace Collection
// Entity in files, FILE_BASED.
type ReportingFormat string

const FileBased ReportingFormat = "FILE_BASED"

// Parameters are the trace control and configuration parameters of a
// Trace Session that the element manager sends in a management based
// activation (TS 32.422 4.1.1.5). ListOfInterfaces may be left out (it
// is optional in TS 32.422 5.5 and in TS 28.622 4.3.57), and the Trace
// Session then records every interface of its network element; the rest
// is required. A deactivated Trace Session keeps its TraceTarget only.
type Parameters struct {
	TraceTarget      Target            `json:"trace_target,omitzero"`
	TraceDepth       Depth             `json:"trace_depth,omitzero"`
	ListOfInterfaces []Interface       `json:"list_of_interfaces,omitzero"`
	TriggeringEvents []TriggeringEvent `json:"triggering_events,omitzero"`
	// TraceCollectionEntityIPAddress is where the recordings go, in
	// files: an IPv4 or an IPv6 address (TS 32.422 5.9).
	TraceCollectionEntityIPAddress netip.Addr      `json:"trace_collection_entity_ip_address,omitzero"`
	JobType                        JobType         `json:"job_type,omitzero"`
	TraceReportingFormat           ReportingFormat `json:"trace_reporting_format,omitzero"`
}

// target is the public user identity that the parameters trace, once
// NEType.check has taken them.
func (p Parameters) target() string { return p.TraceTarget.TraceTargetValueList[0] }

// equal reports whether p and q are the same parameters, as two
// activations of one Trace Reference must be.
func (p Parameters) equal(q Parameters) bool {
	return p.TraceTarget.TraceTargetType == q.TraceTarget.TraceTargetType &&
		slices.Equal(p.TraceTarget.TraceTargetValueList, q.TraceTarget.TraceTargetValueList) &&
		p.TraceDepth == q.TraceDepth &&
		slices.Equal(p.ListOfInterfaces, q.ListOfInterfaces) &&
		slices.Equal(p.TriggeringEvents, q.TriggeringEvents) &&
		p.TraceCollectionEntityIPAddress == q.TraceCollectionEntityIPAddress &&
		p.JobType == q.JobType &&
		p.TraceReportingFormat == q.TraceReportingFormat
}

// State says whether a Trace Session is active. A deactivated one stays
// for a while as the marker that turns down a late activation
// (deactivatedLifetime).
type State string

const (
	Active      State = "ACTIVE"
	Deactivated State = "DEACTIVATED"
)

// Session is a Trace Session as the maintenance API shows it: its Trace
// Reference (TS 32.422 5.6), whether it is active, and its parameters.
type Session struct {
	TraceReference tracefile.TraceReference `json:"trace_reference"`
	State          State                    `json:"state"`
	Parameters
}

// NEType is a type of network element that takes a Trace Session, with
// the interfaces it records (TS 32.422 5.5).
type NEType struct {
	// Name names the network element in the reason for a refusal, such
	// as "S-CSCF".
	Name string
	// Role is the name of the role in the configuration file, which
	// comes after the prefix in the keys of its store.
	Role string
	// Interfaces are the interfaces of TS 32.422 5.5, the list of a Trace
	// Session that names none.
	Interfaces []Interface
	// ElementType is the managedElementType of TS 32.622 6.1.5.1, which
	// a trace file gives as its SenderType (TS 32.423 B.1): the name of
	// the IOC of the function without "Function", SCSCF of
	// SCSCFFunction and PCSCF of PCSCFFunction (TS 28.622 4.4.1).
	ElementType string
}

var (
	SCSCF = NEType{Name: "S-CSCF", Role: "scscf", Interfaces: []Interface{Mw, Mg, Mr, Mi}, ElementType: "SCSCF"}
	PCSCF = NEType{Name: "P-CSCF", Role: "pcscf", Interfaces: []Interface{Gm, Mw}, ElementType: "PCSCF"}
)

// ErrInvalidParameters is the answer to an activation whose parameters
// this network element does not take. The error names the parameter
// and why.
var ErrInvalidParameters = errors.New("invalid Trace Session parameters")

// check returns p as the network element keeps it, or why it does not
// take p: the target in the form ims.CanonicalURI gives, so that two
// spellings of one identity are one target, and the interfaces in the
// order of ne.Interfaces, every one of them when p names none.
func (ne NEType) check(p Parameters) (Parameters, error) {
	invalid := func(format string, a ...any) (Parameters, error) {
		return Parameters{}, fmt.Errorf("%w: "+format, append([]any{ErrInvalidParameters}, a...)...)
	}
	switch t := p.TraceTarget; {
	case t.TraceTargetType != PublicID:
		return invalid("trace_target_type %q is not %s, a public user identity, which is the target of a Trace Session of the %s",
			t.TraceTargetType, PublicID, ne.Name)
	case len(t.TraceTargetValueList) != 1:
		return invalid("trace_target_value_list holds %d public user identities, and a Trace Session here traces one", len(t.TraceTargetValueList))
	}
	identity, err := publicIdentity(p.TraceTarget.TraceTargetValueList[0])
	if err != nil {
		return invalid("trace_target_value_list: %v", err)
	}
	if p.TraceDepth != Maximum && p.TraceDepth != MaximumWithoutVendorSpecificExtension {
		return invalid("trace_depth %q: the %s records %s or %s, whole messages in their encoded form",
			p.TraceDepth, ne.Name, Maximum, MaximumWithoutVendorSpecificExtension)
	}
	interfaces, err := ne.interfaces(p.ListOfInterfaces)
	if err != nil {
		return invalid("list_of_interfaces: %v", err)
	}
	if !slices.Equal(p.TriggeringEvents, []TriggeringEvent{SIPSessionOrStandaloneTransaction}) {
		return invalid("triggering_events %q: an IMS network element has one triggering event, %s",
			p.TriggeringEvents, SIPSessionOrStandaloneTransaction)
	}
	tce, err := collectionEntityAddress(p.TraceCollectionEntityIPAddress)
	if err != nil {
		return invalid("trace_collection_entity_ip_address %v", err)
	}
	if p.JobType != TraceOnly {
		return invalid("job_type %q: a Trace Session here is %s", p.JobType, TraceOnly)
	}
	if p.TraceReportingFormat != FileBased {
		return invalid("trace_reporting_format %q: a Trace Session here reports in files, %s", p.TraceReportingFormat, FileBased)
	}
	p.TraceTarget.TraceTargetValueList = []string{identity}
	p.ListOfInterfaces = interfaces
	p.TraceCollectionEntityIPAddress = tce
	return p, nil
}

// collectionEntityAddress returns the address of the Trace Collection
// Entity as the network element keeps it, or why it is not one that
// every instance of the role can send the files to. An IPv4-mapped IPv6
// address is the IPv4 address, so that two activations that write one
// address apart are the same parameters.
func collectionEntityAddress(addr netip.Addr) (netip.Addr, error) {
	switch {
	case !addr.IsValid():
		return netip.Addr{}, errors.New("is required, an IPv4 or an IPv6 address")
	case addr.Zone() != "":
		return netip.Addr{}, fmt.Errorf("%s has a zone, which names a link of one host only, and every instance of the role sends the files", addr)
	}
	addr = addr.Unmap()
	switch {
	case addr.IsUnspecified():
		return netip.Addr{}, fmt.Errorf("%s is the unspecified address, which names no host", addr)
	case addr.IsMulticast():
		return netip.Addr{}, fmt.Errorf("%s is a multicast address, and FTP sends a file over TCP to one host", addr)
	}
	return addr, nil
}

// maxIdentityLength bounds a public user identity, in octets. No
// standard that this package follows bounds a SIP URI or a tel URI. The
// identity names a key of the store and comes back in every answer that
// shows the Trace Session, so a bound keeps both small. 512 octets hold
// a host as long as the longest domain name, 255 octets (RFC 1035
// 2.3.4), with a user part as long again.
const maxIdentityLength = 512

// publicIdentity returns the public user identity s in the form
// ims.CanonicalURI gives, or why a Trace Session does not trace it. The
// canonical form leaves out what s names beyond the user and the host,
// so an identity with a password, parameters or headers is refused
// rather than traced as another URI than the one sent.
func publicIdentity(s string) (string, error) {
	if len(s) > maxIdentityLength {
		return "", fmt.Errorf("a public user identity of %d octets, longer than %d", len(s), maxIdentityLength)
	}
	// RFC 3261 19.1.2: a URI holds no unescaped space or control
	// character.
	if strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", fmt.Errorf("%q holds white space or a control character, which a URI does not", s)
	}
	if _, ok := ims.TelNumber(s); ok {
		if strings.Contains(s, ";") {
			return "", fmt.Errorf("%q has parameters, and the target is the number alone", s)
		}
	} else {
		u, err := sip.ParseURI(s)
		if err != nil {
			return "", fmt.Errorf("%q is not a SIP URI or a tel URI", s)
		}
		// The user part is cut off at the last "@", as sip.ParseURI does,
		// since a user may hold ";" and "?".
		host := s[strings.LastIndexByte(s, '@')+1:]
		switch {
		case strings.Contains(host, "?"):
			return "", fmt.Errorf("%q has headers, and the target is the user and the host alone", s)
		case strings.Contains(host, ";"):
			return "", fmt.Errorf("%q has URI parameters, and the target is the user and the host alone", s)
		case u.User == "":
			return "", fmt.Errorf("%q has no user part", s)
		case strings.Contains(u.User, ":"):
			// RFC 3261 25.1: ":" is not in the user, and starts the
			// password in the userinfo. An escaped one, %3A, is part of
			// the user.
			return "", fmt.Errorf("%q has a password", s)
		case !isUser(u.User):
			return "", fmt.Errorf("%q has a user part %q that is not the user of RFC 3261 25.1", s, u.User)
		}
	}
	identity, err := ims.CanonicalURI(s)
	if err != nil {
		return "", fmt.Errorf("%q: %v", s, err)
	}
	return identity, nil
}

// isUser reports whether user is the user of RFC 3261 25.1: unreserved
// characters, escapes and user-unreserved characters, at least one. A
// telephone-subscriber in the user part is written within the same
// characters (RFC 3261 19.1.2).
func isUser(user string) bool {
	if user == "" {
		return false
	}
	for i := 0; i < len(user); i++ {
		switch c := user[i]; {
		case c == '%':
			if i+2 >= len(user) || !isHexDigit(user[i+1]) || !isHexDigit(user[i+2]) {
				return false
			}
			i += 2
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
		case strings.IndexByte("-_.!~*'()", c) >= 0: // mark
		case strings.IndexByte("&=+$,;?/", c) >= 0: // user-unreserved
		default:
			return false
		}
	}
	return true
}

func isHexDigit(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

// interfaces returns the interfaces of list in the order of
// ne.Interfaces, or all of those for an empty list. An interface that
// ne does not record, or one named twice, is an error.
func (ne NEType) interfaces(list []Interface) ([]Interface, error) {
	if len(list) == 0 {
		return slices.Clone(ne.Interfaces), nil
	}
	for i, in := range list {
		if !slices.Contains(ne.Interfaces, in) {
			return nil, fmt.Errorf("the %s records %q, not %q", ne.Name, ne.Interfaces, in)
		}
		if slices.Contains(list[:i], in) {
			return nil, fmt.Errorf("%q twice", in)
		}
	}
	var ordered []Interface
	for _, in := range ne.Interfaces {
		if slices.Contains(list, in) {
			ordered = append(ordered, in)
		}
	}
	return ordered, nil
}
