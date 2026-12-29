package ccylaunch

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
)

// The host launcher runs under set -e, so a bare `claude update` that cannot reach the npm registry
// ends the start with exit 1 (issue 221): four seats of one batch of parallel starts never started.
// The self-update is a convenience; the launcher says it failed, with the version it carries on
// with, and goes on. Every call of it is the negated condition of an if, which set -e does not act
// on and which runs the fallback on the failure.
func TestAFailedSelfUpdateOfTheHostLauncherDoesNotEndTheStart(t *testing.T) {
	t.Parallel()

	text := fileText(t, filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-code", "cc"))

	calls := 0

	for i, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "echo ") || !strings.Contains(trimmed, "claude update") {
			continue
		}

		calls++

		if !strings.HasPrefix(trimmed, "if ! claude update; then") {
			t.Errorf("cc line %d runs the self-update where its failure ends the start, or where only its success is handled: %q", i+1, trimmed)
		}
	}

	if calls == 0 {
		t.Fatal("cc no longer runs claude update: this test guards a call that is gone")
	}

	if !strings.Contains(text, "continuing on the installed version") {
		t.Error("cc does not say, when the self-update fails, that it carries on with the installed version")
	}
}
