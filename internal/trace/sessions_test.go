package trace_test

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/kvstore/storetest"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The tests run on a kvstore.MemoryStore, and on Valkey when
// KVSTORE_VALKEY_ADDR names a server (storetest.Backends). An instance
// is a Sessions of its own on the store that the instances share, as
// each node of a role has.

const (
	domain = "ims.mnc001.mcc001.3gppnetwork.org"
	alice  = "sip:001010000000001@" + domain
	bob    = "sip:001010000000002@" + domain
)

// reference is a Trace Reference of the test PLMN 001/01.
func reference(id byte) tracefile.TraceReference {
	return tracefile.TraceReference{MCC: "001", MNC: "01", TraceID: [3]byte{0, 0, id}}
}

// parameters are those that the OAM server sends to trace identity.
func parameters(identity string) trace.Parameters {
	return trace.Parameters{
		TraceTarget:                    trace.Target{TraceTargetType: trace.PublicID, TraceTargetValueList: []string{identity}},
		TraceDepth:                     trace.Maximum,
		TriggeringEvents:               []trace.TriggeringEvent{trace.SIPSessionOrStandaloneTransaction},
		TraceCollectionEntityIPAddress: netip.MustParseAddr("192.0.2.80"),
		JobType:                        trace.TraceOnly,
		TraceReportingFormat:           trace.FileBased,
	}
}

// instances are two instances of the Trace Sessions of the P-CSCF on
// one store, with the store and the configuration under them.
type instances struct {
	a, b *trace.Sessions
	kv   kvstore.Store
	cfg  kvjson.Config
}

// forEachBackend runs f on two instances on each backend.
func forEachBackend(t *testing.T, f func(t *testing.T, in instances)) {
	for _, backend := range storetest.Backends() {
		t.Run(backend.Name, func(t *testing.T) {
			kv, cfg := backend.New(t), kvjson.Config{Prefix: storetest.Prefix()}
			f(t, instances{a: trace.New(kv, cfg, trace.PCSCF), b: trace.New(kv, cfg, trace.PCSCF), kv: kv, cfg: cfg})
		})
	}
}

// on is another instance on the store of in, which reaches it through
// kv, such as one that stops halfway.
func (in instances) on(kv kvstore.Store) *trace.Sessions { return trace.New(kv, in.cfg, trace.PCSCF) }

func activate(t *testing.T, s *trace.Sessions, ref tracefile.TraceReference, p trace.Parameters) {
	t.Helper()
	if _, created, err := s.Activate(t.Context(), ref, p); err != nil || !created {
		t.Fatalf("Activate %s = %v, %v; want created", ref, created, err)
	}
}

// tracedBy reports the Trace Reference that traces identity, and
// whether one does.
func tracedBy(t *testing.T, s *trace.Sessions, identity string) (tracefile.TraceReference, bool) {
	t.Helper()
	session, ok, err := s.SessionOf(t.Context(), identity)
	if err != nil {
		t.Fatal(err)
	}
	return session.TraceReference, ok
}

