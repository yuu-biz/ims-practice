package ipsmgw_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/dict"

	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/ipsmgw"
	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/reginfo"
	"github.com/yuu-biz/ims-practice/internal/sgd"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/sms"
)

// This file is the IP-SM-GW as the serving node of SGd: an SMS-GMSC
// sends it a short message for one of its users in a TFR, and the TFA
// says how the delivery ended (TS 29.338 6.2.2). The SC side is the
// client of package sgd, the one an SMS-GMSC uses, on a real Diameter
// connection: the IP-SM-GW's node opens it, as the serving node does,
// and the TFR comes back over it (TS 29.338 6.3.1.2).

// scNumber is the E.164 number of the SC in the SC-Address of a TFR,
// digits only (TS 29.338 6.3.3.2).
const scNumber = "12025550100"

// sgdTimers open the connection quickly and give an answer longer than
// a delivery takes, as TS 23.204 6.5a NOTE 1 has the timer of the
// SMS-GMSC set.
var sgdTimers = diameter.Timers{Watchdog: time.Minute, Reconnect: 20 * time.Millisecond, Answer: 30 * time.Second}

// serviceCentre is the Diameter node of an SC beside the IP-SM-GW of h,
// with the client that an SMS-GMSC sends its TFRs with.
type serviceCentre struct {
	*sgd.SGdClient
	t *testing.T
}

