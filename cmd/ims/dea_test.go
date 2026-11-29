package main

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/avp"
	"github.com/fiorix/go-diameter/v4/diam/datatype"

	"github.com/yuu-biz/ims-practice/internal/config"
	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/metrics"
	"github.com/yuu-biz/ims-practice/internal/sgd"
)

// The DEA holds the TFR it has sent on for longer than the SC waits for
// the TFA, so that an SC never gets an error from a DEA for a TFA that
// is still on its way.
func TestTheDEAWaitsLongerThanTheSC(t *testing.T) {
	if deaAnswerTimeout <= scAnswerTimeout {
		t.Errorf("the DEA waits %v, the SC %v: the DEA would answer the SC before the TFA comes", deaAnswerTimeout, scAnswerTimeout)
	}
}

// A node of the dea role, wired as run wires it from its configuration,
// advertises the Relay Application Id alone and sends a routing info
// query of an SC to the HSS that the route of the realm names. The HSS
// gets it with the Route-Record of the SC, and the SC the answer of the
// HSS; the relay counts both under the dea role. Before the relay is
// made, a request is answered DIAMETER_UNABLE_TO_DELIVER.
func TestTheDEARelaysAsItsConfigurationSays(t *testing.T) {
	if err := diameter.LoadDictionary(); err != nil {
		t.Fatal(err)
	}
	if err := sgd.LoadDictionary(); err != nil {
		t.Fatal(err)
	}
	const (
		epcRealm = "epc.mnc001.mcc001.3gppnetwork.org"
		deaHost  = "dea." + epcRealm
		hssHost  = "hss." + domain
		scHost   = "sc." + domain
	)
	timers := diameter.Timers{Watchdog: 2 * time.Second, Reconnect: 100 * time.Millisecond, Answer: 2 * time.Second}

	hssNode := diameter.NewNode(diameter.Identity{OriginHost: hssHost, OriginRealm: domain},
		[]uint32{sgd.ApplicationIDS6c}, timers, quiet())
	queries := make(chan *diam.Message, 1)
	hssNode.Handle(func(req *diam.Message) *diam.Message {
		queries <- req
		ans := diameter.NewAnswer(req)
		ans.NewAVP(avp.ResultCode, avp.Mbit, 0, datatype.Unsigned32(diameter.DiameterSuccess))
		hssNode.Identity().AddOrigin(ans)
		return ans
	})
	hssServer, err := hssNode.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(hssServer.Stop)

	cfg, err := config.Parse(strings.NewReader(fmt.Sprintf(`
node: dea
roles: [dea]
home_domain: %s
diameter:
  origin_host: %s
  origin_realm: %s
  listen: %s
  peers:
    - {address: %q, origin_host: %s, kind: hss}
dea:
  routes:
    - {realm: %s, applications: [s6c], peers: [%s]}
`, domain, deaHost, epcRealm, freeAddress(t), hssServer.Addr(), hssHost, epcRealm, hssHost)))
	if err != nil {
		t.Fatal(err)
	}
	applications := diameterApplications(cfg)
	if !slices.Equal(applications, []uint32{diameter.ApplicationIDRelay}) {
		t.Fatalf("the node of the dea role advertises %v, want the Relay Application Id alone", applications)
	}
	node := diameter.NewNode(cfg.Diameter.Identity, applications, timers, quiet())
	var deaRole atomic.Pointer[diameter.Relay]
	node.Handle(relayHandler(node, &deaRole))
	server, err := node.Listen(cfg.Diameter.Listen)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Stop)
	var peers []*diameter.Peer
	for _, p := range cfg.Diameter.Peers {
		peer := node.Connect(p.PeerConfig)
		t.Cleanup(peer.Stop)
		peers = append(peers, peer)
	}

	scNode := diameter.NewNode(diameter.Identity{OriginHost: scHost, OriginRealm: domain},
		[]uint32{sgd.ApplicationIDS6c, sgd.ApplicationIDSGd}, timers, quiet())
	toDEA := scNode.Connect(diameter.PeerConfig{Address: server.Addr(), OriginHost: deaHost})
	t.Cleanup(toDEA.Stop)
	until(t, "the connections of the DEA to open", func() bool { return toDEA.Available() && peers[0].Available() })
	query := func() *diam.Message {
		t.Helper()
		srr := sgd.SendRoutingInfoForSMRequest{Header: diameter.NewHeader(scNode, "", epcRealm),
			MSISDN: "12025550151", SCAddress: "12025550100"}.Message()
		answer, err := toDEA.Request(t.Context(), srr)
		if err != nil {
			t.Fatal(err)
		}
		return answer
	}

	if got := result(t, query()); got != diameter.DiameterUnableToDeliver {
		t.Errorf("before the relay is made: result %d, want DIAMETER_UNABLE_TO_DELIVER", got)
	}
	registry := metrics.NewRegistry()
	relay, err := startDEA(*cfg.DEA, node, peers, []*diameter.Server{server}, registry, quiet())
	if err != nil {
		t.Fatal(err)
	}
	deaRole.Store(relay)

	answer := query()
	if got := result(t, answer); got != diameter.DiameterSuccess || answeringHost(t, answer) != hssHost {
		t.Errorf("result %d from %s, want the HSS's success", got, answeringHost(t, answer))
	}
	select {
	case got := <-queries:
		a, err := got.FindAVP(avp.RouteRecord, 0)
		if err != nil || string(a.Data.(datatype.DiameterIdentity)) != scHost {
			t.Errorf("the HSS got the query without the Route-Record of the SC: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the HSS got no query")
	}
	var text bytes.Buffer
	if err := registry.WriteText(&text); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		`ims_diameter_requests_total{role="dea",direction="received",command="SRR"} 1`,
		`ims_diameter_answers_total{role="dea",direction="sent",command="SRR",result="DIAMETER_SUCCESS"} 1`,
	} {
		if !strings.Contains(text.String(), line) {
			t.Errorf("no %s in the metrics of the node:\n%s", line, text.String())
		}
	}
}
