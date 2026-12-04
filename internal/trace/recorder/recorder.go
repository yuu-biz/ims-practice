package recorder

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuu-biz/ims-practice/internal/ims"
	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/metrics"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// DefaultGuard is how long after its start a Trace Recording Session
// ends when no response has ended it, which is the end by a timer of TS
// 32.422 5.1. A call that lasts longer loses what comes after it.
const DefaultGuard = time.Hour

// The lengths and counts of the recorder. None of them is a setting:
// they follow from the rules of SIP and from one another.
const (
	// linger is how long a recording that a response has ended still
	// takes messages: T4, the longest a message stays in the network
	// (RFC 3261 17.1.2.2). The messages of the transaction that came
	// after the response on the wire, or that reach the writer after it,
	// still join (doc.go).
	linger = 5 * time.Second
	// holdLimit is how long a hold waits for the role. A request that
	// never reaches the role, such as one that the screen of the
	// P-CSCF discards, opens one that no Begin closes.
	holdLimit = 5 * time.Second
	// retransmissions is how long the copies of one request may come:
	// Timer B and Timer F, 64*T1, after which the client gives up, and
	// T4 more for the last copy to cross the network (RFC 3261 17.1.1.2,
	// 17.1.2.2). A copy within it opens no hold, since the server
	// transaction of the first takes it.
	retransmissions = 64*500*time.Millisecond + linger
	// exportLease is how long the instance that claims an export has it
	// alone, after which another instance does it again.
	exportLease = 30 * time.Second
	// sends bounds the attempts to send a file, and firstWait is the
	// wait after the first that fails, doubled after each one after it.
	sends     = 5
	firstWait = 10 * time.Second
	// ftpTimeout bounds each step of a send, from the connect to the
	// reply of QUIT.
	ftpTimeout = 5 * time.Second
	// ftpPort is the port of FTP (RFC 959 8).
	ftpPort = 21
	// queueSize bounds the messages that wait for the writer. A call is
	// a few dozen messages at the P-CSCF, far fewer than this.
	queueSize = 4096
	// maxHolds bounds the requests whose hold is open at once. A request
	// that the role takes up holds its Call-ID while the role works out
	// whom it is for; one that the role never gets, until holdLimit. Any
	// source may send such requests, before any screen, so without a
	// bound a flood of them would fill the memory of the process.
	maxHolds = 1024
	// maxHeld bounds the messages that one hold keeps: those of its
	// Call-ID that cross the node while the role works, the 100 (Trying)
	// and the other leg of a call, a few of them.
	maxHeld = 64
	// maxSeen bounds the requests that the holds remember for as long as
	// copies of them may come (retransmissions), far more than a node
	// of the size of this network receives in that time.
	maxSeen = 8192
	// maxAttempts bounds the rounds of a write that other instances keep
	// overtaking, as kvjson.Modify does.
	maxAttempts = 100
)

// keepMargin is what the items that the writer leaves keep beyond the
// guard timer: longer than every attempt to send the file, with their
// waits and the lease of each, takes.
const keepMargin = 10 * time.Minute

// Config is what a role gives its recorder.
type Config struct {
	// NE is the type of the network element: its role, which names the
	// keys of the store, and its ElementType, the SenderType of the
	// files.
	NE trace.NEType
	// SenderName is the SenderName of the files: the name of the node,
	// which every instance of the role shares (TS 32.423 B.1). It holds
	// letters, digits, "-" and "_" only (tracefile.CheckSender).
	SenderName string
	// Instance tells this instance apart from the others of the role in
	// the keys of the messages it stores, such as the name of its host.
	Instance string
	// Sessions are the Trace Sessions of the role, which name the users
	// to record.
	Sessions *trace.Sessions
	// Store and KV are where the recorder keeps the recordings, beside
	// the Trace Sessions: the same store and prefix as Sessions.
	Store kvstore.Store
	KV    kvjson.Config
	// FTPUser and FTPPassword are the account of the Trace Collection
	// Entity that the files go to.
	FTPUser, FTPPassword string
	// Interface tells which interface a message crossed, from its
	// capture, or false when the role cannot tell. Only the role knows
	// its neighbours. The recorder asks only for a message that a
	// recording may take, on the writer or in Begin, where it may wait
	// for the store.
	Interface func(context.Context, sip.Capture) (trace.Interface, bool)
	// Guard is how long a recording lasts at most; zero means
	// DefaultGuard. Tests shorten it.
	Guard time.Duration
	// FTPPort is the port of the TCE; zero means 21, the port of FTP
	// (RFC 959 8), which every TCE listens on. Only a test that runs a
	// TCE of its own on another port sets it.
	FTPPort uint16
	Metrics *metrics.Registry
	Log     *slog.Logger
}

