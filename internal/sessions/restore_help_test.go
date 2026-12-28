package sessions

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
)

// A dry run's stdout is read as a list of what a restore would do, so the help names each kind
// of line written there, the seat pass's beside the records' own.
func TestRestoreHelpNamesEveryLineADryRunPrintsOnStdout(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	w := newSeatWorld(t, h)
	w.seat(t, "repo.1+site.podman")
	w.seat(t, "repo.2+site.podman")
	w.ran(t, "1@alpha", seatConvA, "Plan the release")
	w.ran(t, "2@alpha", seatConvB, "")
	record(t, h, registry.Record{
		Name: "ccy-gone", Dir: filepath.Join(h.root, "gone"),
		Launcher: "/launch/ccy", Prefix: "ccy", Restore: true,
	})

	exitCodeIs(t, h.run("restore", "--dry-run"), 1, h)
	kindOf := regexp.MustCompile(`^would (?:not )?\w+ `)
	printed := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSuffix(h.stdout(), "\n"), "\n") {
		kind := kindOf.FindString(line)
		if kind == "" {
			t.Fatalf("a stdout line of no kind: %q", line)
		}
		printed[kind] = true
	}
	for _, kind := range []string{"would fail ", "would start ", "would not start "} {
		if !printed[kind] {
			t.Fatalf("the fixture printed no %q line: %q", kind, h.stdout())
		}
	}

	h.out.Reset()
	exitCodeIs(t, h.run("restore", "--help"), 0, h)
	for kind := range printed {
		if !strings.Contains(h.stdout(), `"`+kind) {
			t.Errorf("the help does not name the line \"%s…\" that restore --dry-run prints", kind)
		}
	}
}
