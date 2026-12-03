package tracefile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// sipMessage builds a SIP message with the Content-Length of its body.
func sipMessage(startLine string, body []byte, headers ...string) []byte {
	var b bytes.Buffer
	b.WriteString(startLine + "\r\n")
	for _, h := range headers {
		b.WriteString(h + "\r\n")
	}
	fmt.Fprintf(&b, "Content-Length: %d\r\n\r\n", len(body))
	b.Write(body)
	return b.Bytes()
}

var (
	ue     = Endpoint{Address: "192.0.2.10:5060", Type: "UE"}
	pcscf  = Endpoint{Address: "192.0.2.20:5060", Type: "P-CSCF"}
	scscf  = Endpoint{Address: "192.0.2.30:5060", Type: "S-CSCF"}
	tokyo  = time.FixedZone("", 9*60*60)
	begin  = time.Date(2026, 12, 3, 10, 15, 0, 0, tokyo)
	impu   = "sip:001010000000001@ims.mnc001.mcc001.3gppnetwork.org"
	callee = "sip:001010000000002@ims.mnc001.mcc001.3gppnetwork.org"
)

// smsFile is what a P-CSCF records for a short message that the UE
// sends: the MESSAGE on Gm and on Mw, and the 202 back. The body is
// binary, with bytes that XML text cannot hold (NUL, 0xFF) and bytes
// that it must escape (<, &).
func smsFile() File {
	body := []byte{0x00, 0x01, 0x00, 0x07, 0x91, 0x10, 0x10, '<', '&', ']', ']', '>', 0xFF, '\r', '\n', 0x80}
	message := func(via ...string) []byte {
		headers := append(via,
			"Max-Forwards: 70",
			"From: <"+impu+">;tag=a1",
			"To: <"+callee+">",
			"Call-ID: trace-sms-1",
			"CSeq: 1 MESSAGE",
			"Content-Type: application/vnd.3gpp.sms")
		return sipMessage("MESSAGE "+callee+" SIP/2.0", body, headers...)
	}
	accepted := func(via ...string) []byte {
		headers := append(via,
			"From: <"+impu+">;tag=a1",
			"To: <"+callee+">;tag=b1",
			"Call-ID: trace-sms-1",
			"CSeq: 1 MESSAGE")
		return sipMessage("SIP/2.0 202 Accepted", nil, headers...)
	}
	fromUE := "Via: SIP/2.0/UDP 192.0.2.10:5060;branch=z9hG4bK-ue"
	fromPCSCF := "Via: SIP/2.0/UDP 192.0.2.20:5060;branch=z9hG4bK-pcscf"
	return File{
		SenderType: "P-CSCF",
		BeginTime:  begin,
		Session: TraceRecordingSession{
			Reference: 0x001F,
			Start:     begin,
			Messages: []Message{
				{Interface: "Gm", Time: begin, Initiator: ue, Target: pcscf, Raw: message(fromUE)},
				{Interface: "Mw", Time: begin.Add(2 * time.Millisecond), Initiator: pcscf, Target: scscf, Raw: message(fromPCSCF, fromUE)},
				{Interface: "Mw", Time: begin.Add(1061 * time.Millisecond), Initiator: scscf, Target: pcscf, Raw: accepted(fromPCSCF, fromUE)},
				{Interface: "Gm", Time: begin.Add(1062 * time.Millisecond), Initiator: pcscf, Target: ue, Raw: accepted(fromUE)},
			},
			TraceReference: TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0x00, 0x01, 0x2A}},
		},
	}
}

func checkSameFile(t *testing.T, got, want File) {
	t.Helper()
	if got.SenderType != want.SenderType || !sameTime(got.BeginTime, want.BeginTime) {
		t.Errorf("sender type %q, begin time %s; want %q, %s", got.SenderType, got.BeginTime, want.SenderType, want.BeginTime)
	}
	g, w := got.Session, want.Session
	if g.Reference != w.Reference || !sameTime(g.Start, w.Start) || g.TraceReference != w.TraceReference {
		t.Errorf("session %04X from %s of %+v; want %04X from %s of %+v", g.Reference, g.Start, g.TraceReference, w.Reference, w.Start, w.TraceReference)
	}
	if len(g.Messages) != len(w.Messages) {
		t.Fatalf("%d messages, want %d", len(g.Messages), len(w.Messages))
	}
	for i, wm := range w.Messages {
		gm := g.Messages[i]
		if gm.Interface != wm.Interface || !sameTime(gm.Time, wm.Time) || gm.Initiator != wm.Initiator || gm.Target != wm.Target {
			t.Errorf("message %d is %s at %s from %+v to %+v; want %s at %s from %+v to %+v", i+1,
				gm.Interface, gm.Time, gm.Initiator, gm.Target, wm.Interface, wm.Time, wm.Initiator, wm.Target)
		}
		if !bytes.Equal(gm.Raw, wm.Raw) {
			t.Errorf("message %d is\n%q\nwant\n%q", i+1, gm.Raw, wm.Raw)
		}
	}
}

