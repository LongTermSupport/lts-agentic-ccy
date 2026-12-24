package teams

import (
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamtest"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Plan 00282, the v1 deactivation: each ccy-teams verb that would create, start or join an
// agent-bus (v1) team refuses with 78, naming the teamchat route, and runs nothing.
func TestTheV1VerbsThatCreateStartOrJoinAreRefused(t *testing.T) {
	for _, args := range [][]string{
		{"apply", "alpha"},
		{"apply", "--all"},
		{"restore", "alpha"},
		{"lxc-add", "alpha"},
	} {
		h := newHarness(t)
		h.WriteHostVars(t, teamtest.HostVarsAlpha)
		code := h.app.Run(args)
		if code != term.ExitConfig {
			t.Errorf("%q: exit %d: %s", args, code, h.ErrOut.String())
		}
		for _, want := range []string{"agent-bus (v1) teams are deactivated", "ccy-teams create", "ccy-teams remove"} {
			if !strings.Contains(h.ErrOut.String(), want) {
				t.Errorf("%q: stderr lacks %q: %s", args, want, h.ErrOut.String())
			}
		}
		for _, c := range h.Fake.Calls() {
			if strings.Contains(c.Name, "play") || strings.Contains(c.Name, "ansible") || strings.Contains(strings.Join(c.Args, " "), "declare.py") {
				t.Errorf("%q ran %s %q", args, c.Name, c.Args)
			}
		}
	}
}

// A bare lxc-add names no team, so it is a usage error (64), never the v1 refusal.
func TestBareLxcAddIsAUsageErrorNotTheV1Refusal(t *testing.T) {
	for _, args := range [][]string{{"lxc-add"}, {"lxc-add", "--all"}} {
		h := newHarness(t)
		if code := h.app.Run(args); code != term.ExitUsage {
			t.Errorf("%q: exit %d: %s", args, code, h.ErrOut.String())
		}
		if strings.Contains(h.ErrOut.String(), "deactivated") {
			t.Errorf("%q: a usage error is not the v1 refusal: %s", args, h.ErrOut.String())
		}
	}
}

// The production wiring sets both V1Deactivated switches: every hot and chooser test sets the
// field by hand, so only Wire itself shows `session add`/`move` and `cc --bus` are refused.
func TestWireSetsTheV1DeactivatedSwitches(t *testing.T) {
	h := newHarness(t)
	if h.app.Session == nil || !h.app.Session.V1Deactivated {
		t.Error("Wire left the hot-control V1Deactivated switch off")
	}
	if h.app.Chooser == nil || !h.app.Chooser.V1Deactivated {
		t.Error("Wire left the chooser V1Deactivated switch off")
	}
	if h.app.Restart == nil || !h.app.Restart.V1Deactivated {
		t.Error("Wire left the restart V1Deactivated switch off")
	}
}

// A restart of a v1 team ends its sessions and starts them again, and the start is the launch
// this release refuses, so a running session would end and not come back (go-qa-ci review of
// 0.1.22). The refusal comes before it plans or asks, with or without --yes.
func TestRestartOfAV1TeamIsRefusedBeforeItAsksOrActs(t *testing.T) {
	for _, args := range [][]string{{"restart", "alpha"}, {"restart", "--yes", "alpha"}} {
		h := world(t)

		if code := h.app.Run(args); code != term.ExitConfig {
			t.Errorf("%q: exit %d: %s", args, code, h.ErrOut.String())
		}

		for _, want := range []string{"agent-bus (v1) teams are deactivated", "ccy-teams create", "ccy-teams remove"} {
			if !strings.Contains(h.ErrOut.String(), want) {
				t.Errorf("%q: stderr lacks %q: %s", args, want, h.ErrOut.String())
			}
		}

		for _, c := range h.Fake.Calls() {
			changes := strings.Contains(strings.Join(c.Args, " "), "kill-session") ||
				strings.Contains(strings.Join(c.Args, " "), "send-keys") ||
				strings.Contains(strings.Join(c.Args, " "), "new-session")
			if c.Name == "tmux" && changes {
				t.Errorf("%q touched a session: %s %q", args, c.Name, c.Args)
			}
		}
	}
}

// shutdown and wind-down take sessions down and stay for a v1 team, as the deactivated package
// says: with no team named they are the usual usage error, never the v1 refusal.
func TestShutdownAndWindDownStayForAV1Team(t *testing.T) {
	for _, args := range [][]string{{"shutdown"}, {"wind-down"}, {"shutdown", "--yes", "alpha"}, {"wind-down", "--yes", "alpha"}} {
		h := world(t)
		h.app.Run(args)

		if strings.Contains(h.ErrOut.String(), "deactivated") {
			t.Errorf("%q: a verb that takes sessions down is not refused as v1: %s", args, h.ErrOut.String())
		}
	}
}

// The one v1 verb left: remove still reaches the v1 take-down for a v1 team (its own refusal of
// a missing host_vars shows it ran), as does backup, which remove offers first.
func TestRemoveAndBackupStillTakeAV1TeamDown(t *testing.T) {
	for _, sub := range []string{"remove", "backup"} {
		h := newHarness(t)
		code := h.app.Run([]string{sub})
		if code != term.ExitUsage || strings.Contains(h.ErrOut.String(), "deactivated") {
			t.Errorf("%s: exit %d: %s", sub, code, h.ErrOut.String())
		}
	}
	h := newHarness(t)
	if err := os.Remove(h.Host.HostVars); err != nil {
		t.Fatal(err)
	}
	if code := h.app.Run([]string{"remove", "alpha"}); code != term.ExitFailure || !strings.Contains(h.ErrOut.String(), "localhost.yml does not exist") ||
		strings.Contains(h.ErrOut.String(), "deactivated") {
		t.Fatalf("exit %d: %s", code, h.ErrOut.String())
	}
}
