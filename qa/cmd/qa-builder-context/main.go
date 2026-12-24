// Command qa-builder-context is the QA gate for the image's builder stage: ccy-start-claude must
// build from only the paths the Dockerfile archives (issue 161). It is a QA tool, not deployed
// anywhere; the builder-context stage runs it from the repository root.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/buildercontext"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/cmdmain"
	kitmain "github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmain"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

func main() {
	if code, answered := cmdmain.AnswersVersion(os.Args[1:], os.Stdout, os.Stderr, buildercontext.ExitCannotRun); answered {
		os.Exit(code)
	}
	os.Exit(run())
}

func run() int {
	if kitmain.RefuseClosedStdout() {
		return buildercontext.ExitCannotRun
	}

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ builder-context: working directory: %v\n", err)

		return buildercontext.ExitCannotRun
	}

	root, err := buildercontext.FindRoot(cwd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ builder-context: %v\n", err)

		return buildercontext.ExitCannotRun
	}

	return buildercontext.Run(context.Background(), proc.OS{}, root, os.Stdout, os.Stderr)
}
