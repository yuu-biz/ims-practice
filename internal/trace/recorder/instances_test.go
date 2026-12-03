package recorder_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/kvstore/storetest"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/trace/recorder"
)

// The tests in this file run two or three instances of the recorder on
// one store, as the instances of a P-CSCF share theirs. They read the
// keys that the package documentation names, to see what the instances
// leave in the store.

// keys are the keys of the items of the recorder of the P-CSCF in w.
func (w *world) keys() *kvjson.Client { return kvjson.New(w.kv, w.cfg, trace.PCSCF.Role) }

// stored reports whether the store holds key.
func (w *world) stored(t *testing.T, key string) bool {
	t.Helper()
	_, err := w.kv.Get(t.Context(), key)
	if err != nil && !errors.Is(err, kvstore.ErrNotFound) {
		t.Fatal(err)
	}
	return err == nil
}

// left checks that nothing of a recording is left in the store: no
// recording, no message, nothing due in the export index.
func (w *world) left(t *testing.T, recordings ...string) {
	t.Helper()
	keys := w.keys()
	for _, reference := range recordings {
		if w.stored(t, keys.Key("trace-recording", aliceTrace.String(), reference)) {
			t.Errorf("recording %s is still in the store", reference)
		}
		members, err := w.kv.MembersAfter(t.Context(), keys.Index("trace-messages:"+kvjson.Member(aliceTrace.String(), reference)), "", 10)
		if err != nil || len(members) != 0 {
			t.Errorf("the messages of recording %s are still indexed: %v, %v", reference, members, err)
		}
	}
	// Claiming what is due in two hours finds whatever the guard timer
	// of a recording left behind would export.
	due, err := w.kv.ClaimDue(t.Context(), keys.Index("trace-export"), time.Now().Add(2*time.Hour), time.Hour, 10)
	if err != nil || len(due) != 0 {
		t.Errorf("the export index holds %v, %v", due, err)
	}
}

// still is testTiming with no sweep that comes round within a test, for
// an instance that does not export.
func still() recorder.Timing {
	t := testTiming
	t.Sweep = time.Hour
	return t
}

// TestTwoInstancesStartOneRecording: two instances that start a
// recording with the same request at once, as when the client sent it
// again and the copy reached the other instance, give one recording; the
// one that lost takes its recording and its export out again. The call
// then goes on at both, and the BYE at the other instance ends the same
// recording, which is one file.
func TestTwoInstancesStartOneRecording(t *testing.T) {
	forEachBackend(t, func(t *testing.T, w *world) {
		w.activate(t, aliceTrace, alice)
		c := newCall()
		invite := c.request(t, sip.INVITE, 1, aliceUE, false)
		var b *node
		var atB sip.Capture
		// The writes of a start are the Trace Recording Session
		// Reference, the export, the recording and the guide; just before
		// a writes the guide, b starts the same recording, whole.
		raced := storetest.BeforeWrite(w.kv, 4, func() {
			atB = w.receive(b, aliceUE, invite.Clone())
			b.r.Begin(atB, []string{alice})
		})
		a := w.node(t, "a", raced, still())
		b = w.node(t, "b", nil, w.timing)
		atA := w.receive(a, aliceUE, invite)
		a.r.Begin(atA, []string{alice})
		if w.stored(t, w.keys().Key("trace-recording", aliceTrace.String(), "0")) {
			t.Error("the recording of the instance that lost is still in the store")
		}
		if !w.stored(t, w.keys().Key("trace-recording", aliceTrace.String(), "1")) {
			t.Fatal("the recording of the instance that won is not in the store")
		}
		want := []sip.Capture{atA, atB,
			w.send(a, scscfAt, invite.Clone()),
			w.receive(a, scscfAt, c.response(invite, 200)),
			w.send(a, aliceUE, c.response(invite, 200)),
		}
		ack := c.request(t, sip.ACK, 1, aliceUE, true)
		want = append(want, w.receive(b, aliceUE, ack), w.send(b, scscfAt, ack.Clone()))
		want = append(want, w.bye(t, b, c, 2)...)
		// The two instances' writers store in their own order; the file
		// is in the order of the wire.
		slices.SortFunc(want, func(a, b sip.Capture) int { return a.Time.Compare(b.Time) })
		f := w.files(t, aliceTrace, 1)[0]
		holds(t, f, want)
		if f.Session.Reference != 1 {
			t.Errorf("the file is of recording %04X, want 0001", f.Session.Reference)
		}
		if got := a.count(t, "ims_trace_recordings_started_total", `role="pcscf"`) + b.count(t, "ims_trace_recordings_started_total", `role="pcscf"`); got != 1 {
			t.Errorf("recordings started = %v, want 1", got)
		}
		b.await(t, "ims_trace_files_sent_total", `role="pcscf"`, 1)
		awaitGone(t, w, "1")
		w.left(t, "0")
	})
}

