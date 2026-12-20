package pcscf

import (
	"net/netip"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/agw"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// TestBothTerminationsFilter: the P-CSCF asks for Remote Source Address
// Filtering (TS 23.334 6.2.4) on both terminations of a context. The
// termination towards a UE whose Via names the address its requests come
// from filters on the address of the UE's SDP, and latches no more (TS
// 23.334 5.4) once the SDP has named that address. The one towards a UE
// behind NAT, whose media comes from
// an address that its SDP cannot name (RFC 3261 18.2.1), filters on the
// address its signalling comes from, the NAT's, and latches onto the
// first packet the filter passes. The termination towards the network
// filters on the address of the SDP and does not latch.
func TestBothTerminationsFilter(t *testing.T) {
	source := sip.Destination{Transport: sip.UDP, Addr: netip.MustParseAddrPort("172.28.0.110:5060")}
	for _, tc := range []struct {
		name   string
		sentBy string
		nat    bool
	}{
		{"no NAT", "172.28.0.110:5060", false},
		{"no NAT, no port", "172.28.0.110", false},
		{"NAT", "10.0.0.5:5060", true},
		{"a host name", "ue.example.com:5060", true},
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
				if term.RemoteSourceAddressFiltering == nil || !*term.RemoteSourceAddressFiltering {
					t.Errorf("the %s termination asks for no filtering", term.ID)
				}
				// The access termination latches as an Add without a
				// latching does, until the first SDP shows where the
				// UE sends from (relatching).
				wantSource, wantLatch := netip.Addr{}, agw.NAPTOff
				if term.ID == agw.Access {
					wantLatch = ""
					if tc.nat {
						wantSource = source.Addr.Addr()
					}
				}
				if term.RemoteSourceAddress != wantSource {
					t.Errorf("the %s termination filters on %v, want %v", term.ID, term.RemoteSourceAddress, wantSource)
				}
				if term.Latch != wantLatch {
					t.Errorf("the %s termination asks for the latching %q, want %q", term.ID, term.Latch, wantLatch)
				}
			}
		})
	}
}

// TestRelatchingFollowsWhereTheSDPOfTheUESays: the access termination
// towards a UE that is not behind NAT stops latching once the UE's SDP
// names the address it signals from, and latches again only when an SDP
// names another address. Towards a UE behind NAT, it latches again for
// each move of the UE's media (TS 23.334 6.2.3).
func TestRelatchingFollowsWhereTheSDPOfTheUESays(t *testing.T) {
	ue := netip.MustParseAddr("172.28.0.110")
	at := func(addr string) netip.AddrPort { return netip.MustParseAddrPort(addr) }
	atUE, movedAtUE, elsewhere, movedElsewhere := at("172.28.0.110:4000"), at("172.28.0.110:4002"), at("192.0.2.10:4000"), at("192.0.2.10:4002")
	noNAT, nat := &RelayContext{UE: ue}, &RelayContext{NAT: ue}
	for _, tc := range []struct {
		name     string
		rc       *RelayContext
		side     agw.TerminationID
		from, to netip.AddrPort
		want     agw.Latch
	}{
		{"no NAT, the first SDP at the UE", noNAT, agw.Access, netip.AddrPort{}, atUE, agw.NAPTOff},
		{"no NAT, a move at the UE", noNAT, agw.Access, atUE, movedAtUE, ""},
		{"no NAT, the same SDP", noNAT, agw.Access, atUE, atUE, ""},
		{"no NAT, a move away from the UE", noNAT, agw.Access, atUE, elsewhere, agw.NAPTRelatch},
		{"no NAT, back at the UE", noNAT, agw.Access, elsewhere, atUE, agw.NAPTOff},
		{"no NAT, the first SDP elsewhere", noNAT, agw.Access, netip.AddrPort{}, elsewhere, ""},
		{"no NAT, a move elsewhere", noNAT, agw.Access, elsewhere, movedElsewhere, agw.NAPTRelatch},
		{"NAT, the first SDP", nat, agw.Access, netip.AddrPort{}, elsewhere, ""},
		{"NAT, a move", nat, agw.Access, elsewhere, movedElsewhere, agw.NAPTRelatch},
		{"the core termination", noNAT, agw.Core, atUE, elsewhere, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := relatching(tc.rc, tc.side, tc.from, tc.to); got != tc.want {
				t.Errorf("relatching from %v to %v = %q, want %q", tc.from, tc.to, got, tc.want)
			}
		})
	}
}
