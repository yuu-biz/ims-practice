package oamstore_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/kvstore/oamstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/storetest"
	"github.com/yuu-biz/ims-practice/internal/oam"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The tests below cut a removal of a trace job between its two writes,
// the removal of the job and that of its member of the list, as only a
// kvstore.Store sees them.

func jobOf(id byte, claim string) oam.TraceJob {
	return oam.TraceJob{
		TraceReference: tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 0, id}},
		State:          trace.Active,
		Parameters: trace.Parameters{
			TraceTarget:      trace.Target{TraceTargetType: trace.PublicID, TraceTargetValueList: []string{subscriber(int(id))}},
			TraceDepth:       trace.Maximum,
			TriggeringEvents: []trace.TriggeringEvent{trace.SIPSessionOrStandaloneTransaction},
			JobType:          trace.TraceOnly, TraceReportingFormat: trace.FileBased,
		},
		CreatedAt: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC),
		Nodes:     []oam.TraceJobNode{{Node: "scscf-1", Role: "scscf", URL: "http://scscf-1:8085"}},
		Claim:     claim,
	}
}

func put(t *testing.T, s oam.TraceJobStore, job oam.TraceJob) string {
	t.Helper()
	version, err := s.PutTraceJob(context.Background(), job, "")
	if err != nil {
		t.Fatalf("PutTraceJob(%s): %v", job.TraceReference, err)
	}
	return version
}

func remove(s oam.TraceJobStore, job oam.TraceJob, version string) error {
	return s.DeleteTraceJob(context.Background(), job, version)
}

// listed reads every page of limit jobs, and returns the Trace
// References and claims of the jobs in the order of the pages.
func listed(t *testing.T, s oam.TraceJobStore, limit int) []string {
	t.Helper()
	var got []string
	after := ""
	for pages := 0; ; pages++ {
		if pages > 20 {
			t.Fatalf("still paging after %d pages: %v", pages, got)
		}
		jobs, next, err := s.TraceJobs(context.Background(), after, limit)
		if err != nil {
			t.Fatalf("TraceJobs(%q, %d): %v", after, limit, err)
		}
		for _, j := range jobs {
			got = append(got, j.TraceReference.String()+"/"+j.Claim)
		}
		if next == "" {
			return got
		}
		if _, err := tracefile.ParseTraceReference(next); err != nil {
			t.Fatalf("next %q is no Trace Reference: %v", next, err)
		}
		after = next
	}
}

func entry(job oam.TraceJob) string { return job.TraceReference.String() + "/" + job.Claim }

// TestAJobMadeWhileAnotherOfItsTraceReferenceIsRemovedIsListed: a
// removes a job; after it has removed the job, and before it takes the
// job out of the list, b makes a new job of the same Trace Reference.
// The new job is in the list.
func TestAJobMadeWhileAnotherOfItsTraceReferenceIsRemovedIsListed(t *testing.T) {
	for _, backend := range storetest.Backends() {
		t.Run(backend.Name, func(t *testing.T) {
			kv := backend.New(t)
			cfg := kvjson.Config{Prefix: storetest.Prefix()}
			b := oamstore.New(kv, cfg)
			old, made := jobOf(1, "OLDCLAIM"), jobOf(1, "NEWCLAIM")
			version := put(t, b, old)
			// The removal writes twice: the job, then the list.
			a := oamstore.New(storetest.BeforeWrite(kv, 2, func() { put(t, b, made) }), cfg)
			if err := remove(a, old, version); err != nil {
				t.Fatal(err)
			}
			if got, _, err := b.TraceJob(context.Background(), made.TraceReference); err != nil || got.Claim != made.Claim {
				t.Fatalf("TraceJob = %+v, %v; want the new job", got, err)
			}
			if got := listed(t, b, 10); !slices.Equal(got, []string{entry(made)}) {
				t.Errorf("the list holds %v, want the new job, %v", got, entry(made))
			}
		})
	}
}

