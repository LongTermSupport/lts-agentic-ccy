package ccystart

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/launchpolicy"
)

func TestV2PassesTheLaunchPolicyToTeamchatAndClaude(t *testing.T) {
	f := newFixture(t)
	p := launchpolicy.Policy{Role: "worker", Floor: "opus-5.5", FloorEffort: "medium", Model: "claude-opus-5-5", Effort: "high"}
	if err := launchpolicy.Write(f.paths.TeamchatDesired, p); err != nil {
		t.Fatal(err)
	}
	got := f.goRun(t, v2(envNoSup, "1"), []string{"claude", "--x"})
	want := []string{
		f.paths.TeamchatLink, "run", "--claude", "--kind", "ccy", "--desired", f.paths.TeamchatDesired,
		"--role", "worker", "--floor", "opus-5.5", "--floor-effort", "medium", "--",
		"claude", "--model", "claude-opus-5-5", "--effort", "high", "--x",
	}
	if got.code != 0 || !slices.Equal(got.argv, want) {
		t.Fatalf("got %d %q, want %q\n%s", got.code, got.argv, want, got.stderr)
	}
}

func TestV2RefusesAnUnreadableLaunchPolicy(t *testing.T) {
	f := newFixture(t)
	if err := os.WriteFile(filepath.Join(f.paths.TeamchatDesired, launchpolicy.File), []byte(`{"floor":"opus-5.5"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := f.goRun(t, v2(envNoSup, "1"), []string{"claude"})
	if got.code == 0 || len(got.execs) != 0 {
		t.Fatalf("a launch with a broken policy started: %d %q", got.code, got.argv)
	}
}