// timing are the lengths that tests of this package shorten
// (export_test.go). A Recorder of New has the constants above.
type timing struct {
	linger, holdLimit, retransmissions  time.Duration
	sweep, lease, firstWait, ftpTimeout time.Duration
}

func defaultTiming() timing {
	return timing{linger: linger, holdLimit: holdLimit, retransmissions: retransmissions,
		sweep: ims.SweepInterval, lease: exportLease, firstWait: firstWait, ftpTimeout: ftpTimeout}
}

// Recorder records the Trace Recording Sessions of one instance of a
// role, and exports those that end, from whichever instance, to the
// Trace Collection Entity (doc.go). Its methods are safe for concurrent
// use.
type Recorder struct {
	cfg     Config
	t       timing
	c       *kvjson.Client
	log     *slog.Logger
	counted *measures

	queue chan item
	holds holds
	// self names this process in the elements of the messages it stores:
	// Config.Instance, and a part of its own, so that two processes under
	// one host name write apart. seq numbers those messages.
	self string
	seq  atomic.Uint64

	stop      chan struct{}
	writing   sync.WaitGroup
	stopSweep func()
	closeOnce sync.Once
}

// New starts a recorder: its writer, and its sweep, which exports the
// recordings that are due until Close. It fails on a Config that would
// name a file wrongly, or when the registry holds a metric of the same
// name under another definition.
func New(cfg Config) (*Recorder, error) {
	return newRecorder(cfg, defaultTiming())
}

func newRecorder(cfg Config, t timing) (*Recorder, error) {
	if err := tracefile.CheckSender(cfg.NE.ElementType); err != nil {
		return nil, fmt.Errorf("recorder: the element type: %w", err)
	}
	if err := tracefile.CheckSender(cfg.SenderName); err != nil {
		return nil, fmt.Errorf("recorder: the sender name: %w", err)
	}
	if cfg.Guard == 0 {
		cfg.Guard = DefaultGuard
	}
	if cfg.FTPPort == 0 {
		cfg.FTPPort = ftpPort
	}
	if cfg.Metrics == nil {
		cfg.Metrics = metrics.NewRegistry()
	}
	counted, err := newMeasures(cfg.Metrics)
	if err != nil {
		return nil, err
	}
	r := &Recorder{cfg: cfg, t: t, c: kvjson.New(cfg.Store, cfg.KV, cfg.NE.Role), log: cfg.Log, counted: counted,
		queue: make(chan item, queueSize), holds: holds{byCall: map[string]*hold{}, seen: recent{at: map[requestKey]time.Time{}}},
		self: cfg.Instance + "-" + rand.Text()[:8], stop: make(chan struct{})}
	r.writing.Go(r.write)
	r.stopSweep = r.sweep()
	return r, nil
}

// Close stops the sweep, letting each export it began finish within its
// claim, and then the writer. The messages still in the queue are lost;
// an export that this instance had not finished is done by another
// instance once its claim runs out.
func (r *Recorder) Close() {
	r.closeOnce.Do(func() {
		r.stopSweep()
		close(r.stop)
		r.writing.Wait()
	})
}

