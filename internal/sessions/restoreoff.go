package sessions

import (
	"context"
	"errors"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// cmdRestoreOff names the subcommand that keeps one recorded session out of the next restore.
const cmdRestoreOff = "restore-off"

// restoreOff turns the named record's restore off and keeps the rest of it (issue 234): a
// stopped session stays off without declaring its whole launch again. A launch of the session
// without --no-restore, or `declare --restore on`, turns it on. One line on stdout:
// "<name> RESTORE-OFF".
func (a *App) restoreOff(_ context.Context, args []string) term.ExitCode {
	if len(args) == 2 && args[0] == endOfOptions {
		args = args[1:]
	}
	if len(args) != 1 {
		return a.usageError(cmdRestoreOff + " takes one session name.")
	}
	name := args[0]
	store, err := registry.Locate(a.Getenv)
	if err != nil {
		a.failErr(err)
		return term.ExitFailure
	}
	switch err = store.SetRestore(name, false); {
	case errors.Is(err, registry.ErrNoRecord):
		return a.usageError((&noRecordError{names: []string{name}}).Error())
	case err != nil:
		a.failErr(err)
		return term.ExitFailure
	}
	a.out(name + " RESTORE-OFF\n")
	return term.ExitOK
}
