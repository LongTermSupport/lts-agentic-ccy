package launchpolicy_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/launchpolicy"
)

func TestRunFlags(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		p    launchpolicy.Policy
		want []string
	}{
		"none":       {launchpolicy.Policy{}, nil},
		"model only": {launchpolicy.Policy{Model: "claude-opus-5-5", Effort: "high"}, nil},
		"floor": {
			launchpolicy.Policy{Role: "worker", Floor: "opus-5.5", FloorEffort: "medium"},
			[]string{"--role", "worker", "--floor", "opus-5.5", "--floor-effort", "medium"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := c.p.RunFlags(); !slices.Equal(got, c.want) {
				t.Fatalf("RunFlags = %v, want %v", got, c.want)
			}
		})
	}
}

func TestClaudeFlags(t *testing.T) {
	t.Parallel()
	p := launchpolicy.Policy{Model: "claude-opus-5-5", Effort: "high"}
	cases := map[string]struct {
		p    launchpolicy.Policy
		args []string
		want []string
	}{
		"none":             {launchpolicy.Policy{}, []string{"claude", "-p"}, []string{"claude", "-p"}},
		"both":             {p, []string{"claude", "-p"}, []string{"claude", "--model", "claude-opus-5-5", "--effort", "high", "-p"}},
		"model named":      {p, []string{"claude", "--model", "sonnet"}, []string{"claude", "--effort", "high", "--model", "sonnet"}},
		"model named eq":   {p, []string{"claude", "--model=sonnet"}, []string{"claude", "--effort", "high", "--model=sonnet"}},
		"effort named":     {p, []string{"claude", "--effort", "low"}, []string{"claude", "--model", "claude-opus-5-5", "--effort", "low"}},
		"no args":          {p, nil, nil},
		"only the command": {p, []string{"claude"}, []string{"claude", "--model", "claude-opus-5-5", "--effort", "high"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := c.p.ClaudeFlags(c.args); !slices.Equal(got, c.want) {
				t.Fatalf("ClaudeFlags = %v, want %v", got, c.want)
			}
		})
	}
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	want := launchpolicy.Policy{Role: "coordinator", Floor: "opus-5.5", FloorEffort: "high", Model: "claude-opus-5-5", Effort: "max"}
	if err := launchpolicy.Write(dir, want); err != nil {
		t.Fatal(err)
	}
	got, err := launchpolicy.Read(dir)
	if err != nil || got != want {
		t.Fatalf("Read = %v, %v; want %v", got, err, want)
	}
	info, err := os.Stat(filepath.Join(dir, launchpolicy.File))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode = %v, %v; want 0600", info, err)
	}
}

func TestZeroPolicyLeavesNoFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := launchpolicy.Write(dir, launchpolicy.Policy{Role: "worker", Floor: "opus-5.5", FloorEffort: "low"}); err != nil {
		t.Fatal(err)
	}
	if err := launchpolicy.Write(dir, launchpolicy.Policy{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, launchpolicy.File)); !os.IsNotExist(err) {
		t.Fatalf("a zero policy must remove the stale file, stat err = %v", err)
	}
	got, err := launchpolicy.Read(dir)
	if err != nil || got != (launchpolicy.Policy{}) {
		t.Fatalf("Read of no file = %v, %v; want zero", got, err)
	}
}

func TestReadRefuses(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"not json":           `nope`,
		"unknown field":      `{"role":"worker","floor":"opus-5.5","floor_effort":"low","extra":1}`,
		"trailing":           `{} {}`,
		"floor without role": `{"floor":"opus-5.5","floor_effort":"low"}`,
		"role without floor": `{"role":"worker"}`,
		"bad role":           `{"role":"boss","floor":"opus-5.5","floor_effort":"low"}`,
		"option as model":    `{"model":"--dangerous"}`,
		"spaced effort":      `{"model":"m","effort":"very high"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, launchpolicy.File), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := launchpolicy.Read(dir); err == nil {
				t.Fatalf("Read accepted %s", body)
			}
		})
	}
}
