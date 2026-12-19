// Package jobend ends a job seat that has answered (Plan 00029 Task 3.2): /clear is typed and
// seen to change the screen, then /exit, and the container the seat ran in is confirmed gone. The
// job's guarantee is that removed container (E4); /clear is defence in depth, and a changed screen
// is not proof of a cleared conversation, so no result says it is. It acts only through the Pane and
// Engine it is given, so it is tested through fakes and holds no tmux or engine command.
//
// Intended behaviour, each held by a test:
//
//   - E1. /clear is typed only at a ready, empty box. A busy box is waited for and never
//     interrupted; unsent text is never typed over; a box not ready within Waits.Ready types
//     nothing and fails.
//   - E2. /exit is typed only once the screen has changed to a ready box, a screen other than the
//     one that was there when /clear was typed. A screen that does not change within Waits.Clear
//     fails the end, /exit untyped, the seat left running.
//   - E3. A seat not gone within Waits.Exit of /exit fails the end as still running; its
//     container is not removed under it.
//   - E4. A container still there once the seat is gone is removed, and the end fails unless it
//     is gone afterwards: the job's guarantee is a container that no longer exists.
//   - E5. What cannot be read or typed fails the end, carrying its cause; a cancelled context
//     stops it.
//   - E6. A container name that is empty or not a plain engine name (it could read as an option)
//     and an Ender missing its clock or sleep are refused before anything is typed.
package jobend

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
)

const (
	clearCommand = "/clear"
	exitCommand  = "/exit"
)

// Look is one reading of the seat's pane: the state of its input box and what the screen shows.
type Look struct {
	State screen.State
	Text  string
}

// Pane is the seat's terminal.
type Pane interface {
	Look(ctx context.Context) (Look, error)
	Type(ctx context.Context, line string) error
	// Gone reports whether the seat's session has ended.
	Gone(ctx context.Context) (bool, error)
}

// Engine is the container engine the seat's container lives in.
type Engine interface {
	Exists(ctx context.Context, name string) (bool, error)
	Remove(ctx context.Context, name string) error
}

// Waits are the bounds of an end and the pause between two looks.
type Waits struct {
	Ready, Clear, Exit, Poll time.Duration
}

// Result says what the end did.
type Result struct {
	ScreenChanged    bool
	Exited           bool
	RemovedContainer bool
}

// engineName is what a container engine accepts as a name, which cannot start with a dash.
var engineName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// Ender ends a job seat.
type Ender struct {
	Pane   Pane
	Engine Engine
	Now    func() time.Time
	Sleep  func(time.Duration)
	Waits  Waits
}

// End clears the seat, exits it and confirms its container gone.
func (e *Ender) End(ctx context.Context, container string) (Result, error) {
	var res Result
	if !engineName.MatchString(container) {
		return res, fmt.Errorf("%q is not a container name this end will pass to the engine", container)
	}
	if e.Now == nil || e.Sleep == nil || e.Pane == nil || e.Engine == nil {
		return res, errors.New("the job end is missing its pane, engine, clock or sleep")
	}
	before, err := e.untilReady(ctx)
	if err != nil {
		return res, err
	}
	if err := e.Pane.Type(ctx, clearCommand); err != nil {
		return res, fmt.Errorf("typing /clear into the job seat: %w", err)
	}
	if err := e.untilCleared(ctx, before); err != nil {
		return res, err
	}
	res.ScreenChanged = true
	if err := e.Pane.Type(ctx, exitCommand); err != nil {
		return res, fmt.Errorf("typing /exit into the job seat: %w", err)
	}
	if err := e.untilGone(ctx); err != nil {
		return res, err
	}
	res.Exited = true
	removed, err := e.removeContainer(ctx, container)
	res.RemovedContainer = removed
	return res, err
}

// untilReady waits for a ready, empty box and returns what the screen shows then (E1).
func (e *Ender) untilReady(ctx context.Context) (Look, error) {
	var at Look
	timedOut, err := e.poll(ctx, e.Waits.Ready, func() (bool, error) {
		l, err := e.Pane.Look(ctx)
		if err != nil {
			return false, fmt.Errorf("reading the job seat's screen: %w", err)
		}
		switch l.State {
		case screen.Typed:
			return false, errors.New("the job seat's input box holds unsent text, so /clear was not typed; the seat is still running")
		case screen.Ready:
			at = l
			return true, nil
		case screen.Busy, screen.NotDrawn:
		}
		return false, nil
	})
	if err != nil {
		return at, err
	}
	if timedOut {
		return at, fmt.Errorf("the job seat's input box was not ready within %s, so /clear was not typed; the seat is still running", e.Waits.Ready)
	}
	return at, nil
}

// untilCleared waits for a ready box on a screen other than before (E2).
func (e *Ender) untilCleared(ctx context.Context, before Look) error {
	timedOut, err := e.poll(ctx, e.Waits.Clear, func() (bool, error) {
		l, err := e.Pane.Look(ctx)
		if err != nil {
			return false, fmt.Errorf("reading the job seat's screen: %w", err)
		}
		switch l.State {
		case screen.Ready:
			return l.Text != before.Text, nil
		case screen.Busy, screen.Typed, screen.NotDrawn:
		}
		return false, nil
	})
	if err != nil {
		return err
	}
	if timedOut {
		return fmt.Errorf("the job seat's /clear had not taken effect within %s, so /exit was not typed; the seat is still running", e.Waits.Clear)
	}
	return nil
}

// untilGone waits for the seat's session to end (E3).
func (e *Ender) untilGone(ctx context.Context) error {
	timedOut, err := e.poll(ctx, e.Waits.Exit, func() (bool, error) {
		gone, err := e.Pane.Gone(ctx)
		if err != nil {
			return false, fmt.Errorf("asking whether the job seat has ended: %w", err)
		}
		return gone, nil
	})
	if err != nil {
		return err
	}
	if timedOut {
		return fmt.Errorf("the job seat was still running %s after /exit; its container was left alone", e.Waits.Exit)
	}
	return nil
}

// removeContainer removes a container the seat's end left behind and checks it is gone (E4).
func (e *Ender) removeContainer(ctx context.Context, name string) (bool, error) {
	exists, err := e.Engine.Exists(ctx, name)
	if err != nil {
		return false, fmt.Errorf("asking the engine whether container %s exists: %w", name, err)
	}
	if !exists {
		return false, nil
	}
	if err := e.Engine.Remove(ctx, name); err != nil {
		return false, fmt.Errorf("removing container %s: %w", name, err)
	}
	still, err := e.Engine.Exists(ctx, name)
	if err != nil {
		return true, fmt.Errorf("asking the engine whether container %s is gone: %w", name, err)
	}
	if still {
		return true, fmt.Errorf("container %s is still there after its removal", name)
	}
	return true, nil
}

// poll runs check until it is done or limit has passed, pausing Waits.Poll between tries. It
// returns whether the limit came first; a check that errors, or a cancelled context, ends it.
func (e *Ender) poll(ctx context.Context, limit time.Duration, check func() (bool, error)) (timedOut bool, err error) {
	by := e.Now().Add(limit)
	for {
		if err := ctx.Err(); err != nil {
			return false, fmt.Errorf("ending the job seat stopped: %w", err)
		}
		done, err := check()
		if err != nil {
			return false, err
		}
		if done {
			return false, nil
		}
		if !e.Now().Before(by) {
			return true, nil
		}
		e.Sleep(e.Waits.Poll)
	}
}
