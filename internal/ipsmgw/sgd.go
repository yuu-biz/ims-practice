package ipsmgw

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"

	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/ims"
	"github.com/yuu-biz/ims-practice/internal/sgd"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/sms"
)

// This file is the IP-SM-GW as a serving node of SGd, which TS 23.204
// 5.2.4 has it appear to an SMS-GMSC as: the SMS-GMSC brings a short
// message for a user of this network in a TFR, the IP-SM-GW delivers it
// to the UE over SIP as it delivers any other (deliver.go), and the TFA
// says how that ended (TS 29.338 6.2.2, TS 23.204 6.4 and 6.5a).
//
// The TFR names the recipient by the MT Correlation ID that the
// IP-SM-GW gave the SMS-GMSC in its answer to the routing info query
// (routing.go), or by the IMSI itself, which the IP-SM-GW read over Sh
// when it registered itself for the user (regevent.go). Either way it
// only ever arrives for a user this IP-SM-GW has registered.
//
// The TFA waits for the UE's delivery report, which comes in a MESSAGE
// of its own and may reach another instance (TS 23.204 6.5 step 3 asks
// for the same instance; DNS does not promise it, which is why the
// delivery is in the Store). The instance that ends the delivery leaves
// the outcome in the Store under a reference of the TFR's own, and this
// one reads it there.
//
// An SMS-GMSC that got no TFA in time may send the TFR again, with the
// same Origin-Host and End-to-End Identifier and the T flag set (RFC
// 6733 3, 5.5.4), and the copy may reach another instance. The SC of
// this project sends no such copy: it tries again later with a new TFR
// (smsc.SMSC.forward), which the IP-SM-GW delivers anew. RFC 6733 3
// has a duplicate get the answer of the original and change nothing that
// the original set, so the delivery that a TFR begins is kept in the
// Store under the name of the request (BeginTFR). A copy begins no
// delivery of its own and raises no UNRI: it waits for the outcome of
// the first copy's delivery and answers with it, whether that delivery
// is still under way or has ended (answerToCopy). The copy is looked for
// before the user is, since the UE may have deregistered after the first
// copy. Every TFR is checked, whether it has the T flag or not,
// since the first copy may arrive after the second (RFC 6733 Appendix
// C).
//
// SIMPLIFIED: TS 23.204 6.4 step 5 and 6.5a. The IP-SM-GW selects no
// domain: it delivers over IMS and nowhere else. A delivery that fails
// is not tried again through an MSC, an SGSN, an MME or an SMSF,
// because this project has no such serving node for the IP-SM-GW to
// reach, and the TFA reports the failure of the one domain there is.
//
// After each TFR, the IP-SM-GW reports to the HSS how the delivery
// ended, in a Report SM Delivery Status (TS 29.338 5.2.3, TS 23.204
// 5.3.2). The HSS takes these reports of the IP-SM-GW instead of the
// ones of the SMS-GMSC, whose content it ignores (TS 23.204 6.5 step 8,
// 6.5a step 19), so they are what the message waiting data of the user
// rests on:
//
//   - A delivery that got through (TS 23.204 6.5 step 7) clears what the
//     HSS holds for the UE and alerts the service centres that still
//     wait (TS 23.040 3.2.6 items 2g and 2h). The SMS-GMSC would report
//     it where the answer to its routing info query showed a flag of the
//     HSS (TS 23.040 10.1 operation 3), but that answer came from this
//     IP-SM-GW, which does not ask the HSS (routing.go) and so sends no
//     MWD-Status.
//   - A delivery that failed because the UE was absent, or had no
//     memory, has the HSS put the address of the service centre in the
//     message waiting data, with UNRI or MCEF (TS 23.204 6.5a step 17,
//     TS 23.040 3.2.6 and its item 1e, TS 29.338 5.2.3.3). The IP-SM-GW
//     sets its own UNRI for an absent UE as well (store.go), since only
//     this node hears that the UE is back over IMS (regevent.go).
//
// TS 29.338 5.2.3.3 leaves out the report of a failure that the HSS
// knows already, which the IP-SM-GW would learn from the
// MAP_INFORM_SERVICE_CENTRE of the HSS. The IP-SM-GW does not ask the
// HSS, so it knows neither the message waiting data nor the flags, and
// reports every delivery.
//
// SIMPLIFIED: TS 23.204 6.5a step 18 and 6.5b step 2. The IP-SM-GW
// subscribes to no one-time notification that the UE is reachable again
// at the transport layer, which the HSS would send once an MME, an SGSN
// or an AMF told it so; TS 29.328 has such a subscription of an AS to
// UE reachability for IP, with One-Time-Notification (6.1.3, 7.6.17).
// The EPC of this project has no MME that speaks to the HSS, so nothing
// would ever fire the notification. The IP-SM-GW hears of the UE's
// return over IMS from the reg event subscription it holds anyway (TS
// 24.341 5.3.3.2), and from each request of the user.
//
// SIMPLIFIED: TS 29.338 Table 5.2.3.1-1 and TS 23.040 3.2.6. The report
// of an absent user carries no Absent-User-Diagnostic-SM, so the HSS
// keeps no UNRR, the reason why the UE was absent. The IP-SM-GW keeps
// the outcome of a delivery, not why the UE did not take it, and no node
// of this project reads the reason.

