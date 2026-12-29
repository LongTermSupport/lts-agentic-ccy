package containerimages_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/containerimages"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

type versionRun struct {
	stdout, stderr string
	code           term.ExitCode
	commands       int
}

func claudeVersion(t *testing.T, file string, registry execx.Result) versionRun {
	t.Helper()
	home := t.TempDir()
	if file != "" {
		dir := filepath.Join(home, ".config", "claude-yolo")
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "claude-code-version"), []byte(file), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fake := &execx.Fake{}
	fake.On([]string{"curl"}, registry)
	var out, errOut strings.Builder
	code := containerimages.App{Env: containerimages.Env{
		Runner: fake, Home: home, Getenv: func(string) string { return "" }, Stdout: &out, Stderr: &errOut,
	}}.Run(context.Background(), []string{"claude-version"})
	return versionRun{stdout: out.String(), stderr: errOut.String(), code: code, commands: len(fake.Calls())}
}

func TestClaudeVersionIsTheOneTheHostFileNames(t *testing.T) {
	got := claudeVersion(t, "2.1.300\n", execx.Result{ExitCode: 6})
	if got.code != term.ExitOK || got.stdout != "2.1.300\n" || got.commands != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestClaudeVersionAsksTheRegistryForTheLatest(t *testing.T) {
	got := claudeVersion(t, "", execx.Result{Stdout: []byte(`{"version":"2.1.301"}`)})
	if got.code != term.ExitOK || got.stdout != "2.1.301\n" {
		t.Fatalf("%+v", got)
	}
}

func TestClaudeVersionFailsByNameWithNothingOnStdout(t *testing.T) {
	for name, c := range map[string]struct {
		file     string
		registry execx.Result
		says     string
	}{
		"registry unreachable": {"", execx.Result{ExitCode: 6, Stderr: []byte("curl: (6) Could not resolve host")}, "resolve host"},
		"a bad version file":   {"stable\n", execx.Result{}, "claude-code-version"},
	} {
		got := claudeVersion(t, c.file, c.registry)
		if got.code != term.ExitFailure || got.stdout != "" || !strings.Contains(got.stderr, c.says) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
