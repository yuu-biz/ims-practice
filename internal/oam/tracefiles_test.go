package oam

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/tce"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// testTCEServer is the API of a real TCE, whose directory a test puts
// trace files in as the TCE stores what comes over FTP, with a count of
// the requests that reach it.
type testTCEServer struct {
	dir      string
	server   *httptest.Server
	requests atomic.Int32
	// answer, when set, answers instead of the TCE.
	answer atomic.Pointer[func(http.ResponseWriter, *http.Request)]
}

func newTestTCE(t *testing.T) *testTCEServer {
	t.Helper()
	ts := &testTCEServer{dir: t.TempDir()}
	store, err := tce.New(ts.dir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	h := store.Handler()
	ts.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ts.requests.Add(1)
		if a := ts.answer.Load(); a != nil {
			(*a)(w, r)
			return
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.server.Close)
	return ts
}

func (ts *testTCEServer) setAnswer(a func(http.ResponseWriter, *http.Request)) { ts.answer.Store(&a) }

const traceRegister = "REGISTER sip:ims.mnc001.mcc001.3gppnetwork.org SIP/2.0\r\n" +
	"Via: SIP/2.0/UDP 192.0.2.10:5060;branch=z9hG4bK-r1\r\n" +
	"Max-Forwards: 70\r\n" +
	"To: <sip:001010000000001@ims.mnc001.mcc001.3gppnetwork.org>\r\n" +
	"From: <sip:001010000000001@ims.mnc001.mcc001.3gppnetwork.org>;tag=r1\r\n" +
	"Call-ID: trace-register-1\r\n" +
	"CSeq: 1 REGISTER\r\n" +
	"Content-Length: 0\r\n\r\n"

// putFile stores a trace file of one REGISTER that pcscf-1 recorded for
// ref in the directory of the TCE, and returns its name and content.
func (ts *testTCEServer) putFile(t *testing.T, ref tracefile.TraceReference, session uint16) (string, []byte) {
	t.Helper()
	start := time.Date(2026, 12, 3, 10, 15, 0, 0, time.UTC)
	body, err := tracefile.Encode(tracefile.File{SenderType: "PCSCF", BeginTime: start,
		Session: tracefile.TraceRecordingSession{Reference: session, Start: start, TraceReference: ref,
			Messages: []tracefile.Message{{Interface: "Gm", Time: start.Add(250 * time.Millisecond),
				Initiator: tracefile.Endpoint{Address: "192.0.2.10:5060", Type: "UE"},
				Target:    tracefile.Endpoint{Address: "192.0.2.20:5060", Type: "PCSCF"},
				Raw:       []byte(traceRegister)}}}})
	if err != nil {
		t.Fatal(err)
	}
	name := tracefile.Name{Start: start, SenderType: "PCSCF", SenderName: "pcscf-1", TraceReference: ref,
		TraceRecordingSessionReference: session}.String()
	dir := filepath.Join(ts.dir, ref.String())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
		t.Fatal(err)
	}
	return name, body
}

// newFileServer is an OAM with a P-CSCF that takes Trace Sessions and a
// real TCE.
func newFileServer(t *testing.T) (*testServer, *testTCEServer, *tracedNode) {
	t.Helper()
	tceServer := newTestTCE(t)
	pcscf := newTracedNode(t, "pcscf-1", "pcscf")
	c := traceConfig(t, nil)
	c.TCE, c.NodeTimeout = tceServer.server.URL, 300*time.Millisecond
	return newTraceServer(t, c, pcscf), tceServer, pcscf
}