// crashing is a store that an instance reaches until stop says its
// process has died: from that operation on, every one fails.
type crashing struct {
	kvstore.Store
	mu      sync.Mutex
	crashed bool
	stop    func(op, key string) bool
}

var errCrashed = errors.New("the instance has crashed")

func (s *crashing) dead(op, key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.crashed = s.crashed || s.stop(op, key)
	return s.crashed
}

func (s *crashing) Get(ctx context.Context, key string) (kvstore.Item, error) {
	if s.dead("Get", key) {
		return kvstore.Item{}, errCrashed
	}
	return s.Store.Get(ctx, key)
}

func (s *crashing) Put(ctx context.Context, key string, v []byte, ttl time.Duration) (string, error) {
	if s.dead("Put", key) {
		return "", errCrashed
	}
	return s.Store.Put(ctx, key, v, ttl)
}

func (s *crashing) CompareAndSwap(ctx context.Context, key, version string, v []byte, ttl time.Duration) (string, error) {
	if s.dead("CompareAndSwap", key) {
		return "", errCrashed
	}
	return s.Store.CompareAndSwap(ctx, key, version, v, ttl)
}

func (s *crashing) Delete(ctx context.Context, key string) error {
	if s.dead("Delete", key) {
		return errCrashed
	}
	return s.Store.Delete(ctx, key)
}

func (s *crashing) CompareAndDelete(ctx context.Context, key, version string) error {
	if s.dead("CompareAndDelete", key) {
		return errCrashed
	}
	return s.Store.CompareAndDelete(ctx, key, version)
}

func (s *crashing) Schedule(ctx context.Context, index, member string, at time.Time) error {
	if s.dead("Schedule", index) {
		return errCrashed
	}
	return s.Store.Schedule(ctx, index, member, at)
}

func (s *crashing) Unschedule(ctx context.Context, index, member string) error {
	if s.dead("Unschedule", index) {
		return errCrashed
	}
	return s.Store.Unschedule(ctx, index, member)
}

func (s *crashing) ClaimDue(ctx context.Context, index string, now time.Time, lease time.Duration, limit int) ([]kvstore.Claim, error) {
	if s.dead("ClaimDue", index) {
		return nil, errCrashed
	}
	return s.Store.ClaimDue(ctx, index, now, lease, limit)
}

func (s *crashing) Done(ctx context.Context, c kvstore.Claim) error {
	if s.dead("Done", c.Index) {
		return errCrashed
	}
	return s.Store.Done(ctx, c)
}

func (s *crashing) AddToIndex(ctx context.Context, index, member string) error {
	if s.dead("AddToIndex", index) {
		return errCrashed
	}
	return s.Store.AddToIndex(ctx, index, member)
}

func (s *crashing) RemoveFromIndex(ctx context.Context, index, member string) error {
	if s.dead("RemoveFromIndex", index) {
		return errCrashed
	}
	return s.Store.RemoveFromIndex(ctx, index, member)
}

func (s *crashing) MembersAfter(ctx context.Context, index, after string, limit int) ([]string, error) {
	if s.dead("MembersAfter", index) {
		return nil, errCrashed
	}
	return s.Store.MembersAfter(ctx, index, after, limit)
}

