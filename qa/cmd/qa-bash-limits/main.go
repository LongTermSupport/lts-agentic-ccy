// Command qa-bash-limits is the QA gate for the rule "tooling is Go; bash only for very small
// helpers": it holds every bash file in the repository to the limits in CLAUDE.md, with
// a ratchet allowlist for the files already over them. It is a QA tool, not deployed anywhere;
// the qa-bash-limits stage runs it.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/cmdmain"
	kitmain "github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmain"
)

func main() {
	if code, answered := cmdmain.AnswersVersion(os.Args[1:], os.Stdout, os.Stderr, bashlimits.ExitCannotRun); answered {
		os.Exit(code)
	}
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if kitmain.RefuseClosedStdout() {
		return bashlimits.ExitCannotRun
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ bash-limits: working directory: %v\n", err)
		return bashlimits.ExitCannotRun
	}
	app := &bashlimits.App{Git: bashlimits.OSGit{}, Out: os.Stdout, Err: os.Stderr}
	return app.Run(context.Background(), cwd, args)
}
