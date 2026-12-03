package trace

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The answers to an activation that the Trace Sessions of the role
// conflict with. Each one is an ErrConflict.
var (
	ErrConflict = errors.New("conflicts with a Trace Session of the role")
	// ErrParametersDiffer: the Trace Reference names an active Trace
	// Session with other parameters. An activation names one Trace
	// Session, so another one needs another Trace Reference.
	ErrParametersDiffer = fmt.Errorf("%w: the Trace Reference is active with other parameters", ErrConflict)
	// ErrTargetTraced: another Trace Reference traces the target. A
	// subscriber has one Trace Session at a time here, so that the
	// target, which finds the Trace Session of a subscriber, names one.
	ErrTargetTraced = fmt.Errorf("%w: another Trace Session traces the subscriber", ErrConflict)
	// ErrDeactivated: the Trace Session of the Trace Reference has been
	// deactivated, and does not start again.
	ErrDeactivated = fmt.Errorf("%w: the Trace Session has been deactivated", ErrConflict)
)

var (
	// ErrNotFound: the role holds no Trace Session under the Trace
	// Reference, active or deactivated.
	ErrNotFound = errors.New("no such Trace Session")
	// ErrUsedUp: the Trace Session has given out every Trace Recording
	// Session Reference. A value given out twice would not be unique
	// within the Trace Session (TS 32.421 5.3.2), so the Trace Session
	// starts no more Trace Recording Sessions.
	ErrUsedUp = errors.New("the Trace Session has given out every Trace Recording Session Reference")
)

// deactivatedLifetime is how long the marker of a deactivated Trace
// Session lasts. While it lasts, an activation of its Trace Reference
// is turned down, so it must outlast every activation that the OAM
// server sent before the deactivation and that can still arrive, held
// up in the network or sent again by the HTTP client. It also keeps
// the Trace Recording Session References that the Trace Session gave
// out from being given out again under the same Trace Reference while
// a Trace Recording Session that was running at the deactivation goes
// on to its end, which TS 32.422 4.1.3.4 allows. A day is far longer
// than either.
const deactivatedLifetime = 24 * time.Hour

// listIndex is the name of the sorted index of the Trace References of
// the active Trace Sessions.
const listIndex = "trace-sessions"

// maxAttempts bounds the rounds of a write that other instances keep
// overtaking, as kvjson.Modify does.
const maxAttempts = 100

// Sessions are the Trace Sessions of one role in its store. Instances
// with the same store, prefix and NEType share them. It keeps nothing
// between calls, and is safe for concurrent use.
//
// Every operation returns the failure of the store, and never takes it
// for a Trace Session that is not there.
type Sessions struct {
	c  *kvjson.Client
	ne NEType
}

// New returns the Trace Sessions of the network elements of type ne on
// kv, under the keys of role ne.Role after cfg.Prefix.
func New(kv kvstore.Store, cfg kvjson.Config, ne NEType) *Sessions {
	return &Sessions{c: kvjson.New(kv, cfg, ne.Role), ne: ne}
}

// item is what the store holds under the key of a Trace Session.
type item struct {
	State State `json:"state"`
	// Parameters are those of the activation; the marker of a
	// deactivated Trace Session keeps the target only, so that a
	// deactivation sent again finds the target to remove.
	Parameters Parameters `json:"parameters"`
	// LastTraceRecordingSessionReference is the Trace Recording Session
	// Reference that the role gave out last, 2 octets (TS 32.422 5.7);
	// absent before the first. The marker forgets it.
	LastTraceRecordingSessionReference *uint16 `json:"last_trace_recording_session_reference,omitempty"`
}

func (s *Sessions) sessionKey(name string) string { return s.c.Key("trace-session", name) }

func (s *Sessions) targetKey(identity string) string { return s.c.Key("trace-target", identity) }

