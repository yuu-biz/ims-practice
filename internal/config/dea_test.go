package config

import (
	"reflect"
	"strings"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/sgd"
)

// deaYAML is the DEA of network A: it sends what is for network B to
// the DEA of network B, the S6c requests of its own EPC realm to its
// HSS, and the S6c and SGd requests of its IMS realm by their
// Destination-Host to the nodes that connect to it. The nodes of network
// A connect to it on 172.28.0.92, and the DEA of network B on
// 172.28.2.12, its address on the link between the networks.
const deaYAML = `
node: dea-a
roles: [dea]
home_domain: ims.mnc001.mcc001.3gppnetwork.org
diameter:
  origin_host: dea.epc.mnc001.mcc001.3gppnetwork.org
  origin_realm: epc.mnc001.mcc001.3gppnetwork.org
  listen: 172.28.0.92:3868
  peers:
    - {address: dea.nni.mnc002.example.net:3868, origin_host: dea.epc.mnc002.mcc001.3gppnetwork.org, kind: dea}
    - {address: hss:3868, origin_host: hss.ims.mnc001.mcc001.3gppnetwork.org, kind: hss}
dea:
  external_listen: 172.28.2.12:3868
  routes:
    - realm: epc.mnc002.mcc001.3gppnetwork.org
      peers: [dea.epc.mnc002.mcc001.3gppnetwork.org]
    - realm: ims.mnc002.mcc001.3gppnetwork.org
      peers: [DEA.epc.mnc002.mcc001.3gppnetwork.org]
    - realm: epc.mnc001.mcc001.3gppnetwork.org
      applications: [s6c]
      peers: [hss.ims.mnc001.mcc001.3gppnetwork.org]
    - realm: ims.mnc001.mcc001.3gppnetwork.org
      applications: [s6c, sgd]
`

func TestParseDEA(t *testing.T) {
	cfg, err := Parse(strings.NewReader(deaYAML))
	if err != nil {
		t.Fatal(err)
	}
	const deaB, hss = "dea.epc.mnc002.mcc001.3gppnetwork.org", "hss.ims.mnc001.mcc001.3gppnetwork.org"
	want := diameter.RoutingTable{Routes: []diameter.Route{
		{Realm: "epc.mnc002.mcc001.3gppnetwork.org", Peers: []string{deaB}},
		{Realm: "ims.mnc002.mcc001.3gppnetwork.org", Peers: []string{"DEA.epc.mnc002.mcc001.3gppnetwork.org"}},
		{Realm: "epc.mnc001.mcc001.3gppnetwork.org", Applications: []uint32{sgd.ApplicationIDS6c}, Peers: []string{hss}},
		{Realm: "ims.mnc001.mcc001.3gppnetwork.org", Applications: []uint32{sgd.ApplicationIDS6c, sgd.ApplicationIDSGd}},
	}}
	if cfg.DEA == nil || !reflect.DeepEqual(cfg.DEA.Routes, want) || cfg.DEA.ExternalListen != "172.28.2.12:3868" {
		t.Errorf("DEA = %+v, want the routes %+v and the listener on the link", cfg.DEA, want)
	}
	d := cfg.Diameter
	if d == nil || d.Listen != "172.28.0.92:3868" || len(d.Peers) != 2 || d.Peers[0].Kind != PeerDEA || d.Peers[1].Kind != PeerHSS {
		t.Errorf("Diameter = %+v, want the listener and the two peers", d)
	}

	withDefault := deaYAML + "  default_route: {peers: [dea.epc.mnc002.mcc001.3gppnetwork.org]}\n"
	cfg, err = Parse(strings.NewReader(withDefault))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.DEA.Routes.Default; !reflect.DeepEqual(got, []string{deaB}) {
		t.Errorf("default entry %v, want the DEA of network B", got)
	}
	onlyDefault := deaYAML[:strings.Index(deaYAML, "  routes:")] + "  default_route: {peers: [dea.epc.mnc002.mcc001.3gppnetwork.org]}\n"
	if _, err := Parse(strings.NewReader(onlyDefault)); err != nil {
		t.Errorf("a table of the default entry alone: %v", err)
	}
}