// outcomePoll is how often the instance that holds a TFR looks in the
// Store for the outcome of its delivery. It is the delay that a
// delivery which ends at once adds to the TFA, and at the other end one
// read of the Store per outstanding TFR in that time.
const outcomePoll = 50 * time.Millisecond

// Handle answers the Diameter requests that reach the node of the
// IP-SM-GW: over SGd the TFR of a short message for a user it serves
// (TS 29.338 6.2.2), and over S6c the routing info query of an SMS-GMSC
// that the HSS forwarded to it (routing.go). Every other command gets
// the protocol error of RFC 6733 7.2, as it would on a node without this
// role.
//
// A request that does not parse is answered DIAMETER_UNABLE_TO_COMPLY,
// as the HSS answers one it cannot read: the IP-SM-GW cannot say which
// AVP of TS 29.338 5.3.2.3 or 6.3.2.5 the sender left out without
// reading it.
func (g *IPSMGW) Handle(request *diam.Message) *diam.Message {
	identity := g.cfg.Diameter
	if request.Header.ApplicationID == sgd.ApplicationIDS6c && request.Header.CommandCode == sgd.CommandSendRoutingInfoForSM {
		srr, err := sgd.ParseSendRoutingInfoForSMRequest(request)
		if err != nil {
			g.log.Warn("cannot read request", "error", err.Error())
			return sgd.SendRoutingInfoForSMAnswer{Result: diameter.Base(diameter.DiameterUnableToComply)}.Message(request, identity)
		}
		return g.sendRoutingInfoForSM(context.Background(), srr).Message(request, identity)
	}
	if request.Header.ApplicationID != sgd.ApplicationIDSGd || request.Header.CommandCode != sgd.CommandMTForwardShortMessage {
		return diameter.CommandUnsupportedAnswer(identity, request)
	}
	tfr, err := sgd.ParseMTForwardShortMessageRequest(request)
	if err != nil {
		g.log.Warn("cannot read request", "error", err.Error())
		return sgd.MTForwardShortMessageAnswer{Result: diameter.Base(diameter.DiameterUnableToComply)}.Message(request, identity)
	}
	return g.mtForwardShortMessage(context.Background(), request, tfr).Message(request, identity)
}

