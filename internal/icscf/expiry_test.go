package icscf

import (
	"testing"

	"github.com/fiorix/go-diameter/v4/diam"

	"github.com/yuu-biz/ims-practice/internal/cx"
	"github.com/yuu-biz/ims-practice/internal/sip"
)

// recordingHSS is h that hands the User-Authorization-Type of each UAR
// it answers to the channel it returns.
func recordingHSS(t *testing.T, h hssFunc) (hssFunc, chan cx.UserAuthorizationType) {
	t.Helper()
	types := make(chan cx.UserAuthorizationType, 4)
	return func(m *diam.Message) (*diam.Message, error) {
		uar, err := cx.ParseUserAuthorizationRequest(m)
		if err != nil {
			t.Error(err)
		}
		types <- uar.UserAuthorizationType
		return h(m)
	}, types
}

// sent returns the types of the UARs that reached the HSS so far.
func sent(types chan cx.UserAuthorizationType) []cx.UserAuthorizationType {
	var got []cx.UserAuthorizationType
	for {
		select {
		case uat := <-types:
			got = append(got, uat)
		default:
			return got
		}
	}
}

// hssStates are the two states of the user that a REGISTER can find at
// the HSS.
func hssStates(t *testing.T) map[string]hssFunc {
	return map[string]hssFunc{
		"not registered": stubHSS(cx.ServerCapabilities{MandatoryCapabilities: []uint32{1}}),
		"registered":     registeredAtHSS(t),
	}
}

func field(name, value string) sip.HeaderField { return sip.HeaderField{Name: name, Value: value} }

const contact = "<sip:ue@192.0.2.10:5060>"

// TestARegisterWhoseIntervalDoesNotReadGets400WithoutAUAR: the I-CSCF
// picks the User-Authorization-Type from the interval that the REGISTER
// asks for (TS 29.228 table 6.1.1.1). A REGISTER whose interval does not
// read asks for none, so it gets 400 before any UAR, and the same 400
// whether the user is registered or not. Taken as an interval of zero,
// it would go to the HSS as a DE_REGISTRATION, which gets 403 for a user
// who is not registered.
func TestARegisterWhoseIntervalDoesNotReadGets400WithoutAUAR(t *testing.T) {
	for _, form := range []struct {
		name   string
		fields []sip.HeaderField
	}{
		{"a Contact with no URI", []sip.HeaderField{field("Contact", "<>;expires=600")}},
		{"a Contact whose URI has no scheme", []sip.HeaderField{field("Contact", "<1:2>;expires=600")}},
		{"a Contact whose URI has no scheme, with an interval of zero", []sip.HeaderField{field("Contact", "<1:2>;expires=0")}},
		{"a Contact of parameters only", []sip.HeaderField{field("Contact", ";expires=600")}},
		{"* without Expires", []sip.HeaderField{field("Contact", "*")}},
		{"* with an Expires of 600", []sip.HeaderField{field("Contact", "*"), field("Expires", "600")}},
		{"an Expires that is no number", []sip.HeaderField{field("Contact", contact), field("Expires", "abc")}},
		{"a negative Expires", []sip.HeaderField{field("Contact", contact), field("Expires", "-1")}},
	} {
		for state, h := range hssStates(t) {
			t.Run(form.name+", "+state, func(t *testing.T) {
				h, types := recordingHSS(t, h)
				forwarded := make(chan struct{}, 1)
				ue, icscf := setupWith(t, h, func(st *sip.ServerTransaction) {
					forwarded <- struct{}{}
					st.Respond(sip.NewResponse(st.Request, 200, sip.NewTag()))
				})
				if r := registerWith(t, ue, icscf, impu, form.fields...); r.StatusCode != 400 {
					t.Errorf("got %d, want 400", r.StatusCode)
				}
				if got := sent(types); len(got) != 0 {
					t.Errorf("UARs %v reached the HSS, want none", got)
				}
				if len(forwarded) != 0 {
					t.Error("the REGISTER reached the S-CSCF")
				}
			})
		}
	}
}

