package diameter

import (
	"bytes"
	"encoding/binary"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/avp"
	"github.com/fiorix/go-diameter/v4/diam/datatype"
	"github.com/fiorix/go-diameter/v4/diam/dict"

	"github.com/yuu-biz/ims-practice/internal/metrics"
)

// applicationIDS6c is S6c (TS 29.338 7.1.3), which the dictionary of
// this package does not hold: package sgd adds it, and this package
// cannot import that one.
const applicationIDS6c uint32 = 16777312

// applicationIDCreditControl is Diameter Credit-Control (RFC 4006 1.3),
// which the default dictionary of go-diameter holds, so that the AVPs of
// its messages decode by the dictionary here.
const applicationIDCreditControl uint32 = 4

// relayedRequest is a request of application as an SMS-GMSC sends it to
// another network: the routing AVPs, a Route-Record of an agent it has
// passed, and two AVPs that no dictionary has, one of 3GPP whose data
// needs padding and one of no vendor.
func relayedRequest(application uint32) *diam.Message {
	m := diam.NewMessage(8388647, diam.RequestFlag|diam.ProxiableFlag, application, 0x11, 0x22, dict.Default)
	m.NewAVP(avp.SessionID, avp.Mbit, 0, datatype.UTF8String("sc."+realm+";1;2"))
	m.NewAVP(avp.AuthSessionState, avp.Mbit, 0, datatype.Enumerated(AuthSessionStateNoStateMaintained))
	m.NewAVP(avp.OriginHost, avp.Mbit, 0, datatype.DiameterIdentity("sc."+realm))
	m.NewAVP(avp.OriginRealm, avp.Mbit, 0, datatype.DiameterIdentity(realm))
	m.NewAVP(avp.DestinationHost, avp.Mbit, 0, datatype.DiameterIdentity("hss.other.example"))
	m.NewAVP(avp.DestinationRealm, avp.Mbit, 0, datatype.DiameterIdentity("other.example"))
	m.NewAVP(64999, avp.Mbit|avp.Vbit, VendorID3GPP, datatype.OctetString("odd"))
	m.NewAVP(64998, 0, 0, datatype.OctetString("none of a vendor"))
	m.NewAVP(avp.RouteRecord, avp.Mbit, 0, datatype.DiameterIdentity("agent."+realm))
	return m
}

func serialized(t *testing.T, m *diam.Message) []byte {
	t.Helper()
	b, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// withMalformedAVP is the message of wire with an Auth-Session-State of
// five octets after its AVPs, where the type of the AVP, Enumerated,
// has four (RFC 6733 4.2, 8.11). The dictionary knows the AVP, so it
// cannot decode it.
func withMalformedAVP(wire []byte) []byte {
	malformed := make([]byte, 16) // 8 octets of header, 5 of data, 3 of padding
	binary.BigEndian.PutUint32(malformed, avp.AuthSessionState)
	malformed[4] = avp.Mbit
	malformed[7] = 13
	out := append(bytes.Clone(wire), malformed...)
	length := uint32(len(out))
	out[1], out[2], out[3] = byte(length>>16), byte(length>>8), byte(length)
	return out
}

// The dictionary of a node holds the applications of its roles, and a
// relay agent relays the requests of every application (RFC 6733 2.4).
// go-diameter reads the AVPs of an application that the dictionary
// lacks, the base AVPs among them, as datatype.Unknown, with no error,
// and writes each again octet for octet. So a relay reads the routing
// AVPs of such a request, and the copy it sends on is the request as it
// came with a Route-Record after it (6.1.9, 2.7).
func TestARequestOfAnApplicationTheDictionaryLacksIsRelayedAsItCame(t *testing.T) {
	wire := serialized(t, relayedRequest(applicationIDS6c))
	m, err := diam.ReadMessage(bytes.NewReader(wire), dict.Default)
	if err != nil {
		t.Fatalf("reading a request of an application the dictionary lacks: %v", err)
	}
	for _, a := range m.AVP {
		if _, ok := a.Data.(datatype.Unknown); !ok {
			t.Errorf("AVP %d decoded as %T, want the octets that came", a.Code, a.Data)
		}
	}
	if h := destinationHost(m); h != "hss.other.example" {
		t.Errorf("Destination-Host = %q", h)
	}
	if r, ok := routingAVP(m, avp.DestinationRealm); !ok || r != "other.example" {
		t.Errorf("Destination-Realm = %q, %v", r, ok)
	}
	if !RouteRecorded(m, "AGENT."+realm) {
		t.Error("the Route-Record of the agent it passed is not found")
	}

	forwarded := Forwarded(m, "sc."+realm)
	out := serialized(t, forwarded)
	if !bytes.Equal(out[20:len(wire)], wire[20:]) {
		t.Errorf("the AVPs that came changed on the way:\n got %x\nwant %x", out[20:len(wire)], wire[20:])
	}
	record := serialized(t, &diam.Message{Header: &diam.Header{}, AVP: []*diam.AVP{
		diam.NewAVP(avp.RouteRecord, avp.Mbit, 0, datatype.DiameterIdentity("sc."+realm))}})[20:]
	if !bytes.Equal(out[len(wire):], record) {
		t.Errorf("after the AVPs that came: %x, want the Route-Record of the peer %x", out[len(wire):], record)
	}
	if binary.BigEndian.Uint32(out[0:4])&0xffffff != uint32(len(out)) {
		t.Errorf("Message Length %d, the message is %d octets", binary.BigEndian.Uint32(out[0:4])&0xffffff, len(out))
	}
}

// openRawConnection connects to server as a peer named host that serves
// Cx, over a connection that the test writes to itself, and returns it
// once the capabilities exchange is done.
func openRawConnection(t *testing.T, server *Server, host string) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", server.Addr())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	local := Identity{OriginHost: host, OriginRealm: realm}
	cer := capabilitiesExchangeRequest(local, []uint32{ApplicationIDCx}, net.IPv4(127, 0, 0, 1), MessageIDs{HopByHop: 1, EndToEnd: 1})
	if _, err := cer.WriteTo(conn); err != nil {
		t.Fatal(err)
	}
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if cea, err := diam.ReadMessage(conn, dict.Default); err != nil || resultCode(cea) != DiameterSuccess {
		t.Fatalf("CEA %v, %v", cea, err)
	}
	return conn
}

