package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// The fixture holds the defect the rule was written for (a list given the plain runner), a list
// given no runner, the clean form and a test file.
func TestFuzzyListFilter(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "fuzzylistfilter")
	analysistest.Run(t, root, FuzzyListFilter, "fix/internal/sessions")
}
