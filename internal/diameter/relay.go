package diameter

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/avp"

	"github.com/yuu-biz/ims-practice/internal/metrics"
)

// This file is the relay agent of RFC 6733 2.8.1: a node that sends
// each request it receives on to another node, chosen by the routing
// AVPs of the request and its routing table, and passes the answer back
// to the peer the request came from. It reads nothing else of a
// request, so it relays the requests of every application alike, those
// of an application that its dictionary lacks too. The Diameter Edge
// Agent (DEA) that GSMA IR.88 3.1.3.2 puts at the edge of a network, as
// the one point that Diameter enters and leaves it by, is such a relay.
//
// SIMPLIFIED: GSMA IR.88 3.1.3.2. The relay hides no topology. The
// Diameter names of the nodes behind it, such as the Origin-Host of a
// request and the Route-Records, reach the other network as they came:
// a relay must not change Origin-Host (RFC 6733 6.3), and no 3GPP
// clause says which AVPs an agent that hides the topology rewrites, or
// how. The IP addresses of those nodes do not cross, since only the
// relay connects to the other network.
//
// SIMPLIFIED: GSMA IR.88 3.1.3.2. The relay does none of the work of a
// proxy agent: no admission control, no policy, no inspection of the
// AVPs of an application, no filtering. Relaying needs none of them.
//
// SIMPLIFIED: GSMA IR.88 3.1.3.4. The next hop comes from the routing
// table of the configuration alone; the relay does not look one up with
// NAPTR and SRV queries in DNS. IR.88 recommends the static table for
// the peers of another network.

// relayRole is the role that a relay counts its Diameter messages
// under (measurements.go), the name of the role in the configuration
// file.
const relayRole = "dea"

// Route is one entry of the routing table of RFC 6733 2.7, whose Local
// Action is RELAY.
type Route struct {
	// Realm is the Realm Name, the primary key, which the
	// Destination-Realm of a request matches exactly, without case.
	Realm string
	// Applications are the Application Ids, the secondary key. Empty
	// matches every application.
	Applications []uint32
	// Peers are the Server Identifiers: the Origin-Hosts of the peers
	// that a request goes to, tried in this order. Empty for a realm
	// whose nodes connect to the relay themselves, which a request
	// reaches by its Destination-Host alone (6.1.5): the realm is served,
	// and nothing goes out on the realm.
	Peers []string
}

// RoutingTable is the routing table of a relay (RFC 6733 2.7).
type RoutingTable struct {
	Routes []Route
	// Default are the Server Identifiers of the default entry, for the
	// requests that no route matches (2.7). Empty when the table has
	// none.
	Default []string
}

// Lookup is the route of a request for realm and application: the
// route of realm for that application, or else the route of realm for
// every application, or else the default entry. ok is false when none
// of them is there.
func (t RoutingTable) Lookup(realm string, application uint32) (route Route, ok bool) {
	var everyApplication *Route
	for i := range t.Routes {
		r := &t.Routes[i]
		if !strings.EqualFold(r.Realm, realm) {
			continue
		}
		if len(r.Applications) == 0 {
			everyApplication = cmp.Or(everyApplication, r)
			continue
		}
		if slices.Contains(r.Applications, application) {
			return *r, true
		}
	}
	if everyApplication != nil {
		return *everyApplication, true
	}
	if len(t.Default) > 0 {
		return Route{Realm: realm, Peers: t.Default}, true
	}
	return Route{}, false
}

// serves says whether a route of the table names realm, for any
// application.
func (t RoutingTable) serves(realm string) bool {
	return slices.ContainsFunc(t.Routes, func(r Route) bool { return strings.EqualFold(r.Realm, realm) })
}