// TestAnExportThatStoppedIsDoneAgain: an instance that stops in the
// middle of an export leaves the recording to another, which exports it
// again once the claim runs out. Stopped once the TCE has the file and
// before any message is removed, the export done again sends the same
// file, which the TCE takes as the one it has (226); stopped once a
// message is gone, it sends a file with one message fewer under the
// same name, which the TCE refuses (552) and keeps the first. Either
// way the TCE holds one file of every message, and the store nothing.
func TestAnExportThatStoppedIsDoneAgain(t *testing.T) {
	for _, tt := range []struct {
		name string
		// removed is how many messages the stopped instance removes.
		removed int
		reply   string
	}{
		{"before the first message is removed", 0, ""},
		{"after a message is removed", 1, `role="pcscf",reply="5xx"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			forEachBackend(t, func(t *testing.T, w *world) {
				w.activate(t, aliceTrace, alice)
				recording := w.node(t, "a", nil, still())
				c := newCall()
				message := c.request(t, sip.MESSAGE, 1, aliceUE, false)
				start := w.receive(recording, aliceUE, message)
				recording.r.Begin(start, []string{alice})
				want := []sip.Capture{start,
					w.send(recording, scscfAt, message.Clone()),
					w.receive(recording, scscfAt, c.response(message, 200)),
					w.send(recording, aliceUE, c.response(message, 200)),
				}
				removals := 0
				dying := &crashing{Store: w.kv, stop: func(op, key string) bool {
					if op == "Delete" && strings.Contains(key, ":trace-message:") {
						removals++
						return removals > tt.removed
					}
					return false
				}}
				stopped := w.node(t, "c", dying, w.timing)
				holds(t, w.files(t, aliceTrace, 1)[0], want)
				deadline := time.Now().Add(5 * time.Second)
				for !func() bool { dying.mu.Lock(); defer dying.mu.Unlock(); return dying.crashed }() {
					if time.Now().After(deadline) {
						t.Fatal("the instance that exports did not reach its stop within 5s")
					}
					time.Sleep(10 * time.Millisecond)
				}
				stopped.r.Close()
				again := w.node(t, "b", nil, w.timing)
				if tt.reply != "" {
					again.await(t, "ims_trace_file_sends_failed_total", tt.reply, 1)
				} else {
					again.await(t, "ims_trace_files_sent_total", `role="pcscf"`, 1)
				}
				awaitGone(t, w, "0")
				holds(t, w.files(t, aliceTrace, 1)[0], want)
			})
		})
	}
}

// TestTwoProcessesOfOneHostKeepTheirMessagesApart: two instances that
// run on one host, under one host name, may store a message each with
// the same time and the same count of their own; both stay in the
// recording.
func TestTwoProcessesOfOneHostKeepTheirMessagesApart(t *testing.T) {
	w := newWorld(t, kvstore.NewMemoryStore(nil))
	w.activate(t, aliceTrace, alice)
	a := w.node(t, "host", nil, w.timing)
	b := w.node(t, "host", nil, w.timing)
	c := newCall()
	m := c.request(t, sip.MESSAGE, 1, aliceUE, false)
	start := w.receive(a, aliceUE, m)
	a.r.Begin(start, []string{alice})
	a.await(t, "ims_trace_messages_recorded_total", `role="pcscf"`, 1)
	// The first message that b stores, at the time of the first one of a.
	same := sip.Capture{Transport: sip.UDP, Sent: true, Source: pcscfAt, Destination: scscfAt, Message: m.Clone(), Wire: m.Bytes(), Time: start.Time}
	b.r.Observer()(same)
	b.await(t, "ims_trace_messages_recorded_total", `role="pcscf"`, 1)
	ok := w.send(a, aliceUE, c.response(m, 200))
	// The two of the same time come in either order.
	f := w.files(t, aliceTrace, 1)[0]
	if got := f.Session.Messages; len(got) == 3 && !bytes.Equal(got[0].Raw, start.Wire) {
		f.Session.Messages[0], f.Session.Messages[1] = got[1], got[0]
	}
	holds(t, f, []sip.Capture{start, same, ok})
}
