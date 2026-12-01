package ipsmgw_test

import (
	"context"
	"testing"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"

	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/ipsmgw"
	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/reginfo"
	"github.com/yuu-biz/ims-practice/internal/sgd"
	"github.com/yuu-biz/ims-practice/internal/sms"
)

// This file is the IP-SM-GW as the node that answers the routing info
// query of an SMS-GMSC, which the HSS forwards to it (TS 24.341 5.3.3.3,
// TS 23.204 6.4 steps 3a to 3c), and the TFR that follows with the MT
// Correlation ID of the answer.

// aliceMSISDN is Alice's number as an SRR carries it, digits only.
const aliceMSISDN = "12025550101"

// forwardedSRR is the routing info query of the SC for msisdn as the
// HSS forwards it: from the SC, with the IP-SM-GW of host as its
// destination (TS 29.338 5.3.1.1.3).
func forwardedSRR(t *testing.T, msisdn, host string) *diam.Message {
	t.Helper()
	if err := sgd.LoadDictionary(); err != nil {
		t.Fatal(err)
	}
	return overTheWire(t, sgd.SendRoutingInfoForSMRequest{
		Header: diameter.Header{SessionID: scDiameterHost + ";1;" + msisdn, OriginHost: scDiameterHost, OriginRealm: domain,
			DestinationHost: host, DestinationRealm: domain},
		MSISDN:            msisdn,
		SupportedFeatures: sgd.SMSFSupport,
		SCAddress:         scNumber,
	}.Message())
}

// sraOf is the SRA that g gives request.
func sraOf(t *testing.T, g *ipsmgw.IPSMGW, request *diam.Message) sgd.SendRoutingInfoForSMAnswer {
	t.Helper()
	sra, err := sgd.ParseSendRoutingInfoForSMAnswer(overTheWire(t, g.Handle(request)))
	if err != nil {
		t.Fatal(err)
	}
	return sra
}

// tfrFor is a TFR for userName with the SMS-DELIVER of the tests, sent
// to the IP-SM-GW of host.
func tfrFor(t *testing.T, userName, host string) *diam.Message {
	t.Helper()
	return overTheWire(t, sgd.MTForwardShortMessageRequest{
		Header: diameter.Header{SessionID: scDiameterHost + ";2;" + userName, OriginHost: scDiameterHost, OriginRealm: domain,
			DestinationHost: host, DestinationRealm: domain},
		UserName:  userName,
		SCAddress: scNumber,
		SMRPUI:    marshal(t, deliver),
	}.Message())
}