// read reads the item of the Trace Session name, and its version. It
// returns kvstore.ErrNotFound when there is none.
func (s *Sessions) read(ctx context.Context, name string) (item, string, error) {
	var it item
	version, err := kvjson.Read(ctx, s.c, s.sessionKey(name), &it)
	return it, version, err
}

// Activate starts the Trace Session ref with the parameters p, which
// the element manager sent (TS 32.422 4.1.1.5), and returns it as the
// role keeps it, with whether this call started it. An activation that
// names the same parameters as the active Trace Session ref starts
// nothing and answers the same, so that the element manager may send it
// again; the Trace Recording Session References given out so far do
// not count.
//
// It returns ErrInvalidParameters for parameters that this network
// element does not take, and an ErrConflict when the Trace Session ref
// is active with other parameters (ErrParametersDiffer), has been
// deactivated (ErrDeactivated), or another Trace Session traces the
// target (ErrTargetTraced).
//
// The writes come in this order: the target, the list, then the Trace
// Session. An instance that stops before the last leaves a target and
// a member of the list without a Trace Session, which are misses; the
// same activation sent again writes the Trace Session, and another
// activation for the same subscriber takes the target over.
func (s *Sessions) Activate(ctx context.Context, ref tracefile.TraceReference, p Parameters) (Session, bool, error) {
	p, err := s.ne.check(p)
	if err != nil {
		return Session{}, false, err
	}
	name := ref.String()
	session := Session{TraceReference: ref, State: Active, Parameters: p}
	// A Trace Session that refuses the activation refuses it before the
	// target is written, which would otherwise point a subscriber at a
	// Trace Session that does not trace it.
	held, _, err := s.read(ctx, name)
	switch {
	case errors.Is(err, kvstore.ErrNotFound):
	case err != nil:
		return Session{}, false, err
	default:
		if err := s.refuse(ctx, name, held, p); err != nil {
			return Session{}, false, err
		}
	}
	if err := s.claimTarget(ctx, p.target(), name); err != nil {
		return Session{}, false, err
	}
	if err := s.c.AddToIndex(ctx, listIndex, name); err != nil {
		return Session{}, false, err
	}
	for range maxAttempts {
		_, err := kvjson.CompareAndSwap(ctx, s.c, s.sessionKey(name), "", item{State: Active, Parameters: p}, 0)
		if err == nil {
			return session, true, nil
		}
		if !errors.Is(err, kvstore.ErrConflict) {
			return Session{}, false, err
		}
		held, _, err := s.read(ctx, name)
		if errors.Is(err, kvstore.ErrNotFound) {
			// Gone again since the write lost: a marker that ran out.
			continue
		}
		if err != nil {
			return Session{}, false, err
		}
		if err := s.refuse(ctx, name, held, p); err != nil {
			return Session{}, false, err
		}
		return session, false, nil
	}
	return Session{}, false, kvjson.ErrGaveUp
}

// refuse returns why the Trace Session name, held as it is, turns down
// an activation with the parameters p, or nil when it is active with
// them. An activation of a deactivated Trace Session removes the target
// and the member of the list that it or an earlier one wrote, since
// nothing else would. One that finds name active for another subscriber
// removes the target that it or an earlier one wrote for its own, if
// the target still points at name: that target would otherwise stay in
// the store until the next activation for the subscriber. The member of
// the list belongs to the active Trace Session, and so does the target
// when both name one subscriber.
func (s *Sessions) refuse(ctx context.Context, name string, held item, p Parameters) error {
	switch {
	case held.State == Deactivated:
		if err := s.forget(ctx, name, p.target()); err != nil {
			return err
		}
		return fmt.Errorf("%w: %s", ErrDeactivated, name)
	case !held.Parameters.equal(p):
		if held.Parameters.target() != p.target() {
			if err := s.c.RemoveIndexIf(ctx, s.targetKey(p.target()), name); err != nil {
				return err
			}
		}
		return fmt.Errorf("%w: %s", ErrParametersDiffer, name)
	}
	return nil
}

