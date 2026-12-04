package oamstore_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/kvstore/oamstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/storetest"
	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/oam"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The tests below run two OAM servers on one store, as two instances of
// the oam role on one Valkey, and make trace jobs through both at once.

// scscfNode is an S-CSCF that serves the maintenance API with Trace
// Sessions of its own, and counts the activations it takes.
func scscfNode(t *testing.T) (*httptest.Server, *trace.Sessions) {
	t.Helper()
	sessions := trace.New(kvstore.NewMemoryStore(nil), kvjson.Config{}, trace.SCSCF)
	n, err := maintenance.New(maintenance.Config{
		Node: "scscf", Instance: "scscf-0", LogLevel: new(slog.LevelVar),
		Functions:     []maintenance.Function{{Role: "scscf", Users: func() int { return 0 }, TraceSessions: sessions}},
		Configuration: func() any { return map[string]string{"node": "scscf"} },
	})
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(n.Handler())
	t.Cleanup(s.Close)
	return s, sessions
}

// countingTraceIDs is a Trace ID of each call, 1, 2, 3 and so on: two
// instances that each have one pick the same Trace IDs in the same order.
func countingTraceIDs() func() [3]byte {
	var n atomic.Uint32
	return func() [3]byte {
		v := n.Add(1)
		return [3]byte{byte(v >> 16), byte(v >> 8), byte(v)}
	}
}

// tracingInstances are two OAM servers on one oamstore.Store of kv.
func tracingInstances(t *testing.T, kv kvstore.Store, node string) (*oam.Server, *oam.Server) {
	t.Helper()
	cfg := kvjson.Config{Prefix: storetest.Prefix()}
	var servers []*oam.Server
	for _, name := range []string{"oam-1", "oam-2"} {
		s, err := oam.New(oam.Config{Name: name, Nodes: []oam.Endpoint{{Name: "scscf", Roles: []string{"scscf"}, URL: node}},
			PLMN: oam.PLMN{MCC: "001", MNC: "01"}, TCE: "http://192.0.2.80:8080",
			TraceJobs: oamstore.New(kv, cfg), TraceID: countingTraceIDs()})
		if err != nil {
			t.Fatal(err)
		}
		servers = append(servers, s)
	}
	return servers[0], servers[1]
}

func traceJobRequest(identity string) oam.TraceJobRequest {
	return oam.TraceJobRequest{
		TraceTarget:          trace.Target{TraceTargetType: trace.PublicID, TraceTargetValueList: []string{identity}},
		TraceDepth:           trace.Maximum,
		TriggeringEvents:     []trace.TriggeringEvent{trace.SIPSessionOrStandaloneTransaction},
		JobType:              trace.TraceOnly,
		TraceReportingFormat: trace.FileBased,
	}
}

func subscriber(i int) string {
	return fmt.Sprintf("sip:0010100000002%02d@ims.mnc001.mcc001.3gppnetwork.org", i)
}

func TestTwoInstancesHandOutEachTraceReferenceOnce(t *testing.T) {
	for _, backend := range storetest.Backends() {
		t.Run(backend.Name, func(t *testing.T) {
			ctx := context.Background()
			node, sessions := scscfNode(t)
			a, b := tracingInstances(t, backend.New(t), node.URL)
			const jobs = 8
			refs := make([]tracefile.TraceReference, jobs)
			var wg sync.WaitGroup
			for i := range jobs {
				s := a
				if i%2 == 1 {
					s = b
				}
				wg.Go(func() {
					job, err := s.CreateTraceJob(ctx, traceJobRequest(subscriber(i)))
					if err != nil {
						t.Errorf("CreateTraceJob of %s: %v", subscriber(i), err)
						return
					}
					refs[i] = job.TraceReference
				})
			}
			wg.Wait()
			seen := map[tracefile.TraceReference]int{}
			for i, ref := range refs {
				if j, ok := seen[ref]; ok {
					t.Errorf("%s handed out for %s and for %s", ref, subscriber(j), subscriber(i))
				}
				seen[ref] = i
				// Each instance reads what the other made, and the node holds
				// the Trace Session of each subscriber.
				job, err := b.TraceJob(ctx, ref)
				if err != nil || job.TraceTarget.TraceTargetValueList[0] != subscriber(i) {
					t.Errorf("the job of %s: %+v, %v; want %s", ref, job.TraceTarget, err, subscriber(i))
				}
				if s, err := sessions.Session(ctx, ref); err != nil || s.TraceTarget.TraceTargetValueList[0] != subscriber(i) {
					t.Errorf("the node holds %+v, %v for %s", s, err, ref)
				}
			}
		})
	}
}

func TestTwoInstancesMakeOneTraceJobOfASubscriber(t *testing.T) {
	for _, backend := range storetest.Backends() {
		t.Run(backend.Name, func(t *testing.T) {
			ctx := context.Background()
			node, sessions := scscfNode(t)
			a, b := tracingInstances(t, backend.New(t), node.URL)
			var made atomic.Int32
			var winner atomic.Pointer[tracefile.TraceReference]
			var wg sync.WaitGroup
			for i := range 8 {
				s := a
				if i%2 == 1 {
					s = b
				}
				wg.Go(func() {
					job, err := s.CreateTraceJob(ctx, traceJobRequest(subscriber(1)))
					switch {
					case err == nil:
						made.Add(1)
						winner.Store(&job.TraceReference)
					case !errors.Is(err, oam.ErrConflict):
						t.Errorf("CreateTraceJob: %v", err)
					}
				})
			}
			wg.Wait()
			if made.Load() != 1 {
				t.Fatalf("%d jobs made of one subscriber, want 1", made.Load())
			}
			list, _, err := sessions.List(ctx, "", 10)
			if err != nil || len(list) != 1 || list[0].TraceReference != *winner.Load() {
				t.Errorf("the node holds %+v, %v; want the Trace Session of %s alone", list, err, *winner.Load())
			}
			// The other instance deactivates the job, and the subscriber is
			// free for a new one.
			job, err := b.DeactivateTraceJob(ctx, *winner.Load(), "")
			if err != nil || job.State != trace.Deactivated {
				t.Fatalf("DeactivateTraceJob: %+v, %v", job, err)
			}
			if _, err := a.CreateTraceJob(ctx, traceJobRequest(subscriber(1))); err != nil {
				t.Errorf("a new job after the deactivation: %v", err)
			}
		})
	}
}
