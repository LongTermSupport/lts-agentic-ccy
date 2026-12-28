package sessions

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/heldsession"
)

// closeDeadStarts takes out of the live set each session whose tmux session holds only the dead
// pane of a failed start (issue 102): it has no container and no agent, so it is not running,
// and its "did not start" pane would otherwise hold the name against the start for good. The
// session is closed so the start can take the name, and its last lines, read before the close,
// are said after it, since they are the only record of why the start failed; a dry run says it
// would. A session with any live pane is never in the dead set, and is read again just before it
// is closed, so one that came back to life between the two reads is left alone.
//
// A seat that was quit on purpose and left in a kept pane reads dead too: the restore starts a
// seat whose record says restore, so a person who wants one to stay down forgets it or marks it
// no-restore.
func (r *restoreRun) closeDeadStarts(ctx context.Context) error {
	a := r.app
	dead, err := a.Tmux.DeadSessions(ctx)
	if err != nil {
		a.failErr(err)
		a.fail("the dead panes could not be read, so nothing is restored: " +
			"a session held by one would be skipped as running.")
		return errReported
	}
	for _, name := range slices.Sorted(maps.Keys(dead)) {
		if !r.live[name] {
			continue
		}
		if r.dryRun {
			delete(r.live, name)
			a.sayf("would close %s: it holds only the dead pane of a start that failed.\n", name)
			continue
		}
		closed, closeErr := a.closeIfStillDead(ctx, name)
		if closeErr != nil {
			a.fail("so nothing is restored: " + name + " would be skipped as running.")
			return closeErr
		}
		if closed {
			delete(r.live, name)
		}
	}
	return nil
}

// closeIfStillDead closes the session when a second read still finds every pane dead, then says
// its last lines, read before the close, and reports whether it did. Why it could not is said
// here; what that stops is for the caller to say.
func (a *App) closeIfStillDead(ctx context.Context, name string) (bool, error) {
	closed, err := heldsession.Close(ctx, a.Tmux, name)
	switch {
	case errors.Is(err, heldsession.ErrRead):
		a.failErr(err)
		a.fail("the dead panes could not be read again before closing " + name + ".")
		return false, errReported
	case err != nil:
		a.failErr(err)
		a.fail("the dead pane of " + name + " could not be closed.")
		return false, errReported
	case !closed.Closed:
		return false, nil
	}
	if closed.CaptureErr != nil {
		a.sayf("note %s: the text of its dead pane could not be read (%v).\n", name, closed.CaptureErr)
	}
	a.sayf("closed %s: it held only the dead pane of a start that failed.\n", name)
	if closed.Lines != "" {
		a.sayf("%s's last lines:\n%s\n", name, closed.Lines)
	}
	return true, nil
}
