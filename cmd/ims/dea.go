package main

import (
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"

	"github.com/yuu-biz/ims-practice/internal/config"
	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/metrics"
)

// This file wires the dea role: the Diameter Edge Agent of the network,
// the relay agent at its edge through which Diameter enters and leaves
// it (GSMA IR.88 3.1.3.2). Its node advertises the Relay Application Id
// and no application of its own (roleApplications), listens for the
// nodes of its network that reach another network, and connects to the
// peers of its diameter section: the HSS of its network and the DEA of
// each other network.

// deaAnswerTimeout is how long the DEA waits for the answer to a
// request that it has sent on. A relay does not read the application,
// so it waits as long as the slowest answer of what it relays, the TFA:
// a serving node answers a TFR only once the UE has acknowledged the
// short message or TR1N has run out, and the SC waits scAnswerTimeout
// for that. The DEA waits longer, so that the SC gives up first and
// never gets DIAMETER_UNABLE_TO_DELIVER from a DEA for a TFA still on
// its way; the margin covers the hops between the SC and the DEA.
const deaAnswerTimeout = scAnswerTimeout + 6*time.Second

// startDEA makes the relay of the dea role on node, which sends on over
// peers, the connections of the diameter section, and over the
// connections that the nodes of its network open to servers.
func startDEA(c config.DEA, node *diameter.Node, peers []*diameter.Peer, servers []*diameter.Server,
	registry *metrics.Registry, log *slog.Logger) (*diameter.Relay, error) {
	relay, err := diameter.NewRelay(node, c.Routes, peers, servers, deaAnswerTimeout, registry, log)
	if err != nil {
		return nil, err
	}
	log.Info("Diameter Edge Agent ready", "routes", len(c.Routes.Routes), "default_route", c.Routes.Default)
	return relay, nil
}

// relayHandler answers every request that reaches the node of the dea
// role with its relay. The node listens before it has connected to its
// peers, and the relay is made after them, so a request that comes
// before then is one that the relay cannot send on yet, which a relay
// answers with DIAMETER_UNABLE_TO_DELIVER (RFC 6733 6.1).
func relayHandler(node *diameter.Node, relay *atomic.Pointer[diameter.Relay]) diameter.Handler {
	return func(request *diam.Message) *diam.Message {
		if r := relay.Load(); r != nil {
			return r.Handle(request)
		}
		return diameter.ProtocolErrorAnswer(node.Identity(), request, diameter.DiameterUnableToDeliver)
	}
}
