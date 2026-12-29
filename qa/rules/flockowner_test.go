package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestFlockOwner(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), FlockOwner,
		"github.com/LongTermSupport/lts-agentic-ccy/cmd/flockowner",
		"github.com/LongTermSupport/lts-agentic-ccy/internal/flock")
}
