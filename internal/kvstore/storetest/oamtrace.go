package storetest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/oam"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// OAMTraceJobs runs the suite of oam.TraceJobStore. The two stores stand
// for two OAM instances.
func OAMTraceJobs(t *testing.T, newPair func(t *testing.T) (oam.TraceJobStore, oam.TraceJobStore)) {
	run(t, newPair, []testCase[oam.TraceJobStore]{
		{"AJobIsMadeOnlyWhereThereIsNone", oamJobMadeOnce},
		{"AJobKeepsWhatItWasWritten", oamJobRoundTrip},
		{"AWriteTakesTheVersionItRead", oamJobVersions},
		{"OfTwoMakersOfOneTraceReferenceOneWins", oamJobConcurrentMakers},
		{"OfTwoWritersAtOneVersionOneWins", oamJobConcurrentWriters},
		{"ARemovalTakesTheVersionItRead", oamJobRemoval},
		{"TheListIsOrderedAndPaged", oamJobList},
		{"TheListLeavesOutARemovedJob", oamJobListAfterRemoval},
		{"ATargetIsWrittenAtItsVersion", oamTargetVersions},
		{"OfTwoClaimsOfOneTargetOneWins", oamTargetConcurrentClaims},
		{"TheTargetsOfTwoSubscribersAreApart", oamTargetsApart},
		{"TwoJobsOfOneSubscriberOnOneTraceReferenceMakeOne", oamJobsOfOneSubscriberOnOneTraceReference},
	})
}

// traceJob is a job of the test PLMN 001/01 whose Trace ID is id.
func traceJob(id uint32, identity string) oam.TraceJob {
	return oam.TraceJob{
		TraceReference: traceReference(id),
		State:          trace.Active,
		Parameters: trace.Parameters{
			TraceTarget:                    trace.Target{TraceTargetType: trace.PublicID, TraceTargetValueList: []string{identity}},
			TraceDepth:                     trace.Maximum,
			TriggeringEvents:               []trace.TriggeringEvent{trace.SIPSessionOrStandaloneTransaction},
			TraceCollectionEntityIPAddress: netip.MustParseAddr("192.0.2.80"),
			JobType:                        trace.TraceOnly,
			TraceReportingFormat:           trace.FileBased,
		},
		CreatedAt: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC),
		Nodes:     []oam.TraceJobNode{{Node: "scscf-1", Role: "scscf", URL: "http://scscf-1:8085"}},
	}
}

func traceReference(id uint32) tracefile.TraceReference {
	return tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{byte(id >> 16), byte(id >> 8), byte(id)}}
}

const tracedUser = "sip:001010000000001@ims.mnc001.mcc001.3gppnetwork.org"

func putJob(t *testing.T, s oam.TraceJobStore, job oam.TraceJob, version string) string {
	t.Helper()
	v, err := s.PutTraceJob(context.Background(), job, version)
	if err != nil {
		t.Fatalf("PutTraceJob(%s, %q): %v", job.TraceReference, version, err)
	}
	return v
}

func readJob(t *testing.T, s oam.TraceJobStore, ref tracefile.TraceReference) (oam.TraceJob, string) {
	t.Helper()
	job, version, err := s.TraceJob(context.Background(), ref)
	if err != nil {
		t.Fatalf("TraceJob(%s): %v", ref, err)
	}
	return job, version
}

func oamJobMadeOnce(t *testing.T, a, b oam.TraceJobStore) {
	ctx := context.Background()
	job := traceJob(1, tracedUser)
	if _, _, err := b.TraceJob(ctx, job.TraceReference); !errors.Is(err, oam.ErrNotFound) {
		t.Fatalf("TraceJob of none: %v, want ErrNotFound", err)
	}
	version := putJob(t, a, job, "")
	got, gotVersion := readJob(t, b, job.TraceReference)
	if !sameJSON(t, got, job) || gotVersion != version {
		t.Errorf("the other instance reads %+v at %q, want %+v at %q", got, gotVersion, job, version)
	}
	other := traceJob(1, "sip:001010000000002@ims.mnc001.mcc001.3gppnetwork.org")
	if _, err := b.PutTraceJob(ctx, other, ""); !errors.Is(err, oam.ErrStale) {
		t.Errorf("a second job of the Trace Reference: %v, want ErrStale", err)
	}
	if got, _ := readJob(t, a, job.TraceReference); !sameJSON(t, got, job) {
		t.Errorf("after the refused job: %+v", got)
	}
}

