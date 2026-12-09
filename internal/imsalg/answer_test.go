package imsalg

import (
	"testing"

	"github.com/yuu-biz/ims-practice/internal/sip"
)

func TestResponseOf(t *testing.T) {
	tests := []struct {
		name          string
		status        int
		reliable      bool
		preconditions bool
		want          Response
	}{
		{"a 183 that is not reliable", 183, false, false, Unreliable},
		{"a 183 that is not reliable, with preconditions", 183, false, true, Unreliable},
		{"a 180 that is not reliable", 180, false, false, Unreliable},
		{"a reliable 183", 183, true, false, Reliable},
		{"a reliable 183 with preconditions", 183, true, true, ReliableWithPreconditions},
		{"a 200", 200, false, false, Success},
		{"a 200 with preconditions", 200, false, true, Success},
		{"a 200 that names 100rel", 200, true, false, Success},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &sip.Message{StatusCode: tt.status}
			if tt.reliable {
				resp.AddOption("Require", sip.Option100rel)
			}
			if got := ResponseOf(resp, tt.preconditions); got != tt.want {
				t.Errorf("ResponseOf = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestNext takes every state that a request with an offer can reach
// against every kind of response.
func TestNext(t *testing.T) {
	tests := []struct {
		from Answer
		r    Response
		want Answer
	}{
		{Unanswered, Unreliable, Previewed},
		{Unanswered, Reliable, Answered},
		{Unanswered, ReliableWithPreconditions, Ready},
		{Unanswered, Success, Answered},
		{Previewed, Unreliable, Previewed},
		{Previewed, Reliable, Answered},
		{Previewed, ReliableWithPreconditions, Ready},
		{Previewed, Success, Answered},
		// A response after the answer repeats it, preconditions or not.
		{Answered, Unreliable, Answered},
		{Answered, Reliable, Answered},
		{Answered, ReliableWithPreconditions, Answered},
		{Answered, Success, Answered},
		{Ready, Unreliable, Ready},
		{Ready, Reliable, Ready},
		{Ready, ReliableWithPreconditions, Ready},
		// The request has succeeded, and the change with it.
		{Ready, Success, Answered},
	}
	for _, tt := range tests {
		t.Run(tt.from.String()+"/"+tt.r.String(), func(t *testing.T) {
			if got := tt.from.Next(tt.r, true); got != tt.want {
				t.Errorf("%v.Next(%v, true) = %v, want %v", tt.from, tt.r, got, tt.want)
			}
		})
	}
}

// TestNextWithoutAnOffer takes every state that a re-INVITE without an
// offer can reach against every kind of response, and against the PRACK
// that answers its offer.
func TestNextWithoutAnOffer(t *testing.T) {
	tests := []struct {
		from Answer
		r    Response
		want Answer
	}{
		{Unanswered, Unreliable, Previewed},
		{Unanswered, Reliable, Offered},
		{Unanswered, ReliableWithPreconditions, Offered},
		{Unanswered, Success, Answered},
		{Previewed, Unreliable, Previewed},
		{Previewed, Reliable, Offered},
		{Previewed, ReliableWithPreconditions, Offered},
		{Previewed, Success, Answered},
		// A response after the offer repeats it.
		{Offered, Unreliable, Offered},
		{Offered, Reliable, Offered},
		{Offered, ReliableWithPreconditions, Offered},
		{Offered, Success, Answered},
		{Answered, Unreliable, Answered},
		{Answered, Reliable, Answered},
		{Answered, ReliableWithPreconditions, Answered},
		{Answered, Success, Answered},
	}
	for _, tt := range tests {
		t.Run(tt.from.String()+"/"+tt.r.String(), func(t *testing.T) {
			if got := tt.from.Next(tt.r, false); got != tt.want {
				t.Errorf("%v.Next(%v, false) = %v, want %v", tt.from, tt.r, got, tt.want)
			}
		})
	}
	for from, want := range map[Answer]Answer{Unanswered: Unanswered, Previewed: Previewed, Offered: Answered, Answered: Answered} {
		if got := from.AnswerInPRACK(); got != want {
			t.Errorf("%v.AnswerInPRACK() = %v, want %v", from, got, want)
		}
	}
}

func TestDone(t *testing.T) {
	tests := []struct {
		a    Answer
		want bool
	}{
		{Unanswered, false},
		{Previewed, false},
		{Offered, true},
		{Answered, true},
		{Ready, true},
	}
	for _, tt := range tests {
		if got := tt.a.Done(); got != tt.want {
			t.Errorf("%v.Done() = %v, want %v", tt.a, got, tt.want)
		}
	}
}

// TestRollback takes every state, for a request with an offer and for
// a re-INVITE without one.
func TestRollback(t *testing.T) {
	tests := []struct {
		a     Answer
		offer bool
		want  Rollback
	}{
		{Unanswered, true, Rollback{FacingUAC: true}},
		{Previewed, true, Rollback{FacingUAC: true, FacingUAS: true}},
		{Answered, true, Rollback{}},
		{Ready, true, Rollback{FacingUAC: true, FacingUAS: true, Undo: true}},
		{Unanswered, false, Rollback{}},
		{Previewed, false, Rollback{FacingUAS: true}},
		{Offered, false, Rollback{FacingUAS: true}},
		{Answered, false, Rollback{}},
	}
	for _, tt := range tests {
		if got := tt.a.Rollback(tt.offer); got != tt.want {
			t.Errorf("%v.Rollback(%v) = %+v, want %+v", tt.a, tt.offer, got, tt.want)
		}
	}
}

// TestFailures follows the failures of a request within a dialog that
// the Book's chapter on putting the media relay back lists, each row
// named after the failure. A row says whether the request carries an
// offer, which responses the relay took the session description of, and
// how the request ends: with no 2xx, when Rollback says what goes back,
// or with the relay not taking the session description of a response,
// when the node releases the call unless the offer and answer were done
// before that response (Done).
//
// The rows for an error of the relay itself (it refused the Modify of
// the offer, did not answer in time, or has lost the context) are those
// of agw.MediaAsBefore. The rows for an answer in an ACK or a PRACK that
// the relay does not take are not here: the node releases the call
// whatever the request has come to.
func TestFailures(t *testing.T) {
	const (
		no2xx   = "no 2xx"
		refused = "the relay does not take the next SDP"
	)
	tests := []struct {
		name      string
		offer     bool
		responses []Response
		// answeredInPRACK says that the PRACK answered the offer of the
		// last response before the request ended.
		answeredInPRACK bool
		ending          string
		back            Rollback
		release         bool
	}{
		{
			name:   "The far end rejected the offer before answering it (488, the 487 of a cancel, ...)",
			offer:  true,
			ending: no2xx,
			back:   Rollback{FacingUAC: true},
		},
		{
			name:      "Test peer returns 488 after answering in a reliable 183 without preconditions",
			offer:     true,
			responses: []Response{Reliable},
			ending:    no2xx,
			back:      Rollback{},
		},
		{
			name:      "The far end returns 488 or 580, or 487 after a cancel, after answering with preconditions in a reliable 183",
			offer:     true,
			responses: []Response{ReliableWithPreconditions},
			ending:    no2xx,
			back:      Rollback{FacingUAC: true, FacingUAS: true, Undo: true},
		},
		{
			name:      "The far end returns 580 after answering in a reliable 183 without preconditions, and a later reliable 183 sets a precondition",
			offer:     true,
			responses: []Response{Reliable, ReliableWithPreconditions},
			ending:    no2xx,
			back:      Rollback{},
		},
		{
			name:   "No final response",
			offer:  true,
			ending: no2xx,
			back:   Rollback{FacingUAC: true},
		},
		{
			name:      "The relay does not take the answer in a response, also after a 183 that is not reliable showed it",
			offer:     true,
			responses: []Response{Unreliable},
			ending:    refused,
			release:   true,
		},
		{
			name:      "A re-INVITE without an offer gets no 2xx after a 183 that is not reliable showed the offer",
			offer:     false,
			responses: []Response{Unreliable},
			ending:    no2xx,
			back:      Rollback{FacingUAS: true},
		},
		{
			name:      "A re-INVITE without an offer gets no 2xx before the PRACK has answered the offer of a reliable 183, also after a 183 that is not reliable showed one",
			offer:     false,
			responses: []Response{Unreliable, Reliable},
			ending:    no2xx,
			back:      Rollback{FacingUAS: true},
		},
		{
			name:            "A re-INVITE without an offer gets no 2xx after the PRACK has answered the offer of a reliable 183",
			offer:           false,
			responses:       []Response{Reliable},
			answeredInPRACK: true,
			ending:          no2xx,
			back:            Rollback{},
		},
		{
			name:      "The relay does not take the offer in the 2xx of a re-INVITE without an offer, also after such a 183",
			offer:     false,
			responses: []Response{Unreliable},
			ending:    refused,
			release:   true,
		},
		{
			name:    "The relay does not take the offer of a 183 to a re-INVITE without an offer, reliable or not, and the re-INVITE then gets no 2xx",
			offer:   false,
			ending:  refused,
			release: true,
		},
		{
			name:    "The relay does not take the offer of a reliable 183 to a re-INVITE without an offer, and the re-INVITE then gets its 2xx",
			offer:   false,
			ending:  refused,
			release: true,
		},
		{
			name:      "The Modify that puts the relay back fails",
			offer:     true,
			responses: []Response{Unreliable},
			ending:    no2xx,
			back:      Rollback{FacingUAC: true, FacingUAS: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := Unanswered
			for _, r := range tt.responses {
				a = a.Next(r, tt.offer)
			}
			if tt.answeredInPRACK {
				a = a.AnswerInPRACK()
			}
			switch tt.ending {
			case no2xx:
				if got := a.Rollback(tt.offer); got != tt.back {
					t.Errorf("after %v: Rollback(%v) = %+v, want %+v", tt.responses, tt.offer, got, tt.back)
				}
			case refused:
				if got := !a.Done(); got != tt.release {
					t.Errorf("after %v: the call is released = %v, want %v", tt.responses, got, tt.release)
				}
			}
		})
	}
}