// readApplicationMessage reads from conn until a message other than a
// DWR comes, within five seconds, and answers each DWR on the way.
func readApplicationMessage(t *testing.T, conn net.Conn) (*diam.Message, error) {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		m, err := diam.ReadMessage(conn, dict.Default)
		if err != nil || m.Header.CommandCode != diam.DeviceWatchdog {
			return m, err
		}
		deviceWatchdogAnswer(Identity{OriginHost: "peer." + realm, OriginRealm: realm}, messageIDs(m)).WriteTo(conn)
	}
}

// An AVP that the dictionary has but that does not decode as it says,
// an Auth-Session-State of five octets, makes go-diameter return an
// error with the message it read. The message came whole, so a relay
// agent, which leaves the AVPs that are not for routing to the node
// they are for, takes it and holds the AVP as the octets that came
// (RFC 6733 6.1.9, 2.7). A node of an application takes it for a
// stream it cannot read and closes the connection.
func TestARelayTakesARequestWithAnAVPThatDoesNotDecode(t *testing.T) {
	wire := withMalformedAVP(serialized(t, relayedRequest(applicationIDCreditControl)))
	if _, err := diam.ReadMessage(bytes.NewReader(wire), dict.Default); err == nil {
		t.Fatal("go-diameter decoded the AVP of five octets: the test no longer tells anything")
	}

	relayNode, _ := newRelayNode("dea." + realm)
	seen := make(chan []byte, 1)
	relayNode.Handle(func(req *diam.Message) *diam.Message {
		b, err := req.Serialize()
		if err != nil {
			t.Error(err)
		}
		seen <- b
		return ProtocolErrorAnswer(relayNode.Identity(), req, DiameterUnableToDeliver)
	})
	relayServer, err := relayNode.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(relayServer.Stop)
	conn := openRawConnection(t, relayServer, "sc."+realm)
	if _, err := conn.Write(wire); err != nil {
		t.Fatal(err)
	}
	answer, err := readApplicationMessage(t, conn)
	if err != nil {
		t.Fatalf("the relay answered nothing: %v", err)
	}
	if resultCode(answer) != DiameterUnableToDeliver {
		t.Errorf("answer with Result-Code %d, want the handler's", resultCode(answer))
	}
	select {
	case got := <-seen:
		if !bytes.Equal(got, wire) {
			t.Errorf("the request the handler got is not the one that came:\n got %x\nwant %x", got, wire)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the handler of the relay got no request")
	}

	hssNode, _ := newTestNode(hss, testTimers)
	hssServer, err := hssNode.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(hssServer.Stop)
	conn = openRawConnection(t, hssServer, "sc."+realm)
	if _, err := conn.Write(wire); err != nil {
		t.Fatal(err)
	}
	if m, err := readApplicationMessage(t, conn); err == nil {
		t.Errorf("a node of Cx answered %s, want it to close the connection", commandName(m))
	}
}

// The two networks of the relay tests. Each has a relay at its edge,
// the DEA of GSMA IR.88 3.1.3.2. The SC of network A reaches the nodes
// of network B through both relays: the HSS that the relay of network
// B connects to, and the IP-SM-GW that connects to that relay.
const (
	homeRealm  = realm
	otherRealm = "epc.mnc002.mcc001.3gppnetwork.org"
	otherIMS   = "ims.mnc002.mcc001.3gppnetwork.org"
	scHost     = "sc." + homeRealm
	relayA     = "dea." + homeRealm
	relayB     = "dea." + otherRealm
	otherHSS   = "hss." + otherIMS
	otherGW    = "ipsmgw." + otherIMS
)

// endpoint is a node behind the relays: it hands the test each request
// it gets and answers it with DIAMETER_SUCCESS in its own name.
type endpoint struct {
	node *Node
	seen chan *diam.Message
}

func newEndpoint(host, ownRealm string) endpoint {
	return newAnsweringEndpoint(host, ownRealm, DiameterSuccess, applicationIDS6c)
}

// newAnsweringEndpoint is an endpoint that serves applications and
// answers every request with result. A protocol error, such as
// DIAMETER_TOO_BUSY, goes in an answer with the E bit, as RFC 6733 7.1.3
// has it.
func newAnsweringEndpoint(host, ownRealm string, result uint32, applications ...uint32) endpoint {
	node, _ := newTestNode(host, testTimers)
	e := endpoint{node: NewNode(Identity{OriginHost: host, OriginRealm: ownRealm}, applications, testTimers, node.log),
		seen: make(chan *diam.Message, 8)}
	e.node.Handle(func(req *diam.Message) *diam.Message {
		e.seen <- req
		if result/1000 == 3 {
			return ProtocolErrorAnswer(e.node.Identity(), req, result)
		}
		ans := NewAnswer(req)
		ans.NewAVP(avp.ResultCode, avp.Mbit, 0, datatype.Unsigned32(result))
		e.node.Identity().AddOrigin(ans)
		return ans
	})
	return e
}

// listen has e take connections, until the test ends.
func (e endpoint) listen(t *testing.T) string {
	t.Helper()
	server, err := e.node.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Stop)
	return server.Addr()
}

