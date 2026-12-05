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
		{"AJobRemovedAndMadeAgainIsListedOnce", oamJobListAfterRemakes},
		{"ARefusedJobTakesNoPlaceInAPage", oamJobListAfterRefusal},
		{"ATargetIsWrittenAtItsVersion", oamTargetVersions},
		{"OfTwoClaimsOfOneTargetOneWins", oamTargetConcurrentClaims},
		{"TheTargetsOfTwoSubscribersAreApart", oamTargetsApart},
		{"TwoJobsOfOneSubscriberOnOneTraceReferenceMakeOne", oamJobsOfOneSubscriberOnOneTraceReference},
		{"ThreeJobsOfOneSubscriberMakeOne", oamThreeJobsOfOneSubscriber},
		{"ItemsWithoutAClaimAreNoAttemptsOwn", oamItemsWithoutAClaim},
		{"AJobResentWhileItIsMadeIsTheOneItsTargetNames", oamResendWhileAJobIsMade},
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
	if err := b.DeleteTraceJob(ctx, job, first); !errors.Is(err, oam.ErrStale) {
		t.Errorf("a removal at the version before: %v, want ErrStale", err)
	}
	if err := b.DeleteTraceJob(ctx, job, second); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.TraceJob(ctx, job.TraceReference); !errors.Is(err, oam.ErrNotFound) {
		t.Errorf("TraceJob after the removal: %v, want ErrNotFound", err)
	}
	if err := a.DeleteTraceJob(ctx, job, second); !errors.Is(err, oam.ErrStale) {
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
	if err := b.DeleteTraceJob(ctx, traceJob(2, tracedUser), versions[2]); err != nil {
		t.Fatal(err)
	}
	want := []string{traceReference(1).String(), traceReference(3).String()}
	if refs, _ := listJobs(t, a, "", 10); !slices.Equal(refs, want) {
		t.Errorf("after a removal: %v, want %v", refs, want)
	}
}

// claimedJob is traceJob with a claim, as an attempt makes it.
func claimedJob(id uint32, claim string) oam.TraceJob {
	job := traceJob(id, tracedUser)
	job.Claim = claim
	return job
}

// allPages reads every page of limit jobs.
func allPages(t *testing.T, s oam.TraceJobStore, limit int) []oam.TraceJob {
	t.Helper()
	var all []oam.TraceJob
	after := ""
	for pages := 0; ; pages++ {
		if pages > 10 {
			t.Fatalf("still paging after %d pages: %v", pages, jobRefs(all))
		}
		jobs, next, err := s.TraceJobs(context.Background(), after, limit)
		if err != nil {
			t.Fatalf("TraceJobs(%q, %d): %v", after, limit, err)
		}
		all = append(all, jobs...)
		if next == "" {
			return all
		}
		after = next
	}
}

// oamJobListAfterRemakes: the job of Trace Reference 2 is removed and
// made again by another attempt, twice. Every page size lists it once,
// as the last job made.
func oamJobListAfterRemakes(t *testing.T, a, b oam.TraceJobStore) {
	ctx := context.Background()
	putJob(t, a, claimedJob(1, "ONE"), "")
	putJob(t, a, claimedJob(3, "ONE"), "")
	job := claimedJob(2, "ONE")
	version := putJob(t, a, job, "")
	for _, claim := range []string{"TWO", "THREE"} {
		if err := b.DeleteTraceJob(ctx, job, version); err != nil {
			t.Fatal(err)
		}
		job = claimedJob(2, claim)
		version = putJob(t, b, job, "")
	}
	want := []string{traceReference(1).String(), traceReference(2).String(), traceReference(3).String()}
	for limit := 1; limit <= 4; limit++ {
		jobs := allPages(t, a, limit)
		if !slices.Equal(jobRefs(jobs), want) {
			t.Errorf("pages of %d: %v, want %v", limit, jobRefs(jobs), want)
			continue
		}
		if jobs[1].Claim != "THREE" {
			t.Errorf("pages of %d list the job of claim %q, want the last one made", limit, jobs[1].Claim)
		}
	}
}