// mtForwardShortMessage delivers the short message of a TFR to the UE
// and answers once the delivery has ended. It runs for as long as the
// delivery takes, up to TR1N, on the goroutine that the Diameter node
// gives each request.
//
// The whole of it is one user of the IP-SM-GW, so that a shut down
// waits for the TFA: an instance that stopped in between would leave
// the SMS-GMSC without an answer until its own timer ran out, and the
// delivery it had begun would then be reported to nobody. That is the
// one piece of work of this role which takes longer than a few SIP
// transactions, so the timeout_seconds of a shut down has to allow for
// it (maintenance.go).
//
// message is the TFR as it came: the report of how the delivery ended
// goes out to the HSS once its answer is on its way.
func (g *IPSMGW) mtForwardShortMessage(ctx context.Context, message *diam.Message, r sgd.MTForwardShortMessageRequest) sgd.MTForwardShortMessageAnswer {
	log := g.log.With("command", "TFR", "session_id", r.SessionID, "user_name", r.UserName)

	// A copy is answered with the first copy's delivery before anything
	// that depends on the user as the IP-SM-GW holds it now: the UE may
	// have deregistered since, and a refusal would have the SC deliver
	// the short message again. That holds while the IP-SM-GW is out of
	// service as well: answering a copy begins no delivery, and a
	// DIAMETER_TOO_BUSY would tell the SC that the delivery had not begun
	// although the first copy delivered it (RFC 6733 3 asks for the same
	// answer to a duplicate). The Service Centre, with no other instance
	// to send the copy to, would then deliver the short message again.
	request := diameter.DuplicateKey(r.OriginHost, r.EndToEndID)
	first, copied, err := g.store.TFR(ctx, request, time.Now())
	if err == nil && copied {
		g.userArrived()
		defer g.userQuit()
		return g.answerToCopy(ctx, r, first, log)
	}
	if !g.unlocked() {
		// RFC 6733 7.1.3: the SMS-GMSC should try an alternate peer,
		// and the Service Centre tries the other instances of the
		// IP-SM-GW in the realm. No delivery of this request has begun,
		// so nothing is lost by refusing it.
		if err != nil {
			log = log.With("store_error", err.Error())
		}
		log.Info("short message refused while not unlocked")
		return answer(diameter.Base(diameter.DiameterTooBusy))
	}
	if err != nil {
		log.Warn("the TFR was not told from a copy: the store failed", "error", err.Error())
		return answer(diameter.Base(diameter.DiameterUnableToComply))
	}
	g.userArrived()
	defer g.userQuit()

	user, correlated, err := g.recipientOfUserName(ctx, r.UserName)
	if err != nil {
		log.Warn("the MT Correlation ID of the short message was not read: the store failed", "error", err.Error())
		return answer(diameter.Base(diameter.DiameterUnableToComply))
	}
	log = log.With("imsi", user.IMSI)
	sub, ok, err := g.store.RegSubscriptionOfIMSI(ctx, user.IMSI)
	switch {
	case err != nil:
		log.Warn("the user of the short message was not read: the store failed", "error", err.Error())
		return answer(diameter.Base(diameter.DiameterUnableToComply))
	case !ok && correlated:
		// The IP-SM-GW gave out this MT Correlation ID for a user it knew
		// a moment ago, whose registration has ended since. It knows the
		// IMSI, and the UE is not reachable: TS 29.338 6.2.2.2 answers that
		// DIAMETER_ERROR_ABSENT_USER, and TS 23.204 6.5b has a UE that is
		// not registered in the IMS take no short message. The HSS hears
		// of the absent user from this IP-SM-GW, by the MSISDN of the
		// query that the ID answered (6.5a step 17), and alerts the SC
		// when the user registers again (TS 23.040 3.2.6 item 2c). There
		// is no subscription left to keep the IP-SM-GW's own UNRI with:
		// the next registration starts a new one, whose PUR is the news
		// for the HSS itself.
		log.Info("short message for a user whose registration ended after the MT Correlation ID was given out")
		if user.MSISDN != "" {
			g.afterAnswer(message, func() {
				g.reportDeliveryStatus(context.Background(), user.MSISDN, r.SCAddress, sgd.SMDeliveryCauseAbsentUser, log)
			})
		}
		return answer(diameter.Experimental(sgd.DiameterErrorAbsentUser))
	case !ok:
		// TS 29.338 6.2.2.2 has a serving node that does not know the IMSI
		// answer so. The IP-SM-GW knows the IMSIs of the users it has
		// registered, and the TFR names one of them by IMSI only where an
		// SMS-GMSC had the IMSI from the HSS, so an unknown one is a user
		// this IP-SM-GW does not serve, or an MT Correlation ID that has
		// expired.
		log.Info("short message for an IMSI this IP-SM-GW holds no user for")
		return answer(diameter.Experimental(sgd.DiameterErrorUserUnknown))
	case !sub.Available:
		// TS 23.204 6.5b: a UE that is not registered in the IMS, or is
		// registered without the SMS over IP capability, takes no short
		// message, and the SC hears that the user is absent.
		log.Info("short message for a user who takes none over IP", "public_identity", sub.PublicIdentity)
		g.afterDelivery(ctx, message, sub, r.SCAddress, AbsentSubscriber, log)
		return answer(diameter.Experimental(sgd.DiameterErrorAbsentUser))
	}
	tpdu, err := sms.ParseTPDU(sms.RPDataNetworkToMS{UserData: r.SMRPUI})
	if err != nil {
		// An SM-RP-UI this IP-SM-GW cannot read is one it cannot put in an
		// RP-DATA for the UE either.
		log.Info("the short message does not decode", "error", err.Error())
		return answer(diameter.Base(diameter.DiameterUnableToComply))
	}
	log = log.With("public_identity", sub.PublicIdentity)

	// The outcome of the delivery meets this request in the Store under
	// a reference that names this one TFR for every instance of the
	// IP-SM-GW: the Session-Id (RFC 6733 8.8), with a tag of this request
	// beside it, so that a new TFR in the same session waits for its own
	// delivery and never for the outcome of an earlier one. A copy of the
	// TFR waits for the delivery of the first copy instead.
	reference := r.SessionID + ";" + sip.NewTag()
	now := time.Now()
	deadline := now.Add(g.outcomeWait())
	switch first, err := g.store.BeginTFR(ctx, request, reference, now, now.Add(diameter.DuplicateWindow)); {
	case err != nil:
		log.Warn("the short message was not delivered: the store failed", "error", err.Error())
		return answer(diameter.Base(diameter.DiameterUnableToComply))
	case first != reference:
		// A copy that another instance began in the meantime.
		return g.answerToCopy(ctx, r, first, log)
	}
	g.Deliver(Delivery{
		Reference:     reference,
		Recipient:     recipientOf(sub),
		TPDU:          tpdu,
		ServiceCentre: sms.InternationalNumber("+" + r.SCAddress),
		OverSGd:       true,
	})
	outcome, err := g.awaitOutcome(ctx, reference, deadline, log)
	if err != nil {
		// Only a Store that failed gets here: every delivery ends, at the
		// latest when TR1N runs out (deliver.go).
		log.Warn("the short message is answered without an outcome", "error", err.Error())
		return answer(diameter.Base(diameter.DiameterUnableToComply))
	}
	g.afterDelivery(ctx, message, sub, r.SCAddress, outcome, log)
	a := answerOf(outcome)
	log.Info("short message answered", "outcome", outcome.String(), "result", a.Result.String())
	return a
}

