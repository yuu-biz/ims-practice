package sip

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// URI is a SIP or SIPS URI (RFC 3261 19.1.1):
//
//	sip:user@host:port;uri-parameters?headers
//
// Other schemes, such as the tel URI of RFC 3966, are kept as strings
// in NameAddr.URI and Message.RequestURI, and ParseURI rejects them.
type URI struct {
	Scheme string // "sip" or "sips", lower case
	// User is the userinfo before "@", escapes kept. It may hold ";"
	// (RFC 3261 19.1.3), and a password stays part of it, as RFC 3261
	// 19.1.1 allows.
	User    string
	Host    string // an IPv6 address appears without its brackets
	Port    int    // 0 when the URI names no port
	Params  Params
	Headers string // the part after "?", as written
}

// ErrNotSIPURI reports a URI whose scheme is neither sip nor sips. Text
// that has no scheme is no URI of any kind, and ParseURI reports it with
// another error.
var ErrNotSIPURI = errors.New("sip: not a sip or sips URI")

func ParseURI(s string) (URI, error) {
	scheme, rest, ok := strings.Cut(s, ":")
	// A URI of any scheme is scheme ":" and at least one character
	// (absoluteURI in RFC 3261 25.1), and a SIP URI is one too.
	if !ok || !isScheme(scheme) || rest == "" {
		return URI{}, fmt.Errorf("sip: %q is no URI", s)
	}
	scheme = strings.ToLower(scheme)
	if scheme != "sip" && scheme != "sips" {
		return URI{}, fmt.Errorf("%w: %q", ErrNotSIPURI, s)
	}
	u := URI{Scheme: scheme}
	// "@" may not appear unescaped in the userinfo, the parameters or
	// the headers, so the last one ends the userinfo. The userinfo is cut
	// off first because a user may hold "?" (user-unreserved in RFC 3261
	// 25.1); only a "?" after the host starts the headers.
	if at := strings.LastIndexByte(rest, '@'); at >= 0 {
		u.User = rest[:at]
		rest = rest[at+1:]
	}
	rest, u.Headers, _ = strings.Cut(rest, "?")
	hostport, params, _ := strings.Cut(rest, ";")
	u.Params = parseParams(params)
	var err error
	if u.Host, u.Port, err = splitHostPort(hostport); err != nil {
		return URI{}, fmt.Errorf("sip: URI %q: %w", s, err)
	}
	return u, nil
}

// MalformedSIPURI reports a URI of the sip or sips scheme that ParseURI
// refuses: one with no host, with a host that holds a character no host
// has (notInAnyHost), with a host in brackets that is no IPv6 address or
// that carries a zone, with a bracket left open, with anything but a
// port after the closing bracket, with a colon after the host that no
// port follows, or with a port that does not read as a number from 1 to
// 65535. A host in brackets that is no IPv6 address is neither a SIP-URI
// nor an absoluteURI (RFC 3261 25.1). The grammar
// takes any digits as a port, but no request can be sent to port 0 or to
// one above 65535. It checks no more than ParseURI does, so a URI that it
// does not report may still break the grammar. A URI of another scheme is
// not one, and nor is text with no scheme.
func MalformedSIPURI(s string) bool {
	scheme, _, ok := strings.Cut(s, ":")
	if scheme = strings.ToLower(scheme); !ok || (scheme != "sip" && scheme != "sips") {
		return false
	}
	_, err := ParseURI(s)
	return err != nil
}

// MalformedRequestURI reports a Request-URI that does not read: a sip or
// sips URI that MalformedSIPURI reports, or text with no scheme. A
// Request-URI is a SIP-URI, a SIPS-URI or an absoluteURI (RFC 3261 25.1),
// and all three start with a scheme, so such text is no Request-URI at
// all. A URI of another scheme reads.
func MalformedRequestURI(s string) bool {
	_, err := ParseURI(s)
	return err != nil && !errors.Is(err, ErrNotSIPURI)
}

// isScheme reports whether s is scheme = ALPHA *( ALPHA / DIGIT / "+" /
// "-" / "." ) (RFC 3261 25.1).
func isScheme(s string) bool {
	for i, c := range s {
		alpha := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if !alpha && (i == 0 || !(c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.')) {
			return false
		}
	}
	return s != ""
}

func (u URI) String() string {
	var b strings.Builder
	b.WriteString(u.Scheme)
	b.WriteString(":")
	if u.User != "" {
		b.WriteString(u.User)
		b.WriteString("@")
	}
	b.WriteString(joinHostPort(u.Host, u.Port))
	b.WriteString(u.Params.String())
	if u.Headers != "" {
		b.WriteString("?")
		b.WriteString(u.Headers)
	}
	return b.String()
}

// splitHostPort reads hostport = host [ ":" port ] (RFC 3261 25.1),
// where an IPv6 host is written in brackets.
func splitHostPort(hostport string) (host string, port int, err error) {
	if hostport == "" {
		return "", 0, errors.New("empty host")
	}
	portText, hasPort := "", false
	if strings.HasPrefix(hostport, "[") {
		end := strings.IndexByte(hostport, ']')
		if end < 0 {
			return "", 0, errors.New("unterminated IPv6 reference")
		}
		host = hostport[1:end]
		// IPv6reference = "[" IPv6address "]" (RFC 3261 25.1), and
		// IPv6address is the rule of RFC 3986 (RFC 5954 4.1), which has
		// no zone. Only an IPv6 address goes in brackets, so an IPv4
		// address or a name there is no host at all. Netip reads the RFC
		// 3986 rule, with a zone besides.
		if addr, err := netip.ParseAddr(host); err != nil || !addr.Is6() || addr.Zone() != "" {
			return "", 0, fmt.Errorf("[%s] is not an IPv6 reference", host)
		}
		after := hostport[end+1:]
		if after != "" {
			if portText, hasPort = strings.CutPrefix(after, ":"); !hasPort {
				return "", 0, fmt.Errorf("unexpected %q after IPv6 reference", after)
			}
		}
	} else {
		host, portText, hasPort = strings.Cut(hostport, ":")
		if strings.ContainsFunc(host, notInAnyHost) {
			return "", 0, fmt.Errorf("%q is not a host", host)
		}
	}
	if host == "" {
		return "", 0, errors.New("empty host")
	}
	if !hasPort {
		return host, 0, nil
	}
	// port = 1*DIGIT (RFC 3261 25.1): a colon with no digit after it, or
	// with a sign, which Atoi would take, is no port.
	port, err = strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 || strings.Trim(portText, "0123456789") != "" {
		return "", 0, fmt.Errorf("malformed port %q", portText)
	}
	return host, port, nil
}

// notInAnyHost reports a character that neither hostname nor
// IPv4address has (RFC 3261 25.1) and that the text around a host reads
// as a meaning of its own: whitespace and control characters end a start
// line or a header field value, "<" and ">" bound a name-addr, a quote
// starts a quoted string, "@" ends the userinfo, and "," separates the
// values of a header field such as Via or Contact (RFC 3261 7.3.1), so a
// host with one would be read back as two values. A name outside the
// grammar in other ways, such as one with an underscore, still reads as
// one host and is left to DNS.
func notInAnyHost(r rune) bool {
	return r <= ' ' || r == 0x7f || strings.ContainsRune(`<>"@,`, r)
}

// joinHostPort writes host and, when it is not 0, port. An IPv6 address
// gets its brackets back.
func joinHostPort(host string, port int) string {
	if port == 0 {
		if strings.Contains(host, ":") {
			return "[" + host + "]"
		}
		return host
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}
