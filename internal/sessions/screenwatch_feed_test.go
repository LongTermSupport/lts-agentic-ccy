package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// unitText reads the installed screen-watch unit.
func unitText(t *testing.T, h *harness) string {
	t.Helper()

	text, err := os.ReadFile(filepath.Clean(h.failoverUnit("ccy-session-screen-watch.service")))
	if err != nil {
		t.Fatal(err)
	}

	return string(text)
}

// Plan 00014 Task 3.3: `screen-watch enable --feed` writes the unit with the failed-delivery feed
// on, and a plain `enable` after it writes the unit without, since a flag left out removes what it
// wrote.
func TestScreenWatchEnableFeedSwitchesTheFeedOnAndAPlainEnableSwitchesItOff(t *testing.T) {
	h := screenWatchHost(t)
	exitCodeIs(t, h.run("screen-watch", "enable", "--feed"), 0, h)

	if !strings.Contains(unitText(t, h), "_ccy-session-screen-watch --feed\n") {
		t.Fatalf("the unit has no feed:\n%s", unitText(t, h))
	}

	h.out.Reset()
	exitCodeIs(t, h.run("screen-watch", "enable"), 0, h)

	if strings.Contains(unitText(t, h), "--feed") {
		t.Fatalf("a plain enable left the feed on:\n%s", unitText(t, h))
	}

	if h.stdout() != "screen-watch ENABLED (units written)\n" {
		t.Errorf("stdout %q: a changed unit is written, not left", h.stdout())
	}
}

// The flag belongs to enable alone, and only once; anything else is a usage error before anything
// is written.
func TestScreenWatchFeedIsAUsageErrorAnywhereButEnable(t *testing.T) {
	for _, args := range [][]string{
		{"screen-watch", "disable", "--feed"},
		{"screen-watch", "status", "--feed"},
		{"screen-watch", "enable", "--bogus"},
		{"screen-watch", "enable", "--feed", "--feed"},
		{"screen-watch", "--feed"},
	} {
		h := screenWatchHost(t)
		exitCodeIs(t, h.run(args...), 64, h)

		if _, err := os.Stat(h.failoverUnit("ccy-session-screen-watch.service")); err == nil {
			t.Errorf("%q wrote the unit", args)
		}
	}
}
