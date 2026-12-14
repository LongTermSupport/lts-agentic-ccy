package screenwatch

import (
	"context"
	"errors"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
)

// TmuxScreens reads panes and clients from ccy's tmux server: a container seat's window is a host
// pane there like any other.
type TmuxScreens struct {
	Tmux *tmuxccy.Tmux
}

// Capture is the pane with its escape sequences, which the classifier reads.
func (s TmuxScreens) Capture(ctx context.Context, name string) (string, error) {
	pane, err := s.Tmux.CapturePane(ctx, name, true)
	if errors.Is(err, tmuxccy.ErrSessionGone) {
		return "", ErrGone
	}
	return pane, err
}

// ClientActive is when the most recently active client on the session last did anything, the zero
// time when no client is attached. A session that is gone has no client either.
func (s TmuxScreens) ClientActive(ctx context.Context, name string) (time.Time, error) {
	clients, err := s.Tmux.Clients(ctx, name)
	if errors.Is(err, tmuxccy.ErrSessionGone) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	var newest int64
	for _, c := range clients {
		newest = max(newest, c.Activity)
	}
	if newest == 0 {
		return time.Time{}, nil
	}
	return time.Unix(newest, 0), nil
}
