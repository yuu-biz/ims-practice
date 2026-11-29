package ipsmgw_test

import (
	"context"
	"regexp"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/avp"
	"github.com/fiorix/go-diameter/v4/diam/datatype"

	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/hss"
	"github.com/yuu-biz/ims-practice/internal/ipsmgw"
	"github.com/yuu-biz/ims-practice/internal/metrics"
	"github.com/yuu-biz/ims-practice/internal/reginfo"
	"github.com/yuu-biz/ims-practice/internal/sgd"
	"github.com/yuu-biz/ims-practice/internal/sh"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/sms"
	"github.com/yuu-biz/ims-practice/internal/smsc"
)

// This file runs a short message between the networks of two operators
// in one process, on real Diameter connections. The network of the
// recipient is the home network of these tests, with Alice, its HSS of
// package hss, its IP-SM-GW of this package and its Diameter Edge Agent
// (DEA). The network of the sender, MNC 002, has a DEA, the Service
// Centre of package smsc, and stand-ins for its HSS and for the
// IP-SM-GW of the sender, which take the routing query and the status
// report for the sender. Only the two DEAs connect to each other, as
// GSMA IR.88 3.1.3.3 has it (TS 23.204 6.4, 6.5a and 6.5b).

const (
	// homeEPC is the realm of TS 23.003 19.2 of the home network, which
	// its HSS processes beside the home network domain, and homeDEA the
	// DEA of the home network.
	homeEPC = "epc.mnc001.mcc001.3gppnetwork.org"
	homeDEA = "dea." + homeEPC
	// The names of the network of the sender.
	senderIMS     = "ims.mnc002.mcc001.3gppnetwork.org"
	senderEPC     = "epc.mnc002.mcc001.3gppnetwork.org"
	senderDEA     = "dea." + senderEPC
	senderSC      = "sc." + senderIMS
	senderHSS     = "hss." + senderIMS
	senderIPSMGW  = "ipsmgw." + senderIMS
	senderSCDigit = "12025550150"
	// sender is the number of the subscriber of that network who sends
	// to Alice, and senderIMSI its IMSI, which the HSS of its network
	// gives the SC for the status report.
	sender     = "12025550151"
	senderIMSI = "001020000000001"
)

// mtCorrelationOfAlice is the form of an MT Correlation ID for Alice:
// the MCC and the MNC of her IMSI, and nine digits more (TS 23.040
// 3.2.7a).
var mtCorrelationOfAlice = regexp.MustCompile(`^001010[0-9]{9}$`)

// seenRequest is what a test reads of a request that reached a node.
type seenRequest struct {
	command          uint32
	originHost       string
	destinationRealm string
	// from is the peer that the request came from (RFC 6733 6.7.1).
	from    string
	message *diam.Message
}

// requestLog keeps the requests that reached a node, for a test to wait
// for one.
type requestLog struct {
	mu   sync.Mutex
	seen []seenRequest
}

func (l *requestLog) add(node *diameter.Node, request *diam.Message) {
	r := seenRequest{command: request.Header.CommandCode, from: node.ReceivedFrom(request), message: request,
		originHost: identityAVP(request, avp.OriginHost), destinationRealm: identityAVP(request, avp.DestinationRealm)}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seen = append(l.seen, r)
}

// identityAVP is the DiameterIdentity of the AVP code of m, or empty.
func identityAVP(m *diam.Message, code uint32) string {
	a, err := m.FindAVP(code, 0)
	if err != nil {
		return ""
	}
	if id, ok := a.Data.(datatype.DiameterIdentity); ok {
		return string(id)
	}
	return ""
}

