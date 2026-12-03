package tracefile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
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
	pcscf  = Endpoint{Address: "192.0.2.20:5060", Type: "PCSCF"}
	scscf  = Endpoint{Address: "192.0.2.30:5060", Type: "SCSCF"}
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
		SenderType: "PCSCF",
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
		// A dateTime has four digits of year, and no year 0.
		"a begin time in the year 10000": func(f *File) { setBegin(f, time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)) },
		"a begin time in the year 0":     func(f *File) { setBegin(f, time.Date(0, 12, 31, 0, 0, 0, 0, time.UTC)) },
		"a start time in the year 10000": func(f *File) { f.Session.Start = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC) },
		// A dateTime writes its offset in hours and minutes.
		"an offset with seconds":              func(f *File) { setBegin(f, begin.In(time.FixedZone("", 9*60*60+30))) },
		"an offset of 24 hours":               func(f *File) { setBegin(f, begin.In(time.FixedZone("", 24*60*60))) },
		"an offset of 25 hours":               func(f *File) { setBegin(f, begin.In(time.FixedZone("", 25*60*60))) },
		"a start with an offset with seconds": func(f *File) { f.Session.Start = begin.In(time.FixedZone("", -30)) },
		// A message in the year 10000 in UTC, though 9999 as the begin
		// time writes it.
		"a message in the year 10000 in UTC": func(f *File) {
			setBegin(f, time.Date(9999, 12, 31, 23, 0, 0, 0, time.FixedZone("", -5*60*60)))
		},
		"a message more than 292 years after the begin time": func(f *File) {
			f.Session.Messages[3].Time = begin.AddDate(300, 0, 0)
		},
		// encoding/xml writes U+FFFD in place of a character that XML
		// does not allow, and of an octet that is not UTF-8.
		"a sender type with a control character": func(f *File) { f.SenderType = "PCSCF\x01" },
		"an interface with a control character":  func(f *File) { f.Session.Messages[0].Interface = "Gm\x1b" },
		"an interface that is not UTF-8":         func(f *File) { f.Session.Messages[0].Interface = "G\xffm" },
		"an address with a control character":    func(f *File) { f.Session.Messages[1].Initiator.Address = "192.0.2.20\x0b" },
		"an address that is not UTF-8":           func(f *File) { f.Session.Messages[1].Target.Address = "192.0.2.30\xc3" },
		"an address with U+FFFE":                 func(f *File) { f.Session.Messages[1].Target.Address = "192.0.2.30\ufffe" },
		"a reason phrase with a control character": func(f *File) {
			f.Session.Messages[3].Raw = sipMessage("SIP/2.0 202 Acc\x01epted", nil, "Call-ID: trace-sms-1", "CSeq: 1 MESSAGE")
		},
	} {
		f := smsFile()
		change(&f)
		if b, err := Encode(f); err == nil {
			t.Errorf("%s: encoded\n%s", name, b)
		}
	}
}