// TestTheIntervalOfARegisterPicksTheUserAuthorizationType: an interval
// of zero, in the expires parameter of the Contact or in Expires, or "*"
// with an Expires of 0, is a DE_REGISTRATION, and any other interval,
// including one above 2**32-1 and none at all, is a REGISTRATION (TS
// 29.228 table 6.1.1.1). An expires parameter that does not read counts
// as 3600 (RFC 3261 10.2), and where there is an expires parameter it
// decides, whatever the Expires says (10.3 step 7). A Contact URI that
// does not read is the S-CSCF's to refuse: the I-CSCF does not forward
// by it (RFC 3261 16.3 item 1). A REGISTER without a Contact is a fetch,
// which asks for no interval whatever its Expires holds (RFC 3261 10.3
// step 6), and is a REGISTRATION. A REGISTER that the HSS answers goes on to the
// S-CSCF, except a DE_REGISTRATION for a user who is not registered,
// which the HSS refuses and which gets 403 (TS 29.228 6.1.1.1, TS
// 24.229 5.3.1.3).
func TestTheIntervalOfARegisterPicksTheUserAuthorizationType(t *testing.T) {
	for _, form := range []struct {
		name   string
		fields []sip.HeaderField
		want   cx.UserAuthorizationType
	}{
		{"an expires parameter of 600", []sip.HeaderField{field("Contact", contact+";expires=600")}, cx.Registration},
		{"an Expires of 600", []sip.HeaderField{field("Contact", contact), field("Expires", "600")}, cx.Registration},
		{"no interval", []sip.HeaderField{field("Contact", contact)}, cx.Registration},
		{"an Expires above 2**32-1", []sip.HeaderField{field("Contact", contact), field("Expires", "99999999999999999999")}, cx.Registration},
		{"an expires parameter that is no number", []sip.HeaderField{field("Contact", contact+";expires=abc")}, cx.Registration},
		{"a negative expires parameter", []sip.HeaderField{field("Contact", contact+";expires=-5")}, cx.Registration},
		{"an expires parameter of 600 with an Expires that does not read", []sip.HeaderField{field("Contact", contact+";expires=600"), field("Expires", "abc")}, cx.Registration},
		{"an expires parameter of 0 with an Expires that does not read", []sip.HeaderField{field("Contact", contact+";expires=0"), field("Expires", "abc")}, cx.DeRegistration},
		{"a Contact URI that does not read", []sip.HeaderField{field("Contact", "<sip:ue@192.0.2.10:99999>;expires=600")}, cx.Registration},
		{"a Contact URI that does not read, with an expires parameter of 0", []sip.HeaderField{field("Contact", "<sip:ue@192.0.2.10:99999>;expires=0")}, cx.DeRegistration},
		{"no Contact", nil, cx.Registration},
		{"no Contact, with an Expires of 0", []sip.HeaderField{field("Expires", "0")}, cx.Registration},
		{"no Contact, with an Expires that does not read", []sip.HeaderField{field("Expires", "abc")}, cx.Registration},
		{"an expires parameter of 0", []sip.HeaderField{field("Contact", contact+";expires=0")}, cx.DeRegistration},
		{"an Expires of 0", []sip.HeaderField{field("Contact", contact), field("Expires", "0")}, cx.DeRegistration},
		{"* with an Expires of 0", []sip.HeaderField{field("Contact", "*"), field("Expires", "0")}, cx.DeRegistration},
	} {
		for state, h := range hssStates(t) {
			t.Run(form.name+", "+state, func(t *testing.T) {
				h, types := recordingHSS(t, h)
				ue, icscf := setupWith(t, h, func(st *sip.ServerTransaction) {
					st.Respond(sip.NewResponse(st.Request, 200, sip.NewTag()))
				})
				want := 200
				if form.want == cx.DeRegistration && state == "not registered" {
					want = 403
				}
				if r := registerWith(t, ue, icscf, impu, form.fields...); r.StatusCode != want {
					t.Errorf("got %d, want %d", r.StatusCode, want)
				}
				if got := sent(types); len(got) != 1 || got[0] != form.want {
					t.Errorf("UARs %v reached the HSS, want one of type %d", got, form.want)
				}
			})
		}
	}
}
