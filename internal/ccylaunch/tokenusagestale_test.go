package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// A token the provider rejected is reported as such only by a fetch of this run's window: the
// status of a cached answer that has gone stale says nothing of the token now, and the failover
// tool moves a session off any token this report says was answered 401 (review of 0.1.26).
func TestTokenUsageStaleEntryDoesNotReportItsOldHTTPStatus(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", usageHeaders, "--json")
	r.token(t, "work.2030-06-01.token")

	if err := os.WriteFile(filepath.Join(r.pool(), "work.2030-06-01.token"), []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	r.result(t, "work.2030-06-01.token\n401\n\nBad credentials\n", pinnedNow.Add(-time.Hour))
	r.answered(t, term.ExitFailure)

	out := r.stdout.String()
	if !strings.Contains(out, `the cached figures are out of date`) || !strings.Contains(out, `"http_status": null`) {
		t.Fatalf("a stale cached 401 must say the figures are out of date and carry no http_status:\n%s", out)
	}
}

// The same 401 read fresh is the token rejected: its status is reported.
func TestTokenUsageFreshRejectionReportsItsHTTPStatus(t *testing.T) {
	t.Parallel()

	r := usageRun(t, []string{"work.2030-06-01.token"}, "200", usageHeaders, "--json")
	r.token(t, "work.2030-06-01.token")

	if err := os.WriteFile(filepath.Join(r.pool(), "work.2030-06-01.token"), []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	r.result(t, "work.2030-06-01.token\n401\n\nBad credentials\n", pinnedNow.Add(-10*time.Second))
	r.answered(t, term.ExitFailure)

	if out := r.stdout.String(); !strings.Contains(out, `"http_status": 401`) {
		t.Fatalf("a fresh 401 must report its http_status:\n%s", out)
	}
}