// keep is how long the guides and the messages stay in the store.
func (r *Recorder) keep() time.Duration { return r.cfg.Guard + keepMargin }

// item is one message on its way to the writer.
type item struct {
	facts
	capture sip.Capture
	// message is what the store keeps of capture, once classify has told
	// its interface.
	message message
	// fromRole marks a request that Begin queued, with the recordings
	// that take it in entries: Begin has read the guide already. The
	// writer reads the guide for every other message.
	fromRole bool
	entries  []entry
}

// requestKey tells a request apart from the other requests of its
// Call-ID, and alike for its copies (RFC 3261 17.2.3).
type requestKey struct {
	callID, branch, sentBy string
	method                 sip.Method
}

func keyOf(m *sip.Message) requestKey {
	v, _ := sip.ParseVia(m.Get("Via"))
	return requestKey{callID: m.Get("Call-ID"), branch: v.Branch(), sentBy: v.SentBy(), method: m.Method}
}

// holds are the Call-IDs whose messages wait in this process for the
// role to hand over a request of theirs (doc.go). Like a transaction,
// a hold lasts no longer than one request takes, and holds nothing that
// another instance needs. Each part of it is bounded: the open requests
// by maxHolds, the messages of one hold by maxHeld, the requests
// remembered by maxSeen.
type holds struct {
	mu     sync.Mutex
	byCall map[string]*hold
	// requests counts the open requests of byCall.
	requests int
	// seen are the requests that came to open a hold, for as long as
	// copies of them may come.
	seen recent
}

// recent remembers at most maxSeen requests, each for retransmissions
// after it came, and forgets the oldest to remember another.
type recent struct {
	at map[requestKey]time.Time
	// ring holds the requests in the order they came; next is where the
	// next one goes, in place of the oldest once the ring is full.
	ring []remembered
	next int
}

type remembered struct {
	key requestKey
	at  time.Time
}

func (s *recent) has(k requestKey, now time.Time, window time.Duration) bool {
	at, ok := s.at[k]
	return ok && now.Sub(at) < window
}

func (s *recent) add(k requestKey, now time.Time) {
	if len(s.ring) < maxSeen {
		s.ring = append(s.ring, remembered{key: k, at: now})
	} else {
		if old := s.ring[s.next]; s.at[old.key].Equal(old.at) {
			delete(s.at, old.key)
		}
		s.ring[s.next] = remembered{key: k, at: now}
		s.next = (s.next + 1) % maxSeen
	}
	s.at[k] = now
}

type hold struct {
	// open are the requests that wait for the role.
	open map[requestKey]bool
	held []item
}

// Observer is the observer of the transports of the role. It never
// waits: it puts each message in the queue of the writer, or in the
// hold of its Call-ID. A request that may start a recording opens the
// hold instead, and comes from Begin.
func (r *Recorder) Observer() sip.Observer { return r.observe }

func (r *Recorder) observe(c sip.Capture) {
	if mayStart(c) {
		r.open(keyOf(c.Message))
		return
	}
	f, placed := factsOf(c)
	if !placed {
		r.counted.lost(r.cfg.NE.Role, lostUnclassified)
		return
	}
	it := item{facts: f, capture: c}
	r.holds.mu.Lock()
	defer r.holds.mu.Unlock()
	switch h := r.holds.byCall[f.callID]; {
	case h == nil:
		r.enqueue(it)
	case len(h.held) >= maxHeld:
		r.counted.lost(r.cfg.NE.Role, lostHoldFull)
	default:
		h.held = append(h.held, it)
	}
}

// messageOf is what the store keeps of c. TS 32.423 A.1 names the
// network element at each end of a message, and a socket that listens
// on every interface reports its own end as 0.0.0.0 or ::, which names
// no host, so each end is the address of its host (sip.Capture.Ends).
// The instance that took the message finds its own end now: the
// instance that writes the file may run on another host.
func messageOf(c sip.Capture, iface trace.Interface) message {
	source, destination := c.Ends()
	return message{Sent: c.Sent, Transport: c.Transport, Source: source, Destination: destination,
		Interface: iface, Time: c.Time.UTC(), Raw: c.Wire}
}

