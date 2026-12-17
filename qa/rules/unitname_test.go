package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// A unit name, a path that ends in one, the passphrase drop-in and its variable written out
// anywhere but internal/unitnames are copies of a fact that has one home (plan 00023): the forms
// the code holds today, built from constants too. Prose that merely mentions a unit, a unit that is
// not one of the three, a test file and the defining package itself are not.
func TestUnitNameLiteral(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), UnitNameLiteral, "unitname/internal/other", "unitname/internal/unitnames")
}
