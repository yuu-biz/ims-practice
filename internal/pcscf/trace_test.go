package pcscf

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/sip"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The tests of this file run instances of the P-CSCF, each behind a
// maintenance API of its own as each node of the role has, and call the
// API as the element manager does.

// maintained starts an instance of the P-CSCF named host with cfg, and
// returns a client of the maintenance API of its node.
func maintained(t *testing.T, host string, cfg Config) *maintenance.Client {
	t.Helper()
	cfg.Host, cfg.Port = host+"."+domain, 5060
	p := newPCSCF(t, cfg, locatorFunc(func(string) []sip.Destination { return nil }), NewMemoryStore(), nil, quiet())
	t.Cleanup(p.Close)
	node, err := maintenance.New(maintenance.Config{
		Node:          host,
		LogLevel:      new(slog.LevelVar),
		Functions:     []maintenance.Function{p.Function()},
		Configuration: func() any { return map[string]string{"node": host} },
	})
	if err != nil {
		t.Fatal(err)
	}
	p.Manage(node.ManagedFunction(role))
	server := httptest.NewServer(node.Handler())
	t.Cleanup(server.Close)
	return maintenance.NewClient(server.URL, server.Client())
}

// traceOf are the parameters of a Trace Session of the user of these
// tests on the P-CSCF.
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

// TestInstancesOfThePCSCFShareTheirTraceSessions: a Trace Session that
// the element manager activates on one instance, the other instance
// reads, turns down a conflicting activation for, and, once the first
// has deactivated it, turns down a late activation for.
func TestInstancesOfThePCSCFShareTheirTraceSessions(t *testing.T) {
	kv, cfg := kvstore.NewMemoryStore(nil), kvjson.Config{Prefix: "trace-test:"}
	first := maintained(t, "pcscf-1", Config{TraceSessions: trace.New(kv, cfg, trace.PCSCF)})
	second := maintained(t, "pcscf-2", Config{TraceSessions: trace.New(kv, cfg, trace.PCSCF)})
	ctx := t.Context()
	ref := tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0x00, 0x00, 0x01}}
	other := tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0x00, 0x00, 0x02}}

	if _, created, err := first.ActivateTraceSession(ctx, role, ref, traceOf()); err != nil || !created {
		t.Fatalf("the activation at the first instance = %v, %v; want created", created, err)
	}
	if s, err := second.TraceSession(ctx, role, ref); err != nil || s.State != trace.Active {
		t.Errorf("the second instance reads %+v, %v; want ACTIVE", s, err)
	}
	if list, err := second.TraceSessions(ctx, role, maintenance.TraceSessionsQuery{}); err != nil || len(list.TraceSessions) != 1 || list.TraceSessions[0].TraceReference != ref {
		t.Errorf("the second instance lists %+v, %v; want %s", list, err, ref)
	}
	if _, created, err := second.ActivateTraceSession(ctx, role, ref, traceOf()); err != nil || created {
		t.Errorf("the same activation at the second instance = %v, %v; want it to stand", created, err)
	}
	if _, _, err := second.ActivateTraceSession(ctx, role, ref, traceOf(trace.Gm)); apiStatus(t, err) != http.StatusConflict {
		t.Errorf("an activation with other parameters at the second instance = %v, want 409", err)
	}
	if _, _, err := second.ActivateTraceSession(ctx, role, other, traceOf()); apiStatus(t, err) != http.StatusConflict {
		t.Errorf("another Trace Session for the same user at the second instance = %v, want 409", err)
	}
	if err := first.DeactivateTraceSession(ctx, role, ref); err != nil {
		t.Fatal(err)
	}
	if _, _, err := second.ActivateTraceSession(ctx, role, ref, traceOf()); apiStatus(t, err) != http.StatusConflict {
		t.Errorf("a late activation at the second instance = %v, want 409", err)
	}
	if s, err := second.TraceSession(ctx, role, ref); err != nil || s.State != trace.Deactivated {
		t.Errorf("the second instance reads %+v, %v; want DEACTIVATED", s, err)
	}
}

// TestAPCSCFWithoutTraceSessionsAnswers404: the maintenance API of a
// P-CSCF that has no Trace Sessions answers 404 for them.
func TestAPCSCFWithoutTraceSessionsAnswers404(t *testing.T) {
	c := maintained(t, "pcscf-1", Config{})
	if _, err := c.TraceSessions(t.Context(), role, maintenance.TraceSessionsQuery{}); apiStatus(t, err) != http.StatusNotFound {
		t.Errorf("the list = %v, want 404", err)
	}
}