func TestTheFilesOfAJobComeFromTheTCE(t *testing.T) {
	ts, tceServer, _ := newFileServer(t)
	job := ts.createJob(t, traceJobBody(tracedUser))
	jobPath := "/oam/v1/trace-jobs/" + job.TraceReference.String()
	// Before a node has sent a file, the list is empty.
	if list := decodeAs[tce.FileList](t, mustCall(t, ts, "GET", jobPath+"/files", 200)); len(list.Files) != 0 {
		t.Errorf("the files before any was sent: %+v", list)
	}
	name, body := tceServer.putFile(t, job.TraceReference, 0x1f)
	other := ts.createJob(t, traceJobBody(tracedUser2))
	tceServer.putFile(t, other.TraceReference, 1)

	list := decodeAs[tce.FileList](t, mustCall(t, ts, "GET", jobPath+"/files", 200))
	if len(list.Files) != 1 || list.Files[0].FileName != name || list.Files[0].TraceReference != job.TraceReference.String() ||
		list.Files[0].Size != int64(len(body)) {
		t.Fatalf("the files of the job: %+v, want %s alone", list, name)
	}
	status, got := ts.call(t, "GET", jobPath+"/files/"+name, "")
	if status != 200 || string(got) != string(body) {
		t.Errorf("the file = %d %q, want the file as the TCE received it", status, got)
	}
	messages := decodeAs[tce.MessageList](t, mustCall(t, ts, "GET", jobPath+"/files/"+name+"/messages", 200))
	if len(messages.Messages) != 1 || messages.Messages[0].SIP != traceRegister || messages.Messages[0].Interface != "Gm" {
		t.Errorf("the messages: %+v", messages)
	}

	// A file that the TCE does not hold, and a name that it does not
	// take, are the TCE's 404 and 400.
	missing := strings.Replace(name, ".1F", ".20", 1)
	mustCall(t, ts, "GET", jobPath+"/files/"+missing, http.StatusNotFound)
	mustCall(t, ts, "GET", jobPath+"/files/"+missing+"/messages", http.StatusNotFound)
	mustCall(t, ts, "GET", jobPath+"/files/no-trace-file", http.StatusBadRequest)
	mustCall(t, ts, "GET", jobPath+"/files/no-trace-file/messages", http.StatusBadRequest)
	// A name is one segment of the path of the TCE too, even with a
	// slash in it.
	mustCall(t, ts, "GET", jobPath+"/files/"+job.TraceReference.String()+"%2F"+name, http.StatusBadRequest)
	// The file of another job is not one of this job's.
	otherName := strings.Replace(name, job.TraceReference.String(), other.TraceReference.String(), 1)
	otherName = strings.Replace(otherName, ".1F", ".1", 1)
	mustCall(t, ts, "GET", "/oam/v1/trace-jobs/"+other.TraceReference.String()+"/files/"+otherName, http.StatusOK)
	mustCall(t, ts, "GET", jobPath+"/files/"+otherName, http.StatusNotFound)

	// The OAM asks the TCE about no Trace Reference that has no job.
	before := tceServer.requests.Load()
	for _, path := range []string{"/files", "/files/" + name, "/files/" + name + "/messages"} {
		mustCall(t, ts, "GET", "/oam/v1/trace-jobs/00F110FFFFFF"+path, http.StatusNotFound)
	}
	if n := tceServer.requests.Load() - before; n != 0 {
		t.Errorf("the TCE got %d requests about a Trace Reference without a job", n)
	}
}

func TestATCEThatFailsIsA502(t *testing.T) {
	ts, tceServer, _ := newFileServer(t)
	job := ts.createJob(t, traceJobBody(tracedUser))
	name, _ := tceServer.putFile(t, job.TraceReference, 1)
	jobPath := "/oam/v1/trace-jobs/" + job.TraceReference.String()
	for _, tt := range []struct {
		name   string
		answer func(http.ResponseWriter, *http.Request)
	}{
		{"a failure of the TCE", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusInternalServerError, maintenance.ErrorBody{Error: "the directory is gone"})
		}},
		{"no answer", func(w http.ResponseWriter, _ *http.Request) { dropConnection(w) }},
		{"no answer in time", func(w http.ResponseWriter, r *http.Request) {
			// Long after the bound of the OAM, so that an unbounded call
			// fails the test on its time rather than hangs it.
			select {
			case <-r.Context().Done():
			case <-time.After(10 * time.Second):
			}
		}},
		{"a 404 to the list", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusNotFound, maintenance.ErrorBody{Error: "no such resource"})
		}},
		{"a list that is no JSON", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("<files/>"))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tceServer.setAnswer(tt.answer)
			start := time.Now()
			if status, b := ts.call(t, "GET", jobPath+"/files", ""); status != http.StatusBadGateway {
				t.Errorf("the list = %d %s, want 502", status, b)
			}
			if d := time.Since(start); d > 5*time.Second {
				t.Errorf("the list took %v, with calls bounded to 300ms", d)
			}
			if tt.name != "a 404 to the list" && tt.name != "a list that is no JSON" {
				mustCall(t, ts, "GET", jobPath+"/files/"+name, http.StatusBadGateway)
				mustCall(t, ts, "GET", jobPath+"/files/"+name+"/messages", http.StatusBadGateway)
			}
		})
	}
}

