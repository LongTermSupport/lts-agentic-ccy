package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A string literal naming a path under the directory the Go code moved up out of is flagged: the
// defect (a test reading the front's source by its old checkout path, held in a constant and
// handed to a call), an absolute path, a raw string, and a literal in a test file. A path built
// from separate pieces, the directory's name with no slash after it, and the fixed form are not.
func TestOldSourceDir(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), OldSourceDir, "oldsrc/internal/front")
}
