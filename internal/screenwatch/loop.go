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
}

// NewLoop is a detector that has seen nothing.
func NewLoop(deps Deps, cfg Config, rcfg RouteConfig) *Loop {
	return &Loop{deps: deps, machine: NewMachine(cfg), router: NewRouter(rcfg)}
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
	for _, r := range readings {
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
	if err := l.deps.Stamp.Stamp(now); err != nil {
		errs = append(errs, fmt.Errorf("the heartbeat was not written: %w", err))
	}
	return errors.Join(errs...)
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
			continue
		}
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
