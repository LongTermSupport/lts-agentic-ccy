package sessions

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/restartvm"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// restartRebootFile is where the operator declares what a reboot of this machine must keep out
// of and how it is made: timer windows, signals that hold it off, an outside hook. Nothing in it
// is hard-coded here: what holds a reboot off is the operator's to name.
const restartRebootFile = "restart-vm-reboot"

const (
	// rebootStep spaces the candidate reboot times, the first being now: a reboot is made at once
	// only when now is clear for the whole of the time it takes.
	rebootStep = 5 * time.Minute
	// rebootHorizon is how far ahead a clear time is looked for.
	rebootHorizon = 6 * time.Hour
	// rebootAfterWindDown is the time kept clear beyond the wind-down itself: the shutdown, the
	// boot and the restore, which a timer that fires on boot (Persistent=true) must not meet.
	rebootAfterWindDown = 15 * time.Minute
)

// Warning is the going-down warning to the projects of every live session, and its withdrawal.
type Warning interface {
	GoingDown(ctx context.Context, minutes int) error
	Cancelled(ctx context.Context) error
}

// liveWarning is the notify verb's own delivery: the signal kind that is true on this machine,
// through each project's own hooks daemon, which refuses loudly when one cannot be reached.
type liveWarning struct{ app *App }

func (l liveWarning) GoingDown(ctx context.Context, minutes int) error {
	kind, err := l.app.goingDownKind()
	if err != nil {
		return err
	}
	_, err = l.app.signalProjects(ctx, kind, minutes, false)
	return err
}

func (l liveWarning) Cancelled(ctx context.Context) error {
	_, err := l.app.signalProjects(ctx, kindCancelled, 0, false)
	return err
}

// noticeMinutes is what the warning says: the declared minutes, or the wind-down's own bound,
// since the machine is down no later than the wind-down and the reboot after it.
func noticeMinutes(cfg restartvm.RebootConfig) int {
	if cfg.NoticeMinutes > 0 {
		return cfg.NoticeMinutes
	}
	return int(defaultWindDownWait / time.Minute)
}

// rebootDecision is what the machine says about rebooting now.
type rebootDecision struct {
	cfg  restartvm.RebootConfig
	gate restartvm.Gate
	at   time.Time
	// refusal is each reason no reboot can be made, none when one can.
	refusal []string
	now     time.Time
}

// rebootConfig reads the operator's declaration of the reboot; a missing file declares nothing.
func (a *App) rebootConfig() (restartvm.RebootConfig, error) {
	path, text, err := a.readRestartDeclaration(restartRebootFile)
	if err != nil {
		return restartvm.RebootConfig{}, err
	}
	cfg, err := restartvm.ParseRebootConfig(text)
	if err != nil {
		return restartvm.RebootConfig{}, fmt.Errorf("the reboot declaration %s: %w", path, err)
	}
	return cfg, nil
}

// decideReboot asks the machine what holds a reboot off and when the next clear time is. It
// touches nothing. A refusal carries every reason, and a clear answer carries the time.
func (a *App) decideReboot(ctx context.Context, cfg restartvm.RebootConfig) (rebootDecision, error) {
	d := rebootDecision{cfg: cfg, now: a.Now()}
	gate, err := restartvm.CheckReboot(ctx, cfg, a.RebootHost)
	if err != nil {
		return rebootDecision{}, err
	}
	d.gate = gate
	d.refusal = append(d.refusal, gate.Busy...)
	timing := restartvm.RebootTiming{
		Now: d.now, Step: rebootStep, Horizon: rebootHorizon,
		Budget: defaultWindDownWait + rebootAfterWindDown,
	}
	at, err := restartvm.ChooseRebootTime(ctx, cfg.Windows, a.Calendar, timing)
	switch {
	case errors.Is(err, restartvm.ErrNoRebootGap):
		d.refusal = append(d.refusal, err.Error())
	case err != nil:
		return rebootDecision{}, err
	default:
		d.at = at
	}
	return d, nil
}

// immediate is whether the machine is clear now: the first candidate, now itself, was chosen, so
// the run may begin, and the reboot follows its wind-down.
func (d rebootDecision) immediate() bool {
	return len(d.refusal) == 0 && !d.at.After(d.now)
}

// lines is what the decision says, for the dry run and the full run: the route, the windows
// consulted, the wanted flags, then the reboot time or each reason there is none.
func (d rebootDecision) lines() []string {
	route := restartvm.RouteOf(d.cfg)
	out := []string{"Route: " + string(route)}
	if route == restartvm.RouteOutsideHook {
		out[0] += " (" + strings.Join(d.cfg.Hook, " ") + ")"
	} else {
		out[0] += " (systemctl reboot)"
	}
	for _, w := range d.cfg.Windows {
		out = append(out, fmt.Sprintf("Window %s: %s for %s, margin %s", w.Name, w.Calendar, w.Duration, w.Margin))
	}
	if d.cfg.NoNotice {
		out = append(out, "Notice: off")
	} else {
		out = append(out, fmt.Sprintf("Notice: going-down, %d minutes before the wind-down", noticeMinutes(d.cfg)))
	}
	out = append(out, d.gate.Wanted...)
	for _, why := range d.refusal {
		out = append(out, "BLOCKED reboot: "+why)
	}
	if len(d.refusal) == 0 {
		out = append(out, "Reboot at "+d.at.UTC().Format(time.RFC3339))
	}
	return out
}