// open opens the hold of the Call-ID of k for the request k, unless a
// copy of it came already. With maxHolds requests open, it opens none:
// the messages of the Call-ID go to the queue as they come, and the
// request still comes from Begin, but a message that comes before
// Begin has started the recording misses it.
//
// SIMPLIFIED: TS 32.421 5.1. At depth Maximum the trace takes every
// signalling message of the traced user whole, and a copy of a request
// that the client sent again is one. Such a copy is not recorded: the
// server transaction of the first takes it in, so it never reaches the
// role, and a request without a To tag reaches a recording only through
// the role, which alone can tell whom it is for.
func (r *Recorder) open(k requestKey) {
	r.holds.mu.Lock()
	defer r.holds.mu.Unlock()
	now := time.Now()
	if r.holds.seen.has(k, now, r.t.retransmissions) {
		return
	}
	r.holds.seen.add(k, now)
	if r.holds.requests >= maxHolds {
		r.counted.holdsNotOpened.Inc(r.cfg.NE.Role)
		return
	}
	r.holds.requests++
	h := r.holds.byCall[k.callID]
	if h == nil {
		h = &hold{open: map[requestKey]bool{}}
		r.holds.byCall[k.callID] = h
	}
	h.open[k] = true
	time.AfterFunc(r.t.holdLimit, func() {
		r.holds.mu.Lock()
		defer r.holds.mu.Unlock()
		if r.closeLocked(k) {
			// The request never reached the role, and is not recorded.
			r.counted.lost(r.cfg.NE.Role, lostHoldExpired)
		}
	})
}

// closeLocked closes the hold of request k, with holds.mu held, and
// reports whether it was open. Once no request of the Call-ID holds it,
// the messages that waited go to the queue in the order they came.
func (r *Recorder) closeLocked(k requestKey) bool {
	h := r.holds.byCall[k.callID]
	if h == nil || !h.open[k] {
		return false
	}
	delete(h.open, k)
	r.holds.requests--
	if len(h.open) == 0 {
		delete(r.holds.byCall, k.callID)
		for _, it := range h.held {
			r.enqueue(it)
		}
	}
	return true
}

func (r *Recorder) enqueue(it item) {
	select {
	case r.queue <- it:
	default:
		r.counted.lost(r.cfg.NE.Role, lostQueueFull)
	}
}

// Begin takes a request without a To tag that the role received, other
// than ACK and CANCEL, with the public user identities that the role
// serves it for: none when the role answers before it knows them. The
// role calls it for every such request before it sends anything for
// it, whatever it then does with the request.
//
// Begin starts a Trace Recording Session for each Trace Session that
// traces one of served and that no recording of the guide of the
// Call-ID takes the request into, puts the request in the queue for
// the recordings that take it, and closes the hold that the request
// opened. It waits for the store, as the role may while it handles a
// request, and fails nothing: a recording that does not start is
// logged and counted.
func (r *Recorder) Begin(c sip.Capture, served []string) {
	ctx := context.Background()
	var queued []item
	if f, placed := factsOf(c); !placed {
		r.counted.lost(r.cfg.NE.Role, lostUnclassified)
	} else if g, ok := r.start(ctx, f, served); !ok {
		r.counted.lost(r.cfg.NE.Role, lostStore)
	} else if it := (item{facts: f, capture: c, fromRole: true}); g.belongs(f) && r.classify(ctx, &it) {
		if it.entries = r.taking(g, it.facts); len(it.entries) > 0 {
			queued = append(queued, it)
		}
	}
	r.holds.mu.Lock()
	defer r.holds.mu.Unlock()
	for _, it := range queued {
		r.enqueue(it)
	}
	r.closeLocked(keyOf(c.Message))
}

