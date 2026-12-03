package scscf

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The tests of this file run two instances of one S-CSCF on one store,
// each behind a maintenance API of its own as each node of the role
// has, and call the API as the element manager does.

// maintenanceClient serves the maintenance API of the S-CSCF of h, and
// returns a client of it.
func maintenanceClient(t *testing.T, h *harness) *maintenance.Client {
	t.Helper()
	server := httptest.NewServer(maintained(t, h, func() bool { return true }).Handler())
	t.Cleanup(server.Close)
	return maintenance.NewClient(server.URL, server.Client())
}

// traceOf are the parameters of a Trace Session of the user of these
// tests on the S-CSCF.
func traceOf(interfaces ...trace.Interface) trace.Parameters {
	return trace.Parameters{
		TraceTarget:                    trace.Target{TraceTargetType: trace.PublicID, TraceTargetValueList: []string{impu}},
		TraceDepth:                     trace.Maximum,
		ListOfInterfaces:               interfaces,
		TriggeringEvents:               []trace.TriggeringEvent{trace.SIPSessionOrStandaloneTransaction},
		TraceCollectionEntityIPAddress: netip.MustParseAddr("192.0.2.80"),
		JobType:                        trace.TraceOnly,
		TraceReportingFormat:           trace.FileBased,
	}
}

// apiStatus is the status of the answer that err stands for, 0 for
// none.
func apiStatus(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		return 0
	}
	var apiErr *maintenance.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want an answer of the API", err)
	}
	return apiErr.StatusCode
}

// TestInstancesOfTheSCSCFShareTheirTraceSessions: a Trace Session that
// the element manager activates on one instance, the other instance
// reads, turns down a conflicting activation for, and, once the first
// has deactivated it, turns down a late activation for.
func TestInstancesOfTheSCSCFShareTheirTraceSessions(t *testing.T) {
	kv, cfg := kvstore.NewMemoryStore(nil), kvjson.Config{Prefix: "trace-test:"}
	h := newHarness(t, Config{TraceSessions: trace.New(kv, cfg, trace.SCSCF)})
	other := anotherInstanceWith(t, h, func(c *Config) { c.TraceSessions = trace.New(kv, cfg, trace.SCSCF) })
	first, second := maintenanceClient(t, h), maintenanceClient(t, other)
	ctx := t.Context()
	ref := tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0x00, 0x00, 0x01}}
	another := tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0x00, 0x00, 0x02}}

	s, created, err := first.ActivateTraceSession(ctx, role, ref, traceOf())
	if err != nil || !created {
		t.Fatalf("the activation at the first instance = %v, %v; want created", created, err)
	}
	if want := []trace.Interface{trace.Mw, trace.Mg, trace.Mr, trace.Mi}; !slices.Equal(s.ListOfInterfaces, want) {
		t.Errorf("the Trace Session records %v, want the interfaces of the S-CSCF %v", s.ListOfInterfaces, want)
	}
	if s, err := second.TraceSession(ctx, role, ref); err != nil || s.State != trace.Active {
		t.Errorf("the second instance reads %+v, %v; want ACTIVE", s, err)
	}
	if list, err := second.TraceSessions(ctx, role, maintenance.TraceSessionsQuery{}); err != nil || len(list.TraceSessions) != 1 || list.TraceSessions[0].TraceReference != ref {
		t.Errorf("the second instance lists %+v, %v; want %s", list, err, ref)
	}
	if _, _, err := second.ActivateTraceSession(ctx, role, ref, traceOf(trace.Mw)); apiStatus(t, err) != http.StatusConflict {
		t.Errorf("an activation with other parameters at the second instance = %v, want 409", err)
	}
	if _, _, err := second.ActivateTraceSession(ctx, role, another, traceOf()); apiStatus(t, err) != http.StatusConflict {
		t.Errorf("another Trace Session for the same user at the second instance = %v, want 409", err)
	}
	if _, _, err := second.ActivateTraceSession(ctx, role, another, traceOf(trace.Gm)); apiStatus(t, err) != http.StatusBadRequest {
		t.Errorf("an activation that records Gm on the S-CSCF = %v, want 400", err)
	}
	if err := first.DeactivateTraceSession(ctx, role, ref); err != nil {
		t.Fatal(err)
	}
	if _, _, err := second.ActivateTraceSession(ctx, role, ref, traceOf()); apiStatus(t, err) != http.StatusConflict {
		t.Errorf("a late activation at the second instance = %v, want 409", err)
	}
	if _, created, err := second.ActivateTraceSession(ctx, role, another, traceOf()); err != nil || !created {
		t.Errorf("a new Trace Session for the user at the second instance = %v, %v; want created", created, err)
	}
}

// TestAnSCSCFWithoutTraceSessionsAnswers404: the maintenance API of an
// S-CSCF that has no Trace Sessions answers 404 for them.
func TestAnSCSCFWithoutTraceSessionsAnswers404(t *testing.T) {
	c := maintenanceClient(t, newHarness(t, Config{}))
	if _, err := c.TraceSessions(t.Context(), role, maintenance.TraceSessionsQuery{}); apiStatus(t, err) != http.StatusNotFound {
		t.Errorf("the list = %v, want 404", err)
	}
}
