package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const (
	sevenDayOnly = "anthropic-ratelimit-unified-7d-utilization: 0.2\nanthropic-ratelimit-unified-7d-reset: 1894716000\n"
	fiveHourOnly = "anthropic-ratelimit-unified-5h-utilization: 0.2\nanthropic-ratelimit-unified-5h-reset: 1894708000\n"
	bothWindows  = sevenDayOnly + fiveHourOnly
	noWindowWarn = "the API did not report it"
)

// declareNo5h writes the operator's declaration into the token directory: one token name a line.
func declareNo5h(t *testing.T, r *run, names ...string) {
	t.Helper()
	text := strings.Join(names, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(r.pool(), "no-5h-window"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestADeclaredTokenWithNoFiveHourWindowIsNotWarnedAbout(t *testing.T) {
	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", sevenDayOnly)
	declareNo5h(t, r, "work")

	r.answered(t, term.ExitOK)

	out := r.stdout.String()
	if !strings.Contains(out, "5-hour limit   none declared") {
		t.Fatalf("the output does not say there is no 5-hour limit:\n%s", out)
	}
	if strings.Contains(out, "warning") {
		t.Fatalf("a declared token was warned about:\n%s", out)
	}
}

func TestAnUndeclaredTokenWithNoFiveHourWindowStillWarns(t *testing.T) {
	r := usageRun(t, []string{"work.2030-06-01.token", "other.2030-06-01.token"}, "200", sevenDayOnly)
	declareNo5h(t, r, "work")

	r.answered(t, term.ExitOK)

	out := r.stdout.String()
	if strings.Count(out, "warning: 5-hour: "+noWindowWarn) != 1 {
		t.Fatalf("want exactly the undeclared token warned about:\n%s", out)
	}
	if strings.Count(out, "none declared") != 1 {
		t.Fatalf("want exactly the declared token marked:\n%s", out)
	}
}

func TestADeclaredTokenStillWarnsOfAMissingSevenDayWindow(t *testing.T) {
	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", fiveHourOnly)
	declareNo5h(t, r, "work")

	r.answered(t, term.ExitOK)

	if !strings.Contains(r.stdout.String(), "warning: 7-day: "+noWindowWarn) {
		t.Fatalf("a missing 7-day window must always warn:\n%s", r.stdout)
	}
}

func TestADeclaredTokenThatReportsAFiveHourWindowIsShownAsReported(t *testing.T) {
	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", bothWindows)
	declareNo5h(t, r, "work")

	r.answered(t, term.ExitOK)

	if strings.Contains(r.stdout.String(), "none declared") {
		t.Fatalf("a declaration hid a window the API reported:\n%s", r.stdout)
	}
}

// A declaration explains an absent 5-hour window, not one the API sent badly: that is still a
// fault, said as such, and never "none declared".
func TestADeclaredTokenWhoseFiveHourFigureIsBadStillWarnsAndIsNotCalledNone(t *testing.T) {
	headers := "anthropic-ratelimit-unified-5h-utilization: high\n" + sevenDayOnly
	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", headers)
	declareNo5h(t, r, "work")

	r.answered(t, term.ExitOK)

	out := r.stdout.String()
	if !strings.Contains(out, "warning: 5-hour: the API sent a value that is not a number") {
		t.Fatalf("a bad 5-hour figure must still warn:\n%s", out)
	}
	if strings.Contains(out, "none declared") {
		t.Fatalf("a bad figure was called no limit:\n%s", out)
	}
}

func TestTheJSONReportNamesADeclaredTokenAndDropsItsWarning(t *testing.T) {
	r := usageRun(t, []string{"work.2030-06-01.token", "other.2030-06-01.token"}, "200", sevenDayOnly, "--json")
	declareNo5h(t, r, "work")

	r.answered(t, term.ExitOK)

	out := r.stdout.String()
	if strings.Count(out, `"no_5h_window": true`) != 1 {
		t.Fatalf("want exactly the declared token named in the JSON:\n%s", out)
	}
	if strings.Count(out, "5-hour: "+noWindowWarn) != 1 {
		t.Fatalf("want only the undeclared token's warning in the JSON:\n%s", out)
	}
}

func TestADeclarationThatCannotBeReadStopsTheReport(t *testing.T) {
	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", sevenDayOnly)
	if err := os.Mkdir(filepath.Join(r.pool(), "no-5h-window"), 0o700); err != nil {
		t.Fatal(err)
	}

	code := r.start(t)

	if code == term.ExitOK || !strings.Contains(r.stderr.String(), "no-5h-window") {
		t.Fatalf("exit %d, stderr %q: want a failure naming the declaration", code, r.stderr)
	}
}
