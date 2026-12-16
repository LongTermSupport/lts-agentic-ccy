// Package tokenfailover keeps every declared ccy session, and every session's restore record, on
// a token its declaration permits that has usage left. It never reads a token's value.
package tokenfailover

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The verdicts of a token against the ceiling.
const (
	VerdictOK     = "ok"
	VerdictOver   = "over"
	VerdictUnread = "unread"
	// VerdictRejected is a token the provider refused outright (HTTP 401): waiting never fixes it,
	// so a session on it is moved and it is never chosen to move another onto.
	VerdictRejected = "rejected"
)

// Stuck is whether a session on the token cannot go on: its window is used up, or the provider
// rejects it. Both are hard, and only another token (or a replaced one) fixes them.
func (v TokenVerdict) Stuck() bool { return v.UsedUp || v.Verdict == VerdictRejected }

// httpUnauthorized is the status of a token the provider rejects.
const httpUnauthorized = 401

// rejectedByProvider is whether the report read this token's usage and was answered 401.
func rejectedByProvider(entry map[string]any) bool {
	n, ok := entry["http_status"].(json.Number)
	if !ok {
		return false
	}

	code, err := n.Int64()

	return err == nil && code == httpUnauthorized
}

var tokenName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.]*$`)

// TokenVerdict is one token as the usage report judges it (E8, E9).
type TokenVerdict struct {
	Name    string
	Verdict string
	// UsedUp is a window at 100% or more whose reset has not passed; Reset is the latest such reset.
	UsedUp bool
	Reset  int64
	// Highest is the highest figure among windows whose reset has not passed; HasHighest is false
	// when none counts.
	Highest    float64
	HasHighest bool
	// WeeklyReset is when the seven-day window next resets, 0 when the report gives none or gives a
	// time already past: within a tier a move prefers the token whose allowance resets soonest.
	WeeklyReset int64
	Detail      string
	row         string
}

// Report is `ccy --token-usage --json` judged against a ceiling.
type Report struct {
	why      string
	table    string
	order    []string
	verdicts map[string]TokenVerdict
}

// Usable is whether the report can be judged against (E7).
func (r Report) Usable() bool { return r.why == "" }

// Why is why the report is unusable, empty when it is usable.
func (r Report) Why() string { return r.why }

// Names are the report's tokens, in its order.
func (r Report) Names() []string { return r.order }

// Table is the human table line without its "table " prefix, as `token-usage READ ...` shows it.
func (r Report) Table() string { return r.table }

// Token is the verdict of one token.
func (r Report) Token(name string) (TokenVerdict, bool) {
	v, ok := r.verdicts[name]

	return v, ok
}

// Lines is the --usage-verdicts output (C3): `table <line>` then `token <name> <verdict> <used up
// 0|1> <reset epoch|-> <highest %|-> <detail>` per token, or the one `unusable <why>` line. The
// verdict is ok, over, unread or rejected (the provider answered 401, issue 164); a reader that
// switches on the verdict handles all four.
func (r Report) Lines() []string {
	if !r.Usable() {
		return []string{"unusable " + r.why}
	}

	lines := []string{"table " + r.table}

	for _, name := range r.order {
		v := r.verdicts[name]
		used, reset, highest := "0", "-", "-"

		if v.UsedUp {
			used = "1"
		}

		if v.Reset != 0 {
			reset = strconv.FormatInt(v.Reset, 10)
		}

		if v.HasHighest {
			highest = number(v.Highest)
		}

		lines = append(lines, fmt.Sprintf("token %s %s %s %s %s %s", v.Name, v.Verdict, used, reset, highest, v.Detail))
	}

	return lines
}

func unusable(why string) Report { return Report{why: why} }

func number(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// window is one usage window of a token.
type window struct {
	label string
	state int
	pct   float64
	reset int64
}

const (
	figureNull = iota
	figureKnown
	figureBad
)

func (w window) text() string {
	switch w.state {
	case figureKnown:
		return number(w.pct) + "%"
	case figureBad:
		return "?"
	default:
		return "-"
	}
}

func readFigure(raw any) (int, float64) {
	if raw == nil {
		return figureNull, 0
	}

	n, ok := raw.(json.Number)
	if !ok {
		return figureBad, 0
	}

	f, err := n.Float64()
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		return figureBad, 0
	}

	return figureKnown, f
}

func resetOf(entry map[string]any, key string) int64 {
	resets, ok := entry["resets"].(map[string]any)
	if !ok {
		return 0
	}

	text, ok := resets[key].(string)
	if !ok {
		return 0
	}

	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return 0
	}

	return at.Unix()
}

