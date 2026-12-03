package recorder_test

import (
	"net"
	"sync"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/ftp"
	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// scripted is an FTP server whose STORs end in the replies of codes in
// turn, the last one for every STOR after them.
type scripted struct {
	mu    sync.Mutex
	codes []int
	stors int
}

func (s *scripted) server() *ftp.Server {
	return &ftp.Server{User: ftpUser, Password: ftpPassword, MaxFileSize: 1 << 22, Store: func(string, []byte) ftp.Reply {
		s.mu.Lock()
		defer s.mu.Unlock()
		code := s.codes[min(s.stors, len(s.codes)-1)]
		s.stors++
		return ftp.Reply{Code: code, Text: "Scripted reply."}
	}}
}

func (s *scripted) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stors
}

// message plays a MESSAGE of alice's UE and its 200, which is one
// recording, and one file.
func (w *world) message(t *testing.T, n *node) {
	t.Helper()
	c := newCall()
	m := c.request(t, sip.MESSAGE, 1, aliceUE, false)
	n.r.Begin(w.receive(n, aliceUE, m), []string{alice})
	w.send(n, scscfAt, m.Clone())
	w.receive(n, scscfAt, c.response(m, 200))
	w.send(n, aliceUE, c.response(m, 200))
}

// TestTheRepliesOfTheTCE: the first digit of the reply that ends the
// STOR decides (RFC 959 4.2). 226 is a file sent. A 4xx is sent again
// after a wait, at most five times in all, and the file is dropped
// then; a 5xx is never sent again. Each failure counts by the class of
// its reply, and a reply of another class than those counts apart. Whatever the end, the recording leaves nothing behind.
func TestTheRepliesOfTheTCE(t *testing.T) {
	for _, tt := range []struct {
		name  string
		codes []int
		// stors is how many STORs come, sent counts the 226, and failed
		// the 4xx and the 5xx.
		stors, sent, transient, permanent, unexpected int
	}{
		{"226", []int{226}, 1, 1, 0, 0, 0},
		{"451 and then 226", []int{451, 226}, 2, 1, 1, 0, 0},
		{"425 and 426 and then 226", []int{425, 426, 226}, 3, 1, 2, 0, 0},
		{"451 every time", []int{451}, 5, 0, 5, 0, 0},
		{"551", []int{551}, 1, 0, 0, 1, 0},
		{"552", []int{552}, 1, 0, 0, 1, 0},
		{"553", []int{553}, 1, 0, 0, 1, 0},
		// A reply of neither class, where 226 should come, is sent again
		// as a 4xx is, and counted apart.
		{"350 and then 226", []int{350, 226}, 2, 1, 0, 0, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, kvstore.NewMemoryStore(nil))
			s := &scripted{codes: tt.codes}
			w.ftpPort = serve(t, s.server())
			w.activate(t, aliceTrace, alice)
			n := w.node(t, "a", nil, w.timing)
			w.message(t, n)
			n.await(t, "ims_trace_file_sends_failed_total", `role="pcscf",reply="4xx"`, float64(tt.transient))
			n.await(t, "ims_trace_file_sends_failed_total", `role="pcscf",reply="5xx"`, float64(tt.permanent))
			n.await(t, "ims_trace_file_sends_failed_total", `role="pcscf",reply="unexpected"`, float64(tt.unexpected))
			n.await(t, "ims_trace_files_sent_total", `role="pcscf"`, float64(tt.sent))
			awaitGone(t, w, "0")
			if got := s.count(); got != tt.stors {
				t.Errorf("the TCE got %d STORs, want %d", got, tt.stors)
			}
		})
	}
}

// TestATCEThatDoesNotAnswer: a TCE that cannot be reached, or that
// does not send its greeting in time, gives no reply; the file is sent
// again, five times in all, and dropped.
func TestATCEThatDoesNotAnswer(t *testing.T) {
	closed := func(t *testing.T) uint16 {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := uint16(l.Addr().(*net.TCPAddr).Port)
		l.Close()
		return port
	}
	silent := func(t *testing.T) uint16 {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				t.Cleanup(func() { c.Close() })
			}
		}()
		return uint16(l.Addr().(*net.TCPAddr).Port)
	}
	for name, port := range map[string]func(*testing.T) uint16{"unreachable": closed, "silent": silent} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, kvstore.NewMemoryStore(nil))
			w.ftpPort = port(t)
			w.timing.FTPTimeout = 100 * time.Millisecond
			w.activate(t, aliceTrace, alice)
			n := w.node(t, "a", nil, w.timing)
			w.message(t, n)
			n.await(t, "ims_trace_file_sends_failed_total", `role="pcscf",reply="none"`, 5)
			awaitGone(t, w, "0")
			if got := n.count(t, "ims_trace_files_sent_total", `role="pcscf"`); got != 0 {
				t.Errorf("files sent = %v, want 0", got)
			}
		})
	}
}

// awaitGone waits until the recording reference of alice's Trace
// Session is out of the store, and checks that nothing of it is left.
func awaitGone(t *testing.T, w *world, reference string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for w.stored(t, w.keys().Key("trace-recording", aliceTrace.String(), reference)) {
		if time.Now().After(deadline) {
			t.Fatalf("recording %s is still in the store after 5s", reference)
		}
		time.Sleep(10 * time.Millisecond)
	}
	w.left(t, reference)
}

// TestASendEndsWithinItsClaim: a TCE that takes a connection and sends
// no greeting would hold each step of a send for the timeout of the
// step, longer than the claim of the export lasts. The send ends within
// the claim all the same, so no two sends of one file ever run at once,
// however often the export comes round.
func TestASendEndsWithinItsClaim(t *testing.T) {
	forEachBackend(t, func(t *testing.T, w *world) {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		var mu sync.Mutex
		open, most := 0, 0
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				mu.Lock()
				open++
				most = max(most, open)
				mu.Unlock()
				go func() {
					// The client closes the connection when it gives up.
					c.Read(make([]byte, 1))
					c.Close()
					mu.Lock()
					open--
					mu.Unlock()
				}()
			}
		}()
		w.ftpPort = uint16(l.Addr().(*net.TCPAddr).Port)
		w.timing.FTPTimeout = 5 * time.Second
		w.timing.Lease = 600 * time.Millisecond
		w.activate(t, aliceTrace, alice)
		n := w.node(t, "a", nil, w.timing)
		w.message(t, n)
		n.await(t, "ims_trace_file_sends_failed_total", `role="pcscf",reply="none"`, 5)
		awaitGone(t, w, "0")
		mu.Lock()
		defer mu.Unlock()
		if most != 1 {
			t.Errorf("%d sends of the file ran at once, want 1", most)
		}
	})
}
