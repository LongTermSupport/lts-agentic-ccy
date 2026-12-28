package sessions

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/restartvm"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// cmdRestartVM names the subcommand that plans the one unattended restart of this machine's
// sessions (Plan 00016, issue 206).
const cmdRestartVM = "restart-vm"

// flagNoReboot makes restart-vm stop at the barrier: the wind-down runs, the reboot does not.
// flagPostBoot runs the half after the reboot from the state the first half kept.
const (
	flagNoReboot = "--no-reboot"
	flagPostBoot = "--post-boot"
)

// restartStateFile is the state the first half keeps for the second, beside the session registry
// directory (the registry reads every file in its own directory as a record).
const restartStateFile = "restart-vm-state.json"

// RestartStages is the restore, the set-going and the verify of the post-boot half. The live ones
// run the verbs of this command; a test gives fakes.
type RestartStages interface {
	restartvm.Restorer
	restartvm.GoingSetter
	restartvm.Verifier
}

// countTrue is how many of the flags are set.
func countTrue(flags ...bool) int {
	n := 0
	for _, f := range flags {
		if f {
			n++
		}
	}
	return n
}

// restartVM judges every live session. With --dry-run it prints the plan, or each blocker, and
// changes nothing. With --no-reboot it winds every session down, applies the barrier and prints
// one line each, leaving the sessions running. With neither it is the full run: the same judgment
// and the machine's own answer about rebooting now (timer windows, signals that hold it off), then
// the wind-down, the barrier, the state kept and the reboot by the declared route. Exit 0 for a
// plan, a finished wind-down, a reboot requested or nothing to restart, 1 for any blocker, any
// reason a reboot must wait, or any session not compacted.
func (a *App) restartVM(ctx context.Context, args []string) term.ExitCode {
	var dry, noReboot, postBoot bool
	for _, arg := range args {
		switch arg {
		case flagDryRun:
			dry = true
		case flagNoReboot:
			noReboot = true
		case flagPostBoot:
			postBoot = true
		default:
			return a.usageError(fmt.Sprintf("unknown restart-vm option '%s'.", arg))
		}
	}
	if countTrue(dry, noReboot, postBoot) > 1 {
		return a.usageError("restart-vm takes at most one of --dry-run, --no-reboot or --post-boot; with none it is the full run, which reboots.")
	}
	if postBoot {
		return a.restartPostBoot(ctx)
	}
	contract, err := a.guestContract()
	if err != nil {
		return a.failed(err)
	}
	var reboot restartvm.RebootConfig
	if !noReboot {
		if reboot, err = a.rebootConfig(); err != nil {
			return a.failed(err)
		}
	}
	inventory, err := a.restartInventory(ctx, contract)
	if err != nil {
		return a.failed(err)
	}
	plan := restartvm.Plan(inventory)
	if len(plan.Blockers) > 0 || len(plan.Sessions) == 0 {
		a.out(plan.Render())
		if len(plan.Blockers) > 0 {
			return term.ExitFailure
		}
		return term.ExitOK
	}
	if noReboot {
		return a.restartToBarrier(ctx, plan, contract)
	}
	decision, err := a.decideReboot(ctx, reboot)
	if err != nil {
		return a.failed(err)
	}
	if dry {
		a.out(plan.Render())
		return exitFor(a.restartDecided(decision))
	}
	if !a.restartDecided(decision) {
		return term.ExitFailure
	}
	return a.restartFull(ctx, plan, contract, reboot)
}

// exitFor is 0 for a run that may go on and 1 for one that may not.
func exitFor(ok bool) term.ExitCode {
	if ok {
		return term.ExitOK
	}
	return term.ExitFailure
}

// restartToBarrier winds every session of the plan down together, each by its kind's own winder,
// and reports one line each. The reboot is never requested here: the rebooter it is given does
// nothing.
func (a *App) restartToBarrier(ctx context.Context, plan restartvm.Planned, guests restartvm.Contract) term.ExitCode {
	kinds := make(map[string]restartvm.Kind, len(plan.Sessions))
	for _, s := range plan.Sessions {
		kinds[s.ID] = s.Kind
	}
	winder := restartvm.ByKind{Kinds: kinds, Container: restartWinder{app: a}, LXC: guests}
	rows, err := restartvm.RunToReboot(ctx, plan, winder, noReboot{})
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
	if err := a.keepRestartState(plan, rows); err != nil {
		return a.failed(err)
	}
	a.sayf("Every session compacted; the reboot was not requested (--no-reboot).\n")
	return term.ExitOK
}

// restartStatePath is where the restart's state is kept: beside the session registry directory.
func (a *App) restartStatePath() (string, error) {
	dir, err := registry.Dir(a.Getenv)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(dir), restartStateFile), nil
}

// keepRestartState writes the rows the wind-down left, as the post-boot half's input, owner-only.
// The plan gives each session its kind: the wind-down's results do not carry it.
func (a *App) keepRestartState(plan restartvm.Planned, results []restartvm.Result) error {
	kinds := make(map[string]restartvm.Kind, len(plan.Sessions))
	for _, s := range plan.Sessions {
		kinds[s.ID] = s.Kind
	}
	rows := make([]restartvm.Row, len(results))
	for i, r := range results {
		rows[i] = restartvm.Row{Session: r.Session, Kind: kinds[r.Session], Compacted: r.Compacted, Reason: r.Reason}
	}
	data, err := restartvm.EncodeState(rows)
	if err != nil {
		return err
	}
	path, err := a.restartStatePath()
	if err != nil {
		return err
	}
	if err := rootfs.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("the restart's state could not be kept: %w", err)
	}
	return nil
}

// restartPostBoot is the half after the reboot: it reads the state the first half kept, restores,
// sets going and verifies each session that compacted, and prints the table of the whole run.
// Exit 1 when any session did not get all the way. With no state there is no restart in progress.
func (a *App) restartPostBoot(ctx context.Context) term.ExitCode {
	path, err := a.restartStatePath()
	if err != nil {
		return a.failed(err)
	}
	data, err := rootfs.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		a.sayf("No restart is in progress: there is no state file at %s.\n", path)
		return term.ExitOK
	}
	if err != nil {
		return a.failed(fmt.Errorf("the restart's state could not be read: %w", err))
	}
	before, err := restartvm.DecodeState(data)
	if err != nil {
		return a.failed(err)
	}
	rows := restartvm.Resume(ctx, before, a.Stages, a.Stages, a.Stages)
	a.out(restartvm.Table(rows))
	if restartvm.Failed(rows) {
		a.fail("a session did not get all the way through restore, set-going and verify; the reasons are in the table.")
		return term.ExitFailure
	}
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

// restartInventory reads, without changing anything, what the plan judges of each session: the
// host's live container sessions (its screen, its record, and whether the restore would bring it
// back), then each declared LXC guest as one session its own dry-run wind-down judges.
func (a *App) restartInventory(ctx context.Context, guests restartvm.Contract) ([]restartvm.Session, error) {
	inventory, err := a.containerInventory(ctx)
	if err != nil {
		return nil, err
	}
	for _, g := range guests.Guests {
		inventory = append(inventory, guests.Probe(ctx, g))
	}
	return inventory, nil
}

// containerInventory is the part of the inventory the host's own tmux and registry answer.
func (a *App) containerInventory(ctx context.Context) ([]restartvm.Session, error) {
	// A session holding only a failed start runs no agent: nothing to wind down or bring back.
	live, err := a.Tmux.Running(ctx)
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