func stringsOf(raw any) []string {
	var out []string

	for _, item := range asList(raw) {
		if text, ok := item.(string); ok {
			out = append(out, text)
		}
	}

	return out
}

// ParseReport judges the report document against the ceiling (a percentage) at now (epoch
// seconds). A report that cannot be trusted as a whole is unusable, naming why (E7).
func ParseReport(doc []byte, ceiling float64, now int64) Report {
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()

	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		return unusable("its output is not JSON")
	}

	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return unusable("its output is not JSON")
	}

	obj, ok := parsed.(map[string]any)
	if !ok {
		return unusable("its output is not a JSON object")
	}

	if schema, isNumber := obj["schema"].(json.Number); !isNumber || schema.String() != "1" {
		return unusable(fmt.Sprintf("its report is schema %v, and this tool reads schema 1", obj["schema"]))
	}

	if e, has := obj["error"]; has && e != nil {
		return unusable(fmt.Sprintf("its report carries an error (%v)", e))
	}

	list, ok := obj["tokens"].([]any)
	if !ok {
		return unusable("its report has no tokens list")
	}

	if len(list) == 0 {
		return unusable("its report lists no tokens")
	}

	report := Report{verdicts: map[string]TokenVerdict{}}

	var rows []string

	for _, item := range list {
		entry := asObject(item)
		name := asString(entry["name"])

		if !tokenName.MatchString(name) {
			return unusable("a token entry in its report has no usable name")
		}

		if _, twice := report.verdicts[name]; twice {
			return unusable("its report lists " + name + " twice")
		}

		verdict := judge(name, entry, ceiling, now)
		report.verdicts[name] = verdict
		report.order = append(report.order, name)
		rows = append(rows, verdict.row)
	}

	generated := "at an unstated time"
	if text, isText := obj["generated_at"].(string); isText && text != "" {
		generated = text
	}

	report.table = fmt.Sprintf("READ %s, ceiling %s%%: %s", generated, number(ceiling), strings.Join(rows, "; "))

	return report
}

// unavailableVerdict is the verdict and detail of a token whose usage the report could not read:
// rejected when the provider answered 401, which no waiting fixes, unread for any other reason.
func unavailableVerdict(entry map[string]any, now int64) (string, string) {
	if rejectedByProvider(entry) {
		return VerdictRejected, "the provider rejected this token (HTTP 401): it is expired, revoked or was never valid, replace it"
	}

	if detail := refusedDetail(entry, now); detail != "" {
		return VerdictUnread, detail
	}

	return VerdictUnread, "usage unavailable, " + asString(entry["reason"])
}

// refusedDetail is what to say of a token the provider refused for now and said when it may be
// tried again, "" when it said none or that time has passed: until then it is not one to move a
// session onto, whatever figures the refusal carried.
func refusedDetail(entry map[string]any, now int64) string {
	until, ok := entry["retry_at"].(string)
	if !ok {
		return ""
	}

	at, err := time.Parse(time.RFC3339, until)
	if err != nil || at.Unix() <= now {
		return ""
	}

	return "REFUSED: at its limit, retry after " + until
}

// upcoming is a reset that has not passed; a reset at or before now is a window that has rolled over
// since the figure was read, so it says nothing about when the allowance resets next: 0, not reported.
func upcoming(reset, now int64) int64 {
	if reset <= now {
		return 0
	}

	return reset
}

// judge is one token's verdict (E8) and its used-up and highest-live marks (E9). A token the
// figures read as ok that the provider refused for now is unread until the time it gave, whatever
// figures the refusal carried.
func judge(name string, entry map[string]any, ceiling float64, now int64) TokenVerdict {
	verdict := judgeFigures(name, entry, ceiling, now)

	if detail := refusedDetail(entry, now); detail != "" && verdict.Verdict == VerdictOK {
		verdict.Verdict = VerdictUnread
		verdict.Detail = detail
		verdict.row += " (" + detail + ")"
	}

	return verdict
}