// overSGd gives h an SC that reaches it over SGd. The IP-SM-GW's node
// connects to the SC, which is the end that listens because the serving
// node is also the one that brings mobile originated short messages (TS
// 29.338 6.3.1.1).
func (h *harness) overSGd() serviceCentre {
	h.t.Helper()
	if err := sgd.LoadDictionary(); err != nil {
		h.t.Fatal(err)
	}
	scID := diameter.Identity{OriginHost: scDiameterHost, OriginRealm: domain}
	scNode := diameter.NewNode(scID, []uint32{sgd.ApplicationIDSGd}, sgdTimers, quiet())
	server, err := scNode.Listen("127.0.0.1:0")
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(server.Stop)

	gwNode := diameter.NewNode(diameter.Identity{OriginHost: gwDiameterHost, OriginRealm: domain},
		[]uint32{sgd.ApplicationIDSGd}, sgdTimers, quiet())
	gwNode.Handle(h.g.Handle)
	peer := gwNode.Connect(diameter.PeerConfig{Address: server.Addr(), OriginHost: scID.OriginHost})
	h.t.Cleanup(peer.Stop)

	sc := serviceCentre{SGdClient: sgd.NewSGdClient(scNode, server, 30*time.Second), t: h.t}
	// The connection opens in the background. A TFR for an IMSI no user
	// has is answered without any delivery, so it is a cheap way to wait
	// until one would get through.
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, err := sc.forward("000000000000000", []byte{0x00})
		if err == nil {
			return sc
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("the SGd connection to the IP-SM-GW never opened: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// forward sends one TFR and waits for the TFA.
func (s serviceCentre) forward(imsi string, tpdu []byte) (sgd.MTForwardShortMessageAnswer, error) {
	return s.MTForwardShortMessage(context.Background(), sgd.MTForwardShortMessageRequest{
		Header:    diameter.Header{DestinationHost: gwDiameterHost, DestinationRealm: domain},
		UserName:  imsi,
		SCAddress: scNumber,
		SMRPUI:    tpdu,
	})
}

// answered is the TFA of a TFR that the test sent, or the reason none
// came.
type answered struct {
	tfa sgd.MTForwardShortMessageAnswer
	err error
}

// forwarding sends a TFR for Alice on a goroutine of its own and hands
// the TFA back, so that the test can answer the MESSAGE that the
// IP-SM-GW sends while the TFR waits for the delivery report.
func (s serviceCentre) forwarding(t *testing.T, tpdu sms.TPDU) <-chan answered {
	t.Helper()
	done := make(chan answered, 1)
	go func() {
		tfa, err := s.forward(aliceIMSI, marshal(t, tpdu))
		done <- answered{tfa, err}
	}()
	return done
}

// nextTFA waits for the answer to a TFR that forwarding sent.
func nextTFA(t *testing.T, done <-chan answered) sgd.MTForwardShortMessageAnswer {
	t.Helper()
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatalf("no TFA: %v", got.err)
		}
		return got.tfa
	case <-time.After(10 * time.Second):
		t.Fatal("the SC got no answer to its TFR")
		return sgd.MTForwardShortMessageAnswer{}
	}
}

// registered runs the registration of Alice through the IP-SM-GW, so
// that it holds her IMSI and knows that she takes short messages over IP
// (regevent.go). It returns the SUBSCRIBE, which a later NOTIFY of the
// test answers within.
func (h *harness) registered() *sip.Message {
	h.t.Helper()
	h.thirdPartyRegister(3600)
	subscribe := h.subscribed()
	h.registeredBy(notify(subscribe, 1, "active;expires=3761", regDoc(reginfo.Active, reginfo.Active, "+g.3gpp.smsip")), registered)
	return subscribe
}

var success = diameter.Base(diameter.DiameterSuccess)

// TestMTForwardShortMessage is TS 29.338 6.2.2 with TS 23.204 6.4: the
// short message of a TFR reaches the UE in a MESSAGE, and the TFA
// follows the UE's delivery report rather than the 200 to that MESSAGE
// (6.4 NOTE 4).
func TestMTForwardShortMessage(t *testing.T) {
	h := newHarness(t, ipsmgw.NewMemoryStore(), time.Minute, answerOK)
	h.registered()
	sc := h.overSGd()

	done := sc.forwarding(t, deliver)
	mt := h.next()
	// TS 23.204 6.4 step 6: the tel URI of the IMSI the TFR named.
	if mt.RequestURI != aliceTel {
		t.Errorf("Request-URI = %s, want %s", mt.RequestURI, aliceTel)
	}
	data, ok := parseRP(h.t, mt).(sms.RPDataNetworkToMS)
	if !ok {
		t.Fatalf("MESSAGE carries %+v, want RP-DATA", parseRP(h.t, mt))
	}
	if data.OriginatorAddress != sms.InternationalNumber("+"+scNumber) {
		t.Errorf("RP-OA = %v, want the SC of the TFR", data.OriginatorAddress)
	}
	tpdu, err := sms.ParseTPDU(data)
	if got, ok := tpdu.(sms.Deliver); err != nil || !ok || got.OriginatingAddress != deliver.OriginatingAddress {
		t.Errorf("the UE got %+v, %v; want the SMS-DELIVER of the TFR", tpdu, err)
	}
	select {
	case got := <-done:
		t.Fatalf("the TFA came before the delivery report: %+v", got)
	case <-time.After(100 * time.Millisecond):
	}

	h.send(deliveryReport(t, mt, sms.RPAck{Direction: sms.MSToNetwork, MessageReference: data.MessageReference,
		UserData: marshal(t, sms.DeliverReport{})}))
	tfa := nextTFA(t, done)
	if tfa.Result != success || tfa.SMDeliveryFailureCause != nil {
		t.Errorf("TFA = %+v, want DIAMETER_SUCCESS alone", tfa)
	}
	// The outcome went to the TFA, not to the SC stub of this node.
	select {
	case got := <-h.sc.reports:
		t.Errorf("the SC stub heard %+v of a short message that came over SGd", got)
	case <-time.After(50 * time.Millisecond):
	}
	// TS 23.204 6.5 step 7: the IP-SM-GW reports the delivery to the HSS
	// of the home network, naming the user by MSISDN and the service
	// centre of the TFR.
	rdr := h.nextDeliveryReport()
	if rdr.DestinationRealm != domain || rdr.UserIdentifier.MSISDN != aliceMSISDN || rdr.SCAddress != scNumber {
		t.Errorf("RDR to %q for %+v from %q, want the HSS of %s, MSISDN %s and SC %s",
			rdr.DestinationRealm, rdr.UserIdentifier, rdr.SCAddress, domain, aliceMSISDN, scNumber)
	}
	if o := rdr.SMDeliveryOutcome.IPSMGWSMDeliveryOutcome; o == nil || o.SMDeliveryCause != sgd.SMDeliveryCauseSuccessfulTransfer ||
		rdr.SMDeliveryOutcome.MMESMDeliveryOutcome != nil || rdr.SMDeliveryOutcome.SMSF3GPPSMDeliveryOutcome != nil {
		t.Errorf("SM-Delivery-Outcome = %+v, want a successful transfer through the IP-SM-GW alone", rdr.SMDeliveryOutcome)
	}
}

// nextDeliveryReport is the next Report SM Delivery Status that the
// IP-SM-GW of h sent the HSS.
func (h *harness) nextDeliveryReport() sgd.ReportSMDeliveryStatusRequest {
	h.t.Helper()
	select {
	case r := <-h.hss.deliveryReports:
		return r
	case <-time.After(5 * time.Second):
		h.t.Fatal("the IP-SM-GW sent the HSS no report of the delivery within 5 s")
		return sgd.ReportSMDeliveryStatusRequest{}
	}
}

// TestTFRSentAgainToAnotherInstance is RFC 6733 3: an SC that got no
// TFA in time sends the TFR again, with its Origin-Host and End-to-End
// Identifier and the T flag, and the copy may reach another instance of
// the IP-SM-GW. That one starts no delivery of its own: it answers with
// the outcome of the first copy's delivery, both while the UE has not
// answered yet and after the first copy has been answered, and the UE
// gets the short message once.
func TestTFRSentAgainToAnotherInstance(t *testing.T) {
	store := ipsmgw.NewMemoryStore()
	h := newHarness(t, store, time.Minute, answerOK)
	other, _ := h.start("ipsmgw-2."+domain, store, time.Minute, ipsmgw.Config{}, h.sc, h.hss)
	h.registered()
	tfr, again := sentTwice(t)

	first := handling(h.g, tfr)
	mt := h.next()
	during := handling(other, again)
	select {
	case m := <-h.received:
		t.Fatalf("the copy of the TFR delivered the short message again: %s", m)
	case got := <-during:
		t.Fatalf("the copy of the TFR was answered %+v before the UE answered", got)
	case <-time.After(200 * time.Millisecond):
	}
	data := parseRP(t, mt).(sms.RPDataNetworkToMS)
	h.send(deliveryReport(t, mt, sms.RPAck{Direction: sms.MSToNetwork, MessageReference: data.MessageReference,
		UserData: marshal(t, sms.DeliverReport{})}))

	for _, tfa := range []sgd.MTForwardShortMessageAnswer{tfaOf(t, first), tfaOf(t, during), tfaOf(t, handling(other, again))} {
		if tfa.Result != success || tfa.SMDeliveryFailureCause != nil {
			t.Errorf("TFA = %+v, want DIAMETER_SUCCESS alone", tfa)
		}
	}
	select {
	case m := <-h.received:
		t.Errorf("the copy of the TFR delivered the short message again: %s", m)
	case <-time.After(100 * time.Millisecond):
	}
}

// TestTFRSentAgainAfterTheUEDeregistered is RFC 6733 3: a copy of a TFR
// gets the answer of the first copy, also when the UE has deregistered
// in between. The copy is not refused for a user the IP-SM-GW no longer
// serves, which would have the SC deliver the short message again.
func TestTFRSentAgainAfterTheUEDeregistered(t *testing.T) {
	h := newHarness(t, ipsmgw.NewMemoryStore(), time.Minute, answerOK)
	subscribe := h.registered()
	tfr, again := sentTwice(t)

	first := handling(h.g, tfr)
	mt := h.next()
	data := parseRP(t, mt).(sms.RPDataNetworkToMS)
	h.send(deliveryReport(t, mt, sms.RPAck{Direction: sms.MSToNetwork, MessageReference: data.MessageReference,
		UserData: marshal(t, sms.DeliverReport{})}))
	if tfa := tfaOf(t, first); tfa.Result != success {
		t.Fatalf("TFA = %+v, want DIAMETER_SUCCESS", tfa)
	}
	h.send(notify(subscribe, 2, "terminated;reason=noresource", regDoc(reginfo.Terminated, reginfo.Terminated)))
	if got := h.nextUpdate(); got != unregistered {
		t.Fatalf("PUR = %+v, want %+v", got, unregistered)
	}

	if tfa := tfaOf(t, handling(h.g, again)); tfa.Result != success || tfa.SMDeliveryFailureCause != nil {
		t.Errorf("TFA to the copy = %+v, want DIAMETER_SUCCESS alone, the answer to the first", tfa)
	}
}

// TestTFRSentAgainLeavesUNRIAlone: a copy of a TFR whose first copy found
// the UE absent gets the same answer, and does not raise the IP-SM-GW's
// own UNRI again (RFC 6733 3). The first copy raised it, and a sign of
// life from the UE may have cleared it since. That holds also for a copy
// that looked for the first one just before the first one began.
func TestTFRSentAgainLeavesUNRIAlone(t *testing.T) {
	absent := diameter.Experimental(sgd.DiameterErrorAbsentUser)
	for _, tt := range []struct {
		name string
		// storeOfCopy is the Store of the instance that the copy reaches.
		storeOfCopy func(ipsmgw.Store) ipsmgw.Store
	}{
		{"after the first copy began", func(s ipsmgw.Store) ipsmgw.Store { return s }},
		{"while the first copy begins", func(s ipsmgw.Store) ipsmgw.Store { return copyBeforeTheFirstBegan{s} }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := ipsmgw.NewMemoryStore()
			h := newHarness(t, store, time.Minute, func(m *sip.Message) int {
				if m.Method == sip.MESSAGE {
					return 480
				}
				return 200
			})
			h.registered()
			other, _ := h.start("ipsmgw-2."+domain, tt.storeOfCopy(store), time.Minute, ipsmgw.Config{}, h.sc, h.hss)
			tfr, again := sentTwice(t)

			first := handling(h.g, tfr)
			h.next()
			if tfa := tfaOf(t, first); tfa.Result != absent {
				t.Fatalf("TFA = %+v, want DIAMETER_ERROR_ABSENT_USER", tfa)
			}
			// The UE shows a sign of life, which takes the flag.
			if set, err := store.TakeNotReachable(t.Context(), alice); err != nil || !set {
				t.Fatalf("the first copy did not mark the user unreachable: %v, %v", set, err)
			}

			if tfa := tfaOf(t, handling(other, again)); tfa.Result != absent {
				t.Errorf("TFA to the copy = %+v, want DIAMETER_ERROR_ABSENT_USER, the answer to the first", tfa)
			}
			if set, err := store.TakeNotReachable(t.Context(), alice); err != nil || set {
				t.Errorf("the copy marked the user unreachable again: %v, %v", set, err)
			}
			select {
			case m := <-h.received:
				t.Errorf("the copy of the TFR delivered the short message again: %s", m)
			case <-time.After(50 * time.Millisecond):
			}
		})
	}
}

