package config

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The files of deploy/verification, the deployment whose media relay
// waits for several packets of one source before it latches.

const (
	verificationRelay   = "../../deploy/verification/agw.yaml"
	verificationOverlay = "../../deploy/verification/verification.yaml"
)

// settings returns the lines of a YAML file that are neither blank nor
// a comment.
func settings(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for line := range strings.Lines(string(b)) {
		line = strings.TrimRight(line, "\r\n")
		if s := strings.TrimSpace(line); s != "" && !strings.HasPrefix(s, "#") {
			lines = append(lines, line)
		}
	}
	return lines
}

// TestVerificationRelayDiffersInOneLine: the relay of deploy/verification
// is the one of deploy/compose with latch_confirmation added, and nothing
// else. The relay of deploy/compose keeps the latch on the first packet.
func TestVerificationRelayDiffersInOneLine(t *testing.T) {
	const compose = "../../deploy/compose/agw.yaml"
	const added = "  latch_confirmation: 5"
	got := settings(t, verificationRelay)
	i := slices.Index(got, added)
	if i < 0 {
		t.Fatalf("%s has no line %q", verificationRelay, added)
	}
	if rest := slices.Delete(slices.Clone(got), i, i+1); !slices.Equal(rest, settings(t, compose)) {
		t.Errorf("%s differs from %s in more than %q:\n%s", verificationRelay, compose, added, strings.Join(got, "\n"))
	}

	standard, err := Load(compose)
	if err != nil {
		t.Fatal(err)
	}
	if standard.AGW.LatchConfirmation != 0 {
		t.Errorf("latch_confirmation of %s = %d, want 0", compose, standard.AGW.LatchConfirmation)
	}
	confirming, err := Load(verificationRelay)
	if err != nil {
		t.Fatal(err)
	}
	if confirming.AGW.LatchConfirmation != 5 {
		t.Errorf("latch_confirmation of %s = %d, want 5", verificationRelay, confirming.AGW.LatchConfirmation)
	}
	confirming.AGW.LatchConfirmation = 0
	if !reflect.DeepEqual(confirming, standard) {
		t.Errorf("the two relays differ in more than latch_confirmation:\n%+v\n%+v", confirming, standard)
	}
}

// TestVerificationOverlayChangesOnlyTheRelay: the Compose override mounts
// that file in the relay, and changes nothing else of the deployment.
func TestVerificationOverlayChangesOnlyTheRelay(t *testing.T) {
	b, err := os.ReadFile(verificationOverlay)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := yaml.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"services": map[string]any{"agw": map[string]any{
		"volumes": []any{"./deploy/verification/agw.yaml:/etc/ims/node.yaml:ro"},
	}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %v, want %v", verificationOverlay, got, want)
	}
}