// listed is every Trace Session that the list of s shows, a page of one
// at a time.
func listed(t *testing.T, s *trace.Sessions) []tracefile.TraceReference {
	t.Helper()
	var refs []tracefile.TraceReference
	after := ""
	for range 100 {
		page, next, err := s.List(t.Context(), after, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, session := range page {
			refs = append(refs, session.TraceReference)
		}
		if next == "" {
			return refs
		}
		after = next
	}
	t.Fatal("the list did not end within 100 pages")
	return nil
}

// TestActivateTakesWhatTheNetworkElementRecords: an activation with a
// parameter that the network element does not take is turned down with
// the reason, and leaves no Trace Session.
func TestActivateTakesWhatTheNetworkElementRecords(t *testing.T) {
	target := func(identity string) func(*trace.Parameters) {
		return func(p *trace.Parameters) { p.TraceTarget.TraceTargetValueList = []string{identity} }
	}
	tce := func(addr string) func(*trace.Parameters) {
		return func(p *trace.Parameters) { p.TraceCollectionEntityIPAddress = netip.MustParseAddr(addr) }
	}
	forEachBackend(t, func(t *testing.T, in instances) {
		for _, c := range []struct {
			name   string
			ne     trace.NEType
			change func(*trace.Parameters)
		}{
			{"a target that is not a public identity", trace.PCSCF, func(p *trace.Parameters) { p.TraceTarget.TraceTargetType = "IMSI" }},
			{"no target", trace.PCSCF, func(p *trace.Parameters) { p.TraceTarget = trace.Target{} }},
			{"two identities", trace.PCSCF, func(p *trace.Parameters) { p.TraceTarget.TraceTargetValueList = []string{alice, bob} }},
			{"an identity that is not a URI", trace.PCSCF, func(p *trace.Parameters) { p.TraceTarget.TraceTargetValueList = []string{"alice"} }},
			{"a SIP URI without a user", trace.PCSCF, func(p *trace.Parameters) { p.TraceTarget.TraceTargetValueList = []string{"sip:" + domain} }},
			{"an empty user part", trace.PCSCF, target("sip:@" + domain)},
			{"a space at the end", trace.PCSCF, target(alice + " ")},
			{"a tab in the user part", trace.PCSCF, target("sip:00101\t0000000001@" + domain)},
			{"a control character", trace.PCSCF, target(alice + "\x7f")},
			{"a password", trace.PCSCF, target("sip:001010000000001:secret@" + domain)},
			{"an empty password", trace.PCSCF, target("sip:001010000000001:@" + domain)},
			{"a URI parameter", trace.PCSCF, target(alice + ";transport=tcp")},
			{"user=phone", trace.PCSCF, target("sip:+819012345678@" + domain + ";user=phone")},
			{"a header", trace.PCSCF, target(alice + "?Subject=x")},
			{"a tel URI with a parameter", trace.PCSCF, target("tel:+819012345678;ext=12")},
			{"a character outside the user", trace.PCSCF, target(`sip:"alice"@` + domain)},
			{"a broken escape", trace.PCSCF, target("sip:alice%4@" + domain)},
			{"an identity of 513 octets", trace.PCSCF, target(identityOfLength(513))},
			{"depth Minimum", trace.PCSCF, func(p *trace.Parameters) { p.TraceDepth = "Minimum" }},
			{"depth Medium", trace.SCSCF, func(p *trace.Parameters) { p.TraceDepth = "MediumWithoutVendorSpecificExtension" }},
			{"no depth", trace.PCSCF, func(p *trace.Parameters) { p.TraceDepth = "" }},
			{"Gm on the S-CSCF", trace.SCSCF, func(p *trace.Parameters) { p.ListOfInterfaces = []trace.Interface{trace.Mw, trace.Gm} }},
			{"Mr on the P-CSCF", trace.PCSCF, func(p *trace.Parameters) { p.ListOfInterfaces = []trace.Interface{trace.Mr} }},
			{"ISC on the S-CSCF", trace.SCSCF, func(p *trace.Parameters) { p.ListOfInterfaces = []trace.Interface{"ISC"} }},
			{"an interface twice", trace.PCSCF, func(p *trace.Parameters) { p.ListOfInterfaces = []trace.Interface{trace.Mw, trace.Mw} }},
			{"no triggering event", trace.PCSCF, func(p *trace.Parameters) { p.TriggeringEvents = nil }},
			{"a triggering event of the MME", trace.PCSCF, func(p *trace.Parameters) { p.TriggeringEvents = []trace.TriggeringEvent{"SERVICE_REQUEST"} }},
			{"the IMS event twice", trace.PCSCF, func(p *trace.Parameters) {
				p.TriggeringEvents = []trace.TriggeringEvent{trace.SIPSessionOrStandaloneTransaction, trace.SIPSessionOrStandaloneTransaction}
			}},
			{"no TCE address", trace.PCSCF, func(p *trace.Parameters) { p.TraceCollectionEntityIPAddress = netip.Addr{} }},
			{"a TCE address with a zone", trace.PCSCF, tce("fe80::1%eth0")},
			{"the unspecified IPv4 address", trace.PCSCF, tce("0.0.0.0")},
			{"the unspecified IPv6 address", trace.PCSCF, tce("::")},
			{"the unspecified IPv4 address mapped", trace.PCSCF, tce("::ffff:0.0.0.0")},
			{"an IPv4 multicast address", trace.PCSCF, tce("224.0.0.1")},
			{"an IPv6 multicast address", trace.PCSCF, tce("ff02::1")},
			{"an MDT job", trace.PCSCF, func(p *trace.Parameters) { p.JobType = "IMMEDIATE_MDT_AND_TRACE" }},
			{"no job type", trace.PCSCF, func(p *trace.Parameters) { p.JobType = "" }},
			{"streaming", trace.PCSCF, func(p *trace.Parameters) { p.TraceReportingFormat = "STREAMING" }},
		} {
			t.Run(c.name, func(t *testing.T) {
				// Each case has a store of its own, so that one taken by
				// mistake does not turn down the next.
				s := trace.New(in.kv, kvjson.Config{Prefix: storetest.Prefix()}, c.ne)
				p := parameters(alice)
				c.change(&p)
				if _, _, err := s.Activate(t.Context(), reference(1), p); !errors.Is(err, trace.ErrInvalidParameters) {
					t.Fatalf("Activate = %v, want ErrInvalidParameters", err)
				}
				if _, err := s.Session(t.Context(), reference(1)); !errors.Is(err, trace.ErrNotFound) {
					t.Errorf("Session after the refusal = %v, want ErrNotFound", err)
				}
				if ref, ok := tracedBy(t, s, alice); ok {
					t.Errorf("%s traces alice after the refusal", ref)
				}
			})
		}
	})
}

// identityOfLength is a SIP URI of n octets in the domain of the test.
func identityOfLength(n int) string {
	return "sip:" + strings.Repeat("1", n-len("sip:@"+domain)) + "@" + domain
}

// TestActivateTakesEveryPublicIdentityThatTheURIAllows: an identity is
// taken when the URI is one, whatever the user part holds of what RFC
// 3261 allows in it, and the subscriber is found by the canonical form.
func TestActivateTakesEveryPublicIdentityThatTheURIAllows(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		for i, c := range []struct{ identity, canonical string }{
			{"sip:a%3Ab@" + domain, "sip:a%3Ab@" + domain},
			{"sip:a%3A@" + domain, "sip:a%3A@" + domain},
			{"sip:%61lice@" + domain, "sip:alice@" + domain},
			{"sip:+81-90-1234-5678;phone-context=" + domain + "@" + domain, "sip:+81-90-1234-5678;phone-context=" + domain + "@" + domain},
			{"sip:a&b=c+d$e,f?g/h-_.!~*'()@" + domain, "sip:a&b=c+d$e,f?g/h-_.!~*'()@" + domain},
			{"SIPS:alice@" + domain + ":5061", "sips:alice@" + domain},
			{"tel:+81-90-1234-5678", "tel:+819012345678"},
			{identityOfLength(512), identityOfLength(512)},
		} {
			ref := reference(byte(1 + i))
			session, created, err := in.a.Activate(t.Context(), ref, parameters(c.identity))
			if err != nil || !created {
				t.Errorf("Activate %q = %v, %v; want created", c.identity, created, err)
				continue
			}
			if !slices.Equal(session.TraceTarget.TraceTargetValueList, []string{c.canonical}) {
				t.Errorf("Activate %q traces %v, want %s", c.identity, session.TraceTarget.TraceTargetValueList, c.canonical)
			}
			if got, ok := tracedBy(t, in.b, c.canonical); !ok || got != ref {
				t.Errorf("%s is traced by %v, %v; want %s", c.canonical, got, ok, ref)
			}
		}
	})
}