// copyBeforeTheFirstBegan is the Store of an instance that a copy of a
// TFR reaches while the first copy is between its own look for a record
// and BeginTFR: the copy finds no record, and finds the first copy's
// delivery only when it begins its own.
type copyBeforeTheFirstBegan struct{ ipsmgw.Store }

func (copyBeforeTheFirstBegan) TFR(context.Context, string, time.Time) (string, bool, error) {
	return "", false, nil
}

// sentTwice is a TFR for Alice as the IP-SM-GW reads it, and the copy
// that an SC sends after it got no TFA in time: the same Origin-Host and
// End-to-End Identifier, and the T flag set (RFC 6733 3).
func sentTwice(t *testing.T) (tfr, again *diam.Message) {
	t.Helper()
	if err := sgd.LoadDictionary(); err != nil {
		t.Fatal(err)
	}
	tfr = overTheWire(t, sgd.MTForwardShortMessageRequest{
		Header: diameter.Header{SessionID: scDiameterHost + ";1;1", OriginHost: scDiameterHost, OriginRealm: domain,
			DestinationHost: gwDiameterHost, DestinationRealm: domain},
		UserName:  aliceIMSI,
		SCAddress: scNumber,
		SMRPUI:    marshal(t, deliver),
	}.Message())
	again = overTheWire(t, tfr)
	again.Header.CommandFlags |= diam.RetransmittedFlag
	return tfr, again
}

// overTheWire is m as a Diameter node reads it off a connection.
func overTheWire(t *testing.T, m *diam.Message) *diam.Message {
	t.Helper()
	b, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	read, err := diam.ReadMessage(bytes.NewReader(b), dict.Default)
	if err != nil {
		t.Fatal(err)
	}
	return read
}

// handling hands request to g on a goroutine of its own, as a Diameter
// node does, and gives its answer back.
func handling(g *ipsmgw.IPSMGW, request *diam.Message) <-chan *diam.Message {
	answers := make(chan *diam.Message, 1)
	go func() { answers <- g.Handle(request) }()
	return answers
}