func (e endpoint) request(t *testing.T) *diam.Message {
	t.Helper()
	select {
	case m := <-e.seen:
		return m
	case <-time.After(5 * time.Second):
		t.Fatalf("%s got no request", e.node.Identity().OriginHost)
		return nil
	}
}

func (e endpoint) nothingSeen(t *testing.T) {
	t.Helper()
	select {
	case m := <-e.seen:
		t.Errorf("%s got a request it should not have, with the Route-Records %v", e.node.Identity().OriginHost, routeRecords(m))
	default:
	}
}

// relayNetworks are the nodes of the two networks, connected.
type relayNetworks struct {
	sc       *Peer // the connection of the SC to the relay of network A
	scNode   *Node
	hss, gw  endpoint
	relayReg *metrics.Registry // the registry of the relay of network A
}

// startRelay starts the relay host with table, which connects to
// peers, and waits until each of those connections is open.
func startRelay(t *testing.T, host string, table RoutingTable, reg *metrics.Registry, peers ...PeerConfig) (*Server, *logBuffer) {
	t.Helper()
	node, logs := newRelayNode(host)
	server, err := node.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Stop)
	var connected []*Peer
	for _, p := range peers {
		peer := node.Connect(p)
		t.Cleanup(peer.Stop)
		connected = append(connected, peer)
	}
	relay, err := NewRelay(node, table, connected, []*Server{server}, time.Second, reg, node.log)
	if err != nil {
		t.Fatal(err)
	}
	node.Handle(relay.Handle)
	for _, p := range connected {
		if p.address != "127.0.0.1:1" {
			waitForLog(t, logs, fields{"msg": "peer state", "peer": p.Host(), "to": "I-Open (OKAY)"})
		}
	}
	return server, logs
}

// startRelayNetworks builds the two networks. The relay of network A
// sends every request for network B, of either of its realms, to the
// relay of network B. That one sends the S6c requests of its EPC realm
// to its HSS, has a route for a realm that sends back to the relay of
// network A, and serves its IMS realm only by the Destination-Host of
// the nodes connected to it (RFC 6733 6.1.5).
func startRelayNetworks(t *testing.T, defaultRoute ...string) relayNetworks {
	t.Helper()
	hssB := newEndpoint(otherHSS, otherIMS)
	hssServer, err := hssB.node.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(hssServer.Stop)

	// The relay of network B names the relay of network A, which starts
	// after it, as a peer it never connects to: the requests it sends back
	// go over the connection that the relay of network A opens.
	serverB, logsB := startRelay(t, relayB, RoutingTable{Routes: []Route{
		{Realm: otherRealm, Applications: []uint32{applicationIDS6c}, Peers: []string{otherHSS}},
		{Realm: "loop.example", Peers: []string{relayA}},
		{Realm: otherIMS, Applications: []uint32{applicationIDS6c}},
	}}, nil, PeerConfig{Address: hssServer.Addr(), OriginHost: otherHSS})

	relayReg := metrics.NewRegistry()
	serverA, logsA := startRelay(t, relayA, RoutingTable{Routes: []Route{
		{Realm: otherRealm, Peers: []string{relayB}},
		{Realm: otherIMS, Peers: []string{relayB}},
		{Realm: "loop.example", Peers: []string{relayB}},
		{Realm: "unreachable.example", Peers: []string{"gone.example"}},
	}, Default: defaultRoute}, relayReg,
		PeerConfig{Address: serverB.Addr(), OriginHost: relayB},
		PeerConfig{Address: "127.0.0.1:1", OriginHost: "gone.example"})
	waitForLog(t, logsB, fields{"msg": "peer state", "peer": relayA, "to": "R-Open (OKAY)"})

	gwB := newEndpoint(otherGW, otherIMS)
	toB := gwB.node.Connect(PeerConfig{Address: serverB.Addr(), OriginHost: relayB})
	t.Cleanup(toB.Stop)
	waitForLog(t, logsB, fields{"msg": "peer state", "peer": otherGW, "to": "R-Open (OKAY)"})

	scNode, scLogs := newTestNode(scHost, testTimers)
	sc := scNode.Connect(PeerConfig{Address: serverA.Addr(), OriginHost: relayA})
	t.Cleanup(sc.Stop)
	waitForLog(t, scLogs, fields{"msg": "peer state", "to": "I-Open (OKAY)"})
	waitForLog(t, logsA, fields{"msg": "peer state", "peer": scHost, "to": "R-Open (OKAY)"})
	return relayNetworks{sc: sc, scNode: scNode, hss: hssB, gw: gwB, relayReg: relayReg}
}

