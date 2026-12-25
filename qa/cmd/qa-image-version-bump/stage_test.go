package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

// A change that needs a version bump reaches main through diff-mode runs, so a stage that only
// full runs carry never judges it.
func TestTheVersionStageRunsInDiffModeRunsToo(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(reporoot.Dir(t), "qa", "go-qa.toml"))
	if err != nil {
		t.Fatal(err)
	}

	for _, stage := range strings.Split(string(raw), "[[stage]]") {
		if !strings.Contains(stage, "\nname = \"image-version-bump\"\n") {
			continue
		}

		for _, line := range strings.Split(stage, "\n") {
			if key, _, found := strings.Cut(line, "="); found && strings.TrimSpace(key) == "when" {
				t.Fatalf("the image-version-bump stage must run in every run, but it says: %s", line)
			}
		}

		return
	}

	t.Fatal("go-qa.toml holds no image-version-bump stage")
}
