package restartvm

import (
	"context"
	"errors"
	"fmt"
)

var (
	// ErrBlocked is a plan with blockers: nothing was touched.
	ErrBlocked = errors.New("the plan has blockers, so nothing was changed")
	// ErrNothingToRestart is an empty inventory: nothing was touched.
	ErrNothingToRestart = errors.New("no session to restart")
	// ErrNotCompacted is the barrier: at least one session did not compact, so the reboot was not
	// reached and every session is left running.
	ErrNotCompacted = errors.New("a session did not compact, so the reboot was not started")
)

// Result is one session's wind-down outcome.
type Result struct {
	Session   string
	Compacted bool
	Reason    string
}

// Winder compacts every named session together and answers each. A session it gives no answer
// for did not compact.
type Winder interface {
	CompactAll(ctx context.Context, sessions []string) []Result
}

// Rebooter starts the machine's reboot.
type Rebooter interface {
	Reboot(ctx context.Context) error
}

// RunToReboot is the run up to the reboot: the wind-down of every session, the barrier, and the
// reboot only when every session compacted. The rows are returned whatever the outcome, in the
// plan's session order, so the table can name each failure. A blocked or empty plan touches
// nothing. On a failed barrier every session is left running.
func RunToReboot(ctx context.Context, p Planned, w Winder, r Rebooter) ([]Result, error) {
	if len(p.Sessions) == 0 {
		return nil, ErrNothingToRestart
	}
	if len(p.Blockers) > 0 {
		return nil, ErrBlocked
	}
	ids := make([]string, len(p.Sessions))
	for i, s := range p.Sessions {
		ids[i] = s.ID
	}
	rows := barrierRows(ids, w.CompactAll(ctx, ids))
	for _, row := range rows {
		if !row.Compacted {
			return rows, ErrNotCompacted
		}
	}
	if err := r.Reboot(ctx); err != nil {
		return rows, fmt.Errorf("reboot: %w", err)
	}
	return rows, nil
}

// barrierRows is one row per planned session, in the plan's order: the winder's answer, or, for a
// session it gave none for, a row saying so.
func barrierRows(ids []string, answers []Result) []Result {
	byID := make(map[string]Result, len(answers))
	for _, a := range answers {
		byID[a.Session] = a
	}
	rows := make([]Result, len(ids))
	for i, id := range ids {
		if a, ok := byID[id]; ok {
			rows[i] = a
			continue
		}
		rows[i] = Result{Session: id, Reason: "the wind-down gave no answer for it"}
	}
	return rows
}
