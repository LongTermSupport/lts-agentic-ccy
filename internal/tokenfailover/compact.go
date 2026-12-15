package tokenfailover

import (
	"context"
	"fmt"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
)

// Compactor compacts sessions and leaves them running, as the host's own wind-down does before a
// planned reboot (sessclose W1-W6): it waits out a running turn, gives up at the deadline and
// names a failure.
type Compactor interface {
	CompactAll(ctx context.Context, names []string, by time.Time) []sessclose.Result
}

// compactor is the Compactor a run uses: the one it was given, else the production one over the
// run's own tmux server and session registry.
func (r *runner) compactorOf() Compactor {
	if r.deps.Compactor != nil {
		return r.deps.Compactor
	}

	c := sessclose.New(r.tmux, func() (*registry.Store, error) { return r.store, nil }, r.getenv)
	c.Now = r.deps.Now

	return c
}

// compactFirst compacts the session before anything about it is changed, so that what it was
// doing is in its summary when it starts again on the new token. A session that could not be
// compacted is left exactly as it was, still running on its token, and the next run tries again:
// a move never kills a session that was not compacted first.
func (m *mover) compactFirst() (outcome, bool) {
	m.phase = "compacting the session"

	by := m.r.now().Add(m.r.cfg.CompactWait)

	results := m.r.compactorOf().CompactAll(m.r.ctx, []string{m.v.l.name}, by)
	if len(results) != 1 {
		return failure("compacting %s reported %d results, want one", m.v.l.name, len(results)), true
	}

	if m.r.interrupted() {
		return m.abort(), true
	}

	res := results[0]
	if res.Outcome == sessclose.Compacted || res.Outcome == sessclose.Skipped {
		return outcome{}, false
	}

	why := res.Note
	if why == "" {
		why = fmt.Sprintf("not compacted within %s", m.r.cfg.CompactWait)
	}

	return outcome{
		state:  stateNotCompacted,
		detail: fmt.Sprintf("not moved off %s: it could not be compacted first (%s); it is as it was and the next run tries again", m.v.token, why),
		code:   exitRefused,
	}, true
}
