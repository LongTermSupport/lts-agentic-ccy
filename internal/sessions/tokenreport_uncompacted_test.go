package sessions

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// since is when the failover first could not compact ccy-a.
var since = time.Date(2026, 12, 15, 7, 0, 0, 0, time.UTC)

// cleanReportHost is a host whose report flags nothing: ccy-a runs on the token it is declared on,
// which is well under the limit.
func cleanReportHost(t *testing.T) *harness {
	t.Helper()
	h := tokenReportHost(t, usageOf(tokenJSON("work", "ok", "10", "20", "")))
	writeLists(t, h, "ccy-a work\n")

	return h
}

// writeUncompacted is the failover recording a session it could not compact.
func writeUncompacted(t *testing.T, h *harness, session, text string) {
	t.Helper()

	regdir, err := registry.Dir(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(filepath.Dir(regdir), "token-failover", "uncompacted")
	if err = os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	if err = os.WriteFile(filepath.Join(dir, session), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The failover keeps a session it cannot compact where it is. The daily check names it, so that a
// decision is made about it rather than a silent stall.
func TestTokenReportNamesASessionTheFailoverCouldNotCompact(t *testing.T) {
	h := cleanReportHost(t)
	writeUncompacted(t, h, "ccy-a", fmt.Sprintf("%d work the provider refused the call\n", since.Unix()))

	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	contains(t, "the uncompacted session", h.stdout(),
		"NOT COMPACTED: ccy-a on work since 2026-12-15T07:00:00Z (the provider refused the call)")
}

func TestTokenReportJSONCarriesTheUncompactedSessionsAndEmptyIsNotNull(t *testing.T) {
	h := cleanReportHost(t)
	exitCodeIs(t, h.run("token-report", "--json"), term.ExitOK, h)
	contains(t, "an empty list", h.stdout(), `"not_compacted": []`)

	writeUncompacted(t, h, "ccy-a", fmt.Sprintf("%d work the provider refused the call\n", since.Unix()))
	exitCodeIs(t, h.run("token-report", "--json"), term.ExitFailure, h)
	contains(t, "the entry", h.stdout(), `"not_compacted": [`, "ccy-a on work since 2026-12-15T07:00:00Z")
}

// A record the failover has not cleared yet is not the session's state when the session is gone or
// is on another token: only what is true now is flagged.
func TestTokenReportIgnoresARecordOfASessionThatIsGoneOrMoved(t *testing.T) {
	h := cleanReportHost(t)
	writeUncompacted(t, h, "ccy-gone", fmt.Sprintf("%d work refused\n", since.Unix()))
	writeUncompacted(t, h, "ccy-a", fmt.Sprintf("%d spare refused\n", since.Unix()))

	exitCodeIs(t, h.run("token-report"), term.ExitOK, h)
	lacks(t, "stale records", h.stdout(), "NOT COMPACTED")
}

// A record that cannot be read is said, never read as nothing to report.
func TestTokenReportSaysWhenTheUncompactedRecordCannotBeRead(t *testing.T) {
	h := cleanReportHost(t)
	writeUncompacted(t, h, "ccy-a", "not an epoch\n")

	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	contains(t, "why", h.stderr(), "uncompacted")
}

func TestTokenReportHelpNamesTheUncompactedFlag(t *testing.T) {
	h := newHarness(t)
	exitCodeIs(t, h.run("token-report", "--help"), term.ExitOK, h)
	contains(t, "the help", h.stdout(), "NOT COMPACTED")
}
