package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/avp"
	"github.com/fiorix/go-diameter/v4/diam/datatype"
	"github.com/fiorix/go-diameter/v4/diam/dict"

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
  external_listen: %s
  routes:
    - {realm: %s, applications: [s6c], peers: [%s]}
`, domain, deaHost, epcRealm, freeAddress(t), hssServer.Addr(), hssHost, freeAddressOn(t, "127.0.0.2"), epcRealm, hssHost)))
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
	internal, external := deaSides(cfg.Diameter.Peers, net.DefaultResolver.LookupNetIP, timers.Answer)
	server, err := node.ListenAdmitting(cfg.Diameter.Listen, internal)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Stop)
	outside, err := node.ListenAdmitting(cfg.DEA.ExternalListen, external)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(outside.Stop)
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
	relay, err := startDEA(*cfg.DEA, node, peers, []*diameter.Server{server, outside}, registry, quiet())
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

// freeAddressOn is freeAddress on another address of the loopback
// network, for a node that listens on two sides.
func freeAddressOn(t *testing.T, address string) string {
	t.Helper()
	l, err := net.Listen("tcp", net.JoinHostPort(address, "0"))
	if err != nil {
		t.Skipf("no address %s to listen on: %v", address, err)
	}
	defer l.Close()
	return l.Addr().String()
}

// The two sides of the DEA take the peers of their own side alone. The
// external side takes a DEA of another network of the configuration,
// by its Origin-Host, from an address of the name of its address; the
// internal side takes every other node, and not those DEAs.
func TestTheSidesOfTheDEATakeTheirOwnPeers(t *testing.T) {
	const deaB = "dea.epc.mnc002.mcc001.3gppnetwork.org"
	peers := []config.Peer{
		{PeerConfig: diameter.PeerConfig{Address: "hss.ims.mnc001.mcc001.3gppnetwork.org:3868", OriginHost: "hss." + domain}, Kind: config.PeerHSS},
		{PeerConfig: diameter.PeerConfig{Address: "dea.nni.mnc002.example.net:3868", OriginHost: deaB}, Kind: config.PeerDEA},
		// A second instance of DEA-B, at an address of its own.
		{PeerConfig: diameter.PeerConfig{Address: "172.28.2.23:3868", OriginHost: deaB}, Kind: config.PeerDEA},
	}
	var looked []string
	lookup := func(_ context.Context, network, host string) ([]netip.Addr, error) {
		looked = append(looked, host)
		if network != "ip" || host != "dea.nni.mnc002.example.net" {
			return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
		}
		return []netip.Addr{netip.MustParseAddr("::ffff:172.28.2.22")}, nil
	}
	internal, external := deaSides(peers, lookup, time.Second)
	from := func(host, address string) diameter.Candidate {
		return diameter.Candidate{OriginHost: host, Source: netip.MustParseAddr(address)}
	}
	for _, tt := range []struct {
		name   string
		admit  diameter.Admission
		peer   diameter.Candidate
		refuse string
	}{
		{"DEA-B on the external side", external, from(deaB, "172.28.2.22"), ""},
		{"DEA-B by another case", external, from("DEA.epc.mnc002.mcc001.3gppnetwork.org", "172.28.2.22"), ""},
		{"the second instance of DEA-B", external, from(deaB, "172.28.2.23"), ""},
		{"a host of no agreement", external, from("dea.epc.mnc099.mcc001.3gppnetwork.org", "172.28.2.99"), "that of no DEA of another network"},
		{"a node of the network from the link", external, from("sc."+domain, "172.28.2.99"), "that of no DEA of another network"},
		{"the HSS of the network from the link", external, from("hss."+domain, "172.28.2.99"), "that of no DEA of another network"},
		{"the name of DEA-B from another host", external, from(deaB, "172.28.2.99"), "172.28.2.99, which is no address of dea.nni.mnc002.example.net, 172.28.2.23"},
		{"the SC on the internal side", internal, from("sc."+domain, "172.28.0.71"), ""},
		{"DEA-B on the internal side", internal, from(deaB, "172.28.0.71"), "that of a DEA of another network"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.admit(tt.peer)
			switch {
			case tt.refuse == "" && err != nil:
				t.Errorf("refused: %v", err)
			case tt.refuse != "" && err == nil:
				t.Error("taken, want it refused")
			case tt.refuse != "" && !strings.Contains(err.Error(), tt.refuse):
				t.Errorf("refused because %v, want it to say %q", err, tt.refuse)
			}
		})
	}
	if slices.Contains(looked, "172.28.2.23") || slices.Contains(looked, "hss.ims.mnc001.mcc001.3gppnetwork.org") {
		t.Errorf("looked up %v: an address needs no lookup, and the HSS is no DEA of another network", looked)
	}

	failing := func(context.Context, string, string) ([]netip.Addr, error) {
		return nil, errors.New("server misbehaving")
	}
	_, external = deaSides(peers[:2], failing, time.Second)
	if err := external(from(deaB, "172.28.2.22")); err == nil || !strings.Contains(err.Error(), "server misbehaving") {
		t.Errorf("with DNS failing, the external side says %v, want it refused with the reason", err)
	}
	// A name that does not resolve leaves the other addresses of the
	// partner to be tried.
	_, external = deaSides(peers, failing, time.Second)
	if err := external(from(deaB, "172.28.2.23")); err != nil {
		t.Errorf("with DNS failing for the first address, the second instance of DEA-B is refused: %v", err)
	}
	if err := external(from(deaB, "172.28.2.99")); err == nil || !strings.Contains(err.Error(), "server misbehaving") ||
		!strings.Contains(err.Error(), "which is no address of 172.28.2.23") {
		t.Errorf("from another host with DNS failing, the external side says %v, want both reasons", err)
	}
}

// On the external side of a DEA, wired as run wires it, a CER from an
// Origin-Host that is no DEA of another network gets
// DIAMETER_UNKNOWN_PEER and the connection closes, and so does a CER of
// the DEA of the other network on the internal side. That DEA, from its
// address, opens its connection on the external side.
func TestTheDEARefusesUnknownPeersOnTheLink(t *testing.T) {
	if err := diameter.LoadDictionary(); err != nil {
		t.Fatal(err)
	}
	const (
		deaA = "dea.epc.mnc001.mcc001.3gppnetwork.org"
		deaB = "dea.epc.mnc002.mcc001.3gppnetwork.org"
	)
	timers := diameter.Timers{Watchdog: 2 * time.Second, Reconnect: 100 * time.Millisecond, Answer: 2 * time.Second}
	cfg, err := config.Parse(strings.NewReader(fmt.Sprintf(`
