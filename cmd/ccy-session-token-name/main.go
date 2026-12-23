// Command ccy-session-token-name prints the name of the token the session runs on, one line, and
// never a value. See internal/sessiontoken.
package main

import (
	"os"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessiontoken"
	"github.com/LongTermSupport/lts-agentic-ccy/version"
)

func main() {
	if code, asked := version.Answer(os.Args[1:], os.Stdout, os.Stderr); asked {
		os.Exit(code)
	}

	os.Exit(sessiontoken.Run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}
