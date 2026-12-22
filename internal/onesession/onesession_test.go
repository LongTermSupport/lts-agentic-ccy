package onesession

import (
	"slices"
	"testing"
)

// These are Claude Code's own switches, spelled as it reads them; a wrong name does nothing.
func TestEnvTurnsOffTheDaemonAndTheAutoUpdate(t *testing.T) {
	want := []string{"CLAUDE_CODE_DISABLE_AGENT_VIEW=1", "DISABLE_AUTOUPDATER=1"}
	if got := Env(); !slices.Equal(got, want) {
		t.Fatalf("Env() = %q, want %q", got, want)
	}
}