// start reads the guide of the Call-ID of f, starts the recordings that
// served call for, and returns the guide as it then is; false when the
// store failed.
func (r *Recorder) start(ctx context.Context, f facts, served []string) (guide, bool) {
	g, version, err := r.readGuide(ctx, f.callID)
	if err != nil {
		r.log.Warn("trace: the request is not recorded: the guide of its Call-ID could not be read",
			"call_id", f.callID, "error", err.Error())
		return guide{}, false
	}
	ok := true
	for _, s := range r.sessionsOf(ctx, served, &ok) {
		taken := slices.ContainsFunc(g.Entries, func(e entry) bool {
			return e.Recording.TraceReference == s.TraceReference && g.cseqTakes(e, f)
		})
		if taken {
			continue
		}
		if g, version, err = r.startRecording(ctx, s.TraceReference, f, g, version); err != nil {
			ok = false
		}
	}
	return g, ok
}

// classify has the role tell the interface of it, and gives it the
// message to store; false, and counted, when the role cannot tell.
func (r *Recorder) classify(ctx context.Context, it *item) bool {
	iface, ok := r.cfg.Interface(ctx, it.capture)
	if !ok {
		r.counted.lost(r.cfg.NE.Role, lostUnclassified)
		return false
	}
	it.iface, it.message = iface, messageOf(it.capture, iface)
	return true
}

// taking are the live recordings of g that take a message with f. One
// that has been exported would have taken it, so the message counts as
// lost.
func (r *Recorder) taking(g guide, f facts) []entry {
	var entries []entry
	for _, e := range g.Entries {
		switch {
		case !g.takes(e, f):
		case e.ExportedAt.IsZero():
			entries = append(entries, e)
		default:
			r.counted.lost(r.cfg.NE.Role, lostLate)
		}
	}
	return entries
}

// sessionsOf are the active Trace Sessions that trace the identities of
// served, each once. An identity is compared in the form of
// ims.CanonicalURI, in which a Trace Session keeps its target. A failure
// of the store is logged and clears ok.
//
// SIMPLIFIED: a Trace Session is not widened to the implicit
// registration set of its target. A request that the role serves for
// another identity of the same set, registered along with the target,
// starts no recording: the role names the identities that it uses for
// the request, and the recorder looks up those alone, which keeps every
// lookup to the keys of one request.
func (r *Recorder) sessionsOf(ctx context.Context, served []string, ok *bool) []trace.Session {
	var sessions []trace.Session
	for _, id := range served {
		identity, err := ims.CanonicalURI(id)
		if err != nil {
			continue
		}
		s, active, err := r.cfg.Sessions.SessionOf(ctx, identity)
		if err != nil {
			r.log.Warn("trace: the Trace Session of a served user could not be read; nothing is recorded for it",
				"identity", identity, "error", err.Error())
			*ok = false
			continue
		}
		if active && !slices.ContainsFunc(sessions, func(o trace.Session) bool { return o.TraceReference == s.TraceReference }) {
			sessions = append(sessions, s)
		}
	}
	return sessions
}