// claimTarget points the target identity at the Trace Session name. A
// target that points elsewhere is taken over when the Trace Session it
// points at does not trace identity, and is otherwise
// ErrTargetTraced. Each write is a compare and swap on the target as
// read, so that of two activations for one subscriber only one takes
// it.
func (s *Sessions) claimTarget(ctx context.Context, identity, name string) error {
	key := s.targetKey(identity)
	for range maxAttempts {
		held, version, err := s.c.ReadIndex(ctx, key)
		switch {
		case errors.Is(err, kvstore.ErrNotFound):
			version = ""
		case err != nil:
			return err
		case held == name:
			return nil
		default:
			traced, err := s.traces(ctx, held, identity)
			if err != nil {
				return err
			}
			if traced {
				return fmt.Errorf("%w: %s traces %s", ErrTargetTraced, held, identity)
			}
		}
		_, err = s.c.CompareAndSwapIndex(ctx, key, version, name, 0)
		if err == nil {
			return nil
		}
		if !errors.Is(err, kvstore.ErrConflict) {
			return err
		}
	}
	return kvjson.ErrGaveUp
}

// traces reports whether the Trace Session name is active and traces
// identity, which is what makes a target that points at it hold.
func (s *Sessions) traces(ctx context.Context, name, identity string) (bool, error) {
	held, _, err := s.read(ctx, name)
	if errors.Is(err, kvstore.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return held.State == Active && held.Parameters.target() == identity, nil
}

// Deactivate deactivates the Trace Session ref (TS 32.422 4.1.3.4). Its
// item becomes a marker for deactivatedLifetime, also when there is no
// Trace Session ref, so that an activation that arrives late is turned
// down; the target, if it still points at ref, and the member of the
// list go after it. A deactivation sent again does the same, and so
// finishes one that stopped halfway.
func (s *Sessions) Deactivate(ctx context.Context, ref tracefile.TraceReference) error {
	name := ref.String()
	key := s.sessionKey(name)
	for range maxAttempts {
		held, version, err := s.read(ctx, name)
		if errors.Is(err, kvstore.ErrNotFound) {
			held, version = item{}, ""
		} else if err != nil {
			return err
		}
		if held.State != Deactivated {
			marker := item{State: Deactivated, Parameters: Parameters{TraceTarget: held.Parameters.TraceTarget}}
			_, err = kvjson.CompareAndSwap(ctx, s.c, key, version, marker, deactivatedLifetime)
			if errors.Is(err, kvstore.ErrConflict) {
				continue
			}
			if err != nil {
				return err
			}
		}
		target := ""
		if t := held.Parameters.TraceTarget.TraceTargetValueList; len(t) == 1 {
			target = t[0]
		}
		return s.forget(ctx, name, target)
	}
	return kvjson.ErrGaveUp
}

// forget removes the target identity, if it still points at the
// deactivated Trace Session name, and name from the list. A target that
// another activation has taken over since stays: the removal compares
// the version that it read. An empty identity is a target that is not
// known.
func (s *Sessions) forget(ctx context.Context, name, identity string) error {
	if identity != "" {
		if err := s.c.RemoveIndexIf(ctx, s.targetKey(identity), name); err != nil {
			return err
		}
	}
	return s.c.RemoveFromIndex(ctx, listIndex, name)
}

// Session returns the Trace Session ref, active or deactivated, or
// ErrNotFound. A deactivated one shows while its marker lasts, with its
// target only.
func (s *Sessions) Session(ctx context.Context, ref tracefile.TraceReference) (Session, error) {
	held, _, err := s.read(ctx, ref.String())
	if errors.Is(err, kvstore.ErrNotFound) {
		return Session{}, fmt.Errorf("%w: %s", ErrNotFound, ref)
	}
	if err != nil {
		return Session{}, err
	}
	return Session{TraceReference: ref, State: held.State, Parameters: held.Parameters}, nil
}

// List returns the active Trace Sessions among at most limit members of
// the list that come after the Trace Reference after, in the order of
// the Trace References, and the after of the next page; "" when the
// list ends there. A page holds fewer Trace Sessions than its members
// when some of them have no active Trace Session, which a deactivation
// or an activation that stopped halfway leaves, so the next page starts
// where the list says and not after the last Trace Session.
func (s *Sessions) List(ctx context.Context, after string, limit int) ([]Session, string, error) {
	names, err := s.c.MembersAfter(ctx, listIndex, after, limit)
	if err != nil {
		return nil, "", err
	}
	sessions := []Session{}
	for _, name := range names {
		ref, err := tracefile.ParseTraceReference(name)
		if err != nil {
			return nil, "", fmt.Errorf("trace: the list holds %q: %w", name, err)
		}
		held, _, err := s.read(ctx, name)
		if errors.Is(err, kvstore.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		if held.State == Active {
			sessions = append(sessions, Session{TraceReference: ref, State: Active, Parameters: held.Parameters})
		}
	}
	next := ""
	if limit > 0 && len(names) == limit {
		next = names[len(names)-1]
	}
	return sessions, next, nil
}

// SessionOf returns the active Trace Session that traces the public user
// identity, in the form ims.CanonicalURI gives, and reports whether
// there is one. A target whose Trace Session is not there, has been
// deactivated, or traces another identity is none.
func (s *Sessions) SessionOf(ctx context.Context, identity string) (Session, bool, error) {
	name, _, err := s.c.ReadIndex(ctx, s.targetKey(identity))
	if errors.Is(err, kvstore.ErrNotFound) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, err
	}
	ref, err := tracefile.ParseTraceReference(name)
	if err != nil {
		return Session{}, false, fmt.Errorf("trace: the target of %s holds %q: %w", identity, name, err)
	}
	held, _, err := s.read(ctx, name)
	if errors.Is(err, kvstore.ErrNotFound) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, err
	}
	if held.State != Active || held.Parameters.target() != identity {
		return Session{}, false, nil
	}
	return Session{TraceReference: ref, State: Active, Parameters: held.Parameters}, true, nil
}