// answerToCopy answers a copy of a TFR with the outcome of the delivery
// that the first copy began, reference (RFC 6733 3). It changes nothing
// that the first copy set: it begins no delivery, and leaves the
// IP-SM-GW's own UNRI to the first copy, which raised it if the UE was
// absent and which a sign of life from the UE may have cleared since.
func (g *IPSMGW) answerToCopy(ctx context.Context, r sgd.MTForwardShortMessageRequest, reference string, log *slog.Logger) sgd.MTForwardShortMessageAnswer {
	log = log.With("origin_host", r.OriginHost, "end_to_end", r.EndToEndID, "reference", reference)
	log.Info("TFR sent again: it waits for the delivery of the first copy")
	outcome, err := g.awaitOutcome(ctx, reference, time.Now().Add(g.outcomeWait()), log)
	if err != nil {
		// A Store that failed gets here, or a copy whose first instance
		// stopped before the delivery began.
		log.Warn("the copy of the TFR is answered without an outcome", "error", err.Error())
		return answer(diameter.Base(diameter.DiameterUnableToComply))
	}
	a := answerOf(outcome)
	log.Info("TFR sent again: answered as the first copy was", "outcome", outcome.String(), "result", a.Result.String())
	return a
}

// afterAnswer runs f once the answer to request is on its way
// (Config.AfterAnswer). Until f has run, it counts as a user of the
// IP-SM-GW, so that a shut down waits for it.
func (g *IPSMGW) afterAnswer(request *diam.Message, f func()) {
	g.userArrived()
	run := func() {
		defer g.userQuit()
		f()
	}
	if g.cfg.AfterAnswer == nil {
		go run()
		return
	}
	g.cfg.AfterAnswer(request, run)
}

