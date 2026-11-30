package hss

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/avp"
	"github.com/fiorix/go-diameter/v4/diam/datatype"

	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/sgd"
	"github.com/yuu-biz/ims-practice/internal/sh"
)

// scAddress is the E.164 number of the service centre, a fictitious
// one, as it appears in the SC-Address of every S6c request.
const scAddress = "12025550100"

// scHost is the Diameter identity of the SC, which runs the SMS-GMSC
// that sends the SRR and the SMS-IWMSC that takes the ALR (TS 23.040
// 4.1).
const scHost = "sc." + realm

// s6cNetwork is the shNetwork with the SC connected to the HSS over S6c
// as well, as the two roles would run.
type s6cNetwork struct {
	shNetwork
	scNode *diameter.Node
	scPeer *diameter.Peer
	// alerts carries the ALRs that reach the SC.
	alerts chan sgd.AlertServiceCentreRequest
	// refuse makes the SC answer each ALR with a failure.
	refuse *atomic.Bool
}

func newS6cNetwork(t *testing.T) s6cNetwork {
	t.Helper()
	return newS6cNetworkOf(t, []string{scHost})
}

// newS6cNetworkOf is newS6cNetwork with an HSS that knows scHosts as
// the instances of the service centre, of which only scHost runs.
func newS6cNetworkOf(t *testing.T, scHosts []string) s6cNetwork {
	t.Helper()
	n := newShNetworkOf(t, scHosts)
	node := diameter.NewNode(diameter.Identity{OriginHost: scHost, OriginRealm: realm},
		[]uint32{sgd.ApplicationIDS6c}, diameter.Timers{Watchdog: time.Minute, Reconnect: 50 * time.Millisecond, Answer: 2 * time.Second}, quiet())
	sc := s6cNetwork{shNetwork: n, scNode: node, alerts: make(chan sgd.AlertServiceCentreRequest, 8), refuse: new(atomic.Bool)}
	// The SMS-IWMSC side of the SC: it takes the alerts of the HSS and
	// answers them.
	node.Handle(func(request *diam.Message) *diam.Message {
		alr, err := sgd.ParseAlertServiceCentreRequest(request)
		if err != nil {
			return sgd.AlertServiceCentreAnswer{Result: diameter.Base(diameter.DiameterUnableToComply)}.Message(request, node.Identity())
		}
		sc.alerts <- alr
		if sc.refuse.Load() {
			return sgd.AlertServiceCentreAnswer{Result: diameter.Base(diameter.DiameterUnableToComply)}.Message(request, node.Identity())
		}
		return sgd.AlertServiceCentreAnswer{Result: success}.Message(request, node.Identity())
	})
	sc.scPeer = node.Connect(diameter.PeerConfig{Address: n.server.Addr(), OriginHost: "hss." + realm})
	t.Cleanup(sc.scPeer.Stop)
	return sc
}

// alert waits for one ALR to reach the SC.
func (n s6cNetwork) alert(t *testing.T) sgd.AlertServiceCentreRequest {
	t.Helper()
	select {
	case alr := <-n.alerts:
		return alr
	case <-time.After(5 * time.Second):
		t.Fatal("no ALR reached the service centre")
		return sgd.AlertServiceCentreRequest{}
	}
}

// noAlert reports that no ALR reaches the SC for a while.
func (n s6cNetwork) noAlert(t *testing.T) {
	t.Helper()
	select {
	case alr := <-n.alerts:
		t.Fatalf("an ALR reached the service centre: %+v", alr)
	case <-time.After(200 * time.Millisecond):
	}
}

// srr sends a routing info query for msisdn, as the SMS-GMSC of the SC
// does before each delivery attempt.
func (n s6cNetwork) srr(t *testing.T, msisdn string) sgd.SendRoutingInfoForSMAnswer {
	t.Helper()
	a, err := sgd.ParseSendRoutingInfoForSMAnswer(n.requestFromSC(t, sgd.SendRoutingInfoForSMRequest{
		Header:            diameter.NewHeader(n.scNode, "", realm),
		MSISDN:            msisdn,
		SupportedFeatures: sgd.SMSFSupport,
		SCAddress:         scAddress,
	}.Message()))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// requestFromSC sends m from the SC to the HSS, waiting for the
// CER/CEA if the connection is not open yet.
func (n s6cNetwork) requestFromSC(t *testing.T, m *diam.Message) *diam.Message {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		answer, err := n.scPeer.Request(context.Background(), m)
		if errors.Is(err, diameter.ErrPeerUnavailable) && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		return answer
	}
}

// rdr reports how a delivery through the IP-SM-GW ended, as the
// IP-SM-GW does after each TFR (TS 23.204 6.5 step 7, 6.5a step 17).
func (n s6cNetwork) rdr(t *testing.T, msisdn string, cause sgd.SMDeliveryCause) sgd.ReportSMDeliveryStatusAnswer {
	t.Helper()
	return n.rdrWithFlags(t, msisdn, cause, 0)
}

