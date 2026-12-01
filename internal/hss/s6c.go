package hss

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"

	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/sgd"
	"github.com/yuu-biz/ims-practice/internal/sh"
)

// This file is the HSS side of S6c, the interface to the SMS central
// functions (TS 29.338 5). The SMS-GMSC asks which node serves a user
// before it forwards a short message (SRR, 5.2.1). The IP-SM-GW tells
// the HSS that a short message stays at the service centre when the
// delivery failed, or that one got through (RDR, 5.2.3); the HSS alerts
// the SMS-IWMSC once the user can take short messages again (ALR,
// 5.2.2). The SMS-GMSC reports how a delivery ended as well, and the
// HSS answers that report without acting on it (TS 23.204 6.5 step 8).
// The IP-SM-GW tells the HSS that a user can take them again with
// Ready-For-SM, a command of this project's own.

// handleS6c answers the S6c requests that reach the HSS.
func (h *HSS) handleS6c(ctx context.Context, request *diam.Message) *diam.Message {
	identity := h.node.Identity()
	switch request.Header.CommandCode {
	case sgd.CommandSendRoutingInfoForSM:
		srr, err := sgd.ParseSendRoutingInfoForSMRequest(request)
		if err != nil {
			h.log.Warn("cannot read request", "error", err.Error())
			return sgd.SendRoutingInfoForSMAnswer{Result: diameter.Base(diameter.DiameterUnableToComply)}.Message(request, identity)
		}
		return h.sendRoutingInfoForSM(ctx, request, srr)
	case sgd.CommandReportSMDeliveryStatus:
		rdr, err := sgd.ParseReportSMDeliveryStatusRequest(request)
		if err != nil {
			h.log.Warn("cannot read request", "error", err.Error())
			return sgd.ReportSMDeliveryStatusAnswer{Result: diameter.Base(diameter.DiameterUnableToComply)}.Message(request, identity)
		}
		return h.reportSMDeliveryStatus(ctx, request, rdr).Message(request, identity)
	case sgd.CommandReadyForSM:
		r, err := sgd.ParseReadyForSMRequest(request)
		if err != nil {
			h.log.Warn("cannot read request", "error", err.Error())
			return sgd.ReadyForSMAnswer{Result: diameter.Base(diameter.DiameterUnableToComply)}.Message(request, identity)
		}
		return h.readyForSM(ctx, r).Message(request, identity)
	}
	return diameter.CommandUnsupportedAnswer(identity, request)
}

// readyForSM is the HSS side of Ready-For-SM, the command of this
// project's own that stands in for MAP-READY-FOR-SM (package sgd): the
// IP-SM-GW tells the HSS that the user can take short messages again,
// because the UE is reachable again or has memory again (TS 23.040
// 3.2.6 items 2c and 2f). The HSS finds the user by the MSISDN, as for
// an RDR, and answers a number that no user has with
// DIAMETER_ERROR_USER_UNKNOWN (TS 29.338 5.2.3.4), which MAP answers
// with the user error Unknown Subscriber (TS 29.002 12.4.3).
//
// It is a notice alone: it writes neither the IP-SM-GW's number nor its
// Diameter identity, and it acts only for the IP-SM-GW that the user is
// registered to, which IP-SM-GW-Number names. The service centres that
// still hold a short message for the user are alerted, unless the
// memory of the UE holds them back.
func (h *HSS) readyForSM(ctx context.Context, r sgd.ReadyForSMRequest) sgd.ReadyForSMAnswer {
	u, ok, err := h.shSubscriber(ctx, sh.UserIdentity{MSISDN: r.UserIdentifier.MSISDN})
	if err != nil {
		return sgd.ReadyForSMAnswer{Result: h.storeFailed(err)}
	}
	if !ok {
		h.log.Info("ready for short messages: no such user", "msisdn", r.UserIdentifier.MSISDN)
		return sgd.ReadyForSMAnswer{Result: diameter.Experimental(sgd.DiameterErrorUserUnknown)}
	}
	number, reason := r.IPSMGWNumber, r.AlertReason
	log := h.log.With("private_identity", u.PrivateIdentity, "reason", reason.String(), "ip_sm_gw_number", number)
	// The number is compared under the lock of the subscriber, together
	// with the flags, so that a registration or a removal that arrives in
	// between decides whether the notice counts.
	registered := false
	stored, alert, fail := h.updateMessageWaiting(ctx, u, func(s *Subscriber) bool {
		registered = s.IPSMGWNumber != "" && s.IPSMGWNumber == number
		if !registered {
			return false
		}
		return s.readyForShortMessages(reason)
	})
	switch {
	case fail != (diameter.Result{}):
		return sgd.ReadyForSMAnswer{Result: fail}
	case !registered:
		// TS 23.204 6.5b step 2d has the IP-SM-GW itself discard the
		// notice while the UE is not registered in IMS. The HSS checks as
		// well, because the registration may have gone in between, and an
		// IP-SM-GW that is not the registered one says nothing about this
		// user. Nothing was changed, so the answer is the success that TS
		// 23.040 3.2.6 item 2i gives a notice that alerts nobody.
		log.Info("ready for short messages, from an IP-SM-GW that the user is not registered to",
			"registered_ip_sm_gw_number", stored.IPSMGWNumber)
		return sgd.ReadyForSMAnswer{Result: diameter.Base(diameter.DiameterSuccess)}
	}
	log.Info("ready for short messages", "service_centres", stored.MessageWaitingData,
		"unri", stored.UNRI, "mcef", stored.MCEF, "alert", alert)
	if alert {
		h.alertServiceCentres(stored)
	}
	return sgd.ReadyForSMAnswer{Result: diameter.Base(diameter.DiameterSuccess)}
}