// Relay is a relay agent on a node that advertises the Relay
// Application Id (RFC 6733 2.4). Its transaction state, the requests it
// has sent on and the peers they came from, is in the process: each
// request waits on its own goroutine for the answer of the next hop
// (Node.Handle), and is gone with the process (2.8.1 has a relay keep
// transaction state and no session state). An instance that stops ends
// what it holds; the originators send those requests again.
type Relay struct {
	node    *Node
	table   RoutingTable
	peers   []*Peer
	servers []*Server
	// wait is how long a request that the relay has sent on waits for
	// its answer, over every attempt together.
	wait     time.Duration
	measured *measurements
	log      *slog.Logger
}

// NewRelay makes the relay of node, which routes by table. peers are
// the peers the node connects to, and servers the servers that the other
// peers connect to, none on a node that listens for none. A request that
// the relay sends on waits at most wait for its answer, which is
// longer than the Answer timer of the node: the relay does not read the
// application, so it waits as long as the slowest answer of any
// application that it relays. reg is the registry of the node, which
// the relay counts its requests and answers in under the role dea; nil
// gives it a registry of its own.
func NewRelay(node *Node, table RoutingTable, peers []*Peer, servers []*Server, wait time.Duration,
	reg *metrics.Registry, log *slog.Logger) (*Relay, error) {
	if reg == nil {
		reg = metrics.NewRegistry()
	}
	measured, err := newMeasurements(reg)
	if err != nil {
		return nil, err
	}
	return &Relay{node: node, table: table, peers: slices.Clone(peers), servers: slices.Clone(servers), wait: wait,
		measured: measured, log: log}, nil
}

// Handle is the Handler of the node of the relay: it relays request and
// returns the answer for the peer that request came from.
func (r *Relay) Handle(request *diam.Message) *diam.Message {
	r.measured.requestReceived(relayRole, request)
	answer := r.relay(request)
	r.measured.answerSent(relayRole, request, answer)
	return answer
}