// TestActivateKeepsTheParametersAsTheNetworkElementRecordsThem: the
// Trace Session holds the target in its canonical form and the
// interfaces in the order of TS 32.422 5.5, all of them when the
// activation names none, and finds the subscriber however the
// activation spelt the identity.
func TestActivateKeepsTheParametersAsTheNetworkElementRecordsThem(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		for _, c := range []struct {
			ne   trace.NEType
			list []trace.Interface
			want []trace.Interface
		}{
			{trace.SCSCF, nil, []trace.Interface{trace.Mw, trace.Mg, trace.Mr, trace.Mi}},
			{trace.SCSCF, []trace.Interface{trace.Mi, trace.Mw}, []trace.Interface{trace.Mw, trace.Mi}},
			{trace.PCSCF, nil, []trace.Interface{trace.Gm, trace.Mw}},
			{trace.PCSCF, []trace.Interface{trace.Mw}, []trace.Interface{trace.Mw}},
		} {
			s := trace.New(in.kv, kvjson.Config{Prefix: storetest.Prefix()}, c.ne)
			p := parameters("sip:001010000000001@IMS.MNC001.MCC001.3GPPNETWORK.ORG")
			p.ListOfInterfaces = c.list
			session, created, err := s.Activate(t.Context(), reference(1), p)
			if err != nil || !created {
				t.Fatalf("%s %v: Activate = %v, %v", c.ne.Name, c.list, created, err)
			}
			got, err := s.Session(t.Context(), reference(1))
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range []trace.Session{session, got} {
				if s.State != trace.Active || !slices.Equal(s.ListOfInterfaces, c.want) ||
					!slices.Equal(s.TraceTarget.TraceTargetValueList, []string{alice}) {
					t.Errorf("%s %v: the Trace Session is %+v, want ACTIVE for %s with %v", c.ne.Name, c.list, s, alice, c.want)
				}
			}
			if ref, ok := tracedBy(t, s, alice); !ok || ref != reference(1) {
				t.Errorf("%s: alice is traced by %v, %v; want %s", c.ne.Name, ref, ok, reference(1))
			}
		}
	})
}

