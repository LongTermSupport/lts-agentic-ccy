package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// The fixture holds the defect the rule was written for (git's exit read with neither verdict),
// the half-read forms (one verdict only), the clean ones (CutShort, both fields, a Result handed
// on unread, a Code of another type), the runner's own package and a test file.
func TestRunCutShort(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "runcutshort")
	analysistest.Run(t, root, RunCutShort, kitModule+"/qakit/proc", "fix/qa/gate")
}