// afterDelivery does what the outcome of the delivery of a TFR for the
// user of sub asks of the IP-SM-GW besides the TFA: it sets its own
// UNRI for a UE that was absent, and reports the outcome to the HSS
// once the TFA is on its way (message is the TFR as it came).
//
// An unidentified subscriber counts as an absent one, as Table 1 of TS
// 23.040 3.3.2 lists it among the reasons of an absent subscriber, and TS
// 29.338 5.2.3.3 has it reported with them: SM-Delivery-Cause has no
// value of its own for it (5.3.3.19).
func (g *IPSMGW) afterDelivery(ctx context.Context, message *diam.Message, sub RegSubscription, scAddress string, outcome Outcome, log *slog.Logger) {
	cause, ok := reportedCauses[outcome]
	if !ok {
		return
	}
	if cause == sgd.SMDeliveryCauseAbsentUser {
		g.setNotReachable(ctx, sub, log)
	}
	g.afterAnswer(message, func() { g.reportDeliveryOf(context.Background(), sub, scAddress, cause, log) })
}

// reportDeliveryOf reports the outcome of a delivery to the user of
// sub, whom it names by MSISDN (numberOf), with cause. After the report
// of an absent UE, it checks that the UE did not come back while the
// report was on its way (reachableMeanwhile).
func (g *IPSMGW) reportDeliveryOf(ctx context.Context, sub RegSubscription, scAddress string, cause sgd.SMDeliveryCause, log *slog.Logger) {
	msisdn, err := g.numberOf(ctx, &sub, nil)
	switch {
	case err != nil:
		log.Warn("the delivery is not reported to the HSS: the MSISDN was not read", "error", err.Error())
		return
	case msisdn == "":
		log.Info("the delivery is not reported to the HSS: the user has no MSISDN")
		return
	}
	if g.reportDeliveryStatus(ctx, msisdn, scAddress, cause, log) && cause == sgd.SMDeliveryCauseAbsentUser {
		g.reachableMeanwhile(ctx, sub.PublicIdentity, msisdn, log)
	}
}

// reachableMeanwhile tells the HSS that the user of publicID can take
// short messages, where the UE came back between the TFA and the answer
// to the report of its absence. The IP-SM-GW raised its own UNRI before
// the TFA, and a request of the UE, or a reregistration, in that time
// took the flag and sent a Ready-For-SM (regevent.go) that found no
// service centre in the message waiting data of the HSS. The report
// then set UNRI in the HSS, which would stay set while the UE only
// went on registering again. So the IP-SM-GW looks at its flag once the
// report is in: a flag that is gone means that the UE has shown itself
// since, and the HSS hears again, in a Ready-For-SM with UE_PRESENT, that
// the user is there (TS 23.204 6.5b step 2, TS 23.040 3.2.6 item 2c).
//
// A request of the UE whose Ready-For-SM comes after the report alerts
// the service centre itself; the notice of this function then adds a
// second alert, which only has the service centre try once more. As in
// tellReachable, a user who is no longer registered with the SMS over IP
// capability gets no notice (6.5b step 2d).
func (g *IPSMGW) reachableMeanwhile(ctx context.Context, publicID, msisdn string, log *slog.Logger) {
	set, err := g.store.NotReachable(ctx, publicID)
	switch {
	case err != nil:
		log.Warn("the unreachable flag was not read after the report of the absent user: the store failed", "error", err.Error())
		return
	case set:
		return
	}
	sub, ok, err := g.store.RegSubscriptionOf(ctx, publicID)
	switch {
	case err != nil:
		log.Warn("the registration state of the user was not read after the report of the absent user: the store failed", "error", err.Error())
		return
	case !ok || !sub.Available:
		return
	}
	result, err := g.readyForSM(ctx, msisdn, sgd.AlertReasonUEPresent)
	if err != nil || !result.Success() {
		log.Warn("the return of the user during the report was not passed to the HSS", "result", result.String(), "error", errorText(err))
		return
	}
	log.Info("the user came back while its absence was reported; the HSS is told that it can take short messages")
}

