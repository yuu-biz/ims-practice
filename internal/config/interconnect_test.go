package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/hss"
	"github.com/yuu-biz/ims-practice/internal/sgd"
)

// The files of deploy/interconnect, the two interconnected networks.

// defaultProfiles are the profiles that deploy/interconnect/compose.yaml
// mounts as peer-profile.yaml next to each IBCF's file when neither
// IBCF_A_PROFILE nor IBCF_B_PROFILE names another.
var defaultProfiles = map[string]string{
	"a/ibcf.yaml": "network-b.yaml",
	"b/ibcf.yaml": "network-a.yaml",
}

func TestInterconnectConfigsLoad(t *testing.T) {
	files, err := filepath.Glob("../../deploy/interconnect/*/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var nodes int
	for _, f := range files {
		dir := filepath.Base(filepath.Dir(f))
		if dir == "profiles" {
			continue
		}
		nodes++
		name := dir + "/" + filepath.Base(f)
		t.Run(name, func(t *testing.T) {
			path := f
			if profile, ok := defaultProfiles[name]; ok {
				path = withProfile(t, f, filepath.Join("../../deploy/interconnect/profiles", profile))
			}
			if _, err := Load(path); err != nil {
				t.Error(err)
			}
		})
	}
	if nodes == 0 {
		t.Fatal("no node files in deploy/interconnect")
	}
}

// withProfile copies the node's file into a directory of its own, with
// profile as its peer-profile.yaml, as Compose mounts them.
func withProfile(t *testing.T, node, profile string) string {
	t.Helper()
	dir := t.TempDir()
	for src, dst := range map[string]string{node: "node.yaml", profile: "peer-profile.yaml"} {
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, dst), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "node.yaml")
}

// TestInterconnectProfilesLoad: every agreement in profiles/, those of
// the scenarios with mismatched profiles and the TTC example among them, is a valid
// profile.
func TestInterconnectProfilesLoad(t *testing.T) {
	files, err := filepath.Glob("../../deploy/interconnect/profiles/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 5 {
		t.Fatalf("profiles: %v", files)
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			if _, err := LoadProfile(f); err != nil {
				t.Error(err)
			}
		})
	}
}

// TestInterconnectHomeIBCFIsInTheHomeDomain: the S-CSCF of network A
// names the IBCF of network A. It is generated from deploy/compose
// (deploy/interconnect/changes.go), which does not know the domain that
// its own file sets.
func TestInterconnectHomeIBCFIsInTheHomeDomain(t *testing.T) {
	home, err := Load("../../deploy/interconnect/a/scscf.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if ibcf := home.SCSCF.IBCF; ibcf.Host != "ibcf."+home.HomeDomain || ibcf.Port != 5060 {
		t.Errorf("IBCF = %+v, want ibcf.%s:5060", ibcf, home.HomeDomain)
	}
}

// interconnectNetwork is the SMS nodes of one of the two networks of
// deploy/interconnect, and a number of one of its subscribers.
type interconnectNetwork struct {
	dir                  string
	dea, sc, ipsmgw, hss Config
	subscriber           string
}

func loadInterconnectNetwork(t *testing.T, dir, subscriber string) interconnectNetwork {
	t.Helper()
	n := interconnectNetwork{dir: dir, subscriber: subscriber}
	for name, cfg := range map[string]*Config{"dea.yaml": &n.dea, "sc.yaml": &n.sc, "ipsmgw.yaml": &n.ipsmgw, "hss.yaml": &n.hss} {
		c, err := Load(filepath.Join("../../deploy/interconnect", dir, name))
		if err != nil {
			t.Fatal(err)
		}
		*cfg = c
	}
	return n
}

// peerOfKind is the origin_host of the peer of kind in c, or empty.
func peerOfKind(c Config, kind PeerKind) string {
	for _, p := range c.Diameter.Peers {
		if p.Kind == kind {
			return p.OriginHost
		}
	}
	return ""
}

