package smsc

import (
	"context"
	"errors"
	"strings"

	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/sgd"
)

// This file is how the SC, as the SMS-GMSC, reaches a recipient of
// another network: it finds the network of the recipient by the leading
// digits of the MSISDN, and sends the S6c requests about that recipient
// to the realm of that network, through the Diameter Edge Agent (DEA)
// of its own network, which relays them by their Destination-Realm (TS
// 29.338 5.3.1.1.2, GSMA IR.88 3.1.3.4).
//
// SIMPLIFIED: TS 29.338 5.3.1.1.2. The network of a number comes from
// the number ranges of the configuration alone. The SC consults no
// number portability database, which NOTE 2 lets a Diameter agent of the
// network of the SMS-GMSC do, so a number that has moved to another
// network is routed by its range. A number that no range covers is
// refused, rather than sent on through an interworking function to MAP,
// as the clause has it: this project has no MAP. The numbers of the two
// networks of this project do not overlap, and none of them moves.

// PLMN is a public land mobile network, by its Mobile Country Code and
// its Mobile Network Code (TS 23.003 2.2): three decimal digits, and two
// or three.
type PLMN struct {
	MCC string
	MNC string
}

// Realm is the home network realm of the PLMN, epc.mnc<MNC>.mcc<MCC>.
// 3gppnetwork.org, with the MNC and the MCC three digits long: an MNC of
// two digits gets a zero in front (TS 23.003 19.2). TS 29.338 5.3.1.1.2
// has the SMS-GMSC put it in the Destination-Realm of a request for a
// user that it knows only the MCC and the MNC of.
func (p PLMN) Realm() string {
	mnc := p.MNC
	if len(mnc) == 2 {
		mnc = "0" + mnc
	}
	return "epc.mnc" + mnc + ".mcc" + p.MCC + ".3gppnetwork.org"
}

func (p PLMN) String() string { return p.MCC + "/" + p.MNC }

// NumberRange says that the MSISDNs that begin with Prefix belong to
// the subscribers of Network.
type NumberRange struct {
	// Prefix is the leading digits of the numbers of the range, in
	// international format and without a "+", such as 1202555015.
	Prefix  string
	Network PLMN
}

// Numbering is what the SC knows of the networks of the numbers.
type Numbering struct {
	// Home is the network of the SC itself.
	Home PLMN
	// Ranges are the number ranges, those of the home network among
	// them.
	Ranges []NumberRange
}

// NetworkOf is the network of msisdn: that of the range whose prefix
// matches the most leading digits of the number. ok is false when no
// range covers it. The SC holds a handful of ranges, from its
// configuration, so it reads them all.
func (n Numbering) NetworkOf(msisdn string) (network PLMN, ok bool) {
	longest := 0
	for _, r := range n.Ranges {
		if len(r.Prefix) > longest && strings.HasPrefix(msisdn, r.Prefix) {
			network, longest, ok = r.Network, len(r.Prefix), true
		}
	}
	return network, ok
}

// OtherNetworks is how the SC reaches the recipients of other networks.
type OtherNetworks struct {
	Numbering
	// S6c sends the SRRs and RDRs for a recipient of another network: to
	// the DEA of the network of the SC, which relays each by its
	// Destination-Realm towards the DEA of the network of the recipient.
	S6c S6cClient
	// SGd sends a TFR through the DEA, for a serving node of another
	// network that the SC has no connection to. The DEA relays it by its
	// Destination-Host and Destination-Realm (RFC 6733 6.1.5, 6.1.6).
	SGd SGdClient
}

// route is how one attempt reaches the HSS of a recipient, and the
// serving node that the HSS names.
type route struct {
	// s6c and header are the client and the routing AVPs of the SRR and
	// the RDR.
	s6c    S6cClient
	header diameter.Header
	// throughDEA, for a recipient of another network, sends a TFR that
	// the SC cannot send to the serving node directly. Nil for a
	// recipient of the network of the SC, whose serving nodes connect to
	// the SC.
	throughDEA SGdClient
}

// home reports whether the route is the one of the network of the SC.
func (r route) home() bool { return r.throughDEA == nil }

// routeTo is the route for msisdn. Without OtherNetworks every recipient
// is in the network of the SC. ok is false when no number range covers
// msisdn.
func (c *SMSC) routeTo(msisdn string) (r route, ok bool) {
	home := route{s6c: c.s6c, header: c.s6cHeader()}
	o := c.cfg.OtherNetworks
	if o == nil {
		return home, true
	}
	network, ok := o.NetworkOf(msisdn)
	switch {
	case !ok:
		return route{}, false
	// Two ways of writing one MNC, with two digits or with three, make
	// the same realm.
	case network.Realm() == o.Home.Realm():
		return home, true
	}
	// TS 29.338 5.3.1.1.2: the SMS-GMSC knows the MCC and the MNC of the
	// network of the user, and not the name of its HSS, so the request
	// carries the realm of TS 23.003 19.2 without a Destination-Host.
	return route{s6c: o.S6c, header: diameter.Header{DestinationRealm: network.Realm()}, throughDEA: o.SGd}, true
}

// mtForward sends tfr to its serving node: over the connection of that
// node to the SC, or, for a node of another network that has none,
// through the DEA. The SC sends it to the DEA only when the request has
// not gone out directly, so that no node gets it twice.
func (c *SMSC) mtForward(ctx context.Context, r route, tfr sgd.MTForwardShortMessageRequest) (sgd.MTForwardShortMessageAnswer, bool, error) {
	tfa, err := c.sgd.MTForwardShortMessage(ctx, tfr)
	if r.home() || !errors.Is(err, diameter.ErrPeerUnavailable) {
		return tfa, false, err
	}
	tfa, err = r.throughDEA.MTForwardShortMessage(ctx, tfr)
	return tfa, true, err
}