func (n s6cNetwork) rdrWithFlags(t *testing.T, msisdn string, cause sgd.SMDeliveryCause, flags sgd.RDRFlags) sgd.ReportSMDeliveryStatusAnswer {
	t.Helper()
	a, err := sgd.ParseReportSMDeliveryStatusAnswer(n.request(t, deliveryStatusReport(diameter.NewHeader(n.node, "", realm), msisdn, scAddress, cause, flags)))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// rdrFromSC reports the same as the SMS-GMSC of the SC does, over the
// connection of the SC, with header.
func (n s6cNetwork) rdrFromSC(t *testing.T, header diameter.Header, msisdn string, cause sgd.SMDeliveryCause) sgd.ReportSMDeliveryStatusAnswer {
	t.Helper()
	a, err := sgd.ParseReportSMDeliveryStatusAnswer(n.requestFromSC(t, deliveryStatusReport(header, msisdn, scAddress, cause, 0)))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// deliveryStatusReport is an RDR of a delivery through the IP-SM-GW for
// msisdn from the service centre at sc, which ended with cause.
func deliveryStatusReport(header diameter.Header, msisdn, sc string, cause sgd.SMDeliveryCause, flags sgd.RDRFlags) *diam.Message {
	return sgd.ReportSMDeliveryStatusRequest{
		Header:         header,
		UserIdentifier: sgd.UserIdentifier{MSISDN: msisdn},
		SCAddress:      sc,
		SMDeliveryOutcome: sgd.SMDeliveryOutcome{
			IPSMGWSMDeliveryOutcome: &sgd.NodeSMDeliveryOutcome{SMDeliveryCause: cause},
		},
		RDRFlags: flags,
	}.Message()
}

// register puts the IP-SM-GW of the test network in the HSS for the
// user, as the Sh update after an IMS registration does.
func (n s6cNetwork) register(t *testing.T) {
	t.Helper()
	if r := n.pur(t, sh.UserIdentity{PublicIdentity: impu}, []sh.DataReference{sh.SMSRegistrationInfo},
		smsRegistrationOverS6c(ipsmgwNumber)); r != success {
		t.Fatalf("PUR = %v", r)
	}
}

// waitForSubscriber waits until the HSS holds a subscriber that want
// accepts, which the alerts in the background need.
func (n s6cNetwork) waitForSubscriber(t *testing.T, what string, want func(Subscriber) bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		u := n.subscriber(t)
		if want(u) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: message waiting data = %v, UNRI = %v, MCEF = %v", what, u.MessageWaitingData, u.UNRI, u.MCEF)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// subscriber reads what the HSS stored for the user of impi.
func (n s6cNetwork) subscriber(t *testing.T) Subscriber {
	t.Helper()
	u, ok, err := n.hss.store.Subscriber(context.Background(), impi)
	if err != nil || !ok {
		t.Fatalf("subscriber = %v, %v", ok, err)
	}
	return u
}

// routeRecords are the identities in the Route-Records of m.
func routeRecords(m *diam.Message) []string {
	var hosts []string
	for _, a := range m.AVP {
		if a.Code == avp.RouteRecord {
			hosts = append(hosts, string(a.Data.(datatype.DiameterIdentity)))
		}
	}
	return hosts
}

// identityOf is the DiameterIdentity of the AVP code of m, or "".
func identityOf(m *diam.Message, code uint32) string {
	a, err := m.FindAVP(code, 0)
	if err != nil {
		return ""
	}
	return string(a.Data.(datatype.DiameterIdentity))
}

// TS 29.338 5.3.1.1.3 and TS 23.204 6.4 step 3a: for a user that has an
// IP-SM-GW registered, the HSS acts as a Diameter proxy and forwards the
// routing info query of the SMS-GMSC to that IP-SM-GW, by its Diameter
// identity from the registration. The query keeps the Origin-Host and
// the End-to-End Identifier of the SMS-GMSC and carries a Route-Record
// of the peer it came from (RFC 6733 6.1.9); the SMS-GMSC gets the
// answer of the IP-SM-GW, with its address and the MT Correlation ID in
// place of the IMSI (TS 23.204 6.4 step 3c), on the Hop-by-Hop
// Identifier of its query (RFC 6733 6.2.2).
func TestSendRoutingInfoIsForwardedToTheRegisteredIPSMGW(t *testing.T) {
	n := newS6cNetwork(t)
	n.register(t)

	query := sgd.SendRoutingInfoForSMRequest{
		Header:            diameter.NewHeader(n.scNode, "", realm),
		MSISDN:            msisdnA,
		SupportedFeatures: sgd.SMSFSupport,
		SCAddress:         scAddress,
	}.Message()
	answer := n.requestFromSC(t, query)
	forwarded := n.ipsmgw.next(t)
	if rr := routeRecords(forwarded); len(rr) != 1 || rr[0] != scHost {
		t.Errorf("Route-Record = %v, want [%s], the peer the query came from", rr, scHost)
	}
	if o := identityOf(forwarded, avp.OriginHost); o != scHost {
		t.Errorf("Origin-Host = %q, want the SMS-GMSC's", o)
	}
	if h, r := identityOf(forwarded, avp.DestinationHost), identityOf(forwarded, avp.DestinationRealm); h != ipsmgwHost || r != realm {
		t.Errorf("destination = %q, %q, want the IP-SM-GW of the registration", h, r)
	}
	if forwarded.Header.EndToEndID != query.Header.EndToEndID || forwarded.Header.CommandFlags&diam.RetransmittedFlag != 0 {
		t.Errorf("End-to-End Identifier %#x and flags %#x, want the SMS-GMSC's %#x and no T flag",
			forwarded.Header.EndToEndID, forwarded.Header.CommandFlags, query.Header.EndToEndID)
	}
	if srr, err := sgd.ParseSendRoutingInfoForSMRequest(forwarded); err != nil || srr.MSISDN != msisdnA || srr.SCAddress != scAddress {
		t.Errorf("forwarded query = %+v, %v; want the one of the SMS-GMSC", srr, err)
	}

	a, err := sgd.ParseSendRoutingInfoForSMAnswer(answer)
	if err != nil {
		t.Fatal(err)
	}
	if a.Result != success || identityOf(answer, avp.OriginHost) != ipsmgwHost {
		t.Fatalf("SRA = %v from %q, want the success of the IP-SM-GW", a.Result, identityOf(answer, avp.OriginHost))
	}
	want := &sgd.ServingNode{IPSMGWNumber: ipsmgwNumber, IPSMGWName: ipsmgwHost, IPSMGWRealm: realm}
	if a.ServingNode == nil || *a.ServingNode != *want {
		t.Errorf("Serving-Node = %+v, want %+v", a.ServingNode, want)
	}
	if a.UserName != mtCorrelationID || a.MWDStatus != nil {
		t.Errorf("User-Name = %q, MWD-Status = %v; want the MT Correlation ID alone", a.UserName, mwdStatus(a.MWDStatus))
	}
	// Nothing failed, so nothing waits at a service centre.
	if u := n.subscriber(t); len(u.MessageWaitingData) != 0 || u.UNRI {
		t.Errorf("message waiting data = %v, UNRI = %v", u.MessageWaitingData, u.UNRI)
	}
}

// srrFromIPSMGW sends the routing info query of the IP-SM-GW itself,
// which it sends for a user it does not know before it answers a
// forwarded one (TS 24.341 5.3.3.3).
func (n s6cNetwork) srrFromIPSMGW(t *testing.T, msisdn string) sgd.SendRoutingInfoForSMAnswer {
	t.Helper()
	a, err := sgd.ParseSendRoutingInfoForSMAnswer(n.request(t, sgd.SendRoutingInfoForSMRequest{
		Header:    diameter.NewHeader(n.node, "", realm),
		MSISDN:    msisdn,
		SCAddress: scAddress,
	}.Message()))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// TS 23.204 6.4 NOTE 1 and 5.3.2: the HSS does not forward the query of
// the IP-SM-GW itself, and answers it with the IMSI and the serving node
// it has (TS 29.338 5.2.1.3).
func TestSendRoutingInfoOfTheIPSMGWIsNotForwarded(t *testing.T) {
	n := newS6cNetwork(t)
	n.register(t)
	a := n.srrFromIPSMGW(t, msisdnA)
	if a.Result != success || a.ServingNode == nil || a.ServingNode.IPSMGWName != ipsmgwHost {
		t.Fatalf("SRA = %v with %+v, want the serving node of the HSS", a.Result, a.ServingNode)
	}
	if a.UserName != "001010000000001" {
		t.Errorf("User-Name = %q, want the IMSI", a.UserName)
	}
	n.ipsmgw.none(t)
}

// TS 29.338 Table 5.2.1.1-2: the HSS puts the IMSI in User-Name of a
// successful SRA, and of a DIAMETER_ERROR_ABSENT_USER answer to an
// IP-SM-GW while UNRI is not set. The IMSI tells the IP-SM-GW that the
// user is absent in the CS and PS domains but not marked unreachable in
// the IMS (TS 29.002 17.7.7). An HSS that serves those domains sets MNRF
// or MNRG for the absent user of the query itself, not UNRI (TS 29.338
// 5.2.1.3), so the IMSI goes by UNRI as the query found it. The SMS-GMSC
// gets the MT Correlation ID of the IP-SM-GW in place of the IMSI, and
// no User-Name with an absent user.
func TestSendRoutingInfoGivesTheIPSMGWTheIMSIOfAnAbsentUser(t *testing.T) {
	const imsiA = "001010000000001"
	absent := diameter.Experimental(sgd.DiameterErrorAbsentUser)
	for _, tc := range []struct {
		name       string
		fromIPSMGW bool
		// registered has the IP-SM-GW registered for the user when the
		// query comes, and unri has it report before that a delivery found
		// the user absent.
		registered, unri bool
		flags            sgd.SRRFlags
		result           diameter.Result
		userName         string
		// waiting is whether the address of the SC is in the message
		// waiting data after the query.
		waiting bool
	}{
		{"IP-SM-GW, success", true, true, false, 0, success, imsiA, false},
		{"IP-SM-GW, absent user, UNRI clear", true, false, false, 0, absent, imsiA, true},
		{"IP-SM-GW, absent user, UNRI clear, single attempt", true, false, false, sgd.SRRSingleAttemptDelivery, absent, imsiA, false},
		{"IP-SM-GW, absent user, UNRI set", true, true, true, 0, absent, "", true},
		{"IP-SM-GW, absent user, UNRI set, no registration", true, false, true, 0, absent, "", true},
		{"SMS-GMSC, success", false, true, false, 0, success, mtCorrelationID, false},
		{"SMS-GMSC, absent user, UNRI clear", false, false, false, 0, absent, "", true},
		{"SMS-GMSC, absent user, UNRI clear, single attempt", false, false, false, sgd.SRRSingleAttemptDelivery, absent, "", false},
		{"SMS-GMSC, absent user, UNRI set", false, true, true, 0, absent, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := newS6cNetwork(t)
			if tc.registered || tc.unri {
				n.register(t)
			}
			if tc.unri {
				if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseAbsentUser); a.Result != success {
					t.Fatalf("RDA = %v", a.Result)
				}
			}
			if !tc.registered && tc.unri {
				// The UE deregistered, and the IP-SM-GW took its
				// registration out of the HSS.
				if r := n.pur(t, sh.UserIdentity{PublicIdentity: impu}, []sh.DataReference{sh.SMSRegistrationInfo},
					smsRegistrationOverS6c("")); r != success {
					t.Fatalf("PUR = %v", r)
				}
			}
			if u := n.subscriber(t); u.UNRI != tc.unri {
				t.Fatalf("before the query, UNRI = %v", u.UNRI)
			}

			query := sgd.SendRoutingInfoForSMRequest{MSISDN: msisdnA, SCAddress: scAddress, SRRFlags: tc.flags}
			var answer *diam.Message
			if tc.fromIPSMGW {
				query.Header = diameter.NewHeader(n.node, "", realm)
				answer = n.request(t, query.Message())
			} else {
				query.Header = diameter.NewHeader(n.scNode, "", realm)
				answer = n.requestFromSC(t, query.Message())
			}
			a, err := sgd.ParseSendRoutingInfoForSMAnswer(answer)
			if err != nil {
				t.Fatal(err)
			}
			if a.Result != tc.result || a.UserName != tc.userName {
				t.Errorf("SRA = %v with User-Name %q, want %v with %q", a.Result, a.UserName, tc.result, tc.userName)
			}
			if waiting := slices.Contains(n.subscriber(t).MessageWaitingData, scAddress); waiting != tc.waiting {
				t.Errorf("the address of the SC in the message waiting data = %v, want %v", waiting, tc.waiting)
			}
		})
	}
}

// An SMS-GMSC that writes the name of the IP-SM-GW in Origin-Host of a
// query for an absent user gets no IMSI: the HSS tells the IP-SM-GW by
// the peer the query came from (TS 29.338 Table 5.2.1.1-2).
func TestAbsentUserQueryThatNamesTheIPSMGWFromAnotherPeerGetsNoIMSI(t *testing.T) {
	n := newS6cNetwork(t)
	header := diameter.NewHeader(n.scNode, "", realm)
	header.OriginHost = ipsmgwHost
	a, err := sgd.ParseSendRoutingInfoForSMAnswer(n.requestFromSC(t,
		sgd.SendRoutingInfoForSMRequest{Header: header, MSISDN: msisdnA, SCAddress: scAddress}.Message()))
	if err != nil {
		t.Fatal(err)
	}
	if a.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) || a.UserName != "" {
		t.Errorf("SRA = %v with User-Name %q, want DIAMETER_ERROR_ABSENT_USER without one", a.Result, a.UserName)
	}
}

// This HSS sets UNRI for the absent user of a query, in place of MNRF and
// MNRG (the SIMPLIFIED note of sendRoutingInfoForSM). A second query of
// the IP-SM-GW for the same absent user then finds UNRI set and gets no
// IMSI, where an HSS that keeps the flags apart would send it again.
func TestASecondAbsentUserQueryOfTheIPSMGWGetsNoIMSI(t *testing.T) {
	n := newS6cNetwork(t)
	var names []string
	for range 2 {
		a, err := sgd.ParseSendRoutingInfoForSMAnswer(n.request(t, sgd.SendRoutingInfoForSMRequest{
			Header: diameter.NewHeader(n.node, "", realm), MSISDN: msisdnA, SCAddress: scAddress}.Message()))
		if err != nil {
			t.Fatal(err)
		}
		if a.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) {
			t.Fatalf("SRA = %v, want DIAMETER_ERROR_ABSENT_USER", a.Result)
		}
		names = append(names, a.UserName)
	}
	if names[0] != "001010000000001" || names[1] != "" {
		t.Errorf("User-Name of the two answers = %q, want the IMSI and then none", names)
	}
}

