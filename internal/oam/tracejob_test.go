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
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// traceRequest is a request about a Trace Session that a node got.
type traceRequest struct {
	method, role string
	body         string
}

// tracedNode is a node that serves the real maintenance API, whose
// S-CSCF and P-CSCF roles keep real Trace Sessions in a store of their
// own, and that keeps each request about a Trace Session.
type tracedNode struct {
	*fakeNode
	sessions map[string]*trace.Sessions

	mu       sync.Mutex
	requests []traceRequest
	// refuse, when set, answers a request about a Trace Session with its
	// status instead of the node.
	refuse func(method, role string) int
}

func newTracedNode(t *testing.T, name string, roles ...string) *tracedNode {
	t.Helper()
	n := &tracedNode{fakeNode: &fakeNode{name: name, roles: roles, level: new(slog.LevelVar), settings: map[string]int{}},
		sessions: map[string]*trace.Sessions{}}
	var functions []maintenance.Function
	for _, r := range roles {
		f := maintenance.Function{Role: r, Users: func() int { return 0 }}
		if ne, ok := neType(r); ok {
			sessions := trace.New(kvstore.NewMemoryStore(nil), kvjson.Config{}, ne)
			n.sessions[r] = sessions
			f.TraceSessions = sessions
		}
		functions = append(functions, f)
	}
	node, err := maintenance.New(maintenance.Config{Node: name, Instance: name + "-0", LogLevel: n.level, Functions: functions,
		Configuration: func() any { return map[string]string{"node": name} }})
	if err != nil {
		t.Fatal(err)
	}
	n.node = node
	n.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.down.Load() {
			dropConnection(w)
			return
		}
		if role, ok := traceSessionRole(r.URL.Path); ok {
			body, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(strings.NewReader(string(body)))
			n.mu.Lock()
			n.requests = append(n.requests, traceRequest{method: r.Method, role: role, body: string(body)})
			refuse := n.refuse
			n.mu.Unlock()
			if refuse != nil {
				if status := refuse(r.Method, role); status != 0 {
					writeJSON(w, status, maintenance.ErrorBody{Error: "refused by the test"})
					return
				}
			}
		}
		node.Handler().ServeHTTP(w, r)
	}))
	t.Cleanup(n.server.Close)
	return n
}

// traceSessionRole is the role of a path of one Trace Session.
func traceSessionRole(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, maintenance.PathPrefix+"functions/")
	if !ok {
		return "", false
	}
	role, rest, _ := strings.Cut(rest, "/")
	return role, strings.HasPrefix(rest, "trace-sessions/")
}

func (n *tracedNode) setRefuse(refuse func(method, role string) int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.refuse = refuse
}

// sent is the requests of method that the node got since the call that
// returned from, and from for the next call.
func (n *tracedNode) sent(method string, from int) ([]traceRequest, int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	var got []traceRequest
	for _, r := range n.requests[from:] {
		if r.method == method {
			got = append(got, r)
		}
	}
	return got, len(n.requests)
}

// session is the Trace Session ref of role as the node holds it.
func (n *tracedNode) session(t *testing.T, role string, ref tracefile.TraceReference) (trace.Session, error) {
	t.Helper()
	return n.sessions[role].Session(context.Background(), ref)
}

const (
	tracedUser  = "sip:001010000000001@ims.mnc001.mcc001.3gppnetwork.org"
	tracedUser2 = "sip:001010000000002@ims.mnc001.mcc001.3gppnetwork.org"
	testTCE     = "http://192.0.2.80:8080"
)

func traceJobBody(identity string, extra ...string) string {
	return `{"trace_target": {"trace_target_type": "PUBLIC_ID", "trace_target_value_list": ["` + identity + `"]},
		"trace_depth": "Maximum", "triggering_events": ["SIPSESSION_STANDALONETRANSACTION"],
		"job_type": "TRACE_ONLY", "trace_reporting_format": "FILE_BASED"` + strings.Join(extra, "") + `}`
}

// traceConfig is a Config with what the trace jobs need, the jobs in a
// file store of dir.
func traceConfig(t *testing.T, store TraceJobStore) Config {
	t.Helper()
	if store == nil {
		var err error
		if store, err = NewFileTraceJobStore(filepath.Join(t.TempDir(), "trace")); err != nil {
			t.Fatal(err)
		}
	}
	return Config{PLMN: PLMN{MCC: "001", MNC: "01"}, TCE: testTCE, TraceJobs: store}
}

func newTraceServer(t *testing.T, c Config, nodes ...*tracedNode) *testServer {
	t.Helper()
	for _, n := range nodes {
		c.Nodes = append(c.Nodes, n.endpoint())
	}
	return newTestServer(t, c)
}

func (ts *testServer) createJob(t *testing.T, body string) TraceJob {
	t.Helper()
	status, b := ts.call(t, "POST", "/oam/v1/trace-jobs", body)
	if status != http.StatusCreated {
		t.Fatalf("POST /oam/v1/trace-jobs = %d %s", status, b)
	}
	return decodeAs[TraceJob](t, b)
}

func (ts *testServer) jobAction(t *testing.T, ref tracefile.TraceReference, action string, want int) TraceJob {
	t.Helper()
	status, b := ts.call(t, "POST", "/oam/v1/trace-jobs/"+ref.String()+"/"+action, "")
	if status != want {
		t.Fatalf("POST %s %s = %d %s, want %d", ref, action, status, b, want)
	}
	return decodeAs[TraceJob](t, b)
}

// nodesOf is the node and role of each entry of the job.
func nodesOf(job TraceJob) []string {
	var got []string
	for _, n := range job.Nodes {
		got = append(got, n.Node+"/"+n.Role)
	}
	return got
}

// failedSteps is the node and role of each entry whose step of the
// request failed.
func failedSteps(job TraceJob, deactivation bool) []string {
	var got []string
	for _, n := range job.Nodes {
		step := n.Activation
		if deactivation {
			step = n.Deactivation
		}
		if !step.succeeded() {
			got = append(got, n.Node+"/"+n.Role)
		}
	}
	return got
}

