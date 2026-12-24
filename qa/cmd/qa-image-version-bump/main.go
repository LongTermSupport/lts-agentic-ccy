// Command qa-image-version-bump is the QA gate for the rule that a change to the image's sources
// carries a new CCY_VERSION against the last release tag (Plan 00001 Task 3.2). It is a QA tool,
// not deployed anywhere; the image-version-bump stage runs it from the repository root.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/imagebump"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/cmdmain"
	kitmain "github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmain"
)

func main() {
	if code, answered := cmdmain.AnswersVersion(os.Args[1:], os.Stdout, os.Stderr, imagebump.ExitCannotRun); answered {
		os.Exit(code)
	}
	os.Exit(run())
}

func run() int {
	if kitmain.RefuseClosedStdout() {
		return imagebump.ExitCannotRun
	}

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ image-version-bump: working directory: %v\n", err)

		return imagebump.ExitCannotRun
	}

	return imagebump.Run(context.Background(), bashlimits.OSGit{}, cwd, os.Stdout, os.Stderr)
}
