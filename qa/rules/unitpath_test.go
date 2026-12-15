package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A unit text that runs a command from the user's ~/.local/bin without that directory on its PATH
// is flagged: the seat sweep's unit as it was, the same built from constants, a literal in a call,
// a tilde and a /home/<user> path, and a PATH that names another directory, another variable or
// none. The fixed forms, the directory later in a quoted Environment=, a unit of system commands, a
// timer, a key that runs nothing and text with no service section are not.
func TestUnitLocalBinPath(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), UnitLocalBinPath, "unitpath/internal/units")
}
