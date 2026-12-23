// Package gatetimeout holds every go test a gate stage runs to the gate's own timeout.
package gatetimeout

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

// goTest is a go test command in a stage's command line or script, -C included.
var goTest = regexp.MustCompile(`\bgo (-C \S+ )?test\b`)

// untimed is each go test of config that does not pass [test] timeout, as "stage: command". A
// stage runs outside the test stage, so without the flag go test stops it at ten minutes.
func untimed(config []byte) ([]string, error) {
	var parsed struct {
		Test struct {
			Timeout string `toml:"timeout"`
		} `toml:"test"`
		Stage []struct {
			Name    string   `toml:"name"`
			Command []string `toml:"command"`
		} `toml:"stage"`
	}
	if err := toml.Unmarshal(config, &parsed); err != nil {
		return nil, fmt.Errorf("go-qa.toml: %w", err)
	}
	if parsed.Test.Timeout == "" {
		return nil, fmt.Errorf("go-qa.toml: no [test] timeout")
	}
	flag := " -timeout=" + parsed.Test.Timeout + " "
	var found []string
	for _, stage := range parsed.Stage {
		// A script holds its commands a line each; an argument list is one command.
		lines := []string{strings.Join(stage.Command, " ")}
		if len(stage.Command) > 0 && strings.Contains(stage.Command[len(stage.Command)-1], "\n") {
			lines = strings.Split(stage.Command[len(stage.Command)-1], "\n")
		}
		for _, line := range lines {
			if goTest.MatchString(line) && !strings.Contains(line+" ", flag) {
				found = append(found, stage.Name+": "+strings.TrimSpace(line))
			}
		}
	}
	return found, nil
}

func TestOnlyAGoTestWithoutTheGatesTimeoutIsFound(t *testing.T) {
	got, err := untimed([]byte(`
[test]
timeout = "60m"

[[stage]]
name = "script"
command = ["bash", "-c", '''
go vet ./...
go test -timeout=60m ./a/...
go test ./b/...
go test -timeout=600m ./c/...
''']

[[stage]]
name = "argv"
command = ["go", "-C", "qa", "test", "./..."]

[[stage]]
name = "argv-timed"
command = ["go", "-C", "qa", "test", "-timeout=60m", "./..."]
`))
	want := []string{"script: go test ./b/...", "script: go test -timeout=600m ./c/...", "argv: go -C qa test ./..."}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("%q %v, want %q", got, err, want)
	}
}

func TestEveryStagesGoTestHasTheGatesTimeout(t *testing.T) {
	config, err := os.ReadFile(filepath.Join(reporoot.Dir(t), "qa", "go-qa.toml"))
	if err != nil {
		t.Fatal(err)
	}
	found, err := untimed(config)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Errorf("a stage's go test stops at go's ten minutes; give it [test] timeout:\n%s", strings.Join(found, "\n"))
	}
}
