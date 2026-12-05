package oam

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/yuu-biz/ims-practice/internal/maintenance"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// A trace job is the management based activation of TS 32.422 4.1.1.5
// as the operator asks for it: the OAM, the element manager, activates
// one Trace Session on every S-CSCF and P-CSCF of the inventory, and
// deactivates it there when the operator deactivates the job (4.1.3.4).
// Making the job activates it, as making a TraceJob does in TS 28.622
// 4.3.30.1; its attributes never change after. A deactivated job stays,
// so that its files can still be read, until the operator removes it.
//
// The OAM fills in what TS 28.622 4.3.30.1 has the consumer that asks for
// the Trace Session fill in: the Trace Reference, of the PLMN of the OAM
// and a Trace ID that it chooses, and the address of the TCE. A job
// traces one public user identity, as the trace files do not name whom
// they trace, and the job is all that ties its Trace Reference to the
// subscriber.
//
// One subscriber has one job at a time that is not deactivated on every
// node: the store holds a trace target for the subscriber, written before
// the job and before any activation, and removed once every node has
// deactivated the job. Two activations of one subscriber that reach a
// node at once may both succeed there, so the OAM sends no second one
// while a first job holds the subscriber. An activation that is still on
// its way to a node when its job is deactivated there, and the
// subscriber given to another job, does no harm either: the node refuses
// an activation of a Trace Reference that it has deactivated for as long
// as its marker of the deactivation lasts, a day (internal/trace), far
// longer than any request of the OAM is on its way.
//
// Each attempt to make a job chooses a Trace Reference and a claim, a
// random value of its own, and writes both to the trace target and to
// the job. The target names a job when it names the Trace Reference and
// the claim of the job. Two attempts that choose the same Trace
// Reference are so two owners: the target that one of them wrote does
// not name the job of the other.
//
// The steps of making a job, and what is left when the OAM stops between
// two of them:
//
//  1. The trace target of the subscriber is written, naming the Trace
//     Reference and the claim of the attempt, only if the subscriber has
//     none, or has one that names no job: no job has its Trace
//     Reference, or the job that has it has another claim, traces
//     another subscriber, or is deactivated on every node. Such a target
//     is what an attempt that lost or an OAM that stopped left behind,
//     and the next job of the subscriber takes it over. Left alone, it
//     names no job, and the next job takes it over.
//  2. The job is written, only if its Trace Reference is free; otherwise
//     the OAM chooses another Trace Reference and claim and goes back to
//     1. Left alone, the job has no answer of any node: resending it
//     activates it, and deactivating it frees the subscriber.
//  3. The trace target is read again and, if it still names the job,
//     written again at the version read; if it names another job, or
//     none, this job is removed without an activation. An OAM instance
//     that took the target over between 1 and 2, having found no job,
//     made it name its own attempt, with the same Trace Reference or
//     another, and this job has lost. The write moves the version on, so
//     that an instance that read the target before the job was there,
//     and would take it over, fails, reads again, and finds the job.
//     Left alone after 3, the job is as after 2.
//  4. The trace target is read and written again as at 3 and, if it
//     still names the job, the activation goes to every node, and what
//     each answered is written to the job. A resend of an active job
//     does the same before it sends the activation. Left alone, some
//     nodes have the Trace Session and the job does not say so:
//     resending the job activates it on those that have no answer, and
//     is no harm on the others.
//
// Of the creations of one subscriber at once, in any order, exactly one
// makes its job and activates it, unless another request deactivates the
// job. After the write of 3, the target names that job until every node
// has deactivated it: a claim at a version read before the write fails, a
// claim that reads the target after it finds the job, and the writes of 3
// and of 4 for another job need the target to name that job. So at most
// one attempt passes 3. And one does: from the last change of the target
// on, it names the attempt that changed it, whose claim no other attempt
// writes. That attempt wrote its job, as one that cannot chooses again
// and changes the target once more, so its read at 3 finds its own claim.

// maxTraceAttempts bounds the rounds of a write to the trace jobs that
// other writers keep overtaking, and the Trace References that a new job
// tries, as kvjson.Modify bounds its rounds.
const maxTraceAttempts = 100

