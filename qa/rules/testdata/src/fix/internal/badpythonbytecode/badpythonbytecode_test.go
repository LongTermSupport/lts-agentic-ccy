package badpythonbytecode

import (
	"context"
	"os/exec"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// The defect: python3 runs a file from the source tree and writes its __pycache__ beside it.
func TestRunsAScriptWithoutB(t *testing.T) {
	_ = exec.Command("python3", "script.py")         // want `python3 without -B`
	_ = exec.CommandContext(t.Context(), "python3", "-I", "script.py") // want `python3 without -B`
}

func TestRunsAScriptWhoseArgumentsAreBuiltElsewhere(t *testing.T) {
	argv := []string{"script.py"}
	_ = exec.CommandContext(t.Context(), "python3", append(argv, "--listen")...) // want `python3 without -B`
}

func TestARunnerCmdWithoutB(t *testing.T) {
	_ = execx.Cmd{Name: "python3", Args: []string{"-I", "script.py"}} // want `python3 without -B`
}

func TestAVersionedPythonWithoutB(t *testing.T) {
	_ = exec.Command("python3.13", "script.py") // want `python3\.13 without -B`
}

// Clean: -B, or -c (no file is run, so no module of the tree is cached), or a program that is
// not Python, or a test that is not starting one.
func TestWithBIsClean(t *testing.T) {
	_ = exec.Command("python3", "-B", "script.py")
	_ = exec.CommandContext(t.Context(), "python3", "-I", "-B", "script.py")
	_ = execx.Cmd{Name: "python3", Args: []string{"-B", "-I", "script.py"}}
}

func TestBuiltFromAListThatCarriesB(t *testing.T) {
	argv := []string{"script.py"}
	_ = exec.CommandContext(t.Context(), "python3", append([]string{"-B"}, argv...)...)
}

func TestACommandStringIsClean(t *testing.T) {
	_ = exec.Command("python3", "-I", "-c", "print(1)")
	_ = execx.Cmd{Name: "python3", Args: []string{"-I", "-c", "print(1)"}}
}

func TestAnotherProgramIsClean(t *testing.T) {
	_ = exec.Command("bash", "script.sh")
	_ = exec.CommandContext(context.Background(), "go", "build")
	_ = execx.Cmd{Name: "bash", Args: []string{"script.sh"}}
}
