package sessions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccylaunch"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tokenfailover"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// cmdTokenReport names the read-only token report (ccy#195).
const cmdTokenReport = "token-report"

const (
	notReported = "not reported"
	flagJSON    = "--json"
)

// usageDoc is the part of `ccy --token-usage --json` (schema 1) the report reads. A window the
// API did not report is null, never 0, and stays a nil pointer here.
type usageDoc struct {
	Error  *string      `json:"error"`
	Tokens []usageToken `json:"tokens"`
}

type usageToken struct {
	Name        string   `json:"name"`
	Status      string   `json:"status"`
	FiveHourPct *float64 `json:"five_hour_pct"`
	SevenDayPct *float64 `json:"seven_day_pct"`
	Resets      struct {
		SevenDay *string `json:"seven_day"`
	} `json:"resets"`
}

// tokenRow is one token of the report: its figures and the sessions running on it. Only names and
// percentages leave the report, never a token value or its file.
type tokenRow struct {
	Name        string   `json:"name"`
	Status      string   `json:"status"`
	FiveHourPct *float64 `json:"five_hour_pct"`
	SevenDayPct *float64 `json:"seven_day_pct"`
	SevenReset  *string  `json:"seven_day_resets"`
	Sessions    []string `json:"sessions"`
}

// tokenFlags are the three things the daily check looks for.
type tokenFlags struct {
	Above        []string `json:"above_limit"`
	NotPermitted []string `json:"not_permitted"`
	LaterReset   []string `json:"later_reset"`
	// Unreadable is what the report could not read: a report that read nothing is not a clean one.
	Unreadable []string `json:"unreadable"`
	// NoUsage names a session on a token the usage document has no line for.
	NoUsage []string `json:"no_usage_line"`
	// NotCompacted names a session the failover keeps where it is because it could not compact it:
	// a human decides about it, so it is named rather than left to stall.
	NotCompacted []string `json:"not_compacted"`
}

func (f tokenFlags) any() bool {
	return len(f.Above)+len(f.NotPermitted)+len(f.LaterReset)+len(f.Unreadable)+len(f.NoUsage)+len(f.NotCompacted) > 0
}

// tokenReportDoc is the whole report, the shape --json prints.
type tokenReportDoc struct {
	MaxUsage float64    `json:"max_usage"`
	Tokens   []tokenRow `json:"tokens"`
	Flags    tokenFlags `json:"flags"`
}

// tokenUsageJSON runs ccy's own usage reader in this process, so the report needs no `ccy` on the
// PATH of a non-interactive shell.
func (a *App) tokenUsageJSON(ctx context.Context) ([]byte, error) {
	var out, errOut bytes.Buffer
	front := ccylaunch.Front{
		Args: []string{"--token-usage", flagJSON}, Environ: os.Environ(), LookPath: exec.LookPath,
		Runner: a.Runner, Stdout: &out, Stderr: &errOut,
	}
	if code := front.Run(ctx); code != term.ExitOK {
		// Its own stderr is not repeated: the report prints names only, and what that stream
		// holds is not this code's to vouch for. `ccy --token-usage` says why.
		return nil, fmt.Errorf("the usage reader exited %d: run ccy --token-usage to see why", code)
	}

	return out.Bytes(), nil
}

// declaredTokens reads each session's tiers of permitted tokens; a host with no lists file declares
// none.
func (a *App) declaredTokens() (map[string][][]string, error) {
	regdir, err := registry.Dir(a.Getenv)
	if err != nil {
		return nil, err
	}

	data, err := rootfs.ReadFile(tokenfailover.ListsPath(regdir))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string][][]string{}, nil
	}

	if err != nil {
		return nil, err
	}

	return tokenfailover.Declared(data)
}

// uncompactedSessions reads the sessions the failover could not compact; a host the failover never
// ran on has none.
func (a *App) uncompactedSessions() ([]tokenfailover.UncompactedSession, error) {
	regdir, err := registry.Dir(a.Getenv)
	if err != nil {
		return nil, err
	}

	return tokenfailover.Uncompacted(regdir)
}

// notCompacted is the recorded sessions that are still true: the session is running and is on the
// token the record names. A record of a session that is gone or moved on is the failover's to clear.
func notCompacted(rows []tableRow, recorded []tokenfailover.UncompactedSession) []string {
	out := []string{}

	for _, u := range recorded {
		if !slices.ContainsFunc(rows, func(r tableRow) bool { return r.Name == u.Session && r.Token == u.Token }) {
			continue
		}

		out = append(out, fmt.Sprintf("%s on %s since %s (%s)", u.Session, u.Token,
			time.Unix(u.Since, 0).UTC().Format(time.RFC3339), u.Reason))
	}

	return out
}

