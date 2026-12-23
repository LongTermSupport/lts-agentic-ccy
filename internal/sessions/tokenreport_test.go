package sessions

import (
	"context"
	"encoding/json"
	"fmt"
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

// lts-agentic-ccy#222: a host cc seat in the token lists is read like a ccy session, where one
// such line used to fail the whole report.
func TestTokenReportReadsAHostCcSeatsLineBesideACcySessions(t *testing.T) {
	h := tokenReportHost(t, usageDocument)

	regdir, err := registry.Dir(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}

	if err = os.WriteFile(tokenfailover.ListsPath(regdir), []byte("ccy-a spare\ncc-b spare\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	lacks(t, "the lists file is read", h.stderr(), "token lists")
	contains(t, "the report as ever", h.stdout(), "NOT PERMITTED: ccy-a on work (declared: spare)")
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
	writeLists(t, h, "ccy-a work,spare\n")
	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	contains(t, "the later-resetting token", h.stdout(), "LATER RESET: ccy-a on work (resets 2026-12-18T00:00:00Z) while spare resets sooner (2026-12-16T00:00:00Z) with headroom")
}

// The failover moves a session by tier, so the report judges it by tier: a session on its first
// tier's token is where the list wants it, however much sooner a later tier's token resets, and the
// failover would never move it.
func TestTokenReportDoesNotFlagASessionOnAnEarlierTierForALaterTiersSoonerReset(t *testing.T) {
	for name, lists := range map[string]string{
		"two tiers":                  "ccy-a work spare\n",
		"the session in a later one": "ccy-a spare work\n",
	} {
		t.Run(name, func(t *testing.T) {
			h := tokenReportHost(t, usageOf(
				tokenJSON("work", "ok", "10", "20", "2026-12-18T00:00:00Z"),
				tokenJSON("spare", "ok", "10", "20", "2026-12-16T00:00:00Z")))
			writeLists(t, h, lists)
			exitCodeIs(t, h.run("token-report"), term.ExitOK, h)
			lacks(t, "a different tier", h.stdout(), "LATER RESET")
		})
	}
}

// Within one tier the sooner reset is the failover's pick, so a session on the later one is flagged.
func TestTokenReportFlagsASessionOnTheLaterResetOfItsOwnTier(t *testing.T) {
	h := tokenReportHost(t, usageOf(
		tokenJSON("work", "ok", "10", "20", "2026-12-18T00:00:00Z"),
		tokenJSON("spare", "ok", "10", "20", "2026-12-16T00:00:00Z"),
		tokenJSON("reserve", "ok", "10", "20", "2026-12-15T12:00:00Z")))
	writeLists(t, h, "ccy-a work,spare reserve\n")
	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	contains(t, "its own tier's sooner token", h.stdout(), "LATER RESET: ccy-a on work (resets 2026-12-18T00:00:00Z) while spare resets sooner")
	lacks(t, "a token of another tier is not a comparison", h.stdout(), "while reserve resets sooner")
}

// The failover prefers the token that resets soonest of its tier, so that is the one the line names,
// whichever order the usage lists the tokens in.
func TestTokenReportNamesTheSoonestResettingTokenOfTheTier(t *testing.T) {
	h := tokenReportHost(t, usageOf(
		tokenJSON("work", "ok", "10", "20", "2026-12-18T00:00:00Z"),
		tokenJSON("spare", "ok", "10", "20", "2026-12-16T00:00:00Z"),
		tokenJSON("extra", "ok", "10", "20", "2026-12-15T12:00:00Z")))
	writeLists(t, h, "ccy-a work,spare,extra\n")
	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	contains(t, "the soonest of the tier", h.stdout(), "while extra resets sooner (2026-12-15T12:00:00Z)")
	lacks(t, "not the first sooner one", h.stdout(), "while spare resets sooner")
}

// A session with no line has no tier, and one on a token its line does not permit is flagged as not
// permitted already, so neither is judged on reset times.
func TestTokenReportDoesNotJudgeResetTimesForASessionWithNoTierOfItsToken(t *testing.T) {
	for name, lists := range map[string]string{
		"no line":             "ccy-z work,spare\n",
		"not in its own line": "ccy-a spare,other\n",
	} {
		t.Run(name, func(t *testing.T) {
			h := tokenReportHost(t, usageOf(
				tokenJSON("work", "ok", "10", "20", "2026-12-18T00:00:00Z"),
				tokenJSON("spare", "ok", "10", "20", "2026-12-16T00:00:00Z")))
			writeLists(t, h, lists)
			h.run("token-report")
			lacks(t, "no tier", h.stdout(), "LATER RESET")
		})
	}
}

// The daily reader sees the list as the file wrote it, tiers and all, so why a move went where it
// did is on the page.
func TestTokenReportShowsTheDeclaredTiersAsTheFileWritesThem(t *testing.T) {
	h := tokenReportHost(t, usageDocument)
	writeLists(t, h, "ccy-a spare,gamma delta\n")
	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	contains(t, "the tiers", h.stdout(), "NOT PERMITTED: ccy-a on work (declared: spare,gamma delta)")
}

func TestTokenReportRefusesAnArgumentItDoesNotKnow(t *testing.T) {
	h := tokenReportHost(t, usageDocument)
	exitCodeIs(t, h.run("token-report", "--all"), term.ExitUsage, h)
}

// tokenJSON is one entry of the usage document; an empty figure or reset is null.
func tokenJSON(name, status, five, seven, reset string) string {
	num := func(s string) string {
		if s == "" {
			return "null"
		}

		return s
	}
	at := "null"

	if reset != "" {
		at = `"` + reset + `"`
	}

	return fmt.Sprintf(`{"name": %q, "file": "%s.1.token", "expires": "2027-01-01", "status": %q, "reason": null, `+
		`"five_hour_pct": %s, "seven_day_pct": %s, "resets": {"five_hour": null, "seven_day": %s}}`,
		name, name, status, num(five), num(seven), at)
}

func usageOf(tokens ...string) string {
	return `{"schema": 1, "error": null, "tokens": [` + strings.Join(tokens, ",") + `]}`
}

// writeLists replaces the token lists file.
func writeLists(t *testing.T, h *harness, lists string) {
	t.Helper()

	regdir, err := registry.Dir(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}

	if err = os.WriteFile(tokenfailover.ListsPath(regdir), []byte(lists), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTokenReportThatReadNothingIsNotCleanButUnreadable(t *testing.T) {
	for name, doc := range map[string]string{
		"a top-level error": `{"schema": 1, "error": "no token directory", "tokens": []}`,
		"a token not ok":    usageOf(tokenJSON("work", "unavailable", "", "", "")),
		"no figure at all":  usageOf(tokenJSON("work", "ok", "", "", "")),
	} {
		t.Run(name, func(t *testing.T) {
			h := tokenReportHost(t, doc)
			writeLists(t, h, "ccy-a work\n")
			exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
			contains(t, name, h.stdout(), "UNREADABLE")
		})
	}
}

func TestTokenReportWithNoTokensInTheUsageIsUnreadableNotClean(t *testing.T) {
	h := tokenReportHost(t, usageOf())
	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	contains(t, "nothing was read", h.stdout(), "UNREADABLE: the usage lists no token")
}

func TestTokenReportJSONPrintsEmptyListsAsEmptyNotNull(t *testing.T) {
	h := tokenReportHost(t, usageOf(tokenJSON("work", "ok", "10", "20", "")))
	writeLists(t, h, "ccy-a work\n")
	exitCodeIs(t, h.run("token-report", "--json"), term.ExitOK, h)
	lacks(t, "a script testing length gets null", h.stdout(), "null\n    ]", `"above_limit": null`, `"unreadable": null`,
		`"not_permitted": null`, `"later_reset": null`, `"no_usage_line": null`)
	contains(t, "empty lists", h.stdout(), `"above_limit": []`, `"unreadable": []`)
}

func TestTokenReportNamesTheStatusOfAnUnreadableToken(t *testing.T) {
	h := tokenReportHost(t, usageOf(tokenJSON("work", "ok", "10", "20", ""), tokenJSON("spare", "unavailable", "", "", "")))
	writeLists(t, h, "ccy-a work\n")
	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	contains(t, "the status", h.stdout(), "UNREADABLE: spare (unavailable)")
}

func TestTokenReportDoesNotCountAnUnusableTokenAsHeadroom(t *testing.T) {
	h := tokenReportHost(t, usageOf(
		tokenJSON("work", "ok", "10", "20", "2026-12-18T00:00:00Z"),
		tokenJSON("spare", "unavailable", "", "", "2026-12-16T00:00:00Z")))
	writeLists(t, h, "ccy-a work\n")
	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	lacks(t, "an unusable sooner token", h.stdout(), "LATER RESET")
}

func TestTokenReportComparesResetTimesAsInstantsNotAsText(t *testing.T) {
	// 2026-12-18T01:00+02:00 is 2026-12-17T23:00Z: sooner than 23:30Z although it sorts later as text.
	h := tokenReportHost(t, usageOf(
		tokenJSON("work", "ok", "10", "20", "2026-12-17T23:30:00Z"),
		tokenJSON("spare", "ok", "10", "20", "2026-12-18T01:00:00+02:00")))
	writeLists(t, h, "ccy-a work,spare\n")
	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	contains(t, "the sooner instant", h.stdout(), "LATER RESET: ccy-a on work")
}

func TestTokenReportEqualResetsAreNotFlagged(t *testing.T) {
	h := tokenReportHost(t, usageOf(
		tokenJSON("work", "ok", "10", "20", "2026-12-18T00:00:00Z"),
		tokenJSON("spare", "ok", "10", "20", "2026-12-18T00:00:00Z")))
	writeLists(t, h, "ccy-a work,spare\n")
	exitCodeIs(t, h.run("token-report"), term.ExitOK, h)
	lacks(t, "equal resets", h.stdout(), "LATER RESET")
}

func TestTokenReportFlagsAResetTimeItCannotRead(t *testing.T) {
	h := tokenReportHost(t, usageOf(tokenJSON("work", "ok", "10", "20", "next tuesday")))
	writeLists(t, h, "ccy-a work\n")
	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	contains(t, "the unreadable reset", h.stdout(), "UNREADABLE: work (reset time not readable)")
}

func TestTokenReportNamesASessionOnATokenWithNoUsageLine(t *testing.T) {
	h := tokenReportHost(t, usageOf(tokenJSON("spare", "ok", "10", "20", "")))
	writeLists(t, h, "ccy-a spare\n")
	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	contains(t, "the unread token", h.stdout(), "NO USAGE LINE: ccy-a on work")
	lacks(t, "a cc session has no token", h.stdout(), "cc-b on")
}

func TestTokenReportFlagsOnTheFiveHourWindowAloneButNotAtTheLimit(t *testing.T) {
	h := tokenReportHost(t, usageOf(tokenJSON("work", "ok", "80", "10", ""), tokenJSON("spare", "ok", "70", "70", "")))
	writeLists(t, h, "ccy-a work\n")
	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	contains(t, "five-hour only", h.stdout(), "ABOVE 70%: work")
	lacks(t, "exactly at the limit is not above it", h.stdout(), "ABOVE 70%: work spare", "ABOVE 70%: spare")
}

func TestTokenReportDoesNotFlagASessionWithNoLine(t *testing.T) {
	h := tokenReportHost(t, usageOf(tokenJSON("work", "ok", "10", "20", "")))
	writeLists(t, h, "ccy-z spare\n")
	exitCodeIs(t, h.run("token-report"), term.ExitOK, h)
	lacks(t, "no declaration", h.stdout(), "NOT PERMITTED")
}

func TestTokenReportHelpSaysWhatItReadsAndWhatItDoesNotShow(t *testing.T) {
	h := newHarness(t)
	exitCodeIs(t, h.run("token-report", "--help"), term.ExitOK, h)
	contains(t, "the help", h.stdout(), "never 0", "no ccy on the PATH", "short-lived cache", "cc session")
}

func TestTokenReportSaysWhyWhenTheUsageCannotBeRead(t *testing.T) {
	h := tokenReportHost(t, "not json")
	exitCodeIs(t, h.run("token-report"), term.ExitFailure, h)
	contains(t, "why", h.stderr(), "token usage")
}