// TS 23.040 3.2.7a and RFC 6733 6.7.1: the HSS tells the query of an
// IP-SM-GW by the peer it came from. A query of the SMS-GMSC that writes
// the IP-SM-GW's name in Origin-Host is still forwarded, and the SMS-GMSC
// gets the MT Correlation ID, not the IMSI.
func TestSendRoutingInfoThatNamesTheIPSMGWFromAnotherPeerIsForwarded(t *testing.T) {
	n := newS6cNetwork(t)
	n.register(t)
	header := diameter.NewHeader(n.scNode, "", realm)
	header.OriginHost = ipsmgwHost
	a, err := sgd.ParseSendRoutingInfoForSMAnswer(n.requestFromSC(t, sgd.SendRoutingInfoForSMRequest{
		Header:            header,
		MSISDN:            msisdnA,
		SupportedFeatures: sgd.SMSFSupport,
		SCAddress:         scAddress,
	}.Message()))
	if err != nil {
		t.Fatal(err)
	}
	n.ipsmgw.next(t)
	if a.UserName != mtCorrelationID {
		t.Errorf("User-Name = %q, want the MT Correlation ID of the IP-SM-GW", a.UserName)
	}
}

// TS 29.338 5.3.3.8: a successful SRA of the HSS tells what the HSS holds
// for the user in the message waiting data, as the SC that the query
// names sees it: whether its address is there, and whether MCEF is set.
// The answer for a user that nothing waits for, and one where only
// another service centre waits without MCEF, carry no MWD-Status, which
// says the same as its SC-Address Not included bit alone. The HSS
// answers a query that names a serving node itself only for the
// IP-SM-GW; that of an SMS-GMSC is forwarded.
func TestSendRoutingInfoTellsTheMessageWaitingStatus(t *testing.T) {
	n := newS6cNetwork(t)
	n.register(t)
	other := "12025550200"
	for _, tc := range []struct {
		name    string
		waiting []string
		mcef    bool
		want    *sgd.MWDStatus
	}{
		{"nothing waits", nil, false, nil},
		{"the SC waits", []string{scAddress}, false, new(sgd.MWDStatus(0))},
		{"the SC waits for memory", []string{scAddress}, true, new(sgd.MWDMCEFSet)},
		{"another SC waits for memory", []string{other}, true, new(sgd.MWDSCAddressNotIncluded | sgd.MWDMCEFSet)},
		{"another SC waits", []string{other}, false, nil},
	} {
		u := n.subscriber(t)
		u.MessageWaitingData, u.MCEF = tc.waiting, tc.mcef
		if err := n.hss.store.Put(context.Background(), u); err != nil {
			t.Fatal(err)
		}
		a := n.srrFromIPSMGW(t, msisdnA)
		if a.Result != success || a.ServingNode == nil {
			t.Fatalf("%s: SRA = %v with %+v, want success with the IP-SM-GW", tc.name, a.Result, a.ServingNode)
		}
		if !reflect.DeepEqual(a.MWDStatus, tc.want) {
			t.Errorf("%s: MWD-Status = %v, want %v", tc.name, mwdStatus(a.MWDStatus), mwdStatus(tc.want))
		}
	}
}

// mwdStatus shows an MWD-Status that may be absent.
func mwdStatus(s *sgd.MWDStatus) string {
	if s == nil {
		return "none"
	}
	return fmt.Sprintf("%#b", *s)
}

// TS 29.338 5.2.1.3: with no node registered for MT SMS the HSS answers
// DIAMETER_ERROR_ABSENT_USER and keeps the SC address, so that the
// alert can reach the SC later.
func TestSendRoutingInfoWithoutAServingNodeKeepsTheSCAddress(t *testing.T) {
	n := newS6cNetwork(t)
	a := n.srr(t, msisdnA)
	if want := diameter.Experimental(sgd.DiameterErrorAbsentUser); a.Result != want {
		t.Fatalf("SRA = %v, want %v", a.Result, want)
	}
	if a.ServingNode != nil {
		t.Errorf("Serving-Node = %+v, want none", a.ServingNode)
	}
	u := n.subscriber(t)
	if len(u.MessageWaitingData) != 1 || u.MessageWaitingData[0] != scAddress {
		t.Errorf("message waiting data = %v, want [%s]", u.MessageWaitingData, scAddress)
	}
	if !u.UNRI {
		t.Error("UNRI = false, want true")
	}

	// A second attempt from the same SC does not add the address twice.
	n.srr(t, msisdnA)
	if u := n.subscriber(t); len(u.MessageWaitingData) != 1 {
		t.Errorf("after a second query, message waiting data = %v", u.MessageWaitingData)
	}
}

// An IP-SM-GW whose Diameter identity the HSS does not have cannot be
// named to an SMS-GMSC, which would have nowhere to send the TFR.
func TestSendRoutingInfoNeedsTheIPSMGWDiameterIdentity(t *testing.T) {
	n := newS6cNetwork(t)
	if r := n.pur(t, sh.UserIdentity{PublicIdentity: impu}, []sh.DataReference{sh.SMSRegistrationInfo},
		smsRegistration(ipsmgwNumber)); r != success {
		t.Fatalf("PUR = %v", r)
	}
	if a := n.srr(t, msisdnA); a.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) {
		t.Errorf("SRA = %v, want absent user", a.Result)
	}
}

func TestSendRoutingInfoForAnUnknownNumber(t *testing.T) {
	n := newS6cNetwork(t)
	a := n.srr(t, "12025550188")
	if want := diameter.Experimental(sgd.DiameterErrorUserUnknown); a.Result != want {
		t.Errorf("SRA = %v, want %v", a.Result, want)
	}
}

