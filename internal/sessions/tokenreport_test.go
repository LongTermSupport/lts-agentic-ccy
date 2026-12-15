package sessions

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tokenfailover"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// usageDocument is the --token-usage --json document for two pool tokens: "work" has no
// five-hour figure (the API did not report one) and a seven-day figure over the failover's limit;
// "spare" has both and little used. Names only, never a value.
const usageDocument = `{
  "schema": 1,
  "generated_at": "2026-12-15T08:00:00Z",
  "scale": "percent",
  "error": null,
  "tokens": [
    {"name": "work", "file": "work.1.token", "expires": "2027-01-01T00:00:00Z", "status": "ok", "reason": null,
     "five_hour_pct": null, "seven_day_pct": 82, "resets": {"five_hour": null, "seven_day": "2026-12-18T00:00:00Z"},
     "binding_limit": "seven_day", "http_status": 200, "fetched_at": "2026-12-15T07:59:00Z", "warnings": [], "shadowed": []},
    {"name": "spare", "file": "spare.1.token", "expires": "2027-01-01T00:00:00Z", "status": "ok", "reason": null,
     "five_hour_pct": 10, "seven_day_pct": 20, "resets": {"five_hour": "2026-12-15T11:00:00Z", "seven_day": "2026-12-18T00:00:00Z"},
     "binding_limit": "five_hour", "http_status": 200, "fetched_at": "2026-12-15T07:59:00Z", "warnings": [], "shadowed": []}
  ]
}`

// tokenReportHost is probeTables' host (ccy-a runs on the token "work") with the usage document
// given and a token lists file declaring that ccy-a may use only "spare".
func tokenReportHost(t *testing.T, document string) *harness {
	t.Helper()
	h := newHarness(t)
	probeTables(h, h.env["HOME"])
	h.app.TokenUsage = func(context.Context) ([]byte, error) { return []byte(document), nil }
	regdir, err := registry.Dir(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	lists := tokenfailover.ListsPath(regdir)
	if err = os.MkdirAll(filepath.Dir(lists), 0o750); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(lists, []byte("ccy-a spare\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestTokenReportJoinsUsageWithTheSessionsOnEachTokenAndFlagsWhatNeedsLooking(t *testing.T) {
	h := tokenReportHost(t, usageDocument)
	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	out := h.stdout()
	contains(t, "work's row", out, "work")
	contains(t, "the session on work", out, "ccy-a")
	contains(t, "a missing five-hour figure", out, "5h not reported")
	lacks(t, "a missing figure is never 0", out, "5h 0%")
	contains(t, "above the failover limit", out, "ABOVE 70%: work")
	contains(t, "not permitted by its declaration", out, "NOT PERMITTED: ccy-a on work (declared: spare)")
	lacks(t, "a token under the limit is not flagged", out, "ABOVE 70%: spare")
}

func TestTokenReportWithNothingFlaggedExitsZero(t *testing.T) {
	h := tokenReportHost(t, strings.ReplaceAll(usageDocument, `"seven_day_pct": 82`, `"seven_day_pct": 30`))
	regdir, err := registry.Dir(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(tokenfailover.ListsPath(regdir), []byte("ccy-a work\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	exitCodeIs(t, h.run("token-report"), term.ExitOK, h)
	lacks(t, "nothing flagged", h.stdout(), "ABOVE")
	lacks(t, "nothing flagged", h.stdout(), "NOT PERMITTED")
}

func TestTokenReportJSONCarriesTheSameFindingsAndNoTokenValue(t *testing.T) {
	h := tokenReportHost(t, usageDocument)
	exitCodeIs(t, h.run("token-report", "--json"), term.ExitFailure, h)
	lacks(t, "no file of a token", h.stdout(), "work.1.token")

	var rep tokenReportDoc
	if err := json.Unmarshal([]byte(h.stdout()), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, h.stdout())
	}

	if len(rep.Tokens) != 2 || rep.Tokens[0].Name != "work" || !slices.Equal(rep.Tokens[0].Sessions, []string{"ccy-a"}) {
		t.Fatalf("tokens %+v", rep.Tokens)
	}

	if rep.Tokens[0].FiveHourPct != nil {
		t.Fatalf("a missing figure is null, got %v", *rep.Tokens[0].FiveHourPct)
	}

	if !slices.Equal(rep.Flags.Above, []string{"work"}) || len(rep.Flags.NotPermitted) != 1 {
		t.Fatalf("flags %+v", rep.Flags)
	}
}

func TestTokenReportFlagsASessionOnALaterResettingTokenWhileASoonerOneHasHeadroom(t *testing.T) {
	doc := strings.ReplaceAll(usageDocument, `"five_hour": "2026-12-15T11:00:00Z", "seven_day": "2026-12-18T00:00:00Z"`,
		`"five_hour": "2026-12-15T11:00:00Z", "seven_day": "2026-12-16T00:00:00Z"`)
	h := tokenReportHost(t, doc)
	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	contains(t, "the later-resetting token", h.stdout(), "LATER RESET: ccy-a on work (resets 2026-12-18T00:00:00Z) while spare resets sooner (2026-12-16T00:00:00Z) with headroom")
}

func TestTokenReportRefusesAnArgumentItDoesNotKnow(t *testing.T) {
	h := tokenReportHost(t, usageDocument)
	exitCodeIs(t, h.run("token-report", "--all"), term.ExitUsage, h)
}

func TestTokenReportSaysWhyWhenTheUsageCannotBeRead(t *testing.T) {
	h := tokenReportHost(t, "not json")
	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	contains(t, "why", h.stderr(), "token usage")
}