// TestInterconnectShortMessagesGoThroughTheDEAs: the files of both
// networks agree on the way of a short message for the other network.
// The SC finds the network of the other's subscriber by its number
// ranges and sends to its DEA; the DEA sends the realm of TS 23.003 19.2
// of the other network to the other DEA, which sends it to its HSS, a
// realm that HSS processes; the TFR reaches the IP-SM-GW by its name,
// which is connected to its DEA; and the HSS alerts the SC of the other
// network by the name and the realm of that SC, through its DEA.
func TestInterconnectShortMessagesGoThroughTheDEAs(t *testing.T) {
	a := loadInterconnectNetwork(t, "a", "12025550101")
	b := loadInterconnectNetwork(t, "b", "12025550151")
	for _, pair := range [][2]interconnectNetwork{{a, b}, {b, a}} {
		home, other := pair[0], pair[1]
		t.Run(home.dir, func(t *testing.T) {
			dea := home.dea.Diameter.Identity.OriginHost
			otherDEA := other.dea.Diameter.Identity.OriginHost
			if got := peerOfKind(home.sc, PeerDEA); got != dea {
				t.Errorf("the SC reaches the DEA %q, want %q", got, dea)
			}
			if got := peerOfKind(home.ipsmgw, PeerDEA); got != dea {
				t.Errorf("the IP-SM-GW is connected to the DEA %q, want %q", got, dea)
			}
			if got := peerOfKind(home.dea, PeerDEA); got != otherDEA {
				t.Errorf("the DEA reaches the DEA %q, want %q", got, otherDEA)
			}
			network, ok := home.sc.SC.Numbering.NetworkOf(other.subscriber)
			if !ok || network.Realm() != other.hss.HSS.HomeNetworkRealm {
				t.Fatalf("the SC gives %s the network %v, whose realm the HSS of the other network does not process (%s)",
					other.subscriber, network, other.hss.HSS.HomeNetworkRealm)
			}
			if own, ok := home.sc.SC.Numbering.NetworkOf(home.subscriber); !ok || own.Realm() != home.hss.HSS.HomeNetworkRealm {
				t.Errorf("the SC gives its own subscriber %s the network %v", home.subscriber, own)
			}
			routes := home.dea.DEA.Routes
			for _, realm := range []string{network.Realm(), other.sc.Diameter.Identity.OriginRealm} {
				if r, ok := routes.Lookup(realm, sgd.ApplicationIDS6c); !ok || !slices.Equal(r.Peers, []string{otherDEA}) {
					t.Errorf("the DEA routes %s to %v, want the other DEA", realm, r.Peers)
				}
			}
			if r, ok := other.dea.DEA.Routes.Lookup(network.Realm(), sgd.ApplicationIDS6c); !ok ||
				!slices.Equal(r.Peers, []string{other.hss.Diameter.Identity.OriginHost}) || peerOfKind(other.dea, PeerHSS) != r.Peers[0] {
				t.Errorf("the other DEA routes %s to %v, want its HSS", network.Realm(), r.Peers)
			}
			// The TFR names the IP-SM-GW, which the other DEA reaches by
			// the Destination-Host alone.
			gw := other.ipsmgw.Diameter.Identity
			if r, ok := other.dea.DEA.Routes.Lookup(gw.OriginRealm, sgd.ApplicationIDSGd); !ok || len(r.Peers) != 0 {
				t.Errorf("the other DEA routes the realm of %s to %v, want its Destination-Host alone", gw.OriginHost, r.Peers)
			}
			// The DEA is a peer of the HSS in a realm that the HSS
			// processes, which makes it the DEA of the HSS.
			if realm := home.dea.Diameter.Identity.OriginRealm; realm != home.hss.HSS.HomeNetworkRealm {
				t.Errorf("the DEA is in %s, not a realm of the HSS (%s)", realm, home.hss.HSS.HomeNetworkRealm)
			}
			sc := other.sc.Diameter.Identity
			i := slices.IndexFunc(home.hss.HSS.ServiceCentres, func(c hss.ServiceCentre) bool { return c.Address == other.sc.SC.Address })
			if i < 0 {
				t.Fatalf("the HSS knows no service centre %s", other.sc.SC.Address)
			}
			if c := home.hss.HSS.ServiceCentres[i]; !slices.Equal(c.Hosts, []string{sc.OriginHost}) || c.Realm != sc.OriginRealm {
				t.Errorf("the HSS alerts the service centre %s at %v in %s, want %s in %s", c.Address, c.Hosts, c.Realm, sc.OriginHost, sc.OriginRealm)
			}
		})
	}
}
