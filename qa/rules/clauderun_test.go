package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// The class of issue 245: a seat's Claude started without what keeps it the only one in its run.
func TestTeamchatClaudeRun(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), TeamchatClaudeRun, "fix/seat/badclauderun")
}
