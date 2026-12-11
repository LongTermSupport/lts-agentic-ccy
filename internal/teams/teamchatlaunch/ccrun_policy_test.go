package teamchatlaunch

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/launchpolicy"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// A host seat's teamchat run is given the seat's role and floor, and claude its declared model
// and effort, after claude itself and before what the person typed.
func TestCCRunPassesTheSeatPolicy(t *testing.T) {
	w := newCC(t)
	w.pool("repo.1+site.host")
	w.verbs.Policy = func(context.Context, []Chosen) (launchpolicy.Policy, error) {
		return launchpolicy.Policy{Role: "coordinator", Floor: "opus-5.5", FloorEffort: "high", Model: "claude-opus-5-5", Effort: "max"}, nil
	}
	if code := w.ccRun("cc-s1", "1@alpha", "false", "--resume", "11111111-2222-4333-8444-555555555555"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err)
	}
	args := w.fg.cmds[0].Args
	for _, want := range [][]string{
		{"--kind", "host", "--state"},
		{"--role", "coordinator", "--floor", "opus-5.5", "--floor-effort", "high", "--extra-settings"},
		{"claude", "--model", "claude-opus-5-5", "--effort", "max", "--append-system-prompt", TeamchatPrompt, "--resume"},
	} {
		if !containsRun(args, want) {
			t.Errorf("args %q lack %q", args, want)
		}
	}
}

// A refused start is teamchat's exit 78 reaching the person, and nothing runs again without the
// flags.
func TestCCRunReportsARefusedStartOnce(t *testing.T) {
	w := newCC(t)
	w.pool("repo.1+site.host")
	w.verbs.Policy = func(context.Context, []Chosen) (launchpolicy.Policy, error) {
		return launchpolicy.Policy{Role: "worker", Floor: "opus-5.5", FloorEffort: "high"}, nil
	}
	w.fg.exit = execx.Exit{Code: 78}
	if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitConfig {
		t.Fatalf("exit %d, want %d: %s", code, term.ExitConfig, w.err)
	}
	if len(w.fg.cmds) != 1 || !slices.Contains(w.fg.cmds[0].Args, "--floor") {
		t.Fatalf("started %+v", w.fg.cmds)
	}
}

// A seat policy that refuses ends the launch before anything starts, and says why.
func TestCCRunRefusedByThePolicyStartsNothing(t *testing.T) {
	w := newCC(t)
	w.pool("repo.1+site.host")
	w.verbs.Policy = func(context.Context, []Chosen) (launchpolicy.Policy, error) {
		return launchpolicy.Policy{}, errors.New("the seats differ in floor")
	}
	if code := w.ccRun("cc-s1", "1@alpha", "false"); code == term.ExitOK || len(w.fg.cmds) != 0 {
		t.Fatalf("exit %d, started %+v", code, w.fg.cmds)
	}
	if !strings.Contains(w.err.String(), "the seats differ in floor") {
		t.Errorf("stderr %q", w.err)
	}
}

func containsRun(s, run []string) bool {
	for i := 0; i+len(run) <= len(s); i++ {
		if slices.Equal(s[i:i+len(run)], run) {
			return true
		}
	}
	return false
}
