package maintenance

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// TraceSessions are the Trace Sessions of a role that takes a
// management based activation from the element manager, as the S-CSCF
// and the P-CSCF do (TS 32.422 4.1.1.5, 4.1.3.4). *trace.Sessions is
// one. The API knows the parameters and the answers, and leaves where
// the role keeps its Trace Sessions to the role.
type TraceSessions interface {
	// Activate starts the Trace Session ref, or finds it active with the
	// same parameters, and says which.
	Activate(ctx context.Context, ref tracefile.TraceReference, p trace.Parameters) (trace.Session, bool, error)
	// Deactivate deactivates the Trace Session ref, whether the role
	// has it or not.
	Deactivate(ctx context.Context, ref tracefile.TraceReference) error
	// Session returns the Trace Session ref, active or deactivated.
	Session(ctx context.Context, ref tracefile.TraceReference) (trace.Session, error)
	// List returns one page of the active Trace Sessions, those whose
	// Trace References come after after, and the after of the next page.
	List(ctx context.Context, after string, limit int) ([]trace.Session, string, error)
}

// ErrNoTraceSessions is the answer for a role that the node runs and
// that takes no Trace Session, such as the TCE.
var ErrNoTraceSessions = errors.New("the role takes no Trace Sessions")

const (
	traceSessionsPattern = PathPrefix + "functions/{role}/trace-sessions"
	traceSessionPattern  = traceSessionsPattern + "/{traceReference}"
)

// TraceSessionsPath is the path of the Trace Sessions of a role.
func TraceSessionsPath(role string) string {
	return PathPrefix + "functions/" + url.PathEscape(role) + "/trace-sessions"
}

// TraceSessionPath is the path of one Trace Session of a role, which
// names it by the 12 hex digits of its Trace Reference.
func TraceSessionPath(role string, ref tracefile.TraceReference) string {
	return TraceSessionsPath(role) + "/" + ref.String()
}

// TraceSessionList is the answer to GET
// /maintenance/v1/functions/{role}/trace-sessions: one page of the
// active Trace Sessions of the role, in the order of their Trace
// References.
type TraceSessionList struct {
	TraceSessions []trace.Session `json:"trace_sessions"`
	// Next is the after of the next page, absent on the last one. A page
	// may hold fewer Trace Sessions than its limit with pages left, as
	// the role leaves out what a deactivation leaves in its list, so the
	// next page starts at Next and not after the last Trace Session.
	Next string `json:"next,omitempty"`
}

// MaxTraceSessionsLimit bounds the limit of a page of Trace Sessions,
// and is the limit of a request that names none, as the subscriptions
// of the HSS are paged. The role reads the Trace Session of each member
// of the page from its store, one read each.
const MaxTraceSessionsLimit = 1000

// limitParameter is the query parameter of the length of a page of
// Trace Sessions; afterParameter, where it starts, is the one of the
// alarm events.
const limitParameter = "limit"

// TraceSessionsQuery is the query of GET
// /maintenance/v1/functions/{role}/trace-sessions.
type TraceSessionsQuery struct {
	// After is the Trace Reference that the page before ended at, "" for
	// the first page.
	After string
	// Limit is how many members of the list the page reads, at most
	// MaxTraceSessionsLimit; 0 for that many.
	Limit int
}

