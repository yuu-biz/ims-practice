package ue_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/sms"
	"github.com/yuu-biz/ims-practice/internal/ue"
)

const (
	ipsmgwURI = "sip:ipsmgw." + domain + ":5060"
	// The numbers are fictitious NANP numbers (555-0100 to 555-0199).
	scAddress = "+12025550100"
	senderNo  = "+12025550101"
)

// fakeNetwork stands for the P-CSCF and everything behind it: it
// registers the UE at once, and passes every other request of the UE to
// the test, answered with the status answer.
type fakeNetwork struct {
	t        *testing.T
	stack    *sip.Stack
	requests chan *sip.Message
	// contact is the URI that the UE registered, where requests to the
	// UE go.
	contact atomic.Pointer[string]
	// held has the transaction of each MESSAGE of a network that leaves
	// the response to the test (newFakeNetworkHolding).
	held chan *sip.ServerTransaction
}

// newFakeNetwork answers each MESSAGE 202, as the IP-SM-GW does.
func newFakeNetwork(t *testing.T) *fakeNetwork { return newFakeNetworkAnswering(t, 202) }

func newFakeNetworkAnswering(t *testing.T, answer int) *fakeNetwork {
	t.Helper()
	return newFakeNetworkWith(t, answer, false)
}

// newFakeNetworkHolding answers no MESSAGE by itself: the test answers
// each one through held, late or not at all. Other requests get 202.
func newFakeNetworkHolding(t *testing.T) *fakeNetwork {
	t.Helper()
	return newFakeNetworkWith(t, 202, true)
}

func newFakeNetworkWith(t *testing.T, answer int, holdMessages bool) *fakeNetwork {
	t.Helper()
	n := &fakeNetwork{t: t, requests: make(chan *sip.Message, 8), held: make(chan *sip.ServerTransaction, 8)}
	n.stack = stack(t, func(st *sip.ServerTransaction) {
		req := st.Request
		if req.Method == sip.REGISTER {
			if c, err := sip.ParseNameAddr(req.Get("Contact")); err == nil {
				n.contact.Store(&c.URI)
			}
			resp := sip.NewResponse(req, 200, sip.NewTag())
			resp.Add("Service-Route", "<sip:orig@scscf."+domain+":5060;lr>")
			resp.Add("P-Associated-URI", "<"+impu+">")
			resp.Add("Contact", req.Get("Contact"))
			st.Respond(resp)
			return
		}
		if holdMessages && req.Method == sip.MESSAGE {
			n.held <- st
		} else {
			st.Respond(sip.NewResponse(req, answer, sip.NewTag()))
		}
		n.requests <- req
	})
	return n
}

// hold is the transaction of the next MESSAGE of the UE, which has no
// response yet.
func (n *fakeNetwork) hold() *sip.ServerTransaction {
	n.t.Helper()
	select {
	case st := <-n.held:
		return st
	case <-time.After(5 * time.Second):
		n.t.Fatal("the UE sent no MESSAGE")
		return nil
	}
}

// next is the next request of the UE besides REGISTER.
func (n *fakeNetwork) next() *sip.Message {
	n.t.Helper()
	select {
	case m := <-n.requests:
		return m
	case <-time.After(5 * time.Second):
		n.t.Fatal("the UE sent no request")
		return nil
	}
}

// smsUE is a UE on a UA that takes MESSAGEs, registered with n.
func smsUE(t *testing.T, n *fakeNetwork) (*ue.UE, *sip.UA) {
	t.Helper()
	u, ua := newSMSUE(t, n.stack.LocalAddr(), impi, impu, password, ue.DefaultFeatures)
	if _, err := u.Register(context.Background()); err != nil {
		t.Fatal(err)
	}
	return u, ua
}

// newSMSUE is a UE whose requests go to pcscf, on a UA that hands it
// the MESSAGEs. It registers features in its Contact.
func newSMSUE(t *testing.T, pcscf netip.AddrPort, private, public, pass string, features sip.Params) (*ue.UE, *sip.UA) {
	t.Helper()
	tr := listenTransport(t)
	addr := tr.LocalAddr()
	cfg := ue.Config{PrivateIdentity: private, PublicIdentity: public, Password: pass, HomeDomain: domain,
		PCSCF: pcscf, PCSCFURI: "sip:pcscf." + domain + ":5060", Features: features, SCAddress: scAddress}
	contact := ue.NewContact(cfg, addr)
	// The UA needs the UE's ReceiveSMS before the UE exists.
	var u atomic.Pointer[ue.UE]
	ua, err := sip.NewUA(tr, sip.UAConfig{
		SentBy: addr.String(), Contact: contact.URI(), OnCall: func(c *sip.IncomingCall) { c.Reject(486) },
		OnMessage: func(st *sip.ServerTransaction) { u.Load().ReceiveSMS(st) },
	}, quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ua.Close)
	u.Store(ue.New(cfg, ua.Stack(), contact, quiet()))
	return u.Load(), ua
}