// scRequest is a request of application that the SC sends to realm,
// and to host when it is not empty, with the AVPs of relayedRequest
// that no dictionary has.
func (n relayNetworks) scRequest(application uint32, host, realm string) *diam.Message {
	m := NewRequest(application, 8388647)
	NewHeader(n.scNode, host, realm).AddSessionID(m)
	m.NewAVP(avp.AuthSessionState, avp.Mbit, 0, datatype.Enumerated(AuthSessionStateNoStateMaintained))
	h := NewHeader(n.scNode, host, realm)
	h.AddOrigin(m)
	h.AddDestinationHost(m)
	h.AddDestinationRealm(m)
	m.NewAVP(64999, avp.Mbit|avp.Vbit, VendorID3GPP, datatype.OctetString("odd"))
	m.NewAVP(64998, 0, 0, datatype.OctetString("none of a vendor"))
	return m
}

// send sends request from the SC and returns the answer it gets.
func (n relayNetworks) send(t *testing.T, request *diam.Message) *diam.Message {
	t.Helper()
	answer, err := n.sc.Request(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	return answer
}

// identityOf reads an identity AVP of m whatever its dictionary made of
// it.
func identityOf(m *diam.Message, code uint32) string {
	s, _ := routingAVP(m, code)
	return s
}

func recordedHosts(m *diam.Message) []string {
	var hosts []string
	for _, a := range m.AVP {
		if a.Code == avp.RouteRecord {
			h, _ := diameterIdentityOf(a)
			hosts = append(hosts, h)
		}
	}
	return hosts
}

// A request for the realm of the other network goes through both
// relays, each choosing the next hop by the realm and the application
// (RFC 6733 6.1.6). Each relay appends a Route-Record of the peer it
// got the request from and gives it a Hop-by-Hop Identifier of its own
// connection (6.1.9); the End-to-End Identifier, the Origin-Host and the
// AVPs that no dictionary has reach the HSS as the SC sent them (2.7,
// 6.3). The answer of the HSS comes back the same way with the
// Hop-by-Hop Identifier of each hop restored (6.2.2), and the relay
// counts both.
func TestARelayRoutesByRealmAndApplication(t *testing.T) {
	n := startRelayNetworks(t)
	request := n.scRequest(applicationIDS6c, "", otherRealm)
	sent := serialized(t, request)
	answer := n.send(t, request)

	got := n.hss.request(t)
	if rr := recordedHosts(got); !slices.Equal(rr, []string{scHost, relayA}) {
		t.Errorf("Route-Records at the HSS = %v, want the SC, then the relay of network A", rr)
	}
	if got.Header.EndToEndID != request.Header.EndToEndID {
		t.Errorf("End-to-End Identifier %#x at the HSS, want the SC's %#x", got.Header.EndToEndID, request.Header.EndToEndID)
	}
	if got.Header.HopByHopID == request.Header.HopByHopID {
		t.Error("the HSS got the Hop-by-Hop Identifier of the SC's own hop")
	}
	if o := identityOf(got, avp.OriginHost); o != scHost {
		t.Errorf("Origin-Host at the HSS = %q, want the SC's", o)
	}
	if body := serialized(t, got)[20:len(sent)]; !bytes.Equal(body, sent[20:]) {
		t.Errorf("the AVPs of the SC changed on the way:\n got %x\nwant %x", body, sent[20:])
	}

	if resultCode(answer) != DiameterSuccess || identityOf(answer, avp.OriginHost) != otherHSS {
		t.Errorf("answer from %q with Result-Code %d, want the HSS's success", identityOf(answer, avp.OriginHost), resultCode(answer))
	}
	if answer.Header.HopByHopID != request.Header.HopByHopID || answer.Header.EndToEndID != request.Header.EndToEndID {
		t.Errorf("answer identifiers %#x, %#x, want the request's %#x, %#x", answer.Header.HopByHopID,
			answer.Header.EndToEndID, request.Header.HopByHopID, request.Header.EndToEndID)
	}
	n.gw.nothingSeen(t)
	hasSeries(t, n.relayReg,
		`ims_diameter_requests_total{role="dea",direction="received",command="other"} 1`,
		`ims_diameter_requests_total{role="dea",direction="sent",command="other"} 1`,
		`ims_diameter_answers_total{role="dea",direction="received",command="other",result="DIAMETER_SUCCESS"} 1`,
		`ims_diameter_answers_total{role="dea",direction="sent",command="other",result="DIAMETER_SUCCESS"} 1`)
}

// A request whose Destination-Host is a node connected to the relay goes
// to that node, whatever the routes of its realm say (RFC 6733 6.1.5):
// the IP-SM-GW of network B gets the request that the SC addresses to
// it, which the relay of network A routes on the realm.
func TestARelaySendsARequestToTheConnectedDestinationHost(t *testing.T) {
	n := startRelayNetworks(t)
	answer := n.send(t, n.scRequest(applicationIDS6c, otherGW, otherIMS))
	if identityOf(answer, avp.OriginHost) != otherGW {
		t.Errorf("answer from %q, want the IP-SM-GW that the request named", identityOf(answer, avp.OriginHost))
	}
	if rr := recordedHosts(n.gw.request(t)); !slices.Equal(rr, []string{scHost, relayA}) {
		t.Errorf("Route-Records at the IP-SM-GW = %v", rr)
	}
	n.hss.nothingSeen(t)
}

// The answers of a relay that cannot send a request on (RFC 6733 6.1,
// 7.1.3), and the failure of the next relay, which comes back unchanged
// (6.2.2).
func TestARelayAnswersWhatItCannotRelay(t *testing.T) {
	n := startRelayNetworks(t)
	withRecord := n.scRequest(applicationIDS6c, "", otherRealm)
	withRecord.NewAVP(avp.RouteRecord, avp.Mbit, 0, datatype.DiameterIdentity(relayA))
	withoutRealm := n.scRequest(applicationIDS6c, otherGW, otherIMS)
	withoutRealm.AVP = slices.DeleteFunc(withoutRealm.AVP, func(a *diam.AVP) bool { return a.Code == avp.DestinationRealm })
	withoutRealm.Header.MessageLength = uint32(withoutRealm.Len())
	notProxiable := n.scRequest(applicationIDS6c, "", otherRealm)
	notProxiable.Header.CommandFlags &^= diam.ProxiableFlag
	tests := []struct {
		name    string
		request *diam.Message
		from    string
		want    uint32
	}{
		// 6.1.3: the relay finds its own identity in a Route-Record.
		{"a request that has passed the relay", withRecord, relayA, DiameterLoopDetected},
		// 6.1.7: the one route of the relay of network B leads back to the
		// relay of network A, which the request has passed.
		{"a route back to a relay the request has passed", n.scRequest(applicationIDS6c, "", "loop.example"), relayB, DiameterUnableToDeliver},
		// 6.1.6 and 7.1.3: no route names the realm.
		{"a realm of no route", n.scRequest(applicationIDS6c, "", "nowhere.example"), relayA, DiameterRealmNotServed},
		// The routes of the EPC realm of network B are for S6c alone.
		{"an application that no route of the realm serves", n.scRequest(ApplicationIDSh, "", otherRealm), relayB, DiameterUnableToDeliver},
		// The IMS realm of network B is served by Destination-Host, and no
		// node of that name is connected.
		{"a Destination-Host that is not connected", n.scRequest(applicationIDS6c, "other."+otherIMS, otherIMS), relayB, DiameterUnableToDeliver},
		// The one peer of the route never connected.
		{"a peer of the route that is not there", n.scRequest(applicationIDS6c, "", "unreachable.example"), relayA, DiameterUnableToDeliver},
		// 6.1.4: a request for the relay itself is for an application of
		// its own, and it serves none.
		{"a request for the relay itself", n.scRequest(applicationIDS6c, relayA, homeRealm), relayA, DiameterApplicationUnsupported},
		// RFC 6733 7.1.3: a Destination-Host without a Destination-Realm.
		{"a Destination-Host without a Destination-Realm", withoutRealm, relayA, DiameterUnableToDeliver},
		// RFC 6733 3: a request without the P bit is processed where it
		// arrives.
		{"a request that must not be relayed", notProxiable, relayA, DiameterApplicationUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			answer := n.send(t, tt.request)
			if got := resultCode(answer); got != tt.want {
				t.Errorf("Result-Code %d, want %d", got, tt.want)
			}
			if answer.Header.CommandFlags&diam.ErrorFlag == 0 {
				t.Error("the answer has no E bit, which a protocol error sets (RFC 6733 7.1.3)")
			}
			if o := identityOf(answer, avp.OriginHost); o != tt.from {
				t.Errorf("answered by %q, want %q", o, tt.from)
			}
		})
	}
	n.hss.nothingSeen(t)
	n.gw.nothingSeen(t)
}