// TS 23.040 3.2.6 items 1a to 1e and TS 23.204 6.5a step 17: a delivery
// that the IP-SM-GW reports found the user absent puts the SC address
// into the message waiting data and sets UNRI; one that the UE refused
// for want of memory sets MCEF and clears UNRI, because the UE is
// reachable and only free memory helps. The user has no IP-SM-GW
// registered, as after a registration without the SMS over IP
// capability: the HSS takes the report of any IP-SM-GW of the realm.
func TestReportSMDeliveryStatusKeepsTheSCAddress(t *testing.T) {
	n := newS6cNetwork(t)
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseAbsentUser); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	u := n.subscriber(t)
	if len(u.MessageWaitingData) != 1 || u.MessageWaitingData[0] != scAddress || !u.UNRI || u.MCEF {
		t.Fatalf("after an absent user: MWD %v, UNRI %v, MCEF %v", u.MessageWaitingData, u.UNRI, u.MCEF)
	}

	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseUEMemoryCapacityExceeded); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	u = n.subscriber(t)
	if len(u.MessageWaitingData) != 1 || u.UNRI || !u.MCEF {
		t.Fatalf("after a full memory: MWD %v, UNRI %v, MCEF %v", u.MessageWaitingData, u.UNRI, u.MCEF)
	}

	// A transfer that succeeded takes the address out again (TS 29.338
	// 5.2.3.1).
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseSuccessfulTransfer); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	if u := n.subscriber(t); len(u.MessageWaitingData) != 0 {
		t.Errorf("after a successful transfer: MWD %v", u.MessageWaitingData)
	}
}

// TS 29.338 5.2.3.4: a message waiting list that is full is refused, so
// that the SC knows that only its own retries are left.
func TestReportSMDeliveryStatusWithAFullMessageWaitingList(t *testing.T) {
	n := newS6cNetwork(t)
	u := n.subscriber(t)
	// Other service centres, none of them the one that now reports.
	for i := range maxMessageWaitingData {
		u.MessageWaitingData = append(u.MessageWaitingData, "1202555020"+string(rune('0'+i)))
	}
	if err := n.hss.store.Put(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseAbsentUser)
	if want := diameter.Experimental(sgd.DiameterErrorMWDListFull); a.Result != want {
		t.Errorf("RDA = %v, want %v", a.Result, want)
	}
	// The flag is still set, so that the user's return still alerts the
	// service centres that did fit.
	if u := n.subscriber(t); !u.UNRI {
		t.Error("UNRI = false, want true")
	}
}

// A cause the HSS does not know leaves the message waiting data as it
// is, rather than counting as a delivery that succeeded.
func TestReportSMDeliveryStatusWithAnUnknownCause(t *testing.T) {
	n := newS6cNetwork(t)
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseAbsentUser); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCause(99)); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	if u := n.subscriber(t); len(u.MessageWaitingData) != 1 || !u.UNRI {
		t.Errorf("message waiting data = %v, UNRI = %v", u.MessageWaitingData, u.UNRI)
	}
}

func TestReportSMDeliveryStatusForAnUnknownNumber(t *testing.T) {
	n := newS6cNetwork(t)
	a := n.rdr(t, "12025550188", sgd.SMDeliveryCauseAbsentUser)
	if want := diameter.Experimental(sgd.DiameterErrorUserUnknown); a.Result != want {
		t.Errorf("RDA = %v, want %v", a.Result, want)
	}
}

// TS 23.204 6.5 step 8, 6.5a step 19 and 5.3.2: the HSS takes the
// reports of the IP-SM-GW instead of the ones of the SMS-GMSC, and
// ignores what the SMS-GMSC reports. It still answers that report as TS
// 29.338 5.2.3.4 has it: success for a user it knows, whatever the
// report says, and DIAMETER_ERROR_USER_UNKNOWN for one it does not. The
// HSS tells the report of the IP-SM-GW by the peer it came from, so one
// of the SMS-GMSC that writes the name of the IP-SM-GW in Origin-Host is
// ignored too.
func TestReportSMDeliveryStatusOfTheSMSGMSCChangesNothing(t *testing.T) {
	n := newS6cNetwork(t)
	n.register(t)
	asIPSMGW := diameter.NewHeader(n.scNode, "", realm)
	asIPSMGW.OriginHost = ipsmgwHost
	for _, header := range []diameter.Header{diameter.NewHeader(n.scNode, "", realm), asIPSMGW} {
		for _, cause := range []sgd.SMDeliveryCause{sgd.SMDeliveryCauseAbsentUser, sgd.SMDeliveryCauseUEMemoryCapacityExceeded} {
			if a := n.rdrFromSC(t, header, msisdnA, cause); a.Result != success {
				t.Errorf("RDA of the SMS-GMSC from %s for %v = %v, want %v", header.OriginHost, cause, a.Result, success)
			}
			if u := n.subscriber(t); len(u.MessageWaitingData) != 0 || u.UNRI || u.MCEF {
				t.Fatalf("after the report of the SMS-GMSC from %s for %v: MWD %v, UNRI %v, MCEF %v",
					header.OriginHost, cause, u.MessageWaitingData, u.UNRI, u.MCEF)
			}
		}
	}
	if a := n.rdrFromSC(t, diameter.NewHeader(n.scNode, "", realm), "12025550188", sgd.SMDeliveryCauseAbsentUser); a.Result != diameter.Experimental(sgd.DiameterErrorUserUnknown) {
		t.Errorf("RDA of the SMS-GMSC for an unknown number = %v, want DIAMETER_ERROR_USER_UNKNOWN", a.Result)
	}

	// Nor does a report of the SMS-GMSC that the short message got through
	// clear what the report of the IP-SM-GW set.
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseUEMemoryCapacityExceeded); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	if a := n.rdrFromSC(t, diameter.NewHeader(n.scNode, "", realm), msisdnA, sgd.SMDeliveryCauseSuccessfulTransfer); a.Result != success {
		t.Errorf("RDA of the SMS-GMSC = %v", a.Result)
	}
	if u := n.subscriber(t); len(u.MessageWaitingData) != 1 || !u.MCEF {
		t.Errorf("after the report of the SMS-GMSC that the short message got through: MWD %v, MCEF %v", u.MessageWaitingData, u.MCEF)
	}
	n.noAlert(t)
}

// TS 23.204 6.5 step 8 and 6.5a step 19 have the HSS ignore the report
// of the SMS-GMSC for a delivery through an IP-SM-GW, which reports
// itself. A report of a delivery through an MME, or an SMSF, has no
// IP-SM-GW that reports in its place, and the HSS acts on it (TS 29.338
// 5.2.3.4, TS 23.040 3.2.6).
func TestReportSMDeliveryStatusOfTheSMSGMSCForAnotherNodeIsKept(t *testing.T) {
	for _, tt := range []struct {
		name    string
		outcome func(*sgd.NodeSMDeliveryOutcome) sgd.SMDeliveryOutcome
	}{
		{"MME", func(o *sgd.NodeSMDeliveryOutcome) sgd.SMDeliveryOutcome {
			return sgd.SMDeliveryOutcome{MMESMDeliveryOutcome: o}
		}},
		{"SMSF", func(o *sgd.NodeSMDeliveryOutcome) sgd.SMDeliveryOutcome {
			return sgd.SMDeliveryOutcome{SMSF3GPPSMDeliveryOutcome: o}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			n := newS6cNetwork(t)
			a, err := sgd.ParseReportSMDeliveryStatusAnswer(n.requestFromSC(t, sgd.ReportSMDeliveryStatusRequest{
				Header:            diameter.NewHeader(n.scNode, "", realm),
				UserIdentifier:    sgd.UserIdentifier{MSISDN: msisdnA},
				SCAddress:         scAddress,
				SMDeliveryOutcome: tt.outcome(&sgd.NodeSMDeliveryOutcome{SMDeliveryCause: sgd.SMDeliveryCauseAbsentUser}),
			}.Message()))
			if err != nil || a.Result != success {
				t.Fatalf("RDA = %v, %v", a.Result, err)
			}
			if u := n.subscriber(t); len(u.MessageWaitingData) != 1 || u.MessageWaitingData[0] != scAddress || !u.UNRI {
				t.Errorf("after the report of the SMS-GMSC through the %s: MWD %v, UNRI %v", tt.name, u.MessageWaitingData, u.UNRI)
			}
		})
	}
}

// The whole store and deliver round inside the home network, as far as
// the HSS sees it: a delivery finds no node, the SC address stays, the
// user registers again, and the HSS alerts the SC (TS 23.040 3.2.6 item
// 2c, TS 23.204 6.5b step 2, TS 29.338 5.2.2).
func TestRegistrationAlertsTheServiceCentre(t *testing.T) {
	n := newS6cNetwork(t)
	if a := n.srr(t, msisdnA); a.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) {
		t.Fatalf("SRA = %v", a.Result)
	}
	// Waiting for the first answer opens the SC's connection, over which
	// the alert then travels back.
	n.noAlert(t)

	n.register(t)
	alr := n.alert(t)
	if alr.SCAddress != scAddress || alr.UserIdentifier.MSISDN != msisdnA {
		t.Errorf("ALR = %+v, want SC-Address %s and MSISDN %s", alr, scAddress, msisdnA)
	}
	// The SC took the alert, so its address leaves the message waiting
	// data, and UNRI goes with the registration.
	n.waitForSubscriber(t, "after the alert", func(u Subscriber) bool {
		return len(u.MessageWaitingData) == 0 && !u.UNRI
	})

	// The SC now gets a serving node and delivers.
	if a := n.srr(t, msisdnA); a.Result != success || a.ServingNode == nil {
		t.Errorf("SRA = %v, %+v", a.Result, a.ServingNode)
	}
}

