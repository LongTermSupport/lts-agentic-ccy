package sessions

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
)

// The bounds of what is said of a closed pane's text: its last few lines, each cut short.
const (
	deadPaneLines    = 5
	deadPaneLineRune = 200
	// longestPlainWord is the longest word said as it is: a longer one may be a token's value.
	longestPlainWord = 32
	tokenValuePrefix = "sk-ant-"
	redacted         = "[not shown]"
)

// closeDeadStarts takes out of the live set each session whose tmux session holds only the dead
// pane of a failed start (issue 102): it has no container and no agent, so it is not running,
// and its "did not start" pane would otherwise hold the name against the start for good. The
// session is closed so the start can take the name, after its last lines are said, since they
// are the only record of why the start failed; a dry run says it would. A session with any live
// pane is never in the dead set, and is read again just before it is closed, so one that came
// back to life between the two reads is left alone.
//
// A seat that was quit on purpose and left in a kept pane reads dead too: the restore starts a
// seat whose record says restore, so a person who wants one to stay down forgets it or marks it
// no-restore.
func (r *restoreRun) closeDeadStarts(ctx context.Context) error {
	a := r.app
	dead, err := a.Tmux.DeadSessions(ctx)
	if err != nil {
		a.failErr(err)
		a.fail("the dead panes could not be read, so nothing is restored: a session held by one would be skipped as running.")
		return errReported
	}
	for _, name := range slices.Sorted(maps.Keys(dead)) {
		if !r.live[name] {
			continue
		}
		if r.dryRun {
			delete(r.live, name)
			a.sayf("would close %s: it holds only the dead pane of a start that failed.\n", name)
			continue
		}
		closed, closeErr := a.closeIfStillDead(ctx, name)
		if closeErr != nil {
			a.fail("so nothing is restored: " + name + " would be skipped as running.")
			return closeErr
		}
		if closed {
			delete(r.live, name)
		}
	}
	return nil
}

// closeIfStillDead closes the session when a second read still finds every pane dead, saying its
// last lines first, and reports whether it did. Why it could not is said here; what that stops is
// for the caller to say.
func (a *App) closeIfStillDead(ctx context.Context, name string) (bool, error) {
	again, err := a.Tmux.DeadSessions(ctx)
	if err != nil {
		a.failErr(err)
		a.fail("the dead panes could not be read again before closing " + name + ".")
		return false, errReported
	}
	if !again[name] {
		return false, nil
	}
	text, capErr := a.Tmux.CapturePane(ctx, name, false)
	if capErr != nil {
		a.sayf("note %s: the text of its dead pane could not be read (%v).\n", name, capErr)
	}
	if killErr := a.Tmux.KillSession(ctx, name); killErr != nil && !errors.Is(killErr, tmuxccy.ErrSessionGone) {
		a.failErr(killErr)
		a.fail("the dead pane of " + name + " could not be closed.")
		return false, errReported
	}
	a.sayf("closed %s: it held only the dead pane of a start that failed.\n", name)
	if lines := lastLines(text); lines != "" {
		a.sayf("%s's last lines:\n%s\n", name, lines)
	}
	return true, nil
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
	if len(kept) > deadPaneLines {
		kept = kept[len(kept)-deadPaneLines:]
	}
	for i, line := range kept {
		words := strings.Fields(line)
		for j, w := range words {
			if strings.Contains(w, tokenValuePrefix) || utf8.RuneCountInString(w) > longestPlainWord {
				words[j] = redacted
			}
		}
		line = strings.Join(words, " ")
		if utf8.RuneCountInString(line) > deadPaneLineRune {
			line = string([]rune(line)[:deadPaneLineRune]) + "…"
		}
		kept[i] = "  " + line
	}
	return strings.Join(kept, "\n")
}
