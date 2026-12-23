package badpanematch

import (
	"context"
	"strings"

	"fix/internal/screen"
)

// classified asks the one reader which screen it is, never what the text says.
func classified(ctx context.Context, t *Tmux) (bool, error) {
	pane, err := t.CapturePane(ctx, "s", true)
	return screen.ClaudeState(pane) == screen.Ready, err
}

// unrelated matches text that never came from a pane.
func unrelated(name string) bool {
	return strings.HasPrefix(name, "ccy-")
}

// forwarded hands the pane on without reading it.
func forwarded(ctx context.Context, t *Tmux) (string, error) {
	return t.CapturePane(ctx, "s", false)
}