func TestATraceJobGoesToEveryScscfAndPcscfAndToNoOtherRole(t *testing.T) {
	scscf1, scscf2 := newTracedNode(t, "scscf-1", "scscf"), newTracedNode(t, "scscf-2", "scscf")
	pcscf1 := newTracedNode(t, "pcscf-1", "pcscf")
	tce, hssNode := newTracedNode(t, "tce", "tce"), newTracedNode(t, "hss", "hss")
	history, err := NewFileChangeStore(filepath.Join(t.TempDir(), "history.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	c := traceConfig(t, nil)
	c.History = history
	ts := newTraceServer(t, c, hssNode, scscf1, pcscf1, tce, scscf2)

	job := ts.createJob(t, traceJobBody(tracedUser, `, "operator": "test-operator"`))
	want := []string{"scscf-1/scscf", "pcscf-1/pcscf", "scscf-2/scscf"}
	if got := nodesOf(job); !slices.Equal(got, want) || len(failedSteps(job, false)) != 0 {
		t.Fatalf("the job goes to %v, failed on %v; want %v, all activated", got, failedSteps(job, false), want)
	}
	if job.State != trace.Active || job.Operator != "test-operator" || !job.CreatedAt.Equal(testTime) ||
		job.TraceReference.MCC != "001" || job.TraceReference.MNC != "01" {
		t.Errorf("the job is %+v", job)
	}
	// The address of the TCE is the host of its URL in the configuration.
	if job.TraceCollectionEntityIPAddress != netip.MustParseAddr("192.0.2.80") {
		t.Errorf("trace_collection_entity_ip_address = %v, want the host of %s", job.TraceCollectionEntityIPAddress, testTCE)
	}
	for _, n := range []*tracedNode{scscf1, scscf2, pcscf1} {
		s, err := n.session(t, n.roles[0], job.TraceReference)
		if err != nil || s.State != trace.Active || s.TraceCollectionEntityIPAddress != job.TraceCollectionEntityIPAddress ||
			!slices.Equal(s.TraceTarget.TraceTargetValueList, []string{tracedUser}) {
			t.Errorf("%s holds %+v, %v", n.name, s, err)
		}
		if puts, _ := n.sent("PUT", 0); len(puts) != 1 {
			t.Errorf("%s got %d activations, want 1", n.name, len(puts))
		}
	}
	for _, n := range []*tracedNode{tce, hssNode} {
		if got, _ := n.sent("PUT", 0); len(got) != 0 {
			t.Errorf("%s, of role %v, got %v", n.name, n.roles, got)
		}
	}

	stored := decodeAs[TraceJob](t, mustCall(t, ts, "GET", "/oam/v1/trace-jobs/"+job.TraceReference.String(), 200))
	if !sameAs(t, stored, job) {
		t.Errorf("GET = %+v, want the job of the POST %+v", stored, job)
	}
	ts.jobAction(t, job.TraceReference, "deactivate", 200)
	// Neither the activation nor the deactivation is a configuration
	// change.
	n := 0
	if err := history.Scan(func(ChangeRecord) bool { n++; return true }); err != nil || n != 0 {
		t.Errorf("the history holds %d records, %v; want none", n, err)
	}
}

// TestATraceJobOfAnIPv6Host: the OAM takes an identity whose host is an
// IPv6 address and keeps it in canonical form, with the brackets of the
// host, and each node activates its Trace Session for that form.
func TestATraceJobOfAnIPv6Host(t *testing.T) {
	scscf, pcscf := newTracedNode(t, "scscf-1", "scscf"), newTracedNode(t, "pcscf-1", "pcscf")
	ts := newTraceServer(t, traceConfig(t, nil), scscf, pcscf)
	job := ts.createJob(t, traceJobBody("sip:001010000000001@[2001:DB8:0::1]:5060"))
	want := []string{"sip:001010000000001@[2001:db8::1]"}
	if !slices.Equal(job.TraceTarget.TraceTargetValueList, want) || len(failedSteps(job, false)) != 0 {
		t.Fatalf("the job traces %v, failed on %v; want %v, activated", job.TraceTarget.TraceTargetValueList, failedSteps(job, false), want)
	}
	for _, n := range []*tracedNode{scscf, pcscf} {
		s, err := n.session(t, n.roles[0], job.TraceReference)
		if err != nil || s.State != trace.Active || !slices.Equal(s.TraceTarget.TraceTargetValueList, want) {
			t.Errorf("%s holds %+v, %v", n.name, s, err)
		}
		if puts, _ := n.sent("PUT", 0); len(puts) != 1 {
			t.Errorf("%s got %d activations, want 1", n.name, len(puts))
		}
	}
	// The same subscriber written another way is the same target.
	if status, b := ts.call(t, "POST", "/oam/v1/trace-jobs", traceJobBody("sip:001010000000001@[2001:db8::0:1]")); status != http.StatusConflict {
		t.Errorf("a second job of the subscriber = %d %s, want 409", status, b)
	}
}

// mustCall sends a request and fails the test unless the status is want.
func mustCall(t *testing.T, ts *testServer, method, path string, want int) []byte {
	t.Helper()
	status, b := ts.call(t, method, path, "")
	if status != want {
		t.Fatalf("%s %s = %d %s, want %d", method, path, status, b, want)
	}
	return b
}

func sameAs(t *testing.T, a, b any) bool {
	t.Helper()
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

func TestAFailedNodeIsSentTheSameActivationAgainAlone(t *testing.T) {
	scscf := newTracedNode(t, "scscf-1", "scscf")
	pcscf1, pcscf2 := newTracedNode(t, "pcscf-1", "pcscf"), newTracedNode(t, "pcscf-2", "pcscf")
	pcscf2.setRefuse(func(method, _ string) int {
		if method == "PUT" {
			return http.StatusServiceUnavailable
		}
		return 0
	})
	ts := newTraceServer(t, traceConfig(t, nil), scscf, pcscf1, pcscf2)
	job := ts.createJob(t, traceJobBody(tracedUser))
	if got := failedSteps(job, false); !slices.Equal(got, []string{"pcscf-2/pcscf"}) {
		t.Fatalf("failed on %v, want pcscf-2 alone", got)
	}
	if e := job.Nodes[2].Activation.Error; e == nil || e.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("the activation of pcscf-2 = %+v, want the 503 of the node", job.Nodes[2].Activation)
	}
	// The other nodes keep what they answered.
	for _, n := range job.Nodes[:2] {
		if !n.Activation.succeeded() {
			t.Errorf("%s: %+v", n.Node, n.Activation)
		}
	}
	first, _ := pcscf1.sent("PUT", 0)
	_, fromScscf := scscf.sent("PUT", 0)
	_, fromPcscf1 := pcscf1.sent("PUT", 0)
	_, fromPcscf2 := pcscf2.sent("PUT", 0)

	pcscf2.setRefuse(nil)
	job = ts.jobAction(t, job.TraceReference, "resend", 200)
	if got := failedSteps(job, false); len(got) != 0 {
		t.Errorf("after the resend, failed on %v", got)
	}
	resent, fromPcscf2 := pcscf2.sent("PUT", fromPcscf2)
	if len(resent) != 1 || resent[0].body != first[0].body {
		t.Errorf("pcscf-2 got %v, want the activation that pcscf-1 got, %v", resent, first)
	}
	if got, _ := scscf.sent("PUT", fromScscf); len(got) != 0 {
		t.Errorf("scscf-1, which had answered, got %v", got)
	}
	if got, _ := pcscf1.sent("PUT", fromPcscf1); len(got) != 0 {
		t.Errorf("pcscf-1, which had answered, got %v", got)
	}
	if _, err := pcscf2.session(t, "pcscf", job.TraceReference); err != nil {
		t.Errorf("pcscf-2 holds no Trace Session: %v", err)
	}
	// With every node activated, a resend sends nothing.
	ts.jobAction(t, job.TraceReference, "resend", 200)
	for _, n := range []*tracedNode{scscf, pcscf1, pcscf2} {
		if got, _ := n.sent("PUT", map[*tracedNode]int{scscf: fromScscf, pcscf1: fromPcscf1, pcscf2: fromPcscf2}[n]); len(got) != 0 {
			t.Errorf("%s got %v after every node had answered", n.name, got)
		}
	}
}

func TestADeactivationKeepsTheJobAndGoesToTheNodesOfTheJob(t *testing.T) {
	scscf, pcscf := newTracedNode(t, "scscf-1", "scscf"), newTracedNode(t, "pcscf-1", "pcscf")
	later := newTracedNode(t, "pcscf-2", "pcscf")
	c := traceConfig(t, nil)
	ts := newTraceServer(t, c, scscf, pcscf)
	job := ts.createJob(t, traceJobBody(tracedUser))

	// Another instance, whose inventory has gained a node since, deactivates
	// the job on the nodes that the job went to.
	other := newTraceServer(t, c, scscf, pcscf, later)
	pcscf.setRefuse(func(method, _ string) int {
		if method == "DELETE" {
			return http.StatusInternalServerError
		}
		return 0
	})
	job = other.jobAction(t, job.TraceReference, "deactivate", 200)
	if job.State != trace.Deactivated || !job.DeactivatedAt.Equal(testTime) {
		t.Errorf("after the deactivation: %s at %v", job.State, job.DeactivatedAt)
	}
	if got := failedSteps(job, true); !slices.Equal(got, []string{"pcscf-1/pcscf"}) {
		t.Errorf("the deactivation failed on %v, want pcscf-1", got)
	}
	if s, err := scscf.session(t, "scscf", job.TraceReference); err != nil || s.State != trace.Deactivated {
		t.Errorf("scscf-1 holds %+v, %v", s, err)
	}
	for _, n := range []*tracedNode{scscf, pcscf} {
		if got, _ := n.sent("DELETE", 0); len(got) != 1 {
			t.Errorf("%s got %d deactivations, want 1", n.name, len(got))
		}
	}
	if got, _ := later.sent("DELETE", 0); len(got) != 0 {
		t.Errorf("pcscf-2, not a node of the job, got %v", got)
	}
	// The job stays, deactivated.
	if got := decodeAs[TraceJob](t, mustCall(t, ts, "GET", "/oam/v1/trace-jobs/"+job.TraceReference.String(), 200)); got.State != trace.Deactivated {
		t.Errorf("GET after the deactivation: %s", got.State)
	}

	// A deactivated job is sent no activation: the resend sends the
	// deactivation again to the node that failed it, and to no other.
	_, fromScscf := scscf.sent("", 0)
	_, fromPcscf := pcscf.sent("", 0)
	pcscf.setRefuse(nil)
	job = ts.jobAction(t, job.TraceReference, "resend", 200)
	if got := failedSteps(job, true); len(got) != 0 {
		t.Errorf("after the resend, the deactivation failed on %v", got)
	}
	if got, _ := pcscf.sent("DELETE", fromPcscf); len(got) != 1 {
		t.Errorf("pcscf-1 got %d deactivations at the resend, want 1", len(got))
	}
	if got, _ := scscf.sent("DELETE", fromScscf); len(got) != 0 {
		t.Errorf("scscf-1, which had deactivated the job, got %v", got)
	}
	for _, n := range []*tracedNode{scscf, pcscf, later} {
		if got, _ := n.sent("PUT", 0); len(got) > 1 {
			t.Errorf("%s got %d activations", n.name, len(got))
		}
	}
	if got, _ := scscf.sent("PUT", fromScscf); len(got) != 0 {
		t.Errorf("a deactivated job sent %v", got)
	}
	// Deactivating again is the same resend, and sends nothing now.
	ts.jobAction(t, job.TraceReference, "deactivate", 200)
	for _, n := range []*tracedNode{scscf, pcscf} {
		if got, _ := n.sent("DELETE", map[*tracedNode]int{scscf: fromScscf, pcscf: fromPcscf}[n]); len(got) > 1 {
			t.Errorf("%s got %v", n.name, got)
		}
	}
}

func TestASubscriberHasOneJobAtATime(t *testing.T) {
	scscf, pcscf := newTracedNode(t, "scscf-1", "scscf"), newTracedNode(t, "pcscf-1", "pcscf")
	ts := newTraceServer(t, traceConfig(t, nil), scscf, pcscf)
	first := ts.createJob(t, traceJobBody(tracedUser))
	// The same identity, another spelling of its host.
	status, b := ts.call(t, "POST", "/oam/v1/trace-jobs", traceJobBody(strings.Replace(tracedUser, "ims.mnc001", "IMS.MNC001", 1)))
	if status != http.StatusConflict || !strings.Contains(string(b), first.TraceReference.String()) {
		t.Errorf("a second job of the subscriber = %d %s, want 409 naming %s", status, b, first.TraceReference)
	}
	ts.createJob(t, traceJobBody(tracedUser2))

	// Until every node has deactivated the first job, the subscriber is
	// its own.
	pcscf.setRefuse(func(method, _ string) int {
		if method == "DELETE" {
			return http.StatusInternalServerError
		}
		return 0
	})
	ts.jobAction(t, first.TraceReference, "deactivate", 200)
	if status, b := ts.call(t, "POST", "/oam/v1/trace-jobs", traceJobBody(tracedUser)); status != http.StatusConflict {
		t.Errorf("a job of a subscriber whose job one node has not deactivated = %d %s, want 409", status, b)
	}
	pcscf.setRefuse(nil)
	ts.jobAction(t, first.TraceReference, "resend", 200)
	again := ts.createJob(t, traceJobBody(tracedUser))
	if again.TraceReference == first.TraceReference {
		t.Errorf("the new job has the Trace Reference of the old one, %s", first.TraceReference)
	}
}

func TestATraceJobRequestIsChecked(t *testing.T) {
	scscf, pcscf := newTracedNode(t, "scscf-1", "scscf"), newTracedNode(t, "pcscf-1", "pcscf")
	ts := newTraceServer(t, traceConfig(t, nil), scscf, pcscf)
	valid := traceJobBody(tracedUser)
	// 512 octets, the bound of trace.PublicIdentity. The canonical form
	// writes the IPv4-mapped host as [::ffff:192.0.2.1], one octet longer,
	// which the nodes would refuse as too long.
	longMapped := "sip:" + strings.Repeat("a", 490) + "@[::ffff:c000:201]"
	for _, tt := range []struct {
		name, old, new, wantErr string
	}{
		{"a canonical form longer than the bound", tracedUser, longMapped, "the nodes do not take"},
		{"a target of another type", `"PUBLIC_ID"`, `"IMSI"`, "trace_target_type"},
		{"two identities", `["` + tracedUser + `"]`, `["` + tracedUser + `", "` + tracedUser2 + `"]`, "a job traces one"},
		{"no identity", `["` + tracedUser + `"]`, `[]`, "a job traces one"},
		{"a real number", tracedUser, "tel:+81312345678", "test data"},
		{"a number of another PLMN", tracedUser, "sip:440101234567890@ims.mnc001.mcc001.3gppnetwork.org", "test data"},
		{"an identity with a parameter", tracedUser, tracedUser + ";transport=tcp", "URI parameters"},
		{"another depth", `"Maximum"`, `"Minimum"`, "trace_depth"},
		{"an interface of neither role", `"job_type"`, `"list_of_interfaces": ["Cx"], "job_type"`, "list_of_interfaces"},
		{"an interface twice", `"job_type"`, `"list_of_interfaces": ["Mw", "Mw"], "job_type"`, "twice"},
		{"no triggering event", `"triggering_events": ["SIPSESSION_STANDALONETRANSACTION"],`, "", "triggering_events"},
		{"another job type", `"TRACE_ONLY"`, `"IMMEDIATE_MDT_ONLY"`, "job_type"},
		{"another reporting format", `"FILE_BASED"`, `"STREAMING"`, "trace_reporting_format"},
		{"a Trace Reference", `"job_type"`, `"trace_reference": "00F110000001", "job_type"`, "trace_reference"},
		{"an address of the TCE", `"job_type"`, `"trace_collection_entity_ip_address": "192.0.2.99", "job_type"`, "trace_collection_entity_ip_address"},
		{"a state", `"job_type"`, `"state": "ACTIVE", "job_type"`, "state"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := strings.Replace(valid, tt.old, tt.new, 1)
			if body == valid {
				t.Fatalf("the edit %q did not apply", tt.old)
			}
			status, b := ts.call(t, "POST", "/oam/v1/trace-jobs", body)
			if status != http.StatusBadRequest || !strings.Contains(string(b), tt.wantErr) {
				t.Errorf("= %d %s, want 400 naming %s", status, b, tt.wantErr)
			}
		})
	}
	for _, n := range []*tracedNode{scscf, pcscf} {
		if got, _ := n.sent("PUT", 0); len(got) != 0 {
			t.Errorf("%s got %v for requests that the OAM refused", n.name, got)
		}
	}
	if got := decodeAs[TraceJobList](t, mustCall(t, ts, "GET", "/oam/v1/trace-jobs", 200)); len(got.TraceJobs) != 0 {
		t.Errorf("refused requests left %v", got.TraceJobs)
	}
	// A subscriber of a refused request has no job.
	ts.createJob(t, valid)
}

func TestTheAttributesOfAJobDoNotChange(t *testing.T) {
	ts := newTraceServer(t, traceConfig(t, nil), newTracedNode(t, "scscf-1", "scscf"))
	job := ts.createJob(t, traceJobBody(tracedUser))
	path := "/oam/v1/trace-jobs/" + job.TraceReference.String()
	for _, method := range []string{"PUT", "PATCH"} {
		if status, b := ts.call(t, method, path, traceJobBody(tracedUser2)); status != http.StatusMethodNotAllowed {
			t.Errorf("%s of a job = %d %s, want 405", method, status, b)
		}
	}
	if got := decodeAs[TraceJob](t, mustCall(t, ts, "GET", path, 200)); !sameAs(t, got, job) {
		t.Errorf("the job is %+v, want %+v", got, job)
	}
}

func TestEachRoleRecordsTheInterfacesOfTheJobThatItHas(t *testing.T) {
	for _, tt := range []struct {
		list  string
		nodes []string
		// sent is the list_of_interfaces that each node got.
		sent map[string][]trace.Interface
	}{
		{"", []string{"scscf-1/scscf", "pcscf-1/pcscf"}, map[string][]trace.Interface{"scscf-1": nil, "pcscf-1": nil}},
		{`["Gm"]`, []string{"pcscf-1/pcscf"}, map[string][]trace.Interface{"pcscf-1": {trace.Gm}}},
		{`["Mi", "Mw"]`, []string{"scscf-1/scscf", "pcscf-1/pcscf"}, map[string][]trace.Interface{"scscf-1": {trace.Mi, trace.Mw}, "pcscf-1": {trace.Mw}}},
		{`["Mr"]`, []string{"scscf-1/scscf"}, map[string][]trace.Interface{"scscf-1": {trace.Mr}}},
	} {
		t.Run(tt.list, func(t *testing.T) {
			scscf, pcscf := newTracedNode(t, "scscf-1", "scscf"), newTracedNode(t, "pcscf-1", "pcscf")
			ts := newTraceServer(t, traceConfig(t, nil), scscf, pcscf)
			extra := ""
			if tt.list != "" {
				extra = `, "list_of_interfaces": ` + tt.list
			}
			job := ts.createJob(t, traceJobBody(tracedUser, extra))
			if got := nodesOf(job); !slices.Equal(got, tt.nodes) {
				t.Errorf("the job goes to %v, want %v", got, tt.nodes)
			}
			for _, n := range []*tracedNode{scscf, pcscf} {
				puts, _ := n.sent("PUT", 0)
				want, ok := tt.sent[n.name]
				if !ok {
					if len(puts) != 0 {
						t.Errorf("%s, which records none of the interfaces, got %v", n.name, puts)
					}
					continue
				}
				var p trace.Parameters
				if len(puts) != 1 || json.Unmarshal([]byte(puts[0].body), &p) != nil || !slices.Equal(p.ListOfInterfaces, want) {
					t.Errorf("%s got %v, want list_of_interfaces %q", n.name, puts, want)
				}
			}
		})
	}
	// A job whose interfaces no node of the inventory records is not made.
	ts := newTraceServer(t, traceConfig(t, nil), newTracedNode(t, "scscf-1", "scscf"))
	if status, b := ts.call(t, "POST", "/oam/v1/trace-jobs", traceJobBody(tracedUser, `, "list_of_interfaces": ["Gm"]`)); status != http.StatusServiceUnavailable {
		t.Errorf("a job of Gm without a P-CSCF = %d %s, want 503", status, b)
	}
}

func TestTheAddressOfTheTCEOfAJob(t *testing.T) {
	newServer := func(t *testing.T, tce string, lookup func(ctx context.Context, network, host string) ([]netip.Addr, error)) (*testServer, *tracedNode) {
		node := newTracedNode(t, "scscf-1", "scscf")
		c := traceConfig(t, nil)
		c.TCE, c.LookupNetIP, c.NodeTimeout = tce, lookup, 200*time.Millisecond
		return newTraceServer(t, c, node), node
	}
	t.Run("a name with several addresses", func(t *testing.T) {
		var asked []string
		ts, _ := newServer(t, "http://tce.example:8080", func(_ context.Context, network, host string) ([]netip.Addr, error) {
			asked = append(asked, network+" "+host)
			return []netip.Addr{netip.MustParseAddr("2001:db8::80"), netip.MustParseAddr("224.0.0.1"),
				netip.MustParseAddr("192.0.2.81"), netip.MustParseAddr("::ffff:192.0.2.80")}, nil
		})
		job := ts.createJob(t, traceJobBody(tracedUser))
		// The lowest that a node takes, IPv4 before IPv6: not the multicast
		// address, and the IPv4-mapped address as the IPv4 one.
		if job.TraceCollectionEntityIPAddress != netip.MustParseAddr("192.0.2.80") {
			t.Errorf("trace_collection_entity_ip_address = %v, want 192.0.2.80", job.TraceCollectionEntityIPAddress)
		}
		if !slices.Equal(asked, []string{"ip tce.example"}) {
			t.Errorf("the OAM asked %v", asked)
		}
	})
	t.Run("an IPv6 address", func(t *testing.T) {
		ts, node := newServer(t, "http://[2001:db8::80]:8080", nil)
		job := ts.createJob(t, traceJobBody(tracedUser))
		if s, err := node.session(t, "scscf", job.TraceReference); err != nil || s.TraceCollectionEntityIPAddress != netip.MustParseAddr("2001:db8::80") {
			t.Errorf("the node holds %+v, %v", s, err)
		}
	})
	for _, tt := range []struct {
		name   string
		lookup func(ctx context.Context, network, host string) ([]netip.Addr, error)
	}{
		{"a name that does not resolve", func(context.Context, string, string) ([]netip.Addr, error) {
			return nil, errors.New("no such host")
		}},
		{"a name of no address that a node takes", func(context.Context, string, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("0.0.0.0"), netip.MustParseAddr("ff02::1")}, nil
		}},
		{"a lookup that does not end", func(ctx context.Context, _, _ string) ([]netip.Addr, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ts, node := newServer(t, "http://tce.example:8080", tt.lookup)
			start := time.Now()
			if status, b := ts.call(t, "POST", "/oam/v1/trace-jobs", traceJobBody(tracedUser)); status != http.StatusBadGateway {
				t.Errorf("= %d %s, want 502", status, b)
			}
			if d := time.Since(start); d > 5*time.Second {
				t.Errorf("the request took %v, with a lookup bounded to 200ms", d)
			}
			if got, _ := node.sent("PUT", 0); len(got) != 0 {
				t.Errorf("the node got %v", got)
			}
			if list := decodeAs[TraceJobList](t, mustCall(t, ts, "GET", "/oam/v1/trace-jobs", 200)); len(list.TraceJobs) != 0 {
				t.Errorf("a job was left: %v", list.TraceJobs)
			}
			if _, _, err := ts.oam.traceJobs.TraceTarget(context.Background(), tracedUser); !errors.Is(err, ErrNotFound) {
				t.Errorf("the subscriber was claimed: %v", err)
			}
		})
	}
}

