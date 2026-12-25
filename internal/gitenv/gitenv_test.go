package gitenv

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// The list is git's own: a git that learns another repository variable turns this red.
func TestVarsAreTheOnesGitCallsLocal(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "git", "rev-parse", "--local-env-vars").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range strings.Fields(string(out)) {
		if !slices.Contains(Vars(), name) {
			t.Errorf("git calls %s local to a repository, and Vars does not list it", name)
		}
	}
}

func TestClearRemovesEveryListedVariableAndNothingElse(t *testing.T) {
	for _, name := range Vars() {
		t.Setenv(name, "elsewhere")
	}
	t.Setenv("GITENV_TEST_KEPT", "kept")
	if err := Clear(); err != nil {
		t.Fatal(err)
	}
	for _, name := range Vars() {
		if _, set := os.LookupEnv(name); set {
			t.Errorf("%s is still set", name)
		}
	}
	if os.Getenv("GITENV_TEST_KEPT") != "kept" {
		t.Error("Clear removed a variable that is not git's")
	}
}
