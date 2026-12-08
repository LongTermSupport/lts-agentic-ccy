// Command lxcfreeze freezes and thaws LXC containers: one, a whole bridge, or all of them.
package main

import (
	"os"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/lxcfreeze"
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
	return lxcfreeze.NewApp().Run(args)
}
