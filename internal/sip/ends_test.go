package sip

import (
	"net/netip"
	"testing"
)

// The ends of a capture name hosts: the own end of a socket that listens
// on every interface is the address that the host sends from toward the
// other end, and an IPv4 address in its IPv6 form comes back as IPv4.
func TestCaptureEndsNameHosts(t *testing.T) {
	loopback := func(port uint16) netip.AddrPort { return netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port) }
	mapped := func(port uint16) netip.AddrPort {
		return netip.AddrPortFrom(netip.AddrFrom16(netip.MustParseAddr("127.0.0.1").As16()), port)
	}
	for _, tc := range []struct {
		name                string
		capture             Capture
		source, destination netip.AddrPort
	}{
		{"sent from 0.0.0.0 to an IPv4 address in its IPv6 form",
			Capture{Transport: UDP, Sent: true, Source: netip.MustParseAddrPort("0.0.0.0:5060"), Destination: mapped(5070)},
			loopback(5060), loopback(5070)},
		{"received on [::]",
			Capture{Transport: UDP, Source: loopback(5070), Destination: netip.MustParseAddrPort("[::]:5060")},
			loopback(5070), loopback(5060)},
		{"sent from an address of the host",
			Capture{Transport: UDP, Sent: true, Source: netip.MustParseAddrPort("192.0.2.10:5060"), Destination: loopback(5070)},
			netip.MustParseAddrPort("192.0.2.10:5060"), loopback(5070)},
		{"received over TCP",
			Capture{Transport: TCP, Source: netip.MustParseAddrPort("192.0.2.20:41234"), Destination: netip.MustParseAddrPort("192.0.2.10:5060")},
			netip.MustParseAddrPort("192.0.2.20:41234"), netip.MustParseAddrPort("192.0.2.10:5060")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source, destination := tc.capture.Ends()
			if source != tc.source || destination != tc.destination {
				t.Errorf("Ends() = %v, %v; want %v, %v", source, destination, tc.source, tc.destination)
			}
		})
	}
}
