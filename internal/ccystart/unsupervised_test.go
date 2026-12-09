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

// Issue lts-agentic-ccy#63: the refusal of a wrapper whose supervisor is not there names where
// the wrapper came from. The launcher's own --supervise wrapper is fixed by dropping the flag; a
// wrapper the operator set in CCY_CLAUDE_WRAPPER (or ccy.env) is fixed there, and dropping
// --supervise, which was never given, would send them the wrong way.
func TestAWrapperFromTheEnvironmentWithNoSupervisorIsRefusedNamingItsSource(t *testing.T) {
	f := noSupervisor(t)
	own := filepath.Join(f.dir, "elsewhere", "claude-supervise.py")
	got := f.goRun(t, v2(envWrapperVar, "python3 "+own+" --"), []string{"claude"})

	if got.code != int(term.ExitFailure) || got.argv != nil {
		t.Fatalf("not refused: %+v", got)
	}

	for _, says := range []string{envWrapperVar, own, "ccy.env"} {
		if !strings.Contains(got.stderr, says) {
			t.Errorf("stderr %q does not say %q", got.stderr, says)
		}
	}

	if strings.Contains(got.stderr, "launch without --supervise") {
		t.Errorf("stderr %q sends the person to a flag they did not give", got.stderr)
	}
}

func TestTheSuperviseWrapperWithNoSupervisorIsRefusedAdvisingDroppingTheFlag(t *testing.T) {
	f := noSupervisor(t)
	own := "python3 " + f.paths.DefaultSupervisor + " --arm --"
	got := f.goRun(t, v2(envWrapperVar, own), []string{"claude"})

	if got.code != int(term.ExitFailure) || got.argv != nil {
		t.Fatalf("not refused: %+v", got)
	}

	if !strings.Contains(got.stderr, "launch without --supervise") {
		t.Errorf("stderr %q does not advise dropping --supervise", got.stderr)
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
