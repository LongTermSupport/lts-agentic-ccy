package tmuxccy

import (
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
)

// Pane is one pane of a session: the session it is in and the pid of the process it runs.
type Pane struct {
	Session string
	PID     int
}

// Panes is every pane of every session on the server, in tmux's order. No server yet is the
// normal first-run state and an empty list; any other failure is real.
func (t *Tmux) Panes(ctx context.Context) ([]Pane, error) {
	res, err := t.Run(ctx, "list-panes", "-a", "-F", "#{session_name}:#{pane_pid}")
	if err != nil {
		if goneAnswer(err, serverGone) {
			return nil, nil
		}
		return nil, fmt.Errorf("tmux list-panes failed: %w", err)
	}
	var panes []Pane
	for line := range strings.SplitSeq(string(res.Stdout), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		// A name holds no ':'.
		name, number, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("tmux list-panes: unreadable line %q", line)
		}
		pid, convErr := strconv.Atoi(number)
		if convErr != nil {
			return nil, fmt.Errorf("tmux list-panes: pid in %q: %w", line, convErr)
		}
		panes = append(panes, Pane{Session: name, PID: pid})
	}
	return panes, nil
}

// DeadSessions are the sessions every one of whose panes is over: its process has exited, or its
// launcher has returned and the wrapper holds it for a person to read, which it says with
// screen.EndedOption (issue 102). Such a session holds no container and no agent, so it is not
// running; a session with any pane that is not over is never in the set. No server yet is an
// empty set.
func (t *Tmux) DeadSessions(ctx context.Context) (map[string]bool, error) {
	res, err := t.Run(ctx, "list-panes", "-a", "-F", "#{session_name}:#{?#{||:#{pane_dead},#{"+screen.EndedOption+"}},1,0}")
	if err != nil {
		if goneAnswer(err, serverGone) {
			return map[string]bool{}, nil
		}
		return nil, fmt.Errorf("tmux list-panes failed: %w", err)
	}
	dead := map[string]bool{}
	alive := map[string]bool{}
	for line := range strings.SplitSeq(string(res.Stdout), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		name, flag, ok := strings.Cut(line, ":")
		if !ok {
			return nil, fmt.Errorf("tmux list-panes: unreadable line %q", line)
		}
		switch flag {
		case "1":
			dead[name] = true
		case "0":
			alive[name] = true
		default:
			return nil, fmt.Errorf("tmux list-panes: pane_dead in %q is not 0 or 1", line)
		}
	}
	for name := range alive {
		delete(dead, name)
	}
	return dead, nil
}

// Running is the listed sessions that are not over (DeadSessions). Either question failing is an
// error, so a caller that protects what runs protects it when it cannot tell.
func (t *Tmux) Running(ctx context.Context) ([]Session, error) {
	sessions, err := t.List(ctx)
	if err != nil {
		return nil, err
	}
	dead, err := t.DeadSessions(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(sessions, func(s Session) bool { return dead[s.Name] }), nil
}

// paneTarget is the target of a pane command on a session. The trailing colon is required: real
// tmux refuses the bare =name form for pane commands ("can't find pane").
func paneTarget(name string) string { return "=" + name + ":" }

// CapturePane is the visible text of the session's pane, with its escape sequences when
// escapes is set (capture-pane -e).
func (t *Tmux) CapturePane(ctx context.Context, name string, escapes bool) (string, error) {
	args := []string{"capture-pane", "-p"}
	if escapes {
		args = append(args, "-e")
	}
	res, err := t.Run(ctx, append(args, "-t", paneTarget(name))...)
	if goneAnswer(err, paneGone) {
		return "", &goneError{msg: "the screen of " + name + " could not be read: " + reason(err)}
	}
	if err != nil {
		return "", fmt.Errorf("the screen of %s could not be read: %s", name, reason(err))
	}
	return string(res.Stdout), nil
}

// SendKeys types text into the session's pane literally (send-keys -l).
func (t *Tmux) SendKeys(ctx context.Context, name, text string) error {
	if _, err := t.Run(ctx, "send-keys", "-t", paneTarget(name), "-l", text); err != nil {
		return fmt.Errorf("typing into %s failed: %s", name, reason(err))
	}
	return nil
}

// SendEnter presses Enter in the session's pane.
func (t *Tmux) SendEnter(ctx context.Context, name string) error {
	if _, err := t.Run(ctx, "send-keys", "-t", paneTarget(name), "Enter"); err != nil {
		return fmt.Errorf("pressing Enter in %s failed: %s", name, reason(err))
	}
	return nil
}

// KillSession ends the session and everything running in it. A session that is already gone is
// ErrSessionGone, so a caller can treat it as ended rather than as a failure.
func (t *Tmux) KillSession(ctx context.Context, name string) error {
	_, err := t.Run(ctx, "kill-session", "-t", "="+name)
	if err == nil {
		return nil
	}
	if goneAnswer(err, sessionGone) {
		return ErrSessionGone
	}
	return fmt.Errorf("could not end '%s': %w", name, err)
}

// reason is what a refused tmux command said, or the error itself when it said nothing.
func reason(err error) string {
	if msg := stderrOf(err); msg != "" {
		return msg
	}
	return err.Error()
}

func (t *Tmux) socket() string {
	if t.Socket == "" {
		return Socket
	}
	return t.Socket
}

func (t *Tmux) now() time.Time {
	if t.Now == nil {
		return time.Now()
	}
	return t.Now()
}

func (t *Tmux) pause(d time.Duration) {
	if t.Sleep == nil {
		time.Sleep(d)
		return
	}
	t.Sleep(d)
}

// requireTool is nil when the tool is on PATH.
func (t *Tmux) requireTool(name string) error {
	look := exec.LookPath
	if t.LookPath != nil {
		look = t.LookPath
	}
	if _, err := look(name); err != nil {
		return fmt.Errorf("find %s: %w", name, err)
	}
	return nil
}
