package hss

import (
	"slices"
	"testing"

	"github.com/fiorix/go-diameter/v4/diam"

	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/sgd"
)

// The names of the home network of the test HSS, beside realm, and of
// another network, MNC 002 of the same MCC.
const (
	// epcRealm is the realm of TS 23.003 19.2 of the home network, which
	// the HSS processes beside realm.
	epcRealm = "epc.mnc001.mcc001.3gppnetwork.org"

	otherEPC = "epc.mnc002.mcc001.3gppnetwork.org"
)

// RFC 6733 6.1.4: the HSS processes the requests for the realms of the
// home network, the home network domain and the realm of TS 23.003 19.2
// that a node of another network names (TS 29.338 5.3.1.1.2). A request
// for a realm of another network, or for another host, is not for the
// HSS, which is no agent and answers DIAMETER_UNABLE_TO_DELIVER (RFC
// 6733 6.1).
func TestRequestsForTheRealmsOfTheHomeNetwork(t *testing.T) {
	n := newS6cNetwork(t)
	srr := func(host, destinationRealm string) *diam.Message {
		return n.requestFromSC(t, sgd.SendRoutingInfoForSMRequest{
			Header:            diameter.NewHeader(n.scNode, host, destinationRealm),
			MSISDN:            msisdnA,
			SupportedFeatures: sgd.SMSFSupport,
			SCAddress:         scAddress,
		}.Message())
	}

	for _, destinationRealm := range []string{realm, epcRealm, "EPC.MNC001.MCC001.3GPPNETWORK.ORG"} {
		a, err := sgd.ParseSendRoutingInfoForSMAnswer(srr("", destinationRealm))
		if err != nil || a.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) {
			t.Errorf("SRR for %s: SRA = %v, %v, want DIAMETER_ERROR_ABSENT_USER from the HSS", destinationRealm, a.Result, err)
		}
	}
	if u := n.subscriber(t); !slices.Equal(u.MessageWaitingData, []string{scAddress}) {
		t.Errorf("message waiting data = %v, want the SC address", u.MessageWaitingData)
	}

	for _, c := range []struct{ what, host, realm string }{
		{"a realm of another network", "", otherEPC},
		{"another HSS", "hss-2." + realm, realm},
	} {
		answer := srr(c.host, c.realm)
		a, err := sgd.ParseSendRoutingInfoForSMAnswer(answer)
		if err != nil || a.Result != diameter.Base(diameter.DiameterUnableToDeliver) ||
			answer.Header.CommandFlags&diam.ErrorFlag == 0 {
			t.Errorf("SRR for %s: SRA = %v, %v with flags %#x, want DIAMETER_UNABLE_TO_DELIVER with the E bit",
				c.what, a.Result, err, answer.Header.CommandFlags)
		}
	}
}
