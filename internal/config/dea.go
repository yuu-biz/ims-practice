package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/sgd"
)

// diameterRoles are the roles that speak an application of Diameter
// themselves. A relay agent advertises the Relay Application Id and
// none of them (RFC 6733 2.4), so the dea role has a node of its own.
var diameterRoles = []Role{RoleHSS, RoleICSCF, RoleSCSCF, RolePCSCF, RoleIPSMGW, RoleSC, RoleMMTel, RoleEPC}

// DEA is the configuration of the dea role: the Diameter Edge Agent of
// the network, a relay agent at its edge (GSMA IR.88 3.1.3.2, RFC 6733
// 2.8.1). Its peers are those of the diameter section: the ones it
// connects to there, and the nodes of its own network that connect to
// its listener.
type DEA struct {
	// Routes is the routing table. Each route names its next hops by the
	// origin_host of a peer of the diameter section.
	Routes diameter.RoutingTable
}

type rawDEA struct {
	Routes       []rawRoute       `yaml:"routes"`
	DefaultRoute *rawDefaultRoute `yaml:"default_route"`
}

// rawRoute is one entry of the routing table (RFC 6733 2.7).
type rawRoute struct {
	Realm string `yaml:"realm"`
	// Applications are the names of the applications of the route, as
	// diameterApplications names them. Left out, the route is for every
	// application.
	Applications []string `yaml:"applications"`
	// Peers are the origin_hosts of the next hops. Left out, the realm is
	// served by the Destination-Host of each request alone: its nodes
	// connect to the DEA themselves.
	Peers []string `yaml:"peers"`
}

// rawDefaultRoute is the default entry of the routing table, for the
// requests that no route matches (RFC 6733 2.7).
type rawDefaultRoute struct {
	Peers []string `yaml:"peers"`
}

// diameterApplications are the applications that a route can name: the
// ones that the roles of this project speak.
var diameterApplications = map[string]uint32{
	"cx":  diameter.ApplicationIDCx,
	"sh":  diameter.ApplicationIDSh,
	"rx":  diameter.ApplicationIDRx,
	"s6c": sgd.ApplicationIDS6c,
	"sgd": sgd.ApplicationIDSGd,
}

// validate reads the routing table. peers are the peers of the diameter
// section, which the routes name their next hops from.
func (raw *rawDEA) validate(peers []Peer) (DEA, error) {
	if len(raw.Routes) == 0 && raw.DefaultRoute == nil {
		return DEA{}, errors.New("routes: at least one route, or a default_route, is required")
	}
	known := func(host string) bool {
		return slices.ContainsFunc(peers, func(p Peer) bool { return strings.EqualFold(p.OriginHost, host) })
	}
	nextHops := func(hosts []string) error {
		for i, host := range hosts {
			if !known(host) {
				return fmt.Errorf("peers[%d]: %q is the origin_host of no peer of the diameter section", i, host)
			}
			if slices.ContainsFunc(hosts[:i], func(h string) bool { return strings.EqualFold(h, host) }) {
				return fmt.Errorf("peers[%d]: %q listed twice", i, host)
			}
		}
		return nil
	}
	// keys are the realm and application of each route, with 0 for a route
	// of every application, so that two routes cannot both match one
	// request.
	type key struct {
		realm       string
		application uint32
	}
	keys := map[key]bool{}
	var table diameter.RoutingTable
	for i, r := range raw.Routes {
		if r.Realm == "" {
			return DEA{}, fmt.Errorf("routes[%d].realm: required", i)
		}
		route := diameter.Route{Realm: r.Realm, Peers: r.Peers}
		for j, name := range r.Applications {
			id, ok := diameterApplications[name]
			if !ok {
				return DEA{}, fmt.Errorf("routes[%d].applications[%d]: unknown application %q (known: %s)",
					i, j, name, strings.Join(applicationNames(), ", "))
			}
			route.Applications = append(route.Applications, id)
		}
		if err := nextHops(r.Peers); err != nil {
			return DEA{}, fmt.Errorf("routes[%d].%w", i, err)
		}
		ids := route.Applications
		if len(ids) == 0 {
			ids = []uint32{0}
		}
		for _, id := range ids {
			k := key{strings.ToLower(r.Realm), id}
			if keys[k] {
				return DEA{}, fmt.Errorf("routes[%d]: another route has realm %q for the same application", i, r.Realm)
			}
			keys[k] = true
		}
		table.Routes = append(table.Routes, route)
	}
	if d := raw.DefaultRoute; d != nil {
		if len(d.Peers) == 0 {
			return DEA{}, errors.New("default_route.peers: at least one peer is required")
		}
		if err := nextHops(d.Peers); err != nil {
			return DEA{}, fmt.Errorf("default_route.%w", err)
		}
		table.Default = d.Peers
	}
	return DEA{Routes: table}, nil
}

// applicationNames are the names of diameterApplications, sorted.
func applicationNames() []string {
	var names []string
	for name := range diameterApplications {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