// tfaOf waits for the TFA that handling gives back.
func tfaOf(t *testing.T, answers <-chan *diam.Message) sgd.MTForwardShortMessageAnswer {
	t.Helper()
	select {
	case m := <-answers:
		tfa, err := sgd.ParseMTForwardShortMessageAnswer(m)
		if err != nil {
			t.Fatal(err)
		}
		return tfa
	case <-time.After(10 * time.Second):
		t.Fatal("the TFR got no answer")
		return sgd.MTForwardShortMessageAnswer{}
	}
}

// outcomesThatFail is a Store whose reads of an outcome fail a number of
// times before they succeed, as a store that is briefly out of reach.
type outcomesThatFail struct {
	ipsmgw.Store
	fails atomic.Int32
}

func (s *outcomesThatFail) Outcome(ctx context.Context, reference string) (ipsmgw.Outcome, bool, error) {
	if s.fails.Add(-1) >= 0 {
		return 0, false, errUnreachable
	}
	return s.Store.Outcome(ctx, reference)
}

// A read of the outcome that fails is tried again: the delivery goes on
// meanwhile, and the TFA says how it ended.
func TestMTForwardShortMessageWhenAnOutcomeReadFails(t *testing.T) {
	store := &outcomesThatFail{Store: ipsmgw.NewMemoryStore()}
	store.fails.Store(3)
	h := newHarness(t, store, time.Minute, answerOK)
	h.registered()
	sc := h.overSGd()

	done := sc.forwarding(t, deliver)
	mt := h.next()
	data, ok := parseRP(h.t, mt).(sms.RPDataNetworkToMS)
	if !ok {
		t.Fatalf("MESSAGE carries %+v, want RP-DATA", parseRP(h.t, mt))
	}
	h.send(deliveryReport(t, mt, sms.RPAck{Direction: sms.MSToNetwork, MessageReference: data.MessageReference,
		UserData: marshal(t, sms.DeliverReport{})}))
	if tfa := nextTFA(t, done); tfa.Result != success {
		t.Errorf("TFA = %+v, want DIAMETER_SUCCESS", tfa)
	}
	if left := store.fails.Load(); left >= 0 {
		t.Errorf("%d failed reads left, want all of them used", left+1)
	}
}

// TestMTForwardShortMessageFailures is the mapping of TS 29.338
// 6.2.2.1 Table 6.2.2.1/2 and 7.3: what the UE or its network answers
// becomes the result of the TFA. The SIP status codes are those of TS
// 29.311 Table 6.1.4.4.1.1 (servicecentre.go). A user who was absent or
// unidentified, or had no memory, is reported to the HSS after the TFA,
// with the SM-Delivery-Cause of TS 29.338 5.3.3.19 (TS 23.204 6.5a step
// 17, TS 29.338 5.2.3.3); the other failures are not.
func TestMTForwardShortMessageFailures(t *testing.T) {
	memoryFull := &sgd.SMDeliveryFailureCause{SMEnumeratedDeliveryFailureCause: sgd.MemoryCapacityExceeded}
	ueError := &sgd.SMDeliveryFailureCause{SMEnumeratedDeliveryFailureCause: sgd.EquipmentProtocolError}
	tests := []struct {
		name string
		// status is what the UE's network answers the MESSAGE with; 200
		// means that the UE answers it and reports with report.
		status int
		report func(mr uint8) sms.RPMessage
		want   diameter.Result
		cause  *sgd.SMDeliveryFailureCause
		// notReachable is whether the IP-SM-GW marks the user unreachable
		// for short messages over IP (TS 23.204 6.5a).
		notReachable bool
		// reported is the SM-Delivery-Cause of the report to the HSS, or
		// nil for a failure that is not reported.
		reported *sgd.SMDeliveryCause
	}{
		{name: "the UE has no memory", status: 200, want: diameter.Experimental(sgd.DiameterErrorSMDeliveryFailure), cause: memoryFull,
			report: func(mr uint8) sms.RPMessage {
				return sms.RPError{Direction: sms.MSToNetwork, MessageReference: mr, Cause: sms.RPCauseMemoryCapacityExceeded}
			}, reported: ptr(sgd.SMDeliveryCauseUEMemoryCapacityExceeded)},
		{name: "the UE answers another RP-Cause", status: 200, want: diameter.Experimental(sgd.DiameterErrorSMDeliveryFailure), cause: ueError,
			report: func(mr uint8) sms.RPMessage {
				return sms.RPError{Direction: sms.MSToNetwork, MessageReference: mr, Cause: sms.RPCauseProtocolErrorUnspecified}
			}},
		{name: "the UE is not there", status: 480, want: diameter.Experimental(sgd.DiameterErrorAbsentUser), notReachable: true,
			reported: ptr(sgd.SMDeliveryCauseAbsentUser)},
		{name: "the UE is busy", status: 486, want: diameter.Experimental(sgd.DiameterErrorUserBusyForMTSMS)},
		{name: "no such user", status: 404, want: diameter.Experimental(sgd.DiameterErrorUserUnknown), notReachable: true,
			reported: ptr(sgd.SMDeliveryCauseAbsentUser)},
		{name: "the UE failed authentication", status: 401, want: diameter.Experimental(sgd.DiameterErrorIllegalUser)},
		{name: "the network cannot say", status: 500, want: diameter.Base(diameter.DiameterUnableToComply)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := ipsmgw.NewMemoryStore()
			// The status is for the MESSAGE of the short message; the
			// SUBSCRIBE of the registration is accepted whatever it is.
			h := newHarness(t, store, time.Minute, func(m *sip.Message) int {
				if m.Method == sip.MESSAGE {
					return tt.status
				}
				return 200
			})
			h.registered()
			sc := h.overSGd()

			done := sc.forwarding(t, deliver)
			mt := h.next()
			if tt.report != nil {
				data := parseRP(h.t, mt).(sms.RPDataNetworkToMS)
				h.send(deliveryReport(t, mt, tt.report(data.MessageReference)))
			}
			tfa := nextTFA(t, done)
			if tfa.Result != tt.want {
				t.Errorf("TFA result = %v, want %v", tfa.Result, tt.want)
			}
			if !sameFailureCause(tfa.SMDeliveryFailureCause, tt.cause) {
				t.Errorf("SM-Delivery-Failure-Cause = %+v, want %+v", tfa.SMDeliveryFailureCause, tt.cause)
			}
			set, err := store.TakeNotReachable(t.Context(), alice)
			if err != nil || set != tt.notReachable {
				t.Errorf("the user is marked unreachable: %v, %v; want %v", set, err, tt.notReachable)
			}
			if tt.reported == nil {
				select {
				case r := <-h.hss.deliveryReports:
					t.Errorf("the IP-SM-GW reported a failure that it does not report: %+v", r)
				case <-time.After(50 * time.Millisecond):
				}
				return
			}
			h.reportedFailure(*tt.reported)
		})
	}
}

