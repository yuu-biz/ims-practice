package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"

	"github.com/yuu-biz/ims-practice/internal/config"
	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/ipsmgw"
	"github.com/yuu-biz/ims-practice/internal/metrics"
	"github.com/yuu-biz/ims-practice/internal/rx"
	"github.com/yuu-biz/ims-practice/internal/scscf"
	"github.com/yuu-biz/ims-practice/internal/sgd"
	"github.com/yuu-biz/ims-practice/internal/sms"
	"github.com/yuu-biz/ims-practice/internal/smsc"
)

// stubNode is a Diameter node of a test, named host in realm, that
// serves applications with handle, and listens when listen is set.
func stubNode(t *testing.T, host, realm string, applications []uint32, handle diameter.Handler, listen bool) (*diameter.Node, *diameter.Server) {
	t.Helper()
	node := diameter.NewNode(diameter.Identity{OriginHost: host, OriginRealm: realm}, applications, scTimers, quiet())
	node.Handle(handle)
	if !listen {
		return node, nil
	}
	server, err := node.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Stop)
	return node, server
}

// connect opens a connection from node to the peer host at address.
func connect(t *testing.T, node *diameter.Node, address, host string) *diameter.Peer {
	t.Helper()
	p := node.Connect(diameter.PeerConfig{Address: address, OriginHost: host})
	t.Cleanup(p.Stop)
	return p
}

// startEdgeAgent makes node, which listens on server and connects to peers,
// relay by table, as the dea role does.
func startEdgeAgent(t *testing.T, node *diameter.Node, relay *atomic.Pointer[diameter.Relay], table diameter.RoutingTable,
	peers []*diameter.Peer, server *diameter.Server) {
	t.Helper()
	r, err := startDEA(config.DEA{Routes: table}, node, peers, []*diameter.Server{server}, metrics.NewRegistry(), quiet())
	if err != nil {
		t.Fatal(err)
	}
	relay.Store(r)
}

// receive takes the next message of c, or fails the test after five
// seconds, saying what it waited for.
func receive[T any](t *testing.T, c <-chan T, what string) T {
	t.Helper()
	select {
	case m := <-c:
		return m
	case <-time.After(5 * time.Second):
		t.Fatalf("waited in vain for %s", what)
	}
	var zero T
	return zero
}

