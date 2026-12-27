// Package heldsession closes a tmux session that is over: every pane of it is the dead or held
// pane of a start that failed (issue 102), so it has no container and no agent.
package heldsession

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
)

// The bounds of what is said of a closed pane's text: its last few lines, each cut short.
const (
	keptLines = 5
	lineRunes = 200
	// longestPlainWord is the longest word said as it is: a longer one may be a token's value.
	longestPlainWord = 32
	tokenValuePrefix = "sk-ant-"
	redacted         = "[not shown]"
)

// Which step of Close failed.
var (
	ErrRead  = errors.New("the dead panes could not be read")
	ErrClose = errors.New("the held session could not be closed")
)

// Server is ccy's tmux server, as closing a held session asks it.
type Server interface {
	DeadSessions(ctx context.Context) (map[string]bool, error)
	CapturePane(ctx context.Context, name string, escapes bool) (string, error)
	KillSession(ctx context.Context, name string) error
}

// Closed is what Close did: whether it closed the session, the pane's last lines, which are the
// only record of why the start failed, and why they could not be read.
type Closed struct {
	Closed     bool
	Lines      string
	CaptureErr error
}

// StateWord is what a list says of a session: one that holds only the dead pane of a failed
// start is "not started", never "detached" (issue 102).
func StateWord(held, elsewhere bool) string {
	switch {
	case held:
		return "not started"
	case elsewhere:
		return "open elsewhere"
	}
	return "detached"
}

// Close closes name when the server, asked now, still finds every pane of it over, so that one
// which came back to life since the caller looked is left alone.
func Close(ctx context.Context, server Server, name string) (Closed, error) {
	over, err := server.DeadSessions(ctx)
	if err != nil {
		return Closed{}, fmt.Errorf("%w: %w", ErrRead, err)
	}
	if !over[name] {
		return Closed{}, nil
	}
	text, captureErr := server.CapturePane(ctx, name, false)
	if err := server.KillSession(ctx, name); err != nil && !errors.Is(err, tmuxccy.ErrSessionGone) {
		return Closed{}, fmt.Errorf("%w: %w", ErrClose, err)
	}
	closed := Closed{Closed: true, CaptureErr: captureErr}
	if captureErr == nil {
		closed.Lines = lastLines(text)
	}
	return closed, nil
}

// lastLines is the last few non-empty lines of a pane's text, each cut short, with any word that
// is, or may hold, a token's value not shown.
func lastLines(text string) string {
	var kept []string
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) != "" {
			kept = append(kept, strings.TrimSpace(line))
		}
	}
	if len(kept) > keptLines {
		kept = kept[len(kept)-keptLines:]
	}
	for i, line := range kept {
		words := strings.Fields(line)
		for j, w := range words {
			if strings.Contains(w, tokenValuePrefix) || utf8.RuneCountInString(w) > longestPlainWord {
				words[j] = redacted
			}
		}
		line = strings.Join(words, " ")
		if utf8.RuneCountInString(line) > lineRunes {
			line = string([]rune(line)[:lineRunes]) + "…"
		}
		kept[i] = "  " + line
	}
	return strings.Join(kept, "\n")
}