// startRecording starts a Trace Recording Session of the Trace Session
// ref with the request of f, and returns the guide of the Call-ID as it
// then is, with its version. It returns g as it was when the Trace
// Session starts no recording, and the failure of the store, after
// which g is as it was too.
//
// The writes come in this order: the Trace Recording Session Reference,
// the time index, the recording, the guide. An instance that stops
// before the guide leaves a recording that no message reaches, which the
// guard timer exports as nothing.
func (r *Recorder) startRecording(ctx context.Context, ref tracefile.TraceReference, f facts, g guide, version string) (guide, string, error) {
	reference, p, err := r.cfg.Sessions.NewTraceRecordingSession(ctx, ref)
	switch {
	case errors.Is(err, trace.ErrUsedUp):
		r.log.Warn("trace: no recording starts: the Trace Session has given out every Trace Recording Session Reference; a new trace job goes on",
			"trace_reference", ref.String(), "call_id", f.callID)
		r.counted.usedUp.Inc(r.cfg.NE.Role)
		return g, version, nil
	case errors.Is(err, trace.ErrNotFound), errors.Is(err, trace.ErrDeactivated):
		// Deactivated since SessionOf read it.
		return g, version, nil
	case err != nil:
		r.log.Warn("trace: no recording starts: the Trace Session could not be read", "trace_reference", ref.String(), "error", err.Error())
		return g, version, err
	}
	rec := recording{name: name{TraceReference: ref, Reference: reference}, CallID: f.callID,
		Method: f.cseq.Method, CSeq: f.cseq.Number, FromTag: f.fromTag, TraceCollectionEntityIPAddress: p.TraceCollectionEntityIPAddress,
		TraceDepth: p.TraceDepth, ListOfInterfaces: p.ListOfInterfaces, Started: f.time.UTC(), Guard: time.Now().Add(r.cfg.Guard).UTC()}
	fail := func(err error) (guide, string, error) {
		r.log.Warn("trace: the recording did not start: the store failed", "recording", rec.String(), "error", err.Error())
		return g, version, err
	}
	if err := r.c.WriteDue(ctx, exportIndex, rec.member(), rec.Guard); err != nil {
		return fail(err)
	}
	written, err := kvjson.CompareAndSwap(ctx, r.c, r.recordingKey(rec.name), "", rec, 0)
	if err != nil {
		return fail(err)
	}
	e := entry{Recording: rec, Version: written}
	for range maxAttempts {
		next := guide{Entries: append(slices.Clone(g.Entries), e)}
		v, err := r.writeGuide(ctx, f.callID, version, next)
		if err == nil {
			r.counted.started.Inc(r.cfg.NE.Role)
			r.log.Info("trace: recording started", "recording", rec.String(), "call_id", f.callID, "method", string(rec.Method))
			return next, v, nil
		}
		if !errors.Is(err, kvstore.ErrConflict) {
			return fail(err)
		}
		if g, version, err = r.readGuide(ctx, f.callID); err != nil {
			return fail(err)
		}
		lost := slices.ContainsFunc(g.Entries, func(o entry) bool {
			return o.Recording.TraceReference == ref && g.cseqTakes(o, f)
		})
		if lost {
			// Another instance started the same recording first, with the
			// same request or a copy of it. The reference given out here
			// is never used.
			err := r.c.Remove(ctx, r.recordingKey(rec.name))
			if err == nil {
				err = r.c.RemoveDue(ctx, exportIndex, rec.member())
			}
			if err != nil {
				r.log.Warn("trace: an unused recording stays in the store; its guard timer exports it as nothing",
					"recording", rec.String(), "error", err.Error())
			}
			return g, version, nil
		}
	}
	return fail(kvjson.ErrGaveUp)
}

// write is the writer: the one goroutine that stores the messages of
// this instance, in the order of the queue.
func (r *Recorder) write() {
	for {
		select {
		case it := <-r.queue:
			r.store(context.Background(), it)
		case <-r.stop:
			return
		}
	}
}

// store writes the message of it to each recording that takes it, and
// when it is a final response that ends a recording it belongs to, ends
// that recording.
func (r *Recorder) store(ctx context.Context, it item) {
	if it.fromRole {
		r.storeAll(ctx, it.callID, it.entries, it.message)
		return
	}
	g, _, err := r.readGuide(ctx, it.callID)
	if err != nil {
		r.counted.lost(r.cfg.NE.Role, lostStore)
		return
	}
	if !g.belongs(it.facts) {
		return
	}
	var ending []entry
	for _, e := range g.Entries {
		if e.EndsAt.IsZero() && e.ExportedAt.IsZero() && g.belongsTo(e, it.facts) && ends(e.Recording, it.facts) {
			ending = append(ending, e)
		}
	}
	if r.classify(ctx, &it) {
		r.storeAll(ctx, it.callID, r.taking(g, it.facts), it.message)
	}
	for _, e := range ending {
		r.end(ctx, it.callID, e.Recording.name)
	}
}