// TestATCEAddressIsKeptUnmapped: the IPv4-mapped IPv6 address of the
// TCE is kept as the IPv4 address, and an activation that writes the
// address either way is the same activation.
func TestATCEAddressIsKeptUnmapped(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		mapped := parameters(alice)
		mapped.TraceCollectionEntityIPAddress = netip.MustParseAddr("::ffff:192.0.2.80")
		want := netip.MustParseAddr("192.0.2.80")
		session, created, err := in.a.Activate(t.Context(), reference(1), mapped)
		if err != nil || !created || session.TraceCollectionEntityIPAddress != want {
			t.Fatalf("Activate with %s = %+v, %v, %v; want created with %s", mapped.TraceCollectionEntityIPAddress, session, created, err, want)
		}
		if got, err := in.b.Session(t.Context(), reference(1)); err != nil || got.TraceCollectionEntityIPAddress != want {
			t.Errorf("Session = %+v, %v; want %s", got, err, want)
		}
		if _, created, err := in.b.Activate(t.Context(), reference(1), parameters(alice)); err != nil || created {
			t.Errorf("the activation again with %s = %v, %v; want it to stand", want, created, err)
		}
	})
}

// TestActivateTwice: the same activation sent again succeeds and starts
// nothing, whatever the Trace Session has given out since, and one with
// other parameters is turned down.
func TestActivateTwice(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		ctx := t.Context()
		activate(t, in.a, reference(1), parameters(alice))
		if _, _, err := in.a.NewTraceRecordingSession(ctx, reference(1)); err != nil {
			t.Fatal(err)
		}
		again := parameters("sip:001010000000001@IMS.mnc001.mcc001.3gppnetwork.org")
		if session, created, err := in.b.Activate(ctx, reference(1), again); err != nil || created || session.State != trace.Active {
			t.Errorf("the same activation again = %+v, %v, %v; want ACTIVE, not created", session, created, err)
		}
		other := parameters(alice)
		other.TraceDepth = trace.MaximumWithoutVendorSpecificExtension
		if _, _, err := in.b.Activate(ctx, reference(1), other); !errors.Is(err, trace.ErrParametersDiffer) {
			t.Errorf("an activation with another depth = %v, want ErrParametersDiffer", err)
		}
		if _, _, err := in.b.Activate(ctx, reference(1), parameters(bob)); !errors.Is(err, trace.ErrParametersDiffer) {
			t.Errorf("an activation for another subscriber = %v, want ErrParametersDiffer", err)
		}
		if ref, ok := tracedBy(t, in.a, bob); ok {
			t.Errorf("bob is traced by %s after the refusal", ref)
		}
		if ref, ok := tracedBy(t, in.a, alice); !ok || ref != reference(1) {
			t.Errorf("alice is traced by %v, %v; want %s", ref, ok, reference(1))
		}
	})
}

// TestOneTraceSessionPerSubscriber: a subscriber whom an active Trace
// Session traces takes no other one until that one is deactivated.
func TestOneTraceSessionPerSubscriber(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		ctx := t.Context()
		activate(t, in.a, reference(1), parameters(alice))
		if _, _, err := in.b.Activate(ctx, reference(2), parameters(alice)); !errors.Is(err, trace.ErrTargetTraced) {
			t.Fatalf("a second Trace Session for alice = %v, want ErrTargetTraced", err)
		}
		if _, err := in.b.Session(ctx, reference(2)); !errors.Is(err, trace.ErrNotFound) {
			t.Errorf("Session of the refused one = %v, want ErrNotFound", err)
		}
		activate(t, in.b, reference(3), parameters(bob))
		if err := in.a.Deactivate(ctx, reference(1)); err != nil {
			t.Fatal(err)
		}
		activate(t, in.b, reference(2), parameters(alice))
		if ref, ok := tracedBy(t, in.a, alice); !ok || ref != reference(2) {
			t.Errorf("alice is traced by %v, %v; want %s", ref, ok, reference(2))
		}
		if got, want := listed(t, in.a), []tracefile.TraceReference{reference(2), reference(3)}; !slices.Equal(got, want) {
			t.Errorf("the list holds %v, want %v", got, want)
		}
	})
}