// oamJobListAfterRefusal: a job refused for a Trace Reference that
// another job has leaves the list as it was, so a page of two holds both
// jobs.
func oamJobListAfterRefusal(t *testing.T, a, b oam.TraceJobStore) {
	putJob(t, a, claimedJob(1, "ONE"), "")
	putJob(t, a, claimedJob(2, "ONE"), "")
	if _, err := b.PutTraceJob(context.Background(), claimedJob(1, "TWO"), ""); !errors.Is(err, oam.ErrStale) {
		t.Fatalf("a second job of the Trace Reference: %v, want ErrStale", err)
	}
	want := []string{traceReference(1).String(), traceReference(2).String()}
	if refs, _ := listJobs(t, a, "", 2); !slices.Equal(refs, want) {
		t.Errorf("a page of 2 = %v, want %v", refs, want)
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
// it over for the same Trace Reference with a claim of its own. a writes
// the job. From then on, a and b go on in any order. a reads the claim
// again, finds that it names an attempt of b, and removes its job. b
// writes its job: if the removal came first, under the same Trace
// Reference; if not, it cannot, chooses another Trace Reference, finds
// that the job of a is not the one that the claim names, takes the claim
// over again and makes its job. One of the two makes the job, the other
// is refused, and the list holds the job made, also when b made it of
// the Trace Reference that a was removing. The tests of three jobs and of
// items without a claim are the ones that need the claim.
func oamJobsOfOneSubscriberOnOneTraceReference(t *testing.T, a, b oam.TraceJobStore) {
	ctx := context.Background()
	node, sessions := traceNode(t)
	aClaimed, bTookOver, aWroteJob := newStep(), newStep(), newStep()
	storeA := steppedTraceJobs{TraceJobStore: a,
		before: func(call, _ string) {
			if call == "job" {
				bTookOver.await(t, "b takes the claim over")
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

// oamThreeJobsOfOneSubscriber: three OAM instances make a job of one
// subscriber at once. c0 and c2 choose the same Trace Reference, and c1
// another, and their calls to the store come in this order. c2 claims
// the subscriber; c1 finds no job and takes the claim over; c2 writes its
// job; c0, also finding no job of c1 yet, takes the claim over with the
// Trace Reference of c2; c2 had read the claim naming that of c1 and
// lost; c0 cannot write its job, chooses another Trace Reference, and
// finds the job of c2 under the Trace Reference that the claim names,
// with a claim value other than the claim's; c1 finds the claim naming
// the Trace Reference of c2 and loses; c2 removes its job. The job of c2
// is not the one that the claim names, so c0 takes the claim over and
// makes its job: one of the three is made, and the other two are
// refused.
func oamThreeJobsOfOneSubscriber(t *testing.T, a, b oam.TraceJobStore) {
	ctx := context.Background()
	node, sessions := traceNode(t)
	sched := newSchedule(t,
		scheduled{0, "read target"},
		scheduled{2, "read target"},
		scheduled{2, "write target"},
		scheduled{1, "read target"},
		scheduled{1, "read job"},
		scheduled{1, "write target"},
		scheduled{2, "write job"},
		scheduled{0, "write target"},
		scheduled{0, "read target"},
		scheduled{0, "read job"},
		scheduled{2, "read target"},
		scheduled{0, "write target"},
		scheduled{0, "write job"},
		scheduled{0, "read target"},
		scheduled{0, "read job"},
		scheduled{1, "write job"},
		scheduled{1, "read target"},
		scheduled{1, "delete job"},
		scheduled{2, "delete job"},
		scheduled{0, "write target"},
		scheduled{0, "write job"},
		scheduled{0, "read target"},
		scheduled{0, "write target"},
	)
	firstIDs := []uint32{1, 3, 1}
	var instances []*oam.Server
	for i, store := range []oam.TraceJobStore{a, b, a} {
		// Each caller chooses its first Trace ID, then IDs of its own.
		var n atomic.Uint32
		traceID := func() [3]byte {
			v := firstIDs[i]
			if k := n.Add(1); k > 1 {
				v = uint32(0x10*(i+1)) + k
			}
			return [3]byte{byte(v >> 16), byte(v >> 8), byte(v)}
		}
		s, err := oam.New(oam.Config{Name: fmt.Sprintf("oam-%d", i+1),
			Nodes: []oam.Endpoint{{Name: "scscf-1", Roles: []string{"scscf"}, URL: node.URL}},
			PLMN:  oam.PLMN{MCC: "001", MNC: "01"}, TCE: "http://192.0.2.80:8080",
			TraceJobs: scheduledTraceJobs{TraceJobStore: store, schedule: sched, caller: i}, TraceID: traceID})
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
	errs := make([]error, len(instances))
	jobs := make([]oam.TraceJob, len(instances))
	var wg sync.WaitGroup
	for i, s := range instances {
		wg.Go(func() {
			jobs[i], errs[i] = s.CreateTraceJob(ctx, req)
			sched.finish(i)
		})
	}
	wg.Wait()
	var made []string
	for i, err := range errs {
		switch {
		case err == nil:
			made = append(made, jobs[i].TraceReference.String())
		case !errors.Is(err, oam.ErrConflict):
			t.Errorf("CreateTraceJob of c%d: %v", i, err)
		}
	}
	if len(made) != 1 {
		t.Fatalf("jobs %v made of one subscriber, want one", made)
	}
	if refs, _ := listJobs(t, a, "", 10); !slices.Equal(refs, made) {
		t.Errorf("the store holds the jobs %v, want the one made, %v", refs, made)
	}
	if held, _, err := b.TraceTarget(ctx, tracedUser); err != nil || held.TraceReference.String() != made[0] {
		t.Errorf("the subscriber is held by %+v, %v; want the job made, %s", held, err, made[0])
	}
	list, _, err := sessions.List(ctx, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	var activated []string
	for _, s := range list {
		activated = append(activated, s.TraceReference.String())
	}
	if !slices.Equal(activated, made) {
		t.Errorf("the node holds the Trace Sessions %v, want those of the jobs made, %v", activated, made)
	}
}

// oamItemsWithoutAClaim: a trace target and a job that the previous code
// wrote have no claim, and read back without one. An attempt, which has
// a claim, never takes a target without one for its own: here an OAM of
// the previous code takes the target over for the same Trace Reference
// between the job of the attempt and its step 3, and the attempt removes
// its job and is refused, with no activation sent. A target and a job
// that both have no claim, as the previous code left them, still hold
// the subscriber: a new job of the subscriber is refused, the old job is
// resent, and its deactivation frees the subscriber.
func oamItemsWithoutAClaim(t *testing.T, a, b oam.TraceJobStore) {
	ctx := context.Background()
	node, sessions := traceNode(t)
	ref := traceReference(1)
	var takeOver sync.Once
	storeA := steppedTraceJobs{TraceJobStore: a,
		before: func(string, string) {},
		after: func(write, _ string) {
			if write != "job" {
				return
			}
			takeOver.Do(func() {
				_, version, err := b.TraceTarget(ctx, tracedUser)
				if err != nil {
					t.Error(err)
					return
				}
				if _, err := b.PutTraceTarget(ctx, tracedUser, oam.TraceTarget{TraceReference: ref}, version); err != nil {
					t.Error(err)
				}
			})
		}}
	s := newTraceOAM(t, storeA, node.URL, fixedTraceIDs(1))
	if _, err := s.CreateTraceJob(ctx, traceJobRequestOf(tracedUser)); !errors.Is(err, oam.ErrConflict) {
		t.Errorf("CreateTraceJob whose target was taken over without a claim: %v, want ErrConflict", err)
	}
	if held, _, err := a.TraceTarget(ctx, tracedUser); err != nil || held != (oam.TraceTarget{TraceReference: ref}) {
		t.Errorf("the target without a claim reads %+v, %v; want %+v", held, err, oam.TraceTarget{TraceReference: ref})
	}
	if refs, _ := listJobs(t, a, "", 10); len(refs) != 0 {
		t.Errorf("the store holds the jobs %v, want none", refs)
	}
	if list, _, err := sessions.List(ctx, "", 10); err != nil || len(list) != 0 {
		t.Errorf("the node holds %+v, %v; want no Trace Session", list, err)
	}

	const user = "sip:001010000000002@ims.mnc001.mcc001.3gppnetwork.org"
	old := traceJob(5, user)
	putJob(t, b, old, "")
	if _, err := b.PutTraceTarget(ctx, user, oam.TraceTarget{TraceReference: old.TraceReference}, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := readJob(t, a, old.TraceReference); !sameJSON(t, got, old) {
		t.Errorf("the job without a claim reads %+v, want %+v", got, old)
	}
	s = newTraceOAM(t, a, node.URL, fixedTraceIDs(6, 7))
	if _, err := s.CreateTraceJob(ctx, traceJobRequestOf(user)); !errors.Is(err, oam.ErrConflict) {
		t.Errorf("CreateTraceJob of the subscriber of the job without a claim: %v, want ErrConflict", err)
	}
	if _, err := s.ResendTraceJob(ctx, old.TraceReference, ""); err != nil {
		t.Errorf("ResendTraceJob of the job without a claim: %v", err)
	}
	if got, err := sessions.Session(ctx, old.TraceReference); err != nil || got.State != trace.Active {
		t.Errorf("the node holds %+v, %v; want the Trace Session of the job without a claim", got, err)
	}
	if _, err := s.DeactivateTraceJob(ctx, old.TraceReference, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.TraceTarget(ctx, user); !errors.Is(err, oam.ErrNotFound) {
		t.Errorf("the target of the deactivated job: %v, want ErrNotFound", err)
	}
	if _, err := s.CreateTraceJob(ctx, traceJobRequestOf(user)); err != nil {
		t.Errorf("CreateTraceJob after the deactivation: %v", err)
	}
}

// oamResendWhileAJobIsMade: an operator resends a job that is still
// being made, in this order. a claims the subscriber. b finds the claim
// naming no job, as an instance that stopped leaves it, and is about to
// take it over. a writes its job. The operator resends the job through
// a third instance, which sends the activation to the node. Then the
// takeover of b, at the version that b read before the job was there,
// lands or fails, b answers, and a goes on to step 3. Whatever each
// request answers, the Trace Session that the node holds is that of the
// job that the trace target names.
func oamResendWhileAJobIsMade(t *testing.T, a, b oam.TraceJobStore) {
	ctx := context.Background()
	node, sessions := traceNode(t)
	aClaimed, bFoundNoJob, aWroteJob, resent, bAnswered := newStep(), newStep(), newStep(), newStep(), newStep()
	storeA := steppedTraceJobs{TraceJobStore: a,
		before: func(call, _ string) {
			switch {
			case call == "job":
				bFoundNoJob.await(t, "b finds no job")
			case call == "read target" && aWroteJob.done():
				bAnswered.await(t, "b answers")
			}
		},
		after: func(call, version string) {
			switch {
			case call == "target" && version == "":
				aClaimed.reach()
			case call == "job":
				aWroteJob.reach()
			}
		}}
	storeB := steppedTraceJobs{TraceJobStore: b,
		before: func(call, version string) {
			if call == "target" && version != "" {
				bFoundNoJob.reach()
				resent.await(t, "the operator resends the job")
			}
		},
		after: func(string, string) {}}
	maker := newTraceOAM(t, storeA, node.URL, fixedTraceIDs(1))
	taker := newTraceOAM(t, storeB, node.URL, fixedTraceIDs(2))
	operator := newTraceOAM(t, a, node.URL, fixedTraceIDs(3))
	made := make(chan error, 1)
	go func() {
		_, err := maker.CreateTraceJob(ctx, traceJobRequestOf(tracedUser))
		made <- err
	}()
	aClaimed.await(t, "a claims the subscriber")
	go func() {
		_, err := taker.CreateTraceJob(ctx, traceJobRequestOf(tracedUser))
		if err != nil && !errors.Is(err, oam.ErrConflict) {
			t.Errorf("CreateTraceJob of b: %v", err)
		}
		bAnswered.reach()
	}()
	aWroteJob.await(t, "a writes its job")
	if _, err := operator.ResendTraceJob(ctx, traceReference(1), ""); err != nil && !errors.Is(err, oam.ErrConflict) {
		t.Errorf("ResendTraceJob: %v", err)
	}
	resent.reach()
	if err := <-made; err != nil && !errors.Is(err, oam.ErrConflict) {
		t.Errorf("CreateTraceJob of a: %v", err)
	}
	bAnswered.await(t, "b answers")
	held, _, err := a.TraceTarget(ctx, tracedUser)
	if err != nil {
		t.Fatalf("the trace target: %v", err)
	}
	list, _, err := sessions.List(ctx, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		job, _, err := a.TraceJob(ctx, s.TraceReference)
		if s.TraceReference != held.TraceReference || err != nil || job.Claim != held.Claim || job.State != trace.Active {
			t.Errorf("the node holds the Trace Session of %s, and the trace target names %+v, whose job is %+v, %v",
				s.TraceReference, held, job, err)
		}
	}
}

// newTraceOAM is an OAM instance on store that operates node, an S-CSCF,
// and chooses the Trace IDs of traceID.
func newTraceOAM(t *testing.T, store oam.TraceJobStore, node string, traceID func() [3]byte) *oam.Server {
	t.Helper()
	s, err := oam.New(oam.Config{Name: "oam",
		Nodes: []oam.Endpoint{{Name: "scscf-1", Roles: []string{"scscf"}, URL: node}},
		PLMN:  oam.PLMN{MCC: "001", MNC: "01"}, TCE: "http://192.0.2.80:8080",
		TraceJobs: store, TraceID: traceID})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// fixedTraceIDs is the Trace IDs of ids, one for each call, and after
// them 0x100 and the number of the call.
func fixedTraceIDs(ids ...uint32) func() [3]byte {
	var n atomic.Uint32
	return func() [3]byte {
		k := n.Add(1) - 1
		v := 0x100 + k
		if int(k) < len(ids) {
			v = ids[k]
		}
		return [3]byte{byte(v >> 16), byte(v >> 8), byte(v)}
	}
}

// traceJobRequestOf asks for a job of identity.
func traceJobRequestOf(identity string) oam.TraceJobRequest {
	return oam.TraceJobRequest{
		TraceTarget:          trace.Target{TraceTargetType: trace.PublicID, TraceTargetValueList: []string{identity}},
		TraceDepth:           trace.Maximum,
		TriggeringEvents:     []trace.TriggeringEvent{trace.SIPSessionOrStandaloneTransaction},
		JobType:              trace.TraceOnly,
		TraceReportingFormat: trace.FileBased,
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

// steppedTraceJobs calls before ahead of each write of a new job ("job"),
// of each write of a trace target ("target"), with the version that the
// write names, and of each read of a trace target ("read target"); and
// after after each of the writes that succeeded.
type steppedTraceJobs struct {
	oam.TraceJobStore
	before, after func(call, version string)
}

func (s steppedTraceJobs) TraceTarget(ctx context.Context, identity string) (oam.TraceTarget, string, error) {
	s.before("read target", "")
	return s.TraceJobStore.TraceTarget(ctx, identity)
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

// done says whether the step is reached.
func (s *step) done() bool {
	select {
	case <-s.reached:
		return true
	default:
		return false
	}
}

// await waits until the step is reached, and fails the test after 10s.
func (s *step) await(t *testing.T, what string) {
	select {
	case <-s.reached:
	case <-time.After(10 * time.Second):
		t.Errorf("still waiting after 10s: %s", what)
	}
}

// schedule lets the calls of several callers to a store through one at
// a time, in the order of its steps. A caller that makes a call other
// than its next step, or ends with steps left, ends the schedule, and
// the calls go on in any order; a wait of more than 10s fails the test
// and ends it too.
type schedule struct {
	t     *testing.T
	mu    sync.Mutex
	steps []scheduled
	// moved is closed, and made anew, each time the schedule moves on.
	moved chan struct{}
	ended bool
}

// scheduled is a step of a schedule: the caller, and the call it makes.
type scheduled struct {
	caller int
	call   string
}

func newSchedule(t *testing.T, steps ...scheduled) *schedule {
	return &schedule{t: t, steps: steps, moved: make(chan struct{})}
}

// moveOn tells the waiting callers that the schedule moved; mu is held.
func (s *schedule) moveOn() {
	close(s.moved)
	s.moved = make(chan struct{})
}

// end lets every call through in any order; mu is held.
func (s *schedule) end(format string, a ...any) {
	if !s.ended {
		s.t.Logf("the schedule ends with %d steps left: "+format, append([]any{len(s.steps)}, a...)...)
		s.ended = true
		s.moveOn()
	}
}

// do makes the call of caller, f, at its turn.
func (s *schedule) do(caller int, call string, f func()) {
	timeout := time.After(10 * time.Second)
	for {
		s.mu.Lock()
		switch {
		case s.ended || len(s.steps) == 0:
			s.mu.Unlock()
			f()
			return
		case s.steps[0].caller == caller && s.steps[0].call == call:
			f()
			s.steps = s.steps[1:]
			s.moveOn()
			s.mu.Unlock()
			return
		case s.steps[0].caller == caller:
			s.end("c%d makes the call %q, where the schedule has %q", caller, call, s.steps[0].call)
			s.mu.Unlock()
			f()
			return
		}
		moved := s.moved
		s.mu.Unlock()
		select {
		case <-moved:
		case <-timeout:
			s.mu.Lock()
			if !s.ended {
				s.t.Errorf("still waiting after 10s: c%d to %s, while the schedule has c%d to %s next", caller, call, s.steps[0].caller, s.steps[0].call)
			}
			s.end("a wait timed out")
			s.mu.Unlock()
		}
	}
}

// finish says that caller made its last call.
func (s *schedule) finish(caller int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.ContainsFunc(s.steps, func(st scheduled) bool { return st.caller == caller }) {
		s.end("c%d made no more calls", caller)
	}
}

// scheduledTraceJobs makes each call of caller to the store wait for its
// turn in the schedule.
type scheduledTraceJobs struct {
	oam.TraceJobStore
	schedule *schedule
	caller   int
}

func (s scheduledTraceJobs) TraceJob(ctx context.Context, ref tracefile.TraceReference) (job oam.TraceJob, version string, err error) {
	s.schedule.do(s.caller, "read job", func() { job, version, err = s.TraceJobStore.TraceJob(ctx, ref) })
	return job, version, err
}

func (s scheduledTraceJobs) PutTraceJob(ctx context.Context, job oam.TraceJob, version string) (next string, err error) {
	s.schedule.do(s.caller, "write job", func() { next, err = s.TraceJobStore.PutTraceJob(ctx, job, version) })
	return next, err
}

func (s scheduledTraceJobs) DeleteTraceJob(ctx context.Context, job oam.TraceJob, version string) (err error) {
	s.schedule.do(s.caller, "delete job", func() { err = s.TraceJobStore.DeleteTraceJob(ctx, job, version) })
	return err
}

func (s scheduledTraceJobs) TraceTarget(ctx context.Context, identity string) (target oam.TraceTarget, version string, err error) {
	s.schedule.do(s.caller, "read target", func() { target, version, err = s.TraceJobStore.TraceTarget(ctx, identity) })
	return target, version, err
}

func (s scheduledTraceJobs) PutTraceTarget(ctx context.Context, identity string, target oam.TraceTarget, version string) (next string, err error) {
	s.schedule.do(s.caller, "write target", func() { next, err = s.TraceJobStore.PutTraceTarget(ctx, identity, target, version) })
	return next, err
}

func (s scheduledTraceJobs) DeleteTraceTarget(ctx context.Context, identity, version string) (err error) {
	s.schedule.do(s.caller, "delete target", func() { err = s.TraceJobStore.DeleteTraceTarget(ctx, identity, version) })
	return err
}