func TestRemoveATraceJob(t *testing.T) {
	ts, tceServer, pcscf := newFileServer(t)
	job := ts.createJob(t, traceJobBody(tracedUser))
	jobPath := "/oam/v1/trace-jobs/" + job.TraceReference.String()
	tceServer.putFile(t, job.TraceReference, 1)

	// Neither an active job, nor one that a node has not deactivated, is
	// removed: the node may still record for it.
	if status, b := ts.call(t, "DELETE", jobPath, ""); status != http.StatusConflict || !strings.Contains(string(b), "deactivate it first") {
		t.Errorf("the removal of an active job = %d %s, want 409", status, b)
	}
	pcscf.setRefuse(func(method, _ string) int {
		if method == "DELETE" {
			return http.StatusInternalServerError
		}
		return 0
	})
	ts.jobAction(t, job.TraceReference, "deactivate", 200)
	if status, b := ts.call(t, "DELETE", jobPath, ""); status != http.StatusConflict || !strings.Contains(string(b), "pcscf-1") {
		t.Errorf("the removal of a job that pcscf-1 has not deactivated = %d %s, want 409 naming the node", status, b)
	}
	pcscf.setRefuse(nil)
	ts.jobAction(t, job.TraceReference, "resend", 200)
	if n := tceServer.requests.Load(); n != 0 {
		t.Errorf("the TCE got %d requests before the removal", n)
	}

	// A TCE that fails leaves the job as it is.
	tceServer.setAnswer(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusInternalServerError, maintenance.ErrorBody{Error: "the directory is gone"})
	})
	mustCall(t, ts, "DELETE", jobPath, http.StatusBadGateway)
	mustCall(t, ts, "GET", jobPath, http.StatusOK)
	tceServer.answer.Store(nil)

	// An OAM that stopped after every node deactivated the job, and
	// before it freed the subscriber, left the trace target, which the
	// removal takes too.
	stored, _, err := ts.oam.traceJobs.TraceJob(context.Background(), job.TraceReference)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.oam.traceJobs.PutTraceTarget(context.Background(), tracedUser, TraceTarget{TraceReference: job.TraceReference, Claim: stored.Claim}, ""); err != nil {
		t.Fatal(err)
	}
	mustCall(t, ts, "DELETE", jobPath, http.StatusNoContent)
	mustCall(t, ts, "GET", jobPath, http.StatusNotFound)
	mustCall(t, ts, "GET", jobPath+"/files", http.StatusNotFound)
	if _, err := os.Stat(filepath.Join(tceServer.dir, job.TraceReference.String())); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the files of the job are still in the TCE: %v", err)
	}
	if _, _, err := ts.oam.traceJobs.TraceTarget(context.Background(), tracedUser); !errors.Is(err, ErrNotFound) {
		t.Errorf("the subscriber is still held: %v", err)
	}
	mustCall(t, ts, "DELETE", jobPath, http.StatusNotFound)
	if list := decodeAs[TraceJobList](t, mustCall(t, ts, "GET", "/oam/v1/trace-jobs", 200)); len(list.TraceJobs) != 0 {
		t.Errorf("the list after the removal: %+v", list.TraceJobs)
	}
	mustCall(t, ts, "DELETE", "/oam/v1/trace-jobs/00f110000001", http.StatusBadRequest)
}

