package restartvm

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ErrNoRebootGap is a horizon with no moment to reboot in that keeps clear of every declared window.
var ErrNoRebootGap = errors.New("no moment within the horizon keeps clear of the declared windows")

// maxElapses is how many starts of one window are asked for. A window that starts more often than
// this covers the horizon is one the planner cannot judge, and it refuses rather than guess.
const maxElapses = 300

// Calendar expands a systemd calendar expression: the n starts at or after base, in order.
type Calendar interface {
	Elapses(ctx context.Context, calendar string, base time.Time, n int) ([]time.Time, error)
}

// RebootTiming is what the choice of a reboot time is made from. Candidate times are Step apart,
// the first being Now itself, because the wind-down that precedes a reboot begins at once; a
// reboot occupies Budget from its start, the time its wind-down, the shutdown and the sessions
// coming back take; no candidate past Now plus Horizon is considered.
type RebootTiming struct {
	Now     time.Time
	Step    time.Duration
	Horizon time.Duration
	Budget  time.Duration
}

// occurrence is one run of a window, widened by its margin on both sides.
type occurrence struct {
	window     string
	from, till time.Time
}

// ChooseRebootTime is the first candidate time whose reboot, from its start for the budget, overlaps
// no window's run widened by its margin. A window that cannot be read, or whose starts run out
// before the horizon does, refuses the choice: a gap is never assumed. When every candidate is
// blocked the error is ErrNoRebootGap naming the windows that were in the way.
func ChooseRebootTime(ctx context.Context, windows []Window, calendar Calendar, timing RebootTiming) (time.Time, error) {
	if timing.Step <= 0 || timing.Horizon <= 0 || timing.Budget < 0 {
		return time.Time{}, fmt.Errorf("the reboot timing %+v cannot be searched", timing)
	}
	end := timing.Now.Add(timing.Horizon)
	var runs []occurrence
	for _, w := range windows {
		found, err := occurrencesOf(ctx, w, calendar, timing)
		if err != nil {
			return time.Time{}, err
		}
		runs = append(runs, found...)
	}
	inTheWay := map[string]bool{}
	for t := timing.Now; !t.After(end); t = t.Add(timing.Step) {
		blocked := false
		for _, r := range runs {
			if r.from.Before(t.Add(timing.Budget)) && r.till.After(t) {
				inTheWay[r.window] = true
				blocked = true
			}
		}
		if !blocked {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%w: in the way were %s", ErrNoRebootGap, strings.Join(sortedKeys(inTheWay), ", "))
}

func occurrencesOf(ctx context.Context, w Window, calendar Calendar, timing RebootTiming) ([]occurrence, error) {
	reach := w.Duration + w.Margin
	// A run that began before now may still be going, so the asking starts one run earlier.
	starts, err := calendar.Elapses(ctx, w.Calendar, timing.Now.Add(-reach), maxElapses)
	if err != nil {
		return nil, fmt.Errorf("window %s: its calendar could not be read: %w", w.Name, err)
	}
	horizon := timing.Now.Add(timing.Horizon + timing.Budget + reach)
	if len(starts) >= maxElapses && starts[len(starts)-1].Before(horizon) {
		return nil, fmt.Errorf("window %s starts too often to be judged over the horizon", w.Name)
	}
	runs := make([]occurrence, len(starts))
	for i, s := range starts {
		runs[i] = occurrence{window: w.Name, from: s.Add(-w.Margin), till: s.Add(w.Duration + w.Margin)}
	}
	return runs, nil
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
