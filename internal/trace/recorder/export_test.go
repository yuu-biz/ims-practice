package recorder

import "time"

// Timing are the lengths of a Recorder that the tests shorten, so that
// a recording ends, a hold runs out and a send is tried again within a
// test. A zero field keeps the length of New.
type Timing struct {
	Linger, HoldLimit, Retransmissions  time.Duration
	Sweep, Lease, FirstWait, FTPTimeout time.Duration
}

// NewWithTiming is New with the lengths of t.
func NewWithTiming(cfg Config, t Timing) (*Recorder, error) {
	d := defaultTiming()
	pick := func(v, def time.Duration) time.Duration {
		if v == 0 {
			return def
		}
		return v
	}
	d.linger = pick(t.Linger, d.linger)
	d.holdLimit = pick(t.HoldLimit, d.holdLimit)
	d.retransmissions = pick(t.Retransmissions, d.retransmissions)
	d.sweep = pick(t.Sweep, d.sweep)
	d.lease = pick(t.Lease, d.lease)
	d.firstWait = pick(t.FirstWait, d.firstWait)
	d.ftpTimeout = pick(t.FTPTimeout, d.ftpTimeout)
	return newRecorder(cfg, d)
}

// ZeroKeys is zeroKeys, for the forms of WWW-Authenticate that no
// message of the network has.
var ZeroKeys = zeroKeys

// Holds reports what the holds of r keep: the requests whose hold is
// open, the Call-IDs they hold, and the requests remembered so that
// their copies open no hold.
func Holds(r *Recorder) (requests, calls, seen int) {
	r.holds.mu.Lock()
	defer r.holds.mu.Unlock()
	for _, h := range r.holds.byCall {
		requests += len(h.open)
	}
	return requests, len(r.holds.byCall), len(r.holds.seen.at)
}

// The bounds of the holds.
const (
	MaxHolds = maxHolds
	MaxHeld  = maxHeld
	MaxSeen  = maxSeen
)
