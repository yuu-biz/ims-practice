package oam

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/yuu-biz/ims-practice/internal/tce"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The files of a trace job are in the TCE, under the Trace Reference of
// the job. The OAM reads them there for the operator: the screen of the
// OAM is in a browser, which does not reach the TCE.

// TraceFiles reads the list of the files of the job of ref from the
// TCE: none before a node has sent one.
//
// SIMPLIFIED: TS 28.622 4.3.30.4, TS 32.442 5.3.1.1. A TraceJob emits
// notifyFileReady when a file of its Trace Session is ready, and
// notifyFilePreparationError when one could not be made, to the MnS
// consumers that subscribed to them. The OAM sends neither, and has no
// subscription to them: the TCE tells the OAM of no file, and the
// operator reads the list of a job when they open the job, which the
// OAM reads from the TCE then. The notifications are for an OSS, and the
// trace jobs are no service of the OAM towards an OSS.
func (s *Server) TraceFiles(ctx context.Context, ref tracefile.TraceReference) (tce.FileList, error) {
	if err := s.traceJobFound(ctx, ref); err != nil {
		return tce.FileList{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, s.nodeTimeout)
	defer cancel()
	return s.tce.files(ctx, ref)
}

// TraceFile reads the file fileName of the job of ref from the TCE, as
// the TCE received it.
func (s *Server) TraceFile(ctx context.Context, ref tracefile.TraceReference, fileName string) ([]byte, error) {
	if err := s.traceJobFound(ctx, ref); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, s.nodeTimeout)
	defer cancel()
	return s.tce.file(ctx, ref, fileName)
}

// TraceMessages reads the messages of the file fileName of the job of
// ref from the TCE, each with its SIP text.
func (s *Server) TraceMessages(ctx context.Context, ref tracefile.TraceReference, fileName string) (tce.MessageList, error) {
	if err := s.traceJobFound(ctx, ref); err != nil {
		return tce.MessageList{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, s.nodeTimeout)
	defer cancel()
	return s.tce.messages(ctx, ref, fileName)
}

func (s *Server) traceJobFound(ctx context.Context, ref tracefile.TraceReference) error {
	if err := s.traceJobsAvailable(); err != nil {
		return err
	}
	_, _, err := s.traceJob(ctx, ref)
	return err
}

// removable says why the job cannot be removed, if it cannot: it must be
// deactivated on every node, so that no node records for it any more.
func removable(job TraceJob) error {
	if job.State == trace.Active {
		return fmt.Errorf("%w: trace job %s is active; deactivate it first", ErrConflict, job.TraceReference)
	}
	if !job.deactivated() {
		var failed []string
		for _, n := range job.Nodes {
			if !n.Deactivation.succeeded() {
				failed = append(failed, n.Node+" ("+n.Role+")")
			}
		}
		return fmt.Errorf("%w: trace job %s is not deactivated on %s yet; resend it", ErrConflict, job.TraceReference, strings.Join(failed, ", "))
	}
	return nil
}

// DeleteTraceJob removes the job of ref, which every node has
// deactivated, and its files: first the files in the TCE, then the
// trace target of its subscriber if it still names the job, then the
// job. An OAM that stops in between leaves the job, which a removal
// again takes away; the TCE removes the files of a Trace Reference also
// when it has none.
func (s *Server) DeleteTraceJob(ctx context.Context, ref tracefile.TraceReference) error {
	if err := s.traceJobsAvailable(); err != nil {
		return err
	}
	job, _, err := s.traceJob(ctx, ref)
	if err != nil {
		return err
	}
	if err := removable(job); err != nil {
		return err
	}
	callCtx, cancel := context.WithTimeout(ctx, s.nodeTimeout)
	err = s.tce.deleteFiles(callCtx, ref)
	cancel()
	if err != nil {
		return err
	}
	if err := s.releaseTraceTarget(ctx, job); err != nil {
		return err
	}
	for range maxTraceAttempts {
		job, version, err := s.traceJob(ctx, ref)
		if errors.Is(err, ErrNotFound) {
			// Another removal came first.
			return nil
		}
		if err != nil {
			return err
		}
		if err := removable(job); err != nil {
			return err
		}
		if err := s.traceJobs.DeleteTraceJob(ctx, ref, version); !errors.Is(err, ErrStale) {
			if err == nil {
				s.log.Info("trace job removed", "trace_reference", ref.String())
			}
			return err
		}
	}
	return errTraceGaveUp
}

func (s *Server) traceFileRoutes(rt *routes) {
	one := PathPrefix + "trace-jobs/{traceReference}"
	rt.handle(http.MethodDelete, one, s.withTraceReference(func(w http.ResponseWriter, r *http.Request, ref tracefile.TraceReference) {
		if err := s.DeleteTraceJob(r.Context(), ref); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	rt.handle(http.MethodGet, one+"/files", s.withTraceReference(func(w http.ResponseWriter, r *http.Request, ref tracefile.TraceReference) {
		list, err := s.TraceFiles(r.Context(), ref)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	}))
	rt.handle(http.MethodGet, one+"/files/{fileName}", s.withTraceReference(func(w http.ResponseWriter, r *http.Request, ref tracefile.TraceReference) {
		b, err := s.TraceFile(r.Context(), ref, r.PathValue("fileName"))
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(b)
	}))
	rt.handle(http.MethodGet, one+"/files/{fileName}/messages", s.withTraceReference(func(w http.ResponseWriter, r *http.Request, ref tracefile.TraceReference) {
		list, err := s.TraceMessages(r.Context(), ref, r.PathValue("fileName"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	}))
}
