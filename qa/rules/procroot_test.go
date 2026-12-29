package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestProcRoot(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), ProcRoot,
		"github.com/LongTermSupport/lts-agentic-ccy/cmd/procroot",
		"github.com/LongTermSupport/lts-agentic-ccy/internal/procfs")
}
