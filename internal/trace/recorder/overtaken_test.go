package recorder_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// overtaking is the store of an instance whose writer is overtaken: just
// before the nth element that it adds to the index of the messages of a
// recording, overtake runs, the whole export of the recording by another
// instance.
type overtaking struct {
	kvstore.Store
	mu       sync.Mutex
	elements int
	nth      int
	overtake func()
}

func (s *overtaking) AddToIndex(ctx context.Context, index, member string) error {
	if strings.Contains(index, ":trace-messages:") {
		s.mu.Lock()
		s.elements++
		now := s.elements == s.nth
		s.mu.Unlock()
		if now {
			s.overtake()
		}
	}
	return s.Store.AddToIndex(ctx, index, member)
}

// TestAWriterThatTheExportOvertakesLeavesNothing: the writer of one
// instance reads the guide of a recording, and before it writes the
// message there, another instance exports the recording and cleans it
// up. The message is not in the file, so it counts as lost and not as
// recorded, and leaves nothing in the store; so does the message behind
// it, which finds the recording gone from the guide.
func TestAWriterThatTheExportOvertakesLeavesNothing(t *testing.T) {
	forEachBackend(t, func(t *testing.T, w *world) {
		w.activate(t, aliceTrace, alice)
		late := &overtaking{Store: w.kv, nth: 5}
		a := w.node(t, "a", late, still())
		late.overtake = func() {
			b := w.node(t, "b", nil, w.timing)
			b.await(t, "ims_trace_files_sent_total", `role="pcscf"`, 1)
			deadline := time.Now().Add(5 * time.Second)
			for w.stored(t, w.keys().Key("trace-recording", aliceTrace.String(), "0")) {
				if time.Now().After(deadline) {
					t.Error("the export did not clean the recording up within 5s")
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
		c := newCall()
		m := c.request(t, sip.MESSAGE, 1, aliceUE, false)
		start := w.receive(a, aliceUE, m)
		a.r.Begin(start, []string{alice})
		want := []sip.Capture{start,
			w.send(a, scscfAt, m.Clone()),
			w.receive(a, scscfAt, c.response(m, 200)),
			w.send(a, aliceUE, c.response(m, 200)),
		}
		// Two more copies of the 200, which the writer reaches once the
		// export has begun.
		w.send(a, aliceUE, c.response(m, 200))
		w.send(a, aliceUE, c.response(m, 200))
		a.await(t, "ims_trace_messages_lost_total", `role="pcscf",reason="late"`, 2)
		if got := a.count(t, "ims_trace_messages_recorded_total", `role="pcscf"`); got != float64(len(want)) {
			t.Errorf("messages recorded = %v, want %d", got, len(want))
		}
		holds(t, w.files(t, aliceTrace, 1)[0], want)
		w.left(t, "0")
	})
}
