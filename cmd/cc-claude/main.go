// Command cc-claude is the claude host cc starts: the session environment a ccy session
// gets, then claude itself (internal/ccclaude).
package main

import (
	"os"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccclaude"
	"github.com/LongTermSupport/lts-agentic-ccy/version"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func main() {
	if code, asked := version.Answer(os.Args[1:], os.Stdout, os.Stderr); asked {
		os.Exit(code)
	}
	os.Exit(int(run(ccclaude.NewApp(), os.Args[1:])))
}

func run(app *ccclaude.App, args []string) term.ExitCode {
	return app.Run(args)
}
