package ipsmgw

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"math/big"
	"time"

	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/sgd"
)

// This file is the IP-SM-GW as the node that answers the routing info
// query of an SMS-GMSC (TS 24.341 5.3.3.3, TS 23.204 6.4 steps 3a to
// 3c). The SMS-GMSC asks the HSS of the recipient, and the HSS, which
// has this IP-SM-GW registered for the user, forwards the Send Routing
// Info for SM here as a Diameter proxy (TS 29.338 5.3.1.1.3). The
// IP-SM-GW answers with its own address, so that the short message
// comes here whatever domain it then goes out on, and puts an MT
// Correlation ID in User-Name instead of the IMSI of the recipient (TS
// 23.204 6.4 step 3c, TS 29.338 Table 5.2.1.1-2). The TFR that follows
// names the recipient by that ID, which the IP-SM-GW turns back into
// the IMSI (sgd.go).
//
// Whether the IP-SM-GW asks the HSS before it answers is where the
// specifications part. TS 23.204 6.4 step 3b and TS 29.338 5.2.1.4 have
// it always send an SRR of its own to the HSS, for the IMSI and the
// serving nodes of the other domains. TS 24.341 5.3.3.3, the procedure
// of the IP-SM-GW itself, has it answer at once when it knows a public
// user identity of the MSISDN, and ask the HSS only when it knows none.
// This IP-SM-GW follows TS 24.341 5.3.3.3: it read the IMSI of the user
// over Sh when it registered itself for the user (regevent.go), and it
// reaches no domain besides the IMS (sgd.go), so the serving nodes of
// the other domains are of no use to it. An SRR of its own for every
// query would gain it nothing either: the HSS of this project keeps no
// MSC, SGSN or MME, and answers it for a registered user with this
// IP-SM-GW itself as the serving node (routeToServingNode in
// internal/hss).

// MTCorrelationLifetime is how long an MT Correlation ID stands for the
// IMSI it was given out for. TS 23.040 3.2.7a sets no lifetime: it asks
// that the Sender ID be unique for its lifetime and allocated at random
// rather than in sequence (mtCorrelationID). The SMS-GMSC sends the TFR
// as soon as the answer to its query is in (TS 23.040 10.1, operations 1
// and 2), and tries the other instances of the IP-SM-GW within the same
// attempt, so the lifetime covers the longest an attempt takes, the TFA
// that waits for the delivery report (DefaultOutcomeWait), with room to
// spare. A later attempt asks the HSS anew and gets an ID of its own.
const MTCorrelationLifetime = 5 * time.Minute

// mtCorrelationDraws bounds the Sender IDs that one answer draws: one
// that another ID of the same network holds already is drawn again. With
// nine random digits a second draw is rare and a third rarer still, so
// that many failed draws mean a store that does not keep what it is
// given.
const mtCorrelationDraws = 5

// sendRoutingInfoForSM answers the routing info query that the HSS
// forwarded from an SMS-GMSC (TS 24.341 5.3.3.3).
func (g *IPSMGW) sendRoutingInfoForSM(ctx context.Context, r sgd.SendRoutingInfoForSMRequest) sgd.SendRoutingInfoForSMAnswer {
	log := g.log.With("command", "SRR", "session_id", r.SessionID, "origin_host", r.OriginHost, "msisdn", r.MSISDN)
	if !g.unlocked() {
		// RFC 6733 7.1.3: the HSS should try an alternate peer, which is
		// another instance of the IP-SM-GW. Nothing has been given out yet.
		log.Info("routing info query refused while not unlocked")
		return sgd.SendRoutingInfoForSMAnswer{Result: diameter.Base(diameter.DiameterTooBusy)}
	}
	g.userArrived()
	defer g.userQuit()

	imsi, result := g.imsiOfRecipient(ctx, r, log)
	if !result.Success() {
		return sgd.SendRoutingInfoForSMAnswer{Result: result}
	}
	id, err := g.newMTCorrelationID(ctx, MTCorrelation{IMSI: imsi, MSISDN: r.MSISDN})
	if err != nil {
		log.Warn("no MT Correlation ID was given out: the store failed", "error", err.Error())
		return sgd.SendRoutingInfoForSMAnswer{Result: diameter.Base(diameter.DiameterUnableToComply)}
	}
	log.Info("routing info query answered with this IP-SM-GW", "mt_correlation_id", id)
	return sgd.SendRoutingInfoForSMAnswer{
		Result:   diameter.Base(diameter.DiameterSuccess),
		UserName: id,
		// Only one address, which is of the IP-SM-GW itself (TS 23.204 6.4
		// step 3c): its Diameter identity, to which the SMS-GMSC sends the
		// TFR, and its number (TS 29.338 5.3.3.6 combination f).
		ServingNode: &sgd.ServingNode{
			IPSMGWNumber: g.cfg.Number,
			IPSMGWName:   g.cfg.Diameter.OriginHost,
			IPSMGWRealm:  g.cfg.Diameter.OriginRealm,
		},
	}
}

