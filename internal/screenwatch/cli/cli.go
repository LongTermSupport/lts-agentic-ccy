// Package cli is the screen-watch command: it samples every team session's screen on an interval,
// and tells a team's coordinator, through teamchat, of a seat that has sat on a screen that is not
// a normal one (#188).
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screenwatch"
)

const (
	exitUsage       = 64
	exitEnvironment = 78
	exitFailed      = 1
)

// Deps is everything the command touches outside itself.
type Deps struct {
	Getenv  func(string) string
	Seats   screenwatch.Seats
	Screens screenwatch.Screens
	Bus     screenwatch.Bus
	// Failures builds the failed-delivery feed of one team; it is called, once per team the seats
	// sit on, only when --feed is given.
	Failures func(team string) screenwatch.FailureSource
	Now      func() time.Time
	Sleep    func(ctx context.Context, d time.Duration) error
	Stdout   io.Writer
	Stderr   io.Writer
}

// stateDir is where the detector keeps its state and heartbeat, under the owner's state home.
func stateDir(getenv func(string) string) (string, error) {
	base := getenv("XDG_STATE_HOME")
	if base == "" {
		home := getenv("HOME")
		if !filepath.IsAbs(home) {
			return "", errors.New("neither XDG_STATE_HOME nor an absolute HOME is set, so there is nowhere to keep the detector's state")
		}
		base = filepath.Join(home, ".local", "state")
	}
	if !filepath.IsAbs(base) {
		return "", fmt.Errorf("the state home %q is not an absolute path", base)
	}
	return filepath.Join(base, "ccy", "screenwatch"), nil
}

// Main is the command: its exit status.
func Main(ctx context.Context, deps Deps, args []string) int {
	fs := flag.NewFlagSet("ccy-session-screen-watch", flag.ContinueOnError)
	fs.SetOutput(deps.Stderr)
	once := fs.Bool("once", false, "run one cycle and exit")
	feed := fs.Bool("feed", false, "read each team's failed deliveries and look at a seat at once when one bounces")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	dir, err := stateDir(deps.Getenv)
	if err != nil {
		fmt.Fprintf(deps.Stderr, "ccy-session-screen-watch: %v\n", err)
		return exitEnvironment
	}
	cfg := screenwatch.DefaultConfig()
	sd := screenwatch.Deps{
		Seats: deps.Seats, Screens: deps.Screens, Bus: deps.Bus, Version: screenwatch.FleetFlipOnly{},
		Stamp: screenwatch.FileStamp{Path: filepath.Join(dir, "heartbeat")},
		State: screenwatch.FileState{Path: filepath.Join(dir, "state.json")},
		Warn:  func(line string) { fmt.Fprintf(deps.Stderr, "ccy-session-screen-watch: %s\n", line) },
	}
	if *feed {
		sd.Failures = &screenwatch.FeedAll{Seats: deps.Seats, New: deps.Failures}
	}
	loop := screenwatch.NewLoop(sd, cfg, screenwatch.DefaultRouteConfig())
	// A state that cannot be read is exit 78, which the unit does not restart: the unit stays
	// failed, where `screen-watch status` shows it, rather than crash-looping unseen.
	if err := loop.Resume(); err != nil {
		fmt.Fprintf(deps.Stderr, "ccy-session-screen-watch: %v\n", err)
		return exitEnvironment
	}
	if *once {
		return cycle(ctx, deps, loop)
	}
	return run(ctx, deps, loop, cfg.Interval)
}

// cycle runs one cycle and says what went wrong with it; 1 when something did. A cycle cut short
// by the stop that ended the run is not a failure to say.
func cycle(ctx context.Context, deps Deps, loop *screenwatch.Loop) int {
	if err := loop.Step(ctx, deps.Now()); err != nil && ctx.Err() == nil {
		fmt.Fprintf(deps.Stderr, "ccy-session-screen-watch: %v\n", err)
		return exitFailed
	}
	return 0
}

// run is a cycle then a wait, until the wait is cancelled. A cycle that fails is said and the next
// one is tried: the messages it could not send are queued, and a detector that exits on a bad
// minute is blind for the next.
func run(ctx context.Context, deps Deps, loop *screenwatch.Loop, interval time.Duration) int {
	for {
		cycle(ctx, deps, loop)
		if err := deps.Sleep(ctx, interval); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return 0
			}
			fmt.Fprintf(deps.Stderr, "ccy-session-screen-watch: %v\n", err)
			return exitFailed
		}
	}
}
