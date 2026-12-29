package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

func TestEveryMissingToolIsNamedAtOnce(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	var stderr strings.Builder

	if code := run(nil, &stderr); code != exitMissing {
		t.Fatalf("exit %d, want %d", code, exitMissing)
	}

	for _, tool := range required {
		if !strings.Contains(stderr.String(), tool) {
			t.Errorf("the message does not name %s: %s", tool, stderr.String())
		}
	}
}

func TestEveryToolOnPathPasses(t *testing.T) {
	dir := t.TempDir()

	for _, tool := range required {
		if err := os.WriteFile(filepath.Join(dir, tool), []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("PATH", dir)

	var stderr strings.Builder

	if code := run(nil, &stderr); code != exitOK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
}

func TestAnArgumentIsRefused(t *testing.T) {
	var stderr strings.Builder

	if code := run([]string{"extra"}, &stderr); code != exitCannotRun {
		t.Fatalf("exit %d, want %d", code, exitCannotRun)
	}
}

func read(t *testing.T, parts ...string) []byte {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join(append([]string{reporoot.Dir(t)}, parts...)...))
	if err != nil {
		t.Fatal(err)
	}

	return raw
}

// CI is where the tools are declared to be installed; python3 comes from its setup-python input.
func TestTheGateRequiresWhatCIInstalls(t *testing.T) {
	want := []string{"python3"}

	for line := range strings.Lines(string(read(t, ".github", "workflows", "ci.yml"))) {
		if value, found := strings.CutPrefix(strings.TrimSpace(line), "apt-packages:"); found {
			want = append(want, strings.Fields(strings.Trim(strings.TrimSpace(value), `"`))...)
		}
	}

	got := slices.Clone(required)

	slices.Sort(got)
	slices.Sort(want)

	if !slices.Equal(got, want) {
		t.Fatalf("the gate requires %v and CI installs %v", got, want)
	}
}

// Detectors run before the runners, and a failed detector stops the run before the tests.
func TestTheToolStageRunsBeforeTheTests(t *testing.T) {
	var config struct {
		Stage []map[string]any `toml:"stage"`
	}

	if err := toml.Unmarshal(read(t, "qa", "go-qa.toml"), &config); err != nil {
		t.Fatal(err)
	}

	for _, stage := range config.Stage {
		if stage["name"] != "test-tools" {
			continue
		}

		if stage["phase"] != "detectors" {
			t.Fatalf("the test-tools stage is in phase %v", stage["phase"])
		}

		if when, found := stage["when"]; found {
			t.Fatalf("the test-tools stage must run in every run, but it says when = %v", when)
		}

		return
	}

	t.Fatal("go-qa.toml holds no test-tools stage")
}
