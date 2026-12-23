package sessions

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// envSpy answers every command from the fake and notes whether the environment a real child of
// this process would get for each tmux command holds the passphrase file variable. That
// environment is the process's own, plus the command's Env, minus its Unset: execx.OS does the
// same, so it is what the tmux server, and every pane after it, would inherit.
type envSpy struct {
	inner      execx.Runner
	tmuxRuns   int
	holdingEnv []string
}

func (s *envSpy) Run(ctx context.Context, c execx.Cmd) (execx.Result, error) {
	if c.Name == "tmux" {
		s.tmuxRuns++

		if childEnvironment(c)[unlockFileEnv] {
			s.holdingEnv = append(s.holdingEnv, strings.Join(c.Args, " "))
		}
	}

	return s.inner.Run(ctx, c)
}

// variableName is the name of a NAME=value entry.
func variableName(entry string) string {
	if i := strings.IndexByte(entry, '='); i >= 0 {
		return entry[:i]
	}

	return entry
}

// childEnvironment is the set of variable names a child of this process would hold for c.
func childEnvironment(c execx.Cmd) map[string]bool {
	names := map[string]bool{}

	for _, entry := range os.Environ() {
		names[variableName(entry)] = true
	}

	for _, entry := range c.Env {
		names[variableName(entry)] = true
	}

	for _, name := range c.Unset {
		delete(names, name)
	}

	return names
}

// The suite watched the environment of a real tmux child; here the process's real environment is
// read at every tmux command, with the real Unsetenv wired in, so the variable must be gone from
// the first one.
func TestNoTmuxCommandOfARestoreRunsWithThePassphraseFileInItsEnvironment(t *testing.T) {
	h, file := passphraseHost(t)
	t.Setenv(unlockFileEnv, file)

	getenv := h.app.Getenv
	h.app.Getenv = func(k string) string {
		if k == unlockFileEnv {
			return os.Getenv(k)
		}

		return getenv(k)
	}
	h.app.Unsetenv = func(k string) error {
		delete(h.env, k)

		return os.Unsetenv(k)
	}

	spy := &envSpy{inner: h.fake}
	h.app.Runner = spy
	h.app.Tmux.Runner = spy

	exitCodeIs(t, h.run("restore"), 0, h)

	if spy.tmuxRuns == 0 {
		t.Fatalf("no tmux command was run: %v", h.ran())
	}

	if len(spy.holdingEnv) != 0 {
		t.Fatalf("these tmux commands would have inherited the passphrase file: %q", spy.holdingEnv)
	}

	started := ""

	for _, c := range startedSessions(h) {
		started += strings.Join(c.Args, " ") + "\n"
	}

	if !strings.Contains(started, unlockFileEnv+"="+file) {
		t.Fatalf("the ccy session is still given the path on its own command: %v", h.ran())
	}
}