// TestAlertGoesToTheNextInstanceOfTheServiceCentre: the service centre
// runs as two instances, and the one that the configuration names first
// is gone, so that it has no connection to the HSS. The alert goes to
// the other, which holds the same short messages, and the address
// leaves the message waiting data (TS 29.338 5.2.2.2).
func TestAlertGoesToTheNextInstanceOfTheServiceCentre(t *testing.T) {
	n := newS6cNetworkOf(t, []string{"sc-2." + realm, scHost})
	if a := n.srr(t, msisdnA); a.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) {
		t.Fatalf("SRA = %v", a.Result)
	}

	n.register(t)
	if alr := n.alert(t); alr.SCAddress != scAddress || alr.UserIdentifier.MSISDN != msisdnA {
		t.Errorf("ALR = %+v, want SC-Address %s and MSISDN %s", alr, scAddress, msisdnA)
	}
	n.waitForSubscriber(t, "after the alert", func(u Subscriber) bool {
		return len(u.MessageWaitingData) == 0 && !u.UNRI
	})
}

// TS 23.040 3.2.6 item 2c: while MCEF is set, the return of the
// user alerts nobody. Only free memory in the UE helps then, so the
// message waiting data stays as it is.
func TestRegistrationDoesNotAlertWhileTheMemoryIsFull(t *testing.T) {
	n := newS6cNetwork(t)
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseUEMemoryCapacityExceeded); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	n.register(t)
	n.noAlert(t)
	if u := n.subscriber(t); len(u.MessageWaitingData) != 1 || !u.MCEF {
		t.Errorf("message waiting data = %v, MCEF = %v", u.MessageWaitingData, u.MCEF)
	}
}

// A deregistration leaves the message waiting data alone: the user is
// not reachable, so there is nothing to alert about.
func TestDeregistrationSendsNoAlert(t *testing.T) {
	n := newS6cNetwork(t)
	if a := n.srr(t, msisdnA); a.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) {
		t.Fatalf("SRA = %v", a.Result)
	}
	if r := n.pur(t, sh.UserIdentity{PublicIdentity: impu}, []sh.DataReference{sh.SMSRegistrationInfo},
		smsRegistrationOverS6c("")); r != success {
		t.Fatalf("PUR = %v", r)
	}
	n.noAlert(t)
	if u := n.subscriber(t); len(u.MessageWaitingData) != 1 || !u.UNRI {
		t.Errorf("message waiting data = %v, UNRI = %v", u.MessageWaitingData, u.UNRI)
	}
}

// TS 29.338 5.2.1.3 leaves out a serving node that is marked with the
// mobile not reachable flag. Over IP that flag is UNRI, so a user whose
// last delivery found it absent gets no serving node, however the
// IP-SM-GW is registered, until it is reachable again.
func TestSendRoutingInfoLeavesOutANodeMarkedNotReachable(t *testing.T) {
	n := newS6cNetwork(t)
	n.register(t)
	if a := n.srr(t, msisdnA); a.Result != success {
		t.Fatalf("SRA = %v", a.Result)
	}

	// The delivery through that very IP-SM-GW found the user absent.
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseAbsentUser); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	if u := n.subscriber(t); !u.UNRI || u.IPSMGW.OriginHost != ipsmgwHost {
		t.Fatalf("UNRI = %v, IP-SM-GW = %q", u.UNRI, u.IPSMGW.OriginHost)
	}
	a := n.srr(t, msisdnA)
	if want := diameter.Experimental(sgd.DiameterErrorAbsentUser); a.Result != want {
		t.Errorf("SRA = %v, want %v", a.Result, want)
	}
	if a.ServingNode != nil {
		t.Errorf("Serving-Node = %+v, want none", a.ServingNode)
	}

	// The user is reachable again, so the flag goes and the node comes
	// back.
	n.register(t)
	n.waitForSubscriber(t, "after the registration", func(u Subscriber) bool { return !u.UNRI })
	if a := n.srr(t, msisdnA); a.Result != success || a.ServingNode == nil {
		t.Errorf("SRA = %v, %+v", a.Result, a.ServingNode)
	}
}

// TS 23.040 3.2.6 items 2g and 2h: a short message that arrived proves
// that the UE is reachable and has memory, so the flags go and the
// service centres that are left are alerted. Without this the memory
// flag would stop every later alert.
func TestDeliveredShortMessageClearsTheMemoryFlag(t *testing.T) {
	n := newS6cNetwork(t)
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseUEMemoryCapacityExceeded); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	// Another service centre holds a short message for the user as well.
	other := "12025550200"
	u := n.subscriber(t)
	u.MessageWaitingData = append(u.MessageWaitingData, other)
	if err := n.hss.store.Put(context.Background(), u); err != nil {
		t.Fatal(err)
	}

	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseSuccessfulTransfer); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	n.waitForSubscriber(t, "after the delivery", func(u Subscriber) bool { return !u.MCEF && !u.UNRI })
	// The other service centre has no Diameter identity in the
	// configuration, so the alert it cannot get purges its address (TS
	// 29.338 5.2.2.2) rather than filling the list for good.
	n.waitForSubscriber(t, "the purge of an address that cannot be alerted",
		func(u Subscriber) bool { return len(u.MessageWaitingData) == 0 })

	// With the flag gone, the return of the user alerts again.
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseAbsentUser); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	n.register(t)
	if alr := n.alert(t); alr.SCAddress != scAddress {
		t.Errorf("ALR = %+v", alr)
	}
}

// A short message that arrived from one service centre shows that the
// UE is reachable again, so a service centre that waits for the UE to
// become reachable is alerted then, not only at the next registration
// (TS 23.040 3.2.6 items 2c, 2g and 2h).
func TestDeliveredShortMessageAlertsTheServiceCentresThatWait(t *testing.T) {
	n := newS6cNetwork(t)
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseAbsentUser); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	// Another service centre had a short message on its way, and it
	// arrived.
	other := "12025550200"
	u := n.subscriber(t)
	u.MessageWaitingData = append(u.MessageWaitingData, other)
	if err := n.hss.store.Put(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	a, err := sgd.ParseReportSMDeliveryStatusAnswer(n.request(t, deliveryStatusReport(diameter.NewHeader(n.node, "", realm),
		msisdnA, other, sgd.SMDeliveryCauseSuccessfulTransfer, 0)))
	if err != nil || a.Result != success {
		t.Fatalf("RDA = %v, %v", a.Result, err)
	}
	if alr := n.alert(t); alr.SCAddress != scAddress {
		t.Errorf("ALR = %+v, want one for %s", alr, scAddress)
	}
	n.waitForSubscriber(t, "after the alert", func(u Subscriber) bool {
		return !u.UNRI && len(u.MessageWaitingData) == 0
	})
}

// TS 29.338 5.2.1.3 and 5.2.3.4: for a short message that gets one
// delivery attempt the HSS does not keep the service centre address,
// because an alert would come too late to be of use.
func TestSingleAttemptDeliveryKeepsNoSCAddress(t *testing.T) {
	n := newS6cNetwork(t)
	a, err := sgd.ParseSendRoutingInfoForSMAnswer(n.requestFromSC(t, sgd.SendRoutingInfoForSMRequest{
		Header: diameter.NewHeader(n.scNode, "", realm), MSISDN: msisdnA, SCAddress: scAddress,
		SRRFlags: sgd.SRRSingleAttemptDelivery,
	}.Message()))
	if err != nil {
		t.Fatal(err)
	}
	if want := diameter.Experimental(sgd.DiameterErrorAbsentUser); a.Result != want {
		t.Fatalf("SRA = %v, want %v", a.Result, want)
	}
	if u := n.subscriber(t); len(u.MessageWaitingData) != 0 {
		t.Errorf("after the query, message waiting data = %v", u.MessageWaitingData)
	}

	if a := n.rdrWithFlags(t, msisdnA, sgd.SMDeliveryCauseAbsentUser, sgd.RDRSingleAttemptDelivery); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	if u := n.subscriber(t); len(u.MessageWaitingData) != 0 {
		t.Errorf("after the report, message waiting data = %v", u.MessageWaitingData)
	}
}