func TestNewChecksThePLMNAndTheTCE(t *testing.T) {
	for _, tt := range []struct {
		name    string
		plmn    PLMN
		tce     string
		wantErr string
	}{
		{"an MCC of two digits", PLMN{MCC: "01", MNC: "01"}, testTCE, "MCC"},
		{"an MNC of one digit", PLMN{MCC: "001", MNC: "1"}, testTCE, "MNC"},
		{"an MNC of zeros", PLMN{MCC: "001", MNC: "00"}, testTCE, "positive integer"},
		{"a TCE that is no URL", PLMN{MCC: "001", MNC: "01"}, "tce:8080", "not an http"},
		{"a TCE at a multicast address", PLMN{MCC: "001", MNC: "01"}, "http://224.0.0.1:8080", "multicast"},
		{"a TCE at the unspecified address", PLMN{MCC: "001", MNC: "01"}, "http://[::]:8080", "unspecified"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New(Config{Name: "oam", Nodes: []Endpoint{{Name: "scscf-1", Roles: []string{"scscf"}, URL: "http://scscf-1:8085"}},
				PLMN: tt.plmn, TCE: tt.tce})
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("New = %v, want an error naming %s", err, tt.wantErr)
			}
		})
	}
}

func TestWithoutAStoreAPLMNOrATCEThereAreNoTraceJobs(t *testing.T) {
	ref := tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 0, 1}}.String()
	for _, tt := range []struct {
		name  string
		strip func(*Config)
	}{
		{"no store", func(c *Config) { c.TraceJobs = nil }},
		{"no PLMN", func(c *Config) { c.PLMN = PLMN{} }},
		{"no TCE", func(c *Config) { c.TCE = "" }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := traceConfig(t, nil)
			tt.strip(&c)
			node := newTracedNode(t, "scscf-1", "scscf")
			ts := newTraceServer(t, c, node)
			for _, r := range []struct{ method, path, body string }{
				{"POST", "/oam/v1/trace-jobs", traceJobBody(tracedUser)},
				{"GET", "/oam/v1/trace-jobs", ""},
				{"GET", "/oam/v1/trace-jobs/" + ref, ""},
				{"POST", "/oam/v1/trace-jobs/" + ref + "/deactivate", ""},
				{"POST", "/oam/v1/trace-jobs/" + ref + "/resend", ""},
			} {
				if status, b := ts.call(t, r.method, r.path, r.body); status != http.StatusServiceUnavailable {
					t.Errorf("%s %s = %d %s, want 503", r.method, r.path, status, b)
				}
			}
			if got, _ := node.sent("PUT", 0); len(got) != 0 {
				t.Errorf("the node got %v", got)
			}
		})
	}
}

