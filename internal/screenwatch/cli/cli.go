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

// Diag is a writer for the command's own words that keeps the first write error it met, so a
// command that could not say what it did is not exit 0.
type Diag struct {
	w   io.Writer
	err error
}

// NewDiag is a Diag over w.
func NewDiag(w io.Writer) *Diag { return &Diag{w: w} }

// Printf writes one note; after a write has failed it writes nothing more.
func (d *Diag) Printf(format string, args ...any) {
	if d.err != nil {
		return
	}

	if written, err := fmt.Fprintf(d.w, format, args...); err != nil {
		d.err = fmt.Errorf("after %d bytes: %w", written, err)
	}
}

// Err is the first write error, nil when every note was written.
func (d *Diag) Err() error { return d.err }

// say is a note of the command's own, in its name.
func (d *Diag) say(format string, args ...any) {
	d.Printf("ccy-session-screen-watch: "+format+"\n", args...)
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

// Main is the command: its exit status. A command that ran well but could not say so on stderr is
// exit 78, not 0.
func Main(ctx context.Context, deps Deps, args []string) int {
	d := NewDiag(deps.Stderr)
	code := mainWith(ctx, deps, d, args)

	if code == 0 && d.Err() != nil {
		return exitEnvironment
	}

	return code
}

func mainWith(ctx context.Context, deps Deps, d *Diag, args []string) int {
	fs := flag.NewFlagSet("ccy-session-screen-watch", flag.ContinueOnError)
	fs.SetOutput(deps.Stderr)
	once := fs.Bool("once", false, "run one cycle and exit")
	feed := fs.Bool("feed", false, "read each team's failed deliveries and look at a seat at once when one bounces")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	dir, err := stateDir(deps.Getenv)
	if err != nil {
		d.say("%v", err)
		return exitEnvironment
	}
	cfg := screenwatch.DefaultConfig()
	sd := screenwatch.Deps{
		Seats: deps.Seats, Screens: deps.Screens, Bus: deps.Bus, Version: screenwatch.FleetFlipOnly{},
		Stamp: screenwatch.FileStamp{Path: filepath.Join(dir, "heartbeat")},
		State: screenwatch.FileState{Path: filepath.Join(dir, "state.json")},
		Warn:  func(line string) { d.say("%s", line) },
	}
	if *feed {
		sd.Failures = &screenwatch.FeedAll{Seats: deps.Seats, New: deps.Failures}
	}
	loop := screenwatch.NewLoop(sd, cfg, screenwatch.DefaultRouteConfig())
	if err := resume(ctx, deps, loop); err != nil {
		d.say("%v", err)
		// A state that is there and cannot be used will not mend, so it is exit 78, which the unit
		// does not restart, and each team is told that nothing is being watched. A read that
		// failed is exit 1, which the unit restarts.
		if errors.Is(err, screenwatch.ErrStateUnusable) {
			tellTeams(ctx, deps, d)

			return exitEnvironment
		}

		return exitFailed
	}
	if *once {
		return cycle(ctx, deps, d, loop)
	}
	return run(ctx, deps, d, loop, cfg.Interval)
}

// whyStateUnusable is the code a detector-down notice carries: the notice's reason is one of a
// closed set the verb knows, never a sentence, so it can carry no text of this host.
const whyStateUnusable = "state-unusable"

const (
	resumeTries = 3
	resumeWait  = 2 * time.Second
)

// resume loads the detector's state. A read that failed is tried again, since a busy disk or a
// permission blip passes; a state that cannot be used is returned at once.
func resume(ctx context.Context, deps Deps, loop *screenwatch.Loop) error {
	var err error

	for try := 1; try <= resumeTries; try++ {
		err = loop.Resume()
		if err == nil || errors.Is(err, screenwatch.ErrStateUnusable) || try == resumeTries {
			return err
		}

		if serr := deps.Sleep(ctx, resumeWait); serr != nil {
			return errors.Join(err, serr)
		}
	}

	return err
}

// tellTeams says to each team the host's seats sit on that nothing is being watched, since a
// detector that is down says nothing itself. The reason is fixed text: a notice carries no path.
func tellTeams(ctx context.Context, deps Deps, d *Diag) {
	seats, err := deps.Seats.Seats(ctx)
	if err != nil {
		d.say("no team could be told the detector is down: %v", err)

		return
	}

	told := map[string]bool{}

	for _, seat := range seats {
		if seat.Team == "" || told[seat.Team] {
			continue
		}

		told[seat.Team] = true

		notice := screenwatch.Notice{Kind: screenwatch.NoticeDetectorDown, Team: seat.Team, Lines: []string{
			"why: " + whyStateUnusable,
		}}
		if err := deps.Bus.Notify(ctx, notice); err != nil {
			d.say("team %s could not be told the detector is down: %v", seat.Team, err)
		}
	}
}

// cycle runs one cycle and says what went wrong with it; 1 when something did. A cycle cut short
// by the stop that ended the run is not a failure to say.
func cycle(ctx context.Context, deps Deps, d *Diag, loop *screenwatch.Loop) int {
	if err := loop.Step(ctx, deps.Now()); err != nil && ctx.Err() == nil {
		d.say("%v", err)
		return exitFailed
	}
	return 0
}

// run is a cycle then a wait, until the wait is cancelled. A cycle that fails is said and the next
// one is tried: the messages it could not send are queued, and a detector that exits on a bad
// minute is blind for the next.
func run(ctx context.Context, deps Deps, d *Diag, loop *screenwatch.Loop, interval time.Duration) int {
	for {
		cycle(ctx, deps, d, loop)
		if err := deps.Sleep(ctx, interval); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return 0
			}
			d.say("%v", err)
			return exitFailed
		}
	}
}
