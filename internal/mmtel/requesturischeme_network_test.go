package mmtel_test

import (
	"reflect"
	"testing"

	"github.com/yuu-biz/ims-practice/internal/sip"
)

// TestACallToAnotherSchemeThroughTheAS: the filter criteria of
// deploy/compose/hss.yaml send every INVITE of a registered caller to
// the MMTel AS. The S-CSCF checks the scheme of the Request-URI only
// after the filter criteria, which is this implementation's choice: TS
// 24.229 has it deal with the outgoing Request-URI when no application
// server takes the request (5.4.3.2 step 5 and NOTE 11). The AS sends
// the call on with the Request-URI as it came, and the S-CSCF, which
// routes SIP, SIPS and tel URIs only, answers a URI of another scheme
// with 416, as RFC 3261 16.3 item 2 says a proxy SHOULD. The AS passes
// that answer back to the caller. A tel URI of a user still reaches the
// user.
func TestACallToAnotherSchemeThroughTheAS(t *testing.T) {
	n := startNetwork(t, nil)
	caller, callee := n.subscriber(1, true), n.subscriber(2, true)
	for _, target := range []string{"mailto:+12025550102@" + domain, "im:+12025550102@" + domain} {
		out := caller.invite(target)
		if got := statuses(readAll(t, out)); !reflect.DeepEqual(got, []int{416}) {
			t.Errorf("caller got %v for %s, want 416", got, target)
		}
		if !reachedAS(n, out.Request.Get("Call-ID")) {
			t.Errorf("the INVITE to %s did not reach the MMTel AS", target)
		}
	}
	if len(callee.calls) != 0 {
		t.Error("a call to another scheme reached the callee")
	}
	out := caller.invite(callee.tel)
	callee.answer()
	if got := statuses(readAll(t, out)); got[len(got)-1] != 200 {
		t.Errorf("caller got %v for %s, want the 200", got, callee.tel)
	}
}

// reachedAS reports whether the MMTel AS received an INVITE of the call
// callID.
func reachedAS(n *network, callID string) bool {
	all, _ := n.wire.arrivals()
	for _, a := range all {
		if a.at == "MMTel AS" && a.m.Method == sip.INVITE && a.m.Get("Call-ID") == callID {
			return true
		}
	}
	return false
}
