package sessions

import (
	"strings"
	"testing"
)

// A dry run's stdout is read as a list of what a restore would do, so the help names each kind
// of line the seat pass writes there beside the records' own.
func TestRestoreHelpNamesTheSeatLinesOfADryRun(t *testing.T) {
	h := newHarness(t)
	exitCodeIs(t, h.run("restore", "--help"), 0, h)
	for _, line := range []string{`"would start `, `"would not start `} {
		if !strings.Contains(h.stdout(), line) {
			t.Errorf("the help does not name the line %s…\" that restore --dry-run prints", line)
		}
	}
}