// judgeFigures is the verdict the figures alone give.
func judgeFigures(name string, entry map[string]any, ceiling float64, now int64) TokenVerdict {
	windows := []window{{label: "5h"}, {label: "7d"}}
	keys := [][2]string{{"five_hour_pct", "five_hour"}, {"seven_day_pct", "seven_day"}}

	var (
		verdict    = TokenVerdict{Name: name}
		over       bool
		maxAll     float64
		anyKnown   bool
		firstBad   string
		nulls      []int
		parenthesi string
	)

	for i := range windows {
		windows[i].state, windows[i].pct = readFigure(entry[keys[i][0]])
		windows[i].reset = resetOf(entry, keys[i][1])

		switch windows[i].state {
		case figureBad:
			if firstBad == "" {
				firstBad = windows[i].label
			}
		case figureNull:
			nulls = append(nulls, i)
		case figureKnown:
			anyKnown = true
			maxAll = max(maxAll, windows[i].pct)
			over = over || windows[i].pct > ceiling

			if windows[i].pct >= 100 && windows[i].reset > now {
				verdict.UsedUp = true
				verdict.Reset = max(verdict.Reset, windows[i].reset)
			}

			if windows[i].reset == 0 || windows[i].reset > now {
				verdict.Highest = max(verdict.Highest, windows[i].pct)
				verdict.HasHighest = true
			}
		}
	}

	verdict.WeeklyReset = upcoming(windows[1].reset, now)

	row := fmt.Sprintf("%s 5h %s 7d %s", name, windows[0].text(), windows[1].text())
	status := asString(entry["status"])
	omitted := len(nulls) == 1 && omissionExplained(entry, status, windows, nulls[0])

	switch {
	case over:
		verdict.Verdict = VerdictOver
		verdict.Detail = fmt.Sprintf("usage %s%% is above the %s%% ceiling", number(maxAll), number(ceiling))
		row += " over"

		if verdict.UsedUp {
			row += " used up"
		}
	case status == "unavailable":
		verdict.Verdict, verdict.Detail = unavailableVerdict(entry, now)
		parenthesi = verdict.Detail
	case status != "ok":
		verdict.Verdict = VerdictUnread
		verdict.Detail = fmt.Sprintf("usage unreadable, its status is '%s'", status)
		parenthesi = verdict.Detail
	case firstBad != "":
		verdict.Verdict = VerdictUnread
		verdict.Detail = fmt.Sprintf("usage unreadable, its %s figure is not a percentage", firstBad)
		parenthesi = verdict.Detail
	case !anyKnown:
		verdict.Verdict = VerdictUnread
		verdict.Detail = "usage unreadable, no window has a figure"
		parenthesi = verdict.Detail
	case omitted:
		verdict.Verdict = VerdictOK
		verdict.Detail = fmt.Sprintf("usage %s%%, the API reports no %s window", number(maxAll), windowName(nulls[0]))
	case len(nulls) > 0:
		verdict.Verdict = VerdictUnread
		verdict.Detail = "usage unreadable, one window has no figure"
		parenthesi = verdict.Detail
	default:
		verdict.Verdict = VerdictOK
		verdict.Detail = fmt.Sprintf("usage %s%%", number(maxAll))
	}

	if parenthesi != "" {
		row += " (" + parenthesi + ")"
	}

	verdict.row = row + notes(entry)

	return verdict
}

func windowName(index int) string {
	if index == 0 {
		return "5-hour"
	}

	return "7-day"
}

// omissionExplained is whether ccy says the API left the null window out (E8): status ok, the
// binding limit the other window, and the warning for the null one.
func omissionExplained(entry map[string]any, status string, windows []window, null int) bool {
	other := 1 - null
	bindingKeys := []string{"five_hour", "seven_day"}
	warning := windowName(null) + ": the API did not report it"

	if status != "ok" || windows[other].state != figureKnown {
		return false
	}

	// The operator declared this token has no 5-hour window, so its absence needs no warning and
	// no binding limit to be explained. Nothing declares a missing 7-day window.
	if null == 0 && declaredNoFiveHour(entry) {
		return true
	}

	if asString(entry["binding_limit"]) != bindingKeys[other] {
		return false
	}

	for _, w := range stringsOf(entry["warnings"]) {
		if w == warning {
			return true
		}
	}

	return false
}

// declaredNoFiveHour is whether ccy's report says the operator declared this token to have no
// 5-hour window, and says nothing else of that window: a 5-hour figure the API sent badly is
// reported as a warning, and a declaration does not explain it.
func declaredNoFiveHour(entry map[string]any) bool {
	declared, ok := entry["no_5h_window"].(bool)
	if !ok || !declared {
		return false
	}

	for _, w := range stringsOf(entry["warnings"]) {
		if strings.HasPrefix(w, windowName(0)+":") {
			return false
		}
	}

	return true
}

// notes are a token's warnings and shadowed files, bracketed on its table row.
func notes(entry map[string]any) string {
	items := stringsOf(entry["warnings"])
	if shadowed := stringsOf(entry["shadowed"]); len(shadowed) > 0 {
		items = append(items, "shadows "+strings.Join(shadowed, ", "))
	}

	if len(items) == 0 {
		return ""
	}

	return " [" + strings.Join(items, "; ") + "]"
}
