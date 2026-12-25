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

// newNo5hPath is where the operator declares it: ccy's configuration directory, which a seat can
// be given the right to write, unlike the token directory.
func newNo5hPath(r *run) string {
	return filepath.Join(filepath.Dir(r.front.Self), "machine", "config", "ccy", "no-5h-window")
}

// oldNo5hPath is the deprecated place, the token directory, which no seat may write.
func oldNo5hPath(r *run) string { return filepath.Join(r.pool(), "no-5h-window") }

// declareNo5h writes the operator's declaration into ccy's configuration directory: one token
// name a line.
func declareNo5h(t *testing.T, r *run, names ...string) {
	t.Helper()
	writeNo5h(t, newNo5hPath(r), names...)
}

// declareNo5hOldLocation writes it in the deprecated place.
func declareNo5hOldLocation(t *testing.T, r *run, names ...string) {
	t.Helper()
	writeNo5h(t, oldNo5hPath(r), names...)
}

func writeNo5h(t *testing.T, path string, names ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(names, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheDeclarationLivesInCcysConfigurationDirectoryAndNeedsNoDeprecationLine(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", sevenDayOnly)
	declareNo5h(t, r, "work")

	r.answered(t, term.ExitOK)

	if !strings.Contains(r.stdout.String(), "5-hour limit   none declared") {
		t.Fatalf("the declaration in the new place was not read:\n%s", r.stdout)
	}
	if strings.Contains(r.stderr.String(), "deprecated") {
		t.Fatalf("a declaration in the new place was called deprecated:\n%s", r.stderr)
	}
}

// A reply without any rate-limit header carries no figures, so there is nothing a declaration
// could explain: the failover must not read the token as one with no 5-hour window.
func TestAReplyWithoutFiguresIsNoEvidenceEitherForADeclaredToken(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", "", "--json")
	declareNo5h(t, r, "work")

	r.start(t)

	if !strings.Contains(r.stdout.String(), `"status": "unavailable"`) || strings.Contains(r.stdout.String(), "no_5h_window") {
		t.Fatalf("a reply with no figures was read as a declared token with no 5-hour window:\n%s", r.stdout)
	}
}

// A relative place would read a file from wherever ccy happened to start.
func TestARelativeConfigurationDirectoryStopsTheReport(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", sevenDayOnly)
	r.setenv("XDG_CONFIG_HOME=relative/place")

	r.start(t)

	if !strings.Contains(r.stderr.String(), "must be an absolute directory") {
		t.Fatalf("a relative configuration directory was accepted:\n%s", r.stderr)
	}
}

// One release keeps reading the old place, with a line saying where it moved to.
func TestTheDeclarationInTheTokenDirectoryIsStillReadWithADeprecationLine(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", sevenDayOnly)
	declareNo5hOldLocation(t, r, "work")

	r.answered(t, term.ExitOK)

	if !strings.Contains(r.stdout.String(), "5-hour limit   none declared") {
		t.Fatalf("the old declaration was not read:\n%s", r.stdout)
	}
	for _, want := range []string{"deprecated", oldNo5hPath(r), newNo5hPath(r)} {
		if !strings.Contains(r.stderr.String(), want) {
			t.Fatalf("the deprecation line lacks %q:\n%s", want, r.stderr)
		}
	}
}

func TestTheDeprecationLineStaysOffTheJSONOnStdout(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", sevenDayOnly, "--json")
	declareNo5hOldLocation(t, r, "work")

	r.answered(t, term.ExitOK)

	if strings.Contains(r.stdout.String(), "deprecated") || !strings.Contains(r.stderr.String(), "deprecated") {
		t.Fatalf("stdout:\n%s\nstderr:\n%s", r.stdout, r.stderr)
	}
}

// The new place is the declaration; the old file is then only a stale copy, and says so.
func TestTheNewDeclarationWinsAndTheOldOneIsSaidToBeIgnored(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token", "other.2030-06-01.token"}, "200", sevenDayOnly)
	declareNo5h(t, r, "work")
	declareNo5hOldLocation(t, r, "other")

	r.answered(t, term.ExitOK)

	out := r.stdout.String()
	if strings.Count(out, "none declared") != 1 || strings.Count(out, "warning: 5-hour: "+noWindowWarn) != 1 {
		t.Fatalf("want only the new declaration applied:\n%s", out)
	}
	if !strings.Contains(r.stderr.String(), "ignored") {
		t.Fatalf("a stale old declaration was not said to be ignored:\n%s", r.stderr)
	}
}

// A missing 5-hour header on an error reply says nothing of the account: the service refused the
// question, it did not answer it.
func TestAnErrorReplyIsNoEvidenceThatADeclaredTokenHasNoFiveHourWindow(t *testing.T) {
	t.Parallel()

	for _, code := range []string{"429", "403", "500"} {
		t.Run(code, func(t *testing.T) {
			r := usageRun(t, []string{"work.2030-06-01.token"}, code, sevenDayOnly)
			declareNo5h(t, r, "work")

			r.answered(t, term.ExitOK)

			out := r.stdout.String()
			if strings.Contains(out, "none declared") {
				t.Fatalf("an HTTP %s reply was taken as evidence of no 5-hour window:\n%s", code, out)
			}
			if !strings.Contains(out, "warning: 5-hour: "+noWindowWarn) {
				t.Fatalf("the missing 5-hour figure on an HTTP %s reply was not warned of:\n%s", code, out)
			}
		})
	}
}

func TestTheJSONReportDoesNotNameADeclaredTokenWhoseReplyWasAnError(t *testing.T) {
	t.Parallel()

	for _, code := range []string{"429", "403"} {
		t.Run(code, func(t *testing.T) {
			r := usageRun(t, []string{"work.2030-06-01.token"}, code, sevenDayOnly, "--json")
			declareNo5h(t, r, "work")

			r.answered(t, term.ExitOK)

			if strings.Contains(r.stdout.String(), "no_5h_window") {
				t.Fatalf("the failover would read an HTTP %s reply as a declared token with no 5-hour window:\n%s", code, r.stdout)
			}
		})
	}
}

func TestADeclaredTokenWithNoFiveHourWindowIsNotWarnedAbout(t *testing.T) {
	t.Parallel()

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
	t.Parallel()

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
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", fiveHourOnly)
	declareNo5h(t, r, "work")

	r.answered(t, term.ExitOK)

	if !strings.Contains(r.stdout.String(), "warning: 7-day: "+noWindowWarn) {
		t.Fatalf("a missing 7-day window must always warn:\n%s", r.stdout)
	}
}

func TestADeclaredTokenThatReportsAFiveHourWindowIsShownAsReported(t *testing.T) {
	t.Parallel()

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
	t.Parallel()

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
	t.Parallel()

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

func TestADeclarationInTheConfigurationDirectoryThatCannotBeReadStopsTheReport(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", sevenDayOnly)
	if err := os.MkdirAll(newNo5hPath(r), 0o700); err != nil {
		t.Fatal(err)
	}

	code := r.start(t)

	if code == term.ExitOK || !strings.Contains(r.stderr.String(), newNo5hPath(r)) {
		t.Fatalf("exit %d, stderr %q: want a failure naming the declaration", code, r.stderr)
	}
}

func TestADeclarationThatCannotBeReadStopsTheReport(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", sevenDayOnly)
	if err := os.Mkdir(filepath.Join(r.pool(), "no-5h-window"), 0o700); err != nil {
		t.Fatal(err)
	}

	code := r.start(t)

	if code == term.ExitOK || !strings.Contains(r.stderr.String(), "no-5h-window") {
		t.Fatalf("exit %d, stderr %q: want a failure naming the declaration", code, r.stderr)
	}
}