// A registration that lands between the read of the subscriber and the
// write of the message waiting data must not leave an address behind
// that no alert will ever reach: the query is answered with the serving
// node that the registration brought.
func TestSendRoutingInfoSeesARegistrationUnderTheLock(t *testing.T) {
	n := newS6cNetwork(t)
	// Open the connection of the SC first, so that the query below is
	// the only thing the HSS waits for.
	n.srr(t, msisdnA)
	n.waitForSubscriber(t, "the first query", func(u Subscriber) bool { return len(u.MessageWaitingData) == 1 })

	// Hold the lock of the subscriber, register the IP-SM-GW behind it
	// and clear what the first query left, as a PUR would, and only then
	// let the query that is waiting go on.
	unlock, err := n.hss.users.Lock(context.Background(), impi)
	if err != nil {
		t.Fatal(err)
	}
	// The query asks for the lock once it is past its unlocked read.
	waiting := make(chan struct{})
	var once sync.Once
	locksOf(n.hss).watch(func(_ context.Context, user string) {
		if user == impi {
			once.Do(func() { close(waiting) })
		}
	})
	answers := make(chan sgd.SendRoutingInfoForSMAnswer, 1)
	go func() { answers <- n.srr(t, msisdnA) }()
	select {
	case <-waiting:
	case <-time.After(5 * time.Second):
		t.Fatal("the query did not ask for the lock of the subscriber within 5 s")
	}
	u := n.subscriber(t)
	u.IPSMGWNumber, u.IPSMGW = ipsmgwNumber, diameter.Identity{OriginHost: ipsmgwHost, OriginRealm: realm}
	u.MessageWaitingData, u.UNRI = nil, false
	if err := n.hss.store.Put(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	unlock()

	a := <-answers
	if a.Result != success || a.ServingNode == nil {
		t.Fatalf("SRA = %v, %+v, want the serving node that the registration brought", a.Result, a.ServingNode)
	}
	if u := n.subscriber(t); len(u.MessageWaitingData) != 0 || u.UNRI {
		t.Errorf("message waiting data = %v, UNRI = %v, want nothing waiting", u.MessageWaitingData, u.UNRI)
	}
}

// readyForSMOf sends the Ready-For-SM of the IP-SM-GW whose number is
// number for the user of msisdn, as the IP-SM-GW does when the UE is
// reachable again or has memory again, and returns the result of the
// answer.
func (n s6cNetwork) readyForSMOf(t *testing.T, msisdn, number string, reason sgd.AlertReason) diameter.Result {
	t.Helper()
	a, err := sgd.ParseReadyForSMAnswer(n.request(t, sgd.ReadyForSMRequest{
		Header:         diameter.NewHeader(n.node, "", realm),
		UserIdentifier: sgd.UserIdentifier{MSISDN: msisdn},
		IPSMGWNumber:   number,
		AlertReason:    reason,
	}.Message()))
	if err != nil {
		t.Fatal(err)
	}
	return a.Result
}

// notifyReadyForSM is readyForSMOf for the user of the test network.
func (n s6cNetwork) notifyReadyForSM(t *testing.T, number string, reason sgd.AlertReason) diameter.Result {
	t.Helper()
	return n.readyForSMOf(t, msisdnA, number, reason)
}

// TS 23.040 3.2.6 item 2c, TS 23.204 6.5b step 2d: a UE that became
// reachable for short messages again without registering anew is a
// notification of its own. It clears UNRI and alerts the service
// centres that wait, and a second notification alerts nobody.
func TestReadyForSMWhenTheUEIsReachableAgain(t *testing.T) {
	n := newS6cNetwork(t)
	n.register(t)
	// The UE stayed registered in IMS, and a delivery through the
	// IP-SM-GW found it absent all the same.
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseAbsentUser); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	if u := n.subscriber(t); !u.UNRI || len(u.MessageWaitingData) != 1 {
		t.Fatalf("UNRI = %v, message waiting data = %v", u.UNRI, u.MessageWaitingData)
	}

	if r := n.notifyReadyForSM(t, ipsmgwNumber, sgd.AlertReasonUEPresent); r != success {
		t.Fatalf("answer = %v", r)
	}
	if alr := n.alert(t); alr.SCAddress != scAddress || alr.UserIdentifier.MSISDN != msisdnA {
		t.Errorf("ALR = %+v, want SC-Address %s and MSISDN %s", alr, scAddress, msisdnA)
	}
	n.waitForSubscriber(t, "after the alert", func(u Subscriber) bool {
		return !u.UNRI && len(u.MessageWaitingData) == 0
	})
	// The registration stands untouched, so the SC gets a serving node
	// and delivers.
	if u := n.subscriber(t); u.IPSMGWNumber != ipsmgwNumber || u.IPSMGW.OriginHost != ipsmgwHost {
		t.Errorf("IP-SM-GW = %q, %q", u.IPSMGWNumber, u.IPSMGW.OriginHost)
	}
	if a := n.srr(t, msisdnA); a.Result != success || a.ServingNode == nil {
		t.Errorf("SRA = %v, %+v", a.Result, a.ServingNode)
	}

	// The notification again: UNRI is clear already, so nothing happens.
	if r := n.notifyReadyForSM(t, ipsmgwNumber, sgd.AlertReasonUEPresent); r != success {
		t.Errorf("answer to the second notification = %v", r)
	}
	n.noAlert(t)
}

// TS 23.040 3.2.6 item 2f, TS 23.204 6.6 step 3: a UE that has memory
// for a short message again is the only way out of MCEF besides a short
// message that arrives. The notification clears MCEF and UNRI and
// alerts the service centres that wait; a second one alerts nobody.
func TestReadyForSMWhenTheMemoryIsFree(t *testing.T) {
	n := newS6cNetwork(t)
	n.register(t)
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseUEMemoryCapacityExceeded); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	if u := n.subscriber(t); !u.MCEF || len(u.MessageWaitingData) != 1 {
		t.Fatalf("MCEF = %v, message waiting data = %v", u.MCEF, u.MessageWaitingData)
	}
	// While the memory is full, the UE being reachable alerts nobody.
	if r := n.notifyReadyForSM(t, ipsmgwNumber, sgd.AlertReasonUEPresent); r != success {
		t.Fatalf("answer = %v", r)
	}
	n.noAlert(t)
	if u := n.subscriber(t); !u.MCEF || len(u.MessageWaitingData) != 1 {
		t.Errorf("MCEF = %v, message waiting data = %v", u.MCEF, u.MessageWaitingData)
	}

	if r := n.notifyReadyForSM(t, ipsmgwNumber, sgd.AlertReasonUEMemoryAvailable); r != success {
		t.Fatalf("answer = %v", r)
	}
	if alr := n.alert(t); alr.SCAddress != scAddress {
		t.Errorf("ALR = %+v", alr)
	}
	n.waitForSubscriber(t, "after the alert", func(u Subscriber) bool {
		return !u.MCEF && !u.UNRI && len(u.MessageWaitingData) == 0
	})

	if r := n.notifyReadyForSM(t, ipsmgwNumber, sgd.AlertReasonUEMemoryAvailable); r != success {
		t.Errorf("answer to the second notification = %v", r)
	}
	n.noAlert(t)
}

// An alert that the service centre refuses leaves its address in the
// message waiting data, so the next notification alerts it again,
// although UNRI is clear by then (TS 23.040 3.2.6 item 2c). Once no
// service centre waits, a notification alerts nobody (item 2i).
func TestReadyForSMAlertsAgainAfterARefusedAlert(t *testing.T) {
	n := newS6cNetwork(t)
	n.register(t)
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseAbsentUser); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}

	n.refuse.Store(true)
	if r := n.notifyReadyForSM(t, ipsmgwNumber, sgd.AlertReasonUEPresent); r != success {
		t.Fatalf("answer = %v", r)
	}
	if alr := n.alert(t); alr.SCAddress != scAddress {
		t.Errorf("ALR = %+v", alr)
	}
	n.noAlert(t)
	if u := n.subscriber(t); u.UNRI || !slices.Equal(u.MessageWaitingData, []string{scAddress}) {
		t.Fatalf("subscriber = %+v, want UNRI clear and the refused service centre still waiting", u)
	}

	n.refuse.Store(false)
	if r := n.notifyReadyForSM(t, ipsmgwNumber, sgd.AlertReasonUEPresent); r != success {
		t.Fatalf("answer = %v", r)
	}
	if alr := n.alert(t); alr.SCAddress != scAddress {
		t.Errorf("ALR = %+v", alr)
	}
	n.waitForSubscriber(t, "after the alert", func(u Subscriber) bool { return len(u.MessageWaitingData) == 0 })

	if r := n.notifyReadyForSM(t, ipsmgwNumber, sgd.AlertReasonUEPresent); r != success {
		t.Errorf("answer = %v", r)
	}
	n.noAlert(t)
}

