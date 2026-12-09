package ccystart

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Issue lts-agentic-ccy#124: a team seat in a project that ships no supervisor used to start
// with a notice and nothing acting on the daemon's compact signals. It is refused now, naming the
// way on and the one explicit way out; a plain launch keeps its notice.

func noSupervisor(t *testing.T) fixture {
	t.Helper()

	f := newFixture(t)
	f.paths.DefaultSupervisor = filepath.Join(f.dir, "nowhere", "claude-supervise.py")

	return f
}

func TestATeamSeatWithNoSupervisorIsRefusedNamingTheFix(t *testing.T) {
	f := noSupervisor(t)
	got := f.goRun(t, v2(), []string{"claude"})

	if got.code != int(term.ExitFailure) || got.argv != nil {
		t.Fatalf("not refused: %+v", got)
	}

	for _, says := range []string{"ccy.deploy_supervisor: true", "CCY_NO_SUPERVISOR=1", f.paths.DefaultSupervisor} {
		if !strings.Contains(got.stderr, says) {
			t.Errorf("stderr %q does not say %q", got.stderr, says)
		}
	}
}

func TestATeamSeatThatAsksToRunUnsupervisedRunsAndSaysItWasAskedFor(t *testing.T) {
	f := noSupervisor(t)
	got := f.goRun(t, v2(envNoSup, "1"), []string{"claude"})

	if got.code != 0 || got.argv == nil {
		t.Fatalf("a seat that asked to run unsupervised did not run: %+v", got)
	}

	if !strings.Contains(got.stderr, "Supervisor: off (CCY_NO_SUPERVISOR=1, asked for)") {
		t.Errorf("stderr %q does not say the supervisor was switched off on request", got.stderr)
	}
}

func TestAPlainLaunchWithNoSupervisorKeepsItsNotice(t *testing.T) {
	f := noSupervisor(t)
	got := f.goRun(t, with(), []string{"claude"})

	if got.code != 0 || got.argv == nil {
		t.Fatalf("a plain launch was refused: %+v", got)
	}

	if !strings.Contains(got.stderr, "UNGUARDED") {
		t.Errorf("stderr %q has no notice", got.stderr)
	}
}
