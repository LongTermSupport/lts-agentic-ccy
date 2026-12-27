package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A tmux session name may hold a space, so a listing that put one after the name was split at
// the wrong place for a session a person had named.
func TestTmuxNameField(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), TmuxNameField, "fix/tmuxname")
}
