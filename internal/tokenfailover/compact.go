package tokenfailover

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
)

// hardCompactWait bounds the wait for a session whose token is at its limit: the provider refuses
// the /compact there, so the wait would only end at its deadline, and one such session must not
// hold up every other session of the run for the full CompactWait each minute. It equals the
// Closer's settle bound, so /compact is typed once, at the last look, and then given up on: the
// intent is one try per run, not a wait for a provider that refuses.
const hardCompactWait = 30 * time.Second

// Compactor compacts sessions and leaves them running, as the host's own wind-down does before a
// planned reboot (sessclose W1-W6): it waits out a running turn, gives up at the deadline and
// names a failure.
type Compactor interface {
	CompactAll(ctx context.Context, names []string, by time.Time) []sessclose.Result
}

// earlyCompactWait is how long an early compaction gives one session. The Closer types /compact
// into a ready box only once it has been idle for its settle bound, and judges the deadline on the
// look after, so a deadline of now never compacts anything.
var earlyCompactWait = sessclose.DefaultWaits.Settle + sessclose.DefaultWaits.Poll

// noteOr is the compactor's note, or the fallback when it gave none.
func noteOr(note, fallback string) string {
	if note == "" {
		return fallback
	}

	return note
}

// compactorOf is the Compactor a run uses: the one it was given, else the production one over the
// run's own tmux server and session registry.
func (r *runner) compactorOf() Compactor {
	if r.deps.Compactor != nil {
		return r.deps.Compactor
	}

	c := sessclose.New(r.tmux, func() (*registry.Store, error) { return r.store, nil }, r.getenv)
	c.Now = r.deps.Now

	return c
}

// compact has the compactor compact one session by the deadline and returns its one result. An
// interrupt cancels the compactor's context, so a stop does not wait out the deadline, and is
// returned as errInterrupted.
func (r *runner) compact(name string, by time.Time) (sessclose.Result, error) {
	ctx, cancel := context.WithCancel(r.ctx)
	defer cancel()

	caught := make(chan os.Signal, 1)
	stop := make(chan struct{})
	finished := make(chan struct{})

	go func() {
		defer close(finished)

		select {
		case sig := <-r.deps.Interrupts:
			caught <- sig

			cancel()
		case <-stop:
		}
	}()

	results := r.compactorOf().CompactAll(ctx, []string{name}, by)

	close(stop)
	<-finished

	select {
	case sig := <-caught:
		r.signal = sig
	default:
	}

	if r.interrupted() {
		return sessclose.Result{}, errInterrupted
	}

	if len(results) != 1 {
		return sessclose.Result{}, fmt.Errorf("compacting %s reported %d results, want one", name, len(results))
	}

	return results[0], nil
}

// compactFirst compacts the session before anything about it is changed, so that what it was
// doing is in its summary when it starts again on the new token. A session that could not be
// compacted is left exactly as it was, still running on its token, and the next run tries again:
// a move never kills a session that was not compacted first.
func (m *mover) compactFirst() (outcome, bool) {
	m.phase = "compacting the session"

	wait := m.r.cfg.CompactWait
	if m.v.hard {
		wait = min(wait, hardCompactWait)
	}

	res, err := m.r.compact(m.v.l.name, m.r.now().Add(wait))

	switch {
	case errors.Is(err, errInterrupted):
		// Nothing is changed yet, so there is nothing to put back; abort would write back the record
		// read before the wait, which is gone when the session ended during it.
		m.r.stopped = true

		return failure("interrupted while compacting the session; nothing was changed"), true
	case err != nil:
		return failure("%v", err), true
	}

	if res.Outcome != sessclose.Compacted && res.Outcome != sessclose.Skipped {
		why := res.Note
		if why == "" {
			why = fmt.Sprintf("not compacted within %s", wait)
		}

		// Recorded so the daily check names it: a session that cannot compact needs a decision.
		if err := m.r.st.setUncompacted(m.v.l.name, m.v.token, why, m.r.epoch()); err != nil {
			return failure("%v", err), true
		}

		return outcome{
			state:  stateNotCompacted,
			detail: fmt.Sprintf("not moved off %s: it could not be compacted first (%s); it is as it was and the next run tries again", m.v.token, why),
			code:   exitRefused,
		}, true
	}

	if err := m.r.st.clearUncompacted(m.v.l.name); err != nil {
		return failure("%v", err), true
	}

	// The record was read before a wait of up to the CompactWait: read it again, so what is written
	// back is what is there now, and a session that ended meanwhile is not started again.
	rec, err := m.r.store.Get(m.v.l.name)
	if err != nil {
		return failure("its record cannot be read after the compaction: %v", err), true
	}

	m.v.rec = rec

	return outcome{}, false
}

// compactEarly compacts a running session whose token reads at or above compact-at while it is
// idle, so that it is rarely uncompacted when it reaches the limit. It never waits: a session in a
// turn is left for the next run. The session's line says what happened.
func (r *runner) compactEarly(v *view) outcome {
	line := outcome{state: stateOK, detail: fmt.Sprintf("on %s, %s", v.token, v.usage)}

	verdict, known := r.report.Token(v.token)
	if !known || !r.report.Usable() || !verdict.HasHighest || verdict.Highest < r.cfg.CompactAt {
		return line
	}

	if r.cfg.DryRun {
		line.detail += fmt.Sprintf(", would compact it (reads %g%%)", verdict.Highest)

		return line
	}

	res, err := r.compact(v.l.name, r.now().Add(earlyCompactWait))

	switch {
	case errors.Is(err, errInterrupted):
		r.stopped = true

		return failure("interrupted while compacting the session; nothing was changed")
	case err != nil:
		return failure("%v", err)
	}

	switch res.Outcome {
	case sessclose.Compacted:
		line.detail += fmt.Sprintf(", compacted early (read %g%%)", verdict.Highest)
	case sessclose.Skipped:
	case sessclose.Unfinished, sessclose.Pending:
		// The Closer's own words say whether /compact was typed, so a started compaction reads as
		// started and a busy session as busy.
		line.detail += ", not finished: " + noteOr(res.Note, "it was busy")
	case sessclose.Exited, sessclose.Stopped, sessclose.Failed:
		// A warning, not a failed run: only a move fails a run, and a session whose provider
		// refuses a compaction would otherwise fail every run and every alert hanging on it.
		line.detail += fmt.Sprintf(", could not compact it early at %g%%: %s", verdict.Highest, noteOr(res.Note, "no reason given"))
	}

	return line
}
