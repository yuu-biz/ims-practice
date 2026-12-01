package diameter

import (
	"bytes"
	"net"
	"reflect"
	"testing"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/avp"
	"github.com/fiorix/go-diameter/v4/diam/datatype"
	"github.com/fiorix/go-diameter/v4/diam/dict"
)

// roundTrip encodes m to wire format and decodes it again, as the peer
// on the other end would.
func roundTrip(t *testing.T, m *diam.Message) *diam.Message {
	t.Helper()
	var buf bytes.Buffer
	if _, err := m.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	got, err := diam.ReadMessage(&buf, dict.Default)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestMessagesRoundTripToEvents(t *testing.T) {
	local := Identity{OriginHost: hss, OriginRealm: realm}
	ip := net.IPv4(172, 20, 0, 2)
	ids := MessageIDs{HopByHop: 0x11, EndToEnd: 0x22}

	tests := []struct {
		name string
		msg  *diam.Message
		want Event
	}{
		{"CER", capabilitiesExchangeRequest(local, []uint32{ApplicationIDCx}, ip, ids),
			RConnCER{Request: ids, OriginHost: hss, ApplicationIDs: []uint32{ApplicationIDCx}}},
		{"CEA", capabilitiesExchangeAnswer(local, []uint32{ApplicationIDCx}, ip, ids, DiameterNoCommonApplication),
			RcvCEA{ResultCode: DiameterNoCommonApplication, OriginHost: hss, ApplicationIDs: []uint32{ApplicationIDCx}}},
		{"DWR", deviceWatchdogRequest(local, ids), RcvDWR{Request: ids}},
		{"DWA", deviceWatchdogAnswer(local, ids), RcvDWA{}},
		{"DPR", disconnectPeerRequest(local, ids, Busy), RcvDPR{Request: ids, Cause: Busy}},
		{"DPA", disconnectPeerAnswer(local, ids), RcvDPA{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseEvent(roundTrip(t, tt.msg))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("event = %#v, want %#v", got, tt.want)
			}
			if name := commandName(tt.msg); name != tt.name {
				t.Errorf("command name = %q, want %q", name, tt.name)
			}
		})
	}
}

// The CER is the first thing a learner reads in a capture, so check
// that it carries the AVPs of RFC 6733 5.3.1 in order.
func TestCapabilitiesExchangeRequestAVPs(t *testing.T) {
	local := Identity{OriginHost: scscf, OriginRealm: realm}
	m := roundTrip(t, capabilitiesExchangeRequest(local, []uint32{ApplicationIDCx}, net.IPv4(172, 20, 0, 3), MessageIDs{HopByHop: 1, EndToEnd: 1}))
	want := []string{
		"Origin-Host", "Origin-Realm", "Host-IP-Address", "Vendor-Id",
		"Product-Name", "Supported-Vendor-Id", "Vendor-Specific-Application-Id",
	}
	var got []string
	for _, a := range m.AVP {
		d, err := dict.Default.FindAVP(0, a.Code)
		if err != nil {
			t.Fatalf("AVP %d not in the base dictionary", a.Code)
		}
		got = append(got, d.Name)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("AVPs = %v, want %v", got, want)
	}
	if !isRequest(m) || m.Header.CommandCode != 257 || m.Header.ApplicationID != 0 {
		t.Errorf("header = %+v, want a request with Command-Code 257 and Application-ID 0", m.Header)
	}
	if a, err := m.FindAVP(avp.HostIPAddress, 0); err != nil || !net.IP(a.Data.(datatype.Address)).Equal(net.IPv4(172, 20, 0, 3)) {
		t.Errorf("Host-IP-Address = %v, want 172.20.0.3", a)
	}
	if a, err := m.FindAVP(avp.SupportedVendorID, 0); err != nil || a.Data.(datatype.Unsigned32) != datatype.Unsigned32(VendorID3GPP) {
		t.Errorf("Supported-Vendor-Id = %v, want %d", a, VendorID3GPP)
	}
}

// A node advertises one Vendor-Specific-Application-Id per application
// it supports, and nothing else.
func TestCapabilitiesAdvertiseEveryApplicationOfTheNode(t *testing.T) {
	local := Identity{OriginHost: hss, OriginRealm: realm}
	apps := []uint32{ApplicationIDCx, ApplicationIDSh}
	m := roundTrip(t, capabilitiesExchangeAnswer(local, apps, net.IPv4(172, 20, 0, 2), MessageIDs{}, DiameterSuccess))
	if got := applicationIDs(m); !reflect.DeepEqual(got, apps) {
		t.Errorf("advertised %v, want %v", got, apps)
	}
}

// RFC 6733 6.1.4: a request is for local consumption when its
// Destination-Host names the node, when it names no Destination-Host
// and a realm that the node processes locally, or when it names
// neither. One that names another host is not, whatever its realm.
func TestLocalConsumption(t *testing.T) {
	const host = "hss.ims.mnc001.mcc001.3gppnetwork.org"
	realms := []string{"ims.mnc001.mcc001.3gppnetwork.org", "epc.mnc001.mcc001.3gppnetwork.org"}
	request := func(destinationHost, destinationRealm string) *diam.Message {
		m := diam.NewRequest(8388647, 16777312, dict.Default)
		if destinationHost != "" {
			m.NewAVP(avp.DestinationHost, avp.Mbit, 0, datatype.DiameterIdentity(destinationHost))
		}
		if destinationRealm != "" {
			m.NewAVP(avp.DestinationRealm, avp.Mbit, 0, datatype.DiameterIdentity(destinationRealm))
		}
		return roundTrip(t, m)
	}
	for _, c := range []struct {
		name        string
		host, realm string
		local       bool
	}{
		{"the own realm", "", "ims.mnc001.mcc001.3gppnetwork.org", true},
		{"another realm processed locally, in other case", "", "EPC.mnc001.mcc001.3gppnetwork.org", true},
		{"a realm of another network", "", "epc.mnc002.mcc001.3gppnetwork.org", false},
		{"the node itself, in another realm", host, "epc.mnc002.mcc001.3gppnetwork.org", true},
		{"another host of the own realm", "hss-2.ims.mnc001.mcc001.3gppnetwork.org", "ims.mnc001.mcc001.3gppnetwork.org", false},
		{"neither", "", "", true},
	} {
		if got := LocalConsumption(request(c.host, c.realm), host, realms); got != c.local {
			t.Errorf("%s: LocalConsumption = %v, want %v", c.name, got, c.local)
		}
	}
}

// TestProtocolErrorAnswerKeepsTheProxiableBit: the answer-message of RFC
// 6733 7.2 sets the E bit, and the P bit as the request had it (6.2). A
// request of an application that agents may forward, such as a UAR of
// Cx (command 300, TS 29.229 6.1.1), has the P bit; a CER, which goes to
// the peer alone, does not.
func TestProtocolErrorAnswerKeepsTheProxiableBit(t *testing.T) {
	local := Identity{OriginHost: "dea.example.net", OriginRealm: "example.net"}
	for _, c := range []struct {
		name    string
		request *diam.Message
		want    uint8
	}{
		{"a UAR", NewRequest(ApplicationIDCx, 300), diam.ErrorFlag | diam.ProxiableFlag},
		{"a CER", diam.NewRequest(diam.CapabilitiesExchange, 0, dict.Default), diam.ErrorFlag},
	} {
		answer := ProtocolErrorAnswer(local, c.request, DiameterUnableToDeliver)
		if got := answer.Header.CommandFlags; got != c.want {
			t.Errorf("%s: flags %#x, want %#x", c.name, got, c.want)
		}
	}
}