func TestTheJobsAreListedAPageAtATime(t *testing.T) {
	ts := newTraceServer(t, traceConfig(t, nil), newTracedNode(t, "scscf-1", "scscf"))
	var refs []string
	for i := range 3 {
		refs = append(refs, ts.createJob(t, traceJobBody(fmt.Sprintf("sip:00101000000000%d@ims.mnc001.mcc001.3gppnetwork.org", i+1))).TraceReference.String())
	}
	slices.Sort(refs)
	page := decodeAs[TraceJobList](t, mustCall(t, ts, "GET", "/oam/v1/trace-jobs?limit=2", 200))
	if got := jobRefs(page.TraceJobs); !slices.Equal(got, refs[:2]) || page.Next != refs[1] {
		t.Errorf("the first page = %v, next %q; want %v, next %s", got, page.Next, refs[:2], refs[1])
	}
	page = decodeAs[TraceJobList](t, mustCall(t, ts, "GET", "/oam/v1/trace-jobs?limit=2&after="+page.Next, 200))
	if got := jobRefs(page.TraceJobs); !slices.Equal(got, refs[2:]) || page.Next != "" {
		t.Errorf("the second page = %v, next %q; want %v and no next", got, page.Next, refs[2:])
	}
	for _, q := range []string{"limit=0", "limit=1001", "after=00f110000001", "page=2"} {
		mustCall(t, ts, "GET", "/oam/v1/trace-jobs?"+q, http.StatusBadRequest)
	}
	mustCall(t, ts, "GET", "/oam/v1/trace-jobs/00F11000000", http.StatusBadRequest)
	mustCall(t, ts, "GET", "/oam/v1/trace-jobs/00F110FFFFFF", http.StatusNotFound)
	mustCall(t, ts, "POST", "/oam/v1/trace-jobs/00F110FFFFFF/deactivate", http.StatusNotFound)
	mustCall(t, ts, "POST", "/oam/v1/trace-jobs/00F110FFFFFF/resend", http.StatusNotFound)
}

