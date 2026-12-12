package tracefile

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

// register is the message of the file below.
var register = sipMessage("REGISTER sip:ims.mnc001.mcc001.3gppnetwork.org SIP/2.0", nil,
	"Via: SIP/2.0/UDP 192.0.2.10:5060;branch=z9hG4bK-reg1",
	"Max-Forwards: 70",
	"From: <"+impu+">;tag=r1",
	"To: <"+impu+">",
	"Call-ID: trace-register-1",
	"CSeq: 1 REGISTER")

// registerHex is register as rawMsg holds it.
var registerHex = fmt.Sprintf("%X", register)

// handWritten is a trace file written by hand in the form of TS 32.423
// A.2.2, as a P-CSCF writes it.
var handWritten = `<?xml version="1.0" encoding="UTF-8"?>
<traceCollecFile xmlns="http://www.3gpp.org/ftp/specs/archive/32_series/32.423#traceData">
  <fileHeader fileFormatVersion="32.423 V20.1">
    <fileSender elementType="PCSCF"/>
    <traceCollec beginTime="2026-12-03T10:15:00+09:00"/>
  </fileHeader>
  <traceRecSession traceRecSessionRef="001F" stime="2026-12-03T10:15:00+09:00">
    <msg function="Gm" name="REGISTER" changeTime="0.250" vendorSpecific="false">
      <initiator type="UE">192.0.2.10:5060</initiator>
      <target type="PCSCF">192.0.2.20:5060</target>
      <rawMsg protocol="SIP" version="2.0">` + registerHex + `</rawMsg>
    </msg>
    <traceSessionRef>
      <MCC>001</MCC>
      <MNC>01</MNC>
      <TRACE_ID>00012A</TRACE_ID>
    </traceSessionRef>
  </traceRecSession>
</traceCollecFile>
`

var handWrittenFile = File{
	SenderType: "PCSCF",
	BeginTime:  begin,
	Session: TraceRecordingSession{
		Reference: 0x1F,
		Start:     begin,
		Messages: []Message{{
			Interface: "Gm", Time: begin.Add(250 * time.Millisecond),
			Initiator: ue, Target: pcscf, Raw: register,
		}},
		TraceReference: TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0x00, 0x01, 0x2A}},
	},
}

func TestDecodeReadsAFileWrittenByHand(t *testing.T) {
	got, err := Decode([]byte(handWritten))
	if err != nil {
		t.Fatal(err)
	}
	checkSameFile(t, got, handWrittenFile)
}

// The schema allows other spellings of the same file: another prefix
// for the namespace, whitespace around the values whose types collapse
// it, the other forms of a boolean and a float, lower-case hex in
// rawMsg, and comments.
func TestDecodeReadsOtherSpellingsOfTheSameFile(t *testing.T) {
	prefixed := regexp.MustCompile(`<(/?)(\w+)`).ReplaceAllString(handWritten, "<${1}td:${2}")
	prefixed = strings.Replace(prefixed, `xmlns=`, `xmlns:td=`, 1)
	spaced := strings.NewReplacer(
		`traceRecSessionRef="001F"`, `traceRecSessionRef=" 001F "`,
		`changeTime="0.250"`, `changeTime=" 25E-2 "`,
		`vendorSpecific="false"`, `vendorSpecific="0"`,
		`type="UE"`, `type=" UE "`,
		`<MNC>01</MNC>`, `<MNC> 01 </MNC>`,
		`<TRACE_ID>00012A</TRACE_ID>`, "<TRACE_ID>\n00012A\n</TRACE_ID>",
		registerHex+"</rawMsg>", "\n"+strings.ToLower(registerHex)+"\n</rawMsg>",
		`<msg `, `<!-- the REGISTER --><msg `,
	).Replace(handWritten)
	for name, file := range map[string]string{"prefixed": prefixed, "spaced": spaced} {
		got, err := Decode([]byte(file))
		if err != nil {
			t.Errorf("%s: %v\n%s", name, err, file)
			continue
		}
		checkSameFile(t, got, handWrittenFile)
	}
}

// part is the text of handWritten from open to the close that follows it.
func part(open, close string) string {
	i := strings.Index(handWritten, open)
	j := strings.Index(handWritten[i:], close)
	return handWritten[i : i+j+len(close)]
}

