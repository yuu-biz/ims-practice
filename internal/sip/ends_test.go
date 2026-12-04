package sip

import (
	"net"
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
		// The lookup of a route to a link-local address on an interface
		// that does not exist fails: a host without IPv6 cannot make the
		// socket, and Linux refuses to connect one to a link-local
		// address without its interface. The end stays as the socket
		// reports it.
		{"sent from 0.0.0.0 where the route lookup fails",
			Capture{Transport: UDP, Sent: true, Source: netip.MustParseAddrPort("0.0.0.0:5060"), Destination: netip.MustParseAddrPort("[fe80::1%nosuchinterface]:5070")},
			netip.MustParseAddrPort("0.0.0.0:5060"), netip.MustParseAddrPort("[fe80::1%nosuchinterface]:5070")},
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

// An own end of [::] toward an IPv6 peer becomes the IPv6 address that
// the host sends from, which needs a host with IPv6.
func TestCaptureEndsOfIPv6(t *testing.T) {
	probe, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback})
	if err != nil {
		t.Skipf("this host has no IPv6 loopback address: %v", err)
	}
	probe.Close()
	loopback := func(port uint16) netip.AddrPort { return netip.AddrPortFrom(netip.IPv6Loopback(), port) }
	c := Capture{Transport: UDP, Sent: true, Source: netip.MustParseAddrPort("[::]:5060"), Destination: loopback(5070)}
	if source, destination := c.Ends(); source != loopback(5060) || destination != loopback(5070) {
		t.Errorf("Ends() = %v, %v; want %v, %v", source, destination, loopback(5060), loopback(5070))
	}
}
