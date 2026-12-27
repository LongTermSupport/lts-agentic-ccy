package sessions

import (
	"context"
	"errors"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// cmdEndStopped names the subcommand that ends every stopped ccy session (#232).
const cmdEndStopped = "end-stopped"

// killSession ends a session and everything in it. gone is true when the session had already
// ended. It leaves the record alone: each caller that ends a session for good removes the record
// itself, so the record-removal rule judges the caller (project_record_removed_off_end).
func (a *App) killSession(ctx context.Context, name string) (gone bool, err error) {
	if killErr := a.Tmux.KillSession(ctx, name); errors.Is(killErr, tmuxccy.ErrSessionGone) {
		return true, nil
	} else if killErr != nil {
		return false, killErr
	}
	return false, nil
}

// endStopped ends every ccy session that has no container and no ccy launcher running, the ones
// the reboot warning lists as "Left out, stopped" at every warning and nothing else ever clears.
// It runs only when asked, never by itself. A session still at ccy's startup prompts, and any
// session that is not a ccy session, is left alone. A session list or process table that cannot
// be read ends nothing. --dry-run says what would end. One line on stdout per session:
// "<name> ENDED", or "would end <name>"; none stopped says so.
func (a *App) endStopped(ctx context.Context, args []string) term.ExitCode {
	dry := len(args) == 1 && args[0] == "--dry-run"
	if len(args) > 0 && !dry {
		return a.usageError(cmdEndStopped + " takes no argument but --dry-run.")
	}
	// Every session, not only the running ones: one holding only a failed start is stopped, and
	// is among those to end.
	sessions, err := a.Tmux.Running(ctx)
	if err != nil {
		a.failErr(err)
		a.fail("the live session list could not be read, so no session is ended.")
		return term.ExitFailure
	}
	owners, launchers, err := a.sessionContainers(ctx)
	if err != nil {
		a.fail("the live sessions could not be matched to their containers, so no session is ended.")
		return term.ExitFailure
	}
	_, _, stopped := groupProjects(sessions, owners, launchers)
	if len(stopped) == 0 {
		a.out("no stopped ccy sessions\n")
		return term.ExitOK
	}
	for _, s := range stopped {
		if dry {
			a.out("would end " + s.Name + "\n")
			continue
		}
		_, err = a.killSession(ctx, s.Name)
		if err == nil {
			// An ended session is not a session to restore; the record's file need not be named
			// after the session (fedora-desktop#398), so the registry finds it.
			var store *registry.Store
			if store, err = registry.Locate(a.Getenv); err == nil {
				err = store.RemoveSession(s.Name)
			}
		}
		if err != nil {
			a.failErr(err)
			return term.ExitFailure
		}
		a.out(s.Name + " ENDED\n")
	}
	return term.ExitOK
}