// await waits up to ten seconds for a request that want takes, and
// fails the test, saying what it waited for, when none comes.
func (l *requestLog) await(t *testing.T, what string, want func(seenRequest) bool) seenRequest {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		l.mu.Lock()
		i := slices.IndexFunc(l.seen, want)
		var found seenRequest
		if i >= 0 {
			found = l.seen[i]
		}
		l.mu.Unlock()
		if i >= 0 {
			return found
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited in vain for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// all are the requests that want takes, of those that have come.
func (l *requestLog) all(want func(seenRequest) bool) []seenRequest {
	l.mu.Lock()
	defer l.mu.Unlock()
	var found []seenRequest
	for _, r := range l.seen {
		if want(r) {
			found = append(found, r)
		}
	}
	return found
}

// throughDEAs sends a TFR for a serving node of another network to the
// DEAs of the group, the whole wait for its TFA through one of them, as
// the sc role does (cmd/ims/sc.go).
type throughDEAs struct{ group *diameter.PeerGroup }

func (d throughDEAs) Request(ctx context.Context, _ string, request *diam.Message) (*diam.Message, error) {
	return d.group.RequestOnce(ctx, request)
}

func (throughDEAs) Hosts(string, uint32) []string { return nil }

// relayNode makes a DEA with the Diameter identity host in realm, which
// listens, and returns its node, its listener and where its relay goes
// once its connections are made (startRelay).
func relayNode(t *testing.T, host, realm string) (*diameter.Node, *diameter.Server, *atomic.Pointer[diameter.Relay]) {
	t.Helper()
	var relay atomic.Pointer[diameter.Relay]
	node := diameter.NewNode(diameter.Identity{OriginHost: host, OriginRealm: realm}, []uint32{diameter.ApplicationIDRelay}, sgdTimers, quiet())
	node.Handle(func(request *diam.Message) *diam.Message {
		if r := relay.Load(); r != nil {
			return r.Handle(request)
		}
		return diameter.ProtocolErrorAnswer(node.Identity(), request, diameter.DiameterUnableToDeliver)
	})
	server, err := node.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Stop)
	return node, server, &relay
}

// startRelay has the DEA of node relay by table over peers, its own
// connections, and the connections to server.
func startRelay(t *testing.T, node *diameter.Node, relay *atomic.Pointer[diameter.Relay], table diameter.RoutingTable,
	peers []*diameter.Peer, server *diameter.Server) {
	t.Helper()
	r, err := diameter.NewRelay(node, table, peers, []*diameter.Server{server}, 40*time.Second, metrics.NewRegistry(), quiet())
	if err != nil {
		t.Fatal(err)
	}
	relay.Store(r)
}

// TestShortMessageFromAnotherNetworkThroughTheDEAs follows a short
// message, with a status report, from a subscriber of the network of the
// sender to Alice, whose UE first takes no short message (480):
//
//   - the SC of the sender's network finds Alice's network by the number
//     range, and sends its SRR to its DEA with the realm of TS 23.003
//     19.2 of that network and no Destination-Host (TS 29.338
//     5.3.1.1.2). The DEAs relay it by that realm to Alice's HSS, which
//     forwards it to her IP-SM-GW (5.3.1.1.3);
//   - the IP-SM-GW answers with an MT Correlation ID (TS 23.204 6.4 step
//     3c), so the IMSI of Alice does not leave her network, and the TFR
//     comes to the IP-SM-GW through the DEAs by its Destination-Host;
//   - the UE answers 480, so the TFA says DIAMETER_ERROR_ABSENT_USER. The
//     IP-SM-GW reports the absent user to its HSS, which keeps the
//     address of the SC of the other network (6.5a step 17), and the SC
//     reports it too, through the DEAs; the HSS answers that report and
//     ignores it (step 19);
//   - Alice registers again, the HSS alerts that SC through the DEAs
//     (6.5b), and the SC delivers again. The TFA says that it arrived, so
//     the sender gets a status report of TP-ST 0. The HSS of the
//     sender's network hears of nobody but the sender.
func TestShortMessageFromAnotherNetworkThroughTheDEAs(t *testing.T) {
	if err := diameter.LoadDictionary(); err != nil {
		t.Fatal(err)
	}
	if err := sgd.LoadDictionary(); err != nil {
		t.Fatal(err)
	}

	// The HSS of Alice's network. Its service centres are the one of its
	// own network and the one of the network of the sender, which it
	// alerts through its DEA.
	hssID := diameter.Identity{OriginHost: hssDiameterHost, OriginRealm: domain}
	hssNode := diameter.NewNode(hssID, []uint32{diameter.ApplicationIDSh, sgd.ApplicationIDS6c}, sgdTimers, quiet())
	store, err := hss.NewMemoryStore(aliceSubscription())
	if err != nil {
		t.Fatal(err)
	}
	hssRole, err := hss.New(hss.Config{Realm: domain, HomeNetworkRealm: homeEPC, VisitedNetworks: []string{domain},
		ServiceCentres: []hss.ServiceCentre{
			{Address: scNumber, Hosts: []string{scDiameterHost}, Realm: domain},
			{Address: senderSCDigit, Hosts: []string{senderSC}, Realm: senderIMS},
		}}, store, hssNode, quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(hssRole.Close)
	var atHSS requestLog
	hssNode.Handle(func(request *diam.Message) *diam.Message {
		atHSS.add(hssNode, request)
		return hssRole.Handle(request)
	})
	hssServer, err := hssNode.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(hssServer.Stop)
	hssRole.SetPeers(hssServer)

	// The stand-in for the HSS of the sender's network, which knows the
	// sender, served by the stand-in for its IP-SM-GW.
	var senderHSSNode *diameter.Node
	var atSenderHSS requestLog
	senderHSSNode = diameter.NewNode(diameter.Identity{OriginHost: senderHSS, OriginRealm: senderIMS}, []uint32{sgd.ApplicationIDS6c}, sgdTimers, quiet())
	senderHSSNode.Handle(func(request *diam.Message) *diam.Message {
		atSenderHSS.add(senderHSSNode, request)
		if request.Header.CommandCode == sgd.CommandReportSMDeliveryStatus {
			return sgd.ReportSMDeliveryStatusAnswer{Result: diameter.Base(diameter.DiameterSuccess)}.Message(request, senderHSSNode.Identity())
		}
		srr, err := sgd.ParseSendRoutingInfoForSMRequest(request)
		if err != nil || srr.MSISDN != sender {
			t.Errorf("the HSS of the sender's network got %+v, %v; want an SRR for the sender alone", srr, err)
			return sgd.SendRoutingInfoForSMAnswer{Result: diameter.Experimental(sgd.DiameterErrorUserUnknown)}.Message(request, senderHSSNode.Identity())
		}
		return sgd.SendRoutingInfoForSMAnswer{Result: diameter.Base(diameter.DiameterSuccess), UserName: senderIMSI,
			ServingNode: &sgd.ServingNode{IPSMGWName: senderIPSMGW, IPSMGWRealm: senderIMS, IPSMGWNumber: "12025550159"}}.Message(request, senderHSSNode.Identity())
	})
	senderHSSServer, err := senderHSSNode.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(senderHSSServer.Stop)

	// The DEAs. Each connects to the other and to the HSS of its own
	// network; the SC and the IP-SM-GWs connect to the DEA of their own.
	homeDEANode, homeDEAServer, homeRelay := relayNode(t, homeDEA, homeEPC)
	senderDEANode, senderDEAServer, senderRelay := relayNode(t, senderDEA, senderEPC)
	connect := func(node *diameter.Node, server *diameter.Server, host string) *diameter.Peer {
		p := node.Connect(diameter.PeerConfig{Address: server.Addr(), OriginHost: host})
		t.Cleanup(p.Stop)
		return p
	}
	homeToSender := connect(homeDEANode, senderDEAServer, senderDEA)
	homeDEAToHSS := connect(homeDEANode, hssServer, hssDiameterHost)
	senderToHome := connect(senderDEANode, homeDEAServer, homeDEA)
	senderDEAToHSS := connect(senderDEANode, senderHSSServer, senderHSS)
	startRelay(t, homeDEANode, homeRelay, diameter.RoutingTable{Routes: []diameter.Route{
		{Realm: senderEPC, Peers: []string{senderDEA}},
		{Realm: senderIMS, Peers: []string{senderDEA}},
		{Realm: homeEPC, Applications: []uint32{sgd.ApplicationIDS6c}, Peers: []string{hssDiameterHost}},
		{Realm: domain, Applications: []uint32{sgd.ApplicationIDS6c, sgd.ApplicationIDSGd}},
	}}, []*diameter.Peer{homeToSender, homeDEAToHSS}, homeDEAServer)
	startRelay(t, senderDEANode, senderRelay, diameter.RoutingTable{Routes: []diameter.Route{
		{Realm: homeEPC, Peers: []string{homeDEA}},
		{Realm: domain, Peers: []string{homeDEA}},
		{Realm: senderEPC, Applications: []uint32{sgd.ApplicationIDS6c}, Peers: []string{senderHSS}},
		{Realm: senderIMS, Applications: []uint32{sgd.ApplicationIDS6c, sgd.ApplicationIDSGd}},
	}}, []*diameter.Peer{senderToHome, senderDEAToHSS}, senderDEAServer)

	// The SC of the sender's network, as the sc role makes it with the
	// number ranges of both networks: the numbers of Alice's network lie
	// inside the range of the sender's, and the longer prefix wins.
	scID := diameter.Identity{OriginHost: senderSC, OriginRealm: senderIMS}
	scNode := diameter.NewNode(scID, []uint32{sgd.ApplicationIDS6c, sgd.ApplicationIDSGd}, sgdTimers, quiet())
	scServer, err := scNode.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(scServer.Stop)
	scToHSS := connect(scNode, senderHSSServer, senderHSS)
	scToDEA := connect(scNode, senderDEAServer, senderDEA)
	deas, err := diameter.NewPeerGroup(nil, "sc", scToDEA)
	if err != nil {
		t.Fatal(err)
	}
	senderNetwork := smsc.PLMN{MCC: "001", MNC: "02"}
	centre := smsc.New(smsc.Config{Address: senderSCDigit, HSSRealm: senderIMS,
		OtherNetworks: &smsc.OtherNetworks{
			Numbering: smsc.Numbering{Home: senderNetwork, Ranges: []smsc.NumberRange{
				{Prefix: "1202555015", Network: senderNetwork},
				{Prefix: "120255501", Network: smsc.PLMN{MCC: "001", MNC: "01"}},
			}},
			S6c: sgd.NewS6cClient(scNode, deas),
			SGd: sgd.NewSGdClient(scNode, throughDEAs{deas}, 30*time.Second),
		},
		RetrySchedule: []time.Duration{time.Hour}, PollInterval: 20 * time.Millisecond},
		smsc.NewMemoryStore(), sgd.NewSGdClient(scNode, scServer, 30*time.Second), sgd.NewS6cClient(scNode, scToHSS),
		smsc.SystemClock, quiet())
	var atSC requestLog
	scNode.Handle(func(request *diam.Message) *diam.Message {
		atSC.add(scNode, request)
		return serviceCentreAnswer(t, scID, centre, request)
	})
	ctx, end := context.WithCancel(context.Background())
	running := make(chan struct{})
	go func() {
		centre.Run(ctx)
		close(running)
	}()
	t.Cleanup(func() {
		end()
		<-running
	})

	// The stand-in for the IP-SM-GW of the sender, which hands the SC the
	// short message and takes the status report.
	reports := make(chan sms.StatusReport, 4)
	senderGatewayNode := diameter.NewNode(diameter.Identity{OriginHost: senderIPSMGW, OriginRealm: senderIMS}, []uint32{sgd.ApplicationIDSGd}, sgdTimers, quiet())
	senderGatewayNode.Handle(func(request *diam.Message) *diam.Message {
		tfr, err := sgd.ParseMTForwardShortMessageRequest(request)
		if err != nil {
			t.Errorf("the IP-SM-GW of the sender cannot read %v: %v", request.Header, err)
			return diameter.CommandUnsupportedAnswer(senderGatewayNode.Identity(), request)
		}
		if p, err := sms.ParseTPDU(sms.RPDataNetworkToMS{UserData: tfr.SMRPUI}); err == nil {
			if r, ok := p.(sms.StatusReport); ok {
				reports <- r
			}
		}
		return sgd.MTForwardShortMessageAnswer{Result: diameter.Base(diameter.DiameterSuccess)}.Message(request, senderGatewayNode.Identity())
	})
	senderGatewayToSC := connect(senderGatewayNode, scServer, senderSC)

	// Alice's IP-SM-GW, with its connections to its HSS and to its DEA.
	// Her UE takes no short message until the test lets it.
	available := make(chan struct{})
	answer := func(m *sip.Message) int {
		if _, forUE := parseRPOf(m).(sms.RPDataNetworkToMS); !forUE {
			return 200
		}
		select {
		case <-available:
			return 200
		default:
			return 480
		}
	}
	gwNode := diameter.NewNode(diameter.Identity{OriginHost: gwDiameterHost, OriginRealm: domain},
		[]uint32{diameter.ApplicationIDSh, sgd.ApplicationIDS6c, sgd.ApplicationIDSGd}, sgdTimers, quiet())
	var gateway atomic.Pointer[ipsmgw.IPSMGW]
	var atGateway requestLog
	gwNode.Handle(func(request *diam.Message) *diam.Message {
		atGateway.add(gwNode, request)
		return gateway.Load().Handle(request)
	})
	gwToHSS := connect(gwNode, hssServer, hssDiameterHost)
	gwToDEA := connect(gwNode, homeDEAServer, homeDEA)
	h := newHarnessParts(t, ipsmgw.NewMemoryStore(), time.Minute, answer, ipsmgw.Config{}, nil,
		ipsmgw.HSSClients{Client: sh.NewClient(gwNode, gwToHSS, domain), S6cClient: sgd.NewS6cClient(gwNode, gwToHSS)})
	gateway.Store(h.g)
	waitForPeers(t, homeToSender, homeDEAToHSS, senderToHome, senderDEAToHSS, scToHSS, scToDEA, senderGatewayToSC, gwToHSS, gwToDEA)
	c := &chain{harness: h, store: store}
	subscribe := c.registerAlice()

	// The sender submits the short message to the SC of its network.
	dcs, ud, err := sms.EncodeText("hello from another network")
	if err != nil {
		t.Fatal(err)
	}
	tpdu, err := sms.Submit{MessageReference: 5, DestinationAddress: sms.InternationalNumber("+12025550101"), StatusReportRequest: true,
		DataCodingScheme: dcs, UserData: ud}.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	ofa, err := sgd.NewMOClient(senderGatewayNode, senderGatewayToSC).MOForwardShortMessage(context.Background(), sgd.MOForwardShortMessageRequest{
		Header: diameter.Header{DestinationRealm: senderIMS}, SCAddress: senderSCDigit,
		UserIdentifier: sgd.UserIdentifier{UserName: senderIMSI, MSISDN: sender}, SMRPUI: tpdu})
	if err != nil || !ofa.Result.Success() {
		t.Fatalf("OFA = %+v, %v, want the SC to take the short message", ofa, err)
	}

	// The routing query reached Alice's HSS by the realm of her network,
	// through both DEAs, and went on to her IP-SM-GW.
	srr := atHSS.await(t, "the SRR of the SC of the other network at Alice's HSS", func(r seenRequest) bool {
		return r.command == sgd.CommandSendRoutingInfoForSM && r.originHost == senderSC
	})
	if srr.destinationRealm != homeEPC || srr.from != homeDEA || !diameter.RouteRecorded(srr.message, senderSC) ||
		!diameter.RouteRecorded(srr.message, senderDEA) {
		t.Errorf("SRR to %s from %s, want one to %s that came through both DEAs", srr.destinationRealm, srr.from, homeEPC)
	}
	atGateway.await(t, "the SRR that the HSS forwards to the IP-SM-GW", func(r seenRequest) bool {
		return r.command == sgd.CommandSendRoutingInfoForSM && r.originHost == senderSC && r.from == hssDiameterHost
	})
	tfr := atGateway.await(t, "the TFR of the SC of the other network at the IP-SM-GW", func(r seenRequest) bool {
		return r.command == sgd.CommandMTForwardShortMessage && r.originHost == senderSC
	})
	first, err := sgd.ParseMTForwardShortMessageRequest(tfr.message)
	if err != nil {
		t.Fatal(err)
	}
	if tfr.from != homeDEA || first.DestinationHost != gwDiameterHost || !mtCorrelationOfAlice.MatchString(first.UserName) || first.UserName == aliceIMSI {
		t.Errorf("TFR from %s to %s for %s, want one through the DEA to the IP-SM-GW for an MT Correlation ID of Alice",
			tfr.from, first.DestinationHost, first.UserName)
	}

	// The UE answered 480: both reports of the absent user reach Alice's
	// HSS, the one of her IP-SM-GW directly and the one of the SC
	// through the DEAs. The report of the IP-SM-GW is what keeps the
	// address of the SC.
	if _, data := c.nextDelivery(); data.OriginatorAddress != sms.InternationalNumber("+"+senderSCDigit) {
		t.Errorf("RP-OA = %v, want the SC of the other network", data.OriginatorAddress)
	}
	atHSS.await(t, "the report of the absent user from the IP-SM-GW", func(r seenRequest) bool {
		return r.command == sgd.CommandReportSMDeliveryStatus && r.originHost == gwDiameterHost && r.from == gwDiameterHost
	})
	atHSS.await(t, "the report of the absent user from the SC of the other network, through the DEA", func(r seenRequest) bool {
		return r.command == sgd.CommandReportSMDeliveryStatus && r.originHost == senderSC && r.from == homeDEA &&
			r.destinationRealm == homeEPC
	})
	c.waitForSubscriber("the HSS keeps the address of the SC of the other network", func(u hss.Subscriber) bool {
		return slices.Equal(u.MessageWaitingData, []string{senderSCDigit}) && u.UNRI
	})

	// Alice registers again and takes short messages now. The HSS alerts
	// the SC of the other network through the DEAs, over the connection
	// that the SC opened to its own DEA, and the SC delivers again.
	close(available)
	if resp := c.thirdPartyRegister(3600); resp.StatusCode != 200 {
		t.Fatalf("reregistration answered %d", resp.StatusCode)
	}
	c.send(notify(subscribe, 2, "active;expires=3761", regDoc(reginfo.Active, reginfo.Active, "+g.3gpp.smsip")))
	alr := atSC.await(t, "the alert of Alice's HSS at the SC", func(r seenRequest) bool {
		return r.command == sgd.CommandAlertServiceCentre
	})
	if alr.originHost != hssDiameterHost || alr.from != senderDEA {
		t.Errorf("ALR of %s from %s, want the HSS's through the DEA", alr.originHost, alr.from)
	}
	mt, data := c.nextDelivery()
	got, err := sms.ParseTPDU(data)
	if deliver, ok := got.(sms.Deliver); err != nil || !ok || deliver.OriginatingAddress != sms.InternationalNumber("+"+sender) {
		t.Fatalf("the UE got %+v, %v; want the SMS-DELIVER of the sender", got, err)
	}
	c.send(deliveryReport(t, mt, sms.RPAck{Direction: sms.MSToNetwork, MessageReference: data.MessageReference,
		UserData: marshal(t, sms.DeliverReport{})}))

	select {
	case r := <-reports:
		if r.Status != sms.StatusReceivedBySME || r.MessageReference != 5 {
			t.Errorf("status report %+v, want TP-ST 0 for TP-MR 5", r)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("waited in vain for the status report at the IP-SM-GW of the sender")
	}
	c.waitForSubscriber("no service centre waits for Alice", func(u hss.Subscriber) bool {
		return len(u.MessageWaitingData) == 0 && !u.UNRI
	})
	// The HSS of the sender's network heard of nobody but the sender, and
	// the IMSI of Alice reached no node of that network: the TFRs name
	// her by MT Correlation IDs alone.
	for _, r := range atSenderHSS.all(func(seenRequest) bool { return true }) {
		if q, err := sgd.ParseSendRoutingInfoForSMRequest(r.message); err == nil && q.MSISDN != sender {
			t.Errorf("the HSS of the sender's network was asked about %s", q.MSISDN)
		}
	}
	for _, r := range atGateway.all(func(r seenRequest) bool { return r.command == sgd.CommandMTForwardShortMessage }) {
		if q, err := sgd.ParseMTForwardShortMessageRequest(r.message); err != nil || q.UserName == aliceIMSI {
			t.Errorf("a TFR named Alice by %s, %v", q.UserName, err)
		}
	}
}
