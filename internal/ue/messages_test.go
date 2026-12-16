package ue_test

import (
	"context"
	"flag"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/aka"
	"github.com/yuu-biz/ims-practice/internal/epc"
	"github.com/yuu-biz/ims-practice/internal/hss"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/ue"
)

// The records under testdata/messages are the SIP messages that two
// UEs send and receive while they register and one calls the other, as
// the UEs of Compose do: the softphones "ue" and "ue2" with SIP Digest,
// and the VoLTE UEs "volte10" and "volte12" with the EPC stub, IMS AKA
// and preconditions. The tests below run the same registrations and
// call through the whole IMS of the other tests and compare what the
// UEs send and receive with the records, so that a change to a message
// fails here until its record follows.
//
// To take the records again after such a change, run
//
//	go test ./internal/ue -run 'Record$' -update
//
// and read the difference with git diff before committing it.
//
// The test network runs every node on loopback, on ports of its own. A
// record has the addresses of Compose instead: those of the UEs on the
// bridge, and the host names that the CSCFs write in Via there (cmd/ims
// makes the sent-by of a CSCF its host). The test network has no MMTel
// AS and no media relay, so nothing of theirs is in a record. Nor is a
// 100 (Trying), which goes out only when a run is slow (see observe).
var update = flag.Bool("update", false, "write the records under testdata/messages from this run")

// The subscribers of deploy/compose/hss.yaml that the UEs of Compose
// register as. Their numbers go to these SIP URIs in the ENUM tree of
// deploy/compose/dns.
const (
	sipUE1 = "sip:+12025550101@" + domain
	telUE1 = "tel:+12025550101"
	sipUE2 = "sip:+12025550102@" + domain
	telUE2 = "tel:+12025550102"

	impiVoLTE10 = "001010000000010@" + domain
	impuVoLTE10 = "sip:001010000000010@" + domain
	sipVoLTE10  = "sip:+12025550110@" + domain
	telVoLTE10  = "tel:+12025550110"
	impiVoLTE12 = "001010000000012@" + domain
	impuVoLTE12 = "sip:001010000000012@" + domain
	sipVoLTE12  = "sip:+12025550112@" + domain
	telVoLTE12  = "tel:+12025550112"
)

var composeENUM = map[string]string{
	"+12025550101": sipUE1, "+12025550102": sipUE2,
	"+12025550110": sipVoLTE10, "+12025550112": sipVoLTE12,
}

// testSet3 is K and OPc of MILENAGE test set 3 (TS 35.208 4.3.3), as
// subscriber 12 of deploy/compose/hss.yaml has them.
var testSet3 = aka.Secret{
	K:   [16]byte{0xfe, 0xc8, 0x6b, 0xa6, 0xeb, 0x70, 0x7e, 0xd0, 0x89, 0x05, 0x75, 0x7b, 0x1b, 0xb4, 0x4b, 0x8f},
	OPc: [16]byte{0x10, 0x06, 0x02, 0x0f, 0x0a, 0x47, 0x8b, 0xf6, 0xb6, 0x99, 0xf1, 0x5c, 0x06, 0x2e, 0x42, 0xb3},
}

// composeNode is where a node of the test network is in Compose: the
// host and port that its messages name it by, and the address that it
// sends from.
type composeNode struct {
	hostPort string
	addr     string
}

// The CSCFs as compose.yaml and deploy/compose/pcscf.yaml place them.
var (
	composePCSCF          = composeNode{"pcscf." + domain + ":5060", "172.28.0.40"}
	composePCSCFProtected = composeNode{"pcscf." + domain + ":5064", "172.28.0.40"}
	composeSCSCF          = composeNode{"scscf." + domain + ":5060", "172.28.0.30"}
	composeICSCF          = composeNode{"icscf." + domain + ":5060", "172.28.0.20"}
)

// messageLog keeps the SIP messages that the UEs of a record send and
// receive, as they crossed the wire: each once, and none of 100 (Trying).
type messageLog struct {
	mu       sync.Mutex
	messages []recordedMessage
}

// recordedMessage is one message of a record: the UE that sent or
// received it, which of the two, and its text with LF line ends.
type recordedMessage struct {
	ue   string
	sent bool
	text string
	at   time.Time
}

// recordHeading starts the line before each message of a record. The
// check of the book reads it too: an excerpt that leaves lines out may
// not leave out the end of one message and the start of the next.
const recordHeading = "=== "

