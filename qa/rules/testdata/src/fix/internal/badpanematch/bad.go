// Package badpanematch matches a captured pane's text outside internal/screen, naming one screen at a time.
package badpanematch

import (
	"context"
	"regexp"
	"strings"
)

// Tmux stands for the owner's runner.
type Tmux struct{}

// CapturePane is the visible text of the session's pane.
func (t *Tmux) CapturePane(_ context.Context, _ string, _ bool) (string, error) { return "", nil }

// Screens stands for a reader of a pane that names its read Capture.
type Screens struct{}

// Capture is the visible text of the session's pane.
func (s Screens) Capture(_ context.Context, _ string) (string, error) { return "", nil }

var dialog = regexp.MustCompile(`Do you want`)

func captured(ctx context.Context, s Screens) (bool, error) {
	pane, err := s.Capture(ctx, "s")
	return strings.Contains(pane, "Esc to cancel"), err // want `a pane's text is matched outside internal/screen`
}

func contains(ctx context.Context, t *Tmux) (bool, error) {
	pane, err := t.CapturePane(ctx, "s", false)
	return strings.Contains(pane, "Esc to cancel"), err // want `a pane's text is matched outside internal/screen`
}

func prefix(ctx context.Context, t *Tmux) (bool, error) {
	pane, err := t.CapturePane(ctx, "s", true)
	return strings.HasPrefix(pane, "Resume"), err // want `a pane's text is matched outside internal/screen`
}

func regex(ctx context.Context, t *Tmux) (bool, error) {
	pane, err := t.CapturePane(ctx, "s", true)
	return dialog.MatchString(pane), err // want `a pane's text is matched outside internal/screen`
}

func reassigned(ctx context.Context, t *Tmux) (bool, error) {
	var pane string
	var err error
	pane, err = t.CapturePane(ctx, "s", true)
	return strings.Contains(pane, "limit"), err // want `a pane's text is matched outside internal/screen`
}