// relay follows RFC 6733 6.1 for a request that reached the relay: the
// check for a loop (6.1.3), the requests for the relay itself (6.1.4),
// the peer that the Destination-Host names (6.1.5), and the routing
// table on the Destination-Realm and the Application Id (6.1.6), less
// the peers that the request has passed (6.1.7).
func (r *Relay) relay(request *diam.Message) *diam.Message {
	self := r.node.Identity()
	application := request.Header.ApplicationID
	host, hasHost := routingAVP(request, avp.DestinationHost)
	realm, hasRealm := routingAVP(request, avp.DestinationRealm)
	log := r.log.With("command", commandName(request), "destination_host", host, "destination_realm", realm)
	refuse := func(code uint32, why string) *diam.Message {
		log.Warn("request not relayed: "+why, "result_code", code)
		return ProtocolErrorAnswer(self, request, code)
	}

	if RouteRecorded(request, self.OriginHost) {
		return refuse(DiameterLoopDetected, "it has passed this relay before")
	}
	// A request that is for the relay itself, or that must not be relayed
	// at all because its P bit is clear (RFC 6733 3), is for an
	// application of the relay, and the relay serves none of its own.
	local := (hasHost && strings.EqualFold(host, self.OriginHost)) || (!hasHost && !hasRealm)
	if local {
		return refuse(DiameterApplicationUnsupported, "it is for the relay itself")
	}
	if request.Header.CommandFlags&diam.ProxiableFlag == 0 {
		return refuse(DiameterApplicationUnsupported, "its P bit is clear, so it is for the node it reaches first")
	}
	// RFC 6733 7.1.3 names this case as one of DIAMETER_UNABLE_TO_DELIVER:
	// a Destination-Host without the Destination-Realm that 6.1.6 asks of
	// a request that agents may forward.
	if !hasRealm {
		return refuse(DiameterUnableToDeliver, "it names a Destination-Host without a Destination-Realm")
	}

	origin, _ := routingAVP(request, avp.OriginHost)
	from := cmp.Or(r.node.ReceivedFrom(request), origin)
	forwarded := Forwarded(request, from)
	var candidates []*Peer
	add := func(host string) {
		for _, p := range r.connections(host) {
			if !slices.Contains(candidates, p) {
				candidates = append(candidates, p)
			}
		}
	}
	if hasHost {
		add(host)
	}
	route, routed := r.table.Lookup(realm, application)
	for _, h := range route.Peers {
		add(h)
	}
	if len(candidates) == 0 {
		if !routed && !r.table.serves(realm) {
			return refuse(DiameterRealmNotServed, "no route serves the realm")
		}
		return refuse(DiameterUnableToDeliver, "no peer serves it")
	}
	// A peer that the request has passed would send it round again
	// (6.1.7).
	candidates = slices.DeleteFunc(candidates, func(p *Peer) bool { return RouteRecorded(forwarded, p.Host()) })
	if len(candidates) == 0 {
		return refuse(DiameterUnableToDeliver, "every peer that could take it has passed it")
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.wait)
	defer cancel()
	ctx = WithAnswerTimeout(ctx, r.wait)
	// unanswered is the latest attempt that went out on a connection that
	// closed before its answer came, nil while there is none. A request
	// that came with the T flag keeps it on every attempt (RFC 6733 3).
	var unanswered, busy *diam.Message
	for i, p := range candidates {
		// A peer may take only a request of an application that it
		// advertised, or every one when it relays (2.7). The check is
		// made here, just before the request goes out, so that a peer
		// whose connection has opened since the candidates were chosen has
		// advertised what it serves by then; one whose connection has
		// never opened serves nothing.
		if !p.serves(application) {
			log.Info("next hop does not serve the application", "next_hop", p.Host())
			continue
		}
		message := forwarded
		if i > 0 {
			message = nextAttempt(forwarded, unanswered)
		}
		answer, err := p.Forward(ctx, message)
		if !errors.Is(err, errNotSent) {
			r.measured.sent(relayRole, message)
		}
		switch {
		case err == nil && resultCode(answer) == DiameterTooBusy:
			// RFC 6733 7.1.3 has the node that gets DIAMETER_TOO_BUSY send
			// the request to an alternate peer, which a relay does as any
			// sender. That answer is an error answer, so the relay does not
			// set the T flag for it (3; nextAttempt). When no peer is left,
			// the answer goes back as it came.
			r.measured.received(relayRole, message, answer)
			busy = answer
			log.Info("next hop too busy", "next_hop", p.Host())
		case err == nil:
			r.measured.received(relayRole, message, answer)
			log.Info("request relayed", "next_hop", p.Host(), "result", resultOrExperimental(answer).String())
			return ForwardedAnswer(answer, request)
		case errors.Is(err, errNotSent):
			log.Info("next hop not available", "next_hop", p.Host(), "error", err.Error())
		case errors.Is(err, errConnectionClosed):
			unanswered = message
			log.Info("next hop went away before its answer", "next_hop", p.Host())
		default:
			return refuse(DiameterUnableToDeliver, "the next hop did not answer in time: "+err.Error())
		}
	}
	if busy != nil {
		log.Info("request relayed, and every next hop was too busy")
		return ForwardedAnswer(busy, request)
	}
	return refuse(DiameterUnableToDeliver, "no next hop took it")
}

// connections are the connections of the relay to the peer whose
// Origin-Host is host, those that take requests first: the ones the node
// opened, in the order of the configuration, and the one that the peer
// opened to a server of the node. A configuration may name one host at
// several addresses, and a peer that the node connects to may connect to
// a server as well. A Diameter identity is an FQDN, which compares
// without case.
func (r *Relay) connections(host string) []*Peer {
	var found []*Peer
	for _, p := range r.peers {
		if strings.EqualFold(p.Host(), host) {
			found = append(found, p)
		}
	}
	for _, s := range r.servers {
		if p := s.peer(host); p != nil {
			found = append(found, p)
		}
	}
	slices.SortStableFunc(found, func(a, b *Peer) int {
		switch {
		case a.Available() == b.Available():
			return 0
		case a.Available():
			return -1
		}
		return 1
	})
	return found
}
