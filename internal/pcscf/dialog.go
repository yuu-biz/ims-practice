package pcscf

import (
	"net/netip"
	"time"

	"github.com/yuu-biz/ims-practice/internal/agw"
	"github.com/yuu-biz/ims-practice/internal/policy"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// Dialog is what the P-CSCF keeps of an INVITE dialog of a UE it serves,
// from the first response that creates the dialog until the dialog ends.
// TS 24.229 has the P-CSCF save it "such that the P-CSCF is able to
// release the session if needed": the Contact, CSeq and Record-Route of
// the INVITE (5.2.6.3.3 item 8, 5.2.6.4.3 items 2 and 3) and the dialog
// ID, Contact, From, To and Record-Route of its response (5.2.6.3.4
// items 2, 3 and 6, 5.2.6.4.4 items 4 and 5). With them the P-CSCF can
// send a BYE in the name of either party (5.2.8.1.2).
//
// It is plain data in the Store, so that any P-CSCF instance can handle
// the next request of the dialog.
//
// SIMPLIFIED: TS 24.229 5.2.8.1.4 and 5.2.8.3. A dialog that ends
// without a BYE through the P-CSCF stays in the Store: the dialogs of a
// user are not discarded when the registration ends, which would need
// an index of the dialogs by user, and the P-CSCF asks for no session
// timer (RFC 4028) to notice a session that hangs. Such a dialog, once
// answered, also stays in the answered sessions that the P-CSCF counts
// (TS 32.409 4.1.2.5) for as long as the Store holds it.
//
// SIMPLIFIED: TS 29.214 A.3. The early dialogs of a forked INVITE are
// not told apart: the dialog of the calling UE follows the To tag of
// the response seen last, and its relay context and policy session take
// the SDP answer of that response. A 2xx without SDP leaves them with
// that answer, also when it came in another early dialog. The S-CSCF of
// this project does not fork.
type Dialog struct {
	Key DialogKey
	// Instance is the P-CSCF instance that forwarded the INVITE, by its
	// Config.Host. The session counts as one of that instance, whichever
	// instance ends it (AnsweredAt).
	Instance string `json:",omitempty"`
	// Originating is true when the served UE is the caller, and false
	// when it is the callee (TS 24.229 5.2.6.3, 5.2.6.4).
	Originating bool
	// Confirmed is false for an early dialog, and true after the 2xx to
	// the INVITE (RFC 3261 12.1).
	Confirmed bool
	// Acknowledged is true once the ACK for the 2xx has passed the
	// P-CSCF (RFC 3261 13.2.2.4).
	Acknowledged bool
	// ReleasePending is true when the P-CSCF is to release the dialog
	// but the 2xx has had no ACK yet. The BYEs then wait for the ACK
	// (RFC 3261 15), and whichever P-CSCF instance the ACK passes sends
	// them.
	ReleasePending bool
	// Released is true once the P-CSCF has started to release the
	// dialog itself (TS 24.229 5.2.8.1.1, 5.2.8.1.2) and has freed what
	// it held. A request within the dialog then gets 481 (5.2.8.1.3). An
	// early dialog that another instance released tells the instance that
	// forwards its INVITE to end the INVITE.
	Released bool
	// ReleaseCause is why the P-CSCF releases the dialog, from the moment
	// it decides to (ReleasePending or Released). The instance that ends
	// the INVITE of an early dialog answers it with the 500 of this
	// cause, whichever instance released the dialog.
	ReleaseCause ReleaseCause
	Caller       Party
	Callee       Party
	// UEContact is the contact that the served UE registered, by which
	// the P-CSCF finds the IP association of the UE. The Contact that the
	// UE gives in the dialog, the Target of its Party, may be another URI:
	// RFC 3261 12.1.1 asks only that the UE can be reached there.
	UEContact string `json:",omitempty"`
	// Relay is the context of the dialog in the media relay, or nil when
	// its media does not go through the relay.
	Relay *RelayContext
	// PolicySession is the policy session in which the PCRF authorised
	// the media of the dialog (TS 29.214 4.4.1), or empty.
	PolicySession policy.SessionID
	// Authorized is the offer and answer whose service information the
	// PCRF got last in PolicySession, or nil before it has any. After a
	// re-INVITE whose answer came in a reliable provisional response and
	// that then gets no 2xx, the PCRF gets them again, as the session is
	// the one before the re-INVITE (renegotiate). That re-INVITE may pass
	// another P-CSCF instance than the request that agreed on them, so
	// the Dialog keeps them.
	Authorized *AuthorizedMedia
	// PendingOffer is the offer that a response to a re-INVITE without
	// one carried: the 2xx, which the ACK of that 2xx answers (RFC 3261
	// 14.1), or a reliable provisional response, which the PRACK of that
	// response answers (RFC 3262 5). It is nil when no such offer has
	// come.
	PendingOffer *ResponseOffer
	// KeepUntil is when the Store forgets the dialog, or zero to keep it
	// until the P-CSCF takes it (TakeDialog). A dialog that the P-CSCF
	// releases gets one (releasedKeep), so that it goes also when the
	// instance that is to end it stops first.
	KeepUntil time.Time
	// ICID is the icid-value of the INVITE: the one that the P-CSCF
	// wrote in it for the calling UE (TS 24.229 5.2.6.3.3 step 7), or
	// the one that it stored from it for the called UE (5.2.6.4.3 item
	// 9). The later requests of the dialog and their responses carry it
	// (chargeRequest, chargeResponse). Empty when the INVITE had none.
	ICID string
}

// AnsweredAt is the instance among whose answered sessions the dialog
// counts (Store.AnsweredSessions), or empty when it does not count: from
// the 2xx to the INVITE until the BYE (TS 32.409 4.1.2.7), or until the
// P-CSCF releases the session itself.
func (d *Dialog) AnsweredAt() string {
	if !d.Confirmed || d.Released {
		return ""
	}
	return d.Instance
}

// AuthorizedMedia is an offer and answer as the PCRF got them, with the
// address of the UE as the P-CSCF saw it (policy.MediaRequest).
type AuthorizedMedia struct {
	UE  netip.Addr
	SDP policy.OfferAnswer
}

// ResponseOffer is the SDP offer that a response to a re-INVITE without
// an offer carried, as a Dialog keeps it until the request that answers
// it: the ACK of a 2xx (RFC 3261 13.2.1, 14.1), or the PRACK of a
// reliable provisional response (RFC 3262 5). That request may pass
// another P-CSCF instance than the re-INVITE, so the offer is in the
// Store rather than in the transaction.
type ResponseOffer struct {
	// CSeq is the sequence number of the re-INVITE, and ToUE is true
	// when it went towards the UE. Its ACK carries the same number (RFC
	// 3261 13.2.2.4), and so does the RAck of its PRACK (RFC 3262 7.2).
	// Both go the same way as the re-INVITE, which tells the request that
	// answers this offer from one of another request: each party numbers
	// its own requests (12.2.1.1), so the number alone does not.
	CSeq uint32
	ToUE bool
	// RSeq is that of the reliable provisional response that carried the
	// offer, which the RAck of its PRACK names (RFC 3262 7.2), or zero
	// for an offer in the 2xx.
	RSeq uint32
	// SDP is the offer as the UE sees it, and UE the address of the UE,
	// for the service information that the PCRF gets with the answer (TS
	// 29.214 A.1).
	SDP []byte
	UE  netip.Addr
	// Authorized is true once the ACK or the PRACK has brought the
	// answer. The PCRF gets that answer once (TS 29.214 A.1), when the
	// session has a policy session, though the same ACK comes again
	// while the far end sends its 2xx again, and a PRACK may come again
	// too (RFC 3262 4). For a PRACK it also tells that the offer and
	// answer are done, which answeredInPRACK reads.
	Authorized bool
	// Withdrawn is true for the offer of a reliable provisional
	// response whose re-INVITE got a final response other than 2xx
	// before the PRACK brought the answer. The session is as it was
	// before the re-INVITE (RFC 3261 14.1), and the P-CSCF has put the
	// relay back (offerInResponse). The UAS still processes a PRACK for
	// that response that comes after the final response (RFC 3262 3),
	// and the UAC may have sent it with the answer before it saw the
	// final response. That PRACK still finds this offer
	// (answeringPRACK), so that its SDP is not taken for an offer of its
	// own, and it goes on with the relay's address in its SDP, without
	// moving the relay or reaching the PCRF (answerInRequest).
	Withdrawn bool
	// NotRelayed is true for the offer of a reliable provisional response
	// that the relay did not take. That response went on as it came, and
	// the P-CSCF releases the dialog (offerInResponse). Its PRACK still
	// carries the answer to the offer (RFC 3262 5), and no offer of its
	// own (RFC 6337 2.2). That answer goes on as it came, to neither the
	// relay nor the PCRF (answerInRequest), as does the answer in the
	// ACK of a 2xx whose offer the relay did not take. SDP and UE are
	// then empty.
	NotRelayed bool
}

// ReleaseCause is why the P-CSCF releases a dialog itself.
type ReleaseCause string

const (
	// ResourcesLost is a release for resources that the network has
	// taken away from the session, or would not give it (TS 24.229
	// 5.2.8.1).
	ResourcesLost ReleaseCause = "resources-lost"
	// SDPNotRelayed is a release for an SDP that the P-CSCF could not
	// point at the media relay: an answer that the relay did not take, the
	// SDP of a request within the dialog (notRelayed), or an offer that got
	// no 2xx and that the relay did not go back from (goBack).
	SDPNotRelayed ReleaseCause = "sdp-not-relayed"
	// RelayContextLost is a release for a relay context that the media
	// relay no longer has, or has at another address than the SDP shows:
	// the relay restarted, and the media of the call is gone (watchRelay,
	// TS 23.334 6.1.5.1).
	RelayContextLost ReleaseCause = "relay-context-lost"
)

// err is the cause as setup and proxyInvite tell it: errResources or
// errRelay, or nil for a cause that the P-CSCF does not know, such as
// none, which gets the plain 500.
func (c ReleaseCause) err() error {
	switch c {
	case ResourcesLost:
		return errResources
	case SDPNotRelayed:
		return errRelay
	}
	return nil
}

// DialogKey names a dialog at the P-CSCF: the Call-ID and the tag of
// the served UE. A request from the UE has that tag in From, and a
// request to the UE has it in To, so every request of the dialog leads
// to its Dialog with one keyed read. The tag of the other
// party is left out of the key: the calling UE's dialog has a key before
// the first response names that tag. So every dialog of a forked INVITE
// has the key of the calling UE's Dialog (ofAnotherDialog).
//
// When this P-CSCF serves both the caller and the callee, the dialog
// passes it twice and has two Dialogs, one per UE.
type DialogKey struct {
	CallID string
	UETag  string
}

// Party is one end of a dialog, as the P-CSCF needs it to send a
// request to that end, or in its name (TS 24.229 5.2.8.1.2).
type Party struct {
	// NameAddr is the From value of the caller, or the To value of the
	// callee, with its tag.
	NameAddr string
	// Target is the URI of the party's Contact, where requests to it go
	// after the route set (RFC 3261 12.2.1.1). A target refresh request
	// replaces it (TS 24.229 5.2.6.3.5 item 5, 5.2.6.4.5 item 5).
	Target string
	// Route is the route set from the P-CSCF to the party, the nearest
	// hop first. It is empty towards the served UE.
	Route []string
	// CSeq is the sequence number of the last request the party sent in
	// the dialog, or 0 when it has sent none.
	CSeq uint32
}

// RelayContext is a context of a media relay as a Dialog keeps it: the
// relay that holds it, by its MediaRelay name, its ID in that relay,
// and the address of each termination as the SDP shows it. The changes
// and the release of the context go to that relay, from whichever
// P-CSCF instance handles the request of the dialog.
type RelayContext struct {
	Relay string
	ID    string
	// Access is where the UE sends its media, and Core where the network
	// does.
	Access netip.AddrPort
	Core   netip.AddrPort
	// AccessRemote and CoreRemote are where the access and the core
	// termination send for the last offer and answer that are done: where
	// the UE, and the party on the network side, take their media. A
	// request whose offer gets no 2xx leaves the session as it was before
	// the request (RFC 3261 14.1, RFC 3311 5.3), and the termination that
	// the offer moved goes back there (goBack). After an answer in a
	// reliable provisional response, such a failure takes both
	// terminations back, save one that sends for the offer of another
	// request on its way (AccessOffer), and the Dialog keeps the addresses
	// before the re-INVITE again (takeBack). The relay cannot be asked,
	// and the next request of the dialog may pass another P-CSCF
	// instance, so the Dialog keeps them. Not valid in a Dialog of a
	// P-CSCF that kept neither.
	AccessRemote netip.AddrPort
	CoreRemote   netip.AddrPort
	// AccessOffer and CoreOffer name the request whose offer the access
	// and the core termination send for, from the moment the P-CSCF
	// passes that offer on until its answer is done or the request has
	// ended (renegotiate), or nil. AccessRemote or CoreRemote stay those
	// of the last offer and answer that are done meanwhile. The party
	// that offered is ready to receive both there and where its offer
	// says from the moment it sent it (RFC 3264 8.3.1), so the
	// termination may send for the offer. A re-INVITE whose error undoes
	// its offer and answer leaves such a termination as it is, so that
	// the relay is where the Dialog says once the 2xx of the other
	// request brings its answer. That offer has done no offer and answer
	// yet (RFC 3264 4), so the error has none of it to undo. A party is
	// not to offer again before its last offer has its answer (RFC 3264
	// 4), so each termination has at most one (offering).
	AccessOffer *RequestOffer
	CoreOffer   *RequestOffer
	// UE is the address that the signalling of a UE that is not behind
	// NAT comes from, and NAT the one of a UE behind NAT, the outside
	// address of its NAT: the termination towards the UE filters on it
	// (addContext, filtering). The other one is invalid.
	UE  netip.Addr
	NAT netip.Addr `json:",omitzero"`
}

// RequestOffer is a request within the dialog with an offer of its own,
// as RelayContext.AccessOffer and CoreOffer name it: its CSeq number,
// and whether it went towards the UE. Each party numbers its own
// requests (RFC 3261 12.2.1.1), so the number alone does not tell it
// from a request of the other party.
type RequestOffer struct {
	CSeq uint32
	ToUE bool
}

// offerOf is the request whose offer the termination side sends for, or
// nil.
func (rc RelayContext) offerOf(side agw.TerminationID) *RequestOffer {
	if side == agw.Core {
		return rc.CoreOffer
	}
	return rc.AccessOffer
}

// offering is rc with the termination that faces the party that sent
// the request o sending for its offer. Like agreeing, it is a copy. When
// that termination sends for the offer of another request of the party
// already, the party has offered again before that offer has its
// answer, which it is not to do (RFC 3264 4). The other party turns
// such a request down (RFC 3311 5.2, RFC 3261 14.2), so the first offer
// is still the one on its way, and it stays.
func (rc RelayContext) offering(o RequestOffer) *RelayContext {
	side := facingSender(o.ToUE)
	if rc.offerOf(side) != nil {
		return &rc
	}
	return rc.withOffer(side, &o)
}

// settling is rc with the termination that faces the party that sent
// the request o no longer sending for its offer, which has its answer or
// whose request has ended. The offer of another request of that party
// stays.
func (rc RelayContext) settling(o RequestOffer) *RelayContext {
	side := facingSender(o.ToUE)
	if now := rc.offerOf(side); now != nil && *now == o {
		return rc.withOffer(side, nil)
	}
	return &rc
}

func (rc RelayContext) withOffer(side agw.TerminationID, o *RequestOffer) *RelayContext {
	if side == agw.Core {
		rc.CoreOffer = o
	} else {
		rc.AccessOffer = o
	}
	return &rc
}

// awaitsOther reports whether the termination side sends for the offer
// of a request other than o, which has no answer yet.
func (rc RelayContext) awaitsOther(side agw.TerminationID, o RequestOffer) bool {
	now := rc.offerOf(side)
	return now != nil && *now != o
}

// agreed is where the termination side sends for the last offer and
// answer that are done.
func (rc RelayContext) agreed(side agw.TerminationID) netip.AddrPort {
	if side == agw.Core {
		return rc.CoreRemote
	}
	return rc.AccessRemote
}

// agreeing is rc with remote as where the termination side sends for the
// last offer and answer. It is a copy, since the Dialogs that the Store
// gives out may share one RelayContext. An address that is not valid, of
// an SDP whose audio the relay was not told of, leaves side as it was.
func (rc RelayContext) agreeing(side agw.TerminationID, remote netip.AddrPort) *RelayContext {
	switch {
	case !remote.IsValid():
	case side == agw.Core:
		rc.CoreRemote = remote
	default:
		rc.AccessRemote = remote
	}
	return &rc
}

// facingSender is the termination of a relay context that faces where a
// message comes from: the core termination for a message towards the
// UE, and the access termination for one away from it.
func facingSender(toUE bool) agw.TerminationID {
	if toUE {
		return agw.Core
	}
	return agw.Access
}

// relatching is the latching that goes with a Modify of the termination
// side which tells it to send to another address, to, than the one it
// was told before, from: the Latching Requirement of Configure AGW
// Connection Point (TS 23.334 8.4, Table 8.4.1), or none.
//
// Only the access termination towards a UE behind NAT latches
// (addContext), and for it the address of the SDP is not the one that
// works: a UE behind a NAT that its SDP does not show takes its media
// where the NAT sends it from,
// and a termination that has latched goes on sending there whatever a
// later Remote descriptor says (H.248.37 (06/2008) 6.6.2, 6.6.4). So
// when the UE moves its media, the P-CSCF asks the termination to latch
// onto the new source of it. The gateway follows a move only when its
// controller asks for each move it expects (H.248.37 1.1.1), and a move
// that the UE announces in an offer or an answer is one such.
//
// It asks for NAPTRelatch, not NAPTLatch: the packets still on their way
// from the port the UE had would otherwise pin the termination there,
// since NAPTLatch takes the first packet of any source (6.6.2). Until a
// packet comes from the new source the termination sends where it
// latched, which is where the UE listened until it moved.
//
// The core termination does not latch, and sends where the SDP says, so
// its Modify carries no latching. Nor does the access termination
// towards a UE that is not behind NAT, which reaches the UE at the
// address of its SDP (TS 23.334 5.4), as long as that SDP names the
// address that the UE signals from (filtering): the first such SDP
// turns the latching of the Add off. Until then the filter, which has
// no address yet, passes nothing, so no packet can take the latch. An
// SDP that names another address shows a UE whose media leaves by
// another address than its signalling, and the termination latches as
// for one behind NAT until an SDP names the address of the signalling
// again.
func relatching(rc *RelayContext, side agw.TerminationID, from, to netip.AddrPort) agw.Latch {
	if side != agw.Access || !to.IsValid() || from == to {
		return ""
	}
	atUE := func(a netip.AddrPort) bool { return rc.UE.IsValid() && a.Addr().Unmap() == rc.UE.Unmap() }
	switch {
	case atUE(to) && (!from.IsValid() || !atUE(from)):
		return agw.NAPTOff
	case atUE(to), !from.IsValid():
		return ""
	}
	return agw.NAPTRelatch
}

// ue and remote are the party the P-CSCF serves and the other one.
func (d *Dialog) ue() *Party {
	if d.Originating {
		return &d.Caller
	}
	return &d.Callee
}

func (d *Dialog) remote() *Party {
	if d.Originating {
		return &d.Callee
	}
	return &d.Caller
}

// subsequentKey is the key of the dialog that req, a request within a
// dialog, belongs to. toUE tells which way req passes the P-CSCF.
func subsequentKey(req *sip.Message, toUE bool) DialogKey {
	header := "From"
	if toUE {
		header = "To"
	}
	return DialogKey{CallID: req.Get("Call-ID"), UETag: tagOf(req.Get(header))}
}

func tagOf(nameAddr string) string {
	na, err := sip.ParseNameAddr(nameAddr)
	if err != nil {
		return ""
	}
	tag, _ := na.Params.Get("tag")
	return tag
}

// parties are the party that sent a request within the dialog and the
// one it goes to. toUE tells which way the request passes the P-CSCF.
func (d *Dialog) parties(toUE bool) (sender, receiver *Party) {
	if toUE {
		return d.remote(), d.ue()
	}
	return d.ue(), d.remote()
}

// ofAnotherDialog reports whether req, a request within a dialog whose
// key leads to d, belongs to another dialog of the same forked INVITE.
// The key has the tag of the served UE alone, so every dialog of the
// INVITE leads to d. Once a 2xx has confirmed d, a request of d carries
// the tag of its other party, and one with another tag belongs to
// another dialog. Before that 2xx the early dialogs are not told apart
// (Dialog). toUE tells which way req passes the P-CSCF.
func (d *Dialog) ofAnotherDialog(req *sip.Message, toUE bool) bool {
	header := "To"
	if toUE {
		header = "From"
	}
	return d.Confirmed && tagOf(req.Get(header)) != tagOf(d.remote().NameAddr)
}

// answering is the offer that a response to a re-INVITE without one
// carried and that ack, the ACK of that re-INVITE, answers: the ACK
// carries the CSeq number of the re-INVITE (RFC 3261 13.2.2.4). It is
// nil for the ACK of any other request, and for an ACK that brings no
// answer, which ends the offer: the 2xx then only repeated the offer of
// a reliable provisional response that the PRACK has answered (RFC 3262
// 5). first is false for an ACK that comes again, whose answer goes to
// the relay once more but to the PCRF only once.
func (d *Dialog) answering(ack *sip.Message, toUE bool) (offer *ResponseOffer, first bool) {
	cseq, err := sip.ParseCSeq(ack.Get("CSeq"))
	if err != nil || d.PendingOffer == nil || d.PendingOffer.CSeq != cseq.Number || d.PendingOffer.ToUE != toUE {
		return nil, false
	}
	if !carriesSDP(ack, d.Relay) {
		d.PendingOffer = nil
		return nil, false
	}
	return d.answered()
}

// answeringPRACK is the offer that a reliable provisional response to a
// re-INVITE without one carried and that prack, the PRACK of that
// response, answers (RFC 3262 5): its RAck names the RSeq of the
// response and the CSeq of the re-INVITE (7.2). It is nil for any other
// PRACK, whose SDP is an offer of its own (renegotiate), and for one
// that brings no answer. first is false for a PRACK that comes again,
// whose answer goes to the relay once more but to the PCRF only once.
// The offer stays in the Dialog, so that the 2xx which repeats it and
// the ACK of that 2xx do not have the PCRF get it again.
func (d *Dialog) answeringPRACK(prack *sip.Message, toUE bool) (offer *ResponseOffer, first bool) {
	if prack.Method != sip.PRACK || d.PendingOffer == nil || d.PendingOffer.RSeq == 0 || !carriesSDP(prack, d.Relay) {
		return nil, false
	}
	rack, err := sip.ParseRAck(prack.Get("RAck"))
	if err != nil || rack.CSeq.Method != sip.INVITE || rack.RSeq != d.PendingOffer.RSeq ||
		rack.CSeq.Number != d.PendingOffer.CSeq || d.PendingOffer.ToUE != toUE {
		return nil, false
	}
	return d.answered()
}

// answeredInPRACK reports whether the PRACK of a reliable provisional
// response to the re-INVITE with the CSeq number cseq, which went
// towards the UE when toUE is set, has brought the answer to the offer
// of that response (answeringPRACK). That PRACK may have passed another
// P-CSCF instance than the re-INVITE.
func (d *Dialog) answeredInPRACK(cseq uint32, toUE bool) bool {
	o := d.PendingOffer
	return o != nil && o.CSeq == cseq && o.ToUE == toUE && o.RSeq != 0 && o.Authorized
}

// withdraw marks the offer of a reliable provisional response to the
// re-INVITE with the CSeq number cseq, which went towards the UE when
// toUE is set, as Withdrawn, when the Dialog still keeps it. It is a
// copy that it marks, as in answered.
func (d *Dialog) withdraw(cseq uint32, toUE bool) {
	o := d.PendingOffer
	if o == nil || o.CSeq != cseq || o.ToUE != toUE || o.RSeq == 0 {
		return
	}
	withdrawn := *o
	withdrawn.Withdrawn = true
	d.PendingOffer = &withdrawn
}

// answered gives the offer that the Dialog keeps to the request that
// answers it, with first true the first time, and marks it Authorized.
// A Withdrawn offer is never the first time: no answer to it reaches the
// PCRF.
//
// The Dialogs that the Store gives out may share one ResponseOffer, so
// the one that answered marks is a copy, as for a RelayContext
// (agreeing).
func (d *Dialog) answered() (offer *ResponseOffer, first bool) {
	offer = d.PendingOffer
	if offer.Authorized || offer.Withdrawn {
		return offer, false
	}
	authorized := *offer
	authorized.Authorized = true
	d.PendingOffer = &authorized
	return offer, true
}

// noteRequest keeps the CSeq of the party that sent req, a request
// within the dialog. TS 24.229 names the CSeq only for target refresh
// requests (5.2.6.3.5 item 5, 5.2.6.4.5 item 5); every request counts
// here, because the BYE of 5.2.8.1.2 needs a number above all of them
// (RFC 3261 12.2.1.1).
func (d *Dialog) noteRequest(req *sip.Message, toUE bool) {
	sender, _ := d.parties(toUE)
	if cseq, err := sip.ParseCSeq(req.Get("CSeq")); err == nil && cseq.Number > sender.CSeq {
		sender.CSeq = cseq.Number
	}
}

// noteTargetRefresh keeps the Contacts of a target refresh request and
// of resp, a 1xx or 2xx response to it: each replaces the target of the
// party that sent it (TS 24.229 5.2.6.3.5 item 5, 5.2.6.3.6 item 2,
// 5.2.6.4.5 item 5, 5.2.6.4.6 item 3). The Contact of the request counts
// only once such a response has come (5.2.6.3.5 NOTE, 5.2.6.4.5 NOTE 2).
func (d *Dialog) noteTargetRefresh(req, resp *sip.Message, toUE bool) {
	sender, receiver := d.parties(toUE)
	if contact := contactOf(req); contact != "" {
		sender.Target = contact
	}
	if contact := contactOf(resp); contact != "" {
		receiver.Target = contact
	}
}

// routeSets splits the Record-Route of a response to the INVITE at the
// P-CSCF's own value. Each proxy on the way from the caller to the
// callee put its URI on top (RFC 3261 16.6 step 4), so the values below
// the P-CSCF's lead to the caller, the nearest first, and the values
// above it lead to the callee, the nearest last. upstream is how many
// values the INVITE carried when it reached the P-CSCF; counting them
// finds the P-CSCF's own value also when the dialog passes it twice.
func routeSets(recordRoute []string, upstream int) (toCaller, toCallee []string, ok bool) {
	own := len(recordRoute) - 1 - upstream
	if own < 0 {
		return nil, nil, false
	}
	for i := own - 1; i >= 0; i-- {
		toCallee = append(toCallee, recordRoute[i])
	}
	return append(toCaller, recordRoute[own+1:]...), toCallee, true
}