// imsiOfRecipient is the IMSI of the user whom the query r is for, or
// the result that refuses the query.
//
// A user that this IP-SM-GW has registered itself for is known by the
// MSISDN of the third-party REGISTER, and its subscription holds the
// IMSI that Sh gave. For any other user the IP-SM-GW asks the HSS with
// a query of its own, which the HSS answers itself rather than forward
// it back (TS 23.204 6.4 NOTE 1), and passes on an error that the HSS
// answers (TS 24.341 5.3.3.3).
func (g *IPSMGW) imsiOfRecipient(ctx context.Context, r sgd.SendRoutingInfoForSMRequest, log *slog.Logger) (string, diameter.Result) {
	sub, ok, err := g.store.RegSubscriptionOfMSISDN(ctx, r.MSISDN)
	switch {
	case err != nil:
		log.Warn("the user of the routing info query was not read: the store failed", "error", err.Error())
		return "", diameter.Base(diameter.DiameterUnableToComply)
	case ok && sub.IMSI != "":
		return sub.IMSI, diameter.Base(diameter.DiameterSuccess)
	}
	log.Info("routing info query for a user this IP-SM-GW holds no IMSI for; it asks the HSS")
	a, err := g.hss.SendRoutingInfoForSM(ctx, sgd.SendRoutingInfoForSMRequest{
		Header:    diameter.Header{DestinationRealm: g.cfg.HomeDomain},
		MSISDN:    r.MSISDN,
		SCAddress: r.SCAddress,
		// The flags are those of the SMS-GMSC, so that the HSS keeps or
		// leaves its address as the query of the SMS-GMSC asked.
		SRRFlags: r.SRRFlags,
	})
	switch {
	case err != nil:
		log.Warn("the HSS did not answer the routing info query of the IP-SM-GW", "error", err.Error())
		return "", diameter.Base(diameter.DiameterUnableToComply)
	case !a.Result.Success():
		log.Info("the HSS refused the routing info query of the IP-SM-GW", "result", a.Result.String())
		return "", a.Result
	case a.UserName == "":
		// An MT Correlation ID has the structure of the IMSI and starts
		// with its MCC and MNC (TS 23.040 3.2.7a), so a user without an IMSI
		// gets none, and the TFR would have no recipient to name.
		log.Info("the HSS gave no IMSI for the user of the routing info query")
		return "", diameter.Base(diameter.DiameterUnableToComply)
	}
	return a.UserName, diameter.Base(diameter.DiameterSuccess)
}

// newMTCorrelationID gives out an MT Correlation ID for user and keeps
// it in the Store for MTCorrelationLifetime.
func (g *IPSMGW) newMTCorrelationID(ctx context.Context, user MTCorrelation) (string, error) {
	for range mtCorrelationDraws {
		id, err := mtCorrelationID(user.IMSI)
		if err != nil {
			return "", err
		}
		now := time.Now()
		switch kept, err := g.store.PutMTCorrelation(ctx, id, user, now, now.Add(MTCorrelationLifetime)); {
		case err != nil:
			return "", err
		case kept:
			return id, nil
		}
	}
	return "", fmt.Errorf("ipsmgw: every one of %d MT Correlation IDs drawn for the user was taken", mtCorrelationDraws)
}

// mtCorrelationID draws an MT Correlation ID for imsi (TS 23.040
// 3.2.7a): the MCC and the MNC of the home network of the recipient, as
// six digits, and a Sender ID of nine digits drawn at random rather than
// in sequence. The six digits are the first six of the IMSI: a network
// with an MNC of three digits has its MCC and MNC there, and one with an
// MNC of two digits its MCC, its MNC and the first digit of the MSIN,
// which is what 3.2.7a appends to such an MNC.
func mtCorrelationID(imsi string) (string, error) {
	if len(imsi) < 6 || !sgd.ValidE164(imsi) {
		return "", fmt.Errorf("ipsmgw: %q is not an IMSI", imsi)
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%09d", imsi[:6], n.Int64()), nil
}

// recipientOfUserName is the recipient of a TFR whose User-Name is
// userName: the user that an MT Correlation ID of this IP-SM-GW stands
// for, or the IMSI userName itself, which an SMS-GMSC that had the IMSI
// from the HSS sends (TS 23.204 6.4 step 4). It reports whether
// userName is such an ID, which names a user that this IP-SM-GW knew
// when it answered the routing info query. An ID that has expired names
// no one, and is taken for an IMSI that no user has.
func (g *IPSMGW) recipientOfUserName(ctx context.Context, userName string) (MTCorrelation, bool, error) {
	user, ok, err := g.store.MTCorrelation(ctx, userName, time.Now())
	switch {
	case err != nil:
		return MTCorrelation{}, false, err
	case ok:
		return user, true, nil
	}
	return MTCorrelation{IMSI: userName}, false, nil
}
