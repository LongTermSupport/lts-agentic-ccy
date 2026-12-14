// Command ccy-session-screen-watch samples every team session's screen and tells the team's
// coordinator, through teamchat, of a seat that has sat on a screen that is not a normal one: a
// dialog, a prompt, a usage-limit screen (#188). It never types into a session. It is the
// machine-only command the issue 96 prefix renames to _ccy-session-screen-watch; Go does not build
// a directory whose name starts with an underscore, so it keeps this name until that rename is
// made for every command at once.
package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screenwatch"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screenwatch/cli"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screenwatch/hostplace"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessions"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/hot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/membership"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
	"github.com/LongTermSupport/lts-agentic-ccy/version"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// failureTimeout is how long the failed-delivery verb may take before the cycle counts it missed.
const failureTimeout = 20 * time.Second

func main() {
	if code, asked := version.Answer(os.Args[1:], os.Stdout, os.Stderr); asked {
		os.Exit(code)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)

	stop()
	os.Exit(code)
}

// exitEnvironment is the exit for a host that cannot be used as asked, which the unit does not
// restart.
const exitEnvironment = 78

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	runner := execx.OS{}
	getenv := os.Getenv
	tmux := &tmuxccy.Tmux{Runner: runner, Term: &term.Term{Err: stderr, IsTerminal: func(any) bool { return false }, Getenv: getenv}}
	diag := cli.NewDiag(stderr)
	warn := func(line string) { diag.Printf("ccy-session-screen-watch: %s\n", line) }
	seats := screenwatch.NewTmuxSeats(tmux, hostplace.Placer{Record: record(getenv), Running: running(getenv, stderr)}, warn)

	code := cli.Main(ctx, cli.Deps{
		Getenv:  getenv,
		Seats:   seats,
		Screens: screenwatch.TmuxScreens{Tmux: tmux},
		Bus:     screenwatch.NewTeamchatBus(runner),
		Failures: func(team string) screenwatch.FailureSource {
			return screenwatch.NewFailureWatch(runner, team, seats.SessionOf, failureTimeout)
		},
		Now:    time.Now,
		Sleep:  sleep,
		Stdout: stdout,
		Stderr: stderr,
	}, args)

	// A run that went well but could not say what the placement warned of is not exit 0.
	if code == 0 && diag.Err() != nil {
		return exitEnvironment
	}

	return code
}

// record reads a session's registry record, found false for a session with none.
func record(getenv func(string) string) func(string) (registry.Record, bool, error) {
	return func(session string) (registry.Record, bool, error) {
		store, err := registry.Locate(getenv)
		if err != nil {
			return registry.Record{}, false, err
		}

		rec, err := store.Get(session)
		if errors.Is(err, registry.ErrNoRecord) {
			return registry.Record{}, false, nil
		}

		return rec, err == nil, err
	}
}

// running reads the membership a session's launch left, by the one lookup every host reader of a
// membership asks.
func running(getenv func(string) string, stderr io.Writer) func(registry.Record) (hot.Running, error) {
	lookup := hot.Lookup{Teamchat: sessions.TeamchatSeats(getenv, stderr)}

	return func(rec registry.Record) (hot.Running, error) {
		runtime := getenv("XDG_RUNTIME_DIR")
		if !filepath.IsAbs(runtime) {
			return hot.Running{}, errors.New("XDG_RUNTIME_DIR is not an absolute path, so no session's membership can be found")
		}

		kind := membership.KindCcy
		if rec.Prefix == membership.KindCC {
			kind = membership.KindCC
		}

		return lookup.Running(runtime, kind, rec)
	}
}

// sleep waits for d, or until the context ends.
func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
