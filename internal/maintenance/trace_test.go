package maintenance

import (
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