func jobRefs(jobs []TraceJob) []string {
	var refs []string
	for _, j := range jobs {
		refs = append(refs, j.TraceReference.String())
	}
	return refs
}

// counter is a Trace ID of each call: 1, 2, 3 and so on, as two instances
// that pick the same Trace IDs in the same order would.
func counter() func() [3]byte {
	var n atomic.Uint32
	return func() [3]byte {
		v := n.Add(1)
		return [3]byte{byte(v >> 16), byte(v >> 8), byte(v)}
	}
}

func TestTwoInstancesHandOutATraceReferenceOnce(t *testing.T) {
	scscf := newTracedNode(t, "scscf-1", "scscf")
	c := traceConfig(t, nil)
	a, b := c, c
	a.TraceID, b.TraceID = counter(), counter()
	tsA, tsB := newTraceServer(t, a, scscf), newTraceServer(t, b, scscf)
	first := tsA.createJob(t, traceJobBody(tracedUser))
	// b picks the Trace ID of a's job first, finds it taken, and picks
	// another.
	second := tsB.createJob(t, traceJobBody(tracedUser2))
	if first.TraceReference == second.TraceReference {
		t.Fatalf("both jobs have %s", first.TraceReference)
	}
	if got, _ := tsA.call(t, "GET", "/oam/v1/trace-jobs/"+first.TraceReference.String(), ""); got != 200 {
		t.Fatal(got)
	}
	if got := decodeAs[TraceJob](t, mustCall(t, tsB, "GET", "/oam/v1/trace-jobs/"+first.TraceReference.String(), 200)); got.target() != tracedUser {
		t.Errorf("the job of %s traces %s, want the first subscriber", first.TraceReference, got.target())
	}

	// At once, on both, for subscribers of their own.
	const jobs = 8
	var mu sync.Mutex
	made := map[tracefile.TraceReference]string{}
	var wg sync.WaitGroup
	for i := range jobs {
		ts := tsA
		if i%2 == 1 {
			ts = tsB
		}
		identity := fmt.Sprintf("sip:0010100000001%02d@ims.mnc001.mcc001.3gppnetwork.org", i)
		wg.Go(func() {
			status, b := ts.call(t, "POST", "/oam/v1/trace-jobs", traceJobBody(identity))
			if status != http.StatusCreated {
				t.Errorf("POST for %s = %d %s", identity, status, b)
				return
			}
			job := decodeAs[TraceJob](t, b)
			mu.Lock()
			defer mu.Unlock()
			if other, ok := made[job.TraceReference]; ok {
				t.Errorf("%s handed out for %s and for %s", job.TraceReference, other, identity)
			}
			made[job.TraceReference] = identity
		})
	}
	wg.Wait()
	for ref, identity := range made {
		job, _, err := tsA.oam.traceJobs.TraceJob(context.Background(), ref)
		if err != nil || job.target() != identity {
			t.Errorf("the job of %s traces %q, %v; want %s", ref, job.target(), err, identity)
		}
	}
}