func oamJobRoundTrip(t *testing.T, a, b oam.TraceJobStore) {
	job := traceJob(2, tracedUser)
	job.State = trace.Deactivated
	job.ListOfInterfaces = []trace.Interface{trace.Mw, trace.Gm}
	job.Operator = "test-operator"
	job.DeactivatedAt = job.CreatedAt.Add(time.Hour)
	at := job.CreatedAt.Add(time.Second)
	job.Nodes = []oam.TraceJobNode{
		{Node: "scscf-1", Role: "scscf", URL: "http://scscf-1:8085",
			Activation: &oam.TraceJobStep{At: at}, Deactivation: &oam.TraceJobStep{At: at.Add(time.Hour)}},
		{Node: "pcscf-1", Role: "pcscf", URL: "http://pcscf-1:8085",
			Activation:   &oam.TraceJobStep{At: at, Error: &oam.NodeError{StatusCode: 409, Error: "another Trace Session traces the subscriber"}},
			Deactivation: &oam.TraceJobStep{At: at.Add(time.Hour), Error: &oam.NodeError{Error: "no answer within 5s"}}},
	}
	putJob(t, a, job, "")
	if got, _ := readJob(t, b, job.TraceReference); !sameJSON(t, got, job) {
		t.Errorf("TraceJob = %+v, want %+v", got, job)
	}
}

func oamJobVersions(t *testing.T, a, b oam.TraceJobStore) {
	ctx := context.Background()
	job := traceJob(3, tracedUser)
	first := putJob(t, a, job, "")
	deactivated := job
	deactivated.State = trace.Deactivated
	second := putJob(t, b, deactivated, first)
	if second == first {
		t.Errorf("a write kept the version %q", first)
	}
	// An instance that read the job before the change cannot write over
	// it.
	if _, err := a.PutTraceJob(ctx, job, first); !errors.Is(err, oam.ErrStale) {
		t.Errorf("a write at the version before: %v, want ErrStale", err)
	}
	got, version := readJob(t, a, job.TraceReference)
	if got.State != trace.Deactivated || version != second {
		t.Errorf("the job is %s at %q, want DEACTIVATED at %q", got.State, version, second)
	}
	// A write that changes nothing still moves the version on, so that a
	// writer that read the job before it cannot write either.
	third := putJob(t, b, deactivated, second)
	if third == second {
		t.Errorf("a write of the same job kept the version %q", second)
	}
	if _, err := a.PutTraceJob(ctx, deactivated, second); !errors.Is(err, oam.ErrStale) {
		t.Errorf("a write at the version before the same job was written again: %v, want ErrStale", err)
	}
}

func oamJobConcurrentMakers(t *testing.T, a, b oam.TraceJobStore) {
	ctx := context.Background()
	var made, refused atomic.Int32
	var winner atomic.Int32
	parallel(8, func(i int) {
		s := a
		if i%2 == 1 {
			s = b
		}
		job := traceJob(4, fmt.Sprintf("sip:00101000000000%d@ims.mnc001.mcc001.3gppnetwork.org", i))
		_, err := s.PutTraceJob(ctx, job, "")
		switch {
		case err == nil:
			made.Add(1)
			winner.Store(int32(i))
		case errors.Is(err, oam.ErrStale):
			refused.Add(1)
		default:
			t.Errorf("PutTraceJob: %v", err)
		}
	})
	if made.Load() != 1 || refused.Load() != 7 {
		t.Fatalf("%d made and %d refused, want 1 and 7", made.Load(), refused.Load())
	}
	got, _ := readJob(t, b, traceReference(4))
	want := fmt.Sprintf("sip:00101000000000%d@ims.mnc001.mcc001.3gppnetwork.org", winner.Load())
	if !slices.Equal(got.TraceTarget.TraceTargetValueList, []string{want}) {
		t.Errorf("the job traces %q, want the winner's %q", got.TraceTarget.TraceTargetValueList, want)
	}
}