// errTraceGaveUp is a write to the trace jobs that lost maxTraceAttempts
// rounds.
var errTraceGaveUp = errors.New("the trace jobs kept changing under the write")

// PLMN is the network of the OAM, by its MCC and its MNC: three decimal
// digits, and two or three, as a Trace Reference carries them (TS 32.423
// B.1).
type PLMN struct {
	MCC, MNC string
}

// maxOperator bounds the operator of a trace job, in characters, as the
// maintenance API bounds that of an acknowledgement. No standard gives
// it a length; a person is named in far fewer, and the job keeps the
// name, which comes back in each page of up to 1000 jobs.
const maxOperator = 256

// checkOperator says why the OAM does not take operator, if it does not.
func checkOperator(operator string) error {
	if utf8.RuneCountInString(operator) > maxOperator {
		return fmt.Errorf("%w: operator is longer than %d characters", ErrInvalidRequest, maxOperator)
	}
	return nil
}

// tracedRoles are the network elements that take a management based
// activation from the OAM, with the interfaces each records (TS 32.422
// 5.5).
var tracedRoles = []trace.NEType{trace.SCSCF, trace.PCSCF}

// TraceJobRequest is the body of POST /oam/v1/trace-jobs: what the
// operator chooses of a job. The Trace Reference and the address of the
// TCE are the OAM's.
type TraceJobRequest struct {
	TraceTarget trace.Target `json:"trace_target"`
	TraceDepth  trace.Depth  `json:"trace_depth"`
	// ListOfInterfaces names interfaces of the S-CSCF and of the P-CSCF.
	// Each role records those of the list that it has (TS 32.422 5.5),
	// and the job leaves out a role that has none of them. Left out, each
	// role records all of its own.
	ListOfInterfaces     []trace.Interface       `json:"list_of_interfaces,omitempty"`
	TriggeringEvents     []trace.TriggeringEvent `json:"triggering_events"`
	JobType              trace.JobType           `json:"job_type"`
	TraceReportingFormat trace.ReportingFormat   `json:"trace_reporting_format"`
	Operator             string                  `json:"operator,omitempty"`
}

// TraceJobAction is the body of the deactivation and of the resend of a
// job; it may be left out.
type TraceJobAction struct {
	Operator string `json:"operator,omitempty"`
}

// TraceJobList is the answer to GET /oam/v1/trace-jobs: one page of the
// jobs, in the order of their Trace References.
type TraceJobList struct {
	TraceJobs []TraceJob `json:"trace_jobs"`
	// Next is the after of the next page, absent on the last one.
	Next string `json:"next,omitempty"`
}

func (j TraceJob) target() string { return j.TraceTarget.TraceTargetValueList[0] }

// deactivated says that the job is deactivated and that every node has
// answered a deactivation with success, so that none has the Trace
// Session active any more.
func (j TraceJob) deactivated() bool {
	if j.State != trace.Deactivated {
		return false
	}
	for _, n := range j.Nodes {
		if !n.Deactivation.succeeded() {
			return false
		}
	}
	return true
}

// neType is the network element of role, if it takes Trace Sessions.
func neType(role string) (trace.NEType, bool) {
	for _, ne := range tracedRoles {
		if ne.Role == role {
			return ne, true
		}
	}
	return trace.NEType{}, false
}

// interfacesOf returns the interfaces of list that ne records, nil when
// the list is empty, which leaves every interface of ne. ok is false
// when ne records none of a list that is not empty.
func interfacesOf(ne trace.NEType, list []trace.Interface) (interfaces []trace.Interface, ok bool) {
	if len(list) == 0 {
		return nil, true
	}
	for _, in := range list {
		if slices.Contains(ne.Interfaces, in) {
			interfaces = append(interfaces, in)
		}
	}
	return interfaces, len(interfaces) > 0
}

// parametersOf are the parameters of the activation of the job on role.
func (j TraceJob) parametersOf(role string) trace.Parameters {
	p := j.Parameters
	ne, _ := neType(role)
	p.ListOfInterfaces, _ = interfacesOf(ne, p.ListOfInterfaces)
	return p
}

