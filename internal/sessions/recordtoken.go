package sessions

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tokens"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// The words record-token prints on stdout after the session's name.
const (
	tokenRecorded  = " TOKEN-RECORDED"
	tokenUnchanged = " TOKEN-UNCHANGED"
	tokenNoRecord  = " NO-RECORD"
)

// recordToken puts the pool token a person chose at cc's chooser into the restore record of the
// host cc session they chose it in, as `--token NAME`, so the boot restore starts that session on
// the same token with no chooser and nobody there (issue 225). It takes the session's name and the
// token's NAME and nothing else: a token's value has no way in, and a word that starts as one is
// refused without being repeated. A cc record holds no `--` (the store refuses one), so the name
// goes last.
//
// It never replaces the name a record already holds, since that was a declaration's or an earlier
// choice, and it writes only a host cc record. A session with no record (started with
// --no-restore, or not under ccy's tmux) has nothing to record into, which is said and is not a
// failure. The session is live while this runs, so unlike declare it writes while it is.
func (a *App) recordToken(_ context.Context, args []string) term.ExitCode {
	if len(args) != 2 {
		return a.usageError("record-token takes a host cc session's name and a token's name: record-token cc-NAME TOKEN.")
	}
	name, token := args[0], args[1]
	if !declaredName.MatchString(name) {
		return a.usageError(fmt.Sprintf("the session name '%s' is not ccy- or cc- followed by letters, digits, '_' or '-'.", name))
	}
	if err := tokens.ValidName(token); err != nil {
		return a.usageError("the token name is refused: " + err.Error())
	}
	if prefixOf(name) != prefixCC {
		a.fail(name + " is not a host cc session: a ccy session records its token through ccy's own launch, not here.")
		return term.ExitFailure
	}
	store, err := registry.Locate(a.Getenv)
	if err != nil {
		a.failErr(err)
		return term.ExitFailure
	}
	rec, err := store.Get(name)
	if errors.Is(err, registry.ErrNoRecord) {
		a.out(name + tokenNoRecord + "\n")
		return term.ExitOK
	}
	if err != nil {
		a.failErr(err)
		return term.ExitFailure
	}
	if held, found := registry.RecordedToken(rec.Args); found {
		if held != token {
			a.fail(fmt.Sprintf("%s already names token %s; the token chosen now is not put over it. Declare the session again to change it.", name, held))
			return term.ExitFailure
		}
		a.out(name + tokenUnchanged + "\n")
		return term.ExitOK
	}
	// Rewrite looks at the record again before it writes: a session ended by now has had its record
	// removed, and it is not brought back for a boot to restore.
	err = store.Rewrite(name, func(r registry.Record) (registry.Record, error) {
		r.Args = append(slices.Clone(r.Args), "--token", token)
		return r, nil
	})
	if errors.Is(err, registry.ErrNoRecord) {
		a.out(name + tokenNoRecord + "\n")
		return term.ExitOK
	}
	if err != nil {
		a.failErr(err)
		return term.ExitFailure
	}
	a.out(name + tokenRecorded + "\n")
	return term.ExitOK
}
