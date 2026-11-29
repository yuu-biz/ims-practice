package hss

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/avp"

	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/sgd"
)

// The names of the home network of the test HSS, beside realm, and of
// another network, MNC 002 of the same MCC.
const (
	// epcRealm is the realm of TS 23.003 19.2 of the home network, which
	// the HSS processes beside realm.
	epcRealm = "epc.mnc001.mcc001.3gppnetwork.org"
	// deaHost is the Diameter Edge Agent of the home network.
	deaHost = "dea." + epcRealm

	otherIMS     = "ims.mnc002.mcc001.3gppnetwork.org"
	otherEPC     = "epc.mnc002.mcc001.3gppnetwork.org"
	otherDEAHost = "dea." + otherEPC
	// otherSCAddress is the number of the service centre of the other
	// network, a fictitious one, and otherSCHost its Diameter identity.
	otherSCAddress = "12025550150"
	otherSCHost    = "sc." + otherIMS
)

// testTimers are the Diameter timers of the nodes of these tests.
var testTimers = diameter.Timers{Watchdog: time.Minute, Reconnect: 50 * time.Millisecond, Answer: 2 * time.Second}

// RFC 6733 6.1.4: the HSS processes the requests for the realms of the
// home network, the home network domain and the realm of TS 23.003 19.2
// that a node of another network names (TS 29.338 5.3.1.1.2). A request
// for a realm of another network, or for another host, is not for the
// HSS, which is no agent. It answers the first DIAMETER_REALM_NOT_SERVED,
// for a realm it does not recognize, and the second
// DIAMETER_UNABLE_TO_DELIVER (RFC 6733 6.1, 7.1.3).
func TestRequestsForTheRealmsOfTheHomeNetwork(t *testing.T) {
	n := newS6cNetwork(t)
	srr := func(host, destinationRealm string) *diam.Message {
		return n.requestFromSC(t, sgd.SendRoutingInfoForSMRequest{
			Header:            diameter.NewHeader(n.scNode, host, destinationRealm),
			MSISDN:            msisdnA,
			SupportedFeatures: sgd.SMSFSupport,
			SCAddress:         scAddress,
		}.Message())
	}

	for _, destinationRealm := range []string{realm, epcRealm, "EPC.MNC001.MCC001.3GPPNETWORK.ORG"} {
		a, err := sgd.ParseSendRoutingInfoForSMAnswer(srr("", destinationRealm))
		if err != nil || a.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) {
			t.Errorf("SRR for %s: SRA = %v, %v, want DIAMETER_ERROR_ABSENT_USER from the HSS", destinationRealm, a.Result, err)
		}
	}
	if u := n.subscriber(t); !slices.Equal(u.MessageWaitingData, []string{scAddress}) {
		t.Errorf("message waiting data = %v, want the SC address", u.MessageWaitingData)
	}

	for _, c := range []struct {
		what, host, realm string
		want              uint32
	}{
		{"a realm of another network", "", otherEPC, diameter.DiameterRealmNotServed},
		{"another HSS", "hss-2." + realm, realm, diameter.DiameterUnableToDeliver},
		{"another HSS in a realm of another network", "hss." + otherEPC, otherEPC, diameter.DiameterUnableToDeliver},
	} {
		answer := srr(c.host, c.realm)
		a, err := sgd.ParseSendRoutingInfoForSMAnswer(answer)
		if err != nil || a.Result != diameter.Base(c.want) || answer.Header.CommandFlags&diam.ErrorFlag == 0 {
			t.Errorf("SRR for %s: SRA = %v, %v with flags %#x, want %v with the E bit",
				c.what, a.Result, err, answer.Header.CommandFlags, diameter.Base(c.want))
		}
	}
}

// edgeAgent is a peer that announces the Relay Application Id to the
// HSS, as the DEA of the home network does, and takes the place of the
// network behind it: it answers each ALR that the HSS sends it itself.
type edgeAgent struct {
	node   *diameter.Node
	peer   *diameter.Peer
	alerts chan *diam.Message
}