// reportSMDeliveryStatus is the HSS side of the delivery status report
// of request, whose AVPs r holds, TS 29.338 5.2.3.4: a node tells the
// HSS how a delivery ended, and the HSS keeps or drops the service
// centre address accordingly (TS 23.040 3.2.6).
//
// For a delivery through an IP-SM-GW, the HSS takes the report of the
// IP-SM-GW instead of the one of the SMS-GMSC (TS 23.204 5.3.2). The
// IP-SM-GW reports each delivery that got through (6.5 step 7) and each
// one that failed (6.5a step 17), with the outcome that it saw in the
// IMS. The SMS-GMSC sends its own report of such a delivery as well,
// with IP-SM-GW-SM-Delivery-Outcome (6.5 step 8, 6.5a step 19, TS 29.338
// 5.2.3.2), and the HSS ignores what it says: it answers that report as
// 5.2.3.4 has it, with DIAMETER_ERROR_USER_UNKNOWN for a user it does not
// know and success for one it does, and changes nothing. A report of the
// SMS-GMSC about a delivery through an MME or an SMSF alone is one that
// no IP-SM-GW makes in its place, and the HSS acts on it; the HSS of this
// project names no such node, so none comes today.
//
// SIMPLIFIED: TS 23.040 3.2.6 items 1a and 1b. An absent user sets
// UNRI whichever node reported it, rather than MNRF for a report from
// an MSC and MNRG for one from an SGSN. The HSS of this project names
// no such serving node, so only a delivery through the IP-SM-GW can
// fail.
//
// The answer never carries the MSISDN-Alert of Table 5.2.3.1-2: the HSS
// of this project finds the user by the very MSISDN of the request, so
// the two are never different.
func (h *HSS) reportSMDeliveryStatus(ctx context.Context, request *diam.Message, r sgd.ReportSMDeliveryStatusRequest) sgd.ReportSMDeliveryStatusAnswer {
	log := h.log.With("msisdn", r.UserIdentifier.MSISDN, "sc_address", r.SCAddress, "origin_host", r.OriginHost)
	u, ok, err := h.shSubscriber(ctx, sh.UserIdentity{MSISDN: r.UserIdentifier.MSISDN})
	if err != nil {
		return sgd.ReportSMDeliveryStatusAnswer{Result: h.storeFailed(err)}
	}
	if !ok {
		log.Info("delivery status report: no such user")
		return sgd.ReportSMDeliveryStatusAnswer{Result: diameter.Experimental(sgd.DiameterErrorUserUnknown)}
	}
	// Who sent the report is the peer it came from, as for a routing info
	// query (routeToServingNode). That is the node itself only where it
	// is connected to the HSS directly: a Diameter agent in between would
	// be the peer, and hide the sender. The IP-SM-GW and its HSS are in
	// one network, with no agent between them.
	if r.SMDeliveryOutcome.IPSMGWSMDeliveryOutcome != nil &&
		!h.fromIPSMGWOfRealm(cmp.Or(h.node.ReceivedFrom(request), r.OriginHost), r.OriginRealm, u) {
		log.Info("delivery status report of an SMS-GMSC: the HSS ignores what it says, since the IP-SM-GW reports itself")
		return sgd.ReportSMDeliveryStatusAnswer{Result: diameter.Base(diameter.DiameterSuccess)}
	}
	switch report, cause := reportedOutcome(r.SMDeliveryOutcome); report {
	case messageDelivered:
		log.Info("delivery status report of the IP-SM-GW: the short message got through")
		// The short message got through after all, which TS 29.338 5.2.3.1
		// also reports here.
		stored, alert, fail := h.updateMessageWaiting(ctx, u, func(s *Subscriber) bool {
			return s.shortMessageDelivered(r.SCAddress)
		})
		if fail != (diameter.Result{}) {
			return sgd.ReportSMDeliveryStatusAnswer{Result: fail}
		}
		if alert {
			h.alertServiceCentres(stored)
		}
	case messageWaits:
		log.Info("delivery status report of the IP-SM-GW: the short message waits at the service centre", "cause", cause.String())
		if r.RDRFlags&sgd.RDRSingleAttemptDelivery != 0 {
			// TS 29.338 5.2.3.4: one attempt is all this short message
			// gets, so an alert would come too late to be of use.
			log.Info("single attempt delivery; the SC address does not go into the message waiting data")
			break
		}
		kept := false
		_, _, fail := h.updateMessageWaiting(ctx, u, func(s *Subscriber) bool {
			kept = s.addMessageWaiting(r.SCAddress, cause)
			return false
		})
		switch {
		case fail != (diameter.Result{}):
			return sgd.ReportSMDeliveryStatusAnswer{Result: fail}
		case !kept:
			log.Info("the message waiting data is full; the SC is left with its own retries")
			return sgd.ReportSMDeliveryStatusAnswer{Result: diameter.Experimental(sgd.DiameterErrorMWDListFull)}
		}
	default:
		log.Info("delivery status report with no cause this HSS acts on")
	}
	return sgd.ReportSMDeliveryStatusAnswer{Result: diameter.Base(diameter.DiameterSuccess)}
}

