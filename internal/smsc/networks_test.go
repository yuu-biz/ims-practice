package smsc

import (
	"reflect"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/sgd"
	"github.com/yuu-biz/ims-practice/internal/sms"
)

// The subscriber of network B of the tests, PLMN 001/02, and the nodes
// of that network. All identities are fictitious.
const (
	dave     = "12025550151"
	otherEPC = "epc.mnc002.mcc001.3gppnetwork.org"
	otherIMS = "ims.mnc002.mcc001.3gppnetwork.org"
	ipsmgwB  = "ipsmgw." + otherIMS
)

// TS 23.003 19.2: both fields are three digits, and an MNC of two digits
// gets a zero in front. The second case is the example of that clause.
func TestRealm(t *testing.T) {
	for _, tc := range []struct {
		plmn PLMN
		want string
	}{
		{PLMN{MCC: "001", MNC: "01"}, "epc.mnc001.mcc001.3gppnetwork.org"},
		{PLMN{MCC: "234", MNC: "15"}, "epc.mnc015.mcc234.3gppnetwork.org"},
		{PLMN{MCC: "310", MNC: "410"}, "epc.mnc410.mcc310.3gppnetwork.org"},
	} {
		if got := tc.plmn.Realm(); got != tc.want {
			t.Errorf("%v: realm %q, want %q", tc.plmn, got, tc.want)
		}
	}
}

// numbering is the numbering of the SC of network A: the numbers of
// +1 202 555 01xx are of network A, but those of +1 202 555 015x, a
// range inside it, which are of network B.
var numbering = Numbering{Home: PLMN{MCC: "001", MNC: "01"}, Ranges: []NumberRange{
	{Prefix: "120255501", Network: PLMN{MCC: "001", MNC: "01"}},
	{Prefix: "1202555015", Network: PLMN{MCC: "001", MNC: "02"}},
}}

// The longest prefix that matches the number gives its network.
func TestNetworkOf(t *testing.T) {
	for _, tc := range []struct {
		msisdn string
		want   PLMN
		ok     bool
	}{
		{bob, PLMN{MCC: "001", MNC: "01"}, true},
		{dave, PLMN{MCC: "001", MNC: "02"}, true},
		{"12025550159", PLMN{MCC: "001", MNC: "02"}, true},
		{"12025550160", PLMN{MCC: "001", MNC: "01"}, true},
		{"442071838750", PLMN{}, false},
		{"1202555", PLMN{}, false},
	} {
		got, ok := numbering.NetworkOf(tc.msisdn)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: %v, %v, want %v, %v", tc.msisdn, got, ok, tc.want, tc.ok)
		}
	}
}

// otherNetworks is a network whose SC has the numbering of network A,
// and reaches network B through a DEA: deaHSS answers the S6c requests
// that go through the DEA, as the HSS of network B, and deaNodes the
// TFRs, as the serving nodes of network B.
type otherNetworks struct {
	*network
	deaHSS   *fakeHSS
	deaNodes *fakeNodes
}

func newOtherNetworks(t *testing.T) *otherNetworks {
	n := &otherNetworks{
		network: newNetwork(t),
		deaHSS:  &fakeHSS{answers: map[string]sgd.SendRoutingInfoForSMAnswer{}},
		deaNodes: &fakeNodes{answer: map[string]func(sgd.MTForwardShortMessageRequest) (sgd.MTForwardShortMessageAnswer, error){},
			silent: map[string]bool{}, gone: map[string]bool{}},
	}
	// The IP-SM-GW of network B answers the SRR in place of its HSS, with
	// an MT Correlation ID (TS 29.338 5.3.1.1.3, TS 23.204 6.4 step 3c).
	n.deaHSS.set(dave, sgd.SendRoutingInfoForSMAnswer{Result: diameter.Base(diameter.DiameterSuccess), UserName: "mt-correlation-1",
		ServingNode: &sgd.ServingNode{IPSMGWNumber: "12025550198", IPSMGWName: ipsmgwB, IPSMGWRealm: otherIMS}})
	n.deaNodes.set(ipsmgwB, accepts)
	// The SC of network A has no connection to the IP-SM-GW of network B.
	n.nodes.disconnect(ipsmgwB)
	n.sc = New(Config{Address: scAddress, HSSRealm: epcRealm, AnswerTimer: answerTimer,
		OtherNetworks: &OtherNetworks{Numbering: numbering, S6c: n.deaHSS, SGd: n.deaNodes}},
		n.store, n.nodes, n.hss, n.clock, quietLog)
	return n
}