// TestDeactivate: a deactivated Trace Session shows as such, traces no
// one, gives out no Trace Recording Session Reference, and does not
// start again; deactivating one that is not there leaves the same
// marker.
func TestDeactivate(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		ctx := t.Context()
		activate(t, in.a, reference(1), parameters(alice))
		for range 2 {
			if err := in.a.Deactivate(ctx, reference(1)); err != nil {
				t.Fatal(err)
			}
		}
		got, err := in.b.Session(ctx, reference(1))
		if err != nil || got.State != trace.Deactivated || !slices.Equal(got.TraceTarget.TraceTargetValueList, []string{alice}) {
			t.Errorf("Session = %+v, %v; want DEACTIVATED for alice", got, err)
		}
		if got.TraceDepth != "" || got.TraceCollectionEntityIPAddress.IsValid() {
			t.Errorf("the deactivated Trace Session keeps %+v, want its target only", got.Parameters)
		}
		if ref, ok := tracedBy(t, in.b, alice); ok {
			t.Errorf("alice is traced by %s after the deactivation", ref)
		}
		if refs := listed(t, in.b); len(refs) != 0 {
			t.Errorf("the list holds %v after the deactivation", refs)
		}
		if _, _, err := in.b.NewTraceRecordingSession(ctx, reference(1)); !errors.Is(err, trace.ErrDeactivated) {
			t.Errorf("NewTraceRecordingSession = %v, want ErrDeactivated", err)
		}
		if _, _, err := in.b.Activate(ctx, reference(1), parameters(alice)); !errors.Is(err, trace.ErrDeactivated) {
			t.Errorf("an activation after the deactivation = %v, want ErrDeactivated", err)
		}

		if err := in.a.Deactivate(ctx, reference(9)); err != nil {
			t.Fatal(err)
		}
		if got, err := in.b.Session(ctx, reference(9)); err != nil || got.State != trace.Deactivated || len(got.TraceTarget.TraceTargetValueList) != 0 {
			t.Errorf("Session of one deactivated before it came = %+v, %v; want DEACTIVATED without a target", got, err)
		}
		if _, _, err := in.b.Activate(ctx, reference(9), parameters(bob)); !errors.Is(err, trace.ErrDeactivated) {
			t.Errorf("an activation that comes after its deactivation = %v, want ErrDeactivated", err)
		}
		if ref, ok := tracedBy(t, in.b, bob); ok {
			t.Errorf("bob is traced by %s", ref)
		}
		if _, err := in.b.Session(ctx, reference(2)); !errors.Is(err, trace.ErrNotFound) {
			t.Errorf("Session of one never activated = %v, want ErrNotFound", err)
		}
	})
}

// TestTheMarkerOfADeactivationRunsOut: the marker lasts a day, and the
// Trace Reference may be activated again after it.
func TestTheMarkerOfADeactivationRunsOut(t *testing.T) {
	var mu sync.Mutex
	now := time.Now()
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	pass := func(d time.Duration) { mu.Lock(); defer mu.Unlock(); now = now.Add(d) }
	s := trace.New(kvstore.NewMemoryStore(clock), kvjson.Config{}, trace.SCSCF)
	ctx := t.Context()

	activate(t, s, reference(1), parameters(alice))
	if err := s.Deactivate(ctx, reference(1)); err != nil {
		t.Fatal(err)
	}
	pass(24*time.Hour - time.Second)
	if got, err := s.Session(ctx, reference(1)); err != nil || got.State != trace.Deactivated {
		t.Errorf("Session a second before a day = %+v, %v; want DEACTIVATED", got, err)
	}
	pass(time.Second)
	if _, err := s.Session(ctx, reference(1)); !errors.Is(err, trace.ErrNotFound) {
		t.Errorf("Session after a day = %v, want ErrNotFound", err)
	}
	activate(t, s, reference(1), parameters(alice))
}