// storeAll reads the guide again once it has written m. An instance may
// have begun to export a recording since the guide was read, and read
// its messages before this one came: a recording that the guide no
// longer holds alive did not get m, which takes its element and its
// message out again, and counts as lost. One that the guide still holds
// alive was marked exported, if at all, after m was written, and so the
// export reads m.
func (r *Recorder) storeAll(ctx context.Context, callID string, entries []entry, m message) {
	if len(entries) == 0 {
		return
	}
	m.Raw = zeroKeys(m.Raw)
	type written struct {
		name    name
		element string
	}
	var done []written
	for _, e := range entries {
		element, err := r.storeIn(ctx, e, m)
		if err != nil {
			r.counted.lost(r.cfg.NE.Role, lostStore)
			continue
		}
		done = append(done, written{e.Recording.name, element})
	}
	if len(done) == 0 {
		return
	}
	g, _, err := r.readGuide(ctx, callID)
	for _, w := range done {
		if i := g.index(w.name); err != nil || (i >= 0 && g.Entries[i].ExportedAt.IsZero()) {
			r.counted.recorded.Inc(r.cfg.NE.Role)
			continue
		}
		r.counted.lost(r.cfg.NE.Role, lostLate)
		if err := r.c.Remove(ctx, r.messageKey(w.name, w.element)); err != nil {
			r.log.Warn("trace: a message that came after its recording was exported stays until its time to live", "recording", w.name.String(), "error", err.Error())
			continue
		}
		if err := r.c.RemoveFromIndex(ctx, r.messagesIndex(w.name), w.element); err != nil {
			r.log.Warn("trace: the element of a message that came after its recording was exported stays in its index", "recording", w.name.String(), "error", err.Error())
		}
	}
}

// storeIn writes m to the recording of e: the element of its index, and
// then the message. The first message also gives the recording the time
// that names its file, which only the write that finds the recording as
// it started can give it.
func (r *Recorder) storeIn(ctx context.Context, e entry, m message) (string, error) {
	n := e.Recording.name
	element := kvjson.Member(fmt.Sprintf("%020d", m.Time.UnixNano()), r.self, strconv.FormatUint(r.seq.Add(1), 10))
	if err := r.c.AddToIndex(ctx, r.messagesIndex(n), element); err != nil {
		return "", err
	}
	if err := kvjson.Write(ctx, r.c, r.messageKey(n, element), m, r.keep()); err != nil {
		return "", err
	}
	first := e.Recording
	first.FirstMessage = m.Time
	_, err := kvjson.CompareAndSwap(ctx, r.c, r.recordingKey(n), e.Version, first, 0)
	if err != nil && !errors.Is(err, kvstore.ErrConflict) {
		r.log.Warn("trace: the time of the first message of a recording was not written; the export writes it",
			"recording", n.String(), "error", err.Error())
	}
	return element, nil
}

// end ends the recording n of the Call-ID: it moves its export to its
// end, linger from now, and gives its entry in the guide that end. The
// time index comes first, so that an instance that stops in between
// leaves an export that comes on time; the export takes the entry out of
// the guide.
func (r *Recorder) end(ctx context.Context, callID string, n name) {
	endsAt := time.Now().Add(r.t.linger).UTC()
	if err := r.c.WriteDue(ctx, exportIndex, n.member(), endsAt); err != nil {
		r.log.Warn("trace: a recording that has ended stays to its guard timer: the store failed", "recording", n.String(), "error", err.Error())
		return
	}
	err := r.changeGuide(ctx, callID, func(g *guide) bool {
		i := g.index(n)
		if i < 0 || !g.Entries[i].EndsAt.IsZero() || !g.Entries[i].ExportedAt.IsZero() {
			return false
		}
		g.Entries[i].EndsAt = endsAt
		return true
	})
	if err != nil {
		r.log.Warn("trace: a recording that has ended takes messages until its export: the store failed", "recording", n.String(), "error", err.Error())
	}
}