// setBegin moves the begin time, the start time and the times of the
// messages of f to at, with the gaps between the messages kept.
func setBegin(f *File, at time.Time) {
	for i, m := range f.Session.Messages {
		f.Session.Messages[i].Time = at.Add(m.Time.Sub(f.BeginTime))
	}
	f.BeginTime, f.Session.Start = at, at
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

// randomText is a short text of characters that a File may or may not
// hold: letters, digits and markup that XML escapes, whitespace, other
// scripts, control characters that XML does not allow, U+FFFE, and an
// octet that is not UTF-8.
func randomText(rng *rand.Rand) string {
	pieces := []string{"a", "Z", "0", "9", "-", "_", ".", ":", " ", "<", "&", "]]>", `"`, "'",
		"\t", "\n", "\r", "é", "あ", "😀", "\x01", "\x0b", "\x7f", "￾", "\xff"}
	var b strings.Builder
	for range rng.IntN(6) {
		b.WriteString(pieces[rng.IntN(len(pieces))])
	}
	return b.String()
}

// randomOffset is a UTC offset, in seconds: most often one of B.1, some
// of a day or more, or with seconds.
func randomOffset(rng *rand.Rand) int {
	switch rng.IntN(10) {
	case 0:
		return []int{24 * 60 * 60, -24 * 60 * 60, 25 * 60 * 60}[rng.IntN(3)]
	case 1:
		return rng.IntN(24*60*60) + 1 // seconds, most often
	}
	return (rng.IntN(2*24*60-1) - (24*60 - 1)) * 60
}

// randomTime is a time in a random UTC offset, at the edges of the
// years 1 to 9999 now and then, and beyond them.
func randomTime(rng *rand.Rand) time.Time {
	var at time.Time
	switch rng.IntN(8) {
	case 0:
		at = time.Date(1, 1, 1, 0, rng.IntN(60*48), 0, 0, time.UTC)
	case 1:
		at = time.Date(9999, 12, 31, 23, -rng.IntN(60*48), 0, 0, time.UTC)
	case 2:
		at = time.Date([]int{0, 10000, -1}[rng.IntN(3)], 6, 1, 0, 0, 0, 0, time.UTC)
	default:
		at = time.Date(1+rng.IntN(9999), 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(rng.Int64N(int64(365 * 24 * time.Hour))))
	}
	return at.Add(time.Duration(rng.Int64N(int64(time.Second)))).In(time.FixedZone("", randomOffset(rng)))
}

// randomFile is a File of random values, many of which Encode takes and
// some of which it does not.
func randomFile(rng *rand.Rand) File {
	types := []string{"", "", "UE", "PCSCF", "a.b-c_d", "é", "1UE", "a b"}
	digits := func(n int) string {
		var b strings.Builder
		for range n {
			b.WriteByte(byte('0' + rng.IntN(10)))
		}
		return b.String()
	}
	senderTypes := []string{"PCSCF", "SCSCF", "", randomText(rng)}
	f := File{SenderType: senderTypes[rng.IntN(len(senderTypes))], BeginTime: randomTime(rng)}
	f.Session = TraceRecordingSession{
		Reference: uint16(rng.Uint32()),
		Start:     f.BeginTime,
		TraceReference: TraceReference{MCC: digits(3), MNC: digits(2 + rng.IntN(2)),
			TraceID: [3]byte{byte(rng.Uint32()), byte(rng.Uint32()), byte(rng.Uint32())}},
	}
	if rng.IntN(4) == 0 {
		f.Session.Start = randomTime(rng)
	}
	at := f.BeginTime
	for range rng.IntN(4) {
		switch rng.IntN(10) {
		case 0:
			at = at.AddDate(100+rng.IntN(300), 0, 0)
		case 1:
			at = at.Add(-time.Millisecond)
		default:
			at = at.Add(time.Duration(rng.Int64N(int64(time.Hour))))
		}
		start := []string{"MESSAGE sip:a@example.com SIP/2.0", "SIP/2.0 200 OK", "SIP/2.0 486 " + randomText(rng)}
		f.Session.Messages = append(f.Session.Messages, Message{
			Interface: []string{"Gm", "Mw", randomText(rng)}[rng.IntN(3)],
			Time:      at.In(time.FixedZone("", randomOffset(rng))),
			Initiator: Endpoint{Address: randomText(rng), Type: types[rng.IntN(len(types))]},
			Target:    Endpoint{Address: "192.0.2.20:5060", Type: types[rng.IntN(len(types))]},
			Raw:       sipMessage(start[rng.IntN(len(start))], []byte(randomText(rng)), "Call-ID: c1", "CSeq: 1 MESSAGE"),
		})
	}
	return f
}

// TestEncodeWritesWhatDecodeReadsBack: for Files of random values,
// Encode either turns the File down, or writes what Decode reads back
// to the same File, with the time of each message to the millisecond
// after the begin time, in the UTC offset of the begin time, as the
// file carries it. Encode writes the same bytes again for what Decode
// gives back.
func TestEncodeWritesWhatDecodeReadsBack(t *testing.T) {
	rng := rand.New(rand.NewPCG(32, 423))
	const files = 5000
	encoded := 0
	for i := range files {
		f := randomFile(rng)
		b, err := Encode(f)
		if err != nil {
			continue
		}
		encoded++
		got, err := Decode(b)
		if err != nil {
			t.Fatalf("file %d: Decode turns down what Encode wrote: %v\n%s", i, err, b)
		}
		want := f
		want.Session.Messages = slices.Clone(f.Session.Messages)
		for j, m := range want.Session.Messages {
			want.Session.Messages[j].Time = f.BeginTime.Add(m.Time.Sub(f.BeginTime).Truncate(time.Millisecond))
		}
		checkSameFile(t, got, want)
		if t.Failed() {
			t.Fatalf("file %d: Decode reads back another file than Encode was given\n%s", i, b)
		}
		again, err := Encode(got)
		if err != nil || !bytes.Equal(again, b) {
			t.Fatalf("file %d: Encode of what Decode gave back = %v, want the same bytes\n%s\n%s", i, err, b, again)
		}
	}
	// The generator has to give both kinds, for the test to say anything.
	t.Logf("Encode took %d of %d files", encoded, files)
	if encoded < files/10 || encoded > files*9/10 {
		t.Errorf("Encode took %d of %d files", encoded, files)
	}
}
