package rules

import (
	"slices"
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

// The rule builds the names it looks for from stems, so that its own source holds no copy of them;
// this is where they are written out, as the values installed hosts hold.
func TestTheNamesTheRuleLooksForAreTheOnesHostsHold(t *testing.T) {
	want := []string{"ccy-sessions-restore.service", "ccy-sessions-set-going.service", "ccy-sessions-post-boot.service"}

	if !slices.Equal(bootUnitNames, want) {
		t.Errorf("the rule looks for %q, hosts hold %q", bootUnitNames, want)
	}

	if unitRestoreName != want[0] {
		t.Errorf("the restore is %q, want %q", unitRestoreName, want[0])
	}

	if unitPassphraseEnv != "CCY_RESTORE_SSH_PASSPHRASE_FILE" {
		t.Errorf("the variable is %q", unitPassphraseEnv)
	}
}