// Notifications that cross are each read under the lock of the
// subscriber. Each that finds the service centre still waiting alerts
// it, so it gets one alert at least and one per notification at most,
// and the message waiting data ends empty.
func TestConcurrentReadyForSM(t *testing.T) {
	n := newS6cNetwork(t)
	n.register(t)
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseAbsentUser); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}

	const notifications = 4
	results := make(chan diameter.Result, notifications)
	for range notifications {
		go func() { results <- n.notifyReadyForSM(t, ipsmgwNumber, sgd.AlertReasonUEPresent) }()
	}
	for range notifications {
		if r := <-results; r != success {
			t.Errorf("answer = %v", r)
		}
	}
	if alr := n.alert(t); alr.SCAddress != scAddress {
		t.Errorf("ALR = %+v", alr)
	}
	n.waitForSubscriber(t, "after the alerts", func(u Subscriber) bool { return !u.UNRI && len(u.MessageWaitingData) == 0 })
	more := 0
	for drained := false; !drained; {
		select {
		case <-n.alerts:
			more++
		case <-time.After(200 * time.Millisecond):
			drained = true
		}
	}
	if alerts := 1 + more; alerts > notifications {
		t.Errorf("%d ALRs for %d notifications", alerts, notifications)
	}
}

// A notification from an IP-SM-GW that the user is not registered to
// changes nothing: the number of the notification is not the registered
// one. The answer is a success all the same, as a notification that
// alerts nobody gets (TS 23.040 3.2.6 item 2i).
func TestReadyForSMFromAnotherIPSMGWDoesNothing(t *testing.T) {
	n := newS6cNetwork(t)
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseAbsentUser); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}
	// Nothing is registered for the user yet.
	if r := n.notifyReadyForSM(t, ipsmgwNumber, sgd.AlertReasonUEPresent); r != success {
		t.Errorf("answer = %v", r)
	}
	n.register(t)
	// The registration found MCEF clear and the message waiting data
	// filled, so it alerted; the notification before it did not.
	if alr := n.alert(t); alr.SCAddress != scAddress {
		t.Errorf("ALR = %+v", alr)
	}
	n.waitForSubscriber(t, "after the alert", func(u Subscriber) bool { return len(u.MessageWaitingData) == 0 })
	if a := n.rdr(t, msisdnA, sgd.SMDeliveryCauseAbsentUser); a.Result != success {
		t.Fatalf("RDA = %v", a.Result)
	}

	// Another IP-SM-GW's number says nothing about this user.
	if r := n.notifyReadyForSM(t, "12025550198", sgd.AlertReasonUEPresent); r != success {
		t.Errorf("answer = %v", r)
	}
	n.noAlert(t)
	if u := n.subscriber(t); !u.UNRI || len(u.MessageWaitingData) != 1 ||
		u.IPSMGWNumber != ipsmgwNumber || u.IPSMGW.OriginHost != ipsmgwHost {
		t.Errorf("subscriber = %+v, want the registration and UNRI untouched", u)
	}
}

// A notification is a notification only: it writes neither the number
// of the IP-SM-GW nor its Diameter identity, whether or not one is
// registered. A reason the HSS does not know is refused.
func TestReadyForSMWritesNoRegistration(t *testing.T) {
	n := newS6cNetwork(t)
	for _, reason := range []sgd.AlertReason{sgd.AlertReasonUEPresent, sgd.AlertReasonUEMemoryAvailable} {
		if r := n.notifyReadyForSM(t, ipsmgwNumber, reason); r != success {
			t.Fatalf("answer = %v", r)
		}
		if u := n.subscriber(t); u.IPSMGWNumber != "" || u.IPSMGW.OriginHost != "" {
			t.Errorf("after %q the IP-SM-GW is %q, %q; want none registered", reason, u.IPSMGWNumber, u.IPSMGW.OriginHost)
		}
	}
	// And a notification never takes a registration away either.
	n.register(t)
	if r := n.notifyReadyForSM(t, ipsmgwNumber, sgd.AlertReasonUEPresent); r != success {
		t.Fatalf("answer = %v", r)
	}
	if u := n.subscriber(t); u.IPSMGWNumber != ipsmgwNumber || u.IPSMGW.OriginHost != ipsmgwHost {
		t.Errorf("IP-SM-GW = %q, %q", u.IPSMGWNumber, u.IPSMGW.OriginHost)
	}
	if r := n.notifyReadyForSM(t, ipsmgwNumber, sgd.AlertReason(2)); r != diameter.Base(diameter.DiameterUnableToComply) {
		t.Errorf("answer to an unknown reason = %v", r)
	}
}

// A number that no user has is an unknown user, as for an RDR (TS
// 29.338 5.2.3.4), which the IP-SM-GW passes on to the UE.
func TestReadyForSMForAnUnknownNumber(t *testing.T) {
	n := newS6cNetwork(t)
	n.register(t)
	if r := n.readyForSMOf(t, "12025550198", ipsmgwNumber, sgd.AlertReasonUEMemoryAvailable); r != diameter.Experimental(sgd.DiameterErrorUserUnknown) {
		t.Errorf("answer = %v, want DIAMETER_ERROR_USER_UNKNOWN", r)
	}
}

// TestReadyForShortMessages is each transition of each reason: which
// flags a notification clears, and when the service centres of the
// message waiting data are alerted (TS 23.040 3.2.6 items 2c and 2f).
func TestReadyForShortMessages(t *testing.T) {
	waiting := []string{scAddress}
	for _, c := range []struct {
		reason      sgd.AlertReason
		before      Subscriber
		wantAlert   bool
		wantUNRI    bool
		wantMCEF    bool
		wantChanged bool
	}{
		// Item 2c: UNRI goes, and the service centres are alerted unless
		// the memory of the UE is what holds them back.
		{sgd.AlertReasonUEPresent, Subscriber{UNRI: true, MessageWaitingData: waiting}, true, false, false, true},
		{sgd.AlertReasonUEPresent, Subscriber{UNRI: true, MCEF: true, MessageWaitingData: waiting}, false, false, true, true},
		{sgd.AlertReasonUEPresent, Subscriber{UNRI: true}, false, false, false, true},
		// A repeat finds UNRI clear, and alerts the service centres that
		// still wait, since an alert before it may have failed.
		{sgd.AlertReasonUEPresent, Subscriber{MessageWaitingData: waiting}, true, false, false, false},
		{sgd.AlertReasonUEPresent, Subscriber{MCEF: true, MessageWaitingData: waiting}, false, false, true, false},
		{sgd.AlertReasonUEPresent, Subscriber{}, false, false, false, false},
		// Item 2f: MCEF goes, and UNRI with it, since a UE that says it
		// has memory is reachable.
		{sgd.AlertReasonUEMemoryAvailable, Subscriber{MCEF: true, MessageWaitingData: waiting}, true, false, false, true},
		{sgd.AlertReasonUEMemoryAvailable, Subscriber{MCEF: true, UNRI: true, MessageWaitingData: waiting}, true, false, false, true},
		{sgd.AlertReasonUEMemoryAvailable, Subscriber{MCEF: true}, false, false, false, true},
		// A repeat, and a UE that was never reported out of memory: the
		// service centres that wait are alerted all the same.
		{sgd.AlertReasonUEMemoryAvailable, Subscriber{MessageWaitingData: waiting}, true, false, false, false},
		{sgd.AlertReasonUEMemoryAvailable, Subscriber{UNRI: true, MessageWaitingData: waiting}, true, false, false, true},
		{sgd.AlertReasonUEMemoryAvailable, Subscriber{}, false, false, false, false},
		// A reason the HSS does not know changes nothing.
		{sgd.AlertReason(2), Subscriber{UNRI: true, MCEF: true, MessageWaitingData: waiting}, false, true, true, false},
	} {
		u := c.before
		u.MessageWaitingData = slices.Clone(c.before.MessageWaitingData)
		alert := u.readyForShortMessages(c.reason)
		if alert != c.wantAlert || u.UNRI != c.wantUNRI || u.MCEF != c.wantMCEF {
			t.Errorf("%q on UNRI %v, MCEF %v, %d waiting: alert %v, UNRI %v, MCEF %v; want alert %v, UNRI %v, MCEF %v",
				c.reason, c.before.UNRI, c.before.MCEF, len(c.before.MessageWaitingData),
				alert, u.UNRI, u.MCEF, c.wantAlert, c.wantUNRI, c.wantMCEF)
		}
		// Nothing but the flags changes, and a notification that finds
		// its flags clear writes nothing at all.
		if !slices.Equal(u.MessageWaitingData, c.before.MessageWaitingData) {
			t.Errorf("%q changed the message waiting data to %v", c.reason, u.MessageWaitingData)
		}
		if changed := !sameMessageWaiting(c.before, u); changed != c.wantChanged {
			t.Errorf("%q on UNRI %v, MCEF %v: changed %v, want %v", c.reason, c.before.UNRI, c.before.MCEF, changed, c.wantChanged)
		}
	}
}

