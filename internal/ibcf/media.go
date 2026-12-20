package ibcf

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"time"

	"github.com/yuu-biz/ims-practice/internal/agw"
	"github.com/yuu-biz/ims-practice/internal/interconnect"
	"github.com/yuu-biz/ims-practice/internal/sdp"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// This file is the IBCF's part in the media: it reserves a TrGW context
// for the first SDP of a call that has an audio stream, points the SDP
// of each side at the termination that faces it (TS 24.229 6.7.1.4.1),
// and releases the context when the call ends. The codecs that the
// peer does not accept are gone from the SDP by then: interconnect.Border
// filters them out first (TS 29.165 7.1).

// reserveMedia makes a TrGW context with a termination on each side:
// Reserve TrGW Connection Point (TS 29.238 Table 5.17.2.1.1). The
// address of each termination, as the SDP of its side shows it, is the
// TrGW's address in that network (Config), with the port that the TrGW
// chose.
//
// Neither termination latches (H.248.37 (06/2008) 6.6.1): each sends
// where the latest SDP of its side says. The Ix profile has no IP NAPT
// traversal package (TS 29.238 Tables 5.14.1.1 and 5.14.2.1), and
// Reserve and Configure TrGW Connection Point carry no latching (Tables
// 5.17.2.2.1 and 5.17.2.3.1), unlike their counterparts on Iq. The IBCF
// gives the TrGW the addresses of the SDP as the destinations, and when
// a later SDP reassigns them the TrGW follows (TS 29.162 9.1.1.2, 9.1.3).
// The party of the home network changes within a call too, as when the
// MMTel AS ends a customized alerting tone and gives the peer the SDP of
// the callee, and a latched address would keep the media on the MRFP.
//
// The termination towards the home network gets Remote Source Address
// Filtering (TS 29.238 Table 5.14.3.4.1, TS 23.334 6.2.4): its party is
// a media node of the home network, as the relay of a P-CSCF or an
// MRFP, which sends from the address of its SDP, so a packet from any
// other address, as one of a UE whose call a restarted relay lost,
// reaches nobody in this call. The termination towards the peer does not
// filter on the address: a peer's TrGW need not send from the address
// of its SDP. The relay counts what such a termination passes from
// another address (agw.Termination OtherSources).
//
// Both terminations also get Remote Source Port Filtering (TS 29.238
// Table 5.14.3.4.1, TS 23.334 6.2.4), on the port of the SDP of their
// side. On each side every call has the same party, the relay of the
// P-CSCF or the peer's TrGW, so the address does not tell the calls
// apart, and the port does: a TrGW that restarted without its contexts
// gives the port of a call it lost to a new one, and the party of the
// lost call, which goes on sending there, sends from the port of its
// own context, not from that of the new call. A peer is taken to send
// from the port of its SDP (symmetric RTP, RFC 4961), whatever its
// address.
func (b *IBCF) reserveMedia(ctx context.Context) (MediaContext, error) {
	filter := true
	c, err := b.trgw.Add(ctx, agw.TerminationRequest{ID: terminations[PeerSide], Latch: agw.NAPTOff, RemoteSourcePortFiltering: &filter},
		agw.TerminationRequest{ID: terminations[CoreSide], Latch: agw.NAPTOff, RemoteSourceAddressFiltering: &filter, RemoteSourcePortFiltering: &filter})
	if err != nil {
		return MediaContext{}, err
	}
	core, peer := c.Terminations[terminations[CoreSide]], c.Terminations[terminations[PeerSide]]
	if core == nil || peer == nil {
		return MediaContext{}, fmt.Errorf("ibcf: TrGW context %s lacks a termination", c.ID)
	}
	return MediaContext{
		ID:   c.ID,
		Core: withAddress(core.Local, b.cfg.TrGWCoreAddress),
		Peer: withAddress(peer.Local, b.cfg.TrGWPeerAddress),
	}, nil
}

func withAddress(local netip.AddrPort, public netip.Addr) netip.AddrPort {
	if !public.IsValid() {
		return local
	}
	return netip.AddrPortFrom(public, local.Port())
}

// releaseMedia releases the TrGW context c. A context that is gone has
// been released already.
//
// SIMPLIFIED: TS 29.238 Table 5.17.2.1.1. A release that fails is
// logged and not tried again, which leaves the context in the TrGW.
// The audit of TrGW contexts (5.17.3) that would find such a context is
// left out: a context left behind holds only its ports in the TrGW and
// does not disturb other calls.
func (b *IBCF) releaseMedia(c MediaContext, log *slog.Logger) {
	ctx, cancel := trgwContext()
	defer cancel()
	if err := b.trgw.Subtract(ctx, c.ID); err != nil && !errors.Is(err, agw.ErrNoContext) {
		log.Warn("could not release the TrGW context", "context", c.ID, "error", err.Error())
		return
	}
	log.Info("TrGW context released", "context", c.ID)
}

