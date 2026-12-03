package maintenance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

func traceReference(id byte) tracefile.TraceReference {
	return tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 0, id}}
}

// traceParameters are those that the OAM server sends to trace the
// subscriber number n.
func traceParameters(n int) trace.Parameters {
	identity := "sip:00101000000000" + string(rune('0'+n)) + "@ims.mnc001.mcc001.3gppnetwork.org"
	return trace.Parameters{
		TraceTarget:                    trace.Target{TraceTargetType: trace.PublicID, TraceTargetValueList: []string{identity}},
		TraceDepth:                     trace.Maximum,
		TriggeringEvents:               []trace.TriggeringEvent{trace.SIPSessionOrStandaloneTransaction},
		TraceCollectionEntityIPAddress: netip.MustParseAddr("192.0.2.80"),
		JobType:                        trace.TraceOnly,
		TraceReportingFormat:           trace.FileBased,
	}
}

// TestTraceSessionsThroughTheClient: the calls of the Client activate,
// read, list and deactivate the Trace Sessions of a role, and tell the
// answers apart as the OAM server needs to.
func TestTraceSessionsThroughTheClient(t *testing.T) {
	tn := newTestNode(t)
	ctx := t.Context()

	s, created, err := tn.client.ActivateTraceSession(ctx, "pcscf", traceReference(1), traceParameters(1))
	if err != nil || !created {
		t.Fatalf("ActivateTraceSession = %v, %v; want created", created, err)
	}
	if s.TraceReference != traceReference(1) || s.State != trace.Active || !slices.Equal(s.ListOfInterfaces, []trace.Interface{trace.Gm, trace.Mw}) {
		t.Errorf("the Trace Session is %+v, want ACTIVE with Gm and Mw", s)
	}
	if _, created, err := tn.client.ActivateTraceSession(ctx, "pcscf", traceReference(1), traceParameters(1)); err != nil || created {
		t.Errorf("the same activation again = %v, %v; want it to stand, not created", created, err)
	}
	_, _, err = tn.client.ActivateTraceSession(ctx, "pcscf", traceReference(2), traceParameters(1))
	wantAPIError(t, err, 409, "another Trace Session traces the subscriber")
	other := traceParameters(1)
	other.ListOfInterfaces = []trace.Interface{trace.Mw}
	_, _, err = tn.client.ActivateTraceSession(ctx, "pcscf", traceReference(1), other)
	wantAPIError(t, err, 409, "active with other parameters")
	refused := traceParameters(3)
	refused.ListOfInterfaces = []trace.Interface{trace.Mi}
	_, _, err = tn.client.ActivateTraceSession(ctx, "pcscf", traceReference(3), refused)
	wantAPIError(t, err, 400, `"Mi"`)
	_, _, err = tn.client.ActivateTraceSession(ctx, "icscf", traceReference(3), traceParameters(3))
	wantAPIError(t, err, 404, "takes no Trace Sessions")
	_, _, err = tn.client.ActivateTraceSession(ctx, "mgcf", traceReference(3), traceParameters(3))
	wantAPIError(t, err, 404, "no such role")

	for i := 2; i <= 5; i++ {
		if _, _, err := tn.client.ActivateTraceSession(ctx, "pcscf", traceReference(byte(i)), traceParameters(i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tn.client.DeactivateTraceSession(ctx, "pcscf", traceReference(4)); err != nil {
		t.Fatal(err)
	}
	var pages [][]tracefile.TraceReference
	q := TraceSessionsQuery{Limit: 2}
	for range 5 {
		list, err := tn.client.TraceSessions(ctx, "pcscf", q)
		if err != nil {
			t.Fatal(err)
		}
		var page []tracefile.TraceReference
		for _, s := range list.TraceSessions {
			page = append(page, s.TraceReference)
		}
		pages = append(pages, page)
		if list.Next == "" {
			break
		}
		q.After = list.Next
	}
	want := [][]tracefile.TraceReference{{traceReference(1), traceReference(2)}, {traceReference(3), traceReference(5)}, nil}
	if !slices.EqualFunc(pages, want, slices.Equal) {
		t.Errorf("the pages are %v, want %v", pages, want)
	}
	if list, err := tn.client.TraceSessions(ctx, "pcscf", TraceSessionsQuery{}); err != nil || len(list.TraceSessions) != 4 || list.Next != "" {
		t.Errorf("the list without a limit = %+v, %v; want the 4 active ones on one page", list, err)
	}

	if err := tn.client.DeactivateTraceSession(ctx, "pcscf", traceReference(1)); err != nil {
		t.Fatal(err)
	}
	got, err := tn.client.TraceSession(ctx, "pcscf", traceReference(1))
	if err != nil || got.State != trace.Deactivated {
		t.Errorf("TraceSession after the deactivation = %+v, %v; want DEACTIVATED", got, err)
	}
	_, _, err = tn.client.ActivateTraceSession(ctx, "pcscf", traceReference(1), traceParameters(1))
	wantAPIError(t, err, 409, "has been deactivated")
	_, err = tn.client.TraceSession(ctx, "pcscf", traceReference(9))
	wantAPIError(t, err, 404, "no such Trace Session")
	if err := tn.client.DeactivateTraceSession(ctx, "pcscf", traceReference(9)); err != nil {
		t.Errorf("deactivating one the role does not hold = %v, want success", err)
	}
	err = tn.client.DeactivateTraceSession(ctx, "icscf", traceReference(1))
	wantAPIError(t, err, 404, "takes no Trace Sessions")

	log := tn.log.String()
	for _, want := range []string{`"msg":"Trace Session activated"`, `"msg":"Trace Session deactivated"`, `"trace_reference":"00F110000001"`} {
		if !strings.Contains(log, want) {
			t.Errorf("the log lacks %s:\n%s", want, log)
		}
	}
}

// failingTraceSessions are Trace Sessions whose store fails every
// operation with err.
type failingTraceSessions struct{ err error }

func (f failingTraceSessions) Activate(context.Context, tracefile.TraceReference, trace.Parameters) (trace.Session, bool, error) {
	return trace.Session{}, false, f.err
}

func (f failingTraceSessions) Deactivate(context.Context, tracefile.TraceReference) error {
	return f.err
}

func (f failingTraceSessions) Session(context.Context, tracefile.TraceReference) (trace.Session, error) {
	return trace.Session{}, f.err
}

func (f failingTraceSessions) List(context.Context, string, int) ([]trace.Session, string, error) {
	return nil, "", f.err
}

// TestAFailureOfTheStoreOfTheTraceSessionsIsLogged: each path of the
// Trace Sessions answers a failure of the store with 500 and the
// failure, as the other paths do, and the node logs it.
func TestAFailureOfTheStoreOfTheTraceSessionsIsLogged(t *testing.T) {
	failure := errors.New("the store cannot be reached")
	var log bytes.Buffer
	node, err := New(Config{
		Node:          "pcscf-1",
		Instance:      "pcscf-1-7d9f",
		LogLevel:      new(slog.LevelVar),
		Functions:     []Function{{Role: "pcscf", TraceSessions: failingTraceSessions{failure}}},
		Configuration: func() any { return map[string]any{} },
		Clock:         newFakeClock(),
		Log:           slog.New(slog.NewJSONHandler(&log, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	h := checkedHandler(t, node)
	body, err := json.Marshal(traceParameters(1))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct{ method, path, body string }{
		{"PUT", TraceSessionPath("pcscf", traceReference(1)), string(body)},
		{"GET", TraceSessionPath("pcscf", traceReference(1)), ""},
		{"DELETE", TraceSessionPath("pcscf", traceReference(1)), ""},
		{"GET", TraceSessionsPath("pcscf"), ""},
	} {
		log.Reset()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(r.method, r.path, strings.NewReader(r.body)))
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), failure.Error()) {
			t.Errorf("%s %s = %d %s, want 500 with %q", r.method, r.path, rec.Code, rec.Body, failure)
		}
		for _, want := range []string{`"level":"ERROR"`, `"msg":"maintenance API failed"`, `"method":"` + r.method + `"`, `"path":"` + r.path + `"`, `"error":"` + failure.Error() + `"`} {
			if !strings.Contains(log.String(), want) {
				t.Errorf("%s %s: the log lacks %s:\n%s", r.method, r.path, want, log.String())
			}
		}
	}
}