// mtMessage is a MESSAGE from the IP-SM-GW to the UE (TS 24.341
// 5.3.3.4.2) with body, sent straight to the UE's address.
func (n *fakeNetwork) mtMessage(ua *sip.UA, contentType string, body []byte, extra ...sip.HeaderField) (*sip.Message, int) {
	n.t.Helper()
	return n.mtMessageTo(ua.Stack().LocalAddr(), contentType, body, extra...)
}

// mtMessageTo is mtMessage to the UE whose SIP transport is at addr.
func (n *fakeNetwork) mtMessageTo(addr netip.AddrPort, contentType string, body []byte, extra ...sip.HeaderField) (*sip.Message, int) {
	n.t.Helper()
	m := &sip.Message{Method: sip.MESSAGE, RequestURI: *n.contact.Load()}
	m.Add("Max-Forwards", "70")
	m.Add("From", "<"+ipsmgwURI+">;tag="+sip.NewTag())
	m.Add("To", "<"+impu+">")
	m.Add("Call-ID", sip.NewCallID())
	m.Add("CSeq", "1 MESSAGE")
	m.Add("P-Asserted-Identity", "<"+ipsmgwURI+">")
	m.Add("Accept-Contact", "*;+g.3gpp.smsip;require;explicit")
	m.Add("Request-Disposition", "no-fork")
	for _, f := range extra {
		m.Add(f.Name, f.Value)
	}
	m.Add("Content-Type", contentType)
	m.Body = body
	ct, err := n.stack.SendRequest(m, sip.Destination{Transport: sip.UDP, Addr: addr})
	if err != nil {
		n.t.Fatal(err)
	}
	var final *sip.Message
	for r := range ct.Responses() {
		final = r
	}
	if final == nil {
		n.t.Fatalf("no final response: %v", ct.Err())
	}
	return m, final.StatusCode
}