// restartDecided prints the decision and reports whether the run may go on. A decision that is
// clear but not for now (the first candidate was in a window) names the earliest clear time and
// stops: the run is made again then, never left waiting in the middle of a window's run.
func (a *App) restartDecided(d rebootDecision) bool {
	for _, line := range d.lines() {
		a.out(line)
	}
	if len(d.refusal) > 0 {
		return false
	}
	if !d.immediate() {
		a.out("The earliest clear time is " + d.at.UTC().Format(time.RFC3339) + ", so nothing was touched; run it again then.")
		return false
	}
	return true
}

// recordedWinder keeps the answers of the wind-down, which are what the post-boot half's state is
// made from.
type recordedWinder struct {
	inner   restartvm.Winder
	results []restartvm.Result
}

func (r *recordedWinder) CompactAll(ctx context.Context, ids []string) []restartvm.Result {
	r.results = r.inner.CompactAll(ctx, ids)
	return r.results
}

// stateThenReboot keeps the state the post-boot half reads and only then reboots: a reboot with
// nowhere to keep it would leave sessions nobody can bring back.
type stateThenReboot struct {
	app    *App
	plan   restartvm.Planned
	cfg    restartvm.RebootConfig
	winder *recordedWinder
	inner  restartvm.Rebooter
}

// Reboot asks the machine again whether a reboot must wait, because the wind-down took minutes in
// which another tool may have scheduled a shutdown or taken a lock, then keeps the state, then
// reboots. The sessions are left compacted and running when it must wait.
func (s stateThenReboot) Reboot(ctx context.Context) error {
	gate, err := restartvm.CheckReboot(ctx, s.cfg, s.app.RebootHost)
	if err != nil {
		return err
	}
	if len(gate.Busy) > 0 {
		return fmt.Errorf("the reboot was not requested, the sessions are left running: %s", strings.Join(gate.Busy, "; "))
	}
	if err := s.app.keepRestartState(s.plan, s.winder.results); err != nil {
		return err
	}
	return s.inner.Reboot(ctx)
}

// restartFull warns every project, then winds every session down, applies the barrier, keeps
// the state and reboots by the declared route. It is only reached with every blocker answered and
// a clear time for now. A warning that cannot be made stops the run before anything is wound
// down; a run that fails after it withdraws it, so no agent waits for a reboot that is not coming.
func (a *App) restartFull(ctx context.Context, plan restartvm.Planned, guests restartvm.Contract, cfg restartvm.RebootConfig) term.ExitCode {
	if cfg.NoNotice {
		return a.restartRun(ctx, plan, guests, cfg)
	}
	if err := a.Warning.GoingDown(ctx, noticeMinutes(cfg)); err != nil {
		a.fail(fmt.Sprintf("the going-down warning failed, so nothing was wound down and nothing was rebooted: %v", err))
		a.withdrawWarning(ctx)
		return term.ExitFailure
	}
	code := a.restartRun(ctx, plan, guests, cfg)
	if code != term.ExitOK {
		a.withdrawWarning(ctx)
	}
	return code
}

// withdrawWarning tells every project the reboot is not coming. A warning is delivered project by
// project, so even one that failed may have reached some; one that reached nobody is withdrawn
// harmlessly. A withdrawal that fails is said, since those agents still expect the reboot.
//
// It runs on a context that outlives the run's: a run stopped by a signal is the one most in need
// of withdrawing, and a cancelled context would stop the withdrawal's own commands from starting.
func (a *App) withdrawWarning(ctx context.Context) {
	if err := a.Warning.Cancelled(context.WithoutCancel(ctx)); err != nil {
		a.fail(fmt.Sprintf("the going-down warning could not be withdrawn, so some agents still expect a reboot that did not happen: %v", err))
	}
}

// restartRun is the wind-down, the barrier, the state and the reboot.
func (a *App) restartRun(ctx context.Context, plan restartvm.Planned, guests restartvm.Contract, cfg restartvm.RebootConfig) term.ExitCode {
	kinds := make(map[string]restartvm.Kind, len(plan.Sessions))
	for _, s := range plan.Sessions {
		kinds[s.ID] = s.Kind
	}
	winder := &recordedWinder{inner: restartvm.ByKind{Kinds: kinds, Container: restartWinder{app: a}, LXC: guests}}
	reboot := stateThenReboot{app: a, plan: plan, cfg: cfg, winder: winder, inner: restartvm.RebooterFor(cfg, a.Runner)}
	rows, err := restartvm.RunToReboot(ctx, plan, winder, reboot)
	for _, r := range rows {
		a.out(restartRow(r))
	}
	if errors.Is(err, restartvm.ErrNotCompacted) {
		a.fail("a session did not compact, so the reboot was not requested; every session is left running.")
		return term.ExitFailure
	}
	if err != nil {
		return a.failed(err)
	}
	a.sayf("The reboot was requested by the %s route; after the boot, ccy-sessions restart-vm --post-boot brings the sessions back.\n", restartvm.RouteOf(cfg))
	return term.ExitOK
}
