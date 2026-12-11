package badtoolskip

import (
	"os"
	"os/exec"
	"testing"
)

// The defect: the tool is not there, the test skips, and the gate is green without the real
// program ever having run.
func TestSkipsWhenTheToolIsMissing(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed") // want `skips when a program is not installed`
	}
}

func TestSkipfWhenTheToolIsMissing(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skipf("jq: %v", err) // want `skips when a program is not installed`
	}
}

func TestSkipNowWhenTheToolIsMissing(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.SkipNow() // want `skips when a program is not installed`
	}
}

func BenchmarkSkipsWhenTheToolIsMissing(b *testing.B) {
	if _, err := exec.LookPath("tmux"); err != nil {
		b.Skip("tmux is not installed") // want `skips when a program is not installed`
	}
}

func TestSkipsInTheElseOfTheCheck(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err == nil {
		return
	} else {
		t.Skip("tmux is not installed") // want `skips when a program is not installed`
	}
}

// Clean: a missing tool fails the test, so a host without it is red.
func TestFailsWhenTheToolIsMissing(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Fatal("tmux is required: ", err)
	}
}

// Clean: a skip for a condition that is not a missing program.
func TestSkipsForRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file whatever its mode")
	}
}

// Clean: the program's presence decides a branch, and neither branch gives up.
func TestChoosesByTheTool(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Log("no tmux: the fake covers it")
		return
	}
	t.Log("real tmux")
}

// Clean: a skip in a function that also looks a program up, but not inside the check.
func TestSkipsForAnotherReason(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("SKIP_THIS") != "" {
		t.Skip("asked to")
	}
}