// facing are the termination that faces where a message crossing in
// direction d comes from, and the one that faces where it goes.
func facing(d interconnect.Direction) (from, to Side) {
	if d == interconnect.Exit {
		return CoreSide, PeerSide
	}
	return PeerSide, CoreSide
}

// throughTrGW points the SDP of m, an offer or an answer that crosses
// the border in direction d, at the context c (TS 24.229 6.7.1.4.1): the
// termination facing where m comes from learns where that side takes
// its media, and m goes on with the address of the termination facing
// where it goes. A body without an audio stream that has a port is left
// as it is. sender is where the termination now sends, once the TrGW has
// taken the change; it is not valid when the TrGW was not asked.
//
// SIMPLIFIED: TS 24.229 6.7.1.4.1 and RFC 3264 6. Only the first audio
// stream with a port goes through the TrGW, as the P-CSCF does with
// the media relay.
// Another stream keeps its address, and so would show the address of
// its sender to the other network. The UEs of this project offer one
// audio stream.
func (b *IBCF) throughTrGW(m *sip.Message, c MediaContext, d interconnect.Direction) (sender netip.AddrPort, err error) {
	description, err := sdp.Parse(m.Body)
	if err != nil {
		return netip.AddrPort{}, fmt.Errorf("%w: %w", errMalformedSDP, err)
	}
	sender, _, err = description.Audio()
	if err != nil {
		return netip.AddrPort{}, nil
	}
	from, to := facing(d)
	ctx, cancel := trgwContext()
	defer cancel()
	if err := b.trgw.Modify(ctx, c.ID, terminations[from], agw.TerminationRequest{Remote: sender}); err != nil {
		return netip.AddrPort{}, err
	}
	if err := description.SetAudio(c.local(to)); err != nil {
		return sender, err
	}
	m.Body = description.Bytes()
	return sender, nil
}

// errMalformedSDP is the error of throughTrGW for a body that it cannot
// read as SDP. The TrGW is not asked.
var errMalformedSDP = errors.New("ibcf: the SDP cannot be read")

// hasAudio reports whether m carries an SDP body with an audio stream
// that has a port: one that the TrGW has to carry. A body that cannot be
// read as SDP gives errMalformedSDP.
func hasAudio(m *sip.Message) (bool, error) {
	if !sip.HasSessionDescription(m) {
		return false, nil
	}
	description, err := sdp.Parse(m.Body)
	if err != nil {
		return false, fmt.Errorf("%w: %w", errMalformedSDP, err)
	}
	_, _, err = description.Audio()
	return err == nil, nil
}

// trgwAuditInterval is how often an answered call asks the TrGW whether
// it still has the context of the call (watchTrGW): a lost call is
// released within that time of the TrGW answering again, and each call
// costs the TrGW one request in that time.
const trgwAuditInterval = 5 * time.Second

// watchTrGW audits the TrGW context of the answered call every
// Config.TrGWAuditInterval until stop is called, and releases the call when
// the TrGW answers that it does not have the context: a BYE to each
// side (TS 24.229 5.10.2.4 and 5.10.3.4).
//
// A TrGW that restarted without the contexts that it kept in its
// process has lost the media of the call, and tells nobody over the
// HTTP API. The parties of the call do not know, and go on talking into
// ports that the TrGW gives to new calls. A media gateway that restarts
// tells its controller so over H.248, after which the controller may
// take every context of the gateway as gone (RFC 3525 7.2.8); the IMS-
// ALG releases the calls whose terminations it lost (TS 23.334
// 6.1.5.1). Over the HTTP API the IBCF finds out by Audit Value of the
// context of each call (TS 29.334 5.17.3.10, on Iq). A TrGW that does not
// answer, or answers with another error, may still have the context, as
// one that keeps its contexts in a store and comes back with them, so
// the call goes on, and the next audit asks again.
func (c *call) watchTrGW() (stop func()) {
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		interval := c.b.cfg.TrGWAuditInterval
		if interval <= 0 {
			interval = trgwAuditInterval
		}
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
			}
			if c.lostTrGW() {
				c.log.Warn("the TrGW does not have the context of the call: the IBCF releases the call")
				c.legs.Release()
				return
			}
		}
	}()
	return func() {
		close(done)
		<-stopped
	}
}

// lostTrGW audits the TrGW context of the call, and reports whether the
// TrGW answered that it does not have it.
func (c *call) lostTrGW() bool {
	c.mediaMu.Lock()
	media, ended := c.media, c.ended
	c.mediaMu.Unlock()
	if media == nil || ended {
		return false
	}
	ctx, cancel := trgwContext()
	defer cancel()
	_, err := c.b.trgw.Audit(ctx, media.ID)
	if err == nil {
		return false
	}
	if !errors.Is(err, agw.ErrNoContext) {
		c.log.Info("the TrGW did not answer the audit of the context", "context", media.ID, "error", err.Error())
		return false
	}
	return true
}
