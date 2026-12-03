package trace_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/kvstore"
	"github.com/yuu-biz/ims-practice/internal/kvstore/kvjson"
	"github.com/yuu-biz/ims-practice/internal/kvstore/storetest"
	"github.com/yuu-biz/ims-practice/internal/trace"
	"github.com/yuu-biz/ims-practice/internal/tracefile"
)

// The tests in this file stop an instance before one of its writes
// (storetest.StopAfter), or let another instance work in the middle of
// an operation (storetest.BeforeWrite), and look at what the instances
// find afterwards. They read the keys of the target and of the list,
// which the package documentation names, to see what is left in the
// store.

// left reports what the store holds for identity and the list: the
// Trace Reference that the target names, "" for none, and the members of
// the list.
func (in instances) left(t *testing.T, identity string) (string, []string) {
	t.Helper()
	keys := kvjson.New(in.kv, in.cfg, trace.PCSCF.Role)
	target := ""
	item, err := in.kv.Get(t.Context(), keys.Key("trace-target", identity))
	switch {
	case errors.Is(err, kvstore.ErrNotFound):
	case err != nil:
		t.Fatal(err)
	default:
		target = string(item.Value)
	}
	members, err := in.kv.MembersAfter(t.Context(), keys.Index("trace-sessions"), "", 100)
	if err != nil {
		t.Fatal(err)
	}
	return target, members
}

// An activation writes the target, the member of the list and the
// Trace Session, in this order.
const activationWrites = 3

// TestAnActivationThatStoppedStartsNothing: an instance that stops in
// the middle of an activation leaves no Trace Session, and the subscriber
// is not traced; the same activation sent again finishes it.
func TestAnActivationThatStoppedStartsNothing(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		for writes := range activationWrites {
			ref := reference(byte(1 + writes))
			stopped := in.on(storetest.StopAfter(in.kv, writes))
			if _, _, err := stopped.Activate(t.Context(), ref, parameters(alice)); err == nil {
				t.Fatalf("after %d writes: Activate returned no error", writes)
			}
			if _, err := in.b.Session(t.Context(), ref); !errors.Is(err, trace.ErrNotFound) {
				t.Errorf("after %d writes: Session = %v, want ErrNotFound", writes, err)
			}
			if got, ok := tracedBy(t, in.b, alice); ok {
				t.Errorf("after %d writes: alice is traced by %s", writes, got)
			}
			if refs := listed(t, in.b); len(refs) != 0 {
				t.Errorf("after %d writes: the list shows %v", writes, refs)
			}
			activate(t, in.b, ref, parameters(alice))
			if got, ok := tracedBy(t, in.a, alice); !ok || got != ref {
				t.Errorf("after %d writes and the activation again: alice is traced by %v, %v; want %s", writes, got, ok, ref)
			}
			if err := in.b.Deactivate(t.Context(), ref); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// TestATargetLeftByAnActivationIsTakenOver: another activation for the
// subscriber takes over the target that an activation which stopped
// left.
func TestATargetLeftByAnActivationIsTakenOver(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		stopped := in.on(storetest.StopAfter(in.kv, 1))
		if _, _, err := stopped.Activate(t.Context(), reference(1), parameters(alice)); err == nil {
			t.Fatal("Activate returned no error")
		}
		if target, _ := in.left(t, alice); target != reference(1).String() {
			t.Fatalf("the stopped activation left the target %q, want %s", target, reference(1))
		}
		activate(t, in.b, reference(2), parameters(alice))
		if got, ok := tracedBy(t, in.a, alice); !ok || got != reference(2) {
			t.Errorf("alice is traced by %v, %v; want %s", got, ok, reference(2))
		}
	})
}

// TestALateActivationRemovesWhatItLeft: a deactivation that comes after
// an activation stopped does not know the target, which stays a miss;
// the activation sent again is turned down and removes it, with the
// member of the list.
func TestALateActivationRemovesWhatItLeft(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		stopped := in.on(storetest.StopAfter(in.kv, 2))
		if _, _, err := stopped.Activate(t.Context(), reference(1), parameters(alice)); err == nil {
			t.Fatal("Activate returned no error")
		}
		if err := in.b.Deactivate(t.Context(), reference(1)); err != nil {
			t.Fatal(err)
		}
		if target, members := in.left(t, alice); target != reference(1).String() || len(members) != 0 {
			t.Errorf("after the deactivation the store holds the target %q and the list %v, want %s and none", target, members, reference(1))
		}
		if got, ok := tracedBy(t, in.a, alice); ok {
			t.Errorf("alice is traced by %s", got)
		}
		if _, _, err := in.a.Activate(t.Context(), reference(1), parameters(alice)); !errors.Is(err, trace.ErrDeactivated) {
			t.Errorf("the activation again = %v, want ErrDeactivated", err)
		}
		if target, members := in.left(t, alice); target != "" || len(members) != 0 {
			t.Errorf("after the late activation the store holds the target %q and the list %v, want none", target, members)
		}
	})
}

