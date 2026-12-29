package tmuxccy

import (
	"context"
	"fmt"
)

// SetTitle names the session's window title and has tmux give that name to the terminal. The
// session keeps its own name, which is its id.
func (t *Tmux) SetTitle(ctx context.Context, name, title string) error {
	for _, command := range [][]string{
		{"rename-window", "-t", paneTarget(name), "--", title},
		{"set-option", "-t", paneTarget(name), "set-titles", "on"},
		{"set-option", "-t", paneTarget(name), "set-titles-string", "#{window_name}"},
	} {
		if _, err := t.Run(ctx, command...); err != nil {
			if goneAnswer(err, sessionGone) {
				return ErrSessionGone
			}
			return fmt.Errorf("could not title '%s': %s", name, reason(err))
		}
	}
	return nil
}
