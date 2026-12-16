package sessions

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/restartvm"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// cmdRestartVM names the subcommand that plans the one unattended restart of this machine's
// sessions (Plan 00016, issue 206).
const cmdRestartVM = "restart-vm"

// restartVM judges every live session and prints the plan, or each blocker. It changes nothing:
// the run path (wind-down, reboot, restore, verify) is not built yet, so a run without --dry-run
// is refused rather than half done. Exit 0 for a plan or nothing to restart, 1 for any blocker.
func (a *App) restartVM(ctx context.Context, args []string) term.ExitCode {
	for _, arg := range args {
		if arg != flagDryRun {
			return a.usageError(fmt.Sprintf("unknown restart-vm option '%s'.", arg))
		}
	}
	if len(args) == 0 {
		return a.usageError("restart-vm runs only with --dry-run until its run path lands (Plan 00016).")
	}
	inventory, err := a.restartInventory(ctx)
	if err != nil {
		return a.failed(err)
	}
	plan := restartvm.Plan(inventory)
	a.out(plan.Render())
	if len(plan.Blockers) > 0 {
		return term.ExitFailure
	}
	return term.ExitOK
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
