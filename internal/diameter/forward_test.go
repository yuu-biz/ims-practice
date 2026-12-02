package diameter

import (
	"errors"
	"testing"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/avp"
	"github.com/fiorix/go-diameter/v4/diam/datatype"
)

// routeRecords are the identities in the Route-Records of m, in order.
// They are read as an agent reads them (diameterIdentityOf): the
// dictionary decodes them only for an application that it has, and this
// package's tests do not load the dictionary of the application they
// send.
func routeRecords(m *diam.Message) []string {
	var hosts []string
	for _, a := range m.AVP {
		if a.Code == avp.RouteRecord {
			host, _ := diameterIdentityOf(a)
			hosts = append(hosts, host)
		}
	}
	return hosts
}

func identityAVP(m *diam.Message, code uint32) string {
	a, err := m.FindAVP(code, 0)
	if err != nil {
		return ""
	}
	host, _ := diameterIdentityOf(a)
	return host
}

// TestAnAgentForwardsARequestAndPassesTheAnswerBack: a node between two
// peers sends a request on as a proxy does (RFC 6733 6.1.9). The server
// behind it sees the request of the originator with a Route-Record of
// the peer it came from, its End-to-End Identifier and the destination
// the agent named; the originator gets the answer of that server with
// the Hop-by-Hop Identifier of its own request (6.2.2).
func TestAnAgentForwardsARequestAndPassesTheAnswerBack(t *testing.T) {
	const client, server = "sc." + realm, "ipsmgw." + realm
	agentNode, agentLogs := newTestNode(hss, testTimers)
	agent, err := agentNode.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(agent.Stop)

	received := make(chan *diam.Message, 1)
	serverNode, _ := newTestNode(server, testTimers)
	serverNode.Handle(func(req *diam.Message) *diam.Message {
		received <- req
		ans := req.Answer(DiameterSuccess)
		serverNode.Identity().AddOrigin(ans)
		return ans
	})
	toAgent := serverNode.Connect(PeerConfig{Address: agent.Addr(), OriginHost: hss})
	t.Cleanup(toAgent.Stop)

	var cameFrom string
	agentNode.Handle(func(req *diam.Message) *diam.Message {
		cameFrom = agentNode.ReceivedFrom(req)
		fwd := Forwarded(req, cameFrom)
		SetDestination(fwd, server, realm)
		ans, err := agent.Forward(t.Context(), server, fwd)
		if err != nil {
			return ProtocolErrorAnswer(agentNode.Identity(), req, DiameterUnableToDeliver)
		}
		return ForwardedAnswer(ans, req)
	})

	clientNode, clientLogs := newTestNode(client, testTimers)
	fromClient := clientNode.Connect(PeerConfig{Address: agent.Addr(), OriginHost: hss})
	t.Cleanup(fromClient.Stop)
	waitForLog(t, clientLogs, fields{"msg": "peer state", "to": "I-Open (OKAY)"})
	waitForLog(t, agentLogs, fields{"msg": "peer state", "peer": server, "to": "R-Open (OKAY)"})

	request := testRequest(clientNode)
	request.NewAVP(avp.DestinationRealm, avp.Mbit, 0, datatype.DiameterIdentity(realm))
	ans, err := fromClient.Request(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if cameFrom != client {
		t.Errorf("ReceivedFrom = %q, want %q, the Origin-Host of the CER", cameFrom, client)
	}
	var got *diam.Message
	select {
	case got = <-received:
	case <-time.After(5 * time.Second):
		t.Fatal("the request never reached the server behind the agent")
	}
	if rr := routeRecords(got); len(rr) != 1 || rr[0] != client {
		t.Errorf("Route-Record = %v, want [%s]", rr, client)
	}
	if o := identityAVP(got, avp.OriginHost); o != client {
		t.Errorf("Origin-Host = %q, want the originator's, which an agent leaves as it is", o)
	}
	if h, r := identityAVP(got, avp.DestinationHost), identityAVP(got, avp.DestinationRealm); h != server || r != realm {
		t.Errorf("Destination-Host and Destination-Realm = %q, %q, want the server the agent chose", h, r)
	}
	if got.Header.EndToEndID != request.Header.EndToEndID {
		t.Errorf("End-to-End Identifier = %#x, want the originator's %#x", got.Header.EndToEndID, request.Header.EndToEndID)
	}
	if got.Header.MessageLength != uint32(got.Len()) {
		t.Errorf("Message Length = %d, the AVPs make %d", got.Header.MessageLength, got.Len())
	}
	if resultCode(ans) != DiameterSuccess || identityAVP(ans, avp.OriginHost) != server {
		t.Errorf("answer from %q with Result-Code %d, want the server's success", identityAVP(ans, avp.OriginHost), resultCode(ans))
	}
	if ans.Header.HopByHopID != request.Header.HopByHopID || ans.Header.EndToEndID != request.Header.EndToEndID {
		t.Errorf("answer identifiers %#x, %#x, want those of the request, %#x, %#x",
			ans.Header.HopByHopID, ans.Header.EndToEndID, request.Header.HopByHopID, request.Header.EndToEndID)
	}

	if _, err := agent.Forward(t.Context(), "other."+realm, Forwarded(request, client)); !errors.Is(err, ErrPeerUnavailable) {
		t.Errorf("forward to a host that never connected: %v, want ErrPeerUnavailable", err)
	}
}

// TestRouteRecordedFindsALoop: an agent finds its own identity among
// the Route-Records that the agents before it wrote, whatever the case
// (RFC 6733 6.1.3), and a copy of the request is a message of its own.
func TestRouteRecordedFindsALoop(t *testing.T) {
	node, _ := newTestNode(scscf, testTimers)
	request := testRequest(node)
	request.NewAVP(avp.DestinationRealm, avp.Mbit, 0, datatype.DiameterIdentity(realm))
	once := Forwarded(request, "sc."+realm)
	twice := Forwarded(once, "DEA."+realm)
	if RouteRecorded(request, "sc."+realm) {
		t.Error("the request as it came has a Route-Record of the forward made from it")
	}
	if !RouteRecorded(twice, "dea."+realm) || !RouteRecorded(twice, "sc."+realm) {
		t.Errorf("Route-Records = %v, want both agents", routeRecords(twice))
	}
	if RouteRecorded(twice, hss) {
		t.Error("an agent that the request never passed is in its Route-Records")
	}

	SetDestination(twice, "ipsmgw."+realm, "other."+realm)
	if h := identityAVP(once, avp.DestinationHost); h != "" {
		t.Errorf("the destination of one copy changed the copy it was made from: %q", h)
	}
	SetDestination(twice, "ipsmgw-2."+realm, realm)
	if h, r := identityAVP(twice, avp.DestinationHost), identityAVP(twice, avp.DestinationRealm); h != "ipsmgw-2."+realm || r != realm {
		t.Errorf("destination = %q, %q after a second SetDestination", h, r)
	}
	if n := len(twice.AVP); n != len(request.AVP)+3 {
		t.Errorf("%d AVPs, want those of the request, two Route-Records and Destination-Host", n)
	}

	loop := ProtocolErrorAnswer(Identity{OriginHost: hss, OriginRealm: realm}, twice, DiameterLoopDetected)
	if loop.Header.CommandFlags&diam.ErrorFlag == 0 || resultCode(loop) != DiameterLoopDetected {
		t.Errorf("answer to a loop: flags %#x, Result-Code %d", loop.Header.CommandFlags, resultCode(loop))
	}
}
