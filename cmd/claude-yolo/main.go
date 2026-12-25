// Command claude-yolo is the ccy launcher's Go front (Plan 00191 Task 4.5): installed at
// /var/local/claude-yolo/claude-yolo, it answers a lone --version with the bare release tag before
// the front runs, and the front answers -v, --help, --list-tokens,
// --token-usage, --prevent, --export-token NAME, --build-lock and --stop SESSION itself and hands every other run to the bash launcher beside it, claude-yolo.bash (internal/ccylaunch).
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccylaunch"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/gitenv"
	"github.com/LongTermSupport/lts-agentic-ccy/version"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func main() {
	if code, asked := version.Answer(os.Args[1:], os.Stdout, os.Stderr); asked {
		os.Exit(code)
	}
	// The launcher's CCY_VERSION is the release without its v; a development build has none and
	// the front says so.
	os.Exit(int(run(os.Args[1:], version.Number())))
}

func run(args []string, launcherVersion string) term.ExitCode {
	// Before the environment is read: the bash launcher asks git about the project.
	if err := gitenv.Clear(); err != nil {
		if _, werr := fmt.Fprintf(os.Stderr, "ccy: %v\n", err); werr != nil {
			return term.ExitFailure
		}
		return term.ExitFailure
	}
	self, err := os.Executable()
	if err != nil {
		if _, werr := fmt.Fprintf(os.Stderr, "ccy: cannot find this program's own path: %v\n", err); werr != nil {
			return term.ExitFailure
		}
		return term.ExitFailure
	}
	c, err := clock()
	if err != nil {
		if _, werr := fmt.Fprintf(os.Stderr, "ccy: %v\n", err); werr != nil {
			return term.ExitFailure
		}
		return term.ExitFailure
	}
	front := ccylaunch.Front{
		Version: launcherVersion, Self: self, Args: args, Environ: os.Environ(), LookPath: exec.LookPath,
		Runner: execx.OS{}, Execer: execx.OS{}, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Clock: c,
	}
	return front.Run(context.Background())
}
