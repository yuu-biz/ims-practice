package pcscf

import (
	"net/netip"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/agw"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// TestTheTerminationTowardsAUEWithoutNATFilters: the P-CSCF asks for
// Remote Source Address Filtering (TS 23.334 6.2.4) on the termination
// towards a UE whose Via names the address its requests come from, and
// for none towards a UE behind NAT, whose media comes from an address
// that its SDP cannot name (RFC 3261 18.2.1).
func TestTheTerminationTowardsAUEWithoutNATFilters(t *testing.T) {
	source := sip.Destination{Transport: sip.UDP, Addr: netip.MustParseAddrPort("172.28.0.110:5060")}
	for _, tc := range []struct {
		name   string
		sentBy string
		filter bool
	}{
		{"no NAT", "172.28.0.110:5060", true},
		{"no NAT, no port", "172.28.0.110", true},
		{"NAT", "10.0.0.5:5060", false},
		{"a host name", "ue.example.com:5060", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			relay := newFakeRelay()
			p := newPCSCF(t, Config{Host: "pcscf." + domain, Port: 5060}, nil, NewMemoryStore(), only(relay), quiet())
			if _, _, err := p.addContext("call", Association{Source: source, SentBy: tc.sentBy}, quiet()); err != nil {
				t.Fatal(err)
			}
			if len(relay.adds) != 1 {
				t.Fatalf("%d Adds, want 1", len(relay.adds))
			}
			for _, term := range relay.adds[0] {
				want := tc.filter && term.ID == agw.Access
				got := term.RemoteSourceAddressFiltering != nil && *term.RemoteSourceAddressFiltering
				if got != want {
					t.Errorf("the %s termination asks for filtering %v, want %v", term.ID, got, want)
				}
			}
		})
	}
}