// TestADeactivationThatStoppedIsFinishedBySendingItAgain: an instance
// that stops after the marker has deactivated the Trace Session; the
// target and the member it leaves go with the same deactivation sent
// again.
func TestADeactivationThatStoppedIsFinishedBySendingItAgain(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		activate(t, in.a, reference(1), parameters(alice))
		stopped := in.on(storetest.StopAfter(in.kv, 1))
		if err := stopped.Deactivate(t.Context(), reference(1)); err == nil {
			t.Fatal("Deactivate returned no error")
		}
		if got, err := in.b.Session(t.Context(), reference(1)); err != nil || got.State != trace.Deactivated {
			t.Errorf("Session = %+v, %v; want DEACTIVATED", got, err)
		}
		if got, ok := tracedBy(t, in.b, alice); ok {
			t.Errorf("alice is traced by %s", got)
		}
		if refs := listed(t, in.b); len(refs) != 0 {
			t.Errorf("the list shows %v", refs)
		}
		if target, members := in.left(t, alice); target != reference(1).String() || !slices.Equal(members, []string{reference(1).String()}) {
			t.Errorf("the stopped deactivation left the target %q and the list %v", target, members)
		}
		if err := in.b.Deactivate(t.Context(), reference(1)); err != nil {
			t.Fatal(err)
		}
		if target, members := in.left(t, alice); target != "" || len(members) != 0 {
			t.Errorf("after the deactivation again the store holds the target %q and the list %v, want none", target, members)
		}
	})
}

// TestADeactivationLeavesATargetThatAnotherActivationTookOver: between
// the marker of a deactivation and its removal of the target, an
// activation of another Trace Reference for the same subscriber takes
// the target over; the deactivation leaves it.
func TestADeactivationLeavesATargetThatAnotherActivationTookOver(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		activate(t, in.a, reference(1), parameters(alice))
		// The second write of the deactivation is the removal of the
		// target, which it has read pointing at reference 1.
		deactivating := in.on(storetest.BeforeWrite(in.kv, 2, func() { activate(t, in.b, reference(2), parameters(alice)) }))
		if err := deactivating.Deactivate(t.Context(), reference(1)); err != nil {
			t.Fatal(err)
		}
		if got, ok := tracedBy(t, in.a, alice); !ok || got != reference(2) {
			t.Errorf("alice is traced by %v, %v; want %s", got, ok, reference(2))
		}
		if got := listed(t, in.a); !slices.Equal(got, []tracefile.TraceReference{reference(2)}) {
			t.Errorf("the list shows %v, want %s", got, reference(2))
		}
	})
}

// TestADeactivationInTheMiddleOfARecordingStartsNone: a deactivation
// that comes while an instance gives out a Trace Recording Session
// Reference makes that instance give out none.
func TestADeactivationInTheMiddleOfARecordingStartsNone(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		activate(t, in.a, reference(1), parameters(alice))
		recording := in.on(storetest.BeforeWrite(in.kv, 1, func() {
			if err := in.b.Deactivate(t.Context(), reference(1)); err != nil {
				t.Error(err)
			}
		}))
		if got, _, err := recording.NewTraceRecordingSession(t.Context(), reference(1)); !errors.Is(err, trace.ErrDeactivated) {
			t.Errorf("NewTraceRecordingSession = %d, %v; want ErrDeactivated", got, err)
		}
	})
}

// TestAnActivationThatLosesItsTraceReferenceRemovesItsTarget: an
// activation that loses its Trace Reference to an activation for
// another subscriber has written its target already, and removes it
// before it answers. The target of the Trace Session that won stays,
// and the next activation for the subscriber starts as on an empty
// store.
func TestAnActivationThatLosesItsTraceReferenceRemovesItsTarget(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		// The first write of the activation is that of its target.
		losing := in.on(storetest.BeforeWrite(in.kv, 1, func() { activate(t, in.b, reference(1), parameters(bob)) }))
		if _, _, err := losing.Activate(t.Context(), reference(1), parameters(alice)); !errors.Is(err, trace.ErrParametersDiffer) {
			t.Fatalf("the activation that lost = %v, want ErrParametersDiffer", err)
		}
		if target, _ := in.left(t, alice); target != "" {
			t.Errorf("the activation that lost left the target %q, want none", target)
		}
		if target, members := in.left(t, bob); target != reference(1).String() || !slices.Equal(members, []string{reference(1).String()}) {
			t.Errorf("the store holds the target %q for bob and the list %v, want %s in both", target, members, reference(1))
		}
		activate(t, in.a, reference(2), parameters(alice))
		if got, ok := tracedBy(t, in.b, alice); !ok || got != reference(2) {
			t.Errorf("alice is traced by %v, %v; want %s", got, ok, reference(2))
		}
		if got, ok := tracedBy(t, in.b, bob); !ok || got != reference(1) {
			t.Errorf("bob is traced by %v, %v; want %s", got, ok, reference(1))
		}
	})
}

// TestAnActivationThatLosesToOtherParametersForItsSubscriberKeepsTheTarget:
// when the activation that won names the same subscriber with other
// parameters, the target is that of the Trace Session that won, and
// stays.
func TestAnActivationThatLosesToOtherParametersForItsSubscriberKeepsTheTarget(t *testing.T) {
	forEachBackend(t, func(t *testing.T, in instances) {
		other := parameters(alice)
		other.TraceDepth = trace.MaximumWithoutVendorSpecificExtension
		losing := in.on(storetest.BeforeWrite(in.kv, 1, func() { activate(t, in.b, reference(1), other) }))
		if _, _, err := losing.Activate(t.Context(), reference(1), parameters(alice)); !errors.Is(err, trace.ErrParametersDiffer) {
			t.Fatalf("the activation that lost = %v, want ErrParametersDiffer", err)
		}
		if got, ok := tracedBy(t, in.b, alice); !ok || got != reference(1) {
			t.Errorf("alice is traced by %v, %v; want %s", got, ok, reference(1))
		}
	})
}