// reportedCauses is the SM-Delivery-Cause with which the IP-SM-GW
// reports each outcome of a delivery to the HSS (TS 29.338 5.3.3.19).
// The other outcomes are not reported: TS 29.338 5.2.3.3 reports a
// failure only for an absent or unidentified user and a full memory,
// after which the short message waits at the service centre for an
// alert.
var reportedCauses = map[Outcome]sgd.SMDeliveryCause{
	Delivered:              sgd.SMDeliveryCauseSuccessfulTransfer,
	AbsentSubscriber:       sgd.SMDeliveryCauseAbsentUser,
	UnidentifiedSubscriber: sgd.SMDeliveryCauseAbsentUser,
	MemoryCapacityExceeded: sgd.SMDeliveryCauseUEMemoryCapacityExceeded,
}

// reportDeliveryStatus tells the HSS how the short message from the
// service centre at scAddress ended for the user of msisdn: a Report SM
// Delivery Status whose IP-SM-GW-SM-Delivery-Outcome carries cause (TS
// 29.338 5.2.3, TS 23.204 6.5 step 7 and 6.5a step 17). It reports
// whether the HSS took the report.
//
// The report goes out once; the Diameter layer sends it again only to
// another instance of the HSS when its connection fails. Whether or not
// the HSS answers, the short message has reached the UE, or waits at
// the service centre, which tries it again on its own. An HSS that did
// not hear of a delivery keeps its flags until the next notification of
// the UE, or the report of a later delivery, clears them; one that did
// not hear of a failure has no service centre in the message waiting
// data, alerts nobody when the UE is back, and the short message waits
// for the retry of the service centre.
func (g *IPSMGW) reportDeliveryStatus(ctx context.Context, msisdn, scAddress string, cause sgd.SMDeliveryCause, log *slog.Logger) bool {
	log = log.With("sm_delivery_cause", cause.String())
	a, err := g.hss.ReportSMDeliveryStatus(ctx, sgd.ReportSMDeliveryStatusRequest{
		Header:         diameter.Header{DestinationRealm: g.cfg.HomeDomain},
		UserIdentifier: sgd.UserIdentifier{MSISDN: msisdn},
		SCAddress:      scAddress,
		SMDeliveryOutcome: sgd.SMDeliveryOutcome{
			IPSMGWSMDeliveryOutcome: &sgd.NodeSMDeliveryOutcome{SMDeliveryCause: cause},
		},
	})
	switch {
	case err != nil:
		log.Warn("the HSS did not answer the report of the delivery", "error", err.Error())
		return false
	case !a.Result.Success():
		log.Info("the HSS refused the report of the delivery", "result", a.Result.String())
		return false
	}
	log.Info("the delivery is reported to the HSS")
	return true
}

// recipientOf is where the MESSAGE of a short message from an SMS-GMSC
// goes: TS 23.204 6.4 step 6 has the IP-SM-GW address the UE by the tel
// URI of the IMSI it was given, and by a SIP URI where there is no tel
// URI. The number of the subscription is the MSISDN that the
// third-party REGISTER carried, in international format without "+" (TS
// 29.328 7.6.9).
func recipientOf(sub RegSubscription) string {
	if sub.MSISDN != "" {
		return "tel:+" + sub.MSISDN
	}
	return sub.PublicIdentity
}

