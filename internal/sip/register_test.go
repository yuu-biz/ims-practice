package sip

import (
	"errors"
	"testing"
)

func TestRequestedExpires(t *testing.T) {
	tests := []struct {
		name     string
		contact  string
		expires  string
		want     int
		wildcard bool
		wantErr  bool
	}{
		{"Contact parameter wins", "<sip:ue@192.0.2.1>;expires=600000", "3600", 600000, false, false},
		{"Expires header", "<sip:ue@192.0.2.1>", "0", 0, false, false},
		{"neither", "<sip:ue@192.0.2.1>", "", NoExpires, false, false},
		{"wildcard with zero", "*", "0", 0, true, false},
		{"wildcard with non-zero", "*", "60", 0, false, true},
		{"wildcard without Expires", "*", "", 0, false, true},
		{"Contact parameter that is no number", "<sip:ue@192.0.2.1>;expires=abc", "", 3600, false, false},
		{"negative Contact parameter", "<sip:ue@192.0.2.1>;expires=-5", "", 3600, false, false},
		{"Contact parameter with a sign", "<sip:ue@192.0.2.1>;expires=+60", "", 3600, false, false},
		{"Contact parameter without a value", "<sip:ue@192.0.2.1>;expires", "", 3600, false, false},
		{"Contact parameter of zero that does not read", "<sip:ue@192.0.2.1>;expires=0x0", "0", 3600, false, false},
		{"Contact parameter above 2**32-1", "<sip:ue@192.0.2.1>;expires=99999999999999999999", "", 4294967295, false, false},
		{"Contact parameter with an Expires that does not read", "<sip:ue@192.0.2.1>;expires=600", "abc", 600, false, false},
		{"Expires that is no number", "<sip:ue@192.0.2.1>", "abc", 0, false, true},
		{"negative Expires", "<sip:ue@192.0.2.1>", "-1", 0, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &Message{Method: REGISTER, RequestURI: "sip:" + imsDomain}
			m.Add("Contact", tt.contact)
			if tt.expires != "" {
				m.Add("Expires", tt.expires)
			}
			got, wildcard, err := RequestedExpires(m)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v", err)
			}
			if !tt.wantErr && (got != tt.want || wildcard != tt.wildcard) {
				t.Errorf("got %d, %v; want %d, %v", got, wildcard, tt.want, tt.wildcard)
			}
		})
	}
}

func TestDecrementMaxForwards(t *testing.T) {
	m := &Message{Method: REGISTER, RequestURI: "sip:" + imsDomain}
	m.Add("Max-Forwards", "1")
	if err := DecrementMaxForwards(m); err != nil || m.Get("Max-Forwards") != "0" {
		t.Fatalf("1 -> %q, %v", m.Get("Max-Forwards"), err)
	}
	if err := DecrementMaxForwards(m); !errors.Is(err, ErrTooManyHops) {
		t.Errorf("0: err = %v, want ErrTooManyHops", err)
	}
}
