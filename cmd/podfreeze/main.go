// Command podfreeze freezes (pauses) and thaws (unpauses) Podman containers: one, a whole
// network, or every CCY session at once.
package main

import (
	"os"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/podfreeze"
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
	return podfreeze.NewApp().Run(args)
}
