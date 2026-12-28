package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

// A gate no stage runs judges nothing, and a change to a bash file reaches main through diff-mode
// runs, so the stage is in every run.
func TestTheBashLimitsStageRunsInEveryRun(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(reporoot.Dir(t), "qa", "go-qa.toml"))
	if err != nil {
		t.Fatal(err)
	}

	var config struct {
		Stage []struct {
			Name    string   `toml:"name"`
			When    string   `toml:"when"`
			Command []string `toml:"command"`
		} `toml:"stage"`
	}

	if err = toml.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}

	for _, stage := range config.Stage {
		if stage.Name != "project-bash-limits" {
			continue
		}

		if stage.When != "" {
			t.Fatalf("the project-bash-limits stage must run in every run, but it says when = %q",
				stage.When)
		}

		command := strings.Join(stage.Command, " ")
		for _, want := range []string{"./cmd/qa-bash-limits", "--base origin/main"} {
			if !strings.Contains(command, want) {
				t.Errorf("the bash-limits stage's command does not hold %q: %s", want, command)
			}
		}

		return
	}

	t.Fatal("go-qa.toml holds no project-bash-limits stage")
}