// checkTraceJobRequest returns the parameters of the job that req asks
// for, without the address of the TCE, or why the OAM does not make it.
// It refuses what every S-CSCF and P-CSCF would refuse, before any of
// them is asked, and a target that is not test data.
func checkTraceJobRequest(req TraceJobRequest) (trace.Parameters, error) {
	invalid := func(format string, a ...any) (trace.Parameters, error) {
		return trace.Parameters{}, fmt.Errorf("%w: "+format, append([]any{ErrInvalidRequest}, a...)...)
	}
	switch t := req.TraceTarget; {
	case t.TraceTargetType != trace.PublicID:
		return invalid("trace_target.trace_target_type %q is not %s, the public user identity that the S-CSCF and the P-CSCF trace",
			t.TraceTargetType, trace.PublicID)
	case len(t.TraceTargetValueList) != 1:
		return invalid("trace_target.trace_target_value_list holds %d public user identities, and a job traces one: "+
			"the files do not name the subscriber, and the job is what tells whose they are", len(t.TraceTargetValueList))
	}
	identity, err := targetIdentity(req.TraceTarget.TraceTargetValueList[0])
	if err != nil {
		return invalid("trace_target.trace_target_value_list: %v", err)
	}
	if req.TraceDepth != trace.Maximum && req.TraceDepth != trace.MaximumWithoutVendorSpecificExtension {
		return invalid("trace_depth %q: the S-CSCF and the P-CSCF record %s or %s, whole messages in their encoded form",
			req.TraceDepth, trace.Maximum, trace.MaximumWithoutVendorSpecificExtension)
	}
	var known []trace.Interface
	for _, ne := range tracedRoles {
		for _, in := range ne.Interfaces {
			if !slices.Contains(known, in) {
				known = append(known, in)
			}
		}
	}
	for i, in := range req.ListOfInterfaces {
		if !slices.Contains(known, in) {
			return invalid("list_of_interfaces: the S-CSCF and the P-CSCF record %q, not %q", known, in)
		}
		if slices.Contains(req.ListOfInterfaces[:i], in) {
			return invalid("list_of_interfaces: %q twice", in)
		}
	}
	if !slices.Equal(req.TriggeringEvents, []trace.TriggeringEvent{trace.SIPSessionOrStandaloneTransaction}) {
		return invalid("triggering_events %q: an IMS network element has one triggering event, %s",
			req.TriggeringEvents, trace.SIPSessionOrStandaloneTransaction)
	}
	if req.JobType != trace.TraceOnly {
		return invalid("job_type %q: a job here is %s", req.JobType, trace.TraceOnly)
	}
	if req.TraceReportingFormat != trace.FileBased {
		return invalid("trace_reporting_format %q: a job here reports in files, %s", req.TraceReportingFormat, trace.FileBased)
	}
	if err := checkOperator(req.Operator); err != nil {
		return trace.Parameters{}, err
	}
	p := trace.Parameters{
		TraceTarget:          trace.Target{TraceTargetType: trace.PublicID, TraceTargetValueList: []string{identity}},
		TraceDepth:           req.TraceDepth,
		TriggeringEvents:     req.TriggeringEvents,
		JobType:              req.JobType,
		TraceReportingFormat: req.TraceReportingFormat,
	}
	if len(req.ListOfInterfaces) > 0 {
		p.ListOfInterfaces = req.ListOfInterfaces
	}
	return p, nil
}

// targetIdentity returns the public user identity s in the form that
// the OAM keeps and sends, or why the OAM traces no such subscriber. The
// form is the one each node keeps (trace.PublicIdentity), and each node
// checks it again with that rule when it comes, so it must read again as
// itself: a form that the rule refuses would make a job that no node
// ever activates. One such is an identity close to the length bound of
// the rule whose host is an IPv4-mapped address in hexadecimal, such as
// [::ffff:c000:201]: the canonical form writes the low 32 bits in dotted
// decimal, [::ffff:192.0.2.1], and can be longer than the bound.
func targetIdentity(s string) (string, error) {
	identity, err := trace.PublicIdentity(s)
	if err != nil {
		return "", err
	}
	if again, err := trace.PublicIdentity(identity); err != nil || again != identity {
		return "", fmt.Errorf("%q has the canonical form %q, which the nodes do not take as a public user identity", s, identity)
	}
	if err := checkPublicIdentity(identity); err != nil {
		return "", err
	}
	return identity, nil
}

