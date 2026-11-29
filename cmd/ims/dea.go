package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"strings"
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
// and no application of its own (roleApplications), and connects to the
// peers of its diameter section: the HSS of its network and the DEA of
// each other network. It listens on two sides: on the listener of the
// diameter section for the nodes of its network that reach another
// network, and on external_listen for the DEAs of the other networks
// (deaSides).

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
// connections that the other peers open to servers, the two sides of the
// DEA.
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

// lookupNetIP gives the addresses of a host, as the LookupNetIP of a
// net.Resolver does.
type lookupNetIP func(ctx context.Context, network, host string) ([]netip.Addr, error)

// deaSides are the local policies over the peers that the two sides of
// the DEA take (RFC 6733 5.3). The partners are the peers of kind dea of
// the diameter section, the DEAs of the other networks: the static
// entries of the peer table that GSMA IR.88 3.1.3.4 recommends for the
// peers of other networks, which the DEA connects to itself.
//
// The external side takes a CER only from a partner, and only on a
// connection from an address that the host of the address of that
// partner resolves to, as lookup gives it within wait. IR.88 6.5.2.4 has
// a DEA check that the source address of a peer of another network
// matches the network that the Origin-Host names, and answer a CER that
// fails the check with DIAMETER_UNKNOWN_PEER; IR.88 6.5.2.2 lets the
// check use the addresses of the DEAs of that network. Without the check
// of the address, a host of the link could take the name of a partner
// while that partner is not connected.
//
// The internal side takes the nodes of the network, which the
// configuration does not list: the SC and the IP-SM-GW connect to the DEA
// without being its peers. It takes every Origin-Host but those of the
// partners, which connect on the external side alone.
func deaSides(peers []config.Peer, lookup lookupNetIP, wait time.Duration) (internal, external diameter.Admission) {
	var partners []config.Peer
	for _, p := range peers {
		if p.Kind == config.PeerDEA {
			partners = append(partners, p)
		}
	}
	// named are the partners whose origin_host is host: a configuration
	// may name one DEA at several addresses.
	named := func(host string) []config.Peer {
		var found []config.Peer
		for _, p := range partners {
			if strings.EqualFold(p.OriginHost, host) {
				found = append(found, p)
			}
		}
		return found
	}
	internal = func(c diameter.Candidate) error {
		if len(named(c.OriginHost)) > 0 {
			return errors.New("the Origin-Host is that of a DEA of another network, which connects on the side towards other networks")
		}
		return nil
	}
	external = func(c diameter.Candidate) error {
		found := named(c.OriginHost)
		if len(found) == 0 {
			return errors.New("the Origin-Host is that of no DEA of another network in the configuration")
		}
		// Every address of the partner is tried before the CER is
		// refused: one whose name does not resolve says nothing of
		// the others.
		var hosts []string
		var failed []error
		for _, p := range found {
			host, _, err := net.SplitHostPort(p.Address)
			if err != nil {
				failed = append(failed, err)
				continue
			}
			addrs, err := addressesOf(host, lookup, wait)
			if err != nil {
				failed = append(failed, fmt.Errorf("the address of the DEA %s: %w", p.OriginHost, err))
				continue
			}
			if slices.Contains(addrs, c.Source) {
				return nil
			}
			hosts = append(hosts, host)
		}
		var refused error
		if len(hosts) > 0 {
			refused = fmt.Errorf("the connection comes from %s, which is no address of %s", c.Source, strings.Join(hosts, ", "))
		}
		return errors.Join(append([]error{refused}, failed...)...)
	}
	return internal, external
}

// addressesOf are the addresses of host, an address itself or a name
// that lookup resolves within wait.
func addressesOf(host string, lookup lookupNetIP, wait time.Duration) ([]netip.Addr, error) {
	if addr, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{addr.Unmap()}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	addrs, err := lookup(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	for i, a := range addrs {
		addrs[i] = a.Unmap()
	}
	return addrs, nil
}
