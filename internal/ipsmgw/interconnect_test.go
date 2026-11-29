package ipsmgw_test

import (
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/ipsmgw"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/sms"
)

// This file holds the short message that the SC hands over for a user
// of another IMS network.

const peerUser = "sip:+12025550151@ims.mnc002.mcc001.3gppnetwork.org;user=phone"

func withIBCF(t *testing.T) ipsmgw.Config {
	t.Helper()
	u, err := sip.ParseURI("sip:" + ibcfHost + ":5060")
	if err != nil {
		t.Fatal(err)
	}
	return ipsmgw.Config{IBCF: u}
}

// TestDeliveryToAnotherNetworkLeavesThroughTheIBCF: the MESSAGE for a
// user of another network has the IBCF on top of Route and the SC as
// its sender, by its number, and the delivery ends when that network
// accepts the MESSAGE.
func TestDeliveryToAnotherNetworkLeavesThroughTheIBCF(t *testing.T) {
	h := newHarnessWith(t, ipsmgw.NewMemoryStore(), time.Minute, func(*sip.Message) int { return 202 }, withIBCF(t))
	h.g.Deliver(ipsmgw.Delivery{Reference: "ref-peer", Recipient: peerUser, TPDU: deliver})
	mt := h.next()
	checkHeaders(t, mt, map[string]string{
		"Route":               "<sip:" + ibcfHost + ":5060;lr>",
		"To":                  "<" + peerUser + ">",
		"P-Asserted-Identity": "<tel:+12025550100>",
		"Accept-Contact":      "*;+g.3gpp.smsip;require;explicit",
	})
	if routes := mt.GetAll("Route"); len(routes) != 1 || routes[0] != "<sip:"+ibcfHost+":5060;lr>" {
		t.Errorf("Route = %q, want the IBCF alone", routes)
	}
	if from, err := sip.ParseNameAddr(mt.Get("From")); err != nil || from.URI != "tel:+12025550100" {
		t.Errorf("From = %q, want the SC", mt.Get("From"))
	}
	if mt.RequestURI != peerUser {
		t.Errorf("Request-URI = %s", mt.RequestURI)
	}
	if data, ok := parseRP(t, mt).(sms.RPDataNetworkToMS); !ok || data.OriginatorAddress != scAddress {
		t.Errorf("RP = %+v, want RP-DATA from the SC", parseRP(t, mt))
	}
	if got := h.nextReport(); got != (reported{"ref-peer", ipsmgw.Forwarded}) {
		t.Errorf("SC heard %+v", got)
	}
}

// TestDeliveryInTheHomeNetworkWithAnIBCF: a user of the home network
// gets the MESSAGE through the entry point, as without an IBCF.
func TestDeliveryInTheHomeNetworkWithAnIBCF(t *testing.T) {
	h := newHarnessWith(t, ipsmgw.NewMemoryStore(), time.Minute, answerOK, withIBCF(t))
	h.g.Deliver(ipsmgw.Delivery{Reference: "ref", Recipient: bobTel, TPDU: deliver})
	checkHeaders(t, h.next(), map[string]string{"Route": "<sip:" + domain + ";lr>", "P-Asserted-Identity": "<" + ownURI + ">"})
}