// traceJobsAvailable says why the OAM makes no trace jobs, if it does
// not.
func (s *Server) traceJobsAvailable() error {
	switch {
	case s.traceJobs == nil:
		return fmt.Errorf("%w: no store of trace jobs", ErrUnavailable)
	case s.plmn == (PLMN{}):
		return fmt.Errorf("%w: no PLMN, whose MCC and MNC begin each Trace Reference", ErrUnavailable)
	case s.tce == nil:
		return fmt.Errorf("%w: no TCE", ErrUnavailable)
	}
	return nil
}

// traceJobNodes are the roles of the inventory that a job of the
// interfaces list goes to.
func (s *Server) traceJobNodes(list []trace.Interface) []TraceJobNode {
	var nodes []TraceJobNode
	for _, e := range s.nodes {
		for _, role := range e.Roles {
			if ne, ok := neType(role); ok {
				if _, ok := interfacesOf(ne, list); ok {
					nodes = append(nodes, TraceJobNode{Node: e.Name, Role: role, URL: e.URL})
				}
			}
		}
	}
	return nodes
}

// endpointOf is where a request of a job goes for n: the URL that the
// inventory has for the node now. ok is false when the inventory no
// longer has the node with the role of n: the OAM operates it no more,
// and sends it nothing.
func (s *Server) endpointOf(n TraceJobNode) (e Endpoint, ok bool) {
	node, ok := s.byName[n.Node]
	if !ok || !slices.Contains(node.Roles, n.Role) {
		return Endpoint{}, false
	}
	return Endpoint{Name: n.Node, Roles: []string{n.Role}, URL: node.URL}, true
}

// tceAddress is the IP address of the TCE that a new job sends the
// nodes: the host of the URL of the TCE, or the address that the name
// resolves to now, which the job then keeps. Of several, it is the
// lowest that a node takes (trace.CollectionEntityAddress), IPv4 before
// IPv6, so that the choice does not follow the order of the answer of
// the DNS server, which may rotate it.
func (s *Server) tceAddress(ctx context.Context) (netip.Addr, error) {
	if s.tce.addr.IsValid() {
		return s.tce.addr, nil
	}
	ctx, cancel := context.WithTimeout(ctx, s.nodeTimeout)
	defer cancel()
	addrs, err := s.lookupNetIP(ctx, "ip", s.tce.host)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("%w: the name of the TCE, %s, does not resolve: %v", ErrUpstream, s.tce.host, err)
	}
	var usable []netip.Addr
	for _, a := range addrs {
		if a, err := trace.CollectionEntityAddress(a); err == nil {
			usable = append(usable, a)
		}
	}
	if len(usable) == 0 {
		return netip.Addr{}, fmt.Errorf("%w: the name of the TCE, %s, resolves to %v, none of which a node sends the trace files to", ErrUpstream, s.tce.host, addrs)
	}
	return slices.MinFunc(usable, netip.Addr.Compare), nil
}

// randomTraceID is a Trace ID of 3 random octets (TS 32.422 5.6).
func randomTraceID() [3]byte {
	var id [3]byte
	_, _ = rand.Read(id[:])
	return id
}