// TestListPages: the list shows the active Trace Sessions in the order
// of their Trace References, a page at a time.
func TestListPages(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		ctx := t.Context()
		for i := byte(5); i >= 1; i-- {
			activate(t, in.a, reference(i), parameters(fmt.Sprintf("sip:0010100000000%02d@%s", i, domain)))
		}
		if err := in.a.Deactivate(ctx, reference(3)); err != nil {
			t.Fatal(err)
		}
		type page struct {
			refs []tracefile.TraceReference
			next string
		}
		var pages []page
		after := ""
		for range 5 {
			sessions, next, err := in.b.List(ctx, after, 2)
			if err != nil {
				t.Fatal(err)
			}
			var p page
			for _, s := range sessions {
				if s.State != trace.Active || s.TraceDepth != trace.Maximum {
					t.Errorf("the list shows %+v", s)
				}
				p.refs = append(p.refs, s.TraceReference)
			}
			p.next = next
			pages = append(pages, p)
			if next == "" {
				break
			}
			after = next
		}
		want := []page{
			{[]tracefile.TraceReference{reference(1), reference(2)}, reference(2).String()},
			{[]tracefile.TraceReference{reference(4), reference(5)}, reference(5).String()},
			{nil, ""},
		}
		if len(pages) != len(want) {
			t.Fatalf("pages %v, want %v", pages, want)
		}
		for i := range want {
			if !slices.Equal(pages[i].refs, want[i].refs) || pages[i].next != want[i].next {
				t.Errorf("page %d is %v, want %v", i+1, pages[i], want[i])
			}
		}
	})
}

// TestNewTraceRecordingSession: the Trace Session gives out its Trace
// Recording Session References one after the other, with its
// parameters, until the 2 octets are used up.
func TestNewTraceRecordingSession(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		ctx := t.Context()
		p := parameters(alice)
		p.ListOfInterfaces = []trace.Interface{trace.Gm}
		activate(t, in.a, reference(1), p)
		for want := range uint16(3) {
			got, params, err := in.b.NewTraceRecordingSession(ctx, reference(1))
			if err != nil || got != want {
				t.Fatalf("NewTraceRecordingSession = %d, %v; want %d", got, err, want)
			}
			if !slices.Equal(params.ListOfInterfaces, []trace.Interface{trace.Gm}) || params.TraceCollectionEntityIPAddress != p.TraceCollectionEntityIPAddress {
				t.Errorf("the parameters for the recording are %+v, want those of the activation", params)
			}
		}
		if err := trace.SetLastTraceRecordingSessionReference(ctx, in.a, reference(1), 0xFFFE); err != nil {
			t.Fatal(err)
		}
		if got, _, err := in.a.NewTraceRecordingSession(ctx, reference(1)); err != nil || got != 0xFFFF {
			t.Errorf("NewTraceRecordingSession = %d, %v; want 0xFFFF", got, err)
		}
		for range 2 {
			if got, _, err := in.b.NewTraceRecordingSession(ctx, reference(1)); !errors.Is(err, trace.ErrUsedUp) {
				t.Errorf("NewTraceRecordingSession past 0xFFFF = %d, %v; want ErrUsedUp", got, err)
			}
		}
		if _, created, err := in.b.Activate(ctx, reference(1), p); err != nil || created {
			t.Errorf("the activation again once used up = %v, %v; want it to stand", created, err)
		}
		if _, _, err := in.a.NewTraceRecordingSession(ctx, reference(2)); !errors.Is(err, trace.ErrNotFound) {
			t.Errorf("NewTraceRecordingSession of none = %v, want ErrNotFound", err)
		}
	})
}

