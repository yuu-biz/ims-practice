package tracefile

import (
	"fmt"
	"strings"
	"time"
)

func ExampleName_String() {
	n := Name{
		Start:      time.Date(2026, 12, 3, 10, 15, 0, 0, time.FixedZone("", 9*60*60)),
		SenderType: "S-CSCF",
		SenderName: "scscf-1",
		TraceReference: TraceReference{
			MCC: "001", MNC: "01", TraceID: [3]byte{0x00, 0x01, 0x2A},
		},
		TraceRecordingSessionReference: 0x1F,
	}
	fmt.Println(n)
	// Output: A20261203.101500+0900-S-CSCF.scscf-1.00F11000012A.1F
}

func ExampleEncode() {
	at := time.Date(2026, 12, 3, 10, 15, 0, 0, time.FixedZone("", 9*60*60))
	options := "OPTIONS sip:pcscf.ims.mnc001.mcc001.3gppnetwork.org SIP/2.0\r\n" +
		"Via: SIP/2.0/UDP 192.0.2.10:5060;branch=z9hG4bK-o1\r\n" +
		"Max-Forwards: 70\r\n" +
		"Call-ID: trace-options-1\r\n" +
		"CSeq: 1 OPTIONS\r\n" +
		"Content-Length: 0\r\n\r\n"
	f := File{
		SenderType: "P-CSCF",
		BeginTime:  at,
		Session: TraceRecordingSession{
			Reference: 0x1F,
			Start:     at,
			Messages: []Message{{
				Interface: "Gm",
				Time:      at.Add(1250 * time.Millisecond),
				Initiator: Endpoint{Address: "192.0.2.10:5060", Type: "UE"},
				Target:    Endpoint{Address: "192.0.2.20:5060", Type: "P-CSCF"},
				Raw:       []byte(options),
			}},
			TraceReference: TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0x00, 0x01, 0x2A}},
		},
	}
	b, err := Encode(f)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%s", b)
	// Output:
	// <?xml version="1.0" encoding="UTF-8"?>
	// <traceCollecFile xmlns="http://www.3gpp.org/ftp/specs/archive/32_series/32.423#traceData">
	//   <fileHeader fileFormatVersion="32.423 V20.1">
	//     <fileSender elementType="P-CSCF"></fileSender>
	//     <traceCollec beginTime="2026-12-03T10:15:00+09:00"></traceCollec>
	//   </fileHeader>
	//   <traceRecSession traceRecSessionRef="001F" stime="2026-12-03T10:15:00+09:00">
	//     <msg function="Gm" name="OPTIONS" changeTime="1.250" vendorSpecific="false">
	//       <initiator type="UE">192.0.2.10:5060</initiator>
	//       <target type="P-CSCF">192.0.2.20:5060</target>
	//       <rawMsg protocol="SIP" version="2.0">4F5054494F4E53207369703A70637363662E696D732E6D6E633030312E6D63633030312E336770706E6574776F726B2E6F7267205349502F322E300D0A5669613A205349502F322E302F554450203139322E302E322E31303A353036303B6272616E63683D7A39684734624B2D6F310D0A4D61782D466F7277617264733A2037300D0A43616C6C2D49443A2074726163652D6F7074696F6E732D310D0A435365713A2031204F5054494F4E530D0A436F6E74656E742D4C656E6774683A20300D0A0D0A</rawMsg>
	//     </msg>
	//     <traceSessionRef>
	//       <MCC>001</MCC>
	//       <MNC>01</MNC>
	//       <TRACE_ID>00012A</TRACE_ID>
	//     </traceSessionRef>
	//   </traceRecSession>
	// </traceCollecFile>
}

func ExampleDecode() {
	f, err := Decode([]byte(handWritten))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(f.SenderType, f.Session.TraceReference, f.BeginTime)
	for _, m := range f.Session.Messages {
		name, _ := m.Name()
		startLine, _, _ := strings.Cut(string(m.Raw), "\r\n")
		fmt.Printf("%s %s after %s from %s to %s: %s\n", m.Interface, name, m.Time.Sub(f.BeginTime), m.Initiator.Type, m.Target.Type, startLine)
	}
	// Output:
	// P-CSCF 00F11000012A 2026-12-03 10:15:00 +0900 +0900
	// Gm REGISTER after 250ms from UE to P-CSCF: REGISTER sip:ims.mnc001.mcc001.3gppnetwork.org SIP/2.0
}