// CreateTraceJob makes the job that req asks for, which activates it,
// and returns it with what each node answered. It is ErrConflict when
// another job traces the subscriber.
func (s *Server) CreateTraceJob(ctx context.Context, req TraceJobRequest) (TraceJob, error) {
	if err := s.traceJobsAvailable(); err != nil {
		return TraceJob{}, err
	}
	p, err := checkTraceJobRequest(req)
	if err != nil {
		return TraceJob{}, err
	}
	nodes := s.traceJobNodes(p.ListOfInterfaces)
	if len(nodes) == 0 {
		return TraceJob{}, fmt.Errorf("%w: no node of the inventory has a role that records the interfaces of the job", ErrUnavailable)
	}
	if p.TraceCollectionEntityIPAddress, err = s.tceAddress(ctx); err != nil {
		return TraceJob{}, err
	}
	job := TraceJob{State: trace.Active, Parameters: p, Operator: req.Operator, CreatedAt: s.now().UTC(), Nodes: nodes}
	if err := s.makeTraceJob(ctx, &job); err != nil {
		return TraceJob{}, err
	}
	s.log.Info("trace job created", "trace_reference", job.TraceReference.String(), "nodes", len(job.Nodes), "operator", req.Operator)
	job, err = s.pushTraceJob(ctx, job)
	if errors.Is(err, ErrNotFound) {
		// Another request deactivated the job on every node, and removed
		// it, before this one wrote what the nodes answered: there is no
		// job to answer with.
		return TraceJob{}, fmt.Errorf("%w: trace job %s was deactivated and removed by another request while this one activated it",
			ErrConflict, job.TraceReference)
	}
	return job, err
}

// makeTraceJob writes the job and the trace target of its subscriber,
// steps 1 to 3 of the comment above, with the Trace Reference that it
// chooses.
func (s *Server) makeTraceJob(ctx context.Context, job *TraceJob) error {
	for range maxTraceAttempts {
		job.TraceReference = tracefile.TraceReference{MCC: s.plmn.MCC, MNC: s.plmn.MNC, TraceID: s.traceID()}
		// 128 random bits: two attempts that chose one Trace Reference for
		// one subscriber at once do not choose one claim too.
		job.Claim = rand.Text()
		if err := s.claimTraceTarget(ctx, *job); err != nil {
			return err
		}
		version, err := s.traceJobs.PutTraceJob(ctx, *job, "")
		if errors.Is(err, ErrStale) {
			// Another job has the Trace Reference. If it traces another
			// subscriber, the next round finds the claim naming it and takes
			// the claim over for another Trace Reference. If it traces this
			// one, another request chose the same Trace Reference and wrote
			// its job first: the next round finds that job holding the
			// subscriber if the target names it, and takes the target over
			// if not.
			continue
		}
		if err != nil {
			return err
		}
		err = s.holdTraceTarget(ctx, *job)
		if errors.Is(err, ErrConflict) {
			if err := s.traceJobs.DeleteTraceJob(ctx, job.TraceReference, version); err != nil {
				s.log.Warn("a trace job that lost its subscriber to another stays, never activated",
					"trace_reference", job.TraceReference.String(), "error", err.Error())
			}
		}
		return err
	}
	return fmt.Errorf("oam: no free Trace Reference in %d tries", maxTraceAttempts)
}

// claimTraceTarget writes the trace target of the subscriber of job,
// naming the job, if the subscriber has none, or one that holds no more
// (step 1). It is ErrConflict when a job traces the subscriber.
func (s *Server) claimTraceTarget(ctx context.Context, job TraceJob) error {
	identity := job.target()
	for range maxTraceAttempts {
		held, version, err := s.traceJobs.TraceTarget(ctx, identity)
		switch {
		case errors.Is(err, ErrNotFound):
			version = ""
		case err != nil:
			return err
		default:
			holds, err := s.targetHolds(ctx, identity, held)
			if err != nil {
				return err
			}
			if holds {
				return fmt.Errorf("%w: %s is the target of trace job %s, which is active or not deactivated on every node yet",
					ErrConflict, identity, held.TraceReference)
			}
		}
		target := TraceTarget{TraceReference: job.TraceReference, Claim: job.Claim}
		if _, err := s.traceJobs.PutTraceTarget(ctx, identity, target, version); !errors.Is(err, ErrStale) {
			return err
		}
	}
	return errTraceGaveUp
}

