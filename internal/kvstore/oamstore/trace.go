package oamstore

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/oam"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The keys of the trace jobs, after the prefix of the Config and "oam:":
//
//	trace-job:<Trace Reference>       oam.TraceJob, no time to live
//	trace-target:<public identity>    oam.TraceTarget of a subscriber that a job traces, no time to live
//
// and the sorted index trace-jobs, which the list reads a page at a
// time. A job is in it as its Trace Reference and its claim
// (traceJobMember), so that the removal of a job takes out its own
// member and not that of a newer job of the same Trace Reference. A new
// job is added to the index before it is written, and taken out of it
// after it is removed, so that the index holds the member of every job
// for as long as the job is there. The list reads the job of each Trace
// Reference of a page once, whatever claim its members name: a member
// whose job is not there, as an instance that stopped between the two
// writes of a removal leaves, adds nothing, and a page that ends at such
// a member of a Trace Reference whose job is there has read that job,
// which the next page, past every member of the Trace Reference, does
// not read again.

const traceJobsIndex = "trace-jobs"

// claimSeparator comes between the Trace Reference and the claim in a
// member of the index. Every member of a Trace Reference begins with its
// 12 hex digits, so the members of one Trace Reference come together, in
// the order of the Trace References.
const claimSeparator = ":"

var _ oam.TraceJobStore = (*Store)(nil)

func (s *Store) traceJobKey(ref tracefile.TraceReference) string {
	return s.c.Key("trace-job", ref.String())
}

func (s *Store) traceTargetKey(identity string) string { return s.c.Key("trace-target", identity) }

// traceJobMember is the member of job in the index. A job without a
// claim, which the code before the claim wrote, is its Trace Reference
// alone, as that code made it.
func traceJobMember(job oam.TraceJob) string {
	if job.Claim == "" {
		return job.TraceReference.String()
	}
	return job.TraceReference.String() + claimSeparator + job.Claim
}

// pastTraceReference is where the page after the Trace Reference after
// starts in the index: ";" is the byte after claimSeparator, so every
// member of after comes before it, and every member of a later Trace
// Reference after it.
func pastTraceReference(after string) string {
	if after == "" {
		return ""
	}
	return after + ";"
}

// storeError is the error of the interface for that of the store.
func storeError(err error) error {
	switch {
	case errors.Is(err, kvstore.ErrNotFound):
		return oam.ErrNotFound
	case errors.Is(err, kvstore.ErrConflict):
		return oam.ErrStale
	}
	return err
}

func (s *Store) TraceJob(ctx context.Context, ref tracefile.TraceReference) (oam.TraceJob, string, error) {
	var job oam.TraceJob
	version, err := kvjson.Read(ctx, s.c, s.traceJobKey(ref), &job)
	return job, version, storeError(err)
}

func (s *Store) PutTraceJob(ctx context.Context, job oam.TraceJob, version string) (string, error) {
	key := s.traceJobKey(job.TraceReference)
	if version != "" {
		next, err := kvjson.CompareAndSwap(ctx, s.c, key, version, job, 0)
		return next, storeError(err)
	}
	member := traceJobMember(job)
	if err := s.c.AddToIndex(ctx, traceJobsIndex, member); err != nil {
		return "", err
	}
	next, err := kvjson.CompareAndSwap(ctx, s.c, key, "", job, 0)
	if errors.Is(err, kvstore.ErrConflict) && job.Claim != "" {
		// Another job has the Trace Reference. The member names this one,
		// which no one writes, and would take a place in a page for good.
		// It is not the member of the job that is there, as a claim is used
		// for one creation only (oam.TraceJobStore); a second creation of
		// the same job would take out the member of the first. A job
		// without a claim shares its member with any other such job of its
		// Trace Reference, so that member stays.
		if err := s.c.RemoveFromIndex(ctx, traceJobsIndex, member); err != nil {
			return "", err
		}
	}
	return next, storeError(err)
}

func (s *Store) DeleteTraceJob(ctx context.Context, job oam.TraceJob, version string) error {
	if err := s.c.RemoveIf(ctx, s.traceJobKey(job.TraceReference), version); err != nil {
		return storeError(err)
	}
	return s.c.RemoveFromIndex(ctx, traceJobsIndex, traceJobMember(job))
}

func (s *Store) TraceJobs(ctx context.Context, after string, limit int) ([]oam.TraceJob, string, error) {
	members, err := s.c.MembersAfter(ctx, traceJobsIndex, pastTraceReference(after), limit)
	if err != nil {
		return nil, "", err
	}
	jobs := []oam.TraceJob{}
	last := ""
	for _, member := range members {
		name, _, _ := strings.Cut(member, claimSeparator)
		if name == last {
			continue
		}
		last = name
		ref, err := tracefile.ParseTraceReference(name)
		if err != nil {
			// err names the part before the claim alone: a claim reaches no
			// answer and no log.
			return nil, "", fmt.Errorf("oamstore: a member of the index of the trace jobs does not read: %w", err)
		}
		job, _, err := s.TraceJob(ctx, ref)
		if errors.Is(err, oam.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		jobs = append(jobs, job)
	}
	// The next page starts past every member of the Trace Reference that
	// this one ends at, whose job this page has read.
	next := ""
	if limit > 0 && len(members) == limit {
		next = last
	}
	return jobs, next, nil
}

func (s *Store) TraceTarget(ctx context.Context, identity string) (oam.TraceTarget, string, error) {
	var t oam.TraceTarget
	version, err := kvjson.Read(ctx, s.c, s.traceTargetKey(identity), &t)
	return t, version, storeError(err)
}

func (s *Store) PutTraceTarget(ctx context.Context, identity string, t oam.TraceTarget, version string) (string, error) {
	next, err := kvjson.CompareAndSwap(ctx, s.c, s.traceTargetKey(identity), version, t, 0)
	return next, storeError(err)
}

func (s *Store) DeleteTraceTarget(ctx context.Context, identity, version string) error {
	return storeError(s.c.RemoveIf(ctx, s.traceTargetKey(identity), version))
}
