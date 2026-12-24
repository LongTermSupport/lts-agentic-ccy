package tmuxccy_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
)

// SetTitle names the session's window and has tmux put that name in the terminal's title; a gone
// session is told apart. Proved on a real server, which is what reads the targets.
func TestARealServerTakesASessionsTitle(t *testing.T) {
	tm := realServer(t)
	ctx := context.Background()
	startSession(t, tm, "titled", t.TempDir())

	if err := tm.SetTitle(ctx, "titled", "Night Scribe_2, -x"); err != nil {
		t.Fatal(err)
	}
	out, err := tm.Run(ctx, "display-message", "-p", "-t", "=titled:", "#{window_name}|#{set-titles}|#{set-titles-string}|#{automatic-rename}")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out.Stdout)); got != "Night Scribe_2, -x|1|#{window_name}|0" {
		t.Fatalf("got %q", got)
	}
	if err = tm.SetTitle(ctx, "beta", "x"); !errors.Is(err, tmuxccy.ErrSessionGone) {
		t.Fatalf("a gone session: %v", err)
	}
}
