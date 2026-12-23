package restartvm

import (
	"context"
	"strings"
)

// Outcome is one session's result at one post-boot stage.
type Outcome struct {
	Session string
	OK      bool
	Reason  string
}

// Restorer brings every named session back. A session it gives no answer for was not restored.
type Restorer interface {
	RestoreAll(ctx context.Context, sessions []string) []Outcome
}

// GoingSetter sets every named restored session going.
type GoingSetter interface {
	SetGoing(ctx context.Context, sessions []string) []Outcome
}

// Verifier checks every named session after its restore.
type Verifier interface {
	Verify(ctx context.Context, sessions []string) []Outcome
}

// Row is one session's line of the final table. Reason is the first stage that failed for it, as
// "<stage>: <why>", or empty when every stage passed.
type Row struct {
	Session   string `json:"session"`
	Kind      Kind   `json:"kind"`
	Compacted bool   `json:"compacted"`
	Restored  bool   `json:"restored"`
	Verified  bool   `json:"verified"`
	Reason    string `json:"reason"`
}

// Resume runs the post-boot half over the rows the wind-down left: restore, then set-going, then
// verify, each only for the sessions that passed the stage before it. An LXC guest is only
// verified. A session that failed keeps
// its earlier successes and names the stage that failed it, so the table says where each one
// stopped. A session that did not compact is not touched: the run stopped at the barrier before
// the reboot, and its row keeps the wind-down's reason.
func Resume(ctx context.Context, before []Row, r Restorer, g GoingSetter, v Verifier) []Row {
	rows := make([]Row, len(before))
	copy(rows, before)
	clean := func(row Row) bool { return row.Compacted && row.Reason == "" }
	sessions := indexesWhere(rows, func(row Row) bool { return clean(row) && row.Kind != LXC })
	guests := indexesWhere(rows, func(row Row) bool { return clean(row) && row.Kind == LXC })

	sessions = stage(rows, sessions, "restore", func(ids []string) []Outcome { return r.RestoreAll(ctx, ids) },
		func(row *Row) { row.Restored = true })
	sessions = stage(rows, sessions, "set-going", func(ids []string) []Outcome { return g.SetGoing(ctx, ids) },
		func(*Row) {})
	// A guest comes back through its own boot unit, so only the verify applies to it.
	stage(rows, append(sessions, guests...), "verify", func(ids []string) []Outcome { return v.Verify(ctx, ids) },
		func(row *Row) { row.Verified = true })
	return rows
}

// stage asks one post-boot stage about the rows at pending, marks each that passed with mark, and
// names the stage on each that did not. It returns the rows that passed, for the next stage.
func stage(rows []Row, pending []int, name string, ask func([]string) []Outcome, mark func(*Row)) []int {
	if len(pending) == 0 {
		return nil
	}
	ids := make([]string, len(pending))
	for i, at := range pending {
		ids[i] = rows[at].Session
	}
	answers := make(map[string]Outcome, len(ids))
	for _, o := range ask(ids) {
		answers[o.Session] = o
	}
	var passed []int
	for _, at := range pending {
		o, answered := answers[rows[at].Session]
		switch {
		case !answered:
			rows[at].Reason = name + ": no answer was given for it"
		case !o.OK:
			rows[at].Reason = name + ": " + o.Reason
		default:
			mark(&rows[at])
			passed = append(passed, at)
		}
	}
	return passed
}

// indexesWhere is the positions of the rows keep says yes to.
func indexesWhere(rows []Row, keep func(Row) bool) []int {
	var at []int
	for i, row := range rows {
		if keep(row) {
			at = append(at, i)
		}
	}
	return at
}

// Failed is whether any row did not get all the way through: the run's exit is non-zero then.
func Failed(rows []Row) bool {
	for _, row := range rows {
		if !row.Verified {
			return true
		}
	}
	return false
}

// Table is the per-session table: a header and one row each, session ids only. No secret and no
// install name is ever a column.
func Table(rows []Row) string {
	cells := [][]string{{"SESSION", "KIND", "COMPACTED", "RESTORED", "VERIFIED", "REASON"}}
	for _, row := range rows {
		cells = append(cells, []string{
			row.Session, string(row.Kind), yesNo(row.Compacted), yesNo(row.Restored), yesNo(row.Verified), row.Reason,
		})
	}
	widths := make([]int, len(cells[0]))
	for _, line := range cells {
		for i, cell := range line {
			widths[i] = max(widths[i], len(cell))
		}
	}
	var b strings.Builder
	for _, line := range cells {
		for i, cell := range line {
			b.WriteString(cell)
			if i < len(line)-1 {
				b.WriteString(strings.Repeat(" ", widths[i]-len(cell)+2))
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

// yesNo is a table cell for a stage's result.
func yesNo(ok bool) string {
	if ok {
		return "yes"
	}
	return "no"
}