// A short message for a subscriber of network B: both SRRs, the check
// of the recipient and the routing query of the delivery, go through the
// DEA with the realm of network B and no Destination-Host (TS 29.338
// 5.3.1.1.2), and none reaches the HSS of network A. The SC has no
// connection to the IP-SM-GW that the SRA names, so the TFR goes
// through the DEA, to that IP-SM-GW by name, for the MT Correlation ID.
func TestShortMessageForAnotherNetwork(t *testing.T) {
	n := newOtherNetworks(t)
	s := hello(t, dave, 9)
	s.StatusReportRequest = true
	if ofa := n.submit(dave, s); ofa.Result != diameter.Base(diameter.DiameterSuccess) {
		t.Fatalf("OFA = %+v, want success", ofa)
	}

	// The HSS of network A is asked only about Alice, for the status
	// report.
	for _, srr := range n.hss.srr {
		if srr.MSISDN != alice {
			t.Errorf("the HSS of network A got the SRR %+v", srr)
		}
	}
	if got := n.deaHSS.srrCount(); got != 2 {
		t.Fatalf("%d SRRs through the DEA, want 2", got)
	}
	for _, srr := range n.deaHSS.srr {
		if srr.DestinationRealm != otherEPC || srr.DestinationHost != "" || srr.MSISDN != dave || srr.SCAddress != scAddress {
			t.Errorf("SRR = %+v, want one for %s to the realm %s without a host", srr, dave, otherEPC)
		}
	}
	sent := n.deaNodes.sent()
	if len(sent) != 1 {
		t.Fatalf("%d TFRs through the DEA, want 1", len(sent))
	}
	if tfr := sent[0]; tfr.DestinationHost != ipsmgwB || tfr.DestinationRealm != otherIMS || tfr.UserName != "mt-correlation-1" {
		t.Errorf("TFR = %+v, want one to %s in %s for the MT Correlation ID", tfr, ipsmgwB, otherIMS)
	}
	// The status report goes to Alice, of network A, as ever.
	var report sms.StatusReport
	for _, tfr := range n.nodes.sent() {
		if r, ok := tpdu(t, tfr).(sms.StatusReport); ok {
			report = r
		}
	}
	if report.Status != sms.StatusReceivedBySME {
		t.Errorf("status report %+v, want TP-ST %d", report, sms.StatusReceivedBySME)
	}
}

// A subscriber of network A is asked about at the HSS of network A, as
// without number ranges, and a number that no range covers is refused
// with "invalid SME address": the SC has no HSS to ask about it.
func TestShortMessageForTheHomeNetworkAndForNoNetwork(t *testing.T) {
	n := newOtherNetworks(t)
	if ofa := n.submit(bob, hello(t, bob, 1)); ofa.Result != diameter.Base(diameter.DiameterSuccess) {
		t.Fatalf("OFA for Bob = %+v, want success", ofa)
	}
	if n.hss.srrCount() != 2 || n.deaHSS.srrCount() != 0 || len(n.deaNodes.sent()) != 0 {
		t.Errorf("Bob: %d SRRs to the HSS of network A and %d through the DEA, %d TFRs through the DEA; want 2, 0, 0",
			n.hss.srrCount(), n.deaHSS.srrCount(), len(n.deaNodes.sent()))
	}

	const unknown = "442071838750"
	ofa := n.submit(unknown, hello(t, unknown, 2))
	if ofa.Result != diameter.Experimental(sgd.DiameterErrorSMDeliveryFailure) || ofa.SMDeliveryFailureCause == nil ||
		ofa.SMDeliveryFailureCause.SMEnumeratedDeliveryFailureCause != sgd.InvalidSMEAddress {
		t.Errorf("OFA for a number of no range = %+v, want invalid SME address", ofa)
	}
	report, err := sms.ParseTPDU(sms.RPError{Direction: sms.NetworkToMS, UserData: ofa.SMRPUI})
	if err != nil || report.(sms.SubmitReport).FailureCause != sms.FCSInvalidSMEAddress {
		t.Errorf("SMS-SUBMIT-REPORT = %+v, %v, want TP-FCS %#x", report, err, sms.FCSInvalidSMEAddress)
	}
	if n.hss.srrCount() != 2 || n.deaHSS.srrCount() != 0 {
		t.Errorf("a number of no range was asked about")
	}
}

