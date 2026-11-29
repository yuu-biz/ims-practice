package diameter

import (
	"bytes"
	"encoding/binary"
	"net"
	"testing"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/avp"
	"github.com/fiorix/go-diameter/v4/diam/datatype"
	"github.com/fiorix/go-diameter/v4/diam/dict"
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
