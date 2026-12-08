package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// The checkout root found by a hand-counted climb of ".." elements is flagged: the defect (a
// test's repoRoot as filepath.Abs(filepath.Join("..", "..", "..")), the climb the move out of
// src-go/ left one level short), a climb under a read, through a named constant, a "../.."
// piece of path.Join, and a "../../" literal held in a constant or handed to a call, in a test
// file too. A single "..", a climb from a named directory, a link's target (os.Symlink's first
// argument) and the fixed form (the root from the module's go.mod) are not.
func TestCheckoutRootClimb(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), CheckoutRootClimb, "rootclimb/internal/climb")
}
