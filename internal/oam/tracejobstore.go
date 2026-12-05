package oam

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// TraceJob is a trace job: what the operator asked to trace, and what
// each S-CSCF and P-CSCF answered when the OAM activated the Trace
// Session of the job on it and deactivated it. The attributes have the
// names of the TraceJob of TS 28.622 4.3.30 and of its TraceConfig and
// TraceTarget (4.3.57, 4.3.76), in lower case with "_", as the Trace
// Sessions of the maintenance API have them.
type TraceJob struct {
	// TraceReference names the job and its Trace Session in every
	// network: the MCC and the MNC of the PLMN of the OAM, and a Trace ID
	// that the OAM chose (TS 32.422 5.6).
	TraceReference tracefile.TraceReference `json:"trace_reference"`
	// State is ACTIVE from the creation of the job, and DEACTIVATED once
	// the operator has deactivated it. It never goes back.
	State trace.State `json:"state"`
	// Parameters are what every activation of the job sends: the target
	// in its canonical form, and the interfaces as the operator listed
	// them, of which each role takes those it records.
	trace.Parameters
	// Operator is who asked for the job, as the request named them.
	Operator      string    `json:"operator,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	DeactivatedAt time.Time `json:"deactivated_at,omitzero"`
	// Nodes are the roles of the inventory that the job activates its
	// Trace Session on, in the order of the inventory, fixed when the job
	// is made.
	Nodes []TraceJobNode `json:"nodes"`
	// Claim is the random value that the attempt that made the job chose,
	// which the trace target of the subscriber names with the Trace
	// Reference while the job holds the subscriber. Two attempts that
	// choose one Trace Reference are told apart by it. The store keeps
	// it, and the API leaves it out (withoutClaim): it means nothing to
	// the operator. A job that the previous code wrote has none.
	Claim string `json:"claim,omitempty"`
}

// withoutClaim is the job as the API shows it.
func (j TraceJob) withoutClaim() TraceJob {
	j.Claim = ""
	return j
}

// TraceJobNode is a role of a node of the inventory that a trace job
// activates its Trace Session on, with what the node answered to the
// last activation and to the last deactivation that the OAM sent it.
type TraceJobNode struct {
	Node string `json:"node"`
	Role string `json:"role"`
	// URL is the node's maintenance listener when the job was made.
	URL          string        `json:"url"`
	Activation   *TraceJobStep `json:"activation,omitempty"`
	Deactivation *TraceJobStep `json:"deactivation,omitempty"`
}

// TraceJobStep is what a node answered to a request of a trace job:
// when the OAM had the answer, and why the request failed if it did. A
// request with no step has not been answered yet, for the OAM sent it
// to no node so far, or stopped before it wrote what the node said.
type TraceJobStep struct {
	At    time.Time  `json:"at"`
	Error *NodeError `json:"error,omitempty"`
	// NotInInventory says that the OAM sent nothing, as the inventory no
	// longer has the node with the role: an activation that failed, or a
	// deactivation that counts as done, since the OAM operates the node
	// no more.
	NotInInventory bool `json:"not_in_inventory,omitempty"`
}

func (s *TraceJobStep) succeeded() bool { return s != nil && s.Error == nil }

// answered says that the node itself answered with success, which a
// deactivation counted as done for a node out of the inventory is not.
func (s *TraceJobStep) answered() bool { return s.succeeded() && !s.NotInInventory }

// TraceTarget is what the store holds for a subscriber while a trace
// job traces them, so that one subscriber has one job at a time: the
// Trace Reference and the claim of the job.
type TraceTarget struct {
	TraceReference tracefile.TraceReference `json:"trace_reference"`
	// Claim is that of the job; a target that the previous code wrote
	// has none, which is the claim of no job that this code makes.
	Claim string `json:"claim,omitempty"`
}

// names says whether the target is that of job: the target names its
// Trace Reference and its claim.
func (t TraceTarget) names(job TraceJob) bool {
	return t.TraceReference == job.TraceReference && t.Claim == job.Claim
}

// ErrStale is the answer of a TraceJobStore to a write at a version that
// the item no longer has: another write changed it, made it or removed
// it since it was read.
var ErrStale = errors.New("the item has changed since it was read")

// TraceJobStore keeps the trace jobs, and the trace target of each
// subscriber that a job traces. Several OAM instances that share one
// store see the same jobs. Each write is a compare and swap: it names
// the version that the caller read, "" for an item that is not there,
// and is ErrStale when the item is no longer at that version, so that
// of two instances that write one item at once, one wins and the other
// reads the item again. Every write moves the version on, even one that
// writes what the item holds already. No operation walks every job but
// the list, which reads a page at a time.
type TraceJobStore interface {
	// TraceJob reads the job of ref and its version; ErrNotFound when
	// there is none.
	TraceJob(ctx context.Context, ref tracefile.TraceReference) (TraceJob, string, error)
	// PutTraceJob writes job, under its Trace Reference, if the job there
	// is at version, and returns the new version. A job with a claim is
	// made, with version "", once: its claim is drawn for that one
	// creation and never used for another, as the store tells the jobs of
	// one Trace Reference apart by it.
	PutTraceJob(ctx context.Context, job TraceJob, version string) (string, error)
	// DeleteTraceJob removes job, which the caller read or wrote at
	// version, if it is still at version. The store tells the job from
	// another of its Trace Reference by its claim.
	DeleteTraceJob(ctx context.Context, job TraceJob, version string) error
	// TraceJobs reads one page of the jobs in the order of their Trace
	// References: the jobs whose Trace References, in their 12 hex
	// digits, come after after, at most limit of them (none for a limit
	// below one), and the after of the next page, "" on the last one. A
	// store may count limit in entries of its own, of which a job may
	// have more than one, or a removal or a creation that stopped may
	// have left one with no job: a page may then hold fewer jobs than
	// limit, or none, with pages left.
	TraceJobs(ctx context.Context, after string, limit int) ([]TraceJob, string, error)
	// TraceTarget reads the trace target of the public user identity, in
	// its canonical form, and its version; ErrNotFound when there is
	// none.
	TraceTarget(ctx context.Context, identity string) (TraceTarget, string, error)
	// PutTraceTarget writes the trace target of the identity if it is at
	// version, and returns the new version.
	PutTraceTarget(ctx context.Context, identity string, t TraceTarget, version string) (string, error)
	// DeleteTraceTarget removes the trace target of the identity if it is
	// at version.
	DeleteTraceTarget(ctx context.Context, identity, version string) error
}

// FileTraceJobStore keeps the trace jobs of one OAM instance in a
// directory:
//
//	trace-jobs/<Trace Reference>.json           a job
//	trace-targets/<SHA-256 of identity>.json    the trace target of a subscriber
//
// A file holds the item and its version, a random value that each write
// changes. A write reads the file, compares the version and writes the
// whole file anew (replaceFile) while it holds the lock of the store, so
// a reader never sees half of one. A subscriber's file is named by the
// hash of the identity, as a SIP URI holds characters that a file name
// cannot and may be longer than a file name may be. The list reads the
// names of the directory of the jobs in their order, which are the
// Trace References.
//
// One OAM instance only: several instances that share the directory
// would each compare and write under their own lock, and could each
// make a job of one Trace Reference, or of one subscriber. Nothing stops
// a second instance on the directory, as nothing does for the other
// file stores of one instance (FileNtfSubscriptionStore,
// FileAlarmWatchStore). Several instances share a kvstore.Store instead
// (internal/kvstore/oamstore).
type FileTraceJobStore struct {
	jobs, targets string
	mu            sync.Mutex
}

// NewFileTraceJobStore uses dir, which it makes if need be. The jobs
// name the subscribers that they trace, so the directory is the OAM's
// own.
func NewFileTraceJobStore(dir string) (*FileTraceJobStore, error) {
	f := &FileTraceJobStore{jobs: filepath.Join(dir, "trace-jobs"), targets: filepath.Join(dir, "trace-targets")}
	for _, d := range []string{dir, f.jobs, f.targets} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	return f, nil
}

var _ TraceJobStore = (*FileTraceJobStore)(nil)

// fileItem is what a file of the store holds.
type fileItem[T any] struct {
	Version string `json:"version"`
	Item    T      `json:"item"`
}

// readFileItem reads the item of path and its version, with the lock of
// the store held: ErrNotFound when there is no file.
func readFileItem[T any](path string) (T, string, error) {
	var zero T
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return zero, "", ErrNotFound
	}
	if err != nil {
		return zero, "", err
	}
	var it fileItem[T]
	if err := json.Unmarshal(b, &it); err != nil || it.Version == "" {
		return zero, "", fmt.Errorf("oam: %s is not an item of the store: %v", path, err)
	}
	return it.Item, it.Version, nil
}

// versionOf is the version of the item of path, "" when there is none,
// with the lock of the store held.
func versionOf[T any](path string) (string, error) {
	_, version, err := readFileItem[T](path)
	if errors.Is(err, ErrNotFound) {
		return "", nil
	}
	return version, err
}

func putFileItem[T any](path string, item T, version string) (string, error) {
	current, err := versionOf[T](path)
	if err != nil {
		return "", err
	}
	if current != version {
		return "", ErrStale
	}
	next := randomHex(8)
	b, err := json.Marshal(fileItem[T]{Version: next, Item: item})
	if err != nil {
		return "", err
	}
	return next, replaceFile(path, b)
}

func deleteFileItem[T any](path, version string) error {
	current, err := versionOf[T](path)
	if err != nil {
		return err
	}
	if current == "" || current != version {
		return ErrStale
	}
	return os.Remove(path)
}

func (f *FileTraceJobStore) jobPath(ref tracefile.TraceReference) string {
	return filepath.Join(f.jobs, ref.String()+".json")
}

func (f *FileTraceJobStore) targetPath(identity string) string {
	sum := sha256.Sum256([]byte(identity))
	return filepath.Join(f.targets, hex.EncodeToString(sum[:])+".json")
}

func (f *FileTraceJobStore) TraceJob(_ context.Context, ref tracefile.TraceReference) (TraceJob, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return readFileItem[TraceJob](f.jobPath(ref))
}

func (f *FileTraceJobStore) PutTraceJob(_ context.Context, job TraceJob, version string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return putFileItem(f.jobPath(job.TraceReference), job, version)
}

func (f *FileTraceJobStore) DeleteTraceJob(_ context.Context, job TraceJob, version string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return deleteFileItem[TraceJob](f.jobPath(job.TraceReference), version)
}

func (f *FileTraceJobStore) TraceJobs(_ context.Context, after string, limit int) ([]TraceJob, string, error) {
	if limit < 1 {
		return []TraceJob{}, "", nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	entries, err := os.ReadDir(f.jobs)
	if err != nil {
		return nil, "", err
	}
	// os.ReadDir gives the names in their order, which is that of the
	// Trace References. The temporary files of replaceFile end in
	// .partial and are no jobs.
	var names []string
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || name <= after {
			continue
		}
		if _, err := tracefile.ParseTraceReference(name); err != nil {
			continue
		}
		names = append(names, name)
		if len(names) == limit {
			break
		}
	}
	jobs := []TraceJob{}
	for _, name := range names {
		job, _, err := readFileItem[TraceJob](filepath.Join(f.jobs, name+".json"))
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		jobs = append(jobs, job)
	}
	next := ""
	if len(names) == limit {
		next = names[len(names)-1]
	}
	return jobs, next, nil
}

func (f *FileTraceJobStore) TraceTarget(_ context.Context, identity string) (TraceTarget, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return readFileItem[TraceTarget](f.targetPath(identity))
}

func (f *FileTraceJobStore) PutTraceTarget(_ context.Context, identity string, t TraceTarget, version string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return putFileItem(f.targetPath(identity), t, version)
}

func (f *FileTraceJobStore) DeleteTraceTarget(_ context.Context, identity, version string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return deleteFileItem[TraceTarget](f.targetPath(identity), version)
}
