package sessions

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// heldPanes is what a held session's pane shows, by why its launcher ended.
func heldPanes() map[string]string {
	return map[string]string{
		"a failed start":     "\nccy exited with status 1. " + screen.EndedText + "\n",
		"an unattended stop": "\nccy " + screen.UnattendedStopText + " " + screen.EndedText + "\n",
	}
}

// heldOnly is a host whose one session, recorded, is held and shows pane, with the real closer.
func heldOnly(t *testing.T, pane string) *harness {
	t.Helper()
	h := newHarness(t)
	h.app.Warning = quietWarning{}
	h.write("ccy-a/.git/HEAD", "ref: refs/heads/main\n")
	writeRestartRecord(t, h, "ccy-a", h.root+"/ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	h.tmuxOut("capture-pane", pane)
	h.deadPanes = "ccy-a 1\n"
	return h
}

// A wind-down of a held session types nothing, lists nothing and exits 0.
func TestWindDownWithAHeldPaneHasNoLiveSession(t *testing.T) {
	for why, pane := range heldPanes() {
		t.Run(why, func(t *testing.T) {
			h := heldOnly(t, pane)
			exitCodeIs(t, h.run("wind-down"), term.ExitOK, h)
			if h.stdout() != "" {
				t.Errorf("stdout %q", h.stdout())
			}
			contains(t, "said", h.stderr(), "No live session to wind down")
			if h.count("tmux -L ccy send-keys") != 0 || h.count("tmux -L ccy kill-session") != 0 {
				t.Errorf("ran %v", h.ran())
			}
		})
	}
}

// A restart of the machine plans nothing for a held session.
func TestRestartVMWithAHeldPaneHasNoSession(t *testing.T) {
	for why, pane := range heldPanes() {
		t.Run(why, func(t *testing.T) {
			h := heldOnly(t, pane)
			exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitOK, h)
			contains(t, "said", h.stdout()+h.stderr(), "No session to restart")
			lacks(t, "no blocker", h.stdout(), "BLOCKED")
			if h.count("tmux -L ccy send-keys") != 0 || h.count("tmux -L ccy kill-session") != 0 {
				t.Errorf("ran %v", h.ran())
			}
		})
	}
}