// ParseTraceSessionsQuery reads the query of a request for a page of
// Trace Sessions. An unknown parameter is an error, as in the other
// queries of the API.
func ParseTraceSessionsQuery(q url.Values) (TraceSessionsQuery, error) {
	var query TraceSessionsQuery
	for name, values := range q {
		if len(values) != 1 {
			return TraceSessionsQuery{}, fmt.Errorf("%w: query parameter %s more than once", ErrInvalidRequest, name)
		}
		v := values[0]
		switch name {
		case afterParameter:
			if _, err := tracefile.ParseTraceReference(v); err != nil {
				return TraceSessionsQuery{}, fmt.Errorf("%w: after: %v", ErrInvalidRequest, err)
			}
			query.After = v
		case limitParameter:
			limit, err := strconv.Atoi(v)
			if err != nil || limit < 1 || limit > MaxTraceSessionsLimit {
				return TraceSessionsQuery{}, fmt.Errorf("%w: limit: %q is not a number from 1 to %d", ErrInvalidRequest, v, MaxTraceSessionsLimit)
			}
			query.Limit = limit
		default:
			return TraceSessionsQuery{}, fmt.Errorf("%w: unknown query parameter %s; the page takes %s and %s", ErrInvalidRequest, name, afterParameter, limitParameter)
		}
	}
	return query, nil
}

// Query is the query of a request for the page, which
// ParseTraceSessionsQuery reads back.
func (q TraceSessionsQuery) Query() url.Values {
	v := url.Values{}
	if q.After != "" {
		v.Set(afterParameter, q.After)
	}
	if q.Limit != 0 {
		v.Set(limitParameter, strconv.Itoa(q.Limit))
	}
	return v
}

// parseTraceReference reads the Trace Reference of the path of a Trace
// Session.
func parseTraceReference(s string) (tracefile.TraceReference, error) {
	ref, err := tracefile.ParseTraceReference(s)
	if err != nil {
		return tracefile.TraceReference{}, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	return ref, nil
}

// traceSessions are the Trace Sessions of role.
func (n *Node) traceSessions(role string) (TraceSessions, error) {
	m := n.roles[role]
	if m == nil {
		return nil, fmt.Errorf("%w: %q", ErrUnknownFunction, role)
	}
	if m.callbacks.TraceSessions == nil {
		return nil, fmt.Errorf("%w: %q", ErrNoTraceSessions, role)
	}
	return m.callbacks.TraceSessions, nil
}

// ActivateTraceSession activates the Trace Session ref of role with the
// parameters p, and says whether this request started it.
func (n *Node) ActivateTraceSession(ctx context.Context, role string, ref tracefile.TraceReference, p trace.Parameters) (trace.Session, bool, error) {
	sessions, err := n.traceSessions(role)
	if err != nil {
		return trace.Session{}, false, err
	}
	s, created, err := sessions.Activate(ctx, ref, p)
	if err != nil {
		return trace.Session{}, false, err
	}
	if created {
		n.log.Info("Trace Session activated", "role", role, "trace_reference", ref.String())
	}
	return s, created, nil
}

// DeactivateTraceSession deactivates the Trace Session ref of role.
func (n *Node) DeactivateTraceSession(ctx context.Context, role string, ref tracefile.TraceReference) error {
	sessions, err := n.traceSessions(role)
	if err != nil {
		return err
	}
	if err := sessions.Deactivate(ctx, ref); err != nil {
		return err
	}
	n.log.Info("Trace Session deactivated", "role", role, "trace_reference", ref.String())
	return nil
}

// TraceSession is the Trace Session ref of role.
func (n *Node) TraceSession(ctx context.Context, role string, ref tracefile.TraceReference) (trace.Session, error) {
	sessions, err := n.traceSessions(role)
	if err != nil {
		return trace.Session{}, err
	}
	return sessions.Session(ctx, ref)
}

// TraceSessions is the page of the active Trace Sessions of role that q
// asks for.
func (n *Node) TraceSessions(ctx context.Context, role string, q TraceSessionsQuery) (TraceSessionList, error) {
	sessions, err := n.traceSessions(role)
	if err != nil {
		return TraceSessionList{}, err
	}
	limit := q.Limit
	if limit == 0 {
		limit = MaxTraceSessionsLimit
	}
	page, next, err := sessions.List(ctx, q.After, limit)
	if err != nil {
		return TraceSessionList{}, err
	}
	return TraceSessionList{TraceSessions: page, Next: next}, nil
}