// smDeliveryReport is what an RDR asks the HSS to do with the service
// centre address.
type smDeliveryReport int

const (
	// noSuchCause is a report whose causes the HSS knows none of. It
	// leaves the message waiting data as it is.
	noSuchCause smDeliveryReport = iota
	// messageWaits is a delivery that failed, so the short message stays
	// at the service centre.
	messageWaits
	// messageDelivered is a delivery that succeeded.
	messageDelivered
)

// reportedOutcome reads the outcomes of an RDR, and for a delivery that
// failed the cause the HSS records. A memory that was full decides over
// an absent user, whichever node reported which: the UE is reachable
// then, so only free memory helps (TS 23.040 3.2.6 items 1e and 2f).
func reportedOutcome(o sgd.SMDeliveryOutcome) (smDeliveryReport, DeliveryFailure) {
	report, cause := noSuchCause, AbsentUser
	for _, n := range []*sgd.NodeSMDeliveryOutcome{o.MMESMDeliveryOutcome, o.IPSMGWSMDeliveryOutcome, o.SMSF3GPPSMDeliveryOutcome} {
		if n == nil {
			continue
		}
		switch n.SMDeliveryCause {
		case sgd.SMDeliveryCauseUEMemoryCapacityExceeded:
			return messageWaits, MemoryCapacityExceeded
		case sgd.SMDeliveryCauseAbsentUser:
			report, cause = messageWaits, AbsentUser
		case sgd.SMDeliveryCauseSuccessfulTransfer:
			if report == noSuchCause {
				report = messageDelivered
			}
		}
	}
	return report, cause
}

// sendRoutingInfoForSM is the HSS side of the routing info query, TS
// 29.338 5.2.1.3 and 5.3.1.1.3, and gives the answer to request, whose
// AVPs r holds. For a user that has an IP-SM-GW registered for MT SMS
// the HSS acts as a Diameter proxy and forwards the query to that
// IP-SM-GW, which answers in place of the HSS (forwardToIPSMGW); a query
// that came from an IP-SM-GW it answers itself (TS 23.204 6.4 NOTE 1).
// For any other user it answers itself as 5.2.1.3 has it.
//
// SIMPLIFIED: TS 29.338 5.2.1.3. The checks for an MT SMS teleservice
// subscription and for barring of MT short messages are left out, so
// the HSS answers neither DIAMETER_ERROR_SERVICE_NOT_SUBSCRIBED nor
// DIAMETER_ERROR_SERVICE_BARRED: every subscriber of this HSS may
// receive short messages, and it keeps no operator determined barring.
//
// SIMPLIFIED: TS 29.338 5.2.1.3 and Table 5.2.1.1-2. A query that finds
// no serving node sets UNRI, the one flag of this HSS for a user it
// cannot reach, in place of MNRF and MNRG, the flags of the CS and PS
// domains, which this HSS names no node of. A later query of an
// IP-SM-GW then gets DIAMETER_ERROR_ABSENT_USER without the IMSI, which
// an HSS that keeps those flags apart from UNRI would send.
func (h *HSS) sendRoutingInfoForSM(ctx context.Context, request *diam.Message, r sgd.SendRoutingInfoForSMRequest) *diam.Message {
	identity := h.node.Identity()
	log := h.log.With("msisdn", r.MSISDN, "sc_address", r.SCAddress, "origin_host", r.OriginHost)
	u, ok, err := h.shSubscriber(ctx, sh.UserIdentity{MSISDN: r.MSISDN})
	if err != nil {
		return sgd.SendRoutingInfoForSMAnswer{Result: h.storeFailed(err)}.Message(request, identity)
	}
	if !ok {
		log.Info("routing info for a short message: no such user")
		return sgd.SendRoutingInfoForSMAnswer{Result: diameter.Experimental(sgd.DiameterErrorUserUnknown)}.Message(request, identity)
	}
	if servingNode(u) != nil {
		return h.routeToServingNode(ctx, request, r, u, log)
	}
	// No node is registered for MT SMS. The SC address goes into the
	// message waiting data, so that the HSS alerts the SC once a node
	// registers again. The read above is not under the lock of the
	// subscriber, so a PUR may have registered an IP-SM-GW in between: it
	// would have found an empty message waiting data and sent no alert,
	// and the address written here would wait for an alert that never
	// comes. The decision is therefore taken again under the lock.
	unri := false
	stored, _, fail := h.updateMessageWaiting(ctx, u, func(s *Subscriber) bool {
		unri = s.UNRI
		switch {
		case servingNode(*s) != nil:
			return false
		case r.SRRFlags&sgd.SRRSingleAttemptDelivery != 0:
			// TS 29.338 5.2.1.3: one attempt is all this short message
			// gets, so an alert would come too late to be of use.
			log.Info("single attempt delivery; the SC address does not go into the message waiting data")
			return false
		case !sgd.ValidE164(r.SCAddress):
			return false
		}
		if !s.addMessageWaiting(r.SCAddress, AbsentUser) {
			log.Info("the message waiting data is full; the SC is left with its own retries")
		}
		return false
	})
	if fail != (diameter.Result{}) {
		return sgd.SendRoutingInfoForSMAnswer{Result: fail}.Message(request, identity)
	}
	if servingNode(stored) != nil {
		log.Info("routing info for a short message: a node registered while the query was answered")
		return h.routeToServingNode(ctx, request, r, stored, log)
	}
	log.Info("routing info for a short message: no node is registered for MT SMS")
	answer := sgd.SendRoutingInfoForSMAnswer{Result: diameter.Experimental(sgd.DiameterErrorAbsentUser)}
	// TS 29.338 Table 5.2.1.1-2: an IP-SM-GW gets the IMSI while UNRI is
	// not set, which tells it that the user is absent in the CS and PS
	// domains but not marked unreachable in the IMS (TS 29.002 17.7.7). An
	// HSS of those domains sets MNRF or MNRG for the absent user of the
	// query (5.2.1.3), and this one sets UNRI in their place, so it is
	// UNRI as the query found it that counts. An IP-SM-GW may ask after
	// its registration for the user has gone, so any IP-SM-GW of the realm
	// of the query counts as one.
	if !unri && h.fromIPSMGWOfRealm(cmp.Or(h.node.ReceivedFrom(request), r.OriginHost), r.OriginRealm, stored) {
		answer.UserName = imsi(stored.PrivateIdentity)
	}
	return answer.Message(request, identity)
}

