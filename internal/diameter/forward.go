package diameter

import (
	"slices"
	"strings"

	"github.com/fiorix/go-diameter/v4/diam"
	"github.com/fiorix/go-diameter/v4/diam/avp"
	"github.com/fiorix/go-diameter/v4/diam/datatype"
)

// This file holds what a node needs to send on a request that it has
// received, as a relay or a proxy agent does (RFC 6733 2.8, 6.1.9), and
// to pass the answer back (6.2.2). The agent itself decides where the
// request goes: these pieces only change the routing AVPs and the
// identifiers the way 6.1 and 6.2 ask, and leave every other AVP of the
// request and of its answer as it came.
//
// A node takes the request with Node.ReceivedFrom, which names the peer
// it came from, checks it with RouteRecorded for a loop, makes the copy
// to send with Forwarded, sends that with Peer.Forward or
// Server.Forward, and hands the answer back with ForwardedAnswer.

// RouteRecorded reports whether identity is in a Route-Record of
// request: the request has passed an agent of that identity before.
// An agent that finds its own identity there has a forwarding loop, and
// answers DIAMETER_LOOP_DETECTED (RFC 6733 6.1.3). A Diameter identity
// is an FQDN, which compares without case.
func RouteRecorded(request *diam.Message, identity string) bool {
	for _, a := range request.AVP {
		if a.Code != avp.RouteRecord || a.VendorID != 0 {
			continue
		}
		if host, ok := a.Data.(datatype.DiameterIdentity); ok && strings.EqualFold(string(host), identity) {
			return true
		}
	}
	return false
}

// Forwarded is the copy of request that an agent sends on: the request
// as it came, with a Route-Record of receivedFrom after the AVPs it
// has, the peer it was received from (RFC 6733 6.1.9, 6.7.1). The copy
// shares no header and no list of AVPs with request, so that the
// Hop-by-Hop Identifier that the next connection gives it leaves the
// request as it came, which the answer goes back on (ForwardedAnswer).
// The End-to-End Identifier is the one of the originator, and
// Peer.Forward keeps it.
func Forwarded(request *diam.Message, receivedFrom string) *diam.Message {
	m := copyMessage(request)
	// Route-Record has M set and V clear (RFC 6733 4.5).
	m.AVP = append(m.AVP, diam.NewAVP(avp.RouteRecord, avp.Mbit, 0, datatype.DiameterIdentity(receivedFrom)))
	m.Header.MessageLength = uint32(m.Len())
	return m
}

// SetDestination names host of realm as the destination of request, a
// copy that Forwarded made: a proxy agent that has chosen the node a
// request goes to writes it in Destination-Host, which RFC 6733 6.1.5
// then forwards it by, and in Destination-Realm the realm of that node.
// A Destination-Host that request has already is replaced, and one it
// does not have goes in before Destination-Realm, where the command
// formats of the applications have it.
func SetDestination(request *diam.Message, host, realm string) {
	hostAVP := diam.NewAVP(avp.DestinationHost, avp.Mbit, 0, datatype.DiameterIdentity(host))
	realmAVP := diam.NewAVP(avp.DestinationRealm, avp.Mbit, 0, datatype.DiameterIdentity(realm))
	// The AVPs are replaced, not changed in place: the copy shares them
	// with the request it was made from.
	request.AVP = slices.DeleteFunc(request.AVP, func(a *diam.AVP) bool {
		return a.Code == avp.DestinationHost && a.VendorID == 0
	})
	at := slices.IndexFunc(request.AVP, func(a *diam.AVP) bool {
		return a.Code == avp.DestinationRealm && a.VendorID == 0
	})
	if at < 0 {
		request.AVP = append(request.AVP, hostAVP, realmAVP)
	} else {
		request.AVP[at] = realmAVP
		request.AVP = slices.Insert(request.AVP, at, hostAVP)
	}
	request.Header.MessageLength = uint32(request.Len())
}

// ForwardedAnswer is answer, the answer to a request that an agent
// sent on, as the agent passes it back to the peer that request came
// from: with the Hop-by-Hop Identifier of request restored (RFC 6733
// 6.2.2). Everything else stays as the node that answered wrote it, the
// Result-Code of a failure above all, which 6.2.2 forbids an agent to
// change.
func ForwardedAnswer(answer, request *diam.Message) *diam.Message {
	m := copyMessage(answer)
	m.Header.HopByHopID = request.Header.HopByHopID
	return m
}

// copyMessage is m with a header and a list of AVPs of its own. The
// AVPs themselves are shared, so a change replaces one rather than
// writing into it.
func copyMessage(m *diam.Message) *diam.Message {
	header := *m.Header
	c := *m
	c.Header = &header
	c.AVP = slices.Clone(m.AVP)
	return &c
}