node: dea-a
roles: [dea]
home_domain: %s
diameter:
  origin_host: %s
  origin_realm: epc.mnc001.mcc001.3gppnetwork.org
  listen: %s
  peers:
    - {address: "127.0.0.1:3868", origin_host: %s, kind: dea}
dea:
  external_listen: %s
  default_route: {peers: [%s]}
`, domain, deaA, freeAddress(t), deaB, freeAddressOn(t, "127.0.0.2"), deaB)))
	if err != nil {
		t.Fatal(err)
	}
	node := diameter.NewNode(cfg.Diameter.Identity, diameterApplications(cfg), timers, quiet())
	internal, external := deaSides(cfg.Diameter.Peers, net.DefaultResolver.LookupNetIP, timers.Answer)
	inside, err := node.ListenAdmitting(cfg.Diameter.Listen, internal)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(inside.Stop)
	outside, err := node.ListenAdmitting(cfg.DEA.ExternalListen, external)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(outside.Stop)

	// exchange sends a CER of host to address from the loopback address
	// source, and gives the Result-Code of the CEA and whether the DEA
	// closed the connection after it.
	exchange := func(address, source, host string) (code uint32, closed bool) {
		t.Helper()
		dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(source)}, Timeout: 5 * time.Second}
		conn, err := dialer.Dial("tcp", address)
		if err != nil {
			t.Skipf("cannot connect from %s: %v", source, err)
		}
		defer conn.Close()
		cer := diam.NewRequest(diam.CapabilitiesExchange, 0, dict.Default)
		cer.NewAVP(avp.OriginHost, avp.Mbit, 0, datatype.DiameterIdentity(host))
		cer.NewAVP(avp.OriginRealm, avp.Mbit, 0, datatype.DiameterIdentity("epc.mnc099.mcc001.3gppnetwork.org"))
		cer.NewAVP(avp.HostIPAddress, avp.Mbit, 0, datatype.Address(net.ParseIP(source)))
		cer.NewAVP(avp.VendorID, avp.Mbit, 0, datatype.Unsigned32(0))
		cer.NewAVP(avp.ProductName, 0, 0, datatype.UTF8String("test"))
		cer.NewAVP(avp.AuthApplicationID, avp.Mbit, 0, datatype.Unsigned32(diameter.ApplicationIDRelay))
		if _, err := cer.WriteTo(conn); err != nil {
			t.Fatal(err)
		}
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		cea, err := diam.ReadMessage(conn, dict.Default)
		if err != nil {
			t.Fatalf("no CEA to the CER of %s from %s: %v", host, source, err)
		}
		code = result(t, cea)
		_, err = diam.ReadMessage(conn, dict.Default)
		return code, errors.Is(err, io.EOF)
	}
	for _, tt := range []struct {
		name, address, source, host string
		want                        uint32
	}{
		{"a DEA of no agreement on the link", outside.Addr(), "127.0.0.3", "dea.epc.mnc099.mcc001.3gppnetwork.org", diameter.DiameterUnknownPeer},
		{"the name of a node of the network on the link", outside.Addr(), "127.0.0.3", "sc." + domain, diameter.DiameterUnknownPeer},
		{"the name of DEA-B from another address", outside.Addr(), "127.0.0.3", deaB, diameter.DiameterUnknownPeer},
		{"the name of DEA-B on the internal side", inside.Addr(), "127.0.0.1", deaB, diameter.DiameterUnknownPeer},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code, closed := exchange(tt.address, tt.source, tt.host)
			if code != tt.want || !closed {
				t.Errorf("Result-Code %d, connection closed %v; want %d and the connection closed", code, closed, tt.want)
			}
		})
	}

	partner := diameter.NewNode(diameter.Identity{OriginHost: deaB, OriginRealm: "epc.mnc002.mcc001.3gppnetwork.org"},
		[]uint32{diameter.ApplicationIDRelay}, timers, quiet())
	toDEA := partner.Connect(diameter.PeerConfig{Address: outside.Addr(), OriginHost: deaA})
	t.Cleanup(toDEA.Stop)
	until(t, "DEA-B to open its connection on the external side, from the address of its configuration", toDEA.Available)
}
