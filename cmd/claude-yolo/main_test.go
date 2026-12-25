package main

import (
	"os"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/gitenv"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// The bash launcher asks git about the project, so what it is handed holds none of the caller's
// repository variables.
func TestRunClearsTheCallersRepositoryVariables(t *testing.T) {
	for _, name := range gitenv.Vars() {
		t.Setenv(name, "elsewhere")
	}
	run([]string{"--version"}, "1.2.3")
	for _, name := range gitenv.Vars() {
		if _, set := os.LookupEnv(name); set {
			t.Errorf("%s is still set", name)
		}
	}
}

// The test binary has no bash launcher beside it, so every run is a hand-over that cannot
// exec: exit 1, never a silent success.
func TestRunHandsOverToTheBashLauncherBesideIt(t *testing.T) {
	for _, args := range [][]string{{"--version"}, {"--token", "work"}, nil} {
		if code := run(args, "1.2.3"); code != term.ExitFailure {
			t.Fatalf("%q: exit %d, want 1 (no claude-yolo.bash beside the test binary)", args, code)
		}
	}
}
