package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A deadline a test writes itself is flagged in every form; the one named bound, an expired
// deadline, a past time, a sleep and a computed duration are not.
func TestTestDeadline(t *testing.T) {
	t.Parallel()
	analysistest.Run(t, analysistest.TestData(), TestDeadline, "github.com/LongTermSupport/lts-agentic-ccy/testdeadline")
}