// TestTheUEComesBackWhileItsAbsenceIsReported is TS 23.204 6.5b step 2
// for a UE that shows itself between the TFA of a delivery that found it
// absent and the answer to the report of its absence. Its sign of life
// takes the IP-SM-GW's own UNRI, which the IP-SM-GW raised before the
// TFA, and its Ready-For-SM reaches an HSS that has no service centre in
// the message waiting data yet; the report then sets UNRI in the HSS.
// The IP-SM-GW finds its flag gone once the report is answered, and tells
// the HSS again that the user can take short messages, so that the HSS
// clears UNRI and alerts the service centre. Where the flag is still
// there, nothing more goes to the HSS.
func TestTheUEComesBackWhileItsAbsenceIsReported(t *testing.T) {
	for _, back := range []bool{true, false} {
		t.Run(fmt.Sprintf("back=%v", back), func(t *testing.T) {
			store := ipsmgw.NewMemoryStore()
			h := newHarness(t, store, time.Minute, func(m *sip.Message) int {
				if m.Method == sip.MESSAGE {
					return 480
				}
				return 200
			})
			h.registered()
			if back {
				// What a request of the UE does on any instance while the
				// report is on its way: it takes the flag (regevent.go).
				hook := func() {
					if set, err := store.TakeNotReachable(context.Background(), alice); err != nil || !set {
						t.Errorf("the flag was not there to take while the report was on its way: %v, %v", set, err)
					}
				}
				h.hss.onReport.Store(&hook)
			}
			if tfa := nextTFA(t, h.overSGd().forwarding(t, deliver)); tfa.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) {
				t.Fatalf("TFA = %v, want DIAMETER_ERROR_ABSENT_USER", tfa.Result)
			}
			h.reportedFailure(sgd.SMDeliveryCauseAbsentUser)
			if !back {
				select {
				case n := <-h.hss.notifications:
					t.Errorf("the HSS heard %+v of a UE that has not come back", n)
				case <-time.After(100 * time.Millisecond):
				}
				return
			}
			if n, want := h.nextNotification(), readyForSM(aliceMSISDN, sgd.AlertReasonUEPresent); n != want {
				t.Errorf("Ready-For-SM = %+v, want %+v", n, want)
			}
		})
	}
}

func ptr[T any](v T) *T { return &v }

// reportedFailure checks that the next report of the IP-SM-GW of h to
// the HSS is the failure of the delivery to Alice from the service
// centre of the TFR, with cause.
func (h *harness) reportedFailure(cause sgd.SMDeliveryCause) {
	h.t.Helper()
	rdr := h.nextDeliveryReport()
	if rdr.DestinationRealm != domain || rdr.UserIdentifier.MSISDN != aliceMSISDN || rdr.SCAddress != scNumber {
		h.t.Errorf("RDR to %q for %+v from %q, want the HSS of %s, MSISDN %s and SC %s",
			rdr.DestinationRealm, rdr.UserIdentifier, rdr.SCAddress, domain, aliceMSISDN, scNumber)
	}
	if o := rdr.SMDeliveryOutcome.IPSMGWSMDeliveryOutcome; o == nil || o.SMDeliveryCause != cause ||
		rdr.SMDeliveryOutcome.MMESMDeliveryOutcome != nil || rdr.SMDeliveryOutcome.SMSF3GPPSMDeliveryOutcome != nil {
		h.t.Errorf("SM-Delivery-Outcome = %+v, want %v through the IP-SM-GW alone", rdr.SMDeliveryOutcome, cause)
	}
}

func sameFailureCause(got, want *sgd.SMDeliveryFailureCause) bool {
	if got == nil || want == nil {
		return got == want
	}
	return got.SMEnumeratedDeliveryFailureCause == want.SMEnumeratedDeliveryFailureCause
}