func oamJobConcurrentWriters(t *testing.T, a, b oam.TraceJobStore) {
	ctx := context.Background()
	job := traceJob(5, tracedUser)
	version := putJob(t, a, job, "")
	var won atomic.Int32
	parallel(8, func(i int) {
		s := a
		if i%2 == 1 {
			s = b
		}
		changed := job
		changed.Operator = fmt.Sprintf("operator-%d", i)
		_, err := s.PutTraceJob(ctx, changed, version)
		switch {
		case err == nil:
			won.Add(1)
		case !errors.Is(err, oam.ErrStale):
			t.Errorf("PutTraceJob: %v", err)
		}
	})
	if won.Load() != 1 {
		t.Errorf("%d writes at one version won, want 1", won.Load())
	}
}

func oamJobRemoval(t *testing.T, a, b oam.TraceJobStore) {
	ctx := context.Background()
	job := traceJob(6, tracedUser)
	first := putJob(t, a, job, "")
	second := putJob(t, a, job, first)
	if err := b.DeleteTraceJob(ctx, job.TraceReference, first); !errors.Is(err, oam.ErrStale) {
		t.Errorf("a removal at the version before: %v, want ErrStale", err)
	}
	if err := b.DeleteTraceJob(ctx, job.TraceReference, second); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.TraceJob(ctx, job.TraceReference); !errors.Is(err, oam.ErrNotFound) {
		t.Errorf("TraceJob after the removal: %v, want ErrNotFound", err)
	}
	if err := a.DeleteTraceJob(ctx, job.TraceReference, second); !errors.Is(err, oam.ErrStale) {
		t.Errorf("a second removal: %v, want ErrStale", err)
	}
	// The Trace Reference is free again.
	putJob(t, b, job, "")
}

// jobRefs is the Trace References of jobs, in their 12 hex digits.
func jobRefs(jobs []oam.TraceJob) []string {
	refs := []string{}
	for _, j := range jobs {
		refs = append(refs, j.TraceReference.String())
	}
	return refs
}

func listJobs(t *testing.T, s oam.TraceJobStore, after string, limit int) ([]string, string) {
	t.Helper()
	jobs, next, err := s.TraceJobs(context.Background(), after, limit)
	if err != nil {
		t.Fatalf("TraceJobs(%q, %d): %v", after, limit, err)
	}
	return jobRefs(jobs), next
}

func oamJobList(t *testing.T, a, b oam.TraceJobStore) {
	if refs, next := listJobs(t, b, "", 10); len(refs) != 0 || next != "" {
		t.Fatalf("a new store lists %v, next %q", refs, next)
	}
	// Made out of order, by both instances.
	ids := []uint32{0x00000c, 0xabcdef, 0x000001, 0x10000a}
	for i, id := range ids {
		s := a
		if i%2 == 1 {
			s = b
		}
		putJob(t, s, traceJob(id, tracedUser), "")
	}
	want := []string{traceReference(0x000001).String(), traceReference(0x00000c).String(),
		traceReference(0x10000a).String(), traceReference(0xabcdef).String()}
	if refs, next := listJobs(t, a, "", 10); !slices.Equal(refs, want) || next != "" {
		t.Errorf("one page of all = %v, next %q; want %v and no next", refs, next, want)
	}
	var got []string
	after := ""
	for pages := 0; ; pages++ {
		if pages > len(want) {
			t.Fatalf("still paging after %d pages: %v", pages, got)
		}
		refs, next := listJobs(t, b, after, 2)
		got = append(got, refs...)
		if next == "" {
			break
		}
		after = next
	}
	if !slices.Equal(got, want) {
		t.Errorf("pages of 2 = %v, want %v", got, want)
	}
	if refs, _ := listJobs(t, a, want[1], 10); !slices.Equal(refs, want[2:]) {
		t.Errorf("after %s = %v, want %v", want[1], refs, want[2:])
	}
}