// holdTraceTarget writes the trace target of the subscriber of job
// again, at the version that it has, if it names the job: at step 3, and
// before each activation. It is ErrConflict when the target names
// another job, or none. The claim decides, not the version that step 1
// left: another attempt that chose the same Trace Reference may have
// taken the target over since, and the target then names the Trace
// Reference of the job but not the job; and a resend writes the target
// of a job that holds its subscriber again, which moves the version on.
func (s *Server) holdTraceTarget(ctx context.Context, job TraceJob) error {
	for range maxTraceAttempts {
		held, version, err := s.traceJobs.TraceTarget(ctx, job.target())
		switch {
		case errors.Is(err, ErrNotFound), err == nil && !held.names(job):
			return fmt.Errorf("%w: while trace job %s was made, another request claimed %s, or freed it", ErrConflict, job.TraceReference, job.target())
		case err != nil:
			return err
		}
		if _, err := s.traceJobs.PutTraceTarget(ctx, job.target(), held, version); !errors.Is(err, ErrStale) {
			return err
		}
	}
	return errTraceGaveUp
}

// targetHolds says whether the trace target held still keeps identity
// from another job: whether the job of its Trace Reference is there, is
// the job that it names, traces identity and is not deactivated on every
// node.
func (s *Server) targetHolds(ctx context.Context, identity string, held TraceTarget) (bool, error) {
	job, _, err := s.traceJobs.TraceJob(ctx, held.TraceReference)
	switch {
	case errors.Is(err, ErrNotFound):
		return false, nil
	case err != nil:
		return false, err
	}
	return held.names(job) && job.target() == identity && !job.deactivated(), nil
}

// releaseTraceTarget removes the trace target of the subscriber of the
// job, if it still names the job.
func (s *Server) releaseTraceTarget(ctx context.Context, job TraceJob) error {
	for range maxTraceAttempts {
		held, version, err := s.traceJobs.TraceTarget(ctx, job.target())
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if !held.names(job) {
			return nil
		}
		if err := s.traceJobs.DeleteTraceTarget(ctx, job.target(), version); !errors.Is(err, ErrStale) {
			return err
		}
	}
	return errTraceGaveUp
}

// traceJob reads the job of ref and its version.
func (s *Server) traceJob(ctx context.Context, ref tracefile.TraceReference) (TraceJob, string, error) {
	job, version, err := s.traceJobs.TraceJob(ctx, ref)
	if errors.Is(err, ErrNotFound) {
		return TraceJob{}, "", fmt.Errorf("%w: no trace job %s", ErrNotFound, ref)
	}
	return job, version, err
}

// changeTraceJob lets change change the job of ref and writes it back,
// and reads it again when another write came in between; change may so
// run more than once. A change that says it changed nothing writes
// nothing.
func (s *Server) changeTraceJob(ctx context.Context, ref tracefile.TraceReference, change func(*TraceJob) bool) (TraceJob, error) {
	for range maxTraceAttempts {
		job, version, err := s.traceJob(ctx, ref)
		if err != nil {
			return TraceJob{}, err
		}
		if !change(&job) {
			return job, nil
		}
		if _, err := s.traceJobs.PutTraceJob(ctx, job, version); !errors.Is(err, ErrStale) {
			return job, err
		}
	}
	return TraceJob{}, errTraceGaveUp
}

