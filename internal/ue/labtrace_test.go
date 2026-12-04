package ue_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/ftp"
	"github.com/yuu-biz/ims-practice/internal/hepagent"
	"github.com/yuu-biz/ims-practice/internal/hss"
	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/lab"
	"github.com/yuu-biz/ims-practice/internal/metrics"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/tce"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/trace/recorder"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
	"github.com/yuu-biz/ims-practice/internal/ue"
)

// TestTheLabFindsTheTraceFilesOnItsCopies runs the whole network with a
// Lab that the P-CSCF and the S-CSCF send their HEP copies to, as the
// nodes of Compose do, and a TCE that they send the trace files of two
// traced users to. One user calls another, and one registers with IMS
// AKA. The Lab then reads the files of the call and of the registration
// from the TCE, and finds each of their messages among its copies: the
// copy that the same node made of it holds the same octets between the
// same two ends, received requests that start a recording, requests
// that the node sends and responses alike, over UDP and TCP. The 401 of
// IMS AKA is the one difference, its ck and ik as zeros in the file.
func TestTheLabFindsTheTraceFilesOnItsCopies(t *testing.T) {
	user := func(n int) (impi, impu string) {
		return fmt.Sprintf("0010100000005%02d@%s", n, domain), fmt.Sprintf("sip:0010100000005%02d@%s", n, domain)
	}
	aliceIMPI, aliceIMPU := user(1)
	bobIMPI, bobIMPU := user(2)
	daveIMPI, daveIMPU, daveAlias := fmt.Sprintf("001010000000511@%s", domain), fmt.Sprintf("sip:001010000000511@%s", domain), "sip:+12025550511@"+domain
	password := func(impi string) string { return "test-password-" + impi[:15] }
	subs := []hss.Subscription{
		{PrivateIdentity: aliceIMPI, PublicIdentities: []string{aliceIMPU}, Password: password(aliceIMPI)},
		{PrivateIdentity: bobIMPI, PublicIdentities: []string{bobIMPU}, Password: password(bobIMPI)},
		{PrivateIdentity: daveIMPI, PublicIdentities: []string{daveIMPU, daveAlias}, BarredIdentities: []string{daveIMPU},
			AKA: &hss.AKACredentials{Secret: testSet1}},
	}
	targets := map[string]tracefile.TraceReference{
		aliceIMPU: {MCC: "001", MNC: "01", TraceID: [3]byte{0, 5, 1}},
		daveIMPU:  {MCC: "001", MNC: "01", TraceID: [3]byte{0, 5, 2}},
	}

	collector, err := tce.New(t.TempDir(), quiet())
	if err != nil {
		t.Fatal(err)
	}
	files := collector.FTPServer("trace", "test-password-trace", ftp.PortRange{})
	files.Log = quiet()
	ftpListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go files.Serve(ftpListener)
	t.Cleanup(func() { files.Close() })
	tceAPI := httptest.NewServer(collector.Handler())
	t.Cleanup(tceAPI.Close)

	l, err := lab.New(lab.Config{MaxMessages: 10000, TCE: tceAPI.URL}, quiet())
	if err != nil {
		t.Fatal(err)
	}
	hepSocket, err := net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.MustParseAddrPort("127.0.0.1:0")))
	if err != nil {
		t.Fatal(err)
	}
	go l.ServeHEP(hepSocket)
	t.Cleanup(func() { hepSocket.Close() })
	labAPI := httptest.NewServer(l.Handler())
	t.Cleanup(labAPI.Close)
	agent, err := hepagent.New(hepSocket.LocalAddr().String(), 1, quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { agent.Close() })

	kv, kvcfg := kvstore.NewMemoryStore(nil), kvjson.Config{Prefix: "lab-trace-test:"}
	pcscfSessions, scscfSessions := trace.New(kv, kvcfg, trace.PCSCF), trace.New(kv, kvcfg, trace.SCSCF)
	for identity, ref := range targets {
		p := trace.Parameters{
			TraceTarget:                    trace.Target{TraceTargetType: trace.PublicID, TraceTargetValueList: []string{identity}},
			TraceDepth:                     trace.Maximum,
			TriggeringEvents:               []trace.TriggeringEvent{trace.SIPSessionOrStandaloneTransaction},
			TraceCollectionEntityIPAddress: netip.MustParseAddr("127.0.0.1"),
			JobType:                        trace.TraceOnly,
			TraceReportingFormat:           trace.FileBased,
		}
		for _, sessions := range []*trace.Sessions{pcscfSessions, scscfSessions} {
			if _, _, err := sessions.Activate(t.Context(), ref, p); err != nil {
				t.Fatal(err)
			}
		}
	}
	recordingOf := func(sender string) *recorder.Config {
		return &recorder.Config{SenderName: sender, Instance: "test", Store: kv, KV: kvcfg,
			FTPUser: "trace", FTPPassword: "test-password-trace", FTPPort: uint16(ftpListener.Addr().(*net.TCPAddr).Port)}
	}
	reg := metrics.NewRegistry()
	n := startNetwork(t, networkConfig{minExpires: time.Second, maxExpires: time.Hour, subscriptions: subs, metrics: reg,
		traceSessions: pcscfSessions, pcscfObserver: agent.SIP("pcscf"), recording: recordingOf("pcscf"),
		scscfTraceSessions: scscfSessions, scscfObserver: agent.SIP("scscf"), scscfRecording: recordingOf("scscf")})

	ctx := t.Context()
	alice := newIMSParty(t, n.pcscf, aliceIMPI, aliceIMPU, password(aliceIMPI), nil)
	bob := newIMSParty(t, n.pcscf, bobIMPI, bobIMPU, password(bobIMPI), nil)
	dave := newIMSParty(t, n.pcscf, daveIMPI, daveIMPU, "", &ue.AKA{Secret: testSet1})
	for _, p := range []*party{alice, bob, dave} {
		if p.reg, err = p.ue.Register(ctx); err != nil {
			t.Fatal(err)
		}
	}
	speech := ue.Speech{PCM: ue.Tone(440, 300*time.Millisecond)}
	answered := make(chan error, 1)
	go func() {
		select {
		case ic := <-bob.calls:
			answered <- bob.ue.Answer(ctx, ic, bob.media, speech, ue.AnswerOptions{PickUp: time.After(0)})
		case <-time.After(30 * time.Second):
			answered <- errors.New("no call came within 30 s")
		}
	}()
	if err := alice.ue.Call(ctx, alice.ua, alice.reg, bobIMPU, alice.media, speech, ue.CallOptions{}); err != nil && !strings.Contains(err.Error(), "no RTP") {
		t.Fatalf("the call: %v", err)
	}
	select {
	case err := <-answered:
		if err != nil && !strings.Contains(err.Error(), "no RTP") {
			t.Fatalf("bob's answer: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("bob never ended the call")
	}
	awaitFiles(t, collector, targets, 1, reg)

	get := func(base, path string, v any) {
		t.Helper()
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: %s", path, resp.Status)
		}
		if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
	}
	var all []lab.Message
	get(labAPI.URL, "/api/messages", &all)
	var call []string
	var calls []lab.Call
	get(labAPI.URL, "/api/calls", &calls)
	for _, c := range calls {
		if c.From == aliceIMPU {
			call = c.Legs
		}
	}
	var akaRegister []string
	for _, m := range all {
		if m.Node == "scscf" && strings.Contains(m.Payload, `ck="`) && !strings.Contains(m.Payload, `ck="000`) {
			akaRegister = []string{m.CallID}
		}
	}
	if len(call) == 0 || len(akaRegister) == 0 {
		t.Fatalf("the Lab has no call of alice (%v) or no 401 of IMS AKA with its keys (%v)", call, akaRegister)
	}

	seen := map[string]bool{}
	for _, ladder := range []struct {
		what    string
		callIDs []string
	}{{"the call", call}, {"the IMS AKA registration", akaRegister}} {
		var o lab.TraceOverlay
		get(labAPI.URL, "/api/trace-overlay?"+url.Values{"call_id": ladder.callIDs}.Encode(), &o)
		if len(o.Files) < 2 || o.Incomplete != "" {
			t.Fatalf("the overlay of %s holds %d files, incomplete %q; want one of the P-CSCF and one of the S-CSCF at least", ladder.what, len(o.Files), o.Incomplete)
		}
		if len(o.Unmatched) != 0 {
			t.Errorf("%d messages of the files of %s match no copy: %+v", len(o.Unmatched), ladder.what, o.Unmatched)
		}

		// Every message of the Call-IDs in each file is one copy, and
		// no copy is two messages of one file.
		pairs := map[string]int{}
		for _, c := range o.Copies {
			for _, r := range c.Recorded {
				pairs[r.FileName]++
			}
		}
		held := map[string][]tce.Message{}
		senders := map[string]string{}
		for _, f := range o.Files {
			var messages tce.MessageList
			get(tceAPI.URL, tce.MessagesPath(f.TraceReference, url.PathEscape(f.FileName)), &messages)
			held[f.FileName], senders[f.FileName] = messages.Messages, f.SenderType
			n := 0
			for _, m := range messages.Messages {
				if s, err := sip.Parse([]byte(m.SIP)); err == nil && slices.Contains(ladder.callIDs, s.Get("Call-ID")) {
					n++
				}
			}
			if pairs[f.FileName] != n {
				t.Errorf("%s holds %d messages of %s, and %d copies are in it", f.FileName, n, ladder.what, pairs[f.FileName])
			}
		}

		byID := map[uint64]lab.CopyInTrace{}
		for _, c := range o.Copies {
			byID[c.ID] = c
		}
		var copies []lab.Message
		get(labAPI.URL, "/api/messages?"+url.Values{"call_id": ladder.callIDs}.Encode(), &copies)
		// What kinds of message the files hold, as their copies show.
		// Every node here has the address 127.0.0.1, so the Lab cannot
		// tell whether a node sent or received a copy, and the file
		// says.
		kinds := map[string]bool{}
		for i, m := range copies {
			if m.Protocol != lab.ProtocolSIP {
				continue
			}
			c := byID[m.ID]
			if len(c.Recorded) == 0 {
				// A request that the node received again, and its
				// transaction layer took in, is never recorded.
				again := slices.ContainsFunc(copies[:i], func(e lab.Message) bool {
					return e.Node == m.Node && e.Src == m.Src && e.Dst == m.Dst && e.Payload == m.Payload
				})
				if !again {
					t.Errorf("the %s's copy of %s, %s -> %s, is in no file", m.Node, m.Summary, m.Src, m.Dst)
				}
				continue
			}
			parsed, err := sip.Parse([]byte(m.Payload))
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range c.Recorded {
				rm := held[r.FileName][r.Index]
				if rm.Initiator.Address != m.Src || rm.Target.Address != m.Dst || rm.Interface != r.Interface {
					t.Errorf("the %s's copy of %s, %s -> %s, is the message %d of %s, %+v", m.Node, m.Summary, m.Src, m.Dst, r.Index, r.FileName, rm)
				}
				way := "recv"
				if rm.Initiator.Type == senders[r.FileName] {
					way = "send"
				}
				kind := m.Node + " " + way + " " + m.Transport
				if parsed.IsRequest() {
					kind += " request"
					if _, tagged := toTag(parsed); !tagged && way == "recv" {
						kind += " that starts a recording"
					}
				} else {
					kind += " response"
				}
				kinds[kind] = true
				if strings.Contains(m.Payload, `ck="`) && !strings.Contains(m.Payload, `ck="0000`) {
					if strings.Contains(rm.SIP, `ck="`+strings.Repeat("0", 32)+`"`) {
						kinds["401 with its keys, as zeros in the file, "+m.Node+" "+way] = true
					}
				}
			}
		}
		t.Logf("%s: the files hold %v", ladder.what, slices.Sorted(maps.Keys(kinds)))
		maps.Copy(seen, kinds)
	}
	// Between them the two ladders have every kind of message at both
	// nodes, over both transports. The INVITE is too large for UDP (RFC
	// 3261 18.1.1), and a REGISTER is not.
	want := []string{"401 with its keys, as zeros in the file, scscf send", "401 with its keys, as zeros in the file, pcscf recv"}
	for _, node := range []string{"pcscf", "scscf"} {
		for _, transport := range []string{"udp", "tcp"} {
			for _, kind := range []string{"recv %s request that starts a recording", "send %s request", "recv %s response", "send %s response"} {
				want = append(want, node+" "+fmt.Sprintf(kind, transport))
			}
		}
	}
	for _, k := range want {
		if !seen[k] {
			t.Errorf("no %s is in a file", k)
		}
	}
}

func toTag(m *sip.Message) (string, bool) {
	to, err := sip.ParseNameAddr(m.Get("To"))
	if err != nil {
		return "", false
	}
	return to.Params.Get("tag")
}