// routeToServingNode answers the query of request for u, a user that
// has an IP-SM-GW registered for MT SMS. The query of an SMS-GMSC goes
// on to the IP-SM-GW (TS 29.338 5.3.1.1.3, TS 23.204 6.4 step 3a). The
// query of an IP-SM-GW, which it sends for a user it does not know
// before it answers a forwarded one (TS 24.341 5.3.3.3), is not forwarded
// (TS 23.204 6.4 NOTE 1): the HSS answers it with the IMSI and the
// serving node it has (5.3.2).
func (h *HSS) routeToServingNode(ctx context.Context, request *diam.Message, r sgd.SendRoutingInfoForSMRequest, u Subscriber, log *slog.Logger) *diam.Message {
	node := servingNode(u)
	// Who sent the query is the peer it came from, by the Origin-Host of
	// its CER (RFC 6733 6.7.1), not the Origin-Host the query writes: an
	// SMS-GMSC that wrote the name of the IP-SM-GW there would get the
	// IMSI, which the MT Correlation ID keeps from it (TS 23.040 3.2.7a).
	// A query handed to the HSS on no connection of its node has no such
	// peer, and its Origin-Host stands in for it.
	if !h.fromIPSMGW(cmp.Or(h.node.ReceivedFrom(request), r.OriginHost), u) {
		return h.forwardToIPSMGW(ctx, request, r.OriginHost, u, log)
	}
	log.Info("routing info for a short message, for the IP-SM-GW itself", "serving_node", node.IPSMGWName)
	return sgd.SendRoutingInfoForSMAnswer{
		Result:      diameter.Base(diameter.DiameterSuccess),
		UserName:    imsi(u.PrivateIdentity),
		ServingNode: node,
		MWDStatus:   messageWaitingStatus(u, r.SCAddress),
	}.Message(request, h.node.Identity())
}

// fromIPSMGW reports whether sender, the node that a query for u came
// from, is an IP-SM-GW: the one registered for the user, or another
// instance of it (ipsmgwInstances). A Diameter identity is an FQDN,
// which compares without case.
func (h *HSS) fromIPSMGW(sender string, u Subscriber) bool {
	if strings.EqualFold(sender, u.IPSMGW.OriginHost) {
		return true
	}
	return slices.ContainsFunc(h.ipsmgwInstances(u.IPSMGW.OriginRealm), func(host string) bool {
		return strings.EqualFold(host, sender)
	})
}