// How the TFR for a subscriber of network B goes: directly when the
// IP-SM-GW of network B has a connection to the SC, through the DEA when
// it has none, and to no other IP-SM-GW of network B when that one has
// not begun the delivery. A delivery that fails because the recipient is
// absent is reported to the HSS of network B, through the DEA.
func TestRoutingOfTheTFRToAnotherNetwork(t *testing.T) {
	const second = "ipsmgw-2." + otherIMS
	tooBusy := answerWith(diameter.Base(diameter.DiameterTooBusy))
	for _, tc := range []struct {
		name  string
		setUp func(*otherNetworks)
		// direct and throughDEA are the nodes that the TFRs went to on each
		// way; kept is whether the short message waits for a retry; rdr
		// whether an RDR went through the DEA.
		direct, throughDEA []string
		kept, rdr          bool
	}{
		{"no connection to the IP-SM-GW", func(*otherNetworks) {}, nil, []string{ipsmgwB}, false, false},
		{"a connection to the IP-SM-GW", func(n *otherNetworks) {
			n.nodes.gone[ipsmgwB] = false
			n.nodes.set(ipsmgwB, accepts)
		}, []string{ipsmgwB}, nil, false, false},
		{"the IP-SM-GW too busy", func(n *otherNetworks) {
			n.deaNodes.set(ipsmgwB, tooBusy)
			n.deaNodes.set(second, accepts)
			// Even a connection to another IP-SM-GW of network B is not
			// used for the TFR that the HSS gave to the first.
			n.nodes.set(second, accepts)
		}, nil, []string{ipsmgwB}, true, false},
		{"the DEA unavailable", func(n *otherNetworks) { n.deaNodes.disconnect(ipsmgwB) }, nil, nil, true, false},
		{"the recipient absent", func(n *otherNetworks) { n.deaNodes.set(ipsmgwB, absent) }, nil, []string{ipsmgwB}, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := newOtherNetworks(t)
			tc.setUp(n)
			n.submit(dave, hello(t, dave, 4))

			hosts := func(tfrs []sgd.MTForwardShortMessageRequest) []string {
				var hosts []string
				for _, tfr := range tfrs {
					hosts = append(hosts, tfr.DestinationHost)
				}
				return hosts
			}
			if got := hosts(n.nodes.sent()); !reflect.DeepEqual(got, tc.direct) {
				t.Errorf("TFRs on a connection of the SC to %v, want %v", got, tc.direct)
			}
			if got := hosts(n.deaNodes.sent()); !reflect.DeepEqual(got, tc.throughDEA) {
				t.Errorf("TFRs through the DEA to %v, want %v", got, tc.throughDEA)
			}
			reports := n.deaHSS.reports()
			if got := len(reports) > 0; got != tc.rdr {
				t.Errorf("RDRs through the DEA: %+v, want some: %v", reports, tc.rdr)
			}
			for _, rdr := range reports {
				if rdr.DestinationRealm != otherEPC || rdr.DestinationHost != "" || rdr.UserIdentifier.MSISDN != dave {
					t.Errorf("RDR = %+v, want one for %s to the realm %s without a host", rdr, dave, otherEPC)
				}
			}
			if got := len(n.hss.reports()); got != 0 {
				t.Errorf("the HSS of network A got %d RDRs, want none", got)
			}
			before := len(n.nodes.sent()) + len(n.deaNodes.sent()) + len(n.deaHSS.srr)
			n.advance(DefaultRetrySchedule[0])
			if retried := len(n.nodes.sent())+len(n.deaNodes.sent())+len(n.deaHSS.srr) > before; retried != tc.kept {
				t.Errorf("retried = %v, want %v", retried, tc.kept)
			}
		})
	}
}
