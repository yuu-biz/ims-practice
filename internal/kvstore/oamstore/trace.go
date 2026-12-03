package oamstore

import (
	"context"
	"errors"
	"fmt"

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
// and the sorted index trace-jobs of the Trace References of the jobs,
// which the list reads a page at a time. A new job is added to the index
// before it is written, and taken out of it after it is removed, so that
// the index holds every job: a member whose job is not there, as an
// instance that stopped between the two writes leaves, is skipped.

const traceJobsIndex = "trace-jobs"

var _ oam.TraceJobStore = (*Store)(nil)

func (s *Store) traceJobKey(ref tracefile.TraceReference) string {
	return s.c.Key("trace-job", ref.String())
}

func (s *Store) traceTargetKey(identity string) string { return s.c.Key("trace-target", identity) }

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
	if version == "" {
		if err := s.c.AddToIndex(ctx, traceJobsIndex, job.TraceReference.String()); err != nil {
			return "", err
		}
	}
	next, err := kvjson.CompareAndSwap(ctx, s.c, s.traceJobKey(job.TraceReference), version, job, 0)
	return next, storeError(err)
}

func (s *Store) DeleteTraceJob(ctx context.Context, ref tracefile.TraceReference, version string) error {
	if err := s.c.RemoveIf(ctx, s.traceJobKey(ref), version); err != nil {
		return storeError(err)
	}
	return s.c.RemoveFromIndex(ctx, traceJobsIndex, ref.String())
}

func (s *Store) TraceJobs(ctx context.Context, after string, limit int) ([]oam.TraceJob, string, error) {
	names, err := s.c.MembersAfter(ctx, traceJobsIndex, after, limit)
	if err != nil {
		return nil, "", err
	}
	jobs := []oam.TraceJob{}
	for _, name := range names {
		ref, err := tracefile.ParseTraceReference(name)
		if err != nil {
			return nil, "", fmt.Errorf("oamstore: the index of the trace jobs holds %q: %w", name, err)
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
	next := ""
	if limit > 0 && len(names) == limit {
		next = names[len(names)-1]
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