// TestTheSCReachesAnotherNetworkThroughTheDEAs runs two networks in one
// process. Network A has an SC with the number ranges of both networks,
// a stand-in for its HSS and IP-SM-GW, and a DEA; network B a DEA and
// stand-ins for its HSS and IP-SM-GW. UE A1 sends a short message, with
// a status report, to a subscriber of network B, whom the IP-SM-GW of
// network B first finds absent:
//
//   - the SC sends both SRRs to the DEA of network A, with the realm of
//     network B of TS 23.003 19.2 and no Destination-Host (TS 29.338
//     5.3.1.1.2), and the DEAs take them to the HSS of network B;
//   - the SC has no connection to the IP-SM-GW that the SRA names, so the
//     TFR goes through the DEAs too, to that IP-SM-GW by its name, and
//     its answer comes back;
//   - the RDR of the absent subscriber goes to the HSS of network B;
//   - that HSS alerts the SC, through the DEAs, over the connection that
//     the SC opened to its DEA, and the SC delivers again;
//   - the second TFA is a success, so UE A1 gets the status report of
//     TP-ST 0 from its own IP-SM-GW. Nothing for the subscriber of
//     network B reaches the HSS of network A.
func TestTheSCReachesAnotherNetworkThroughTheDEAs(t *testing.T) {
	if err := diameter.LoadDictionary(); err != nil {
		t.Fatal(err)
	}
	if err := sgd.LoadDictionary(); err != nil {
		t.Fatal(err)
	}
	const (
		scNumber = "12025550100"
		ue1      = "12025550101"
		ueB1     = "12025550151"
		domainB  = "ims.mnc002.mcc001.3gppnetwork.org"
		epcA     = "epc.mnc001.mcc001.3gppnetwork.org"
		epcB     = "epc.mnc002.mcc001.3gppnetwork.org"
		scHost   = "sc." + domain
		hssA     = "hss." + domain
		ipsmgwA  = "ipsmgw." + domain
		deaA     = "dea." + epcA
		deaB     = "dea." + epcB
		hssB     = "hss." + domainB
		ipsmgwB  = "ipsmgw." + domainB
		// mtCorrelation is the MT Correlation ID that the IP-SM-GW of
		// network B answers the SRR with (TS 23.204 6.4 step 3c).
		mtCorrelation = "0010200000000017f"
	)
	s6c := []uint32{sgd.ApplicationIDS6c}
	sgdApp := []uint32{sgd.ApplicationIDSGd}
	relayApp := []uint32{diameter.ApplicationIDRelay}

	// The HSS of network A knows UE A1, served by the IP-SM-GW of network
	// A, and gets no request about anyone else.
	homeQueries := make(chan string, 8)
	var hssANode *diameter.Node
	hssANode, hssAServer := stubNode(t, hssA, domain, s6c, func(req *diam.Message) *diam.Message {
		if req.Header.CommandCode == sgd.CommandReportSMDeliveryStatus {
			return sgd.ReportSMDeliveryStatusAnswer{Result: diameter.Base(diameter.DiameterSuccess)}.Message(req, hssANode.Identity())
		}
		srr, err := sgd.ParseSendRoutingInfoForSMRequest(req)
		if err != nil {
			t.Errorf("the HSS of network A cannot read %v: %v", req.Header, err)
			return nil
		}
		homeQueries <- srr.MSISDN
		return sgd.SendRoutingInfoForSMAnswer{Result: diameter.Base(diameter.DiameterSuccess), UserName: "001010000000001",
			ServingNode: &sgd.ServingNode{IPSMGWName: ipsmgwA, IPSMGWRealm: domain, IPSMGWNumber: "12025550199"}}.Message(req, hssANode.Identity())
	}, true)

	// The IP-SM-GW of network A takes the status report for UE A1.
	reports := make(chan sms.StatusReport, 8)
	var ipsmgwANode *diameter.Node
	ipsmgwANode, _ = stubNode(t, ipsmgwA, domain, sgdApp, func(req *diam.Message) *diam.Message {
		tfr, err := sgd.ParseMTForwardShortMessageRequest(req)
		if err != nil {
			t.Errorf("the IP-SM-GW of network A cannot read %v: %v", req.Header, err)
			return nil
		}
		if p, err := sms.ParseTPDU(sms.RPDataNetworkToMS{UserData: tfr.SMRPUI}); err == nil {
			if r, ok := p.(sms.StatusReport); ok {
				reports <- r
			}
		}
		return sgd.MTForwardShortMessageAnswer{Result: diameter.Base(diameter.DiameterSuccess)}.Message(req, ipsmgwANode.Identity())
	}, false)

	// The HSS of network B, where the IP-SM-GW of network B is registered
	// for UE B1. It answers the SRRs here in place of that IP-SM-GW, as
	// the IP-SM-GW does when the HSS forwards them (TS 29.338 5.3.1.1.3).
	foreignQueries := make(chan *diam.Message, 8)
	foreignReports := make(chan sgd.ReportSMDeliveryStatusRequest, 8)
	var hssBNode *diameter.Node
	hssBNode, hssBServer := stubNode(t, hssB, domainB, s6c, func(req *diam.Message) *diam.Message {
		if req.Header.CommandCode == sgd.CommandReportSMDeliveryStatus {
			rdr, err := sgd.ParseReportSMDeliveryStatusRequest(req)
			if err != nil {
				t.Errorf("the HSS of network B cannot read %v: %v", req.Header, err)
				return nil
			}
			foreignReports <- rdr
			return sgd.ReportSMDeliveryStatusAnswer{Result: diameter.Base(diameter.DiameterSuccess)}.Message(req, hssBNode.Identity())
		}
		foreignQueries <- req
		return sgd.SendRoutingInfoForSMAnswer{Result: diameter.Base(diameter.DiameterSuccess), UserName: mtCorrelation,
			ServingNode: &sgd.ServingNode{IPSMGWName: ipsmgwB, IPSMGWRealm: domainB, IPSMGWNumber: "12025550198"}}.Message(req, hssBNode.Identity())
	}, true)

	// The IP-SM-GW of network B finds UE B1 absent the first time, and
	// delivers the second.
	foreignTFRs := make(chan *diam.Message, 8)
	var delivered atomic.Bool
	var ipsmgwBNode *diameter.Node
	ipsmgwBNode, _ = stubNode(t, ipsmgwB, domainB, sgdApp, func(req *diam.Message) *diam.Message {
		foreignTFRs <- req
		result := diameter.Experimental(sgd.DiameterErrorAbsentUser)
		if delivered.Swap(true) {
			result = diameter.Base(diameter.DiameterSuccess)
		}
		return sgd.MTForwardShortMessageAnswer{Result: result}.Message(req, ipsmgwBNode.Identity())
	}, false)

	// The DEAs. DEA-A connects to DEA-B, and DEA-B to the HSS of network
	// B; the SC and the IP-SM-GW of network B connect to their DEAs.
	var relayA, relayB atomic.Pointer[diameter.Relay]
	var deaANode, deaBNode *diameter.Node
	deaANode, deaAServer := stubNode(t, deaA, epcA, relayApp, func(req *diam.Message) *diam.Message {
		return relayHandler(deaANode, &relayA)(req)
	}, true)
	deaBNode, deaBServer := stubNode(t, deaB, epcB, relayApp, func(req *diam.Message) *diam.Message {
		return relayHandler(deaBNode, &relayB)(req)
	}, true)
	deaAToB := connect(t, deaANode, deaBServer.Addr(), deaB)
	deaBToHSS := connect(t, deaBNode, hssBServer.Addr(), hssB)
	startEdgeAgent(t, deaANode, &relayA, diameter.RoutingTable{Routes: []diameter.Route{
		{Realm: epcB, Peers: []string{deaB}},
		{Realm: domainB, Peers: []string{deaB}},
		{Realm: domain, Applications: []uint32{sgd.ApplicationIDS6c, sgd.ApplicationIDSGd}},
	}}, []*diameter.Peer{deaAToB}, deaAServer)
	startEdgeAgent(t, deaBNode, &relayB, diameter.RoutingTable{Routes: []diameter.Route{
		{Realm: epcA, Peers: []string{deaA}},
		{Realm: domain, Peers: []string{deaA}},
		{Realm: epcB, Applications: []uint32{sgd.ApplicationIDS6c}, Peers: []string{hssB}},
		{Realm: domainB, Applications: []uint32{sgd.ApplicationIDS6c, sgd.ApplicationIDSGd}},
	}}, []*diameter.Peer{deaBToHSS}, deaBServer)
	ipsmgwBToDEA := connect(t, ipsmgwBNode, deaBServer.Addr(), deaB)

	// The SC of network A, wired as the sc role is.
	var scRole atomic.Pointer[smsc.SMSC]
	var noSCSCF atomic.Pointer[scscf.SCSCF]
	var noIPSMGW atomic.Pointer[ipsmgw.IPSMGW]
	var noPolicy atomic.Pointer[rx.Client]
	var scNode *diameter.Node
	scNode, scServer := stubNode(t, scHost, domain, []uint32{sgd.ApplicationIDS6c, sgd.ApplicationIDSGd}, func(req *diam.Message) *diam.Message {
		return diameterHandler(scNode, nil, &noSCSCF, nil, &noIPSMGW, &scRole, &noPolicy, quiet())(req)
	}, true)
	scToHSS := connect(t, scNode, hssAServer.Addr(), hssA)
	scToDEA := connect(t, scNode, deaAServer.Addr(), deaA)
	ipsmgwAToSC := connect(t, ipsmgwANode, scServer.Addr(), scHost)
	hssGroup, err := diameter.NewPeerGroup(metrics.NewRegistry(), string(config.RoleSC), scToHSS)
	if err != nil {
		t.Fatal(err)
	}
	deaGroup, err := diameter.NewPeerGroup(metrics.NewRegistry(), string(config.RoleSC), scToDEA)
	if err != nil {
		t.Fatal(err)
	}
	home := smsc.PLMN{MCC: "001", MNC: "01"}
	numbering := &smsc.Numbering{Home: home, Ranges: []smsc.NumberRange{
		{Prefix: "120255501", Network: home},
		{Prefix: "1202555015", Network: smsc.PLMN{MCC: "001", MNC: "02"}},
	}}
	centre, stop := startSC(context.Background(), config.SC{Address: scNumber, Numbering: numbering}, domain, scTimers.Answer,
		smsc.NewMemoryStore(), scNode, scServer, hssGroup, deaGroup, quiet())
	t.Cleanup(stop)
	scRole.Store(centre)

	until(t, "the connections of both networks to open", func() bool {
		for _, p := range []*diameter.Peer{deaAToB, deaBToHSS, ipsmgwBToDEA, scToHSS, scToDEA, ipsmgwAToSC} {
			if !p.Available() {
				return false
			}
		}
		// The DEA-B reaches DEA-A over the connection that DEA-A opened.
		return deaBServer.Hosts(epcA, diameter.ApplicationIDRelay) != nil
	})

	// UE A1 submits the short message through its IP-SM-GW.
	dcs, ud, err := sms.EncodeText("hello network B")
	if err != nil {
		t.Fatal(err)
	}
	tpdu, err := sms.Submit{MessageReference: 5, DestinationAddress: sms.InternationalNumber("+" + ueB1), StatusReportRequest: true,
		DataCodingScheme: dcs, UserData: ud}.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	ofr := sgd.MOForwardShortMessageRequest{Header: diameter.NewHeader(ipsmgwANode, "", domain), SCAddress: scNumber,
		UserIdentifier: sgd.UserIdentifier{UserName: "001010000000001", MSISDN: ue1}, SMRPUI: tpdu}.Message()
	answer, err := ipsmgwAToSC.Request(t.Context(), ofr)
	if err != nil {
		t.Fatal(err)
	}
	if got := result(t, answer); got != diameter.DiameterSuccess {
		t.Fatalf("OFA result %d, want success", got)
	}

	// The check of the recipient and the routing query of the delivery.
	for i := range 2 {
		srr := receive(t, foreignQueries, "an SRR at the HSS of network B")
		q, err := sgd.ParseSendRoutingInfoForSMRequest(srr)
		if err != nil {
			t.Fatal(err)
		}
		if q.MSISDN != ueB1 || q.DestinationRealm != epcB || q.DestinationHost != "" || q.OriginHost != scHost {
			t.Errorf("SRR %d = %+v, want one of the SC for %s to %s without a Destination-Host", i, q.Header, ueB1, epcB)
		}
		if !diameter.RouteRecorded(srr, scHost) || !diameter.RouteRecorded(srr, deaA) {
			t.Errorf("SRR %d carries no Route-Record of the SC and of DEA-A", i)
		}
	}
	first, err := sgd.ParseMTForwardShortMessageRequest(receive(t, foreignTFRs, "the first TFR at the IP-SM-GW of network B"))
	if err != nil {
		t.Fatal(err)
	}
	if first.DestinationHost != ipsmgwB || first.DestinationRealm != domainB || first.UserName != mtCorrelation || first.OriginHost != scHost {
		t.Errorf("TFR = %+v, user %s, want one of the SC to %s in %s for %s", first.Header, first.UserName, ipsmgwB, domainB, mtCorrelation)
	}
	rdr := receive(t, foreignReports, "the RDR of the absent subscriber at the HSS of network B")
	if rdr.UserIdentifier.MSISDN != ueB1 || rdr.DestinationRealm != epcB || rdr.SCAddress != scNumber {
		t.Errorf("RDR = %+v, want one for %s to %s", rdr, ueB1, epcB)
	}
	centre.Wait()

	// UE B1 is back: the HSS of network B alerts the SC by its name, as
	// the MWD has it (TS 29.338 5.3.1.2).
	alr := sgd.AlertServiceCentreRequest{Header: diameter.NewHeader(hssBNode, scHost, domain), SCAddress: scNumber,
		UserIdentifier: sgd.UserIdentifier{MSISDN: ueB1}}.Message()
	ala, err := hssBServer.Request(t.Context(), deaB, alr)
	if err != nil {
		t.Fatal(err)
	}
	if got := result(t, ala); got != diameter.DiameterSuccess || answeringHost(t, ala) != scHost {
		t.Errorf("ALA result %d from %s, want the SC's success", got, answeringHost(t, ala))
	}
	receive(t, foreignTFRs, "the TFR after the alert")
	report := receive(t, reports, "the status report at the IP-SM-GW of network A")
	if report.Status != sms.StatusReceivedBySME || report.MessageReference != 5 {
		t.Errorf("status report %+v, want TP-ST 0 for TP-MR 5", report)
	}
	centre.Wait()
	for len(homeQueries) > 0 {
		if msisdn := <-homeQueries; msisdn != ue1 {
			t.Errorf("the HSS of network A was asked about %s", msisdn)
		}
	}
}