// The IMSI of TS 23.003 13.3 is the user part of the private identity,
// and a private identity that is not derived from one has none.
func TestIMSI(t *testing.T) {
	for _, c := range []struct{ privateIdentity, want string }{
		{"001010000000001@" + realm, "001010000000001"},
		{"+12025550104@" + realm, ""},
		{"@" + realm, ""},
		{"0010100000000012345@" + realm, ""},
		{"001010000000001", ""},
	} {
		if got := imsi(c.privateIdentity); got != c.want {
			t.Errorf("imsi(%q) = %q, want %q", c.privateIdentity, got, c.want)
		}
	}
}

// anotherIPSMGW connects a second instance of the IP-SM-GW of the test
// network to the HSS, with a Diameter identity of its own, and waits
// until the HSS has its connection.
func (n s6cNetwork) anotherIPSMGW(t *testing.T) *routingAnswers {
	t.Helper()
	node := diameter.NewNode(diameter.Identity{OriginHost: "ipsmgw-2." + realm, OriginRealm: realm},
		[]uint32{diameter.ApplicationIDSh, sgd.ApplicationIDS6c},
		diameter.Timers{Watchdog: time.Minute, Reconnect: 50 * time.Millisecond, Answer: 2 * time.Second}, quiet())
	answers := newRoutingAnswers(node)
	peer := node.Connect(diameter.PeerConfig{Address: n.server.Addr(), OriginHost: "hss." + realm})
	t.Cleanup(peer.Stop)
	n.waitForIPSMGWs(t, "ipsmgw-2."+realm, ipsmgwHost)
	return answers
}

// waitForIPSMGWs waits until the IP-SM-GWs that the HSS is connected to
// are hosts, in sorted order.
func (n s6cNetwork) waitForIPSMGWs(t *testing.T, hosts ...string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !slices.Equal(n.hss.ipsmgwInstances(realm), hosts) {
		if time.Now().After(deadline) {
			t.Fatalf("the HSS is connected to the IP-SM-GWs %v, want %v", n.hss.ipsmgwInstances(realm), hosts)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The HSS chooses the IP-SM-GW that it forwards a query to. When the
// instance registered for the user is not connected to this HSS
// instance, the query goes to another IP-SM-GW of the same realm that
// is, since the instances share the state of their users; the SC, which
// is connected over S6c as well, is not an IP-SM-GW and gets none.
func TestSendRoutingInfoGoesToAnotherInstanceOfTheIPSMGW(t *testing.T) {
	n := newS6cNetwork(t)
	n.register(t)
	second := n.anotherIPSMGW(t)
	n.peer.Stop()
	n.waitForIPSMGWs(t, "ipsmgw-2."+realm)

	a := n.srr(t, msisdnA)
	if a.Result != success || a.ServingNode == nil || a.ServingNode.IPSMGWName != "ipsmgw-2."+realm {
		t.Fatalf("SRA = %v with %+v, want the answer of the second instance", a.Result, a.ServingNode)
	}
	if h := identityOf(second.next(t), avp.DestinationHost); h != "ipsmgw-2."+realm {
		t.Errorf("Destination-Host = %q, want the instance the query went to", h)
	}
}

// RFC 6733 7.1.3: an IP-SM-GW that answers DIAMETER_TOO_BUSY has the HSS
// try an alternate peer, the next instance. That answer is an error
// answer, after which the T flag must not be set (RFC 6733 3), so each
// instance gets the query as the SMS-GMSC sent it: with its End-to-End
// Identifier, and with the T flag only when the SMS-GMSC set it, which
// an agent keeps.
func TestSendRoutingInfoLeavesAnIPSMGWThatIsTooBusy(t *testing.T) {
	n := newS6cNetwork(t)
	n.register(t)
	second := n.anotherIPSMGW(t)
	n.ipsmgw.busy.Store(true)

	for _, sentAgain := range []bool{false, true} {
		query := sgd.SendRoutingInfoForSMRequest{
			Header:            diameter.NewHeader(n.scNode, "", realm),
			MSISDN:            msisdnA,
			SupportedFeatures: sgd.SMSFSupport,
			SCAddress:         scAddress,
		}.Message()
		if sentAgain {
			// The SMS-GMSC sends again a query that got no answer before,
			// with the End-to-End Identifier of the first.
			query.Header.CommandFlags |= diam.RetransmittedFlag
			query.Header.EndToEndID = 0x5c0ffee5
		}
		a, err := sgd.ParseSendRoutingInfoForSMAnswer(n.requestFromSC(t, query))
		if err != nil {
			t.Fatal(err)
		}
		if a.Result != success || a.ServingNode == nil || a.ServingNode.IPSMGWName != "ipsmgw-2."+realm {
			t.Fatalf("SRA = %v with %+v, want the answer of the second instance", a.Result, a.ServingNode)
		}
		for _, got := range []*diam.Message{n.ipsmgw.next(t), second.next(t)} {
			retransmitted := got.Header.CommandFlags&diam.RetransmittedFlag != 0
			if got.Header.EndToEndID != query.Header.EndToEndID || retransmitted != sentAgain {
				t.Errorf("query to %s: End-to-End Identifier %#x, T flag %v; want %#x of the SMS-GMSC, and the T flag %v",
					identityOf(got, avp.DestinationHost), got.Header.EndToEndID, retransmitted, query.Header.EndToEndID, sentAgain)
			}
		}
	}

	// With no instance left that takes it, the answer of the last one
	// tried goes back as it came (RFC 6733 6.2.2).
	second.busy.Store(true)
	if a := n.srr(t, msisdnA); a.Result != diameter.Base(diameter.DiameterTooBusy) {
		t.Errorf("SRA = %v, want DIAMETER_TOO_BUSY", a.Result)
	}
}

// RFC 6733 6.1: with no IP-SM-GW connected, the HSS cannot deliver the
// query, and says so with the E bit set. It keeps no address in the
// message waiting data: the query never reached a node that could tell
// whether the user is absent.
func TestSendRoutingInfoWithNoIPSMGWConnected(t *testing.T) {
	n := newS6cNetwork(t)
	n.register(t)
	n.peer.Stop()
	n.waitForIPSMGWs(t)

	answer := n.requestFromSC(t, sgd.SendRoutingInfoForSMRequest{
		Header: diameter.NewHeader(n.scNode, "", realm), MSISDN: msisdnA, SCAddress: scAddress}.Message())
	a, err := sgd.ParseSendRoutingInfoForSMAnswer(answer)
	if err != nil {
		t.Fatal(err)
	}
	if a.Result != diameter.Base(diameter.DiameterUnableToDeliver) || answer.Header.CommandFlags&diam.ErrorFlag == 0 {
		t.Errorf("SRA = %v with flags %#x, want DIAMETER_UNABLE_TO_DELIVER with the E bit", a.Result, answer.Header.CommandFlags)
	}
	if u := n.subscriber(t); len(u.MessageWaitingData) != 0 {
		t.Errorf("message waiting data = %v, want none", u.MessageWaitingData)
	}
}

// RFC 6733 6.1.3: a query that carries the HSS's own identity in a
// Route-Record has passed it before, and the HSS answers
// DIAMETER_LOOP_DETECTED instead of forwarding it again.
func TestSendRoutingInfoThatLoops(t *testing.T) {
	n := newS6cNetwork(t)
	n.register(t)
	query := sgd.SendRoutingInfoForSMRequest{
		Header: diameter.NewHeader(n.scNode, "", realm), MSISDN: msisdnA, SCAddress: scAddress}.Message()
	query.NewAVP(avp.RouteRecord, avp.Mbit, 0, datatype.DiameterIdentity("HSS."+realm))
	a, err := sgd.ParseSendRoutingInfoForSMAnswer(n.requestFromSC(t, query))
	if err != nil {
		t.Fatal(err)
	}
	if a.Result != diameter.Base(diameter.DiameterLoopDetected) {
		t.Errorf("SRA = %v, want DIAMETER_LOOP_DETECTED", a.Result)
	}
	n.ipsmgw.none(t)
}
