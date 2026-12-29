// Command qa-command-class is the QA gate for machine-only command names in the ccy image: every
// command the Dockerfile installs onto PATH declares HUMAN, MACHINE or BOTH in
// qa/command-classes.tsv, and a MACHINE command is named _<family>-<name>. It is a QA tool, not
// deployed anywhere; the command-class stage runs it from the qa directory.
package main

import (
	"fmt"
	"os"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/commandclass"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/cmdmain"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
	kitmain "github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmain"
)

func main() {
	if code, answered := cmdmain.AnswersVersion(os.Args[1:], os.Stdout, os.Stderr, commandclass.ExitCannotRun); answered {
		os.Exit(code)
	}
	os.Exit(run())
}

func run() int {
	if kitmain.RefuseClosedStdout() {
		return commandclass.ExitCannotRun
	}

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ command-class: working directory: %v\n", err)

		return commandclass.ExitCannotRun
	}

	root, err := reporoot.Find(cwd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ command-class: %v\n", err)

		return commandclass.ExitCannotRun
	}

	return commandclass.Run(os.DirFS(root), os.Stdout, os.Stderr)
}