// DefaultOutcomeWait is outcomeWait with the default timers: how long
// an IP-SM-GW of this project holds a TFR before it answers. The
// SMS-GMSC has to wait longer than this for the TFA (TS 23.204 6.5a
// NOTE 1), so the role that wires an SMS-GMSC reads it to set that
// timer.
const DefaultOutcomeWait = defaultReportTimeout + ims.SweepInterval + time.Second

// outcomeWait is how long the instance that holds a TFR waits for the
// outcome of its delivery: TR1N, after which the delivery ends without
// a report, and the round of the sweep that ends it, which comes within
// SweepInterval and takes a few store operations (deliver.go).
//
// TS 23.204 6.5a NOTE 1 has the timer of the SMS-GMSC reconfigured
// where it leaves the IP-SM-GW too little time, so the wait is the one
// the delivery needs rather than one cut to fit that timer.
func (g *IPSMGW) outcomeWait() time.Duration {
	return g.cfg.ReportTimeout + g.cfg.SweepInterval + time.Second
}

// awaitOutcome reads the outcome of the delivery of reference in the
// Store once it is there, looking every outcomePoll. It gives up at
// deadline, which only a Store that failed reaches: a read that fails
// is tried again at the next look, since the delivery goes on and its
// outcome may still arrive.
func (g *IPSMGW) awaitOutcome(ctx context.Context, reference string, deadline time.Time, log *slog.Logger) (Outcome, error) {
	var last error
	for {
		outcome, ok, err := g.store.Outcome(ctx, reference)
		switch {
		case err != nil:
			log.Warn("the outcome of the delivery was not read: the store failed", "error", err.Error())
			last = err
		case ok:
			return outcome, nil
		}
		if !time.Now().Before(deadline) {
			if last != nil {
				return 0, fmt.Errorf("ipsmgw: no outcome of the delivery of %s within %s: %w", reference, g.outcomeWait(), last)
			}
			return 0, fmt.Errorf("ipsmgw: no outcome of the delivery of %s within %s", reference, g.outcomeWait())
		}
		select {
		case <-time.After(outcomePoll):
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
}

// setNotReachable raises the IP-SM-GW's own UNRI for the user of sub,
// whom a short message did not reach because the UE was absent (TS
// 23.204 6.5a, TS 23.040 3.2.6). The next sign of life from the user
// clears it and tells the HSS (regevent.go).
//
// TS 23.040 3.2.6 has UNRI cleared by an event and by no timer, in the
// HSS as here, while the Store keeps nothing for ever. The flag stays
// for as long as the subscription to the user's registration state
// (notReachableUntil). A Store that will not take it loses that
// notification, and the HSS keeps its UNRI until the PUR of the user's
// next registration after a deregistration.
//
// A reregistration may refresh sub after it was read and before the flag
// is put, and then finds no flag; the flag would go with the old expiry,
// before the reregistration after that. The subscription is read again
// once the flag is in, and a flag older than it is put again for as long
// as the refreshed subscription. At worst the reregistration took the
// flag in between, and the next one tells the HSS once more.
func (g *IPSMGW) setNotReachable(ctx context.Context, sub RegSubscription, log *slog.Logger) {
	until := notReachableUntil(sub)
	if err := g.store.PutNotReachable(ctx, sub.PublicIdentity, until); err != nil {
		log.Warn("the user was not marked unreachable for short messages", "error", err.Error())
		return
	}
	if fresh, ok, err := g.store.RegSubscriptionOf(ctx, sub.PublicIdentity); err == nil && ok && notReachableUntil(fresh).After(until) {
		if err := g.store.PutNotReachable(ctx, sub.PublicIdentity, notReachableUntil(fresh)); err != nil {
			log.Warn("the unreachable flag keeps the expiry of the subscription before its refresh: the store failed", "error", err.Error())
		}
	}
	log.Info("the user is marked unreachable for short messages over IP")
}

// notReachableUntil is when the Store may forget the IP-SM-GW's own UNRI
// for the user of sub: when it forgets sub. Until then, each
// reregistration of the user refreshes sub and finds the flag, and tells
// the HSS (IPSMGW.register). After it, the user has to register anew,
// which starts a new subscription, and the PUR that its first NOTIFY
// sets off is the news for the HSS itself (TS 23.040 3.2.6 item 2c).
// The HSS keeps its UNRI with no limit either, so a flag that went
// sooner would leave a user who only registered again absent for every
// short message.
func notReachableUntil(sub RegSubscription) time.Time { return sub.Expires }

// answer is a TFA that carries a result and nothing else.
func answer(result diameter.Result) sgd.MTForwardShortMessageAnswer {
	return sgd.MTForwardShortMessageAnswer{Result: result}
}

// tfaResult is what one outcome of a delivery says in the TFA.
type tfaResult struct {
	result diameter.Result
	// failure is the SM-Enumerated-Delivery-Failure-Cause that TS 29.338
	// Table 6.2.2.1/2 makes mandatory beside
	// DIAMETER_ERROR_SM_DELIVERY_FAILURE. It is read for that result
	// alone.
	failure sgd.SMEnumeratedDeliveryFailureCause
}

// tfaResults is the result that each outcome of a delivery gives the
// SMS-GMSC. The outcomes themselves are the user errors of MAP that TS
// 29.311 Table 6.1.4.4.1.1 maps a SIP status code to, or the cause of
// the UE's RP-ERROR (servicecentre.go); this table carries each of them
// on to the result of TS 29.338 7.3 that stands for the same thing,
// which 6.2.2.1 lists for the answer.
//
// System Failure has no result of its own in TS 29.338: 7.3.1 leaves the
// permanent failures of the base protocol in force beside the ones it
// defines, so it becomes DIAMETER_UNABLE_TO_COMPLY (RFC 6733 7.1.5), the
// answer of a node that cannot say more.
var tfaResults = map[Outcome]tfaResult{
	Delivered:              {result: diameter.Base(diameter.DiameterSuccess)},
	AbsentSubscriber:       {result: diameter.Experimental(sgd.DiameterErrorAbsentUser)},
	UnidentifiedSubscriber: {result: diameter.Experimental(sgd.DiameterErrorUserUnknown)},
	SubscriberBusy:         {result: diameter.Experimental(sgd.DiameterErrorUserBusyForMTSMS)},
	IllegalSubscriber:      {result: diameter.Experimental(sgd.DiameterErrorIllegalUser)},
	MemoryCapacityExceeded: {result: diameter.Experimental(sgd.DiameterErrorSMDeliveryFailure), failure: sgd.MemoryCapacityExceeded},
	ProtocolError:          {result: diameter.Experimental(sgd.DiameterErrorSMDeliveryFailure), failure: sgd.EquipmentProtocolError},
}

// answerOf is the TFA of one outcome.
//
// SIMPLIFIED: TS 29.338 Table 6.2.2.1/2. The answer carries no
// SMS-DELIVER-REPORT in SM-RP-UI. The UE sends one in the RP-ACK or
// RP-ERROR of its delivery report, but the IP-SM-GW keeps only the
// outcome of a delivery, not the report itself (store.go), since the
// delivery report may reach another instance than the one that answers
// the TFR. The element is optional in the answer, and the result and the
// SM-Delivery-Failure-Cause carry the same news.
func answerOf(outcome Outcome) sgd.MTForwardShortMessageAnswer {
	t, ok := tfaResults[outcome]
	if !ok {
		return answer(diameter.Base(diameter.DiameterUnableToComply))
	}
	a := sgd.MTForwardShortMessageAnswer{Result: t.result}
	if t.result == diameter.Experimental(sgd.DiameterErrorSMDeliveryFailure) {
		a.SMDeliveryFailureCause = &sgd.SMDeliveryFailureCause{SMEnumeratedDeliveryFailureCause: t.failure}
	}
	return a
}
