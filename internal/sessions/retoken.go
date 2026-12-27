package sessions

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tokens"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// cmdRetoken names the subcommand that moves a session to another pool token.
const cmdRetoken = "retoken"

// The launcher flags retoken sets in a record's own arguments.
const (
	flagTokenArg = "--token"
	flagModelArg = "--model"
	argsEnd      = "--"
)

// modelName is a model as `--model` takes it: a word, never an option.
var modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._\[\]-]*$`)

// retokenRequest is the parsed command line of `retoken`.
type retokenRequest struct {
	name, token, model string
	dryRun             bool
}

// parseRetoken reads `retoken NAME TOKEN [--model MODEL] [--dry-run]`, or says what is wrong.
func parseRetoken(args []string) (retokenRequest, string) {
	var req retokenRequest
	var positional []string
	for i := 0; i < len(args); i++ {
		switch w := args[i]; {
		case w == flagDryRun:
			req.dryRun = true
		case w == flagModelArg:
			if i+1 >= len(args) {
				return req, flagModelArg + " needs a model."
			}
			i++
			req.model = args[i]
			if !modelName.MatchString(req.model) {
				return req, "the model '" + req.model + "' is not a model's name."
			}
		case strings.HasPrefix(w, "-"):
			return req, fmt.Sprintf("unknown retoken option '%s'.", w)
		default:
			positional = append(positional, w)
		}
	}
	if len(positional) != 2 {
		return req, "retoken takes a session's name and a token's name: retoken NAME TOKEN [--model MODEL] [--dry-run]."
	}
	req.name, req.token = positional[0], positional[1]
	if !declaredName.MatchString(req.name) {
		return req, fmt.Sprintf("the session name '%s' is not ccy- or cc- followed by letters, digits, '_' or '-'.", req.name)
	}
	if err := tokens.ValidName(req.token); err != nil {
		return req, "the token name is refused: " + err.Error()
	}
	return req, ""
}

// withFlag is args with flag's value set: the last one among the launcher's own arguments (before
// any `--`) is replaced, and one that is not there is put ahead of the `--`, so it is never read
// as an argument of the program the launcher starts.
func withFlag(args []string, flag, value string) ([]string, error) {
	out := slices.Clone(args)
	own := len(out)
	if end := slices.Index(out, argsEnd); end >= 0 {
		own = end
	}
	for i := own - 1; i >= 0; i-- {
		if out[i] != flag {
			continue
		}
		if i+1 >= own || strings.HasPrefix(out[i+1], "-") {
			return nil, fmt.Errorf("the record's %s has no value, so it cannot be told from what follows it", flag)
		}
		out[i+1] = value
		return out, nil
	}
	return slices.Insert(out, own, flag, value), nil
}

// retoken moves a session to another pool token, and to another model when one is given, in one
// step: it judges the token as the restore would, closes the session if it is running (without
// compacting, its record kept), writes the record again with the new arguments and restores it,
// then reads the record back. A refusal comes before anything is closed or written, and says so;
// --dry-run prints the steps and does none. It takes token and model NAMES only.
func (a *App) retoken(ctx context.Context, args []string) term.ExitCode {
	req, problem := parseRetoken(args)
	if problem != "" {
		return a.usageError(problem)
	}
	store, err := registry.Locate(a.Getenv)
	if err != nil {
		a.failErr(err)
		return term.ExitFailure
	}
	rec, err := store.Get(req.name)
	if errors.Is(err, registry.ErrNoRecord) {
		a.fail("there is no record of " + req.name + "; nothing was changed.")
		return term.ExitFailure
	}
	if err != nil {
		a.failErr(err)
		return term.ExitFailure
	}
	oldToken, held := registry.RecordedToken(rec.Args)
	if !held {
		oldToken = "none"
	}
	next, err := a.retokened(rec, req)
	if err != nil {
		a.fail(err.Error() + "; nothing was closed or changed.")
		return term.ExitFailure
	}
	reading, err := store.ReadAll()
	if err != nil {
		a.failErr(err)
		return term.ExitFailure
	}
	if plan := a.judgeRestore(ctx, next, keptFile(reading, req.name)); plan.why != "" {
		a.fail("the restore would refuse " + req.name + " on token " + req.token + " (" + plan.why + "): " + plan.sentence + " Nothing was closed or changed.")
		return term.ExitFailure
	}
	live, err := a.isLive(ctx, req.name)
	if err != nil {
		a.failErr(err)
		return term.ExitFailure
	}
	if req.dryRun {
		a.retokenDryRun(req, oldToken, live)
		return term.ExitOK
	}
	return a.retokenDo(ctx, store, req, oldToken, live, next.Args)
}

// retokened is the record with the new token (and model) in its arguments, refused when the
// restore would skip it (marked no-restore: nothing would start, so a close would only end it) or
// the store would not write it.
func (a *App) retokened(rec registry.Record, req retokenRequest) (registry.Record, error) {
	if !rec.Restore {
		return rec, errors.New(req.name + " is marked no-restore, so a restore would skip it and nothing would start it again")
	}
	next := rec
	var err error
	if next.Args, err = withFlag(rec.Args, flagTokenArg, req.token); err != nil {
		return rec, err
	}
	if req.model != "" {
		if next.Args, err = withFlag(next.Args, flagModelArg, req.model); err != nil {
			return rec, err
		}
	}
	if err = registry.ReplayRefusal(next); err != nil {
		return rec, fmt.Errorf("the store would not write the record: %w", err)
	}
	return next, nil
}

// isLive says whether a session by the name is running now.
func (a *App) isLive(ctx context.Context, name string) (bool, error) {
	sessions, err := a.Tmux.Running(ctx)
	if err != nil {
		return false, fmt.Errorf("the live session list could not be read, so nothing was changed: %w", err)
	}
	for _, s := range sessions {
		if s.Name == name {
			return true, nil
		}
	}
	return false, nil
}

// retokenDryRun says the steps retoken would take, and takes none.
func (a *App) retokenDryRun(req retokenRequest, oldToken string, live bool) {
	a.out(req.name + " retoken dry run: nothing is closed, written or started.\n")
	if live {
		a.out("  would close " + req.name + " without compacting (/exit only), its record kept\n")
	}
	a.out("  would set its token " + oldToken + " -> " + req.token + "\n")
	if req.model != "" {
		a.out("  would set its " + flagModelArg + " " + req.model + "\n")
	}
	a.out("  would restore " + req.name + " from its record\n")
}

// retokenDo closes the session when it is running, rewrites its record and restores it.
func (a *App) retokenDo(ctx context.Context, store *registry.Store, req retokenRequest, oldToken string, live bool, args []string) term.ExitCode {
	if live {
		results := a.Closer.Close(ctx, []sessclose.Target{{Name: req.name, NoCompact: true}})
		if len(results) != 1 {
			a.fail("closing " + req.name + " returned no result; its record is left as it was.")
			return term.ExitFailure
		}
		if r := results[0]; r.Outcome != sessclose.Exited && r.Outcome != sessclose.Stopped {
			a.fail(closeWords(r) + " Its record is left as it was, and nothing was started.")
			return term.ExitFailure
		}
	}
	err := store.Rewrite(req.name, func(r registry.Record) (registry.Record, error) {
		r.Args = args
		return r, nil
	})
	if err != nil {
		a.failErr(err)
		a.fail(req.name + "'s record is as it was; if the session was closed it can be restored from that record.")
		return term.ExitFailure
	}
	if err = a.restoreSessions(ctx, false, []string{req.name}); err != nil {
		a.fail(req.name + "'s record now names token " + req.token + "; restore it with: ccy-sessions restore " + req.name)
		return a.failed(err)
	}
	back, err := store.Get(req.name)
	if err != nil {
		a.failErr(err)
		return term.ExitFailure
	}
	if got, found := registry.RecordedToken(back.Args); !found || got != req.token {
		a.fail(req.name + "'s record does not name token " + req.token + " after the restore.")
		return term.ExitFailure
	}
	running, err := a.isLive(ctx, req.name)
	if err != nil {
		a.failErr(err)
		return term.ExitFailure
	}
	if !running {
		a.fail(req.name + "'s record names token " + req.token + " but no session of that name is running after the restore; see what the restore said above.")
		return term.ExitFailure
	}
	a.out(req.name + " RETOKENED " + oldToken + " -> " + req.token + "\n")
	return term.ExitOK
}
