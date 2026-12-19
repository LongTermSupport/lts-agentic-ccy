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

// endSession ends a session and everything in it, and removes its record: an ended session is
// not a session to restore, and a kill-session never lets the pane's trampoline remove the
// record. gone is true when the session had already ended. The record is found by reading the
// registry, since its file need not be named after the session (fedora-desktop#398).
func (a *App) endSession(ctx context.Context, name string) (gone bool, err error) {
	if killErr := a.Tmux.KillSession(ctx, name); errors.Is(killErr, tmuxccy.ErrSessionGone) {
		gone = true
	} else if killErr != nil {
		return false, killErr
	}
	store, err := registry.Locate(a.Getenv)
	if err == nil {
		err = store.RemoveSession(name)
	}
	return gone, err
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
	sessions, err := a.Tmux.List(ctx)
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
		if _, err = a.endSession(ctx, s.Name); err != nil {
			a.failErr(err)
			return term.ExitFailure
		}
		a.out(s.Name + " ENDED\n")
	}
	return term.ExitOK
}