// TestTheListPagesPastWhatAStoppedRemovalLeft: an instance that stopped
// between the two writes of a removal leaves the job in the list with no
// job behind it. Job 2 is removed so and made again; job 4 is removed so
// and stays removed. Every page size lists each job once, in order.
func TestTheListPagesPastWhatAStoppedRemovalLeft(t *testing.T) {
	for _, backend := range storetest.Backends() {
		t.Run(backend.Name, func(t *testing.T) {
			kv := backend.New(t)
			cfg := kvjson.Config{Prefix: storetest.Prefix()}
			s := oamstore.New(kv, cfg)
			versions := map[byte]string{}
			for _, id := range []byte{1, 2, 3, 4, 5} {
				versions[id] = put(t, s, jobOf(id, "FIRST"))
			}
			for _, id := range []byte{2, 4} {
				stopping := oamstore.New(storetest.StopAfter(kv, 1), cfg)
				if err := remove(stopping, jobOf(id, "FIRST"), versions[id]); err == nil {
					t.Fatalf("the removal of job %d went on past the stop", id)
				}
			}
			again := jobOf(2, "SECOND")
			put(t, s, again)
			want := []string{entry(jobOf(1, "FIRST")), entry(again), entry(jobOf(3, "FIRST")), entry(jobOf(5, "FIRST"))}
			for limit := 1; limit <= 8; limit++ {
				if got := listed(t, s, limit); !slices.Equal(got, want) {
					t.Errorf("pages of %d: %v, want %v", limit, got, want)
				}
			}
		})
	}
}

// TestAJobListedByTheTraceReferenceAloneIsListed: the code before the
// claim was part of the list named a job in the list by its Trace
// Reference alone, a job with a claim as well as one without. Both are
// listed once, are removed, and their Trace References take new jobs.
func TestAJobListedByTheTraceReferenceAloneIsListed(t *testing.T) {
	for _, backend := range storetest.Backends() {
		t.Run(backend.Name, func(t *testing.T) {
			ctx := context.Background()
			kv := backend.New(t)
			cfg := kvjson.Config{Prefix: storetest.Prefix()}
			s := oamstore.New(kv, cfg)
			previous := kvjson.New(kv, cfg, "oam")
			jobs := []oam.TraceJob{jobOf(1, ""), jobOf(2, "CLAIMED")}
			versions := make([]string, len(jobs))
			for i, job := range jobs {
				if err := previous.AddToIndex(ctx, "trace-jobs", job.TraceReference.String()); err != nil {
					t.Fatal(err)
				}
				v, err := kvjson.CompareAndSwap(ctx, previous, previous.Key("trace-job", job.TraceReference.String()), "", job, 0)
				if err != nil {
					t.Fatal(err)
				}
				versions[i] = v
			}
			for limit := 1; limit <= 3; limit++ {
				if got := listed(t, s, limit); !slices.Equal(got, []string{entry(jobs[0]), entry(jobs[1])}) {
					t.Errorf("pages of %d: %v, want %v", limit, got, []string{entry(jobs[0]), entry(jobs[1])})
				}
			}
			for i, job := range jobs {
				if err := remove(s, job, versions[i]); err != nil {
					t.Fatal(err)
				}
			}
			if got := listed(t, s, 10); len(got) != 0 {
				t.Errorf("after the removals: %v, want none", got)
			}
			made := []oam.TraceJob{jobOf(1, "NEW"), jobOf(2, "NEW")}
			for _, job := range made {
				put(t, s, job)
			}
			if got := listed(t, s, 1); !slices.Equal(got, []string{entry(made[0]), entry(made[1])}) {
				t.Errorf("the new jobs: %v, want %v", got, []string{entry(made[0]), entry(made[1])})
			}
		})
	}
}

// TestAMemberThatDoesNotReadKeepsItsClaimOutOfTheError: the list fails
// on a member of the index that names no Trace Reference, and its error,
// which an answer and a log may carry, names the member without its
// claim.
func TestAMemberThatDoesNotReadKeepsItsClaimOutOfTheError(t *testing.T) {
	for _, backend := range storetest.Backends() {
		t.Run(backend.Name, func(t *testing.T) {
			ctx := context.Background()
			kv := backend.New(t)
			cfg := kvjson.Config{Prefix: storetest.Prefix()}
			if err := kvjson.New(kv, cfg, "oam").AddToIndex(ctx, "trace-jobs", "NOTAREF:SECRETCLAIM"); err != nil {
				t.Fatal(err)
			}
			_, _, err := oamstore.New(kv, cfg).TraceJobs(ctx, "", 10)
			if err == nil || !strings.Contains(err.Error(), "NOTAREF") || strings.Contains(err.Error(), "SECRETCLAIM") {
				t.Errorf("TraceJobs over a member that does not read: %v; want an error that names NOTAREF and not the claim", err)
			}
		})
	}
}