// NewTraceRecordingSession gives out the next Trace Recording Session
// Reference of the active Trace Session ref, and returns it with the
// parameters of the Trace Session, which the Trace Recording Session
// keeps a copy of. Each value goes to one Trace Recording Session (TS
// 32.421 5.3.2): the item is written back only if no other instance
// wrote it in between, and read again otherwise. A deactivation that
// comes in between is read too, and gives out nothing.
//
// It returns ErrNotFound when there is no Trace Session ref, an
// ErrDeactivated when it has been deactivated, and ErrUsedUp once it
// has given out the last value of 2 octets (TS 32.422 5.7).
func (s *Sessions) NewTraceRecordingSession(ctx context.Context, ref tracefile.TraceReference) (uint16, Parameters, error) {
	name := ref.String()
	noTTL := func(item) time.Duration { return 0 }
	written, err := kvjson.Modify(ctx, s.c, s.sessionKey(name), noTTL, func(it *item) error {
		if it.State != Active {
			return fmt.Errorf("%w: %s", ErrDeactivated, name)
		}
		var next uint16
		switch last := it.LastTraceRecordingSessionReference; {
		case last == nil:
		case *last == 0xFFFF:
			return fmt.Errorf("%w: %s", ErrUsedUp, name)
		default:
			next = *last + 1
		}
		it.LastTraceRecordingSessionReference = &next
		return nil
	})
	if errors.Is(err, kvstore.ErrNotFound) {
		return 0, Parameters{}, fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	if err != nil {
		return 0, Parameters{}, err
	}
	return *written.LastTraceRecordingSessionReference, written.Parameters, nil
}
