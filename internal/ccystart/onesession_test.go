package ccystart

import "testing"

// Issue 245: a container seat's Claude is the only one in its run, whatever the image's
// environment was changed to before the launch (a project's ccy.env is sourced after it).
func TestATeamSeatsClaudeIsTheOnlyOneInItsRun(t *testing.T) {
	f := newFixture(t)
	env := v2(envNoSup, "1", "CLAUDE_CODE_DISABLE_AGENT_VIEW", "0", "DISABLE_AUTOUPDATER", "")
	got := f.goRun(t, env, []string{"claude"})
	if got.code != 0 || len(got.execs) != 1 {
		t.Fatalf("got %d\n%s", got.code, got.stderr)
	}
	for _, name := range []string{"CLAUDE_CODE_DISABLE_AGENT_VIEW", "DISABLE_AUTOUPDATER"} {
		if v := childValue(env, got.execs[0], name); v != "1" {
			t.Errorf("the seat's Claude starts with %s=%q, want 1", name, v)
		}
	}
}

// A session with no team has no run to share, and keeps what it inherited.
func TestASessionThatIsNotATeamSeatKeepsItsAgentView(t *testing.T) {
	f := newFixture(t)
	env := with(envNoSup, "1", "CLAUDE_CODE_DISABLE_AGENT_VIEW", "0")
	got := f.goRun(t, env, []string{"claude"})
	if got.code != 0 || len(got.execs) != 1 {
		t.Fatalf("got %d\n%s", got.code, got.stderr)
	}
	if v := childValue(env, got.execs[0], "CLAUDE_CODE_DISABLE_AGENT_VIEW"); v != "0" {
		t.Errorf("a session with no team starts with %q", v)
	}
}