// TestANodeOutOfTheInventoryCountsAsDeactivated: a P-CSCF of a job never
// answers its deactivation. Until the operator takes it out of the
// inventory it holds the subscriber, and the job cannot be removed; once
// another instance with an inventory without it, or without it as a
// P-CSCF, deactivates the job, the OAM sends it nothing, its deactivation
// counts as done, and the subscriber and the job are free. Back in the
// inventory, it is sent the deactivation again.
func TestANodeOutOfTheInventoryCountsAsDeactivated(t *testing.T) {
	tceServer := newTestTCE(t)
	scscf, pcscf := newTracedNode(t, "scscf-1", "scscf"), newTracedNode(t, "pcscf-1", "pcscf")
	c := traceConfig(t, nil)
	c.TCE = tceServer.server.URL
	ts := newTraceServer(t, c, scscf, pcscf)
	job := ts.createJob(t, traceJobBody(tracedUser))
	jobPath := "/oam/v1/trace-jobs/" + job.TraceReference.String()
	pcscf.stop()
	ts.jobAction(t, job.TraceReference, "deactivate", 200)
	// In the inventory and down, the node holds the subscriber.
	if status, b := ts.call(t, "POST", "/oam/v1/trace-jobs", traceJobBody(tracedUser)); status != http.StatusConflict {
		t.Errorf("a job of the subscriber while pcscf-1 is down = %d %s, want 409", status, b)
	}
	mustCall(t, ts, "DELETE", jobPath, http.StatusConflict)

	for _, inventory := range []struct {
		name  string
		nodes []Endpoint
	}{
		{"without the node", []Endpoint{scscf.endpoint()}},
		{"with the node in another role", []Endpoint{scscf.endpoint(), {Name: "pcscf-1", Roles: []string{"agw"}, URL: pcscf.server.URL}}},
	} {
		t.Run(inventory.name, func(t *testing.T) {
			ref := job.TraceReference
			if inventory.name != "without the node" {
				// A job of its own, deactivated on scscf-1 alone.
				pcscf.down.Store(false)
				ref = ts.createJob(t, traceJobBody(tracedUser2)).TraceReference
				pcscf.stop()
				ts.jobAction(t, ref, "deactivate", 200)
			}
			other := c
			other.Nodes = inventory.nodes
			later := newTestServer(t, other)
			_, from := pcscf.sent("", 0)
			got := later.jobAction(t, ref, "resend", 200)
			n := got.Nodes[1]
			if n.Node != "pcscf-1" || !n.Deactivation.NotInInventory || n.Deactivation.Error != nil || !got.deactivated() {
				t.Errorf("after the resend without pcscf-1: %+v, %+v", n, n.Deactivation)
			}
			if sent, _ := pcscf.sent("DELETE", from); len(sent) != 0 {
				t.Errorf("pcscf-1, out of the inventory, was sent %v", sent)
			}
			mustCall(t, later, "DELETE", "/oam/v1/trace-jobs/"+ref.String(), http.StatusNoContent)
		})
	}
	ts.createJob(t, traceJobBody(tracedUser))
}

// TestAnActiveJobSendsNothingToANodeOutOfTheInventory: the resend of an
// active job sends no activation to a node that the inventory no longer
// has, and shows the node as failed; back in the inventory, the node is
// sent the activation and the deactivation again.
func TestAnActiveJobSendsNothingToANodeOutOfTheInventory(t *testing.T) {
	scscf, pcscf := newTracedNode(t, "scscf-1", "scscf"), newTracedNode(t, "pcscf-1", "pcscf")
	c := traceConfig(t, nil)
	pcscf.setRefuse(func(method, _ string) int {
		if method == "PUT" {
			return http.StatusServiceUnavailable
		}
		return 0
	})
	ts := newTraceServer(t, c, scscf, pcscf)
	job := ts.createJob(t, traceJobBody(tracedUser))
	pcscf.setRefuse(nil)
	without := c
	without.Nodes = []Endpoint{scscf.endpoint()}
	later := newTestServer(t, without)
	_, from := pcscf.sent("", 0)
	got := later.jobAction(t, job.TraceReference, "resend", 200)
	if n := got.Nodes[1]; !n.Activation.NotInInventory || n.Activation.Error == nil {
		t.Errorf("the activation of pcscf-1 out of the inventory: %+v", n.Activation)
	}
	if sent, _ := pcscf.sent("PUT", from); len(sent) != 0 {
		t.Errorf("pcscf-1, out of the inventory, was sent %v", sent)
	}
	// Deactivated without pcscf-1, the job frees the subscriber; back in
	// the inventory, pcscf-1 is sent the deactivation.
	later.jobAction(t, job.TraceReference, "deactivate", 200)
	got = ts.jobAction(t, job.TraceReference, "resend", 200)
	if dels, _ := pcscf.sent("DELETE", from); len(dels) != 1 {
		t.Errorf("pcscf-1, back in the inventory, got %d deactivations, want 1", len(dels))
	}
	if n := got.Nodes[1]; n.Deactivation.NotInInventory || !n.Deactivation.succeeded() {
		t.Errorf("the deactivation of pcscf-1 back in the inventory: %+v", n.Deactivation)
	}
}