func TestTwoInstancesMakeOneJobForASubscriber(t *testing.T) {
	scscf, pcscf := newTracedNode(t, "scscf-1", "scscf"), newTracedNode(t, "pcscf-1", "pcscf")
	c := traceConfig(t, nil)
	tsA, tsB := newTraceServer(t, c, scscf, pcscf), newTraceServer(t, c, scscf, pcscf)
	var created, refused atomic.Int32
	var wg sync.WaitGroup
	for i := range 8 {
		ts := tsA
		if i%2 == 1 {
			ts = tsB
		}
		wg.Go(func() {
			status, b := ts.call(t, "POST", "/oam/v1/trace-jobs", traceJobBody(tracedUser))
			switch status {
			case http.StatusCreated:
				created.Add(1)
			case http.StatusConflict:
				refused.Add(1)
			default:
				t.Errorf("POST = %d %s", status, b)
			}
		})
	}
	wg.Wait()
	if created.Load() != 1 || refused.Load() != 7 {
		t.Errorf("%d made and %d refused, want 1 and 7", created.Load(), refused.Load())
	}
	// Only the job that was made was activated.
	for _, n := range []*tracedNode{scscf, pcscf} {
		if got, _ := n.sent("PUT", 0); len(got) != 1 {
			t.Errorf("%s got %d activations, want 1", n.name, len(got))
		}
	}
	if list := decodeAs[TraceJobList](t, mustCall(t, tsB, "GET", "/oam/v1/trace-jobs", 200)); len(list.TraceJobs) != 1 {
		t.Errorf("%d jobs listed, want 1", len(list.TraceJobs))
	}
}

// TestAnOAMThatStoppedWhileItMadeAJobLeavesAWayOut writes to the store
// what an instance that stopped between two steps of making a job
// leaves, and makes the next job of the subscriber.
func TestAnOAMThatStoppedWhileItMadeAJobLeavesAWayOut(t *testing.T) {
	ctx := context.Background()
	job := func(id byte) TraceJob {
		p, err := checkTraceJobRequest(decodeAs[TraceJobRequest](t, []byte(traceJobBody(tracedUser))))
		if err != nil {
			t.Fatal(err)
		}
		p.TraceCollectionEntityIPAddress = netip.MustParseAddr("192.0.2.80")
		return TraceJob{TraceReference: tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 0, id}},
			State: trace.Active, Parameters: p, CreatedAt: testTime,
			Nodes: []TraceJobNode{{Node: "scscf-1", Role: "scscf", URL: "http://scscf-1:8085"}},
			Claim: fmt.Sprintf("claim-%d", id)}
	}
	setUp := func(t *testing.T) (*testServer, *tracedNode, TraceJobStore) {
		node := newTracedNode(t, "scscf-1", "scscf")
		c := traceConfig(t, nil)
		return newTraceServer(t, c, node), node, c.TraceJobs
	}
	claim := func(t *testing.T, store TraceJobStore, id byte) {
		t.Helper()
		j := job(id)
		if _, err := store.PutTraceTarget(ctx, tracedUser, TraceTarget{TraceReference: j.TraceReference, Claim: j.Claim}, ""); err != nil {
			t.Fatal(err)
		}
	}
	put := func(t *testing.T, store TraceJobStore, j TraceJob) {
		t.Helper()
		if _, err := store.PutTraceJob(ctx, j, ""); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("after the subscriber was claimed", func(t *testing.T) {
		ts, _, store := setUp(t)
		claim(t, store, 1)
		// The claim names no job, and the next job takes it over.
		made := ts.createJob(t, traceJobBody(tracedUser))
		if held, _, _ := store.TraceTarget(ctx, tracedUser); held.TraceReference != made.TraceReference {
			t.Errorf("the subscriber is held by %s, want the new job %s", held.TraceReference, made.TraceReference)
		}
	})
	t.Run("after the job was written", func(t *testing.T) {
		ts, node, store := setUp(t)
		claim(t, store, 1)
		put(t, store, job(1))
		ref := job(1).TraceReference
		if status, b := ts.call(t, "POST", "/oam/v1/trace-jobs", traceJobBody(tracedUser)); status != http.StatusConflict {
			t.Errorf("another job = %d %s, want 409", status, b)
		}
		// The resend activates the job that no node has answered.
		resent := ts.jobAction(t, ref, "resend", 200)
		if got := failedSteps(resent, false); len(got) != 0 {
			t.Errorf("after the resend, failed on %v", got)
		}
		if s, err := node.session(t, "scscf", ref); err != nil || s.State != trace.Active {
			t.Errorf("the node holds %+v, %v", s, err)
		}
		// Deactivated on every node, the job frees the subscriber.
		ts.jobAction(t, ref, "deactivate", 200)
		ts.createJob(t, traceJobBody(tracedUser))
	})
	t.Run("after every node deactivated the job", func(t *testing.T) {
		ts, _, store := setUp(t)
		claim(t, store, 1)
		done := job(1)
		done.State, done.DeactivatedAt = trace.Deactivated, testTime
		done.Nodes[0].Activation, done.Nodes[0].Deactivation = &TraceJobStep{At: testTime}, &TraceJobStep{At: testTime}
		put(t, store, done)
		ts.createJob(t, traceJobBody(tracedUser))
	})
	t.Run("a job whose subscriber another job took", func(t *testing.T) {
		ts, node, store := setUp(t)
		put(t, store, job(1))
		claim(t, store, 2)
		put(t, store, job(2))
		if status, b := ts.call(t, "POST", "/oam/v1/trace-jobs/"+job(1).TraceReference.String()+"/resend", ""); status != http.StatusConflict {
			t.Errorf("the resend = %d %s, want 409", status, b)
		}
		if got, _ := node.sent("PUT", 0); len(got) != 0 {
			t.Errorf("the node got %v", got)
		}
		// Its deactivation leaves the subscriber to the other job.
		ts.jobAction(t, job(1).TraceReference, "deactivate", 200)
		if held, _, _ := store.TraceTarget(ctx, tracedUser); held.TraceReference != job(2).TraceReference {
			t.Errorf("the subscriber is held by %s, want %s", held.TraceReference, job(2).TraceReference)
		}
	})
}

