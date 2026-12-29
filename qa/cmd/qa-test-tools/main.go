// Command qa-test-tools is the QA gate's check that the programs the tests run are on PATH, so a
// missing one is named at once and not as a list of test failures. It is a QA tool, not deployed
// anywhere.
package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/cmdmain"
	kitmain "github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmain"
)

const (
	exitOK        = 0
	exitMissing   = 1
	exitCannotRun = 2
)

// required is what CI installs for the tests (.github/workflows/ci.yml).
var required = []string{"tmux", "jq", "python3"}

func main() {
	if code, answered := cmdmain.AnswersVersion(os.Args[1:], os.Stdout, os.Stderr, exitCannotRun); answered {
		os.Exit(code)
	}

	if kitmain.RefuseClosedStdout() {
		os.Exit(exitCannotRun)
	}

	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	if len(args) != 0 {
		return report(stderr, exitCannotRun, fmt.Sprintf("unexpected arguments %q", args))
	}

	var missing []string

	for _, tool := range required {
		if _, err := exec.LookPath(tool); err != nil {
			missing = append(missing, tool)
		}
	}

	if len(missing) != 0 {
		return report(stderr, exitMissing, "the tests need "+strings.Join(missing, ", ")+", not found on PATH")
	}

	return exitOK
}

func report(stderr io.Writer, code int, message string) int {
	if _, err := fmt.Fprintf(stderr, "✗ test-tools: %s\n", message); err != nil {
		return exitCannotRun
	}

	return code
}