// TestTheAnswersOfTheTCEAreBounded: the OAM reads at most a bound of
// each answer of the TCE, and an answer beyond it is a 502, not one that
// it holds in memory whole. An answer at the bound passes.
func TestTheAnswersOfTheTCEAreBounded(t *testing.T) {
	ts, tceServer, _ := newFileServer(t)
	job := ts.createJob(t, traceJobBody(tracedUser))
	name, _ := tceServer.putFile(t, job.TraceReference, 1)
	jobPath := "/oam/v1/trace-jobs/" + job.TraceReference.String()
	// A message list of many messages, far longer than a short bound and
	// within the bound of the OAM.
	var many tce.MessageList
	for range 400 {
		many.Messages = append(many.Messages, tce.Message{Interface: "Gm", Name: "REGISTER", Time: time.Unix(0, 0).UTC(),
			Initiator: tce.Endpoint{Address: "192.0.2.10:5060"}, Target: tce.Endpoint{Address: "192.0.2.20:5060"}, SIP: traceRegister})
	}
	manyBody, err := json.Marshal(many)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, path string
		body       []byte
		want       int
	}{
		{"a file at the bound", "/files/" + name, []byte(strings.Repeat("x", tce.MaxFileSize)), http.StatusOK},
		{"a file beyond the bound", "/files/" + name, []byte(strings.Repeat("x", tce.MaxFileSize+1)), http.StatusBadGateway},
		{"many messages", "/files/" + name + "/messages", manyBody, http.StatusOK},
		{"messages beyond the bound", "/files/" + name + "/messages", []byte(strings.Repeat(" ", maxMessagesBody+1)), http.StatusBadGateway},
		{"a list beyond the bound", "/files", []byte(strings.Repeat(" ", maxFileListBody+1)), http.StatusBadGateway},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tceServer.setAnswer(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(tt.body)
			})
			status, b := ts.call(t, "GET", jobPath+tt.path, "")
			if status != tt.want {
				t.Errorf("= %d (%d octets), want %d", status, len(b), tt.want)
			}
			if status == http.StatusOK && len(b) < len(tt.body)-1 {
				t.Errorf("the answer is %d octets of %d", len(b), len(tt.body))
			}
		})
	}
}

// TestEverySegmentToTheTCEIsEscaped: a file name with a slash in it stays
// one segment of the path to the TCE, for the messages too.
func TestEverySegmentToTheTCEIsEscaped(t *testing.T) {
	ts, tceServer, _ := newFileServer(t)
	job := ts.createJob(t, traceJobBody(tracedUser))
	name, _ := tceServer.putFile(t, job.TraceReference, 1)
	jobPath := "/oam/v1/trace-jobs/" + job.TraceReference.String()
	for _, path := range []string{"/files/" + job.TraceReference.String() + "%2F" + name, "/files/" + job.TraceReference.String() + "%2F" + name + "/messages"} {
		if status, b := ts.call(t, "GET", jobPath+path, ""); status != http.StatusBadRequest {
			t.Errorf("GET %s = %d %s, want the 400 of the TCE for a name that is no file name", path, status, b)
		}
	}
}

// endless is a body that never ends, which counts what is read of it.
type endless struct{ read int64 }

func (e *endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	e.read += int64(len(p))
	return len(p), nil
}

// TestAnAnswerOfTheTCEIsReadToItsBoundAlone: of an answer that never
// ends, the OAM reads one octet past its bound and stops, so that the
// answer takes no more memory than the bound.
func TestAnAnswerOfTheTCEIsReadToItsBoundAlone(t *testing.T) {
	const limit = 1 << 10
	body := &endless{}
	if _, err := readBounded(&http.Response{Body: io.NopCloser(body)}, limit); !errors.Is(err, ErrUpstream) {
		t.Errorf("readBounded of an endless answer: %v, want ErrUpstream", err)
	}
	if body.read > limit+1 {
		t.Errorf("readBounded read %d octets for a bound of %d", body.read, limit)
	}
}

