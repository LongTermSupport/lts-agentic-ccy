// Command ccy-sessions lists every CCY and cc session, attaches, takes over or ends one, warns
// them all before a reboot, and brings them back after one.
package main

import (
	"os"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessions"
	"github.com/LongTermSupport/lts-agentic-ccy/version"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func main() {
	if code, asked := version.Answer(os.Args[1:], os.Stdout, os.Stderr); asked {
		os.Exit(code)
	}
	os.Exit(int(run(os.Args[1:])))
}

func run(args []string) term.ExitCode {
	return sessions.NewApp().Run(args)
}