func oamJobListAfterRemoval(t *testing.T, a, b oam.TraceJobStore) {
	ctx := context.Background()
	versions := map[uint32]string{}
	for _, id := range []uint32{1, 2, 3} {
		versions[id] = putJob(t, a, traceJob(id, tracedUser), "")
	}
	if err := b.DeleteTraceJob(ctx, traceReference(2), versions[2]); err != nil {
		t.Fatal(err)
	}
	want := []string{traceReference(1).String(), traceReference(3).String()}
	if refs, _ := listJobs(t, a, "", 10); !slices.Equal(refs, want) {
		t.Errorf("after a removal: %v, want %v", refs, want)
	}
}

func oamTargetVersions(t *testing.T, a, b oam.TraceJobStore) {
	ctx := context.Background()
	if _, _, err := b.TraceTarget(ctx, tracedUser); !errors.Is(err, oam.ErrNotFound) {
		t.Fatalf("TraceTarget of none: %v, want ErrNotFound", err)
	}
	claim := oam.TraceTarget{TraceReference: traceReference(7)}
	first, err := a.PutTraceTarget(ctx, tracedUser, claim, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.PutTraceTarget(ctx, tracedUser, oam.TraceTarget{TraceReference: traceReference(8)}, ""); !errors.Is(err, oam.ErrStale) {
		t.Errorf("a second claim: %v, want ErrStale", err)
	}
	got, version, err := b.TraceTarget(ctx, tracedUser)
	if err != nil || got != claim || version != first {
		t.Fatalf("TraceTarget = %+v at %q, %v; want %+v at %q", got, version, err, claim, first)
	}
	// The same claim written again moves the version on, so that a write
	// at the version read before it fails.
	second, err := b.PutTraceTarget(ctx, tracedUser, claim, first)
	if err != nil {
		t.Fatal(err)
	}
	if second == first {
		t.Errorf("a write of the same claim kept the version %q", first)
	}
	if _, err := a.PutTraceTarget(ctx, tracedUser, oam.TraceTarget{TraceReference: traceReference(8)}, first); !errors.Is(err, oam.ErrStale) {
		t.Errorf("a claim at the version before: %v, want ErrStale", err)
	}
	if err := a.DeleteTraceTarget(ctx, tracedUser, first); !errors.Is(err, oam.ErrStale) {
		t.Errorf("a removal at the version before: %v, want ErrStale", err)
	}
	if got, _, _ := a.TraceTarget(ctx, tracedUser); got != claim {
		t.Errorf("TraceTarget = %+v, want %+v", got, claim)
	}
	if err := a.DeleteTraceTarget(ctx, tracedUser, second); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.TraceTarget(ctx, tracedUser); !errors.Is(err, oam.ErrNotFound) {
		t.Errorf("TraceTarget after the removal: %v, want ErrNotFound", err)
	}
	if err := b.DeleteTraceTarget(ctx, tracedUser, second); !errors.Is(err, oam.ErrStale) {
		t.Errorf("a second removal: %v, want ErrStale", err)
	}
}

func oamTargetConcurrentClaims(t *testing.T, a, b oam.TraceJobStore) {
	ctx := context.Background()
	var won atomic.Int32
	parallel(8, func(i int) {
		s := a
		if i%2 == 1 {
			s = b
		}
		_, err := s.PutTraceTarget(ctx, tracedUser, oam.TraceTarget{TraceReference: traceReference(uint32(10 + i))}, "")
		switch {
		case err == nil:
			won.Add(1)
		case !errors.Is(err, oam.ErrStale):
			t.Errorf("PutTraceTarget: %v", err)
		}
	})
	if won.Load() != 1 {
		t.Errorf("%d claims of one subscriber won, want 1", won.Load())
	}
}

// oamTargetsApart: identities that differ only in characters that a
// key or a file name escapes have items of their own.
func oamTargetsApart(t *testing.T, a, b oam.TraceJobStore) {
	ctx := context.Background()
	identities := []string{
		"sip:alice@ims.mnc001.mcc001.3gppnetwork.org",
		"sip:alice%3Ab@ims.mnc001.mcc001.3gppnetwork.org",
		"sip:alice%253Ab@ims.mnc001.mcc001.3gppnetwork.org",
		"tel:+12025550101",
	}
	for i, id := range identities {
		if _, err := a.PutTraceTarget(ctx, id, oam.TraceTarget{TraceReference: traceReference(uint32(20 + i))}, ""); err != nil {
			t.Fatalf("PutTraceTarget(%s): %v", id, err)
		}
	}
	for i, id := range identities {
		got, _, err := b.TraceTarget(ctx, id)
		if err != nil || got.TraceReference != traceReference(uint32(20+i)) {
			t.Errorf("TraceTarget(%s) = %+v, %v", id, got, err)
		}
	}
}

// oamJobsOfOneSubscriberOnOneTraceReference: two OAM instances, one on a
// and one on b, make a job of one subscriber at once and choose the same
// Trace Reference, in this order. a claims the subscriber. b finds the
// claim naming no job, as an instance that stopped leaves it, and takes
// it over for the same Trace Reference. a writes the job, which b then
// cannot: b chooses another Trace Reference and finds the subscriber
// held by the job of a. Then a writes the claim again. One of the two
// makes the job, and the other is refused.
func oamJobsOfOneSubscriberOnOneTraceReference(t *testing.T, a, b oam.TraceJobStore) {
	ctx := context.Background()
	node, sessions := traceNode(t)
	aClaimed, bTookOver, aWroteJob, bAnswered := newStep(), newStep(), newStep(), newStep()
	storeA := steppedTraceJobs{TraceJobStore: a,
		before: func(write, version string) {
			switch {
			case write == "job":
				bTookOver.await(t, "b takes the claim over")
			case write == "target" && version != "":
				bAnswered.await(t, "b answers")
			}
		},
		after: func(write, version string) {
			switch {
			case write == "target" && version == "":
				aClaimed.reach()
			case write == "job":
				aWroteJob.reach()
			}
		}}
	storeB := steppedTraceJobs{TraceJobStore: b,
		before: func(write, _ string) {
			if write == "job" {
				aWroteJob.await(t, "a writes the job")
			}
		},
		after: func(write, _ string) {
			if write == "target" {
				bTookOver.reach()
			}
		}}
	var instances []*oam.Server
	for i, store := range []oam.TraceJobStore{storeA, storeB} {
		s, err := oam.New(oam.Config{Name: fmt.Sprintf("oam-%d", i+1),
			Nodes: []oam.Endpoint{{Name: "scscf-1", Roles: []string{"scscf"}, URL: node.URL}},
			PLMN:  oam.PLMN{MCC: "001", MNC: "01"}, TCE: "http://192.0.2.80:8080",
			TraceJobs: store, TraceID: countingTraceIDs()})
		if err != nil {
			t.Fatal(err)
		}
		instances = append(instances, s)
	}
	req := oam.TraceJobRequest{
		TraceTarget:          trace.Target{TraceTargetType: trace.PublicID, TraceTargetValueList: []string{tracedUser}},
		TraceDepth:           trace.Maximum,
		TriggeringEvents:     []trace.TriggeringEvent{trace.SIPSessionOrStandaloneTransaction},
		JobType:              trace.TraceOnly,
		TraceReportingFormat: trace.FileBased,
	}
	type answer struct {
		job oam.TraceJob
		err error
	}
	answers := make(chan answer, 2)
	go func() {
		job, err := instances[0].CreateTraceJob(ctx, req)
		answers <- answer{job, err}
	}()
	aClaimed.await(t, "a claims the subscriber")
	go func() {
		job, err := instances[1].CreateTraceJob(ctx, req)
		bAnswered.reach()
		answers <- answer{job, err}
	}()
	var made []oam.TraceJob
	for range 2 {
		ans := <-answers
		switch {
		case ans.err == nil:
			made = append(made, ans.job)
		case !errors.Is(ans.err, oam.ErrConflict):
			t.Errorf("CreateTraceJob: %v", ans.err)
		}
	}
	if len(made) != 1 {
		t.Fatalf("%d jobs made of one subscriber, want 1", len(made))
	}
	ref := made[0].TraceReference
	if held, _, err := b.TraceTarget(ctx, tracedUser); err != nil || held.TraceReference != ref {
		t.Errorf("the subscriber is held by %+v, %v; want the job made, %s", held, err, ref)
	}
	if refs, _ := listJobs(t, a, "", 10); !slices.Equal(refs, []string{ref.String()}) {
		t.Errorf("the store holds the jobs %v, want %s alone", refs, ref)
	}
	if list, _, err := sessions.List(ctx, "", 10); err != nil || len(list) != 1 || list[0].TraceReference != ref {
		t.Errorf("the node holds %+v, %v; want the Trace Session of %s alone", list, err, ref)
	}
}

// traceNode is an S-CSCF that serves the maintenance API with Trace
// Sessions of its own.
func traceNode(t *testing.T) (*httptest.Server, *trace.Sessions) {
	t.Helper()
	sessions := trace.New(kvstore.NewMemoryStore(nil), kvjson.Config{}, trace.SCSCF)
	n, err := maintenance.New(maintenance.Config{
		Node: "scscf-1", Instance: "scscf-1", LogLevel: new(slog.LevelVar),
		Functions:     []maintenance.Function{{Role: "scscf", Users: func() int { return 0 }, TraceSessions: sessions}},
		Configuration: func() any { return map[string]string{"node": "scscf-1"} },
	})
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(n.Handler())
	t.Cleanup(s.Close)
	return s, sessions
}

// countingTraceIDs is a Trace ID of each call, 1, 2, 3 and so on: two
// instances that each have one choose the same Trace IDs in the same
// order.
func countingTraceIDs() func() [3]byte {
	var n atomic.Uint32
	return func() [3]byte {
		v := n.Add(1)
		return [3]byte{byte(v >> 16), byte(v >> 8), byte(v)}
	}
}

// steppedTraceJobs calls before ahead of each write of a new job ("job")
// and of each write of a trace target ("target"), with the version that
// the write names, and after after each of them that succeeded.
type steppedTraceJobs struct {
	oam.TraceJobStore
	before, after func(write, version string)
}

func (s steppedTraceJobs) PutTraceJob(ctx context.Context, job oam.TraceJob, version string) (string, error) {
	if version != "" {
		return s.TraceJobStore.PutTraceJob(ctx, job, version)
	}
	s.before("job", version)
	next, err := s.TraceJobStore.PutTraceJob(ctx, job, version)
	if err == nil {
		s.after("job", version)
	}
	return next, err
}

func (s steppedTraceJobs) PutTraceTarget(ctx context.Context, identity string, target oam.TraceTarget, version string) (string, error) {
	s.before("target", version)
	next, err := s.TraceJobStore.PutTraceTarget(ctx, identity, target, version)
	if err == nil {
		s.after("target", version)
	}
	return next, err
}

// step is a point that one instance reaches and another waits for.
type step struct {
	reached chan struct{}
	once    sync.Once
}

func newStep() *step { return &step{reached: make(chan struct{})} }

func (s *step) reach() { s.once.Do(func() { close(s.reached) }) }

// await waits until the step is reached, and fails the test after 10s.
func (s *step) await(t *testing.T, what string) {
	select {
	case <-s.reached:
	case <-time.After(10 * time.Second):
		t.Errorf("still waiting after 10s: %s", what)
	}
}