// TestTheOAMFollowsNoRedirectOfTheTCE: an answer of the TCE that sends
// the OAM elsewhere is a failure of the TCE, and the OAM does not go
// there.
func TestTheOAMFollowsNoRedirectOfTheTCE(t *testing.T) {
	ts, tceServer, _ := newFileServer(t)
	job := ts.createJob(t, traceJobBody(tracedUser))
	name, _ := tceServer.putFile(t, job.TraceReference, 1)
	var reached atomic.Int32
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"files": []}`))
	}))
	t.Cleanup(elsewhere.Close)
	tceServer.setAnswer(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+r.URL.Path, http.StatusFound)
	})
	jobPath := "/oam/v1/trace-jobs/" + job.TraceReference.String()
	for _, path := range []string{"/files", "/files/" + name, "/files/" + name + "/messages"} {
		mustCall(t, ts, "GET", jobPath+path, http.StatusBadGateway)
	}
	if n := reached.Load(); n != 0 {
		t.Errorf("the OAM followed %d redirects of the TCE", n)
	}
}

// TestAnActivationOnItsWayAfterTheDeactivationIsRefused: the activation of
// a job is held on its way to the P-CSCF, while another instance
// deactivates the job there, and may make a new job of the subscriber.
// The activation, when it comes, is refused by the node, which keeps the
// marker of the deactivation: the first Trace Session stays deactivated,
// and the second active. When the other instance has removed the first
// job too, its creation answers 409, as there is no job to answer with.
func TestAnActivationOnItsWayAfterTheDeactivationIsRefused(t *testing.T) {
	for _, tt := range []struct{ another, removed bool }{{false, false}, {true, false}, {true, true}} {
		another, removed := tt.another, tt.removed
		t.Run(fmt.Sprintf("another=%v,removed=%v", another, removed), func(t *testing.T) {
			tceServer := newTestTCE(t)
			pcscf := newTracedNode(t, "pcscf-1", "pcscf")
			c := traceConfig(t, nil)
			c.TCE = tceServer.server.URL
			a, b := newTraceServer(t, c, pcscf), newTraceServer(t, c, pcscf)
			held := make(chan struct{})
			var puts atomic.Int32
			pcscf.setRefuse(func(method, _ string) int {
				if method == "PUT" && puts.Add(1) == 1 {
					<-held
				}
				return 0
			})
			type answer struct {
				status int
				body   []byte
			}
			created := make(chan answer, 1)
			go func() {
				status, body := a.call(t, "POST", "/oam/v1/trace-jobs", traceJobBody(tracedUser))
				created <- answer{status, body}
			}()
			waitUntil(t, "the activation reaches the node", func() bool { return puts.Load() == 1 })
			list := decodeAs[TraceJobList](t, mustCall(t, b, "GET", "/oam/v1/trace-jobs", 200))
			if len(list.TraceJobs) != 1 {
				t.Fatalf("the jobs while the activation is on its way: %+v", list.TraceJobs)
			}
			first := list.TraceJobs[0].TraceReference
			b.jobAction(t, first, "deactivate", 200)
			if removed {
				mustCall(t, b, "DELETE", "/oam/v1/trace-jobs/"+first.String(), http.StatusNoContent)
			}
			var second TraceJob
			if another {
				second = b.createJob(t, traceJobBody(tracedUser))
			}
			close(held)
			got := <-created

			if s, err := pcscf.session(t, "pcscf", first); err != nil || s.State != trace.Deactivated {
				t.Errorf("the first Trace Session on the node: %+v, %v; want it deactivated", s, err)
			}
			if s, err := pcscf.session(t, "pcscf", second.TraceReference); another && (err != nil || s.State != trace.Active) {
				t.Errorf("the second Trace Session on the node: %+v, %v; want it active", s, err)
			}
			if removed {
				if got.status != http.StatusConflict || !strings.Contains(string(got.body), "removed") {
					t.Errorf("the creation of the removed job = %d %s, want 409", got.status, got.body)
				}
				return
			}
			job := decodeAs[TraceJob](t, got.body)
			if got.status != http.StatusCreated || job.State != trace.Deactivated ||
				job.Nodes[0].Activation.Error == nil || job.Nodes[0].Activation.Error.StatusCode != http.StatusConflict {
				t.Errorf("the creation = %d %+v, want 201 with the job deactivated and the 409 of the node", got.status, job.Nodes)
			}
		})
	}
}