func (m recordedMessage) heading() string {
	if m.sent {
		return recordHeading + m.ue + " sends"
	}
	return recordHeading + m.ue + " receives"
}

// observe is the observer of a transport of the UE named ue.
func (l *messageLog) observe(ue string) sip.Observer {
	return func(c sip.Capture) {
		text := strings.ReplaceAll(string(c.Wire), "\r\n", "\n")
		// An INVITE server transaction sends 100 (Trying) only when its
		// TU has not answered within 200 ms (RFC 3261 17.2.1), and a
		// proxy does not forward it (16.7 step 5): it is hop by hop, and
		// whether it goes out depends on how fast the run is. A record
		// leaves it out, so that a slow run and a fast one compare alike.
		if strings.HasPrefix(text, "SIP/2.0 100 ") {
			return
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		// A retransmission repeats a message that the log has, maybe
		// over another TCP connection, from another port.
		for _, m := range l.messages {
			if m.ue == ue && m.sent == c.Sent && masked(m.text) == masked(text) {
				return
			}
		}
		l.messages = append(l.messages, recordedMessage{ue: ue, sent: c.Sent, text: text, at: c.Time})
	}
}

// settled waits until each request in the log has a final response in
// it. A sent message goes into the log once its write has returned, so
// the last responses of a run may come in after the UE has acted on
// the request that they answer.
func (l *messageLog) settled(t *testing.T) []recordedMessage {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		messages := l.all()
		open := unanswered(messages)
		if len(open) == 0 {
			return messages
		}
		if time.Now().After(deadline) {
			t.Fatalf("no final response to %v", open)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// unanswered is the requests of messages, but ACK, that have no final
// response in messages that the same UE sent or received.
func unanswered(messages []recordedMessage) []string {
	type key struct{ ue, callID, cseq string }
	final := map[key]bool{}
	for _, m := range messages {
		if code, ok := strings.CutPrefix(startLine(m), "SIP/2.0 "); ok && code >= "200" {
			final[key{m.ue, header(m, "Call-ID"), header(m, "CSeq")}] = true
		}
	}
	var open []string
	for _, m := range messages {
		if strings.HasPrefix(startLine(m), "SIP/2.0 ") || strings.HasPrefix(startLine(m), "ACK ") {
			continue
		}
		if !final[key{m.ue, header(m, "Call-ID"), header(m, "CSeq")}] {
			open = append(open, m.ue+": "+startLine(m))
		}
	}
	return open
}

// header is the first value of the header name in the head of m.
func header(m recordedMessage, name string) string {
	head, _, _ := strings.Cut(m.text, "\n\n")
	for _, line := range strings.Split(head, "\n") {
		if v, ok := strings.CutPrefix(line, name+": "); ok {
			return v
		}
	}
	return ""
}

// all is the log in the order of the wire.
func (l *messageLog) all() []recordedMessage {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := slices.Clone(l.messages)
	slices.SortStableFunc(out, func(a, b recordedMessage) int { return a.at.Compare(b.at) })
	return out
}

// recordedUE is a UE of a record: a party with its reg event
// subscription, and where it is in the test network.
type recordedUE struct {
	*party
	regEvent *ue.RegEvent
	// unprotected is the stack of the REGISTERs without protection of
	// a UE with IMS AKA, nil for one with SIP Digest.
	unprotected *sip.Stack
	// mediaAddr is the address that its media listen on.
	mediaAddr netip.Addr
}

// softphone is a UE that registers with SIP Digest, as "ue call" and
// "ue answer" do in Compose (cmd/ue openUE): it registers its contact
// with the feature tags of ue.DefaultFeatures, offers PCMU, and
// subscribes to its reg event.
func softphone(t *testing.T, pcscfAddr netip.AddrPort, private, public, pass string, observe sip.Observer) *recordedUE {
	t.Helper()
	tr, err := sip.ListenObserved("127.0.0.1:0", quiet(), observe)
	if err != nil {
		t.Fatal(err)
	}
	cfg := ue.Config{PrivateIdentity: private, PublicIdentity: public, Password: pass, HomeDomain: domain,
		PCSCF: pcscfAddr, PCSCFURI: "sip:pcscf." + domain + ":5060", Features: ue.DefaultFeatures}
	return openRecordedUE(t, tr, cfg, &recordedUE{mediaAddr: tr.LocalAddr().Addr()})
}

// voLTEUE is a UE that attaches to the EPC stub of n and registers with
// IMS AKA, as "ue -epc -k" does in Compose: the PCO gives it the
// P-CSCF, its cell goes into P-Access-Network-Info, it offers the codecs
// of IR.92 with preconditions over the voice bearer, and it sends the
// REGISTERs without protection from one port and everything else from
// its protected server port.
func voLTEUE(t *testing.T, n testNetwork, private, public string, secret aka.Secret, observe sip.Observer) *recordedUE {
	t.Helper()
	imsi, err := ue.IMSIOf(private)
	if err != nil {
		t.Fatal(err)
	}
	access := ue.NewEPCAccess(n.epc, imsi, quiet())
	att, err := access.Attach(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { access.Detach(context.Background()) })
	resources, _ := ue.FollowAccess(access)
	pcscfAddr := netip.AddrPortFrom(att.PCSCFs[0], n.pcscf.Port())
	listen := netip.AddrPortFrom(att.Address, 0).String()
	unprotectedTransport, err := sip.ListenObserved(listen, quiet(), observe)
	if err != nil {
		t.Skipf("cannot listen on %v, the PDN address of the UE: %v", att.Address, err)
	}
	unprotected, err := sip.NewStack(unprotectedTransport, sip.Config{SentBy: unprotectedTransport.LocalAddr().String(),
		OnRequest: func(st *sip.ServerTransaction) { st.Respond(sip.NewResponse(st.Request, 403, sip.NewTag())) }}, quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unprotected.Close)
	protected, err := sip.ListenObserved(listen, quiet(), observe)
	if err != nil {
		t.Fatal(err)
	}
	cfg := ue.Config{PrivateIdentity: private, PublicIdentity: public, HomeDomain: domain,
		PCSCF: pcscfAddr, PCSCFURI: "sip:pcscf." + domain + ":5060", Features: ue.DefaultFeatures,
		AccessNetworkInfo: att.AccessNetworkInfo,
		AKA:               &ue.AKA{Secret: secret, Unprotected: unprotected},
		Calls:             ue.CallConfig{Codecs: voLTECodecs(t), Resources: resources}}
	return openRecordedUE(t, protected, cfg, &recordedUE{unprotected: unprotected, mediaAddr: att.Address})
}

// openRecordedUE opens the UA of the UE of cfg on tr as cmd/ue openUE
// does, registers it and subscribes to its reg event.
func openRecordedUE(t *testing.T, tr *sip.TransportLayer, cfg ue.Config, r *recordedUE) *recordedUE {
	t.Helper()
	addr := tr.LocalAddr()
	r.party = &party{calls: make(chan *sip.IncomingCall, 1), contact: ue.NewContact(cfg, addr)}
	p := r.party
	var u atomic.Pointer[ue.UE]
	var err error
	p.ua, err = sip.NewUA(tr, ue.UAConfig(sip.UAConfig{
		SentBy:     addr.String(),
		Contact:    p.contact.URI(),
		OnCall:     func(ic *sip.IncomingCall) { p.calls <- ic },
		OwnHeaders: ue.OwnHeaders(cfg.AccessNetworkInfo),
		Locate:     func(sip.URI) ([]sip.Destination, error) { return []sip.Destination{u.Load().Outbound()}, nil },
	}, cfg.Calls), quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.ua.Close)
	u.Store(ue.New(cfg, p.ua.Stack(), p.contact, quiet()))
	p.ue = u.Load()
	if p.media, err = ue.ListenMedia(netip.AddrPortFrom(r.mediaAddr, 0).String()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.media.Close() })
	if p.reg, err = p.ue.Register(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r.regEvent, err = p.ue.SubscribeRegEvent(p.ua, p.reg); err != nil {
		t.Fatal(err)
	}
	return r
}

// call has caller call target and callee answer.
func call(t *testing.T, caller, callee *recordedUE, target string) {
	t.Helper()
	answered := answerIn(t, callee.party, ue.ToneSpeech(time.Second), ue.AnswerOptions{PickUp: time.After(100 * time.Millisecond)})
	if err := caller.ue.Call(context.Background(), caller.ua, caller.reg, target, caller.media, ue.ToneSpeech(500*time.Millisecond), ue.CallOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := wait(t, "the answer", answered); err != nil {
		t.Fatal(err)
	}
}

// deregister has the UEs deregister, as "ue call" and "ue answer" do
// when they end, and returns once the S-CSCF has ended their reg event
// subscriptions.
func deregister(t *testing.T, ues ...*recordedUE) {
	t.Helper()
	for _, p := range ues {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := p.ue.Deregister(ctx)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range ues {
		select {
		case <-p.regEvent.Done():
		case <-time.After(5 * time.Second):
			t.Fatal("the S-CSCF did not end the reg event subscription after the deregistration")
		}
	}
}

// TestSoftphoneRecord registers "ue" and "ue2" of Compose, the first
// calls the number of the second, and both deregister.
func TestSoftphoneRecord(t *testing.T) {
	n := startNetwork(t, networkConfig{minExpires: time.Minute, maxExpires: time.Hour, enum: composeENUM,
		subscriptions: []hss.Subscription{
			{PrivateIdentity: impi, PublicIdentities: []string{sipUE1, telUE1}, Password: password},
			{PrivateIdentity: impi2, PublicIdentities: []string{sipUE2, telUE2}, Password: password2},
		}})
	var log messageLog
	caller := softphone(t, n.pcscf, impi, sipUE1, password, log.observe("UE 1"))
	callee := softphone(t, n.pcscf, impi2, sipUE2, password2, log.observe("UE 2"))
	call(t, caller, callee, telUE2)
	deregister(t, caller, callee)
	pl := composePlaces(n)
	pl.addUE(caller, composeNode{"172.28.0.100:5060", "172.28.0.100"}, composeNode{})
	pl.addUE(callee, composeNode{"172.28.0.101:5060", "172.28.0.101"}, composeNode{})
	checkRecord(t, "softphone.txt", pl.translate(t, log.settled(t)))
}

// TestVoLTERecord registers "volte10" and "volte12" of Compose, and the
// first calls the number of the second. They are phones that stay
// registered ("ue serve").
func TestVoLTERecord(t *testing.T) {
	n := startNetwork(t, networkConfig{minExpires: time.Minute, maxExpires: time.Hour, enum: composeENUM, epc: true,
		epcAddresses: map[string]netip.Addr{
			// The caller's INVITE is too large for UDP, and a TCP
			// connection on loopback comes from 127.0.0.1 (epcAddress).
			"001010000000010": netip.MustParseAddr("127.0.0.1"),
			"001010000000012": netip.MustParseAddr("127.0.0.3"),
		},
		// The cell of deploy/compose/epc.yaml.
		epcCell: &epc.SystemInformation{
			TrackingAreaIdentity: epc.TrackingAreaIdentity{PLMN: epc.PLMNIdentity{MCC: "001", MNC: "01"}, TAC: 1},
			CellIdentity:         257,
		},
		subscriptions: []hss.Subscription{
			{PrivateIdentity: impiVoLTE10, PublicIdentities: []string{impuVoLTE10, sipVoLTE10, telVoLTE10},
				BarredIdentities: []string{impuVoLTE10}, AKA: &hss.AKACredentials{Secret: testSet1}},
			{PrivateIdentity: impiVoLTE12, PublicIdentities: []string{impuVoLTE12, sipVoLTE12, telVoLTE12},
				BarredIdentities: []string{impuVoLTE12}, AKA: &hss.AKACredentials{Secret: testSet3}},
		}})
	var log messageLog
	caller := voLTEUE(t, n, impiVoLTE10, impuVoLTE10, testSet1, log.observe("UE 1"))
	callee := voLTEUE(t, n, impiVoLTE12, impuVoLTE12, testSet3, log.observe("UE 2"))
	// "ue serve" stays registered after the call.
	call(t, caller, callee, telVoLTE12)
	pl := composePlaces(n)
	// "ue -k" listens on 5060 for the REGISTERs without protection and
	// on its protected server port, 5062 by default (-port-s).
	pl.addUE(caller, composeNode{"172.28.0.120:5062", "172.28.0.120"}, composeNode{"172.28.0.120:5060", "172.28.0.120"})
	pl.addUE(callee, composeNode{"172.28.0.121:5062", "172.28.0.121"}, composeNode{"172.28.0.121:5060", "172.28.0.121"})
	checkRecord(t, "volte.txt", pl.translate(t, log.settled(t)))
}

// places maps the addresses of the test network to those of Compose.
type places struct {
	// nodes are the SIP addresses: the CSCFs and the UEs.
	nodes map[netip.AddrPort]composeNode
	// media are the addresses of the UEs' media, to which their SDP
	// points.
	media map[netip.AddrPort]string
	// names are host names with a port of the test network, which a
	// node writes in its own URIs: the protected server port of the
	// P-CSCF.
	names *strings.Replacer
}

func composePlaces(n testNetwork) *places {
	n.dns.mu.Lock()
	defer n.dns.mu.Unlock()
	return &places{
		nodes: map[netip.AddrPort]composeNode{
			n.pcscf:                      composePCSCF,
			n.pcscfProtected:             composePCSCFProtected,
			n.dns.hosts["scscf."+domain]: composeSCSCF,
			n.dns.hosts[domain]:          composeICSCF,
		},
		media: map[netip.AddrPort]string{},
		names: strings.NewReplacer(
			fmt.Sprintf("pcscf.%s:%d;", domain, n.pcscfProtected.Port()), composePCSCFProtected.hostPort+";",
			fmt.Sprintf("pcscf.%s:%d>", domain, n.pcscfProtected.Port()), composePCSCFProtected.hostPort+">"),
	}
}

// addUE places p: its UA at ua, its stack without protection, if it
// has one, at unprotected, and its media at the address of ua.
func (pl *places) addUE(p *recordedUE, ua, unprotected composeNode) {
	pl.nodes[p.ua.Stack().LocalAddr()] = ua
	if p.unprotected != nil {
		pl.nodes[p.unprotected.LocalAddr()] = unprotected
	}
	pl.media[netip.AddrPortFrom(p.mediaAddr, p.media.Port())] = ua.addr
}

var (
	loopbackAddrPort   = regexp.MustCompile(`127\.0\.0\.\d+:\d+`)
	viaLine            = regexp.MustCompile(`^(Via: SIP/2\.0/[A-Z]+ )(127\.0\.0\.\d+:\d+)(.*)$`)
	sdpAddress         = regexp.MustCompile(`IN IP4 (127\.0\.0\.\d+)`)
	sdpMedia           = regexp.MustCompile(`(?m)^m=audio (\d+) `)
	contentLength      = regexp.MustCompile(`(?m)^Content-Length: \d+$`)
	securityServerPort = regexp.MustCompile(`port-s=\d+`)
)

// translate puts the messages into the places of Compose: each address
// of a node becomes its Compose host and port, a Via's received becomes
// the address that the node sends from, and the SDP names the address
// of the UE whose media it describes. The length of a changed body goes
// into its Content-Length.
func (pl *places) translate(t *testing.T, messages []recordedMessage) []recordedMessage {
	t.Helper()
	out := make([]recordedMessage, len(messages))
	for i, m := range messages {
		head, body, _ := strings.Cut(m.text, "\n\n")
		lines := strings.Split(head, "\n")
		for j, line := range lines {
			if v := viaLine.FindStringSubmatch(line); v != nil {
				lines[j] = pl.via(v[1], netip.MustParseAddrPort(v[2]), v[3])
			}
			if strings.HasPrefix(line, "Security-") {
				lines[j] = pl.securityPorts(line)
			}
		}
		head = pl.names.Replace(strings.Join(lines, "\n"))
		head = loopbackAddrPort.ReplaceAllStringFunc(head, func(s string) string {
			if node, ok := pl.nodes[netip.MustParseAddrPort(s)]; ok {
				return node.hostPort
			}
			return s
		})
		if body != "" {
			body = pl.sdp(body)
			body = loopbackAddrPort.ReplaceAllStringFunc(body, func(s string) string {
				if node, ok := pl.nodes[netip.MustParseAddrPort(s)]; ok {
					return node.hostPort
				}
				return s
			})
			// The body goes on the wire with CRLF line ends.
			length := len(strings.ReplaceAll(body, "\n", "\r\n"))
			head = contentLength.ReplaceAllString(head, "Content-Length: "+strconv.Itoa(length))
		}
		m.text = head + "\n\n" + body
		if strings.Contains(m.text, "127.0.0.") {
			t.Errorf("%s has an address of the test network with no place in Compose:\n%s", m.heading(), m.text)
		}
		out[i] = m
	}
	return out
}

// via is a Via line whose sent-by is at sentBy in the test network. The
// node that added it sends from its address in Compose, which received
// names (RFC 3581 4). rport names the port it sent from: its own port,
// over UDP, or another one over TCP, which stays as it is.
func (pl *places) via(prefix string, sentBy netip.AddrPort, params string) string {
	node, ok := pl.nodes[sentBy]
	if !ok {
		return prefix + sentBy.String() + params
	}
	_, port, _ := strings.Cut(node.hostPort, ":")
	var out []string
	for _, p := range strings.Split(params, ";") {
		switch {
		case strings.HasPrefix(p, "received="):
			p = "received=" + node.addr
		case p == "rport="+strconv.Itoa(int(sentBy.Port())):
			p = "rport=" + port
		}
		out = append(out, p)
	}
	return prefix + node.hostPort + strings.Join(out, ";")
}

// securityPorts is a line of Security-Client, Security-Server or
// Security-Verify whose port-s is that of its node in Compose: the
// protected server port, which the contact of the UE and the Path of
// the P-CSCF name too (TS 33.203 7.1). Each new agreement takes a new
// protected client port, port-c, which stays as it is.
func (pl *places) securityPorts(line string) string {
	return securityServerPort.ReplaceAllStringFunc(line, func(s string) string {
		port, _ := strconv.Atoi(strings.TrimPrefix(s, "port-s="))
		for addr, node := range pl.nodes {
			if addr.Port() == uint16(port) {
				_, composePort, _ := strings.Cut(node.hostPort, ":")
				return "port-s=" + composePort
			}
		}
		return s
	})
}

// sdp is a body whose session and media addresses are those of the UE
// whose media port it names.
func (pl *places) sdp(body string) string {
	a, m := sdpAddress.FindStringSubmatch(body), sdpMedia.FindStringSubmatch(body)
	if a == nil || m == nil {
		return body
	}
	port, _ := strconv.Atoi(m[1])
	addr, ok := pl.media[netip.AddrPortFrom(netip.MustParseAddr(a[1]), uint16(port))]
	if !ok {
		return body
	}
	return strings.ReplaceAll(body, "IN IP4 "+a[1], "IN IP4 "+addr)
}

// perRun are the values that differ from one run to the next, each
// the first group of its pattern. Comparing a run with its record
// masks them on both sides: a random branch, tag or Call-ID, the nonce
// of a challenge and the response to it (with IMS AKA the nonce holds
// RAND and AUTN), the SPIs and protected client ports of the security
// associations, the RSeq that a UE starts its reliable responses from
// (RFC 3262 3), the session ID of the SDP origin (RFC 4566 5.2), the
// ports of the media and of TCP connections, and the lengths of the
// bodies that hold some of these.
var perRun = []*regexp.Regexp{
	regexp.MustCompile(`branch=z9hG4bK([0-9A-Za-z]+)`),
	regexp.MustCompile(`tag=([0-9A-Za-z]+)`),
	regexp.MustCompile(`(?m)^Call-ID: (\S+)$`),
	regexp.MustCompile(`callid="([^"]*)"`),
	regexp.MustCompile(`contact id="([^"]*)"`),
	regexp.MustCompile(`\bnonce="([^"]*)"`),
	regexp.MustCompile(`\bresponse="([^"]*)"`),
	regexp.MustCompile(`\bcnonce="([^"]*)"`),
	regexp.MustCompile(`\brspauth="([^"]*)"`),
	regexp.MustCompile(`\bspi-[cs]=(\d+)`),
	regexp.MustCompile(`\bport-c=(\d+)`),
	regexp.MustCompile(`(?m)^RSeq: (\d+)$`),
	regexp.MustCompile(`(?m)^RAck: (\d+) `),
	regexp.MustCompile(`(?m)^o=\S+ (\d+) `),
	regexp.MustCompile(`(?m)^m=audio (\d+) `),
	regexp.MustCompile(`a=rtcp:(\d+)`),
	regexp.MustCompile(`rport=(\d+)`),
	regexp.MustCompile(`(?m)^Content-Length: (\d+)$`),
}

// masked is text with each value of perRun replaced with "*".
func masked(text string) string {
	for _, re := range perRun {
		text = re.ReplaceAllStringFunc(text, func(s string) string {
			sub := re.FindStringSubmatchIndex(s)
			return s[:sub[2]] + "*" + s[sub[3]:]
		})
	}
	return text
}

// checkRecord compares the messages of a run with the record of name,
// or writes the record from them with -update. The order of the
// messages does not count, since two UEs and the nodes between them
// send at once: each message of the run needs one of the record with
// the same heading and the same text once both are masked.
func checkRecord(t *testing.T, name string, messages []recordedMessage) {
	t.Helper()
	file := filepath.Join("testdata", "messages", name)
	if *update {
		var b strings.Builder
		for _, m := range messages {
			fmt.Fprintf(&b, "%s\n%s\n\n", m.heading(), strings.TrimRight(m.text, "\n"))
		}
		if err := os.WriteFile(file, []byte(strings.TrimRight(b.String(), "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	recorded := readRecord(t, file, string(text))
	var run []recordedMessage
	for _, m := range messages {
		m.text = strings.TrimRight(m.text, "\n")
		run = append(run, m)
	}
	unmatched := func(of, in []recordedMessage) []recordedMessage {
		left := slices.Clone(in)
		var out []recordedMessage
		for _, m := range of {
			i := slices.IndexFunc(left, func(o recordedMessage) bool {
				return o.heading() == m.heading() && masked(o.text) == masked(m.text)
			})
			if i < 0 {
				out = append(out, m)
				continue
			}
			left = slices.Delete(left, i, i+1)
		}
		return out
	}
	missing, extra := unmatched(recorded, run), unmatched(run, recorded)
	if len(missing) == 0 && len(extra) == 0 {
		return
	}
	var report strings.Builder
	// Pair each message that the run lacks with the one that it has in
	// its place, by heading and start line, to show the lines that
	// changed.
	for _, want := range missing {
		i := slices.IndexFunc(extra, func(got recordedMessage) bool {
			return got.heading() == want.heading() && startLine(got) == startLine(want)
		})
		if i < 0 {
			fmt.Fprintf(&report, "\n%s\nis in the record and not in the run:\n%s\n", want.heading(), masked(want.text))
			continue
		}
		fmt.Fprintf(&report, "\n%s\n%s\n%s", want.heading(), startLine(want), lineDiff(masked(want.text), masked(extra[i].text)))
		extra = slices.Delete(extra, i, i+1)
	}
	for _, got := range extra {
		fmt.Fprintf(&report, "\n%s\nis in the run and not in the record:\n%s\n", got.heading(), masked(got.text))
	}
	t.Errorf("the messages of the run differ from %s (- record, + run, * a value of the run); "+
		"if the change is meant, take the record again with -update:%s", file, report.String())
}

func startLine(m recordedMessage) string {
	line, _, _ := strings.Cut(m.text, "\n")
	return line
}

// readRecord splits a record into its messages.
func readRecord(t *testing.T, file, text string) []recordedMessage {
	t.Helper()
	var out []recordedMessage
	for i, part := range strings.Split("\n"+text, "\n"+recordHeading)[1:] {
		heading, message, _ := strings.Cut(part, "\n")
		who, sent := strings.CutSuffix(heading, " sends")
		ok := sent
		if !sent {
			who, ok = strings.CutSuffix(heading, " receives")
		}
		if !ok {
			t.Fatalf("%s: message %d has the heading %q, not %q followed by a UE and \"sends\" or \"receives\"", file, i+1, heading, recordHeading)
		}
		out = append(out, recordedMessage{ue: who, sent: sent, text: strings.TrimRight(message, "\n")})
	}
	if len(out) == 0 {
		t.Fatalf("%s has no messages", file)
	}
	return out
}

// lineDiff shows the lines that are only in want with "-" and those
// only in got with "+", in the order of the message: the lines of the
// longest common subsequence stay out.
func lineDiff(want, got string) string {
	a, b := strings.Split(want, "\n"), strings.Split(got, "\n")
	// common[i][j] is the length of the longest common subsequence of
	// a[i:] and b[j:].
	common := make([][]int, len(a)+1)
	for i := range common {
		common[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	var out strings.Builder
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			i, j = i+1, j+1
		case i < len(a) && (j == len(b) || common[i+1][j] >= common[i][j+1]):
			fmt.Fprintf(&out, "- %s\n", a[i])
			i++
		default:
			fmt.Fprintf(&out, "+ %s\n", b[j])
			j++
		}
	}
	return out.String()
}
