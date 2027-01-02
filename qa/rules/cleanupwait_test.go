package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A cleanup's wait on a command the test's context bounds is flagged, directly, through a derived
// context or a struct field; a command detached from it, and a wait in the test body, are not.
func TestCleanupWaitContext(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), CleanupWaitContext, "github.com/LongTermSupport/lts-agentic-ccy/cleanupwait")
}