// TestMTForwardShortMessageForAUserItDoesNotServe: the IP-SM-GW answers
// for an IMSI it holds no user for as a serving node that does not know
// the IMSI does (TS 29.338 6.2.2.2), and sends no MESSAGE.
func TestMTForwardShortMessageForAUserItDoesNotServe(t *testing.T) {
	h := newHarness(t, ipsmgw.NewMemoryStore(), time.Minute, answerOK)
	h.registered()
	sc := h.overSGd()

	tfa, err := sc.forward("001010000000009", marshal(t, deliver))
	if err != nil {
		t.Fatal(err)
	}
	if want := diameter.Experimental(sgd.DiameterErrorUserUnknown); tfa.Result != want {
		t.Errorf("TFA result = %v, want %v", tfa.Result, want)
	}
	select {
	case m := <-h.received:
		t.Errorf("the IP-SM-GW sent %s for a user it does not serve", m.Method)
	case <-time.After(50 * time.Millisecond):
	}
}

// TestMTForwardShortMessageForAUserWhoTakesNone is TS 23.204 6.5b: a UE
// that is registered without the SMS over IP capability takes no short
// message, so the SC hears that the user is absent and the IP-SM-GW
// marks the user unreachable, without trying a MESSAGE.
func TestMTForwardShortMessageForAUserWhoTakesNone(t *testing.T) {
	store := ipsmgw.NewMemoryStore()
	h := newHarness(t, store, time.Minute, answerOK)
	subscribe := h.registered()
	sc := h.overSGd()

	// A NOTIFY says that Alice no longer has a contact that takes short
	// messages, so the IP-SM-GW withdraws its registration and keeps a
	// subscription that says she takes none.
	h.send(notify(subscribe, 2, "active;expires=3761", regDoc(reginfo.Active, reginfo.Active)))
	if got := h.nextUpdate(); got != unregistered {
		t.Fatalf("PUR = %+v, want %+v", got, unregistered)
	}
	// The subscription says that she takes none only once the HSS has
	// answered the PUR (regevent.go); a TFR before that would still find
	// her taking short messages, as one that the HSS sent before the PUR
	// would.
	waitFor(t, func() bool {
		sub, ok, err := store.RegSubscriptionOf(t.Context(), alice)
		return err == nil && ok && !sub.Available
	}, "the IP-SM-GW to note that the user takes no short messages over IP")

	tfa, err := sc.forward(aliceIMSI, marshal(t, deliver))
	if err != nil {
		t.Fatal(err)
	}
	if want := diameter.Experimental(sgd.DiameterErrorAbsentUser); tfa.Result != want {
		t.Errorf("TFA result = %v, want %v", tfa.Result, want)
	}
	if set, err := store.TakeNotReachable(t.Context(), alice); err != nil || !set {
		t.Errorf("the user is not marked unreachable: %v, %v", set, err)
	}
	// TS 23.204 6.5a step 17: the HSS hears of the absent user from the
	// IP-SM-GW, although the IP-SM-GW is no longer registered there.
	h.reportedFailure(sgd.SMDeliveryCauseAbsentUser)
	select {
	case m := <-h.received:
		t.Errorf("the IP-SM-GW sent %s to a user who takes no short message over IP", m.Method)
	case <-time.After(50 * time.Millisecond):
	}
}

// A copy of a TFR whose delivery has ended keeps its answer while the
// IP-SM-GW is out of service: answering it begins no delivery, and a
// DIAMETER_TOO_BUSY would tell the SC that the delivery had not begun
// (RFC 6733 3, 7.1.3). A new TFR is still refused.
func TestACopyOfADeliveredTFRKeepsItsAnswerWhileNotUnlocked(t *testing.T) {
	for _, state := range []maintenance.AdministrativeState{maintenance.ShuttingDown, maintenance.Locked} {
		t.Run(string(state), func(t *testing.T) {
			h := newHarness(t, ipsmgw.NewMemoryStore(), time.Minute, answerOK)
			h.registered()
			node := h.manage()
			tfr, again := sentTwice(t)
			first := handling(h.g, tfr)
			mt := h.next()
			data := parseRP(t, mt).(sms.RPDataNetworkToMS)
			h.send(deliveryReport(t, mt, sms.RPAck{Direction: sms.MSToNetwork, MessageReference: data.MessageReference,
				UserData: marshal(t, sms.DeliverReport{})}))
			if got := tfaOf(t, first); got.Result != success {
				t.Fatalf("TFA = %v, want DIAMETER_SUCCESS", got.Result)
			}

			// Another delivery in hand keeps a shut down in SHUTTINGDOWN.
			var another <-chan *diam.Message
			var anotherMT *sip.Message
			if state == maintenance.ShuttingDown {
				request := overTheWire(t, tfr)
				request.Header.EndToEndID++
				another = handling(h.g, request)
				anotherMT = h.next()
			}
			if got := setState(t, node, state); got.AdministrativeState != state {
				t.Fatalf("administrative state = %v, want %v", got.AdministrativeState, state)
			}

			if got := tfaOf(t, handling(h.g, again)); got.Result != success {
				t.Errorf("TFA to the copy = %v, want the DIAMETER_SUCCESS of the first", got.Result)
			}
			select {
			case m := <-h.received:
				t.Errorf("the copy had the IP-SM-GW send %s", m.Method)
			case <-time.After(50 * time.Millisecond):
			}
			fresh := overTheWire(t, tfr)
			fresh.Header.EndToEndID += 2
			fresh.Header.CommandFlags &^= diam.RetransmittedFlag
			if got := tfaOf(t, handling(h.g, fresh)); got.Result != diameter.Base(diameter.DiameterTooBusy) {
				t.Errorf("TFA to a new TFR = %v, want DIAMETER_TOO_BUSY", got.Result)
			}
			if another != nil {
				data := parseRP(t, anotherMT).(sms.RPDataNetworkToMS)
				h.send(deliveryReport(t, anotherMT, sms.RPAck{Direction: sms.MSToNetwork, MessageReference: data.MessageReference,
					UserData: marshal(t, sms.DeliverReport{})}))
				if got := tfaOf(t, another); got.Result != success {
					t.Errorf("TFA of the delivery in hand = %v, want DIAMETER_SUCCESS", got.Result)
				}
			}
		})
	}
}

