package oam

import (
	"context"
	"errors"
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
	if _, err := ts.oam.traceJobs.PutTraceTarget(context.Background(), tracedUser, TraceTarget{TraceReference: job.TraceReference}, ""); err != nil {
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
