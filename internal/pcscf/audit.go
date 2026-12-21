package pcscf

import (
	"errors"
	"log/slog"
	"time"

	"github.com/yuu-biz/ims-practice/internal/agw"
)

// This file is the audit of the relay context of an answered call, with
// which the P-CSCF finds the calls whose media a relay lost, and
// releases them.

// relayAuditInterval is how often an answered call asks the media relay
// whether it still has the context of the call (watchRelay), unless
// Config.RelayAuditInterval says otherwise. A call whose relay lost the
// context is released within that time of the relay answering again.
// Each call costs its relay one request in that time, against the 50
// RTP packets a second in each direction of the call that the relay
// carries anyway. The time is short enough that a lab relay, which is
// back about two seconds after it restarted, has its lost calls released
// in the next two seconds, before most of their parties send again.
const relayAuditInterval = 2 * time.Second

// watchRelay audits the relay context rc of the answered dialog of key
// every Config.RelayAuditInterval, from the moment its 2xx has passed
// this instance until the context is gone, and releases the dialog when
// the context is lost (TS 24.229 5.2.8.1.2).
//
// A relay that restarts without the contexts that it kept in its
// process has lost the media of its calls, and the parties go on
// sending to ports that the relay gives to new calls. Two parties behind
// the same NAT come from the same outside address, so the address
// filter of a new call passes the media of the lost call too, and the
// party of the lost call may take the latch of the new call. A relay
// that comes back at another address, with the contexts of its store,
// has the contexts, but at an address that no party sends to: the SDP of
// each party still names the address before. The context then has
// another local address than the one the P-CSCF put into the SDP, and
// the call has lost its media as well. A proxy sends no offer that
// would give the parties the new address.
//
// An IMS-AGW that restarts registers with its IMS-ALG again (TS 23.334
// 6.1.4), and the IMS-ALG releases the calls whose terminations the
// recovery took (6.1.5.1). Over the HTTP API the relay tells nobody,
// and over Iq this Controller does not act on that registration, so the
// P-CSCF finds out by Audit Value of the context of each call (TS 23.334
// 6.1.8.1, TS 29.334 5.17.3.10), as the IBCF does for its TrGW. A
// relay that does not answer, or answers with another error, may come
// back with the context, so the call goes on, and the next audit asks
// again (TS 23.334 6.1.2 item 3: audits go on while the IMS-AGW does not
// answer).
//
// The audit needs no read of the Store. The instance that subtracts the
// context of a call that has ended stops the audits of that call first
// (unwatchRelay), so that no audit asks for a context that the P-CSCF
// itself took away. When another instance ends the call, the next audit
// here finds no context, and the release that it starts finds no dialog
// in the Store, as that instance took it before it subtracted the
// context (endDialog): it does nothing, and the watch ends.
//
// SIMPLIFIED: TS 23.334 6.1.5.1. The watch is a timer of the instance
// that passed the 2xx on, as the wait of a release for the ACK is
// (release). When that instance stops, the calls it watched are audited
// no more, and a call whose relay then loses the context stays without
// media until a party ends it. The early dialogs are not audited: a
// relay that loses the context of one fails the Modify of its answer,
// and the INVITE ends with a 500 (refusalOf). Over Iq the audit tells
// only whether the context is there: the Controller sends an empty Audit
// descriptor, which asks for no descriptor of the terminations, so a
// context at another address than the SDP shows is not found. A media
// gateway of Iq keeps no context across processes (the configuration
// refuses it a shared store), so one that restarted has lost every
// context, answers the audit 411, and its calls are released.
func (p *PCSCF) watchRelay(key DialogKey, rc RelayContext, log *slog.Logger) {
	relay, err := p.relayOf(rc)
	if err != nil {
		return
	}
	interval := p.cfg.RelayAuditInterval
	if interval <= 0 {
		interval = relayAuditInterval
	}
	w := &relayWatch{done: make(chan struct{}), stopped: make(chan struct{})}
	name := watchName(rc)
	p.watchesMu.Lock()
	if _, ok := p.watches[name]; ok {
		p.watchesMu.Unlock()
		return
	}
	p.watches[name] = w
	p.watchesMu.Unlock()
	// The log of the setup names the call already.
	log = log.With("relay", rc.Relay, "context", rc.ID)
	go func() {
		defer close(w.stopped)
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-w.done:
				return
			case <-p.closing:
				return
			case <-tick.C:
			}
			if lostRelayContext(relay, rc, log) {
				// The release frees the context (subtract), which would wait
				// for this watch to stop: the watch leaves the list first.
				p.forgetWatch(name, w)
				log.Warn("the media relay has lost the context of the call: the P-CSCF releases the call")
				p.release(key, RelayContextLost, false, log)
				return
			}
		}
	}()
}

// relayWatch is the audit of one relay context (watchRelay): closing
// done stops it, and stopped is closed once it has.
type relayWatch struct {
	done, stopped chan struct{}
}

// watchName names the watch of rc: its relay and its ID in that relay.
func watchName(rc RelayContext) string { return rc.Relay + " " + rc.ID }

// unwatchRelay stops the audit of rc that this instance runs, if any,
// and waits for an audit that is under way, so that the subtract that
// follows comes after the last audit.
func (p *PCSCF) unwatchRelay(rc RelayContext) {
	name := watchName(rc)
	p.watchesMu.Lock()
	w, ok := p.watches[name]
	delete(p.watches, name)
	p.watchesMu.Unlock()
	if !ok {
		return
	}
	close(w.done)
	<-w.stopped
}

// forgetWatch takes w out of the list, if it is still the watch of name.
func (p *PCSCF) forgetWatch(name string, w *relayWatch) {
	p.watchesMu.Lock()
	defer p.watchesMu.Unlock()
	if p.watches[name] == w {
		delete(p.watches, name)
	}
}

// lostRelayContext audits rc in relay, and reports whether the relay
// answered that it does not have the context, or has it at another
// address than the one the SDP of the call shows. The access
// termination may be shown at the published address of the host
// (advertise), so the core termination, whose address the SDP of the
// network side shows as it is, tells whether the address moved. An
// audit that returns no terminations, as one over Iq, tells only that
// the context is there.
func lostRelayContext(relay Relay, rc RelayContext, log *slog.Logger) bool {
	ctx, cancel := relayContext()
	defer cancel()
	c, err := relay.Audit(ctx, rc.ID)
	switch {
	case errors.Is(err, agw.ErrNoContext):
		return true
	case err != nil:
		log.Info("the media relay did not answer the audit of the context", "error", err.Error())
		return false
	}
	core, ok := c.Terminations[agw.Core]
	if !ok || core == nil || !rc.Core.IsValid() {
		return false
	}
	if core.Local != rc.Core {
		log.Info("the media relay has the context at another address than the SDP shows", "sdp", rc.Core.String(), "local", core.Local.String())
		return true
	}
	return false
}