// TestAJobThatLosesItsSubscriberWhileItIsMadeIsNotActivated: another
// instance takes the claim over between the claim and the write of the
// job, having found no job, as the claim of an instance that stopped.
func TestAJobThatLosesItsSubscriberWhileItIsMadeIsNotActivated(t *testing.T) {
	node := newTracedNode(t, "scscf-1", "scscf")
	c := traceConfig(t, nil)
	inner := c.TraceJobs
	var takeOver sync.Once
	c.TraceJobs = beforeJobWrite{TraceJobStore: inner, hook: func() {
		takeOver.Do(func() {
			_, version, err := inner.TraceTarget(context.Background(), tracedUser)
			if err != nil {
				t.Error(err)
				return
			}
			other := tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0xff, 0xff, 0xff}}
			if _, err := inner.PutTraceTarget(context.Background(), tracedUser, TraceTarget{TraceReference: other}, version); err != nil {
				t.Error(err)
			}
		})
	}}
	ts := newTraceServer(t, c, node)
	if status, b := ts.call(t, "POST", "/oam/v1/trace-jobs", traceJobBody(tracedUser)); status != http.StatusConflict {
		t.Errorf("= %d %s, want 409", status, b)
	}
	if got, _ := node.sent("PUT", 0); len(got) != 0 {
		t.Errorf("the node got %v", got)
	}
	if list := decodeAs[TraceJobList](t, mustCall(t, ts, "GET", "/oam/v1/trace-jobs", 200)); len(list.TraceJobs) != 0 {
		t.Errorf("the job that lost its subscriber stays: %v", list.TraceJobs)
	}
}

// beforeJobWrite calls hook before each write of a new job.
type beforeJobWrite struct {
	TraceJobStore
	hook func()
}

func (s beforeJobWrite) PutTraceJob(ctx context.Context, job TraceJob, version string) (string, error) {
	if version == "" {
		s.hook()
	}
	return s.TraceJobStore.PutTraceJob(ctx, job, version)
}

// TestADeactivationThatSucceededStays: one instance deactivates the job,
// and the node holds the request; meanwhile another instance resends the
// deactivation, which the node takes. The answer to the first, which
// comes later and failed, does not undo the one that succeeded.
func TestADeactivationThatSucceededStays(t *testing.T) {
	pcscf := newTracedNode(t, "pcscf-1", "pcscf")
	c := traceConfig(t, nil)
	c.NodeTimeout = 300 * time.Millisecond
	tsA, tsB := newTraceServer(t, c, pcscf), newTraceServer(t, c, pcscf)
	job := tsA.createJob(t, traceJobBody(tracedUser))

	held := make(chan struct{})
	var deletes atomic.Int32
	pcscf.setRefuse(func(method, _ string) int {
		if method == "DELETE" && deletes.Add(1) == 1 {
			<-held
			return http.StatusServiceUnavailable
		}
		return 0
	})
	done := make(chan TraceJob)
	go func() {
		status, b := tsA.call(t, "POST", "/oam/v1/trace-jobs/"+job.TraceReference.String()+"/deactivate", "")
		if status != http.StatusOK {
			t.Errorf("the deactivation = %d %s", status, b)
		}
		done <- decodeAs[TraceJob](t, b)
	}()
	waitUntil(t, "the first deactivation reaches the node", func() bool { return deletes.Load() == 1 })
	waitUntil(t, "the job is deactivated", func() bool {
		got, _, err := tsB.oam.traceJobs.TraceJob(context.Background(), job.TraceReference)
		return err == nil && got.State == trace.Deactivated
	})
	resent := tsB.jobAction(t, job.TraceReference, "resend", 200)
	if !resent.deactivated() {
		t.Fatalf("the resend left %+v", resent.Nodes)
	}
	close(held)
	late := <-done
	if !late.deactivated() || late.Nodes[0].Deactivation.Error != nil {
		t.Errorf("after the late failure, the deactivation of the node is %+v", late.Nodes[0].Deactivation)
	}
	if _, _, err := tsA.oam.traceJobs.TraceTarget(context.Background(), tracedUser); !errors.Is(err, ErrNotFound) {
		t.Errorf("the subscriber is still held: %v", err)
	}
}