// fromIPSMGWOfRealm reports whether sender, the node that a delivery
// status report or a routing info query for u came from, is an
// IP-SM-GW: one that fromIPSMGW knows for the user, or another IP-SM-GW
// of realm, the realm of the request. The request of an IP-SM-GW may
// come after the user's registration with it has gone. A UE that
// registered without the SMS over IP capability has the IP-SM-GW take
// its registration out of the HSS, and the IP-SM-GW still answers and
// reports a short message that reaches it. A UE that deregisters after
// the HSS forwarded a query to the IP-SM-GW leaves it without the IMSI,
// so the IP-SM-GW asks the HSS for it.
func (h *HSS) fromIPSMGWOfRealm(sender, realm string, u Subscriber) bool {
	if h.fromIPSMGW(sender, u) {
		return true
	}
	return slices.ContainsFunc(h.ipsmgwInstances(realm), func(host string) bool {
		return strings.EqualFold(host, sender)
	})
}

// ipsmgwInstances are the IP-SM-GWs of realm that are connected to this
// HSS instance: the peers of the realm whose CER announced both S6c and
// Sh. Of the nodes that connect to an HSS, the IP-SM-GW is the one that
// speaks both (TS 23.204 5.2.3); an SMS-GMSC speaks S6c alone and an
// application server Sh alone.
func (h *HSS) ipsmgwInstances(realm string) []string {
	peers := h.peers.Load()
	if peers == nil {
		return nil
	}
	overSh := (*peers).Hosts(realm, diameter.ApplicationIDSh)
	return slices.DeleteFunc((*peers).Hosts(realm, sgd.ApplicationIDS6c), func(host string) bool {
		return !slices.Contains(overSh, host)
	})
}

// forwardToIPSMGW forwards the routing info query of request to the
// IP-SM-GW registered for u, as a Diameter proxy: it names the IP-SM-GW
// as the destination of the query, and passes its answer back to the
// SMS-GMSC (TS 29.338 5.3.1.1.3, TS 23.204 5.3.2). The query keeps its
// Origin-Host and End-to-End Identifier, and carries a Route-Record of
// the peer it came from; the answer gets the Hop-by-Hop Identifier of
// the query back (RFC 6733 6.1.9, 6.2.2). A query that has passed this
// HSS before is a loop, answered DIAMETER_LOOP_DETECTED (6.1.3).
//
// The HSS reaches the IP-SM-GW over the connection that the IP-SM-GW
// opened to it, and only an instance of the HSS that the IP-SM-GW is
// connected to can forward to it. The instances of the IP-SM-GW share
// the state of their users, so any of them answers the query, and the
// TFR that follows comes to the instance that answered. When the
// registered instance is not connected to this HSS instance, or answers
// DIAMETER_TOO_BUSY, after which RFC 6733 7.1.3 has the sender try an
// alternate peer, the HSS forwards the query to the other IP-SM-GWs of
// the same realm that are connected to it, one after another. The HSS
// chooses the destination of a query that it forwards, so it may name
// another instance: answering DIAMETER_UNABLE_TO_DELIVER instead would
// leave the user without short messages while one instance is away.
// Only when none of them takes the query does the HSS answer
// DIAMETER_UNABLE_TO_DELIVER (RFC 6733 6.1).
func (h *HSS) forwardToIPSMGW(ctx context.Context, request *diam.Message, originHost string, u Subscriber, log *slog.Logger) *diam.Message {
	identity := h.node.Identity()
	if diameter.RouteRecorded(request, identity.OriginHost) {
		log.Warn("routing info query not forwarded: it has passed this HSS before")
		return diameter.ProtocolErrorAnswer(identity, request, diameter.DiameterLoopDetected)
	}
	peers := h.peers.Load()
	if peers == nil {
		log.Warn("routing info query not forwarded: the Diameter connections of this instance are not set yet")
		return diameter.ProtocolErrorAnswer(identity, request, diameter.DiameterUnableToDeliver)
	}
	// The peer that the query came from, by the Origin-Host of its CER
	// (RFC 6733 6.7.1). A query handed to the HSS on no connection of its
	// node has no such peer, and its originator stands in for it.
	from := cmp.Or(h.node.ReceivedFrom(request), originHost)
	realm := u.IPSMGW.OriginRealm
	instances := []string{u.IPSMGW.OriginHost}
	for _, host := range h.ipsmgwInstances(realm) {
		if !strings.EqualFold(host, u.IPSMGW.OriginHost) {
			instances = append(instances, host)
		}
	}
	var last *diam.Message
	for _, host := range instances {
		// Each instance gets the query as it came, with the T flag only
		// when the SMS-GMSC set it (RFC 6733 3). The HSS sets none of its
		// own: it goes on to the next instance only after one that never
		// took the query or answered DIAMETER_TOO_BUSY, an error answer,
		// after which the T flag must not be set.
		forwarded := diameter.Forwarded(request, from)
		diameter.SetDestination(forwarded, host, realm)
		answer, err := (*peers).Forward(ctx, host, forwarded)
		switch {
		case errors.Is(err, diameter.ErrPeerUnavailable):
			log.Info("routing info query not forwarded to this IP-SM-GW: it is not connected", "ip_sm_gw", host)
			continue
		case err != nil:
			log.Warn("the IP-SM-GW did not answer the forwarded routing info query", "ip_sm_gw", host, "error", err.Error())
			return diameter.ProtocolErrorAnswer(identity, request, diameter.DiameterUnableToDeliver)
		}
		last = diameter.ForwardedAnswer(answer, request)
		sra, err := sgd.ParseSendRoutingInfoForSMAnswer(answer)
		if err == nil && sra.Result == diameter.Base(diameter.DiameterTooBusy) {
			log.Info("the IP-SM-GW is too busy for the forwarded routing info query", "ip_sm_gw", host)
			continue
		}
		log.Info("routing info query forwarded to the IP-SM-GW", "ip_sm_gw", host, "result", sra.Result.String())
		return last
	}
	if last != nil {
		return last
	}
	log.Warn("routing info query not forwarded: no IP-SM-GW of the realm is connected to this HSS instance", "ip_sm_gw", u.IPSMGW.OriginHost)
	return diameter.ProtocolErrorAnswer(identity, request, diameter.DiameterUnableToDeliver)
}

