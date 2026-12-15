package badtoolskip

import (
	"os/exec"
	"testing"
)

// Not a test file: the rule judges tests only, so this skip is not flagged.
func skipInAHelper(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed")
	}
}