// buildTokenReport joins the usage with the sessions on each token, the declarations and the
// sessions the failover could not compact.
func buildTokenReport(doc usageDoc, rows []tableRow, declared map[string][][]string, uncompacted []tokenfailover.UncompactedSession) tokenReportDoc {
	// Every list starts empty, not nil: a script testing a list's length must not meet null.
	rep := tokenReportDoc{MaxUsage: tokenfailover.DefaultMaxUsage, Tokens: []tokenRow{}, Flags: tokenFlags{
		Above: []string{}, NotPermitted: []string{}, LaterReset: []string{}, Unreadable: []string{}, NoUsage: []string{},
		NotCompacted: notCompacted(rows, uncompacted),
	}}

	switch {
	case doc.Error != nil:
		rep.Flags.Unreadable = append(rep.Flags.Unreadable, "the usage reader reported an error")
	case len(doc.Tokens) == 0:
		rep.Flags.Unreadable = append(rep.Flags.Unreadable, "the usage lists no token")
	}

	rep.Tokens = tokenRows(doc, rows)

	for _, row := range rep.Tokens {
		rep.flagToken(row, declared)
	}

	known := map[string]bool{}
	for _, row := range rep.Tokens {
		known[row.Name] = true
	}

	for _, r := range rows {
		if r.Token != "" && r.Token != noToken && !known[r.Token] {
			rep.Flags.NoUsage = append(rep.Flags.NoUsage, fmt.Sprintf("%s on %s", r.Name, r.Token))
		}
	}

	rep.Flags.LaterReset = laterReset(rep, declared)

	return rep
}

// tokenRows is a row per token of the usage, with the sessions that run on it.
func tokenRows(doc usageDoc, rows []tableRow) []tokenRow {
	out := make([]tokenRow, 0, len(doc.Tokens))

	for _, t := range doc.Tokens {
		row := tokenRow{
			Name: t.Name, Status: t.Status, FiveHourPct: t.FiveHourPct, SevenDayPct: t.SevenDayPct,
			SevenReset: t.Resets.SevenDay, Sessions: []string{},
		}

		for _, r := range rows {
			if r.Token == t.Name {
				row.Sessions = append(row.Sessions, r.Name)
			}
		}

		out = append(out, row)
	}

	return out
}

// flagToken adds what is wrong with one token: it could not be read, it is above the limit, or a
// session on it is not permitted to be.
func (r *tokenReportDoc) flagToken(row tokenRow, declared map[string][][]string) {
	switch {
	case !row.readable():
		r.Flags.Unreadable = append(r.Flags.Unreadable, fmt.Sprintf("%s (%s)", row.Name, row.unreadableWhy()))
	case row.SevenReset != nil && !validInstant(*row.SevenReset):
		r.Flags.Unreadable = append(r.Flags.Unreadable, row.Name+" (reset time not readable)")
	}

	if over(row.FiveHourPct, r.MaxUsage) || over(row.SevenDayPct, r.MaxUsage) {
		r.Flags.Above = append(r.Flags.Above, row.Name)
	}

	for _, s := range row.Sessions {
		if tiers, has := declared[s]; has && !slices.Contains(tokenfailover.Tokens(tiers), row.Name) {
			r.Flags.NotPermitted = append(r.Flags.NotPermitted,
				fmt.Sprintf("%s on %s (declared: %s)", s, row.Name, tiersText(tiers)))
		}
	}
}

// noToken is what the session list shows for a session with no ccy token (a cc session).
const noToken = "-"

// readable is whether the usage reader gave a usable figure for the token, as the failover's own
// reader judges it: status ok and at least one window known.
func (t tokenRow) readable() bool {
	return t.Status == "ok" && (t.FiveHourPct != nil || t.SevenDayPct != nil)
}

func (t tokenRow) unreadableWhy() string {
	if t.Status != "ok" {
		if t.Status == "" {
			return "no status"
		}

		return t.Status
	}

	return "no usage figure"
}

func validInstant(s string) bool {
	_, err := time.Parse(time.RFC3339, s)

	return err == nil
}

// resetInstant is a token's weekly reset as an instant: times are compared as instants, never as
// text, because the usage reader's offsets and fractions are not all one format.
func resetInstant(s *string) (time.Time, bool) {
	if s == nil {
		return time.Time{}, false
	}

	at, err := time.Parse(time.RFC3339, *s)

	return at, err == nil
}

func over(pct *float64, limit float64) bool { return pct != nil && *pct > limit }

// tiersText is the tiers as the lists file writes them: a comma joins the tokens of a tier and a
// space ends it.
func tiersText(tiers [][]string) string {
	words := make([]string, 0, len(tiers))
	for _, tier := range tiers {
		words = append(words, strings.Join(tier, ","))
	}

	return strings.Join(words, " ")
}

// tierOf is the tier of a session's list that holds the token, nil when the session has no list or
// its list does not hold the token.
func tierOf(tiers [][]string, token string) []string {
	for _, tier := range tiers {
		if slices.Contains(tier, token) {
			return tier
		}
	}

	return nil
}