// pushTraceJob sends what the state of the job asks of each node that
// has not answered it with success: the activation of an active job, the
// deactivation of a deactivated one. It writes what each node answered
// to the job, and once every node has deactivated a deactivated job,
// frees its subscriber. It returns the job as it is then.
//
// A node that the inventory no longer has with its role is sent nothing:
// its activation fails, and its deactivation counts as done, so that a
// node that the operator took out of the inventory, which may never
// answer again, does not hold the subscriber for good. A node that is in
// the inventory and does not answer holds it until it answers. One that
// comes back into the inventory is sent the deactivation again.
func (s *Server) pushTraceJob(ctx context.Context, job TraceJob) (TraceJob, error) {
	activate := job.State == trace.Active
	var pending, gone []TraceJobNode
	var targets []Endpoint
	for _, n := range job.Nodes {
		step := n.Deactivation
		if activate {
			step = n.Activation
		}
		e, managed := s.endpointOf(n)
		switch {
		case !managed && activate && (step == nil || !step.NotInInventory),
			!managed && !activate && !step.succeeded():
			gone = append(gone, n)
		case managed && activate && !step.succeeded(),
			managed && !activate && !step.answered():
			pending = append(pending, n)
			targets = append(targets, e)
		}
	}
	if activate && len(pending) > 0 {
		// A job that lost its subscriber to another while it was made
		// (step 3 of the comment above) is never activated. The target is
		// written again, as at step 3, and not only read: a resend may
		// come while the job is made, and an instance that read the target
		// before the job was there, and would take it over, must fail
		// after the activation has gone out.
		err := s.holdTraceTarget(ctx, job)
		if errors.Is(err, ErrConflict) {
			return job, fmt.Errorf("%w: trace job %s does not hold its subscriber, whom another job may trace; deactivate it",
				ErrConflict, job.TraceReference)
		}
		if err != nil {
			return job, err
		}
	}
	if len(pending)+len(gone) > 0 {
		var answers FanOut[struct{}]
		if len(targets) > 0 {
			answers = fanOut(ctx, s, targets, func(ctx context.Context, c *maintenance.Client, e Endpoint) (struct{}, error) {
				if activate {
					_, _, err := c.ActivateTraceSession(ctx, e.Roles[0], job.TraceReference, job.parametersOf(e.Roles[0]))
					return struct{}{}, err
				}
				return struct{}{}, c.DeactivateTraceSession(ctx, e.Roles[0], job.TraceReference)
			})
		}
		at := s.now().UTC()
		type function struct{ node, role string }
		steps := map[function]*TraceJobStep{}
		for k, a := range answers.Nodes {
			steps[function{pending[k].Node, pending[k].Role}] = &TraceJobStep{At: at, Error: a.Error}
		}
		for _, n := range gone {
			step := &TraceJobStep{At: at, NotInInventory: true}
			if activate {
				step.Error = &NodeError{Error: fmt.Sprintf("the inventory has no node %s with the role %s, so the OAM sent nothing", n.Node, n.Role)}
			}
			steps[function{n.Node, n.Role}] = step
		}
		var err error
		job, err = s.changeTraceJob(ctx, job.TraceReference, func(j *TraceJob) bool {
			for i, n := range j.Nodes {
				step, ok := steps[function{n.Node, n.Role}]
				switch {
				case !ok:
				case activate:
					j.Nodes[i].Activation = step
				case !n.Deactivation.answered():
					// A node that answered a deactivation with success has
					// the Trace Session deactivated for good, whatever an
					// earlier deactivation that ends later says.
					j.Nodes[i].Deactivation = step
				}
			}
			return true
		})
		if err != nil {
			return job, err
		}
	}
	if job.deactivated() {
		if err := s.releaseTraceTarget(ctx, job); err != nil {
			return job, err
		}
	}
	return job, nil
}

// TraceJob reads the job of ref.
func (s *Server) TraceJob(ctx context.Context, ref tracefile.TraceReference) (TraceJob, error) {
	if err := s.traceJobsAvailable(); err != nil {
		return TraceJob{}, err
	}
	job, _, err := s.traceJob(ctx, ref)
	return job, err
}

// TraceJobs reads the page of the jobs that q asks for.
func (s *Server) TraceJobs(ctx context.Context, q maintenance.TraceSessionsQuery) (TraceJobList, error) {
	if err := s.traceJobsAvailable(); err != nil {
		return TraceJobList{}, err
	}
	limit := q.Limit
	if limit == 0 {
		limit = maintenance.MaxTraceSessionsLimit
	}
	jobs, next, err := s.traceJobs.TraceJobs(ctx, q.After, limit)
	return TraceJobList{TraceJobs: jobs, Next: next}, err
}