// waitUntil polls cond until it holds, and fails the test after 10s.
func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("still waiting after 10s: %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestTheOAMMakesNoJobThatANodeRefuses drives a spread of public user
// identities through the check of the OAM and, for each that the OAM
// takes, through the activation of a real Trace Session of the S-CSCF
// and of the P-CSCF with the parameters that the OAM would send. An
// identity that the OAM takes and a node refuses would make a job that
// no node ever activates.
func TestTheOAMMakesNoJobThatANodeRefuses(t *testing.T) {
	schemes := []string{"sip:", "SIP:", "sips:", "tel:"}
	users := []string{"001010000000001", "+12025550101", "alice", "Alice", "a%3Ab", "a%2Bb", "%41lice", "a;b", "a:pw", "", "+81312345678"}
	hosts := []string{"ims.mnc001.mcc001.3gppnetwork.org", "IMS.Example", "192.0.2.1", "192.0.2.1:5060", "[2001:db8::1]",
		"[2001:db8::1]:5060", "[::ffff:192.0.2.1]", "host.example;transport=tcp", "host.example?x=y", "host.example:5060"}
	var identities []string
	for _, scheme := range schemes {
		if scheme == "tel:" {
			for _, n := range []string{"+12025550101", "+1-202-555-0101", "+1.202.555.0101", "+12025550101;phone-context=x", "+81312345678", "2025550101", "+1202555010a"} {
				identities = append(identities, scheme+n)
			}
			continue
		}
		for _, user := range users {
			for _, host := range hosts {
				identities = append(identities, scheme+user+"@"+host)
			}
		}
	}
	ref := tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 0, 1}}
	var taken, refused int
	sawIPv6Taken := false
	for _, identity := range identities {
		req := decodeAs[TraceJobRequest](t, []byte(traceJobBody("x")))
		req.TraceTarget.TraceTargetValueList = []string{identity}
		p, err := checkTraceJobRequest(req)
		if err != nil {
			refused++
			continue
		}
		taken++
		sawIPv6Taken = sawIPv6Taken || strings.Contains(identity, "[2001:db8::1]")
		p.TraceCollectionEntityIPAddress = netip.MustParseAddr("192.0.2.80")
		job := TraceJob{TraceReference: ref, Parameters: p}
		for _, ne := range tracedRoles {
			sessions := trace.New(kvstore.NewMemoryStore(nil), kvjson.Config{}, ne)
			s, _, err := sessions.Activate(context.Background(), ref, job.parametersOf(ne.Role))
			if err != nil {
				t.Errorf("the OAM takes %q as %q, which the %s refuses: %v", identity, job.target(), ne.Name, err)
				continue
			}
			if got := s.TraceTarget.TraceTargetValueList[0]; got != job.target() {
				t.Errorf("the OAM keeps %q as %q and the %s as %q", identity, job.target(), ne.Name, got)
			}
		}
	}
	if taken == 0 || refused == 0 || !sawIPv6Taken {
		t.Errorf("of %d identities the OAM took %d and refused %d, and an IPv6 host was taken: %v", len(identities), taken, refused, sawIPv6Taken)
	}
}

// TestAListWithoutALimitHoldsEveryJobOfAPage: without limit, a page holds
// up to 1000 jobs.
func TestAListWithoutALimitHoldsEveryJobOfAPage(t *testing.T) {
	ts := newTraceServer(t, traceConfig(t, nil), newTracedNode(t, "scscf-1", "scscf"))
	for i := range 3 {
		ts.createJob(t, traceJobBody(fmt.Sprintf("sip:00101000000000%d@ims.mnc001.mcc001.3gppnetwork.org", i+1)))
	}
	if page := decodeAs[TraceJobList](t, mustCall(t, ts, "GET", "/oam/v1/trace-jobs", 200)); len(page.TraceJobs) != 3 || page.Next != "" {
		t.Errorf("a page without a limit = %d jobs, next %q; want 3 and no next", len(page.TraceJobs), page.Next)
	}
}

// TestADeactivationAgainKeepsItsTime: the time of the deactivation is that
// of the first; deactivating again later does not move it.
func TestADeactivationAgainKeepsItsTime(t *testing.T) {
	var mu sync.Mutex
	now := testTime
	c := traceConfig(t, nil)
	c.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	ts := newTraceServer(t, c, newTracedNode(t, "scscf-1", "scscf"))
	job := ts.createJob(t, traceJobBody(tracedUser))
	mu.Lock()
	now = now.Add(time.Minute)
	first := now
	mu.Unlock()
	ts.jobAction(t, job.TraceReference, "deactivate", 200)
	mu.Lock()
	now = now.Add(time.Hour)
	mu.Unlock()
	if got := ts.jobAction(t, job.TraceReference, "deactivate", 200); !got.DeactivatedAt.Equal(first) {
		t.Errorf("deactivated_at = %v after the second deactivation, want the first, %v", got.DeactivatedAt, first)
	}
}

// TestAClaimThatLosesARoundTriesAgain: another instance claims the
// subscriber between the read and the write of a claim, for a job that it
// never writes. The claim reads again, finds that claim holds nothing,
// and takes it over.
func TestAClaimThatLosesARoundTriesAgain(t *testing.T) {
	node := newTracedNode(t, "scscf-1", "scscf")
	c := traceConfig(t, nil)
	inner := c.TraceJobs
	var once sync.Once
	c.TraceJobs = beforeTargetWrite{TraceJobStore: inner, hook: func() {
		once.Do(func() {
			other := tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0xff, 0xff, 0xfe}}
			if _, err := inner.PutTraceTarget(context.Background(), tracedUser, TraceTarget{TraceReference: other}, ""); err != nil {
				t.Error(err)
			}
		})
	}}
	ts := newTraceServer(t, c, node)
	job := ts.createJob(t, traceJobBody(tracedUser))
	if held, _, err := inner.TraceTarget(context.Background(), tracedUser); err != nil || held.TraceReference != job.TraceReference {
		t.Errorf("the subscriber is held by %+v, %v; want the new job %s", held, err, job.TraceReference)
	}
}

// beforeTargetWrite calls hook before each write of a trace target.
type beforeTargetWrite struct {
	TraceJobStore
	hook func()
}

func (s beforeTargetWrite) PutTraceTarget(ctx context.Context, identity string, target TraceTarget, version string) (string, error) {
	s.hook()
	return s.TraceJobStore.PutTraceTarget(ctx, identity, target, version)
}

// TestTheOperatorOfAJobIsBounded: a name of the operator of up to 256
// characters, which the job keeps, and none longer.
func TestTheOperatorOfAJobIsBounded(t *testing.T) {
	ts := newTraceServer(t, traceConfig(t, nil), newTracedNode(t, "scscf-1", "scscf"))
	long := strings.Repeat("ä", maxOperator)
	job := ts.createJob(t, traceJobBody(tracedUser, `, "operator": "`+long+`"`))
	if job.Operator != long {
		t.Errorf("the job keeps the operator %q", job.Operator)
	}
	path := "/oam/v1/trace-jobs/" + job.TraceReference.String()
	for _, r := range []struct{ method, path, body string }{
		{"POST", "/oam/v1/trace-jobs", traceJobBody(tracedUser2, `, "operator": "`+long+`x"`)},
		{"POST", path + "/resend", `{"operator": "` + long + `x"}`},
		{"POST", path + "/deactivate", `{"operator": "` + long + `x"}`},
	} {
		if status, b := ts.call(t, r.method, r.path, r.body); status != http.StatusBadRequest || !strings.Contains(string(b), "operator") {
			t.Errorf("%s %s with an operator of %d characters = %d %s, want 400", r.method, r.path, maxOperator+1, status, b)
		}
	}
	if got := decodeAs[TraceJob](t, mustCall(t, ts, "GET", path, 200)); got.State != trace.Active {
		t.Errorf("the refused deactivation deactivated the job: %s", got.State)
	}
}
