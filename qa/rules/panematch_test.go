package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A pane's text matched by a string function outside internal/screen names one screen at a time
// (#14, #50, #56, #152): the fixture has strings and regexp matches on a captured pane; asking
// screen for the state, a string that never came from a pane, a pane handed on and a test file
// are not judged.
func TestPaneTextMatched(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), PaneTextMatched, "fix/internal/badpanematch")
}