func TestEncodeThenDecodeGivesTheFileBack(t *testing.T) {
	want := smsFile()
	b, err := Encode(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(b)
	if err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	checkSameFile(t, got, want)
	for i, m := range got.Session.Messages {
		name, err := m.Name()
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"MESSAGE", "MESSAGE", "202 Accepted", "202 Accepted"}[i]; name != want {
			t.Errorf("message %d is named %q, want %q", i+1, name, want)
		}
	}
}

// The file carries the time of a message to the millisecond after the
// begin time, and the begin time with its UTC offset.
func TestEncodeWritesTimesWithTheirUTCOffset(t *testing.T) {
	f := smsFile()
	f.Session.Messages[1].Time = begin.Add(2*time.Millisecond + 999*time.Microsecond)
	b, err := Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`beginTime="2026-12-03T10:15:00+09:00"`,
		`stime="2026-12-03T10:15:00+09:00"`,
		`changeTime="0.002"`,
		`changeTime="1.061"`,
	} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("no %s in\n%s", want, b)
		}
	}
	got, err := Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if _, offset := got.BeginTime.Zone(); offset != 9*60*60 {
		t.Errorf("begin time %s has the offset %d s, want +09:00", got.BeginTime, offset)
	}
	if m := got.Session.Messages[1]; !sameTime(m.Time, begin.Add(2*time.Millisecond)) {
		t.Errorf("message 2 is at %s, want %s", m.Time, begin.Add(2*time.Millisecond))
	}
}

// A network element that sends a file again builds it again from what
// it stored, so the times come back from the store, not from the clock.
func TestEncodeGivesTheSameBytesForTheSameFile(t *testing.T) {
	now := time.Now()
	f := smsFile()
	f.BeginTime, f.Session.Start = now, now
	for i := range f.Session.Messages {
		f.Session.Messages[i].Time = now.Add(time.Duration(i) * 7 * time.Millisecond)
	}
	first, err := Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	again := smsFile()
	again.BeginTime = throughJSON(t, f.BeginTime)
	again.Session.Start = throughJSON(t, f.Session.Start)
	for i := range again.Session.Messages {
		again.Session.Messages[i].Time = throughJSON(t, f.Session.Messages[i].Time)
	}
	second, err := Encode(again)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Errorf("the same file gave two encodings:\n%s\n%s", first, second)
	}
}

func throughJSON(t *testing.T, at time.Time) time.Time {
	t.Helper()
	b, err := json.Marshal(at)
	if err != nil {
		t.Fatal(err)
	}
	var back time.Time
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	return back
}

// Encode writes neither ue, whose value the schema makes a number that
// a SIP URI is not, nor pOPLMN, which is for an element shared between
// operators. Decode turns both down (TestDecodeTurnsDownWhatBreaksAConstraint).
func TestEncodeWritesNoUENorPOPLMN(t *testing.T) {
	b, err := Encode(smsFile())
	if err != nil {
		t.Fatal(err)
	}
	for _, element := range []string{"<ue", "pOPLMN"} {
		if bytes.Contains(b, []byte(element)) {
			t.Errorf("%s in\n%s", element, b)
		}
	}
}

func TestEncodeRefusesAFileThatDecodeWouldTurnDown(t *testing.T) {
	for name, change := range map[string]func(f *File){
		"a message before the begin time": func(f *File) { f.Session.Messages[0].Time = begin.Add(-time.Millisecond) },
		"MCC of two digits":               func(f *File) { f.Session.TraceReference.MCC = "01" },
		"MNC of zeros":                    func(f *File) { f.Session.TraceReference.MNC = "00" },
		"MNC of one digit":                func(f *File) { f.Session.TraceReference.MNC = "1" },
		"type that is not an NCName":      func(f *File) { f.Session.Messages[2].Target.Type = "1UE" },
		"raw message that is not SIP":     func(f *File) { f.Session.Messages[3].Raw = []byte("hello\r\n\r\n") },
	} {
		f := smsFile()
		change(&f)
		if b, err := Encode(f); err == nil {
			t.Errorf("%s: encoded\n%s", name, b)
		}
	}
}

// A response without a reason phrase is named by its code alone.
func TestMessageNameOfAResponseWithoutAReasonPhrase(t *testing.T) {
	m := Message{Raw: sipMessage("SIP/2.0 200 ", nil, "Call-ID: x", "CSeq: 1 OPTIONS")}
	name, err := m.Name()
	if err != nil || name != "200" {
		t.Errorf("name %q, %v; want 200", name, err)
	}
}

func TestEncodeDeclaresTheNamespaceOnceOnTheRoot(t *testing.T) {
	b, err := Encode(smsFile())
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	if !strings.HasPrefix(text, `<?xml version="1.0" encoding="UTF-8"?>`+"\n"+
		`<traceCollecFile xmlns="http://www.3gpp.org/ftp/specs/archive/32_series/32.423#traceData">`) {
		t.Errorf("no XML declaration and root:\n%s", text)
	}
	if n := strings.Count(text, "xmlns"); n != 1 {
		t.Errorf("namespace declared %d times:\n%s", n, text)
	}
}