// connectEdgeAgent connects an edgeAgent to the HSS of n and waits until
// the HSS has it as a DEA.
func connectEdgeAgent(t *testing.T, n s6cNetwork) edgeAgent {
	t.Helper()
	node := diameter.NewNode(diameter.Identity{OriginHost: deaHost, OriginRealm: epcRealm},
		[]uint32{diameter.ApplicationIDRelay}, testTimers, quiet())
	e := edgeAgent{node: node, alerts: make(chan *diam.Message, 8)}
	node.Handle(func(request *diam.Message) *diam.Message {
		e.alerts <- request
		return sgd.AlertServiceCentreAnswer{Result: success}.Message(request, node.Identity())
	})
	e.peer = node.Connect(diameter.PeerConfig{Address: n.server.Addr(), OriginHost: "hss." + realm})
	t.Cleanup(e.peer.Stop)
	waitForRelays(t, n.hss, n.server, deaHost)
	return e
}

// waitForRelays waits until the DEAs that h is connected to over server
// are hosts.
func waitForRelays(t *testing.T, h *HSS, server *diameter.Server, hosts ...string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !slices.Equal(h.relays(server), hosts) {
		if time.Now().After(deadline) {
			t.Fatalf("the HSS is connected to the DEAs %v, want %v", h.relays(server), hosts)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// srrFromOtherNetwork is the routing info query of the service centre of
// the other network for the user, as the DEA hands it to the HSS: from
// the SC, for the realm of TS 23.003 19.2 of the home network, and with
// no Destination-Host (TS 29.338 5.3.1.1.2).
func srrFromOtherNetwork(t *testing.T, e edgeAgent) sgd.SendRoutingInfoForSMAnswer {
	t.Helper()
	request := sgd.SendRoutingInfoForSMRequest{
		Header: diameter.Header{SessionID: e.node.NewSessionID(), OriginHost: otherSCHost, OriginRealm: otherIMS,
			DestinationRealm: epcRealm},
		MSISDN:            msisdnA,
		SupportedFeatures: sgd.SMSFSupport,
		SCAddress:         otherSCAddress,
	}.Message()
	answer, err := e.peer.Request(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	a, err := sgd.ParseSendRoutingInfoForSMAnswer(answer)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// TS 29.338 5.3.1.2: the alert names the service centre of the message
// waiting data in Destination-Host and Destination-Realm. For a service
// centre of another network, the HSS sends it to the DEA of the home
// network, over the connection that the DEA opened, and the DEA relays
// it there (GSMA IR.88 3.1.3.2). The service centre of the home network,
// which is connected to the HSS too, gets none.
func TestAlertToAServiceCentreOfAnotherNetworkGoesThroughTheDEA(t *testing.T) {
	n := newS6cNetwork(t)
	e := connectEdgeAgent(t, n)
	if a := srrFromOtherNetwork(t, e); a.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) {
		t.Fatalf("SRA = %v, want DIAMETER_ERROR_ABSENT_USER", a.Result)
	}

	n.register(t)
	var request *diam.Message
	select {
	case request = <-e.alerts:
	case <-time.After(5 * time.Second):
		t.Fatal("no ALR reached the DEA")
	}
	alr, err := sgd.ParseAlertServiceCentreRequest(request)
	if err != nil {
		t.Fatal(err)
	}
	if alr.SCAddress != otherSCAddress || alr.UserIdentifier.MSISDN != msisdnA ||
		alr.DestinationHost != otherSCHost || alr.DestinationRealm != otherIMS {
		t.Errorf("ALR = %+v, want SC-Address %s and MSISDN %s for %s of %s",
			alr, otherSCAddress, msisdnA, otherSCHost, otherIMS)
	}
	n.waitForSubscriber(t, "after the alert", func(u Subscriber) bool {
		return len(u.MessageWaitingData) == 0 && !u.UNRI
	})
	n.noAlert(t)
}

// Without a DEA connected to this HSS instance, no alert reaches a
// service centre of another network. The address stays in the message
// waiting data, so the next return of the user alerts it once a DEA is
// connected.
func TestAlertToAServiceCentreOfAnotherNetworkWaitsForADEA(t *testing.T) {
	n := newS6cNetwork(t)
	e := connectEdgeAgent(t, n)
	if a := srrFromOtherNetwork(t, e); a.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) {
		t.Fatalf("SRA = %v, want DIAMETER_ERROR_ABSENT_USER", a.Result)
	}
	e.peer.Stop()
	waitForRelays(t, n.hss, n.server)

	n.register(t)
	// The alert runs in the background; Close waits for it to end.
	n.hss.Close()
	if u := n.subscriber(t); !slices.Equal(u.MessageWaitingData, []string{otherSCAddress}) {
		t.Errorf("message waiting data = %v, want the address of the service centre of the other network", u.MessageWaitingData)
	}
	n.noAlert(t)
}

// startRelay starts a relay agent of identity, which routes by table,
// listens when listen is set, and connects to peers.
func startRelay(t *testing.T, identity diameter.Identity, table diameter.RoutingTable, listen bool,
	peers ...diameter.PeerConfig) (*diameter.Server, []*diameter.Peer) {
	t.Helper()
	node := diameter.NewNode(identity, []uint32{diameter.ApplicationIDRelay}, testTimers, quiet())
	var relay atomic.Pointer[diameter.Relay]
	node.Handle(func(request *diam.Message) *diam.Message {
		if r := relay.Load(); r != nil {
			return r.Handle(request)
		}
		return diameter.ProtocolErrorAnswer(node.Identity(), request, diameter.DiameterUnableToDeliver)
	})
	var server *diameter.Server
	var servers []*diameter.Server
	if listen {
		var err error
		if server, err = node.Listen("127.0.0.1:0"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(server.Stop)
		servers = append(servers, server)
	}
	var connected []*diameter.Peer
	for _, p := range peers {
		peer := node.Connect(p)
		t.Cleanup(peer.Stop)
		connected = append(connected, peer)
	}
	r, err := diameter.NewRelay(node, table, connected, servers, 5*time.Second, nil, quiet())
	if err != nil {
		t.Fatal(err)
	}
	relay.Store(r)
	return server, connected
}

// waitFor waits until done reports true, and fails with what otherwise.
func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("waited for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The two networks with a DEA each, as RFC 6733 2.8.1 relays: the
// service centre of the other network asks the HSS for the user over
// its DEA and the DEA of the home network, which routes the realm of TS
// 23.003 19.2 of the home network to the HSS. The user is absent, so
// the HSS keeps the address; when the user comes back, the alert goes
// back the same way, the DEA of the home network routing it by the
// realm of the other network, and the DEA of that network by the
// Destination-Host of the service centre, which is connected to it
// (6.1.5).
func TestAlertReachesAServiceCentreOfAnotherNetworkThroughTheDEAs(t *testing.T) {
	n := newS6cNetwork(t)

	otherServer, _ := startRelay(t, diameter.Identity{OriginHost: otherDEAHost, OriginRealm: otherEPC},
		diameter.RoutingTable{Routes: []diameter.Route{
			{Realm: epcRealm, Peers: []string{deaHost}},
			{Realm: realm, Peers: []string{deaHost}},
			{Realm: otherIMS, Applications: []uint32{sgd.ApplicationIDS6c}},
		}}, true)
	_, deaPeers := startRelay(t, diameter.Identity{OriginHost: deaHost, OriginRealm: epcRealm},
		diameter.RoutingTable{Routes: []diameter.Route{
			{Realm: otherIMS, Peers: []string{otherDEAHost}},
			{Realm: otherEPC, Peers: []string{otherDEAHost}},
			{Realm: epcRealm, Applications: []uint32{sgd.ApplicationIDS6c}, Peers: []string{"hss." + realm}},
		}}, false,
		diameter.PeerConfig{Address: n.server.Addr(), OriginHost: "hss." + realm},
		diameter.PeerConfig{Address: otherServer.Addr(), OriginHost: otherDEAHost})

	scNode := diameter.NewNode(diameter.Identity{OriginHost: otherSCHost, OriginRealm: otherIMS},
		[]uint32{sgd.ApplicationIDS6c}, testTimers, quiet())
	alerts := make(chan *diam.Message, 8)
	scNode.Handle(func(request *diam.Message) *diam.Message {
		alerts <- request
		return sgd.AlertServiceCentreAnswer{Result: success}.Message(request, scNode.Identity())
	})
	sc := scNode.Connect(diameter.PeerConfig{Address: otherServer.Addr(), OriginHost: otherDEAHost})
	t.Cleanup(sc.Stop)

	waitForRelays(t, n.hss, n.server, deaHost)
	waitFor(t, "the connections of the DEA of the home network", func() bool {
		return !slices.ContainsFunc(deaPeers, func(p *diameter.Peer) bool { return !p.Available() })
	})
	waitFor(t, "the DEA and the SC at the DEA of the other network", func() bool {
		return slices.Equal(otherServer.Hosts(epcRealm, diameter.ApplicationIDRelay), []string{deaHost}) &&
			slices.Equal(otherServer.Hosts(otherIMS, sgd.ApplicationIDS6c), []string{otherSCHost})
	})

	var answer *diam.Message
	err := diameter.ErrPeerUnavailable
	for deadline := time.Now().Add(5 * time.Second); errors.Is(err, diameter.ErrPeerUnavailable) && time.Now().Before(deadline); {
		answer, err = sc.Request(context.Background(), sgd.SendRoutingInfoForSMRequest{
			Header:            diameter.NewHeader(scNode, "", epcRealm),
			MSISDN:            msisdnA,
			SupportedFeatures: sgd.SMSFSupport,
			SCAddress:         otherSCAddress,
		}.Message())
		if errors.Is(err, diameter.ErrPeerUnavailable) {
			time.Sleep(10 * time.Millisecond)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	if a, err := sgd.ParseSendRoutingInfoForSMAnswer(answer); err != nil || a.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) {
		t.Fatalf("SRA = %v, %v, want DIAMETER_ERROR_ABSENT_USER from the HSS", a.Result, err)
	}
	if origin := identityOf(answer, avp.OriginHost); origin != "hss."+realm {
		t.Errorf("SRA from %q, want the HSS", origin)
	}

	n.register(t)
	var request *diam.Message
	select {
	case request = <-alerts:
	case <-time.After(5 * time.Second):
		t.Fatal("no ALR reached the service centre of the other network")
	}
	alr, err := sgd.ParseAlertServiceCentreRequest(request)
	if err != nil {
		t.Fatal(err)
	}
	if alr.SCAddress != otherSCAddress || alr.UserIdentifier.MSISDN != msisdnA ||
		alr.OriginHost != "hss."+realm || alr.DestinationHost != otherSCHost || alr.DestinationRealm != otherIMS {
		t.Errorf("ALR = %+v, want one of the HSS for %s of %s", alr, otherSCHost, otherIMS)
	}
	// Each relay names the peer that the alert came from (RFC 6733 6.1.9).
	if got, want := routeRecords(request), []string{"hss." + realm, deaHost}; !slices.Equal(got, want) {
		t.Errorf("Route-Records = %v, want %v", got, want)
	}
	waitFor(t, "the address to leave the message waiting data", func() bool {
		u, ok, err := n.hss.store.Subscriber(context.Background(), impi)
		return err == nil && ok && len(u.MessageWaitingData) == 0
	})
}