// A copy of a TFR whose delivery is still going on when the IP-SM-GW
// shuts down waits for that delivery, as it would in service, and the
// shut down waits for the copy's answer.
func TestACopyOfATFRInHandWaitsForItsDeliveryWhileShuttingDown(t *testing.T) {
	h := newHarness(t, ipsmgw.NewMemoryStore(), time.Minute, answerOK)
	h.registered()
	node := h.manage()
	tfr, again := sentTwice(t)
	first := handling(h.g, tfr)
	mt := h.next()
	setState(t, node, maintenance.ShuttingDown)
	copied := handling(h.g, again)
	select {
	case m := <-copied:
		t.Fatalf("the copy was answered before the delivery ended: %v", m)
	case <-time.After(50 * time.Millisecond):
	}
	if got := administrativeState(node); got != maintenance.ShuttingDown {
		t.Errorf("with the delivery and its copy in hand, the state is %v, want SHUTTINGDOWN", got)
	}
	data := parseRP(t, mt).(sms.RPDataNetworkToMS)
	h.send(deliveryReport(t, mt, sms.RPAck{Direction: sms.MSToNetwork, MessageReference: data.MessageReference,
		UserData: marshal(t, sms.DeliverReport{})}))
	for name, answered := range map[string]<-chan *diam.Message{"first": first, "copy": copied} {
		if got := tfaOf(t, answered); got.Result != success {
			t.Errorf("TFA to the %s = %v, want DIAMETER_SUCCESS", name, got.Result)
		}
	}
	// The shut down ends once both have been answered.
	deadline := time.Now().Add(5 * time.Second)
	for administrativeState(node) != maintenance.Locked {
		if time.Now().After(deadline) {
			t.Fatalf("the state stayed %v after both TFAs, want LOCKED", administrativeState(node))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// administrativeState is the administrative state of the IP-SM-GW of
// node.
func administrativeState(node *maintenance.Node) maintenance.AdministrativeState {
	for _, f := range node.State().Functions {
		if f.Role == gwRole {
			return f.AdministrativeState
		}
	}
	return ""
}

// TestMTForwardShortMessageWhileNotUnlocked: an IP-SM-GW that the
// operator has out of service refuses a TFR with DIAMETER_TOO_BUSY, so
// that the SMS-GMSC takes the short message to another instance (RFC
// 6733 7.1.3). Nothing of the delivery has begun.
func TestMTForwardShortMessageWhileNotUnlocked(t *testing.T) {
	h := newHarness(t, ipsmgw.NewMemoryStore(), time.Minute, answerOK)
	h.registered()
	sc := h.overSGd()
	node := h.manage()
	setState(t, node, maintenance.ShuttingDown)

	tfa, err := sc.forward(aliceIMSI, marshal(t, deliver))
	if err != nil {
		t.Fatal(err)
	}
	if want := diameter.Base(diameter.DiameterTooBusy); tfa.Result != want {
		t.Errorf("TFA result = %v, want %v", tfa.Result, want)
	}
	// A protocol error travels with the E bit (RFC 6733 7.1.3).
	if raw := h.g.Handle(tfrFor(t, aliceIMSI, gwDiameterHost)); raw.Header.CommandFlags&diam.ErrorFlag == 0 {
		t.Error("the TFA with DIAMETER_TOO_BUSY has no E bit")
	}
	select {
	case m := <-h.received:
		t.Errorf("the IP-SM-GW sent %s while it was out of service", m.Method)
	case <-time.After(50 * time.Millisecond):
	}

	setState(t, node, maintenance.Unlocked)
	done := sc.forwarding(t, deliver)
	mt := h.next()
	data := parseRP(h.t, mt).(sms.RPDataNetworkToMS)
	h.send(deliveryReport(t, mt, sms.RPAck{Direction: sms.MSToNetwork, MessageReference: data.MessageReference}))
	if tfa := nextTFA(t, done); tfa.Result != success {
		t.Errorf("TFA after the unlock = %+v, want DIAMETER_SUCCESS", tfa)
	}
}

// TestSGdCommandThatIsNotATFR: a command the IP-SM-GW does not take gets
// the protocol error of RFC 6733 7.2, as it would on a node without this
// role.
func TestSGdCommandThatIsNotATFR(t *testing.T) {
	h := newHarness(t, ipsmgw.NewMemoryStore(), time.Minute, answerOK)
	if err := sgd.LoadDictionary(); err != nil {
		t.Fatal(err)
	}
	ofr := sgd.MOForwardShortMessageRequest{
		Header:         diameter.Header{SessionID: "sc;1", OriginHost: scDiameterHost, OriginRealm: domain, DestinationRealm: domain},
		SCAddress:      scNumber,
		UserIdentifier: sgd.UserIdentifier{UserName: aliceIMSI},
		SMRPUI:         []byte{0x00},
	}.Message()
	ofa := h.g.Handle(ofr)
	var raw struct {
		ResultCode uint32 `avp:"Result-Code"`
	}
	if err := ofa.Unmarshal(&raw); err != nil {
		t.Fatal(err)
	}
	if raw.ResultCode != diameter.DiameterCommandUnsupported || ofa.Header.CommandFlags&diam.ErrorFlag == 0 {
		t.Errorf("answer to an OFR = Result-Code %d, flags %#02x", raw.ResultCode, ofa.Header.CommandFlags)
	}
}

// flagStore is a MemoryStore that hands the test, after each
// PutNotReachable, the time until which it was asked to keep the flag.
type flagStore struct {
	*ipsmgw.MemoryStore
	until chan time.Time
	// beforePut, when set, runs once, before the first flag goes in.
	beforePut *func()
}

func (s flagStore) PutNotReachable(ctx context.Context, publicID string, expires time.Time) error {
	if s.beforePut != nil && *s.beforePut != nil {
		f := *s.beforePut
		*s.beforePut = nil
		f()
	}
	err := s.MemoryStore.PutNotReachable(ctx, publicID, expires)
	s.until <- expires
	return err
}

// nextFlag is the expiry of the next flag that the IP-SM-GW put.
func (s flagStore) nextFlag(t *testing.T) time.Time {
	t.Helper()
	select {
	case until := <-s.until:
		return until
	case <-time.After(5 * time.Second):
		t.Fatal("the IP-SM-GW put no unreachable flag")
		return time.Time{}
	}
}

// subscriptionExpires is when the store forgets Alice's subscription.
func (s flagStore) subscriptionExpires(t *testing.T) time.Time {
	t.Helper()
	sub, ok, err := s.RegSubscriptionOf(t.Context(), alice)
	if err != nil || !ok {
		t.Fatalf("RegSubscriptionOf(%s) = %v, %v", alice, ok, err)
	}
	return sub.Expires
}

// TestTheUnreachableFlagOutlastsARefreshThatCameBeforeIt: a
// reregistration refreshes the subscription after the delivery read it
// and before the 480 puts the flag. That reregistration found no flag,
// so the flag lasts as long as the refreshed subscription, for the
// reregistration after it.
func TestTheUnreachableFlagOutlastsARefreshThatCameBeforeIt(t *testing.T) {
	var beforePut func()
	store := flagStore{MemoryStore: ipsmgw.NewMemoryStore(), until: make(chan time.Time, 4), beforePut: &beforePut}
	h := newHarness(t, store, time.Minute, func(m *sip.Message) int {
		if m.Method == sip.MESSAGE {
			return 480
		}
		return 200
	})
	h.registered()
	sc := h.overSGd()
	refreshed := time.Now().Add(100 * time.Hour).Round(time.Second)
	beforePut = func() {
		sub, ok, err := store.RegSubscriptionOf(context.Background(), alice)
		if err != nil || !ok {
			t.Errorf("RegSubscriptionOf(%s) = %v, %v", alice, ok, err)
			return
		}
		sub.Expires = refreshed
		if err := store.PutRegSubscription(context.Background(), sub); err != nil {
			t.Error(err)
		}
	}
	if tfa := nextTFA(t, sc.forwarding(t, deliver)); tfa.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) {
		t.Fatalf("TFA result = %v, want DIAMETER_ERROR_ABSENT_USER", tfa.Result)
	}
	if first := store.nextFlag(t); !first.Before(refreshed) {
		t.Fatalf("the first flag goes at %v, want the expiry of the subscription before its refresh", first)
	}
	if again := store.nextFlag(t); !again.Equal(refreshed) {
		t.Errorf("the flag goes at %v, want %v, when the refreshed subscription goes", again, refreshed)
	}
}

// TestTheUnreachableFlagLastsAsLongAsTheSubscription: the flag that a
// 480 sets is what makes a reregistration of the user tell the HSS that
// the user is back (regevent.go), and the HSS keeps its own UNRI until
// it hears so, however long that takes (TS 23.040 3.2.6). A flag that
// went before the reregistration came would leave the HSS with UNRI for
// good, so the flag stays for as long as the subscription to the user's
// registration state, whose refresh that reregistration is. The
// registration here is one of 600000 seconds, longer than three days.
func TestTheUnreachableFlagLastsAsLongAsTheSubscription(t *testing.T) {
	store := flagStore{MemoryStore: ipsmgw.NewMemoryStore(), until: make(chan time.Time, 4)}
	h := newHarness(t, store, time.Minute, func(m *sip.Message) int {
		if m.Method == sip.MESSAGE {
			return 480
		}
		return 200
	})
	const registration = 600000
	h.thirdPartyRegister(registration)
	subscribe := h.subscribed()
	h.send(notify(subscribe, 1, "active;expires="+strconv.Itoa(registration+161), regDoc(reginfo.Active, reginfo.Active, "+g.3gpp.smsip")))
	if got := h.nextUpdate(); got != registered {
		t.Fatalf("PUR = %+v, want %+v", got, registered)
	}
	sc := h.overSGd()

	if tfa := nextTFA(t, sc.forwarding(t, deliver)); tfa.Result != diameter.Experimental(sgd.DiameterErrorAbsentUser) {
		t.Fatalf("TFA result = %v, want DIAMETER_ERROR_ABSENT_USER", tfa.Result)
	}
	if until, subscription := store.nextFlag(t), store.subscriptionExpires(t); until.Before(subscription) {
		t.Errorf("the flag of the 480 goes at %v, before the subscription at %v", until, subscription)
	}

	// The HSS refuses the notification of the reregistration, so the flag
	// goes back, for as long as the subscription that the reregistration
	// refreshed.
	refused := errors.New("DIAMETER_UNABLE_TO_COMPLY")
	h.hss.notifyFails.Store(&refused)
	h.thirdPartyRegister(registration)
	if until, subscription := store.nextFlag(t), store.subscriptionExpires(t); until.Before(subscription) {
		t.Errorf("the flag put back goes at %v, before the refreshed subscription at %v", until, subscription)
	}
	h.hss.notifyFails.Store(nil)
	h.thirdPartyRegister(registration)
	want := readyForSM("12025550101", sgd.AlertReasonUEPresent)
	if got := h.nextNotification(); got != want {
		t.Errorf("notification = %+v, want %+v", got, want)
	}
}
