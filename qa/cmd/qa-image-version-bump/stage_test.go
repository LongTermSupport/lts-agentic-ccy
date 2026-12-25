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

		if strings.Contains(stage, "\nwhen = \"full\"\n") {
			t.Fatal("the image-version-bump stage is left out of diff-mode runs (when = \"full\")")
		}

		return
	}

	t.Fatal("go-qa.toml holds no image-version-bump stage")
}
