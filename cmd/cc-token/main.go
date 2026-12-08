// Command cc-token is host cc's named token: --token NAME taken out of a launch's words, the
// pool file the name starts on, and the check that a token file holds a token
// (internal/cctoken).
package main

import (
	"os"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/cctoken"
	"github.com/LongTermSupport/lts-agentic-ccy/version"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func main() {
	if code, asked := version.Answer(os.Args[1:], os.Stdout, os.Stderr); asked {
		os.Exit(code)
	}
	os.Exit(int(run(cctoken.NewApp(), os.Args[1:])))
}

func run(app *cctoken.App, args []string) term.ExitCode {
	return app.Run(args)
}