// messageWaitingStatus is the MWD-Status of a successful SRA to the
// service centre at scAddress (TS 29.338 5.3.3.8): whether its address
// is in the message waiting data of u, and whether MCEF is set. From it
// the SC learns that a delivery which succeeds is to be reported, so
// that the HSS clears MCEF and alerts the service centres that wait (TS
// 23.040 3.2.6 items 2g and 2h).
//
// MCEF is the only flag it carries. This HSS keeps UNRI rather than MNRF
// or MNRG, and while UNRI is set it names no serving node, so no
// successful SRA meets that flag; Table 5.3.3.8/1 has no bit for it
// either. The status is nil when neither the address nor MCEF is there:
// an SRA without MWD-Status tells the SC the same, so the answer for a
// user that nothing waits for carries none.
//
// The HSS answers a query that names a serving node itself only for an
// IP-SM-GW (routeToServingNode). The query of an SMS-GMSC goes on to the
// IP-SM-GW, whose answer carries no MWD-Status, since it does not ask
// the HSS (TS 24.341 5.3.3.3); the IP-SM-GW reports each delivery that
// got through itself instead (TS 23.204 6.5 step 7).
//
// SIMPLIFIED: TS 29.338 Table 5.2.1.1-2 and TS 23.040 10.1 operation 7.
// The HSS sends MWD-Status only in a successful SRA, and not with
// DIAMETER_ERROR_ABSENT_USER, after which operation 7 informs the
// SMS-GMSC as well. The SC of this project reads it only after a
// delivery that succeeded, which a successful SRA came before.
func messageWaitingStatus(u Subscriber, scAddress string) *sgd.MWDStatus {
	included := slices.Contains(u.MessageWaitingData, scAddress)
	if !included && !u.MCEF {
		return nil
	}
	var status sgd.MWDStatus
	if !included {
		status |= sgd.MWDSCAddressNotIncluded
	}
	if u.MCEF {
		status |= sgd.MWDMCEFSet
	}
	return &status
}

// servingNode is the node that serves u for mobile terminated short
// messages, or nil when none is registered (TS 29.338 5.2.1.3). Only an
// IP-SM-GW whose Diameter identity the HSS keeps can be named to an
// SMS-GMSC, which sends the TFR to that identity.
//
// 5.2.1.3 leaves out a node that is marked with the mobile not
// reachable flag. For a delivery over IP that flag is UNRI, which TS
// 23.040 3.2.6 sets while the message waiting data holds an address put
// there because the UE was absent: sending the SMS-GMSC to the IP-SM-GW
// again would only repeat the failure, and the alert of 3.2.6 item 2c is
// what the SC waits for instead.
func servingNode(u Subscriber) *sgd.ServingNode {
	if u.IPSMGWNumber == "" || u.IPSMGW.OriginHost == "" || u.UNRI {
		return nil
	}
	return &sgd.ServingNode{
		IPSMGWNumber: u.IPSMGWNumber,
		IPSMGWName:   u.IPSMGW.OriginHost,
		IPSMGWRealm:  u.IPSMGW.OriginRealm,
	}
}

// imsi is the IMSI of a user, which the private identity of TS 23.003
// 13.3 carries before its at sign.
//
// SIMPLIFIED: TS 29.338 Table 5.2.1.1-2. An SRA that the table has
// carry the IMSI, a successful one or one with an absent user to an
// IP-SM-GW, leaves User-Name out for a subscription whose private
// identity is not derived from an IMSI, such as one a softphone
// registers by its number. This HSS keeps no IMSI of its own. An
// Sh-Pull of the IMSI (TS 29.328 7.6.24) answers out of the same
// private identity, and without User-Data when there is none to read.
func imsi(privateIdentity string) string {
	for i, c := range privateIdentity {
		switch {
		case c == '@':
			if i == 0 || i > 15 {
				return ""
			}
			return privateIdentity[:i]
		case c < '0' || c > '9':
			return ""
		}
	}
	return ""
}