// TestInstancesGiveOutEachTraceRecordingSessionReferenceOnce: two
// instances that start recordings of one Trace Session at once give out
// each value once, and the last one once, before both say it is used
// up.
func TestInstancesGiveOutEachTraceRecordingSessionReferenceOnce(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		ctx := t.Context()
		activate(t, in.a, reference(1), parameters(alice))
		const each = 10
		run := func() (got []uint16, usedUp int) {
			var mu sync.Mutex
			var wg sync.WaitGroup
			for i := range 2 * each {
				s := in.a
				if i%2 == 1 {
					s = in.b
				}
				wg.Go(func() {
					v, _, err := s.NewTraceRecordingSession(ctx, reference(1))
					mu.Lock()
					defer mu.Unlock()
					switch {
					case errors.Is(err, trace.ErrUsedUp):
						usedUp++
					case err != nil:
						t.Error(err)
					default:
						got = append(got, v)
					}
				})
			}
			wg.Wait()
			slices.Sort(got)
			return got, usedUp
		}
		got, usedUp := run()
		var want []uint16
		for v := range uint16(2 * each) {
			want = append(want, v)
		}
		if !slices.Equal(got, want) || usedUp != 0 {
			t.Errorf("the instances gave out %v and %d used up, want %v", got, usedUp, want)
		}

		if err := trace.SetLastTraceRecordingSessionReference(ctx, in.a, reference(1), 0xFFFF-5); err != nil {
			t.Fatal(err)
		}
		got, usedUp = run()
		if want := []uint16{0xFFFB, 0xFFFC, 0xFFFD, 0xFFFE, 0xFFFF}; !slices.Equal(got, want) || usedUp != 2*each-5 {
			t.Errorf("at the end of the range the instances gave out %x and %d used up, want %x and %d", got, usedUp, want, 2*each-5)
		}
	})
}

// TestInstancesSeeOneAnothersTraceSessions: what one instance activates
// the other reads, turns down a conflicting activation for, and, once
// the first has deactivated it, turns down a late activation for.
func TestInstancesSeeOneAnothersTraceSessions(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		ctx := t.Context()
		activate(t, in.a, reference(1), parameters(alice))
		if got, err := in.b.Session(ctx, reference(1)); err != nil || got.State != trace.Active {
			t.Errorf("the other instance reads %+v, %v; want ACTIVE", got, err)
		}
		if ref, ok := tracedBy(t, in.b, alice); !ok || ref != reference(1) {
			t.Errorf("the other instance finds alice traced by %v, %v", ref, ok)
		}
		if got := listed(t, in.b); !slices.Equal(got, []tracefile.TraceReference{reference(1)}) {
			t.Errorf("the other instance lists %v", got)
		}
		other := parameters(alice)
		other.ListOfInterfaces = []trace.Interface{trace.Gm}
		if _, _, err := in.b.Activate(ctx, reference(1), other); !errors.Is(err, trace.ErrParametersDiffer) {
			t.Errorf("a conflicting activation at the other instance = %v, want ErrParametersDiffer", err)
		}
		if err := in.a.Deactivate(ctx, reference(1)); err != nil {
			t.Fatal(err)
		}
		if _, _, err := in.b.Activate(ctx, reference(1), parameters(alice)); !errors.Is(err, trace.ErrDeactivated) {
			t.Errorf("a late activation at the other instance = %v, want ErrDeactivated", err)
		}
	})
}

// TestAStoppedInstanceIsToldOfTheFailure: every operation of an instance
// whose store has stopped returns the failure, and none of them takes it
// for a Trace Session that is not there.
func TestAStoppedInstanceIsToldOfTheFailure(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		ctx := t.Context()
		activate(t, in.a, reference(1), parameters(alice))
		stopped := in.on(storetest.StopAfter(in.kv, 0))
		// The first write stops the instance, and every operation fails
		// from then on.
		if _, _, err := stopped.Activate(ctx, reference(2), parameters(bob)); err == nil {
			t.Error("Activate returned no error")
		}
		if err := stopped.Deactivate(ctx, reference(1)); err == nil {
			t.Error("Deactivate returned no error")
		}
		if _, err := stopped.Session(ctx, reference(1)); err == nil || errors.Is(err, trace.ErrNotFound) {
			t.Errorf("Session = %v, want the failure", err)
		}
		if _, err := stopped.Session(ctx, reference(3)); err == nil || errors.Is(err, trace.ErrNotFound) {
			t.Errorf("Session of none = %v, want the failure", err)
		}
		if _, _, err := stopped.List(ctx, "", 10); err == nil {
			t.Error("List returned no error")
		}
		if _, _, err := stopped.SessionOf(ctx, alice); err == nil {
			t.Error("SessionOf returned no error")
		}
		if _, _, err := stopped.NewTraceRecordingSession(ctx, reference(1)); err == nil || errors.Is(err, trace.ErrNotFound) {
			t.Errorf("NewTraceRecordingSession = %v, want the failure", err)
		}
		if got, err := in.b.Session(ctx, reference(1)); err != nil || got.State != trace.Active {
			t.Errorf("the healthy instance reads %+v, %v; want ACTIVE", got, err)
		}
	})
}
