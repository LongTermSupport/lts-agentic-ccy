package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestVerdictInChildStatus(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), VerdictInChildStatus, "verdictstatus")
}