// updateMessageWaiting changes the message waiting data of u under the
// lock of the subscriber. change works on the subscriber as the store
// holds it, which is read again under the lock so that a PUR or a SAR
// that writes at the same time neither loses the change nor hides what
// it has written; it reports whether the service centres that are left
// are to be alerted.
//
// It returns the subscriber as the store now holds it, what change
// reported, and the result of a store or lock that failed, which is the
// zero Result when neither did. The subscriber is the zero value when
// the provisioning API removed the subscription in between.
func (h *HSS) updateMessageWaiting(ctx context.Context, u Subscriber, change func(*Subscriber) bool) (Subscriber, bool, diameter.Result) {
	unlock, err := h.lockSubscriber(u.PrivateIdentity)
	if err != nil {
		return Subscriber{}, false, h.lockFailed(err)
	}
	defer unlock()
	stored, ok, err := h.store.Subscriber(ctx, u.PrivateIdentity)
	if err != nil {
		return Subscriber{}, false, h.storeFailed(err)
	}
	if !ok {
		// The subscription went away since the request read it.
		return Subscriber{}, false, diameter.Experimental(sgd.DiameterErrorUserUnknown)
	}
	before := stored
	alert := change(&stored)
	if sameMessageWaiting(before, stored) {
		return stored, alert, diameter.Result{}
	}
	if err := h.store.Put(ctx, stored); err != nil {
		return Subscriber{}, false, h.storeFailed(err)
	}
	h.log.Info("message waiting data", "private_identity", stored.PrivateIdentity,
		"service_centres", stored.MessageWaitingData, "unri", stored.UNRI, "mcef", stored.MCEF)
	return stored, alert, diameter.Result{}
}

// sameMessageWaiting reports whether two copies of a subscriber hold the
// same message waiting indication, so that a change that writes nothing
// stores nothing.
func sameMessageWaiting(a, b Subscriber) bool {
	return a.UNRI == b.UNRI && a.MCEF == b.MCEF && slices.Equal(a.MessageWaitingData, b.MessageWaitingData)
}

// alertTimeout bounds one alert, which the HSS sends outside the
// request that set it off, to every instance of an address in turn. It
// outlasts the time the Diameter client waits for one answer several
// times over, so that the peers, not this timeout, decide when an alert
// has failed; an instance behind as many silent ones as fill it is not
// tried.
const alertTimeout = 30 * time.Second

// alertServiceCentres tells every service centre in the message waiting
// data of u that the user can take short messages again, so that each
// can try the short messages it holds (TS 29.338 5.2.2, TS 23.040
// 3.2.7). An address leaves the data once its service centre has
// answered; one whose service centre does not answer stays, and the next
// return of the user alerts it again, which TS 29.338 5.2.2.2 leaves to
// the operator.
//
// The alerts go out in the background, because the answer to the
// request that brought the user back must not wait for a service
// centre.
//
// An alert goes out on the registration of an IP-SM-GW
// (profileUpdate), on either notification that the user is ready for
// short messages again (readyForSM), and on a short message that
// arrived (reportSMDeliveryStatus).
func (h *HSS) alertServiceCentres(u Subscriber) {
	addresses := slices.Clone(u.MessageWaitingData)
	h.alerts.Add(1)
	go func() {
		defer h.alerts.Done()
		ctx, cancel := context.WithTimeout(context.Background(), alertTimeout)
		defer cancel()
		for _, address := range addresses {
			if h.alertServiceCentre(ctx, u, address) == alertRefused {
				continue
			}
			// The service centre took the alert and is now responsible for
			// the short messages it holds; or no alert will ever reach it,
			// which TS 29.338 5.2.2.2 has the HSS purge the address for.
			_, _, fail := h.updateMessageWaiting(ctx, u, func(s *Subscriber) bool {
				s.removeMessageWaiting(address)
				return false
			})
			if fail != (diameter.Result{}) {
				return
			}
		}
	}()
}

// alertOutcome is how one alert ended.
type alertOutcome int

const (
	// alertTaken is a service centre that answered that it took the
	// alert.
	alertTaken alertOutcome = iota
	// alertRefused is one that did not, for a reason that may pass. Its
	// address stays in the message waiting data.
	alertRefused
	// alertImpossible is one that no alert will ever reach.
	alertImpossible
)

