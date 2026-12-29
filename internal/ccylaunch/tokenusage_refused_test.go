package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const (
	refusedHeaders = "HTTP/2 429\r\nretry-after: 120\r\n\r\n"
	refusedNoWait  = "HTTP/2 429\r\n\r\n"
	refusedText    = "REFUSED: at its limit, retry after 2 minutes"
)

func TestARefusedTokenSaysItIsAtItsLimitAndWhenToRetry(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "429", refusedHeaders)

	r.start(t)

	if !strings.Contains(r.stdout.String(), refusedText) {
		t.Fatalf("no %q:\n%s", refusedText, r.stdout)
	}
}

// A refusal can still carry figures; the retry time holds then as well, and the table says so.
func TestARefusalThatCarriesFiguresIsStillSaidToBeRefused(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "429", withHeaders("retry-after: 120\r\n"))

	r.answered(t, term.ExitOK)

	if !strings.Contains(r.stdout.String(), refusedText) || !strings.Contains(r.stdout.String(), "weekly limit") {
		t.Fatalf("want the figures and the refusal:\n%s", r.stdout)
	}
}

func TestARefusalWithNoRetryTimeStaysRateLimited(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "429", refusedNoWait)

	r.start(t)

	out := r.stdout.String()
	if !strings.Contains(out, "rate limited") || strings.Contains(out, "REFUSED") {
		t.Fatalf("want the plain reason with no retry time sent:\n%s", out)
	}
}

// A retry time is for a refusal; an answer that was not one says nothing of when to retry.
func TestARetryTimeOnAnAnswerThatWasNotARefusalIsNotShown(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", withHeaders("retry-after: 120\r\n"))

	r.answered(t, term.ExitOK)

	if strings.Contains(r.stdout.String(), "REFUSED") {
		t.Fatalf("a refusal shown for an answer that was none:\n%s", r.stdout)
	}
}

func TestTheRetryTimeIsKeptOnTheCacheEntryEvenWithNoFigures(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "429", refusedHeaders)

	r.start(t)

	raw, err := os.ReadFile(filepath.Join(r.cache(), "work.result"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	if len(lines) < 5 || !strings.Contains(lines[4], "retry=120") {
		t.Fatalf("the retry time is not on the fifth line: %q", lines)
	}
}

func TestTheJSONReportGivesWhenAFailoverMayTryAgainForARefusedToken(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "429", refusedHeaders, "--json")

	r.start(t)

	if !strings.Contains(r.stdout.String(), `"retry_at": "2030-01-15T12:02:00Z"`) {
		t.Fatalf("no retry_at two minutes after the pinned time:\n%s", r.stdout)
	}
}