// The default entry of the routing table takes the requests that no
// route matches (RFC 6733 2.7): the relay of network B, which has no
// route for the realm, answers them, and the relay of network A passes
// that failure back as it came (6.2.2).
func TestARelaySendsWhatNoRouteMatchesToTheDefaultEntry(t *testing.T) {
	n := startRelayNetworks(t, relayB)
	answer := n.send(t, n.scRequest(applicationIDS6c, "", "nowhere.example"))
	if got, from := resultCode(answer), identityOf(answer, avp.OriginHost); got != DiameterRealmNotServed || from != relayB {
		t.Errorf("Result-Code %d from %q, want DIAMETER_REALM_NOT_SERVED from the relay of network B", got, from)
	}
}

// The routing table chooses the route of the application before the
// route of every application of the realm, and then the default entry,
// whatever their order.
func TestRoutingTableLookup(t *testing.T) {
	table := RoutingTable{Routes: []Route{
		{Realm: otherRealm, Peers: []string{"every"}},
		{Realm: otherRealm, Applications: []uint32{ApplicationIDSh, applicationIDS6c}, Peers: []string{"s6c"}},
		{Realm: otherIMS, Applications: []uint32{applicationIDS6c}, Peers: []string{"ims"}},
	}, Default: []string{"default"}}
	for _, tt := range []struct {
		realm       string
		application uint32
		want        string
	}{
		{otherRealm, applicationIDS6c, "s6c"},
		{strings.ToUpper(otherRealm), ApplicationIDSh, "s6c"},
		{otherRealm, ApplicationIDCx, "every"},
		{otherIMS, ApplicationIDCx, "default"},
		{"nowhere.example", applicationIDS6c, "default"},
	} {
		route, ok := table.Lookup(tt.realm, tt.application)
		if !ok || len(route.Peers) != 1 || route.Peers[0] != tt.want {
			t.Errorf("Lookup(%s, %d) = %+v, %v, want the route to %s", tt.realm, tt.application, route, ok, tt.want)
		}
	}
	table.Default = nil
	if route, ok := table.Lookup(otherIMS, ApplicationIDCx); ok {
		t.Errorf("Lookup of an application that no route of the realm has, without a default entry: %+v", route)
	}
}

