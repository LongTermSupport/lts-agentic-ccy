package ccylaunch

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
)

// A command a person types keeps its ccy- name; one only programs call is installed as _ccy-<name>
// (issue 96). Every cmd/ccy- directory is placed in one of the two classes here, so a new command
// cannot ship without someone deciding which it is: a machine command that is not named _ccy- is
// the one that clutters tab completion of ccy-.
var (
	humanCommands   = []string{"ccy-defect-report", "ccy-session-token-name", "ccy-sessions", "ccy-teams", "ccy-verify-release"}
	machineCommands = []string{"ccy-cache-cap", "ccy-network-policy", "ccy-pin-host-keys", "ccy-session-screen-watch", "ccy-session-token-failover", "ccy-session-usage-snapshot", "ccy-ssh-alias", "ccy-start-claude", "ccy-token-usable"}
)

// unclassified is every directory in dirs that is in neither class, and every name in both.
func unclassified(dirs, human, machine []string) []string {
	class := map[string]string{}

	var problems []string

	for _, name := range human {
		class[name] = "human"
	}

	for _, name := range machine {
		if class[name] != "" {
			problems = append(problems, name+" is in both classes")
		}

		class[name] = "machine"
	}

	for _, dir := range dirs {
		if class[dir] == "" {
			problems = append(problems, dir+" is in neither class")
		}
	}

	sort.Strings(problems)

	return problems
}

func TestUnclassifiedNamesACommandInNeitherClassAndOneInBoth(t *testing.T) {
	t.Parallel()

	got := unclassified([]string{"ccy-new", "ccy-a"}, []string{"ccy-a"}, []string{"ccy-a", "ccy-b"})

	want := []string{"ccy-a is in both classes", "ccy-new is in neither class"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestUnclassifiedIsQuietForAFullyClassifiedSet(t *testing.T) {
	t.Parallel()

	if got := unclassified([]string{"ccy-a", "ccy-b"}, []string{"ccy-a"}, []string{"ccy-b"}); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestEveryCcyCommandOfTheReleaseIsHumanOrMachine(t *testing.T) {
	t.Parallel()

	entries, err := os.ReadDir(filepath.Join(modroot.Dir(t), "cmd"))
	if err != nil {
		t.Fatal(err)
	}

	var dirs []string

	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "ccy-") {
			dirs = append(dirs, entry.Name())
		}
	}

	if len(dirs) == 0 {
		t.Fatal("no cmd/ccy- directory found: the scan is looking in the wrong place")
	}

	for _, problem := range unclassified(dirs, humanCommands, machineCommands) {
		t.Error(problem + ": add it to humanCommands or machineCommands in commandclass_test.go (issue 96)")
	}

	for _, name := range append(append([]string{}, humanCommands...), machineCommands...) {
		if _, err := os.Stat(filepath.Join(modroot.Dir(t), "cmd", name)); err != nil {
			t.Errorf("%s is classified but has no cmd/ directory: remove it from the table", name)
		}
	}
}

// A machine command is documented under its installed name, so the name a person reads in the
// changelog is the one on PATH.
func TestEveryMachineCommandIsNamedWithItsUnderscoreInTheDocs(t *testing.T) {
	t.Parallel()

	docs := fileText(t, filepath.Join(modroot.Dir(t), "docs", "ccy-changelog.md")) +
		fileText(t, filepath.Join(modroot.Dir(t), "docs", "ccy.md"))

	for _, name := range machineCommands {
		if !strings.Contains(docs, "_"+name) {
			t.Errorf("docs/ccy-changelog.md and docs/ccy.md never name _%s", name)
		}
	}
}