// alertServiceCentre alerts the service centre of address and reports
// how it ended. It sends the ALR to the instances of that service centre
// in the order of the configuration, until one of them takes it. The
// instances hold the same short messages, so any one of them delivers
// them. Each has a Diameter identity of its own, which the alert names
// in Destination-Host (TS 29.338 5.3.1.2), and a Diameter agent does not
// take a request with a fixed destination to another server (RFC 6733
// 5.5.4), so it is the HSS that turns to the next instance. TS 29.338
// 5.2.2.2 leaves sending the alert again to the operator.
//
// A service centre of another network, one whose realm is none of the
// realms of the home network, is reached through the Diameter Edge
// Agent of the home network, the one point where Diameter leaves it
// (GSMA IR.88 3.1.3.2): the HSS sends the alert to the DEA, which relays
// it towards the realm and host that it names (RFC 6733 6.1.5, 6.1.6).
// The DEA opened its connection to the HSS, as the service centres of
// the home network do, and the HSS sends over that connection.
//
// SIMPLIFIED: TS 29.338 5.3.1.2. The alert to a service centre of the
// home network goes out over the connection that the service centre
// opened to this HSS instance, as the Registration-Termination-Request
// to an S-CSCF does, instead of being routed to the Destination-Host by
// a Diameter agent. An instance that the service centre is not
// connected to therefore sends no alert; the address stays in the
// message waiting data, so the next return of the user alerts it from
// whichever instance answers that request.
func (h *HSS) alertServiceCentre(ctx context.Context, u Subscriber, address string) alertOutcome {
	log := h.log.With("private_identity", u.PrivateIdentity, "sc_address", address)
	centre, ok := h.serviceCentres[address]
	if !ok {
		// TS 29.338 5.3.1.2 routes the alert by the name of the service
		// centre, which the configuration of this HSS gives. Without one
		// no alert can ever reach it, so the address is purged rather than
		// kept for an alert that will not happen (5.2.2.2).
		log.Warn("the address is purged: the configuration names no Diameter identity for this service centre")
		return alertImpossible
	}
	peers := h.peers.Load()
	if peers == nil {
		log.Warn("no alert sent: the Diameter connections of this instance are not set yet")
		return alertRefused
	}
	// The MSISDN-Alert of TS 23.040 3.2.7, by which the service centre
	// finds the short messages it holds for the user.
	msisdn := u.MSISDN()
	if msisdn == "" {
		log.Warn("no alert sent: the user has no MSISDN")
		return alertRefused
	}
	var relays []string
	if !h.localRealm(centre.Realm) {
		relays = h.relays(*peers)
		log = log.With("sc_realm", centre.Realm, "deas", relays)
		if len(relays) == 0 {
			log.Warn("no alert sent: the service centre is in another network, and no DEA is connected to this HSS instance")
			return alertRefused
		}
	}
	for _, host := range centre.Hosts {
		// An instance of the home network is its own next hop; one of
		// another network is reached through a DEA.
		via := relays
		if via == nil {
			via = []string{host}
		}
		if h.alertInstance(ctx, *peers, via, host, centre.Realm, address, msisdn, log) {
			return alertTaken
		}
	}
	return alertRefused
}

// relays are the Diameter Edge Agents connected to this HSS instance:
// the peers of the realms of the home network whose CER announced the
// Relay Application Id in place of any application (RFC 6733 2.4),
// sorted. The DEA of the home network has its name in one of the realms
// of that network.
func (h *HSS) relays(peers Peers) []string {
	var hosts []string
	for _, realm := range h.localRealms {
		for _, host := range peers.Hosts(realm, diameter.ApplicationIDRelay) {
			if !slices.ContainsFunc(hosts, func(h string) bool { return strings.EqualFold(h, host) }) {
				hosts = append(hosts, host)
			}
		}
	}
	slices.Sort(hosts)
	return hosts
}

// alertInstance sends one ALR to host, an instance of the service
// centre of address, and reports whether it took the alert. The ALR goes
// to the first peer of via, the next hops that can take it, whose
// connection is open: the instance itself, or the DEAs for an instance
// of another network. A next hop whose connection is not open has not
// taken the request, so the next one gets it; any other failure ends the
// alert to this instance, as for an instance that does not answer.
func (h *HSS) alertInstance(ctx context.Context, peers Peers, via []string, host, realm, address, msisdn string, log *slog.Logger) bool {
	log = log.With("sc_host", host)
	request := sgd.AlertServiceCentreRequest{
		Header:         diameter.NewHeader(h.node, host, realm),
		SCAddress:      address,
		UserIdentifier: sgd.UserIdentifier{MSISDN: msisdn},
	}.Message()
	var answer *diam.Message
	err := diameter.ErrPeerUnavailable
	for _, next := range via {
		answer, err = peers.Request(ctx, next, request)
		if !errors.Is(err, diameter.ErrPeerUnavailable) {
			if next != host {
				log = log.With("dea", next)
			}
			break
		}
	}
	if err != nil {
		log.Warn("the service centre did not answer the alert", "error", err.Error())
		return false
	}
	ala, err := sgd.ParseAlertServiceCentreAnswer(answer)
	switch {
	case err != nil:
		log.Warn("cannot read the answer to the alert", "error", err.Error())
		return false
	case !ala.Result.Success():
		log.Warn("the service centre refused the alert", "result", ala.Result.String())
		return false
	}
	log.Info("the service centre is alerted that the user can take short messages again")
	return true
}
