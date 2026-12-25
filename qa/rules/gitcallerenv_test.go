package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestGitCallerEnv(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), GitCallerEnv, "github.com/LongTermSupport/lts-agentic-ccy/cmd/gitcallerenv")
}
