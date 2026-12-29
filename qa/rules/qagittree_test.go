package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// The fixture holds both shapes the defect had (a literal argv, and one appended to), a named
// program, argv that only mention git, a test file and a package outside the QA module.
func TestQAGitTree(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "qagittree")
	analysistest.Run(t, root, QAGitTree, "fix/qa/gate", "fix/internal/gitx")
}