// isMTCorrelationID reports whether id has the structure of TS 23.040
// 3.2.7a for a user of imsi: the six digits of the MCC and the MNC that
// begin the IMSI, and nine more.
func isMTCorrelationID(id, imsi string) bool {
	if len(id) != 15 || id[:6] != imsi[:6] {
		return false
	}
	for _, c := range id {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// TestARoutingInfoQueryIsAnsweredWithAnMTCorrelationID is TS 24.341
// 5.3.3.3 and TS 23.204 6.4 step 3c: the IP-SM-GW knows the user of the
// number from the registration, so it answers at once, without asking
// the HSS, with its own address alone and an MT Correlation ID in place
// of the IMSI. Each query gets an ID of its own. The TFR that names the
// ID reaches the user, also at another instance of the IP-SM-GW, which
// shares the store (TS 23.204 6.4 step 5).
func TestARoutingInfoQueryIsAnsweredWithAnMTCorrelationID(t *testing.T) {
	store := ipsmgw.NewMemoryStore()
	h := newHarness(t, store, time.Minute, answerOK)
	other, _ := h.start("ipsmgw-2."+domain, store, time.Minute, ipsmgw.Config{}, h.sc, h.hss)
	h.registered()

	sra := sraOf(t, h.g, forwardedSRR(t, aliceMSISDN, gwDiameterHost))
	if sra.Result != success {
		t.Fatalf("SRA = %v", sra.Result)
	}
	want := sgd.ServingNode{IPSMGWNumber: number, IPSMGWName: gwDiameterHost, IPSMGWRealm: domain}
	if sra.ServingNode == nil || *sra.ServingNode != want {
		t.Errorf("Serving-Node = %+v, want %+v", sra.ServingNode, want)
	}
	if sra.SMSF3GPPAddress != nil || sra.MWDStatus != nil {
		t.Errorf("SRA carries %+v and MWD-Status %v, want the IP-SM-GW alone", sra.SMSF3GPPAddress, sra.MWDStatus)
	}
	if sra.UserName == aliceIMSI || !isMTCorrelationID(sra.UserName, aliceIMSI) {
		t.Errorf("User-Name = %q, want an MT Correlation ID in place of the IMSI %s", sra.UserName, aliceIMSI)
	}
	if n := h.hss.routingQueries.Load(); n != 0 {
		t.Errorf("the IP-SM-GW asked the HSS %d times about a user it knows", n)
	}
	if again := sraOf(t, h.g, forwardedSRR(t, aliceMSISDN, gwDiameterHost)); again.UserName == sra.UserName {
		t.Errorf("two queries got the same MT Correlation ID %s", again.UserName)
	}

	answers := handling(other, tfrFor(t, sra.UserName, "ipsmgw-2."+domain))
	mt := h.next()
	if mt.RequestURI != aliceTel {
		t.Errorf("Request-URI = %s, want %s, the tel URI of the IMSI the ID stands for", mt.RequestURI, aliceTel)
	}
	data := parseRP(t, mt).(sms.RPDataNetworkToMS)
	h.send(deliveryReport(t, mt, sms.RPAck{Direction: sms.MSToNetwork, MessageReference: data.MessageReference,
		UserData: marshal(t, sms.DeliverReport{})}))
	if tfa := tfaOf(t, answers); tfa.Result != success {
		t.Errorf("TFA = %+v, want DIAMETER_SUCCESS", tfa)
	}
}

// TestAnExpiredMTCorrelationIDNamesNoUser: once an MT Correlation ID
// has expired, a TFR that names it finds no user, and the IP-SM-GW
// answers as for an IMSI it does not know (TS 29.338 6.2.2.2).
func TestAnExpiredMTCorrelationIDNamesNoUser(t *testing.T) {
	store := ipsmgw.NewMemoryStore()
	h := newHarness(t, store, time.Minute, answerOK)
	h.registered()
	const id = "001010999999999"
	now := time.Now()
	if _, err := store.PutMTCorrelation(context.Background(), id, ipsmgw.MTCorrelation{IMSI: aliceIMSI, MSISDN: aliceMSISDN}, now, now.Add(50*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if tfa := tfaOf(t, handling(h.g, tfrFor(t, id, gwDiameterHost))); tfa.Result != diameter.Experimental(sgd.DiameterErrorUserUnknown) {
		t.Errorf("TFA = %v, want DIAMETER_ERROR_USER_UNKNOWN", tfa.Result)
	}
	select {
	case m := <-h.received:
		t.Errorf("the IP-SM-GW sent %s for an ID that has expired", m.Method)
	case <-time.After(50 * time.Millisecond):
	}
}

// TestAnMTCorrelationIDOfAUserWhoDeregisteredSince: the user's
// registration ends between the answer to the routing info query and the
// TFR. The IP-SM-GW gave out the ID for a user it knew, so it answers that
// the user is absent (TS 29.338 6.2.2.2, TS 23.204 6.5b), and reports the
// absent user to the HSS after the TFA, by the MSISDN of the query (6.5a
// step 17): the HSS ignores what the SC reports, so the address of the SC
// gets into the message waiting data, for the alert at the next
// registration, from this report alone.
func TestAnMTCorrelationIDOfAUserWhoDeregisteredSince(t *testing.T) {
	h := newHarness(t, ipsmgw.NewMemoryStore(), time.Minute, answerOK)
	subscribe := h.registered()
	sra := sraOf(t, h.g, forwardedSRR(t, aliceMSISDN, gwDiameterHost))
	if sra.Result != success {
		t.Fatalf("SRA = %v", sra.Result)
	}
	h.send(notify(subscribe, 2, "terminated;reason=noresource", regDoc(reginfo.Terminated, reginfo.Terminated)))
	if got := h.nextUpdate(); got != unregistered {
		t.Fatalf("PUR = %+v, want %+v", got, unregistered)
	}

	if tfa := tfaOf(t, handling(h.g, tfrFor(t, sra.UserName, gwDiameterHost))); tfa.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) {
		t.Errorf("TFA = %v, want DIAMETER_ERROR_ABSENT_USER", tfa.Result)
	}
	h.reportedFailure(sgd.SMDeliveryCauseAbsentUser)
	select {
	case m := <-h.received:
		t.Errorf("the IP-SM-GW sent %s to a user who has deregistered", m.Method)
	case <-time.After(50 * time.Millisecond):
	}

	// An IMSI that the IP-SM-GW never gave out an ID for is still a user
	// it does not know, and nothing is reported.
	if tfa := tfaOf(t, handling(h.g, tfrFor(t, "001010000000009", gwDiameterHost))); tfa.Result != diameter.Experimental(sgd.DiameterErrorUserUnknown) {
		t.Errorf("TFA for an unknown IMSI = %v, want DIAMETER_ERROR_USER_UNKNOWN", tfa.Result)
	}
	select {
	case r := <-h.hss.deliveryReports:
		t.Errorf("the IP-SM-GW reported a TFR for an IMSI it does not know: %+v", r)
	case <-time.After(50 * time.Millisecond):
	}
}

// TestARoutingInfoQueryForAUserTheIPSMGWDoesNotKnow is TS 24.341
// 5.3.3.3: for a number that it knows no user of, the IP-SM-GW asks the
// HSS with a query of its own. An error that the HSS answers goes back
// as it is; an IMSI that it answers gets an MT Correlation ID as for a
// user the IP-SM-GW knows, and an answer without one gets no ID.
func TestARoutingInfoQueryForAUserTheIPSMGWDoesNotKnow(t *testing.T) {
	store := ipsmgw.NewMemoryStore()
	h := newHarness(t, store, time.Minute, answerOK)
	const imsi = "001010000000009"

	h.hss.routing.Store(&sgd.SendRoutingInfoForSMAnswer{Result: diameter.Experimental(sgd.DiameterErrorAbsentUser)})
	if sra := sraOf(t, h.g, forwardedSRR(t, "12025550109", gwDiameterHost)); sra.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) || sra.ServingNode != nil {
		t.Errorf("SRA = %v with %+v, want the absent user that the HSS answered", sra.Result, sra.ServingNode)
	}

	h.hss.routing.Store(&sgd.SendRoutingInfoForSMAnswer{Result: success, UserName: imsi,
		ServingNode: &sgd.ServingNode{IPSMGWNumber: number, IPSMGWName: gwDiameterHost, IPSMGWRealm: domain}})
	sra := sraOf(t, h.g, forwardedSRR(t, "12025550109", gwDiameterHost))
	if sra.Result != success || sra.ServingNode == nil || sra.ServingNode.IPSMGWName != gwDiameterHost {
		t.Fatalf("SRA = %v with %+v, want this IP-SM-GW", sra.Result, sra.ServingNode)
	}
	if got, ok, err := store.MTCorrelation(context.Background(), sra.UserName, time.Now()); err != nil || !ok || got != (ipsmgw.MTCorrelation{IMSI: imsi, MSISDN: "12025550109"}) {
		t.Errorf("the MT Correlation ID %s stands for %+v, %v, %v; want the IMSI of the HSS and the MSISDN of the query", sra.UserName, got, ok, err)
	}

	h.hss.routing.Store(&sgd.SendRoutingInfoForSMAnswer{Result: success})
	if sra := sraOf(t, h.g, forwardedSRR(t, "12025550109", gwDiameterHost)); sra.Result != diameter.Base(diameter.DiameterUnableToComply) {
		t.Errorf("SRA for a user without an IMSI = %v, want DIAMETER_UNABLE_TO_COMPLY", sra.Result)
	}
	if n := h.hss.routingQueries.Load(); n != 3 {
		t.Errorf("the IP-SM-GW asked the HSS %d times, want once for each query", n)
	}
}

// TestARoutingInfoQueryWhileNotUnlocked is RFC 6733 7.1.3: an IP-SM-GW
// out of service answers DIAMETER_TOO_BUSY, after which the HSS tries
// another instance, and gives out no ID.
func TestARoutingInfoQueryWhileNotUnlocked(t *testing.T) {
	h := newHarness(t, ipsmgw.NewMemoryStore(), time.Minute, answerOK)
	h.registered()
	node := h.manage()
	setState(t, node, maintenance.ShuttingDown)
	if sra := sraOf(t, h.g, forwardedSRR(t, aliceMSISDN, gwDiameterHost)); sra.Result != diameter.Base(diameter.DiameterTooBusy) || sra.UserName != "" {
		t.Errorf("SRA = %v with User-Name %q, want DIAMETER_TOO_BUSY alone", sra.Result, sra.UserName)
	}
	// A protocol error travels with the E bit (RFC 6733 7.1.3).
	if raw := h.g.Handle(forwardedSRR(t, aliceMSISDN, gwDiameterHost)); raw.Header.CommandFlags&diam.ErrorFlag == 0 {
		t.Error("the SRA with DIAMETER_TOO_BUSY has no E bit")
	}
	setState(t, node, maintenance.Unlocked)
	if sra := sraOf(t, h.g, forwardedSRR(t, aliceMSISDN, gwDiameterHost)); sra.Result != success {
		t.Errorf("SRA after the unlock = %v, want DIAMETER_SUCCESS", sra.Result)
	}
}