// With two DEAs, a TFR whose TFA is slow, as one is while the IP-SM-GW
// of the other network waits for the UE, gets the whole wait through the
// first DEA: the TFA comes back after more than half of it, and the
// second DEA sees no copy. Only a DEA that does not take the TFR sends
// it to the second.
func TestTheTFRWaitsForItsTFAThroughOneDEA(t *testing.T) {
	if err := diameter.LoadDictionary(); err != nil {
		t.Fatal(err)
	}
	if err := sgd.LoadDictionary(); err != nil {
		t.Fatal(err)
	}
	const (
		epcA    = "epc.mnc001.mcc001.3gppnetwork.org"
		domainB = "ims.mnc002.mcc001.3gppnetwork.org"
		ipsmgwB = "ipsmgw." + domainB
		// tfaWait stands for scAnswerTimeout, which the test does not wait
		// for; the first DEA answers after 70% of it.
		tfaWait = 2 * time.Second
	)
	// dea stands in for a DEA and the IP-SM-GW behind it: it answers each
	// TFR after delay, and hands the test what it got.
	dea := func(host string, delay time.Duration) (*diameter.Server, chan *diam.Message) {
		seen := make(chan *diam.Message, 4)
		var node *diameter.Node
		node, server := stubNode(t, host, epcA, []uint32{diameter.ApplicationIDRelay}, func(req *diam.Message) *diam.Message {
			seen <- req
			time.Sleep(delay)
			return sgd.MTForwardShortMessageAnswer{Result: diameter.Base(diameter.DiameterSuccess)}.Message(req, node.Identity())
		}, true)
		return server, seen
	}
	slowServer, slowSeen := dea("dea-1."+epcA, tfaWait*7/10)
	otherServer, otherSeen := dea("dea-2."+epcA, 0)

	scNode, _ := stubNode(t, "sc."+domain, domain, []uint32{sgd.ApplicationIDS6c, sgd.ApplicationIDSGd},
		func(*diam.Message) *diam.Message { return nil }, false)
	down := connect(t, scNode, freeAddress(t), "dea-0."+epcA)
	first := connect(t, scNode, slowServer.Addr(), "dea-1."+epcA)
	second := connect(t, scNode, otherServer.Addr(), "dea-2."+epcA)
	group, err := diameter.NewPeerGroup(metrics.NewRegistry(), string(config.RoleSC), down, first, second)
	if err != nil {
		t.Fatal(err)
	}
	until(t, "the connections to the two DEAs to open", func() bool { return first.Available() && second.Available() })

	client := sgd.NewSGdClient(scNode, throughDEA{group}, tfaWait)
	tfa, err := client.MTForwardShortMessage(t.Context(), sgd.MTForwardShortMessageRequest{
		Header:   diameter.Header{DestinationHost: ipsmgwB, DestinationRealm: domainB},
		UserName: "0010200000000017f", SCAddress: "12025550100", SMRPUI: []byte{0x04}})
	if err != nil || !tfa.Result.Success() {
		t.Fatalf("TFA = %+v, %v, want the success of the slow DEA", tfa, err)
	}
	if got := receive(t, slowSeen, "the TFR at the first DEA"); got.Header.CommandFlags&diam.RetransmittedFlag != 0 {
		t.Error("the TFR went out with the T flag")
	}
	select {
	case m := <-otherSeen:
		t.Errorf("the second DEA got a copy of the TFR: %v", m.Header)
	default:
	}
}