func TestDecodeTurnsDownWhatBreaksAConstraint(t *testing.T) {
	const (
		sender = `<fileSender elementType="PCSCF"/>`
		collec = `<traceCollec beginTime="2026-12-03T10:15:00+09:00"/>`
		plmn   = `<pOPLMN><MCC>001</MCC><MNC>01</MNC></pOPLMN>`
		ref    = `<traceSessionRef><MCC>001</MCC><MNC>01</MNC><TRACE_ID>00012A</TRACE_ID></traceSessionRef>`
	)
	msgPart := part("<msg ", "</msg>")
	refPart := part("<traceSessionRef>", "</traceSessionRef>")
	initiator := `<initiator type="UE">192.0.2.10:5060</initiator>`
	target := `<target type="PCSCF">192.0.2.20:5060</target>`
	raw := `<rawMsg protocol="SIP" version="2.0">` + registerHex + `</rawMsg>`
	hello := fmt.Sprintf("%X", "hello\r\n\r\n")
	for _, c := range []struct {
		name, old, new string
		// mentions is what the error has to name.
		mentions string
	}{
		// The order of the child elements.
		{"traceCollec before fileSender", sender + "\n    " + collec, collec + sender, "fileSender"},
		{"pOPLMN before fileSender, as in Annex D", sender, plmn + sender, "pOPLMN"},
		{"pOPLMN after traceCollec", collec, collec + plmn, "pOPLMN"},
		{"traceSessionRef before msg", msgPart + "\n    " + refPart, refPart + msgPart, "msg"},
		{"target before initiator", initiator + "\n      " + target, target + initiator, "initiator"},
		{"a second traceRecSession", "</traceRecSession>", "</traceRecSession><traceRecSession traceRecSessionRef=\"0020\">" + ref + "</traceRecSession>", "traceRecSession"},
		{"ue", "<msg ", `<ue idType="IMSI" idValue="001010000000001"/><msg `, "found ue"},
		{"proxy", target, target + `<proxy>192.0.2.40:5060</proxy>`, "proxy"},
		{"ie after rawMsg", raw, raw + `<ie name="Call-ID">trace-register-1</ie>`, "element ie"},
		{"meas", "<traceSessionRef>", `<meas name="x" vendorSpecific="false"/><traceSessionRef>`, "meas"},
		{"no traceSessionRef", refPart, "", "traceSessionRef"},
		{"no rawMsg", raw, "", "rawMsg"},
		{"no target", target, "", "target"},

		// The attributes.
		{"no fileFormatVersion", ` fileFormatVersion="32.423 V20.1"`, "", "fileFormatVersion"},
		{"no beginTime", ` beginTime="2026-12-03T10:15:00+09:00"`, "", "beginTime"},
		{"no traceRecSessionRef", ` traceRecSessionRef="001F"`, "", "traceRecSessionRef"},
		{"no function", ` function="Gm"`, "", "function"},
		{"no name", ` name="REGISTER"`, "", "attribute name"},
		{"no changeTime", ` changeTime="0.250"`, "", "changeTime"},
		{"no vendorSpecific", ` vendorSpecific="false"`, "", "vendorSpecific"},
		{"no protocol", ` protocol="SIP"`, "", "protocol"},
		{"no version", ` version="2.0"`, "", "version"},
		{"no stime", ` stime="2026-12-03T10:15:00+09:00"`, "", "stime"},
		{"no elementType", ` elementType="PCSCF"`, "", "elementType"},
		{"an attribute given twice", ` changeTime="0.250"`, ` changeTime="0.250" changeTime="0.250"`, "twice"},
		{"vendorName", ` fileFormatVersion=`, ` vendorName="example" fileFormatVersion=`, "vendorName"},
		{"elementDn", sender, `<fileSender elementDn="ManagedElement=pcscf" elementType="PCSCF"/>`, "elementDn"},
		{"dnPrefix", ` traceRecSessionRef=`, ` dnPrefix="DC=ims.example" traceRecSessionRef=`, "dnPrefix"},
		{"NumOfTargets", ` version="2.0"`, ` version="2.0" NumOfTargets="1"`, "NumOfTargets"},
		{"xsi:schemaLocation", `#traceData">`, `#traceData" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="x y">`, "schemaLocation"},
		{"a function in the namespace of the schema", ` function="Gm"`, ` xmlns:td="http://www.3gpp.org/ftp/specs/archive/32_series/32.423#traceData" td:function="Gm"`, "function"},

		// The values.
		{"rawMsg with an odd number of hex digits", registerHex + "<", registerHex[:len(registerHex)-1] + "<", "odd"},
		{"rawMsg that is not hex", ">" + registerHex[:2], ">ZZ", "hex digit"},
		{"rawMsg in base64", registerHex, "UkVHSVNURVI=", "rawMsg"},
		{"rawMsg that is not SIP", registerHex, hello, "not a SIP message"},
		{"rawMsg of another protocol", ` protocol="SIP"`, ` protocol="Ranap"`, "protocol"},
		{"name that is not the start line", ` name="REGISTER"`, ` name="BYE"`, `"BYE"`},
		{"traceRecSessionRef of 2 digits", `"001F"`, `"1F"`, "traceRecSessionRef"},
		{"traceRecSessionRef of 3 digits", `"001F"`, `"01F"`, "traceRecSessionRef"},
		{"traceRecSessionRef of 5 digits", `"001F"`, `"0001F"`, "traceRecSessionRef"},
		{"traceRecSessionRef in lower case", `"001F"`, `"001f"`, "traceRecSessionRef"},
		{"traceRecSessionRef empty", `"001F"`, `""`, "traceRecSessionRef"},
		{"MCC of two digits", "<MCC>001</MCC>", "<MCC>01</MCC>", "MCC"},
		{"MCC of four digits", "<MCC>001</MCC>", "<MCC>0011</MCC>", "MCC"},
		{"MCC with a hex letter", "<MCC>001</MCC>", "<MCC>00A</MCC>", "MCC"},
		{"MCC with whitespace", "<MCC>001</MCC>", "<MCC> 001</MCC>", "MCC"},
		{"MCC with an attribute", "<MCC>001</MCC>", `<MCC x="1">001</MCC>`, "attribute x"},
		{"MCC with an element", "<MCC>001</MCC>", "<MCC><MNC/>001</MCC>", "only text"},
		{"MNC of zeros", "<MNC>01</MNC>", "<MNC>00</MNC>", "MNC"},
		{"MNC of one digit", "<MNC>01</MNC>", "<MNC>1</MNC>", "MNC"},
		{"MNC of four digits", "<MNC>01</MNC>", "<MNC>1000</MNC>", "MNC"},
		{"MNC with a sign", "<MNC>01</MNC>", "<MNC>+01</MNC>", "MNC"},
		{"TRACE_ID of 5 digits", "<TRACE_ID>00012A</TRACE_ID>", "<TRACE_ID>00012</TRACE_ID>", "TRACE_ID"},
		{"TRACE_ID in lower case", "<TRACE_ID>00012A</TRACE_ID>", "<TRACE_ID>00012a</TRACE_ID>", "TRACE_ID"},
		{"TRACE_ID that is not hex", "<TRACE_ID>00012A</TRACE_ID>", "<TRACE_ID>0001G2</TRACE_ID>", "TRACE_ID"},
		{"beginTime without a UTC offset", `beginTime="2026-12-03T10:15:00+09:00"`, `beginTime="2026-12-03T10:15:00"`, "beginTime"},
		{"beginTime that is not a time", `beginTime="2026-12-03T10:15:00+09:00"`, `beginTime="yesterday"`, "beginTime"},
		{"stime with a comma", `stime="2026-12-03T10:15:00+09:00"`, `stime="2026-12-03T10:15:00,5+09:00"`, "stime"},
		{"beginTime in the year 0", `beginTime="2026-12-03T10:15:00+09:00"`, `beginTime="0000-12-03T10:15:00+09:00"`, "beginTime"},
		{"beginTime with an offset of 24 hours", `beginTime="2026-12-03T10:15:00+09:00"`, `beginTime="2026-12-03T10:15:00+24:00"`, "beginTime"},
		{"stime with an offset of 60 minutes", `stime="2026-12-03T10:15:00+09:00"`, `stime="2026-12-03T10:15:00+08:60"`, "stime"},
		{"a msg in the year 10000 in UTC", `beginTime="2026-12-03T10:15:00+09:00"`, `beginTime="9999-12-31T23:59:59.9Z"`, "10000"},
		{"changeTime before beginTime", `changeTime="0.250"`, `changeTime="-0.001"`, "changeTime"},
		{"changeTime of INF", `changeTime="0.250"`, `changeTime="INF"`, "changeTime"},
		{"changeTime that is not a number", `changeTime="0.250"`, `changeTime="0,25"`, "changeTime"},
		{"changeTime too large", `changeTime="0.250"`, `changeTime="1e300"`, "changeTime"},
		{"vendorSpecific true", `vendorSpecific="false"`, `vendorSpecific="true"`, "vendorSpecific"},
		{"vendorSpecific that is not a boolean", `vendorSpecific="false"`, `vendorSpecific="no"`, "vendorSpecific"},
		{"type that is not an NCName", `type="UE"`, `type="1UE"`, "NCName"},
		{"type empty", `type="UE"`, `type=""`, "NCName"},
		{"fileFormatVersion of another version", `"32.423 V20.1"`, `"32.423 V19.6"`, "fileFormatVersion"},

		// The content of the elements.
		{"text between elements", `<fileHeader fileFormatVersion="32.423 V20.1">`, `<fileHeader fileFormatVersion="32.423 V20.1">x`, "text"},
		{"fileSender with content", sender, `<fileSender elementType="PCSCF"> </fileSender>`, "content"},

		// The document.
		{"another namespace", `#traceData"`, `#trace"`, "namespace"},
		{"no namespace", ` xmlns="http://www.3gpp.org/ftp/specs/archive/32_series/32.423#traceData"`, "", "namespace"},
		{"traceSessionRef in another namespace", "<traceSessionRef>", `<traceSessionRef xmlns="urn:example">`, "urn:example"},
		{"another root element", "traceCollecFile", "traceFile", "traceFile"},
		{"a second root element", "</traceCollecFile>\n", "</traceCollecFile>\n<traceCollecFile/>", "second root"},
		{"text before the root element", "\n<traceCollecFile", "\nx<traceCollecFile", "text outside"},
		{"not well-formed", "</traceCollecFile>", "", "well-formed"},
	} {
		file := strings.ReplaceAll(handWritten, c.old, c.new)
		if file == handWritten {
			t.Errorf("%s: %q is not in the file", c.name, c.old)
			continue
		}
		f, err := Decode([]byte(file))
		if err == nil {
			t.Errorf("%s: read as %+v", c.name, f)
			continue
		}
		t.Logf("%s: %v", c.name, err)
		if !strings.Contains(err.Error(), c.mentions) {
			t.Errorf("%s: the error %q does not name %s", c.name, err, c.mentions)
		}
	}
}