// DeactivateTraceJob deactivates the job of ref, and sends the
// deactivation to each of its nodes that has not deactivated it yet. The
// same request again sends it to those that failed, as ResendTraceJob
// does.
func (s *Server) DeactivateTraceJob(ctx context.Context, ref tracefile.TraceReference, operator string) (TraceJob, error) {
	if err := s.traceJobsAvailable(); err != nil {
		return TraceJob{}, err
	}
	if err := checkOperator(operator); err != nil {
		return TraceJob{}, err
	}
	job, err := s.changeTraceJob(ctx, ref, func(j *TraceJob) bool {
		if j.State == trace.Deactivated {
			return false
		}
		j.State, j.DeactivatedAt = trace.Deactivated, s.now().UTC()
		return true
	})
	if err != nil {
		return TraceJob{}, err
	}
	s.log.Info("trace job deactivated", "trace_reference", ref.String(), "operator", operator)
	return s.pushTraceJob(ctx, job)
}

// ResendTraceJob sends the request that the state of the job of ref asks
// for again, to each node that has not answered it with success: the
// activation of an active job, the deactivation of a deactivated one.
// Both may reach a node more than once and change nothing the second
// time.
func (s *Server) ResendTraceJob(ctx context.Context, ref tracefile.TraceReference, operator string) (TraceJob, error) {
	if err := s.traceJobsAvailable(); err != nil {
		return TraceJob{}, err
	}
	if err := checkOperator(operator); err != nil {
		return TraceJob{}, err
	}
	job, _, err := s.traceJob(ctx, ref)
	if err != nil {
		return TraceJob{}, err
	}
	s.log.Info("trace job resent", "trace_reference", ref.String(), "state", string(job.State), "operator", operator)
	return s.pushTraceJob(ctx, job)
}

// pathTraceReference reads the Trace Reference of the path of a job.
func pathTraceReference(r *http.Request) (tracefile.TraceReference, error) {
	ref, err := tracefile.ParseTraceReference(r.PathValue("traceReference"))
	if err != nil {
		return tracefile.TraceReference{}, fmt.Errorf("%w: %v", ErrInvalidRequest, strings.TrimPrefix(err.Error(), "tracefile: "))
	}
	return ref, nil
}

func (s *Server) traceJobRoutes(rt *routes) {
	jobs := PathPrefix + "trace-jobs"
	one := jobs + "/{traceReference}"
	rt.handle(http.MethodPost, jobs, func(w http.ResponseWriter, r *http.Request) {
		var req TraceJobRequest
		if err := readJSON(w, r, &req, false); err != nil {
			writeError(w, err)
			return
		}
		job, err := s.CreateTraceJob(r.Context(), req)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, job.withoutClaim())
	})
	rt.handle(http.MethodGet, jobs, func(w http.ResponseWriter, r *http.Request) {
		q, err := maintenance.ParseTraceSessionsQuery(r.URL.Query())
		if err != nil {
			writeError(w, err)
			return
		}
		list, err := s.TraceJobs(r.Context(), q)
		if err != nil {
			writeError(w, err)
			return
		}
		for i, job := range list.TraceJobs {
			list.TraceJobs[i] = job.withoutClaim()
		}
		writeJSON(w, http.StatusOK, list)
	})
	rt.handle(http.MethodGet, one, s.withTraceReference(func(w http.ResponseWriter, r *http.Request, ref tracefile.TraceReference) {
		job, err := s.TraceJob(r.Context(), ref)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, job.withoutClaim())
	}))
	for _, action := range []struct {
		name string
		do   func(context.Context, tracefile.TraceReference, string) (TraceJob, error)
	}{{"deactivate", s.DeactivateTraceJob}, {"resend", s.ResendTraceJob}} {
		do := action.do
		rt.handle(http.MethodPost, one+"/"+action.name, s.withTraceReference(func(w http.ResponseWriter, r *http.Request, ref tracefile.TraceReference) {
			var req TraceJobAction
			if err := readJSON(w, r, &req, true); err != nil {
				writeError(w, err)
				return
			}
			job, err := do(r.Context(), ref, req.Operator)
			if err != nil {
				writeError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, job.withoutClaim())
		}))
	}
}

// withTraceReference answers 400 for a path whose Trace Reference does
// not read, and otherwise calls h with it.
func (s *Server) withTraceReference(h func(http.ResponseWriter, *http.Request, tracefile.TraceReference)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ref, err := pathTraceReference(r)
		if err != nil {
			writeError(w, err)
			return
		}
		h(w, r, ref)
	}
}
