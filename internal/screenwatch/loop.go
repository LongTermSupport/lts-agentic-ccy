package screenwatch

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Versions says how the installed Claude Code stands against the captured goldens.
type Versions interface {
	Version(ctx context.Context) Version
}

// Stamper writes the heartbeat: the proof, for whatever supervises the detector, that a sample
// cycle ran. A stamp that cannot be written is an error of the step.
type Stamper interface {
	Stamp(now time.Time) error
}

// Deps is everything a Loop touches outside itself.
type Deps struct {
	Seats   Seats
	Screens Screens
	Bus     Bus
	Version Versions
	Stamp   Stamper
	State   StateStore
	// Failures is the failed-delivery feed; nil while it is off, which it is until teamchat#131
	// lands. Warn says what the cycle saw that is not an error but must not pass unsaid.
	Failures FailureSource
	Warn     func(line string)
}

// FailureSource is the failed deliveries since the last poll, as FailureWatch reads them.
type FailureSource interface {
	Poll(ctx context.Context, now time.Time) (Polled, error)
}

type queued struct {
	msg    Message
	detail Detail
}

// Loop is one detector: a sample cycle per Step.
type Loop struct {
	deps    Deps
	machine *Machine
	router  *Router
	outbox  []queued
	absent  map[string]int
}

// absentCycles is how many cycles in a row a seat must be missing before it is taken as gone.
const absentCycles = 2

// NewLoop is a detector that has seen nothing.
func NewLoop(deps Deps, cfg Config, rcfg RouteConfig) *Loop {
	if deps.Warn == nil {
		deps.Warn = func(string) {}
	}
	return &Loop{deps: deps, machine: NewMachine(cfg), router: NewRouter(rcfg), absent: map[string]int{}}
}

// Resume takes up the state a run before this one kept, so a restart raises nothing again. It is
// called once, before the first Step; a first run has nothing to take up.
func (l *Loop) Resume() error {
	s, found, err := l.deps.State.Load()
	if err != nil || !found {
		return err
	}
	l.machine.Restore(s.Episodes)
	l.router.Restore(s.Router)
	return nil
}

// keep saves the state, but only when nothing is waiting to be sent: a state saved with a raise
// unsent would take it as told after a restart and never send it. A send repeated after a restart
// is the lesser fault.
func (l *Loop) keep() error {
	if len(l.outbox) > 0 {
		return nil
	}
	return l.deps.State.Save(State{Episodes: l.machine.Snapshot(), Router: l.router.Snapshot()})
}

// Step runs one sample cycle: it sends what an earlier cycle could not, reads every seat, sends
// what the readings and the clock make due, and stamps the heartbeat. A message that cannot be
// sent stays queued for the next cycle and the cycle's error says so; the stamp is written only by
// a cycle that read the registry.
func (l *Loop) Step(ctx context.Context, now time.Time) error {
	errs := l.drain(ctx, now)
	readings, err := Take(ctx, l.deps.Seats, l.deps.Screens, now)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	version := l.deps.Version.Version(ctx)
	urgent, ferr := l.failed(ctx, now)
	if ferr != nil {
		errs = append(errs, ferr)
	}
	for _, r := range readings {
		r.Sample.Urgent = urgent[r.Session]
		for _, ev := range l.machine.Observe(r.Sample) {
			ev.ID = r.SeatID
			for _, m := range l.router.Route(now, r.Team, ev, version) {
				l.outbox = append(l.outbox, queued{m, r.Detail})
			}
		}
	}
	for _, m := range l.forgetGone(readings) {
		l.outbox = append(l.outbox, queued{m, Detail{}})
	}
	for _, m := range l.router.Flush(now, version) {
		l.outbox = append(l.outbox, queued{m, Detail{}})
	}
	errs = append(errs, l.drain(ctx, now)...)
	if err := l.keep(); err != nil {
		errs = append(errs, err)
	}
	if err := l.deps.Stamp.Stamp(now); err != nil {
		errs = append(errs, fmt.Errorf("the heartbeat was not written: %w", err))
	}
	return errors.Join(errs...)
}

// failed polls the failed-delivery feed, when there is one, and returns the sessions a message to
// which just failed. A feed that cannot be read is an error of the cycle, which still reads every
// seat; what it refused or could not place is said, never swallowed.
func (l *Loop) failed(ctx context.Context, now time.Time) (map[string]bool, error) {
	if l.deps.Failures == nil {
		return map[string]bool{}, nil
	}
	// A feed that read some teams and failed on one hands back both: what it read is used, and the
	// error is still returned for the caller to say.
	polled, pollErr := l.deps.Failures.Poll(ctx, now)
	if polled.Rejected > 0 {
		l.deps.Warn(fmt.Sprintf("%d failed-delivery records were refused: not JSON, of another version or team, with no seat or item, or from the future", polled.Rejected))
	}
	for _, seat := range polled.Unmapped {
		l.deps.Warn(fmt.Sprintf("a failed delivery to %s maps to no ccy session on this host, so its screen is not read", seat))
	}
	urgent := map[string]bool{}
	for _, f := range polled.Failures {
		urgent[f.Session] = true
	}
	return urgent, pollErr
}

// forgetGone drops every seat the machine knows that this cycle's registry did not list or whose
// session is gone, and returns what the router says of them.
func (l *Loop) forgetGone(readings []Reading) []Message {
	present := map[string]bool{}
	for _, r := range readings {
		present[r.Sample.Seat] = true
	}
	var out []Message
	for _, seat := range l.machine.Seats() {
		if present[seat] {
			delete(l.absent, seat)
			continue
		}
		// A registry read that races a rewrite can come back short once; a seat is gone only when
		// two cycles in a row did not list it.
		l.absent[seat]++
		if l.absent[seat] < absentCycles {
			continue
		}
		delete(l.absent, seat)
		l.machine.Forget(seat)
		out = append(out, l.router.Forget(seat)...)
	}
	return out
}

// drain sends the queue in order and keeps what could not be sent.
func (l *Loop) drain(ctx context.Context, now time.Time) []error {
	var errs []error
	var kept []queued
	for _, q := range l.outbox {
		if err := Deliver(ctx, l.deps.Bus, q.msg, now, q.detail); err != nil {
			errs = append(errs, err)
			kept = append(kept, q)
		}
	}
	l.outbox = kept
	return errs
}
