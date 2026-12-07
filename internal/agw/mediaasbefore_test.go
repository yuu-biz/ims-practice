package agw

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

// The failures of a renegotiation that turn on what the media node
// answered, with the errors as a controller gets them.
func TestMediaAsBefore(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"the relay refused the Modify of the offer", rejected{fmt.Errorf("%w: PUT /contexts/c1/terminations/access: unknown mode", ErrBadRequest)}, true},
		{"the relay had no port for a new context", fmt.Errorf("%w: %w", ErrRejected, ErrNoPort), true},
		{"the relay did not answer in time", fmt.Errorf("agw: PUT /contexts/c1/terminations/access: %w", context.DeadlineExceeded), false},
		{"the relay has lost the context", rejected{fmt.Errorf("%w: PUT /contexts/c1/terminations/access: no such context", ErrNoContext)}, false},
		{"the relay has lost the termination", fmt.Errorf("%w: %w", ErrRejected, ErrNoTermination), false},
		{"an error that no media node answered", errors.New("pcscf: the media relay is not in the list of this P-CSCF"), false},
		{"no error", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MediaAsBefore(tt.err); got != tt.want {
				t.Errorf("MediaAsBefore(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
