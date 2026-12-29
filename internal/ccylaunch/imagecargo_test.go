package ccylaunch

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var fromLine = regexp.MustCompile(`(?m)^FROM\s+(\S+)(?:\s+AS\s+(\S+))?`)

// finalStage is the text of the Dockerfile that builds the image a container runs: its last
// stage and every earlier stage that stage is built FROM, since an ENV is inherited down that
// chain. An ENV in a stage nothing inherits from, a builder, never reaches the image.
func finalStage(t *testing.T, dockerfile string) string {
	t.Helper()
	heads := fromLine.FindAllStringSubmatchIndex(dockerfile, -1)
	if len(heads) == 0 {
		t.Fatal("the Dockerfile has no FROM")
	}
	type stage struct{ name, parent, text string }
	stages := make([]stage, len(heads))
	for i, h := range heads {
		end := len(dockerfile)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		s := stage{parent: dockerfile[h[2]:h[3]], text: dockerfile[h[0]:end]}
		if h[4] >= 0 {
			s.name = dockerfile[h[4]:h[5]]
		}
		stages[i] = s
	}
	var chain []string
	at := len(stages) - 1
	for at >= 0 {
		chain = append(chain, stages[at].text)
		next := -1
		for j := range at {
			if stages[j].name != "" && stages[j].name == stages[at].parent {
				next = j
			}
		}
		at = next
	}
	return strings.Join(chain, "\n")
}

// A Rust target/ tree built in the container is mostly full debug info that nothing in the
// container's workflow reads; line tables keep file and line in a backtrace (issue 200).
func TestTheImageKeepsOnlyLineTablesInCargoDebugInfo(t *testing.T) {
	t.Parallel()

	final := finalStage(t, fileText(t, filepath.Join(launcherDir(t), "Dockerfile")))

	for _, name := range []string{"CARGO_PROFILE_DEV_DEBUG", "CARGO_PROFILE_TEST_DEBUG"} {
		want := regexp.MustCompile(`(?m)^ENV\s+(?:\S+=\S+\s+)*` + name + `=line-tables-only(?:\s|$)`)
		if !want.MatchString(final) {
			t.Errorf("the image's last stage does not set %s=line-tables-only in an ENV", name)
		}
		if strings.Count(final, name+"=") != 1 {
			t.Errorf("%s is set %d times in the last stage, want once", name, strings.Count(final, name+"="))
		}
	}
}

func TestTheFinalImageIsItsLastStageAndTheStagesItIsBuiltFrom(t *testing.T) {
	t.Parallel()

	got := finalStage(t, "FROM a AS builder\nENV X=1\nFROM b AS base\nENV Y=2\nFROM base AS full\nENV Z=3\n")

	if strings.Contains(got, "X=1") || !strings.Contains(got, "Y=2") || !strings.Contains(got, "Z=3") {
		t.Fatalf("got %q: want the last stage and base, not the builder", got)
	}
}