func TestParseDEARejects(t *testing.T) {
	tests := []struct {
		name    string
		old     string
		new     string
		wantErr string
	}{
		{"a Diameter role beside it", "roles: [dea]", "roles: [dea, hss]", "cannot also be hss"},
		{"no listener", "  listen: 172.28.0.92:3868\n", "", "listen: required for the hss, sc, epc and dea roles"},
		{"no listener towards other networks", "  external_listen: 172.28.2.12:3868\n", "", "dea: external_listen: required"},
		{"an internal listener on every address", "listen: 172.28.0.92:3868", "listen: 0.0.0.0:3868",
			`dea: diameter.listen: "0.0.0.0:3868" must be one address of its network`},
		{"an internal listener on a name", "listen: 172.28.0.92:3868", "listen: dea.epc.mnc001.mcc001.3gppnetwork.org:3868",
			`dea: diameter.listen: "dea.epc.mnc001.mcc001.3gppnetwork.org:3868" must be one address of its network`},
		{"an external listener on every address", "external_listen: 172.28.2.12:3868", "external_listen: '[::]:3868'",
			`dea: external_listen: "[::]:3868" must be one address of its network`},
		{"both sides on one address", "external_listen: 172.28.2.12:3868", "external_listen: 172.28.0.92:3869",
			"dea: external_listen: must be another address than that of diameter.listen"},
		{"a peer of kind sc", "kind: hss}", "kind: sc}", `not "sc"`},
		{"an unknown application", "applications: [s6c]", "applications: [s6a]", `unknown application "s6a" (known: cx, rx, s6c, sgd, sh)`},
		{"a next hop that is no peer", "peers: [hss.ims.mnc001.mcc001.3gppnetwork.org]", "peers: [hss-2.ims.mnc001.mcc001.3gppnetwork.org]",
			`routes[2].peers[0]: "hss-2.ims.mnc001.mcc001.3gppnetwork.org" is the origin_host of no peer`},
		{"a next hop twice", "peers: [hss.ims.mnc001.mcc001.3gppnetwork.org]",
			"peers: [hss.ims.mnc001.mcc001.3gppnetwork.org, HSS.ims.mnc001.mcc001.3gppnetwork.org]", "routes[2].peers[1]: \"HSS.ims.mnc001.mcc001.3gppnetwork.org\" listed twice"},
		{"a route without a realm", "    - realm: epc.mnc001.mcc001.3gppnetwork.org\n", "    - realm: \"\"\n", "routes[2].realm: required"},
		{"two routes of one realm for every application", "    - realm: ims.mnc002", "    - realm: EPC.mnc002.mcc001.3gppnetwork.org\n      peers: [dea.epc.mnc002.mcc001.3gppnetwork.org]\n    - realm: ims.mnc002",
			`routes[1]: another route has realm "EPC.mnc002.mcc001.3gppnetwork.org" for the same application`},
		{"two routes of one realm for one application", "      applications: [s6c, sgd]", "      applications: [s6c, sgd]\n    - realm: ims.mnc001.mcc001.3gppnetwork.org\n      applications: [sgd]",
			`routes[4]: another route has realm "ims.mnc001.mcc001.3gppnetwork.org" for the same application`},
		{"a default entry without peers", "      applications: [s6c, sgd]\n", "      applications: [s6c, sgd]\n  default_route: {peers: []}\n", "default_route.peers: at least one peer"},
		{"a default entry of no peer", "      applications: [s6c, sgd]\n", "      applications: [s6c, sgd]\n  default_route: {peers: [other.example]}\n", `default_route.peers[0]: "other.example" is the origin_host of no peer`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			yaml := strings.Replace(deaYAML, tt.old, tt.new, 1)
			if yaml == deaYAML {
				t.Fatalf("test edit %q did not apply", tt.old)
			}
			_, err := Parse(strings.NewReader(yaml))
			if err == nil {
				t.Fatalf("Parse accepted:\n%s", yaml)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %q, want it to mention %q", err, tt.wantErr)
			}
		})
	}
	if _, err := Parse(strings.NewReader(deaYAML[:strings.Index(deaYAML, "  routes:")] + "  routes: []\n")); err == nil ||
		!strings.Contains(err.Error(), "dea: routes: at least one route, or a default_route, is required") {
		t.Errorf("a table without a route: %v", err)
	}
	if _, err := Parse(strings.NewReader(deaYAML[:strings.Index(deaYAML, "dea:\n")])); err == nil ||
		!strings.Contains(err.Error(), "dea: required for the dea role") {
		t.Errorf("a dea role without its section: %v", err)
	}
	// Only the dea role reaches the DEA of another network.
	if _, err := Parse(strings.NewReader(strings.Replace(scscfYAML, "kind: hss", "kind: dea", 1))); err == nil ||
		!strings.Contains(err.Error(), "only the dea role reaches the DEA of another network") {
		t.Errorf("an S-CSCF with a peer of kind dea: %v", err)
	}
}