// droppingRelay is a peer that opens the connection as a relay does,
// and closes it when the first request after that comes. It returns its
// address.
func droppingRelay(t *testing.T, host string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		cer, err := diam.ReadMessage(conn, dict.Default)
		if err != nil {
			return
		}
		local := Identity{OriginHost: host, OriginRealm: otherRealm}
		capabilitiesExchangeAnswer(local, []uint32{ApplicationIDRelay}, net.IPv4(127, 0, 0, 1), messageIDs(cer), DiameterSuccess).WriteTo(conn)
		for {
			m, err := diam.ReadMessage(conn, dict.Default)
			if err != nil || m.Header.CommandCode != diam.DeviceWatchdog {
				return
			}
			deviceWatchdogAnswer(local, messageIDs(m)).WriteTo(conn)
		}
	}()
	return listener.Addr().String()
}

// A peer whose connection closes after the request went out on it
// leaves that request to the next peer of the route, which gets it with
// the T flag, since the first may have taken it (RFC 6733 5.5.4).
func TestARelaySendsTheRequestAgainWhenItsNextHopGoesAway(t *testing.T) {
	const dropping = "dea-1." + otherRealm
	hssB := newEndpoint(otherHSS, otherIMS)
	hssServer, err := hssB.node.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(hssServer.Stop)
	server, _ := startRelay(t, relayA, RoutingTable{Routes: []Route{{Realm: otherRealm, Peers: []string{dropping, otherHSS}}}}, nil,
		PeerConfig{Address: droppingRelay(t, dropping), OriginHost: dropping},
		PeerConfig{Address: hssServer.Addr(), OriginHost: otherHSS})
	scNode, scLogs := newTestNode(scHost, testTimers)
	sc := scNode.Connect(PeerConfig{Address: server.Addr(), OriginHost: relayA})
	t.Cleanup(sc.Stop)
	waitForLog(t, scLogs, fields{"msg": "peer state", "to": "I-Open (OKAY)"})

	n := relayNetworks{sc: sc, scNode: scNode}
	answer := n.send(t, n.scRequest(applicationIDS6c, "", otherRealm))
	if resultCode(answer) != DiameterSuccess || identityOf(answer, avp.OriginHost) != otherHSS {
		t.Errorf("answer from %q with Result-Code %d, want the HSS's success", identityOf(answer, avp.OriginHost), resultCode(answer))
	}
	if got := hssB.request(t); !retransmitted(got) {
		t.Error("the second peer got the request without the T flag")
	}
}

// A peer whose connection closes after the request went out on it may
// have taken it, so every attempt after it carries the T flag, also the
// one after a peer that answered DIAMETER_TOO_BUSY in between: that
// error answer does not undo the attempt before it (RFC 6733 3, 5.5.4).
func TestARelayKeepsTheTFlagOfAnUnansweredAttemptPastABusyPeer(t *testing.T) {
	const dropping = "dea-1." + otherRealm
	const busyHost = "hss-busy." + otherIMS
	busy := newAnsweringEndpoint(busyHost, otherIMS, DiameterTooBusy, applicationIDS6c)
	hssB := newEndpoint(otherHSS, otherIMS)
	hssServer, err := hssB.node.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(hssServer.Stop)
	server, _ := startRelay(t, relayA, RoutingTable{Routes: []Route{{Realm: otherRealm, Peers: []string{dropping, busyHost, otherHSS}}}}, nil,
		PeerConfig{Address: droppingRelay(t, dropping), OriginHost: dropping},
		PeerConfig{Address: busy.listen(t), OriginHost: busyHost},
		PeerConfig{Address: hssServer.Addr(), OriginHost: otherHSS})
	scNode, scLogs := newTestNode(scHost, testTimers)
	sc := scNode.Connect(PeerConfig{Address: server.Addr(), OriginHost: relayA})
	t.Cleanup(sc.Stop)
	waitForLog(t, scLogs, fields{"msg": "peer state", "to": "I-Open (OKAY)"})

	n := relayNetworks{sc: sc, scNode: scNode}
	request := n.scRequest(applicationIDS6c, "", otherRealm)
	answer := n.send(t, request)
	if resultCode(answer) != DiameterSuccess || identityOf(answer, avp.OriginHost) != otherHSS {
		t.Errorf("answer from %q with Result-Code %d, want the HSS's success", identityOf(answer, avp.OriginHost), resultCode(answer))
	}
	for _, hop := range []struct {
		name string
		got  *diam.Message
	}{{"the busy peer", busy.request(t)}, {"the HSS", hssB.request(t)}} {
		if !retransmitted(hop.got) || hop.got.Header.EndToEndID != request.Header.EndToEndID {
			t.Errorf("%s: T flag %v, End-to-End Identifier 0x%08x; want the T flag and 0x%08x of the SC",
				hop.name, retransmitted(hop.got), hop.got.Header.EndToEndID, request.Header.EndToEndID)
		}
	}
}

// readAnswerFrame reads from conn, within five seconds, the first
// message other than a DWR, answering each DWR on the way, and returns
// it as go-diameter reads it, with the error of the reading, if any.
func readAnswerFrame(t *testing.T, conn net.Conn) *diam.Message {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		frame, err := readFrame(conn)
		if err != nil {
			t.Fatalf("no answer came: %v", err)
		}
		m, _ := diam.ReadMessage(bytes.NewReader(frame), dict.Default)
		if m.Header.CommandCode != diam.DeviceWatchdog {
			return m
		}
		deviceWatchdogAnswer(Identity{OriginHost: "peer." + realm, OriginRealm: realm}, messageIDs(m)).WriteTo(conn)
	}
}

