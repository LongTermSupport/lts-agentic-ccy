package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

// A change that needs a version bump reaches main through diff-mode runs, so a stage that only
// full runs carry never judges it.
func TestTheVersionStageRunsInDiffModeRunsToo(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(reporoot.Dir(t), "qa", "go-qa.toml"))
	if err != nil {
		t.Fatal(err)
	}

	var config struct {
		Stage []map[string]any `toml:"stage"`
	}

	if err = toml.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}

	for _, stage := range config.Stage {
		if stage["name"] != "image-version-bump" {
			continue
		}

		if when, found := stage["when"]; found {
			t.Fatalf("the image-version-bump stage must run in every run, but it says when = %v", when)
		}

		return
	}

	t.Fatal("go-qa.toml holds no image-version-bump stage")
}
