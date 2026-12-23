package teamchatlaunch

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/onesession"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// extraWith is the extra settings file as cc-run writes it around settings.
func extraWith(t *testing.T, settings string) []string {
	t.Helper()
	out, err := onesession.Settings([]byte(settings))
	if err != nil {
		t.Fatal(err)
	}
	return []string{string(out) + "|"}
}

// Issue 245: a host seat's Claude is the only one in its run, however cc was started. A restore
// starts `cc --teams <seat> --resume <id>` in ccy's tmux server, whose environment is not the
// person's, so the run carries the two variables itself.
func TestCCRunKeepsTheSeatsClaudeTheOnlyOneInItsRun(t *testing.T) {
	for name, c := range map[string]struct {
		inherited, claude []string
	}{
		"started by a person under other settings": {inherited: []string{"CLAUDE_CODE_DISABLE_AGENT_VIEW=0", "DISABLE_AUTOUPDATER="}},
		"restored, inheriting nothing":             {claude: []string{"--resume", "0f9c2a1e-5b7d-4c3a-9e8f-1a2b3c4d5e6f"}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newCC(t)
			w.pool("repo.1+site.host")
			args := slices.Concat([]string{"cc-run", w.tmp, w.checkout, "cc-s1", "4242", "1@alpha", "false", "--"}, c.claude)
			if code := w.verbs.Run(t.Context(), args); code != term.ExitOK {
				t.Fatalf("exit %d: %s", code, w.err)
			}
			// A project's settings env block is written over the environment; this outranks it.
			if len(w.fg.extra) != 1 || !strings.Contains(w.fg.extra[0], `"CLAUDE_CODE_DISABLE_AGENT_VIEW":"1"`) {
				t.Errorf("extra settings %q", w.fg.extra)
			}
			run := w.fg.cmds[0]
			child := execx.ChildEnv(c.inherited, run.Env, run.Unset)
			for _, want := range []string{"CLAUDE_CODE_DISABLE_AGENT_VIEW=1", "DISABLE_AUTOUPDATER=1"} {
				if !slices.Contains(child, want) {
					t.Errorf("the seat's run starts without %s: %q", want, child)
				}
			}
		})
	}
}