// An AVP whose Length runs past the end of the message, or whose header
// is cut short, stops go-diameter from reading the AVPs from that one
// on. A relay would send on a request without them, so it answers
// DIAMETER_INVALID_AVP_LENGTH, without the E bit, with a Failed-AVP that
// holds a copy of the header of that AVP, padded with zeros where it is
// cut short, and a payload of zeros of the least length of its type: a
// DiameterIdentity has none (RFC 6733 7.1.5, 7.5). Its handler sees
// nothing.
func TestARelayAnswersARequestWhoseAVPDoesNotFitTheMessage(t *testing.T) {
	routeRecord := diam.NewAVP(avp.RouteRecord, avp.Mbit, 0, datatype.DiameterIdentity("agent."+realm)).Len()
	longer := func(wire []byte) []byte {
		out := bytes.Clone(wire)
		last := len(out) - routeRecord
		out[last+5], out[last+6], out[last+7] = 0, 0, 200
		return out
	}
	cutShort := func(wire []byte) []byte {
		out := append(bytes.Clone(wire), 0, 0, avp.DestinationRealm>>8, avp.DestinationRealm&0xff)
		length := len(out)
		out[1], out[2], out[3] = byte(length>>16), byte(length>>8), byte(length)
		return out
	}
	for _, tt := range []struct {
		name   string
		frame  func([]byte) []byte
		failed []byte
	}{
		{"a Length past the end", longer, []byte{0, 0, avp.RouteRecord >> 8, avp.RouteRecord & 0xff, avp.Mbit, 0, 0, 200}},
		{"a header cut short", cutShort, []byte{0, 0, avp.DestinationRealm >> 8, avp.DestinationRealm & 0xff, 0, 0, 0, 0}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			relayNode, _ := newRelayNode("dea." + realm)
			seen := make(chan *diam.Message, 1)
			relayNode.Handle(func(req *diam.Message) *diam.Message {
				seen <- req
				return ProtocolErrorAnswer(relayNode.Identity(), req, DiameterUnableToDeliver)
			})
			relayServer, err := relayNode.Listen("127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(relayServer.Stop)
			conn := openRawConnection(t, relayServer, "sc."+realm)
			request := relayedRequest(applicationIDS6c)
			if _, err := conn.Write(tt.frame(serialized(t, request))); err != nil {
				t.Fatal(err)
			}
			answer := readAnswerFrame(t, conn)
			if got := resultCode(answer); got != DiameterInvalidAVPLength {
				t.Fatalf("Result-Code %d, want DIAMETER_INVALID_AVP_LENGTH", got)
			}
			if answer.Header.CommandFlags&diam.ErrorFlag != 0 {
				t.Error("the answer has the E bit, which only a protocol error sets (RFC 6733 7.1.5)")
			}
			if answer.Header.HopByHopID != request.Header.HopByHopID || answer.Header.EndToEndID != request.Header.EndToEndID {
				t.Error("the answer does not carry the identifiers of the request")
			}
			var failed []byte
			for _, a := range answer.AVP {
				if a.Code == avp.FailedAVP {
					failed, _ = a.Data.(datatype.Unknown)
				}
			}
			if !bytes.Equal(failed, tt.failed) {
				t.Errorf("Failed-AVP holds %x, want %x", failed, tt.failed)
			}
			select {
			case m := <-seen:
				t.Errorf("the handler got the request, with %d AVPs", len(m.AVP))
			default:
			}
		})
	}
}

// scBehind connects an SC to the relay of server, and returns the
// connections of both as relayNetworks.
func scBehind(t *testing.T, server *Server) relayNetworks {
	t.Helper()
	scNode, scLogs := newTestNode(scHost, testTimers)
	sc := scNode.Connect(PeerConfig{Address: server.Addr(), OriginHost: relayA})
	t.Cleanup(sc.Stop)
	waitForLog(t, scLogs, fields{"msg": "peer state", "to": "I-Open (OKAY)"})
	return relayNetworks{sc: sc, scNode: scNode}
}

