// Command qa-image-version-bump is the QA gate for the rule that a change to the image's sources
// carries a new CCY_VERSION against the last release tag (Plan 00001 Task 3.2). It is a QA tool,
// not deployed anywhere; the image-version-bump stage gives it the repository root as --root.
package main

import (
	"context"
	"flag"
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
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if kitmain.RefuseClosedStdout() {
		return imagebump.ExitCannotRun
	}

	flags := flag.NewFlagSet("qa-image-version-bump", flag.ContinueOnError)
	root := flags.String("root", ".", "the repository root to judge: the top level of its work tree")

	if err := flags.Parse(args); err != nil {
		return imagebump.ExitCannotRun
	}

	if flags.NArg() != 0 {
		fmt.Fprintf(os.Stderr, "✗ image-version-bump: unexpected arguments %q\n", flags.Args())

		return imagebump.ExitCannotRun
	}

	return imagebump.Run(context.Background(), bashlimits.OSGit{}, *root, os.Stdout, os.Stderr)
}