// soonestInTier is the token of tier, other than row's, that resets before row's weekly window,
// soonest of them, and is readable and under the limit: the token the failover would prefer within
// the tier. The first listed in the usage wins a tie.
func soonestInTier(rep tokenReportDoc, row tokenRow, at time.Time, tier []string) (tokenRow, bool) {
	var (
		best   tokenRow
		bestAt = at
		found  bool
	)

	for _, other := range rep.Tokens {
		otherAt, otherOK := resetInstant(other.SevenReset)
		if !slices.Contains(tier, other.Name) || other.Name == row.Name || !otherOK || !other.readable() || !otherAt.Before(bestAt) ||
			over(other.FiveHourPct, rep.MaxUsage) || over(other.SevenDayPct, rep.MaxUsage) {
			continue
		}

		best, bestAt, found = other, otherAt, true
	}

	return best, found
}

// laterReset flags a session on a token whose weekly window resets after another token's of the
// same tier that is under the limit: within a tier the allowance that resets soonest is spent first.
// A token of another tier is no comparison, because the failover moves a session by tier and never
// off its own tier's token for a later tier's, and a session with no list, or on a token its list
// does not hold (not permitted, flagged elsewhere), has no tier to judge.
func laterReset(rep tokenReportDoc, declared map[string][][]string) []string {
	out := []string{}

	for _, row := range rep.Tokens {
		at, ok := resetInstant(row.SevenReset)
		if !ok || !row.readable() {
			continue
		}

		for _, s := range row.Sessions {
			tier := tierOf(declared[s], row.Name)
			if tier == nil {
				continue
			}

			if other, found := soonestInTier(rep, row, at, tier); found {
				out = append(out, fmt.Sprintf("%s on %s (resets %s) while %s resets sooner (%s) with headroom",
					s, row.Name, *row.SevenReset, other.Name, *other.SevenReset))
			}
		}
	}

	return out
}

func pctText(p *float64) string {
	if p == nil {
		return notReported
	}

	return fmt.Sprintf("%.0f%%", *p)
}

// text is the report for a person: a line per token, then each flagged list.
func (r tokenReportDoc) text() string {
	var b strings.Builder

	for _, t := range r.Tokens {
		reset := notReported
		if t.SevenReset != nil {
			reset = *t.SevenReset
		}

		fmt.Fprintf(&b, "%-16s %-11s 5h %-12s 7d %-12s 7d resets %-22s sessions: %s\n",
			t.Name, t.Status, pctText(t.FiveHourPct), pctText(t.SevenDayPct), reset, strings.Join(t.Sessions, " "))
	}

	for _, s := range r.Flags.Unreadable {
		fmt.Fprintf(&b, "UNREADABLE: %s\n", s)
	}

	for _, s := range r.Flags.NoUsage {
		fmt.Fprintf(&b, "NO USAGE LINE: %s\n", s)
	}

	if len(r.Flags.Above) > 0 {
		fmt.Fprintf(&b, "ABOVE %.0f%%: %s\n", r.MaxUsage, strings.Join(r.Flags.Above, " "))
	}

	for _, s := range r.Flags.NotPermitted {
		fmt.Fprintf(&b, "NOT PERMITTED: %s\n", s)
	}

	for _, s := range r.Flags.LaterReset {
		fmt.Fprintf(&b, "LATER RESET: %s\n", s)
	}

	for _, s := range r.Flags.NotCompacted {
		fmt.Fprintf(&b, "NOT COMPACTED: %s\n", s)
	}

	return b.String()
}

// tokenReport is the read-only daily check (ccy#195): exit 0 when nothing is flagged, 1 when
// something is, and 1 with the reason when the usage cannot be read.
func (a *App) tokenReport(ctx context.Context, args []string) term.ExitCode {
	asJSON := len(args) == 1 && args[0] == flagJSON
	if len(args) > 1 || (len(args) == 1 && !asJSON) {
		return a.usageError("token-report takes only --json.")
	}

	raw, err := a.TokenUsage(ctx)
	if err != nil {
		a.fail("token usage cannot be read: " + err.Error())

		return term.ExitFailure
	}

	var doc usageDoc
	if err = json.Unmarshal(raw, &doc); err != nil {
		a.fail("token usage is not the JSON document ccy --token-usage prints: " + err.Error())

		return term.ExitFailure
	}

	declared, err := a.declaredTokens()
	if err != nil {
		a.fail("the token lists cannot be read: " + err.Error())

		return term.ExitFailure
	}

	uncompacted, err := a.uncompactedSessions()
	if err != nil {
		a.fail("the failover's uncompacted sessions cannot be read: " + err.Error())

		return term.ExitFailure
	}

	rows, err := a.rows(ctx)
	if err != nil {
		return term.ExitFailure
	}

	rep := buildTokenReport(doc, rows, declared, uncompacted)
	if asJSON {
		out, mErr := json.MarshalIndent(rep, "", "  ")
		if mErr != nil {
			a.fail(mErr.Error())

			return term.ExitFailure
		}

		a.out(string(out) + "\n")
	} else {
		a.out(rep.text())
	}

	if rep.Flags.any() {
		return term.ExitFailure
	}

	return term.ExitOK
}