// A next hop that answers DIAMETER_TOO_BUSY leaves the request to the
// next peer of the route, as RFC 6733 7.1.3 has a node that gets that
// answer try an alternate peer. It is an error answer, after which the
// relay sets no T flag (RFC 6733 3): each peer gets the request with the
// End-to-End Identifier of the SC, and with the T flag only when the SC
// sent it with one, which a relay keeps. When every peer of the route is
// too busy, the answer goes back as it came.
func TestARelaySendsTheRequestAgainWhenItsNextHopIsTooBusy(t *testing.T) {
	const busyHost = "hss-busy." + otherIMS
	busy := newAnsweringEndpoint(busyHost, otherIMS, DiameterTooBusy, applicationIDS6c)
	hssB := newEndpoint(otherHSS, otherIMS)
	server, _ := startRelay(t, relayA, RoutingTable{Routes: []Route{
		{Realm: otherRealm, Peers: []string{busyHost, otherHSS}},
		{Realm: "busy.example", Peers: []string{busyHost}},
	}}, nil,
		PeerConfig{Address: busy.listen(t), OriginHost: busyHost},
		PeerConfig{Address: hssB.listen(t), OriginHost: otherHSS})
	n := scBehind(t, server)

	for _, sentAgain := range []bool{false, true} {
		request := n.scRequest(applicationIDS6c, "", otherRealm)
		if sentAgain {
			// The SC sends a request again that got no answer before, with
			// the End-to-End Identifier of the first.
			request.Header.CommandFlags |= diam.RetransmittedFlag
			request.Header.EndToEndID = 0x5c0ffee5
		}
		answer := n.send(t, request)
		if resultCode(answer) != DiameterSuccess || identityOf(answer, avp.OriginHost) != otherHSS {
			t.Errorf("answer from %q with Result-Code %d, want the success of the second peer", identityOf(answer, avp.OriginHost), resultCode(answer))
		}
		for i, got := range []*diam.Message{busy.request(t), hssB.request(t)} {
			if retransmitted(got) != sentAgain || got.Header.EndToEndID != request.Header.EndToEndID {
				t.Errorf("peer %d of the route: T flag %v, End-to-End Identifier 0x%08x; want the T flag %v and 0x%08x of the SC",
					i+1, retransmitted(got), got.Header.EndToEndID, sentAgain, request.Header.EndToEndID)
			}
		}
	}

	answer := n.send(t, n.scRequest(applicationIDS6c, "", "busy.example"))
	if resultCode(answer) != DiameterTooBusy || identityOf(answer, avp.OriginHost) != busyHost {
		t.Errorf("answer from %q with Result-Code %d, want the DIAMETER_TOO_BUSY of the one peer", identityOf(answer, avp.OriginHost), resultCode(answer))
	}
}

// One host may have several connections to the relay: two addresses in
// the configuration, of which the first does not answer. The request
// goes over the one that is open (RFC 6733 6.1.5, 6.1.6).
func TestARelayUsesTheOpenConnectionOfAHost(t *testing.T) {
	hssB := newEndpoint(otherHSS, otherIMS)
	server, _ := startRelay(t, relayA, RoutingTable{Routes: []Route{{Realm: otherRealm, Peers: []string{otherHSS}}}}, nil,
		PeerConfig{Address: "127.0.0.1:1", OriginHost: otherHSS},
		PeerConfig{Address: hssB.listen(t), OriginHost: otherHSS})
	n := scBehind(t, server)
	answer := n.send(t, n.scRequest(applicationIDS6c, "", otherRealm))
	if resultCode(answer) != DiameterSuccess || identityOf(answer, avp.OriginHost) != otherHSS {
		t.Errorf("answer from %q with Result-Code %d, want the success of the HSS", identityOf(answer, avp.OriginHost), resultCode(answer))
	}
	hssB.request(t)
}

// A next hop whose connection has closed takes no request, so nothing
// of the request went out to it, and the next peer of the route gets
// the request as the relay got it, without the T flag (RFC 6733 3).
func TestARelayPassesOverANextHopWhoseConnectionClosed(t *testing.T) {
	const goneHost = "hss-gone." + otherIMS
	gone := newEndpoint(goneHost, otherIMS)
	goneServer, err := gone.node.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	hssB := newEndpoint(otherHSS, otherIMS)
	server, logs := startRelay(t, relayA, RoutingTable{Routes: []Route{{Realm: otherRealm, Peers: []string{goneHost, otherHSS}}}}, nil,
		PeerConfig{Address: goneServer.Addr(), OriginHost: goneHost},
		PeerConfig{Address: hssB.listen(t), OriginHost: otherHSS})
	goneServer.Stop()
	waitForLog(t, logs, fields{"msg": "peer state", "peer": goneHost, "to": "Closed"})

	n := scBehind(t, server)
	answer := n.send(t, n.scRequest(applicationIDS6c, "", otherRealm))
	if resultCode(answer) != DiameterSuccess || identityOf(answer, avp.OriginHost) != otherHSS {
		t.Errorf("answer from %q with Result-Code %d, want the success of the HSS", identityOf(answer, avp.OriginHost), resultCode(answer))
	}
	if retransmitted(hssB.request(t)) {
		t.Error("the second peer got the request with the T flag, although the first never took it")
	}
	waitForLog(t, logs, fields{"msg": "next hop not available", "next_hop": goneHost})
	gone.nothingSeen(t)
}

// A next hop that advertised other applications, and not the Relay
// Application Id, is passed over for the next one of the route (RFC 6733
// 2.7).
func TestARelayPassesOverANextHopOfAnotherApplication(t *testing.T) {
	const cxHost = "hss-cx." + otherIMS
	cxOnly := newAnsweringEndpoint(cxHost, otherIMS, DiameterSuccess, ApplicationIDCx)
	hssB := newEndpoint(otherHSS, otherIMS)
	server, _ := startRelay(t, relayA, RoutingTable{Routes: []Route{{Realm: otherRealm, Peers: []string{cxHost, otherHSS}}}}, nil,
		PeerConfig{Address: cxOnly.listen(t), OriginHost: cxHost},
		PeerConfig{Address: hssB.listen(t), OriginHost: otherHSS})
	n := scBehind(t, server)
	answer := n.send(t, n.scRequest(applicationIDS6c, "", otherRealm))
	if identityOf(answer, avp.OriginHost) != otherHSS {
		t.Errorf("answer from %q, want the peer of S6c", identityOf(answer, avp.OriginHost))
	}
	hssB.request(t)
	cxOnly.nothingSeen(t)
}