// shortestMsg is the shortest msg that Decode takes: four elements,
// with a SIP message of one character of method and one of URI.
var shortestMsg = `<msg function="" name="X" changeTime="0" vendorSpecific="0"><initiator/><target/><rawMsg protocol="SIP" version="2.0">` +
	fmt.Sprintf("%X", "X a SIP/2.0\r\n\r\n") + `</rawMsg></msg>`

// shortestFile is the shortest file that Decode takes, with n messages
// of shortestMsg.
func shortestFile(n int) string {
	return `<traceCollecFile xmlns="http://www.3gpp.org/ftp/specs/archive/32_series/32.423#traceData">` +
		`<fileHeader fileFormatVersion="32.423 V20.1"><fileSender elementType=""/><traceCollec beginTime="2026-12-03T10:15:00Z"/></fileHeader>` +
		`<traceRecSession traceRecSessionRef="001F" stime="2026-12-03T10:15:00Z">` + strings.Repeat(shortestMsg, n) +
		`<traceSessionRef><MCC>001</MCC><MNC>01</MNC><TRACE_ID>00012A</TRACE_ID></traceSessionRef></traceRecSession></traceCollecFile>`
}

// TestDecodeBoundsTheElements: a file of a million empty elements, one
// for each four octets, is turned down before Decode has built them
// all, at a cost in memory of a few dozen times its size, as is a file
// of more elements than its size allows; the shortest file that Decode
// takes, which has more than 32 octets for each element, is read.
func TestDecodeBoundsTheElements(t *testing.T) {
	for _, n := range []int{0, 1, 1000} {
		file := shortestFile(n)
		if elements := 9 + 4*n; len(file) < 32*elements {
			t.Errorf("the shortest file of %d messages has %d octets for %d elements", n, len(file), elements)
		}
		f, err := Decode([]byte(file))
		if err != nil || len(f.Session.Messages) != n {
			t.Errorf("the shortest file of %d messages: %d messages, %v", n, len(f.Session.Messages), err)
		}
	}

	empty := []byte(`<traceCollecFile xmlns="http://www.3gpp.org/ftp/specs/archive/32_series/32.423#traceData">` +
		strings.Repeat("<a/>", 1<<20) + `</traceCollecFile>`)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, err := Decode(empty)
	runtime.ReadMemStats(&after)
	if err == nil || !strings.Contains(err.Error(), "elements") {
		t.Errorf("a file of a million empty elements: %v, want the bound on the elements named", err)
	}
	if spent := after.TotalAlloc - before.TotalAlloc; spent > 64*uint64(len(empty)) {
		t.Errorf("a file of %d octets cost %d MiB to turn down, more than 64 times its size", len(empty), spent>>20)
	}
}

// TestTheTimesReadTheSameOnEveryHost: a host whose own zone has the
// offset of the file, as Japan Standard Time has +09:00, reads the times
// of the file and of its name as a host in another zone does, by their
// offset alone.
func TestTheTimesReadTheSameOnEveryHost(t *testing.T) {
	local := time.Local
	t.Cleanup(func() { time.Local = local })
	time.Local = time.FixedZone("JST", 9*60*60)

	f, err := Decode([]byte(handWritten))
	if err != nil {
		t.Fatal(err)
	}
	const want = "2026-12-03 10:15:00 +0900 +0900"
	if got := f.BeginTime.String(); got != want {
		t.Errorf("beginTime reads as %s, want %s", got, want)
	}
	n, err := ParseName("A20261203.101500+0900-PCSCF.pcscf.00F11000012A.1")
	if err != nil {
		t.Fatal(err)
	}
	if got := n.Start.String(); got != want {
		t.Errorf("the time of the name reads as %s, want %s", got, want)
	}
}
