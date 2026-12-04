package recorder

import (
	"bytes"
	"strings"
)

// ZeroKeys returns raw, a SIP message as it crossed the wire, with the
// value of each ck and ik auth-param of its WWW-Authenticate header
// fields written as as many "0" as it has octets. Every other octet
// stays as it was, so the length of the message, and with it its
// Content-Length, stays right. raw itself never changes: the capture is
// shared with the other observers of the transport, such as the copy to
// a HEP collector. A message with no such parameter comes back as it
// is.
//
// The S-CSCF sends CK and IK to the P-CSCF as these auth-params of the
// 401 of an IMS AKA registration (TS 24.229 7.2A.1.2). TS 32.423 4.1 asks
// for 0 in place of the keys that a trace record would carry, since the
// TCE may lie outside the security domain of the operator. It names the
// keys of EPS and 5GS; the same reason holds for CK and IK.
func ZeroKeys(raw []byte) []byte {
	head := raw
	if end := bytes.Index(raw, []byte("\r\n\r\n")); end >= 0 {
		head = raw[:end+2]
	}
	var out []byte
	for start := 0; start < len(head); {
		lineEnd := bytes.Index(head[start:], []byte("\r\n"))
		if lineEnd < 0 {
			lineEnd = len(head) - start
		}
		field := start + lineEnd
		// The field goes on over every line that starts with white
		// space (RFC 3261 7.3.1).
		for field+2 < len(head) && (head[field+2] == ' ' || head[field+2] == '\t') {
			next := bytes.Index(head[field+2:], []byte("\r\n"))
			if next < 0 {
				field = len(head)
				break
			}
			field += 2 + next
		}
		line := head[start:field]
		if colon := bytes.IndexByte(line, ':'); colon > 0 && strings.EqualFold(strings.TrimSpace(string(line[:colon])), "WWW-Authenticate") {
			value := start + colon + 1
			for _, span := range keySpans(head[value:field]) {
				if out == nil {
					out = bytes.Clone(raw)
				}
				for i := span[0]; i < span[1]; i++ {
					out[value+i] = '0'
				}
			}
		}
		start = field + 2
	}
	if out == nil {
		return raw
	}
	return out
}

// keySpans finds, in the value of a WWW-Authenticate header field, the
// octets of the value of each ck and ik auth-param: inside the quotes of
// a quoted string, or the whole of a token (RFC 3261 25.1).
func keySpans(v []byte) [][2]int {
	var spans [][2]int
	for i := 0; i < len(v); {
		switch c := v[i]; {
		case c == '"':
			i = afterQuoted(v, i)
		case isToken(c):
			j := i
			for j < len(v) && isToken(v[j]) {
				j++
			}
			param := strings.ToLower(string(v[i:j]))
			k := skipSpace(v, j)
			if (param == "ck" || param == "ik") && k < len(v) && v[k] == '=' {
				k = skipSpace(v, k+1)
				switch {
				case k < len(v) && v[k] == '"':
					end := afterQuoted(v, k) - 1
					if end > k {
						spans = append(spans, [2]int{k + 1, end})
					}
				default:
					end := k
					for end < len(v) && isToken(v[end]) {
						end++
					}
					spans = append(spans, [2]int{k, end})
				}
			}
			i = j
		default:
			i++
		}
	}
	return spans
}

// afterQuoted is the index after the quoted string that starts at
// v[i], or len(v) when it does not end.
func afterQuoted(v []byte, i int) int {
	for i++; i < len(v); i++ {
		switch v[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(v)
}

func skipSpace(v []byte, i int) int {
	for i < len(v) && strings.IndexByte(" \t\r\n", v[i]) >= 0 {
		i++
	}
	return i
}

// isToken reports whether c is a character of a token (RFC 3261 25.1).
func isToken(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-.!%*_+`'~", c) >= 0
}
