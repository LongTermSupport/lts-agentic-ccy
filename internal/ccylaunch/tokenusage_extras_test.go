package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// withHeaders is the usual answer with more header lines before its end.
func withHeaders(lines ...string) string {
	return strings.TrimSuffix(usageHeaders, "\r\n") + strings.Join(lines, "\r\n") + "\r\n\r\n"
}

const (
	overageRejected = "anthropic-ratelimit-unified-overage-status: rejected\r\n"
	overageReason   = "anthropic-ratelimit-unified-overage-disabled-reason: org_level_disabled\r\n"
	pastTheMark     = "anthropic-ratelimit-unified-7d-surpassed-threshold: true\r\n"
	notPastTheMark  = "anthropic-ratelimit-unified-7d-surpassed-threshold: false\r\n"
	markText        = "▲ past the warning mark"
)

func TestTheOverageStateAndItsReasonAreShownWhenTheAPISentThem(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", withHeaders(overageRejected, overageReason))

	r.answered(t, term.ExitOK)

	if want := "       overage        rejected (org_level_disabled)\n"; !strings.Contains(r.stdout.String(), want) {
		t.Fatalf("no overage line %q:\n%s", want, r.stdout)
	}
}

func TestTheOverageStateAloneIsShownWithoutAReason(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", withHeaders(overageRejected))

	r.answered(t, term.ExitOK)

	if want := "       overage        rejected\n"; !strings.Contains(r.stdout.String(), want) {
		t.Fatalf("no overage line %q:\n%s", want, r.stdout)
	}
}

func TestNoOverageLineIsShownWhenTheAPISentNone(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", usageHeaders)

	r.answered(t, term.ExitOK)

	if strings.Contains(r.stdout.String(), "overage") {
		t.Fatalf("an overage line with nothing sent:\n%s", r.stdout)
	}
}

func TestTheWeeklyBarSaysWhenTheWarningMarkIsPastAndTheFiveHourBarDoesNot(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", withHeaders(pastTheMark))

	r.answered(t, term.ExitOK)

	for _, l := range strings.Split(r.stdout.String(), "\n") {
		if strings.Contains(l, "weekly limit") != strings.Contains(l, markText) {
			t.Fatalf("the marker belongs on the weekly line only, got %q in:\n%s", l, r.stdout)
		}
	}
	if !strings.Contains(r.stdout.String(), markText) {
		t.Fatalf("no marker:\n%s", r.stdout)
	}
}

func TestNoMarkerWhenTheWarningMarkIsNotPast(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", withHeaders(notPastTheMark))

	r.answered(t, term.ExitOK)

	if strings.Contains(r.stdout.String(), markText) {
		t.Fatalf("a marker with the mark not past:\n%s", r.stdout)
	}
}

// The cache entry is shared with the token menu's own reader, which reads four lines: the new
// facts go on a fifth, so an older reader never sees them.
func TestTheNewFactsAreKeptOnAFifthCacheLineAndTheFirstFourAreAsBefore(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", withHeaders(overageRejected, overageReason, pastTheMark))

	r.answered(t, term.ExitOK)

	raw, err := os.ReadFile(filepath.Join(r.cache(), "work.result"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	if len(lines) != 6 || lines[3] != "" {
		t.Fatalf("want file, code, record, cause, extras and the end, got %q", lines)
	}
	for _, want := range []string{"overage=rejected", "overage-reason=org_level_disabled", "surpassed7=true"} {
		if !strings.Contains(lines[4], want) {
			t.Errorf("the fifth line %q lacks %q", lines[4], want)
		}
	}
}

func TestAnAnswerWithNoNewFactsLeavesTheCacheEntryAtFourLines(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", usageHeaders)

	r.answered(t, term.ExitOK)

	raw, err := os.ReadFile(filepath.Join(r.cache(), "work.result"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(raw), "\n"); got != 4 {
		t.Fatalf("want four lines as before, got %d:\n%q", got, raw)
	}
}

// A value that is not a plain word or number may identify an account, so it is never kept.
func TestAValueThatIsNotAPlainWordIsNotKept(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200",
		withHeaders("anthropic-ratelimit-unified-overage-status: someone@example.invalid\r\n"))

	r.answered(t, term.ExitOK)

	raw, err := os.ReadFile(filepath.Join(r.cache(), "work.result"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "someone") || strings.Contains(r.stdout.String(), "someone") {
		t.Fatalf("a value that is not plain was kept or shown:\n%q\n%s", raw, r.stdout)
	}
}

func TestTheJSONReportCarriesTheNewFactsOnlyWhenTheyWereSent(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", withHeaders(overageRejected, overageReason, pastTheMark), "--json")

	r.answered(t, term.ExitOK)

	for _, want := range []string{`"overage_status": "rejected"`, `"overage_disabled_reason": "org_level_disabled"`, `"past_warning_mark": true`} {
		if !strings.Contains(r.stdout.String(), want) {
			t.Errorf("the JSON lacks %s:\n%s", want, r.stdout)
		}
	}
	plain := usageRun(t, []string{"work.2030-06-01.token"}, "200", usageHeaders, "--json")
	plain.answered(t, term.ExitOK)
	for _, not := range []string{"overage", "past_warning_mark"} {
		if strings.Contains(plain.stdout.String(), not) {
			t.Errorf("the JSON names %s with nothing sent:\n%s", not, plain.stdout)
		}
	}
}
