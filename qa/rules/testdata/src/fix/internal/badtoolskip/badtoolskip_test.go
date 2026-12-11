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

// LookPath here is this package's own function, not os/exec's.
func LookPath(string) (string, error) { return "", nil }

// Clean: a LookPath that is not os/exec's.
func TestSkipsAfterAnotherLookPath(t *testing.T) {
	if _, err := LookPath("tmux"); err != nil {
		t.Skip("not os/exec")
	}
}

// Clean: another os/exec call in the check is not a program lookup.
func TestSkipsAfterARun(t *testing.T) {
	if err := exec.Command("true").Run(); err != nil {
		t.Skip("the command failed")
	}
}

// A type whose Skip is not testing's.
type notTesting struct{}

func (notTesting) Skip(...any) {}

// Clean: a Skip method of another package, in the lookup's check.
func TestAnotherSkipInTheCheck(t *testing.T) {
	var n notTesting
	if _, err := exec.LookPath("tmux"); err != nil {
		n.Skip("not testing's")
	}
}

// One report for a skip that two nested lookups both contain.
func TestNestedLookups(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		if _, err := exec.LookPath("jq"); err != nil {
			t.Skip("neither is installed") // want `skips when a program is not installed`
		}
	}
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
