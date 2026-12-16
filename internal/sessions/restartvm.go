package sessions

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/restartvm"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// cmdRestartVM names the subcommand that plans the one unattended restart of this machine's
// sessions (Plan 00016, issue 206).
const cmdRestartVM = "restart-vm"

// flagNoReboot makes restart-vm stop at the barrier: the wind-down runs, the reboot does not.
const flagNoReboot = "--no-reboot"

// restartVM judges every live session. With --dry-run it prints the plan, or each blocker, and
// changes nothing. With --no-reboot it winds every session down, applies the barrier and prints
// one line each, leaving the sessions running. A full run, with the reboot, is refused until its
// route exists (Plan 00016 Tasks 3.1 and 4.2) rather than half done. Exit 0 for a plan, a
// finished wind-down or nothing to restart, 1 for any blocker or any session not compacted.
func (a *App) restartVM(ctx context.Context, args []string) term.ExitCode {
	var dry, noReboot bool
	for _, arg := range args {
		switch arg {
		case flagDryRun:
			dry = true
		case flagNoReboot:
			noReboot = true
		default:
			return a.usageError(fmt.Sprintf("unknown restart-vm option '%s'.", arg))
		}
	}
	switch {
	case dry && noReboot:
		return a.usageError("restart-vm takes --dry-run or --no-reboot, not both.")
	case !dry && !noReboot:
		return a.usageError("restart-vm runs only with --dry-run or --no-reboot until its reboot route lands (Plan 00016).")
	}
	inventory, err := a.restartInventory(ctx)
	if err != nil {
		return a.failed(err)
	}
	plan := restartvm.Plan(inventory)
	if dry || len(plan.Blockers) > 0 || len(plan.Sessions) == 0 {
		a.out(plan.Render())
		if len(plan.Blockers) > 0 {
			return term.ExitFailure
		}
		return term.ExitOK
	}
	return a.restartToBarrier(ctx, plan)
}

// restartToBarrier winds every session of the plan down together and reports one line each. The
// reboot is never requested here: the rebooter it is given does nothing.
func (a *App) restartToBarrier(ctx context.Context, plan restartvm.Planned) term.ExitCode {
	rows, err := restartvm.RunToReboot(ctx, plan, restartWinder{app: a}, noReboot{})
	for _, r := range rows {
		a.out(restartRow(r))
	}
	if errors.Is(err, restartvm.ErrNotCompacted) {
		a.fail("a session did not compact, so the run stops here; every session is left running.")
		return term.ExitFailure
	}
	if err != nil {
		return a.failed(err)
	}
	a.sayf("Every session compacted; the reboot was not requested (--no-reboot).\n")
	return term.ExitOK
}

// restartRow is one session's line: "<id> COMPACTED [note]" or "<id> NOT-COMPACTED <why>".
func restartRow(r restartvm.Result) string {
	word := "NOT-COMPACTED"
	if r.Compacted {
		word = "COMPACTED"
	}
	if r.Reason == "" {
		return r.Session + " " + word + "\n"
	}
	return r.Session + " " + word + " " + r.Reason + "\n"
}

// noReboot is the rebooter of a run that was told not to reboot.
type noReboot struct{}

func (noReboot) Reboot(context.Context) error { return nil }

// restartWinder is the wind-down's own compaction of every named session, within its default
// deadline, as the planner's winder: a session the wind-down skipped for having nothing since its
// last compaction is compacted already, and is counted as such, as wind-down's own exit counts it.
type restartWinder struct{ app *App }

func (w restartWinder) CompactAll(ctx context.Context, sessions []string) []restartvm.Result {
	by := w.app.Now().Add(defaultWindDownWait)
	results := w.app.WindDown.CompactAll(ctx, sessions, by)
	out := make([]restartvm.Result, len(results))
	for i, r := range results {
		out[i] = restartvm.Result{
			Session:   r.Name,
			Compacted: r.Outcome == sessclose.Compacted || r.Outcome == sessclose.Skipped,
			Reason:    r.Note,
		}
	}
	return out
}

// restartInventory reads, without changing anything, what the plan judges of each live session:
// its screen, its record, and whether the restore would bring it back. Every session here is a
// container session; LXC guests join the inventory with Task 4.1 of the plan.
func (a *App) restartInventory(ctx context.Context) ([]restartvm.Session, error) {
	live, err := a.Tmux.List(ctx)
	if err != nil {
		return nil, err
	}
	if len(live) == 0 {
		return nil, nil
	}
	regdir, err := registry.Dir(a.Getenv)
	if err != nil {
		return nil, err
	}
	reading, err := registry.New(regdir).ReadAll()
	if err != nil {
		return nil, err
	}
	names := make([]string, len(live))
	for i, s := range live {
		names[i] = s.Name
	}
	screens := map[string]screen.State{}
	screenErr := map[string]bool{}
	for _, g := range a.WindDown.Glance(ctx, names) {
		screens[g.Name] = g.State
		screenErr[g.Name] = g.Err != nil
	}
	inventory := make([]restartvm.Session, 0, len(live))
	for _, s := range live {
		item := restartvm.Session{ID: s.Name, Kind: restartvm.Container, Screen: restartScreen(screens[s.Name], screenErr[s.Name])}
		item.Record, item.RestoreRefusal = a.restartRecord(ctx, reading, s.Name)
		inventory = append(inventory, item)
	}
	return inventory, nil
}

// restartRecord is the state of name's record, and the restore's own refusal of it when it reads.
func (a *App) restartRecord(ctx context.Context, reading registry.Reading, name string) (restartvm.Record, string) {
	for i, rec := range reading.Records {
		if rec.Name != name {
			continue
		}
		plan := a.judgeRestore(ctx, rec, reading.Files[i])
		return restartvm.RecordOK, plan.sentence
	}
	for _, p := range reading.Problems {
		if strings.HasPrefix(filepath.Base(p.File), name) {
			return restartvm.RecordUnreadable, ""
		}
	}
	return restartvm.RecordMissing, ""
}

// restartScreen maps what a session's screen showed to the planner's states. A screen that could
// not be read is its own state: it is never taken for idle.
func restartScreen(state screen.State, unreadable bool) restartvm.Screen {
	if unreadable {
		return restartvm.ScreenUnreadable
	}
	switch state {
	case screen.Busy:
		return restartvm.ScreenBusy
	case screen.Typed:
		return restartvm.ScreenTyped
	case screen.NotDrawn:
		return restartvm.ScreenNotDrawn
	case screen.Ready:
	}
	return restartvm.ScreenReady
}