// rpDataWith is an RP-DATA from the network with tpdu (TS 24.011
// 7.3.1.1).
func rpDataWith(t *testing.T, mr uint8, tpdu []byte) []byte {
	t.Helper()
	b, err := sms.RPDataNetworkToMS{MessageReference: mr, OriginatorAddress: sms.InternationalNumber(scAddress), UserData: tpdu}.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// deliverOf is an SMS-DELIVER of text from the test sender.
func deliverOf(t *testing.T, text string, scts time.Time) []byte {
	t.Helper()
	dcs, ud, err := sms.EncodeText(text)
	if err != nil {
		t.Fatal(err)
	}
	b, err := sms.Deliver{OriginatingAddress: sms.InternationalNumber(senderNo), DataCodingScheme: dcs,
		ServiceCentreTimeStamp: scts, UserData: ud}.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// report reads the RP message of a report the UE sent, after checking
// the header fields of TS 24.341 5.3.2.4.
func checkDeliveryReport(t *testing.T, report, delivered *sip.Message) sms.RPMessage {
	t.Helper()
	if report.Method != sip.MESSAGE || report.RequestURI != ipsmgwURI {
		t.Errorf("report is %s %s, want a MESSAGE to the IP-SM-GW", report.Method, report.RequestURI)
	}
	if to, _ := sip.ParseNameAddr(report.Get("To")); to.URI != ipsmgwURI {
		t.Errorf("To = %q, want the IP-SM-GW", report.Get("To"))
	}
	if from, _ := sip.ParseNameAddr(report.Get("From")); from.URI != impu {
		t.Errorf("From = %q, want the UE's public identity", report.Get("From"))
	}
	if got := report.Get("In-Reply-To"); got != delivered.Get("Call-ID") {
		t.Errorf("In-Reply-To = %q, want the Call-ID %q of the delivered MESSAGE", got, delivered.Get("Call-ID"))
	}
	if report.Get("Content-Type") != ue.SMSContentType || report.Get("Contact") != "" {
		t.Errorf("Content-Type %q and Contact %q, want %s and none", report.Get("Content-Type"), report.Get("Contact"), ue.SMSContentType)
	}
	if routes := report.GetAll("Route"); len(routes) != 2 {
		t.Errorf("Route = %v, want the P-CSCF and the Service-Route", routes)
	}
	m, err := sms.ParseRP(report.Body)
	if err != nil {
		t.Fatalf("report body: %v", err)
	}
	return m
}

// TestAnEmptyHistoryIsTwoEmptyLists: a UE that has sent and received
// nothing shows its short messages as two empty lists, as GET /sms
// describes them, not as null.
func TestAnEmptyHistoryIsTwoEmptyLists(t *testing.T) {
	n := newFakeNetwork(t)
	u, _ := smsUE(t, n)
	b, err := json.Marshal(u.SMS())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"sent":[],"received":[]}`; got != want {
		t.Errorf("the history of a new UE is %s, want %s", got, want)
	}
}

// TS 24.341 5.3.2.3 and 5.3.2.4: the UE answers 200, keeps the message,
// and acknowledges it in a MESSAGE of its own, an RP-ACK with the RP-MR
// of the RP-DATA and an SMS-DELIVER-REPORT.
func TestTheUEReceivesAShortMessage(t *testing.T) {
	for _, text := range []string{"Hello from the IMS @ 10:00", "こんにちは、IMS の SMS です"} {
		n := newFakeNetwork(t)
		u, ua := smsUE(t, n)
		scts := time.Date(2026, 11, 20, 10, 0, 0, 0, time.FixedZone("", 9*3600))
		delivered, code := n.mtMessage(ua, ue.SMSContentType, rpDataWith(t, 42, deliverOf(t, text, scts)))
		if code != 200 {
			t.Fatalf("MT MESSAGE got %d, want 200", code)
		}
		ack, ok := checkDeliveryReport(t, n.next(), delivered).(sms.RPAck)
		if !ok || ack.Direction != sms.MSToNetwork || ack.MessageReference != 42 {
			t.Fatalf("report %+v, want an RP-ACK from the MS for RP-MR 42", ack)
		}
		if tpdu, err := sms.ParseTPDU(ack); err != nil {
			t.Errorf("RP-ACK carries no SMS-DELIVER-REPORT: %v", err)
		} else if _, ok := tpdu.(sms.DeliverReport); !ok {
			t.Errorf("RP-ACK carries %T", tpdu)
		}
		got := u.SMS().Received
		if len(got) != 1 || got[0].From != senderNo || got[0].Text != text || !got[0].ServiceCentreTimeStamp.Equal(scts) ||
			got[0].CallID != delivered.Get("Call-ID") {
			t.Errorf("received %+v, want %q from %s", got, text, senderNo)
		}
	}
}

// TS 24.011 9.3: the UE refuses what it cannot take with RP-ERROR, and
// TS 23.040 9.2.2.1a a TPDU it cannot take with TP-FCS besides.
func TestTheUERefusesWhatItCannotTake(t *testing.T) {
	deliver8Bit, err := sms.Deliver{OriginatingAddress: sms.InternationalNumber(senderNo), DataCodingScheme: 0x04,
		ServiceCentreTimeStamp: time.Now(), UserData: sms.UserData{Length: 2, Data: []byte{1, 2}}}.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		body  []byte
		cause sms.RPCause
		fcs   sms.FailureCause // 0: no SMS-DELIVER-REPORT
	}{
		{"reserved RP-MTI", []byte{0x07, 9, 0, 0}, sms.RPCauseMessageTypeNonExistent, 0},
		{"RP-DATA cut short", []byte{0x01, 9, 0x05}, sms.RPCauseInvalidMandatoryInformation, 0},
		{"RP-SMMA, which goes the other way", []byte{0x06, 9}, sms.RPCauseMessageNotCompatibleWithState, 0},
		{"8 bit data", rpDataWith(t, 9, deliver8Bit), sms.RPCauseProtocolErrorUnspecified, sms.FCSDataCodingSchemeNotSupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := newFakeNetwork(t)
			u, ua := smsUE(t, n)
			delivered, code := n.mtMessage(ua, ue.SMSContentType, tt.body)
			if code != 200 {
				t.Fatalf("MT MESSAGE got %d, want 200", code)
			}
			e, ok := checkDeliveryReport(t, n.next(), delivered).(sms.RPError)
			if !ok || e.MessageReference != 9 || e.Cause != tt.cause {
				t.Fatalf("report %+v, want RP-ERROR for RP-MR 9 with cause %d", e, tt.cause)
			}
			if tt.fcs != 0 {
				tpdu, err := sms.ParseTPDU(e)
				if r, ok := tpdu.(sms.DeliverReport); err != nil || !ok || r.FailureCause != tt.fcs {
					t.Errorf("RP-ERROR carries %+v (%v), want TP-FCS %#x", tpdu, err, tt.fcs)
				}
			}
			if got := u.SMS().Received; len(got) != 0 {
				t.Errorf("the UE kept %+v", got)
			}
		})
	}
}

// RFC 3261 21.4.13: a MESSAGE with a body other than a short message
// gets 415 with the type the UE takes.
func TestTheUEOnlyTakesShortMessages(t *testing.T) {
	n := newFakeNetwork(t)
	_, ua := smsUE(t, n)
	if _, code := n.mtMessage(ua, "text/plain", []byte("hello")); code != 415 {
		t.Errorf("text/plain MESSAGE got %d, want 415", code)
	}
}

// submitted checks the MESSAGE of TS 24.341 5.3.1.2 that SendSMS sent,
// and returns the RP-DATA and the SMS-SUBMIT in it.
func submitted(t *testing.T, m *sip.Message) (sms.RPDataMSToNetwork, sms.Submit) {
	t.Helper()
	psi := "tel:" + scAddress
	if m.Method != sip.MESSAGE || m.RequestURI != psi {
		t.Errorf("request is %s %s, want a MESSAGE to the PSI of the SC", m.Method, m.RequestURI)
	}
	if to, _ := sip.ParseNameAddr(m.Get("To")); to.URI != psi {
		t.Errorf("To = %q, want the PSI of the SC", m.Get("To"))
	}
	if from, _ := sip.ParseNameAddr(m.Get("From")); from.URI != impu {
		t.Errorf("From = %q, want the UE's public identity", m.Get("From"))
	}
	if m.Get("Content-Type") != ue.SMSContentType || m.Get("Contact") != "" || m.Get("In-Reply-To") != "" {
		t.Errorf("Content-Type %q, Contact %q, In-Reply-To %q; want %s and neither of the others",
			m.Get("Content-Type"), m.Get("Contact"), m.Get("In-Reply-To"), ue.SMSContentType)
	}
	if routes := m.GetAll("Route"); len(routes) != 2 || routes[1] != "<sip:orig@scscf."+domain+":5060;lr>" {
		t.Errorf("Route = %v, want the P-CSCF and the Service-Route", routes)
	}
	rp, err := sms.ParseRP(m.Body)
	if err != nil {
		t.Fatalf("body: %v", err)
	}
	data, ok := rp.(sms.RPDataMSToNetwork)
	if !ok || data.DestinationAddress.String() != scAddress {
		t.Fatalf("body %+v, want RP-DATA to the SC", rp)
	}
	tpdu, err := sms.ParseTPDU(data)
	if err != nil {
		t.Fatalf("TPDU: %v", err)
	}
	return data, tpdu.(sms.Submit)
}

// marshal is m on the wire.
func marshal(t *testing.T, m sms.RPMessage) []byte {
	t.Helper()
	b, err := m.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// waitSent waits until the short message with callID is in state.
func waitSent(t *testing.T, u *ue.UE, callID string, done func(ue.SentSMS) bool) ue.SentSMS {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var got ue.SentSMS
	_, err := u.WaitSMS(ctx, func(h ue.SMSHistory) bool {
		for _, s := range h.Sent {
			if s.CallID == callID {
				got = s
				return done(s)
			}
		}
		return false
	})
	if err != nil {
		t.Fatalf("short message %s: %+v (%v)", callID, got, err)
	}
	return got
}

// TS 24.341 5.3.1.2: the UE submits an SMS-SUBMIT in an RP-DATA, and the
// submit report that comes back with its Call-ID in In-Reply-To tells it
// that the SC took the message. 5.3.1.3: the status report it asked for
// comes as an RP-DATA, which it acknowledges.
func TestTheUESendsAShortMessage(t *testing.T) {
	n := newFakeNetwork(t)
	u, ua := smsUE(t, n)
	const to, text = "+12025550102", "Hello from the IMS"
	sent, err := u.SendSMS(context.Background(), ue.OutgoingSMS{To: to, Text: text, StatusReport: true})
	if err != nil {
		t.Fatal(err)
	}
	req := n.next()
	data, submit := submitted(t, req)
	if got, _ := sms.DecodeText(submit.DataCodingScheme, submit.UserData); got != text ||
		submit.DestinationAddress.String() != to || !submit.StatusReportRequest || submit.MessageReference != sent.MessageReference {
		t.Errorf("SMS-SUBMIT %+v with text %q, want %q to %s with TP-SRR", submit, got, text, to)
	}
	if sent.State != ue.Submitted || sent.CallID != req.Get("Call-ID") || sent.RPMessageReference != data.MessageReference {
		t.Errorf("sent %+v", sent)
	}

	// TS 24.341 5.3.1.2: a submit report for a short message the UE did
	// not send gets 488.
	ack := sms.RPAck{Direction: sms.NetworkToMS, MessageReference: data.MessageReference}
	if _, code := n.mtMessage(ua, ue.SMSContentType, marshal(t, ack), sip.HeaderField{Name: "In-Reply-To", Value: "unknown@callid"}); code != 488 {
		t.Errorf("submit report for another Call-ID got %d, want 488", code)
	}
	scts := time.Date(2026, 11, 20, 10, 0, 5, 0, time.UTC)
	report, err := sms.SubmitReport{ServiceCentreTimeStamp: scts}.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	ack.UserData = report
	if _, code := n.mtMessage(ua, ue.SMSContentType, marshal(t, ack), sip.HeaderField{Name: "In-Reply-To", Value: sent.CallID}); code != 200 {
		t.Errorf("submit report got %d, want 200", code)
	}
	got := waitSent(t, u, sent.CallID, func(s ue.SentSMS) bool { return s.State == ue.SubmitAccepted })
	if got.ServiceCentreTimeStamp == nil || !got.ServiceCentreTimeStamp.Equal(scts) {
		t.Errorf("TP-SCTS %v, want %v", got.ServiceCentreTimeStamp, scts)
	}

	statusReport, err := sms.StatusReport{MessageReference: sent.MessageReference, RecipientAddress: sms.InternationalNumber(to),
		ServiceCentreTimeStamp: scts, DischargeTime: scts.Add(time.Second), Status: sms.StatusReceivedBySME}.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	delivered, code := n.mtMessage(ua, ue.SMSContentType, rpDataWith(t, 77, statusReport))
	if code != 200 {
		t.Fatalf("status report got %d, want 200", code)
	}
	if a, ok := checkDeliveryReport(t, n.next(), delivered).(sms.RPAck); !ok || a.MessageReference != 77 {
		t.Errorf("report %+v, want an RP-ACK for RP-MR 77", a)
	}
	got = waitSent(t, u, sent.CallID, func(s ue.SentSMS) bool { return s.StatusReport != nil })
	if got.StatusReport.Status != sms.StatusReceivedBySME || !got.StatusReport.DischargeTime.Equal(scts.Add(time.Second)) {
		t.Errorf("status report %+v", got.StatusReport)
	}
}

// TestTheHistoryKeepsTheLatestShortMessages: a UE that runs for long
// keeps the latest 50 short messages of each direction, as a phone with
// a store of its own does, so that its status does not grow with every
// message.
func TestTheHistoryKeepsTheLatestShortMessages(t *testing.T) {
	const kept = 50
	n := newFakeNetwork(t)
	u, ua := smsUE(t, n)
	for i := range kept + 2 {
		text := fmt.Sprintf("message %d", i)
		if _, err := u.SendSMS(context.Background(), ue.OutgoingSMS{To: "+12025550102", Text: text}); err != nil {
			t.Fatal(err)
		}
		n.next()
		if _, code := n.mtMessage(ua, ue.SMSContentType, rpDataWith(t, uint8(i), deliverOf(t, text, time.Now()))); code != 200 {
			t.Fatalf("MT MESSAGE %d got %d, want 200", i, code)
		}
		n.next() // the delivery report
	}
	var want, sent, received []string
	for i := 2; i < kept+2; i++ {
		want = append(want, fmt.Sprintf("message %d", i))
	}
	h := u.SMS()
	for _, m := range h.Sent {
		sent = append(sent, m.Text)
	}
	for _, m := range h.Received {
		received = append(received, m.Text)
	}
	if !slices.Equal(sent, want) {
		t.Errorf("sent %q, want %q", sent, want)
	}
	if !slices.Equal(received, want) {
		t.Errorf("received %q, want %q", received, want)
	}
}

// The SC may start the delivery before the IP-SM-GW sends the submit
// report, and SIP puts no order on separate MESSAGEs (RFC 3428 7), so
// the status report can come first. The UE keeps both.
func TestStatusReportBeforeSubmitReport(t *testing.T) {
	n := newFakeNetwork(t)
	u, ua := smsUE(t, n)
	const to = "+12025550102"
	sent, err := u.SendSMS(context.Background(), ue.OutgoingSMS{To: to, Text: "quick", StatusReport: true})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := submitted(t, n.next())
	scts := time.Date(2026, 11, 20, 10, 0, 5, 0, time.UTC)

	statusReport, err := sms.StatusReport{MessageReference: sent.MessageReference, RecipientAddress: sms.InternationalNumber(to),
		ServiceCentreTimeStamp: scts, DischargeTime: scts.Add(time.Second), Status: sms.StatusReceivedBySME}.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if _, code := n.mtMessage(ua, ue.SMSContentType, rpDataWith(t, 77, statusReport)); code != 200 {
		t.Fatalf("status report got %d, want 200", code)
	}
	n.next() // the delivery report for the status report
	if got := waitSent(t, u, sent.CallID, func(s ue.SentSMS) bool { return s.StatusReport != nil }); got.State != ue.Submitted {
		t.Errorf("state %s before the submit report, want %s", got.State, ue.Submitted)
	}

	report, err := sms.SubmitReport{ServiceCentreTimeStamp: scts}.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	ack := sms.RPAck{Direction: sms.NetworkToMS, MessageReference: data.MessageReference, UserData: report}
	if _, code := n.mtMessage(ua, ue.SMSContentType, marshal(t, ack), sip.HeaderField{Name: "In-Reply-To", Value: sent.CallID}); code != 200 {
		t.Errorf("submit report got %d, want 200", code)
	}
	got := waitSent(t, u, sent.CallID, func(s ue.SentSMS) bool { return s.State == ue.SubmitAccepted })
	if got.StatusReport == nil || got.StatusReport.Status != sms.StatusReceivedBySME {
		t.Errorf("after the submit report: %+v, want the status report kept", got)
	}
}

// TP-MR is 8 bits and wraps, so an old status report that arrives late can
// carry the TP-MR of a newer short message. TP-RA (the TP-DA of the
// SMS-SUBMIT) and TP-SCTS (the one in its submit report) tell them apart
// (TS 23.040 9.2.2.3): a report for another recipient or another time of
// arrival at the SC is not recorded on the message, but is still
// acknowledged.
func TestStatusReportForAnotherShortMessageIsNotRecorded(t *testing.T) {
	n := newFakeNetwork(t)
	u, ua := smsUE(t, n)
	const to = "+12025550102"
	sent, err := u.SendSMS(context.Background(), ue.OutgoingSMS{To: to, Text: "new", StatusReport: true})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := submitted(t, n.next())
	scts := time.Date(2026, 11, 20, 10, 0, 5, 0, time.UTC)
	submitReport, err := sms.SubmitReport{ServiceCentreTimeStamp: scts}.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	ack := sms.RPAck{Direction: sms.NetworkToMS, MessageReference: data.MessageReference, UserData: submitReport}
	if _, code := n.mtMessage(ua, ue.SMSContentType, marshal(t, ack), sip.HeaderField{Name: "In-Reply-To", Value: sent.CallID}); code != 200 {
		t.Fatalf("submit report got %d, want 200", code)
	}
	waitSent(t, u, sent.CallID, func(s ue.SentSMS) bool { return s.State == ue.SubmitAccepted })

	report := func(recipient string, at time.Time) {
		t.Helper()
		b, err := sms.StatusReport{MessageReference: sent.MessageReference, RecipientAddress: sms.InternationalNumber(recipient),
			ServiceCentreTimeStamp: at, DischargeTime: at.Add(time.Second), Status: sms.StatusReceivedBySME}.Marshal()
		if err != nil {
			t.Fatal(err)
		}
		delivered, code := n.mtMessage(ua, ue.SMSContentType, rpDataWith(t, 77, b))
		if code != 200 {
			t.Fatalf("status report got %d, want 200", code)
		}
		if _, ok := checkDeliveryReport(t, n.next(), delivered).(sms.RPAck); !ok {
			t.Error("the status report was not acknowledged with an RP-ACK")
		}
	}
	report("+12025550103", scts)
	report(to, scts.Add(-time.Hour))
	if got := waitSent(t, u, sent.CallID, func(ue.SentSMS) bool { return true }); got.StatusReport != nil {
		t.Fatalf("recorded a status report for another short message: %+v", got.StatusReport)
	}

	report(to, scts)
	if got := waitSent(t, u, sent.CallID, func(s ue.SentSMS) bool { return s.StatusReport != nil }); got.StatusReport.Status != sms.StatusReceivedBySME {
		t.Errorf("status report %+v", got.StatusReport)
	}
}

// TS 24.341 5.3.1.2: an RP-ERROR in the submit report says that the SC
// refused the message, with RP-Cause and TP-FCS.
func TestTheSCRefusesAShortMessage(t *testing.T) {
	n := newFakeNetwork(t)
	u, ua := smsUE(t, n)
	sent, err := u.SendSMS(context.Background(), ue.OutgoingSMS{To: "+12025550198", Text: "nobody"})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := submitted(t, n.next())
	report, err := sms.SubmitReport{FailureCause: sms.FCSInvalidSMEAddress, ServiceCentreTimeStamp: time.Now()}.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	e := sms.RPError{Direction: sms.NetworkToMS, MessageReference: data.MessageReference, Cause: sms.RPCauseUnassignedNumber, UserData: report}
	if _, code := n.mtMessage(ua, ue.SMSContentType, marshal(t, e), sip.HeaderField{Name: "In-Reply-To", Value: sent.CallID}); code != 200 {
		t.Errorf("submit report got %d, want 200", code)
	}
	got := waitSent(t, u, sent.CallID, func(s ue.SentSMS) bool { return s.State != ue.Submitted })
	if got.State != ue.SubmitFailed || got.RPCause != sms.RPCauseUnassignedNumber || got.FailureCause != sms.FCSInvalidSMEAddress {
		t.Errorf("sent %+v, want failed with RP-Cause 1 and TP-FCS 0xc3", got)
	}
}

// The submit report comes in a MESSAGE of its own, which stands alone,
// with no tie to the submission or its response (RFC 3428 2), so it can
// come first. Its RP-ACK or RP-ERROR answers the RP-DATA, and takes the
// UE's SMR entity out of the Wait for RP-ACK state (TS 24.011 6.3.1):
// however the wait for the response ends afterwards, the short message
// stays as the report left it. SendSMS returns it as the history has
// it, with the error of the MESSAGE when it got no 2xx.
func TestASubmitReportBeforeTheResponseToTheSubmission(t *testing.T) {
	reports := []struct {
		name  string
		rp    func(mr uint8) sms.RPMessage
		state ue.SubmitState
		cause sms.RPCause
	}{
		{"RP-ACK", func(mr uint8) sms.RPMessage {
			return sms.RPAck{Direction: sms.NetworkToMS, MessageReference: mr}
		}, ue.SubmitAccepted, 0},
		{"RP-ERROR", func(mr uint8) sms.RPMessage {
			return sms.RPError{Direction: sms.NetworkToMS, MessageReference: mr, Cause: sms.RPCauseUnassignedNumber}
		}, ue.SubmitFailed, sms.RPCauseUnassignedNumber},
	}
	ends := []struct {
		name string
		// end ends the wait for the response to the submission st.
		end func(st *sip.ServerTransaction, cancel context.CancelFunc)
		// returned tells whether err is what SendSMS is to return.
		returned func(err error) bool
	}{
		{"202", func(st *sip.ServerTransaction, _ context.CancelFunc) {
			st.Respond(sip.NewResponse(st.Request, 202, sip.NewTag()))
		}, func(err error) bool { return err == nil }},
		{"408", func(st *sip.ServerTransaction, _ context.CancelFunc) {
			st.Respond(sip.NewResponse(st.Request, 408, sip.NewTag()))
		}, func(err error) bool { var r *ue.SMSRefused; return errors.As(err, &r) && r.StatusCode == 408 }},
		{"no response", func(_ *sip.ServerTransaction, cancel context.CancelFunc) { cancel() },
			func(err error) bool { return errors.Is(err, context.Canceled) }},
	}
	for _, report := range reports {
		for _, end := range ends {
			t.Run(report.name+" then "+end.name, func(t *testing.T) {
				n := newFakeNetworkHolding(t)
				u, ua := smsUE(t, n)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				type result struct {
					sent ue.SentSMS
					err  error
				}
				returned := make(chan result, 1)
				go func() {
					sent, err := u.SendSMS(ctx, ue.OutgoingSMS{To: "+12025550102", Text: "early"})
					returned <- result{sent, err}
				}()
				st := n.hold()
				data, _ := submitted(t, st.Request)
				callID := st.Request.Get("Call-ID")
				if _, code := n.mtMessage(ua, ue.SMSContentType, marshal(t, report.rp(data.MessageReference)),
					sip.HeaderField{Name: "In-Reply-To", Value: callID}); code != 200 {
					t.Fatalf("submit report got %d, want 200", code)
				}
				waitSent(t, u, callID, func(s ue.SentSMS) bool { return s.State == report.state })

				end.end(st, cancel)
				var r result
				select {
				case r = <-returned:
				case <-time.After(5 * time.Second):
					t.Fatal("SendSMS did not return after the wait for the response ended")
				}
				if !end.returned(r.err) {
					t.Errorf("SendSMS returned the error %v", r.err)
				}
				if r.sent.CallID != callID || r.sent.State != report.state || r.sent.RPCause != report.cause {
					t.Errorf("SendSMS returned %+v, want %s with RP-Cause %d", r.sent, report.state, report.cause)
				}
				if h := u.SMS(); len(h.Sent) != 1 || !reflect.DeepEqual(h.Sent[0], r.sent) {
					t.Errorf("history %+v, want what SendSMS returned, %+v", h.Sent, r.sent)
				}
			})
		}
	}
}

// TS 24.011 6.3.1: when the wait for the response to the
// submission ends without a submit report, nothing tells the UE what
// became of the short message. SendSMS fails, and the UE keeps no
// record of it.
func TestASubmissionWithoutAResponseOrAReport(t *testing.T) {
	n := newFakeNetworkHolding(t)
	u, _ := smsUE(t, n)
	ctx, cancel := context.WithCancel(context.Background())
	returned := make(chan error, 1)
	go func() {
		_, err := u.SendSMS(ctx, ue.OutgoingSMS{To: "+12025550102", Text: "lost"})
		returned <- err
	}()
	n.hold()
	cancel()
	select {
	case err := <-returned:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("SendSMS: %v, want the end of its context", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SendSMS did not return after its context ended")
	}
	if h := u.SMS(); len(h.Sent) != 0 {
		t.Errorf("sent %+v, want none", h.Sent)
	}
}

// The control API answers POST /sms with the short message as GET /sms
// lists it. When the submit report came before the MESSAGE got a final
// response that is no 2xx, the report has told what became of the short
// message, so POST /sms answers 200 with it rather than the failure of
// the MESSAGE.
func TestPhoneAnswersWithTheSubmitReportThatCameFirst(t *testing.T) {
	n := newFakeNetworkHolding(t)
	p := newPhone(t, n.stack.LocalAddr(), impi, impu, password, autoAnswer)
	type answer struct {
		code int
		body string
		err  error
	}
	answered := make(chan answer, 1)
	go func() {
		resp, err := http.Post(p.url+"/sms", "application/json", strings.NewReader(`{"to": "+12025550102", "text": "early"}`))
		if err != nil {
			answered <- answer{err: err}
			return
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		answered <- answer{resp.StatusCode, string(b), err}
	}()
	st := n.hold()
	data, _ := submitted(t, st.Request)
	callID := st.Request.Get("Call-ID")
	ack := sms.RPAck{Direction: sms.NetworkToMS, MessageReference: data.MessageReference}
	if _, code := n.mtMessageTo(p.addr, ue.SMSContentType, marshal(t, ack), sip.HeaderField{Name: "In-Reply-To", Value: callID}); code != 200 {
		t.Fatalf("submit report got %d, want 200", code)
	}
	var history ue.SMSHistory
	for deadline := time.Now().Add(5 * time.Second); len(history.Sent) != 1 || history.Sent[0].State != ue.SubmitAccepted; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("GET /sms: %+v, want the short message accepted", history)
		}
		code, body := p.do("GET", "/sms", "")
		if err := json.Unmarshal([]byte(body), &history); code != http.StatusOK || err != nil {
			t.Fatalf("GET /sms: %d %s", code, body)
		}
	}

	st.Respond(sip.NewResponse(st.Request, 408, sip.NewTag()))
	var a answer
	select {
	case a = <-answered:
	case <-time.After(5 * time.Second):
		t.Fatal("POST /sms did not answer after the MESSAGE got its final response")
	}
	var sent ue.SentSMS
	if a.err != nil || a.code != http.StatusOK || json.Unmarshal([]byte(a.body), &sent) != nil {
		t.Fatalf("POST /sms: %d %s (%v), want 200 with the short message", a.code, a.body, a.err)
	}
	if code, body := p.do("GET", "/sms", ""); code != http.StatusOK || json.Unmarshal([]byte(body), &history) != nil ||
		len(history.Sent) != 1 || !reflect.DeepEqual(history.Sent[0], sent) {
		t.Errorf("POST /sms answered %+v, GET /sms lists %d %s", sent, code, body)
	}
	if sent.CallID != callID || sent.State != ue.SubmitAccepted {
		t.Errorf("POST /sms answered %+v, want the short message accepted", sent)
	}
}

// TS 24.011 9.3 through TS 24.007 11.2.4: a submit report with an IE
// the UE does not know still reports, and an RP-ERROR whose RP-Cause is
// broken counts as one with cause 111. Neither is answered.
func TestSubmitReportsThatAreHardToRead(t *testing.T) {
	tests := []struct {
		name  string
		body  func(mr uint8) []byte
		state ue.SubmitState
		cause sms.RPCause
	}{
		// RP-ACK with an IE of IEI 0x42, which no release defines yet.
		{"RP-ACK with an unknown IE", func(mr uint8) []byte { return []byte{0x03, mr, 0x42, 0x01, 0x00} }, ue.SubmitAccepted, 0},
		// RP-ERROR with an empty RP-Cause.
		{"RP-ERROR without a cause", func(mr uint8) []byte { return []byte{0x05, mr, 0x00} }, ue.SubmitFailed, sms.RPCauseProtocolErrorUnspecified},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := newFakeNetwork(t)
			u, ua := smsUE(t, n)
			sent, err := u.SendSMS(context.Background(), ue.OutgoingSMS{To: "+12025550102", Text: "hi"})
			if err != nil {
				t.Fatal(err)
			}
			data, _ := submitted(t, n.next())
			if _, code := n.mtMessage(ua, ue.SMSContentType, tt.body(data.MessageReference),
				sip.HeaderField{Name: "In-Reply-To", Value: sent.CallID}); code != 200 {
				t.Errorf("submit report got %d, want 200", code)
			}
			got := waitSent(t, u, sent.CallID, func(s ue.SentSMS) bool { return s.State != ue.Submitted })
			if got.State != tt.state || got.RPCause != tt.cause {
				t.Errorf("sent %+v, want %s with RP-Cause %d", got, tt.state, tt.cause)
			}
			select {
			case m := <-n.requests:
				t.Errorf("the UE answered the submit report with %q", m.Body)
			case <-time.After(200 * time.Millisecond):
			}
		})
	}
}

// RFC 3428 7: a MESSAGE that the network refuses fails SendSMS, and the
// UE keeps no record of it; nor does it send what is no short message.
func TestShortMessagesThatAreNotSent(t *testing.T) {
	n := newFakeNetworkAnswering(t, 403)
	u, _ := smsUE(t, n)
	var refused *ue.SMSRefused
	if _, err := u.SendSMS(context.Background(), ue.OutgoingSMS{To: "+12025550102", Text: "hi"}); !errors.As(err, &refused) || refused.StatusCode != 403 {
		t.Errorf("SendSMS: %v, want the 403", err)
	}
	n.next()
	if _, err := u.SendSMS(context.Background(), ue.OutgoingSMS{To: "12025550102", Text: "hi"}); err == nil {
		t.Error("SendSMS took a number without +")
	}
	if _, err := u.SendSMS(context.Background(), ue.OutgoingSMS{To: "+12025550102", Text: strings.Repeat("a", 161)}); !errors.Is(err, sms.ErrTextTooLong) {
		t.Errorf("SendSMS of 161 characters: %v, want ErrTextTooLong", err)
	}
	if h := u.SMS(); len(h.Sent) != 0 {
		t.Errorf("sent %+v, want none", h.Sent)
	}
}
