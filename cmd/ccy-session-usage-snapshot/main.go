// Command ccy-session-usage-snapshot, installed as _ccy-session-usage-snapshot (a name only its
// unit calls), writes each ccy seat's token usage to the file the seat reads (issue 182).
package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccylaunch"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatusage"
	"github.com/LongTermSupport/lts-agentic-ccy/version"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func main() {
	os.Exit(start(os.Args[1:], os.Stdout, os.Stderr))
}

// start answers the version question, or runs the command; it is main without the exit.
func start(args []string, stdout, stderr io.Writer) int {
	if code, asked := version.Answer(args, stdout, stderr); asked {
		return code
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	return seatusage.Main(ctx, seatusage.Deps{
		Lookup: os.LookupEnv, Report: reader(os.Environ()), Now: time.Now, Stdout: stdout, Stderr: stderr,
	}, args)
}

// reader is `ccy --token-usage --json` run in this process. It gives the document even when it
// fails, as the command does: the document says why.
func reader(environ []string) func(context.Context) ([]byte, error) {
	return func(ctx context.Context) ([]byte, error) {
		var out, errOut bytes.Buffer

		front := ccylaunch.Front{
			// The reader takes a name's first value, so the writer's cache time goes first.
			Args: []string{"--token-usage", "--json"}, Environ: append([]string{seatusage.UsageTTL}, environ...),
			LookPath: exec.LookPath, Runner: execx.OS{}, Stdout: &out, Stderr: &errOut,
		}
		if code := front.Run(ctx); code != term.ExitOK {
			// Its stderr is not repeated: a unit's journal is not the place for what it may hold.
			return out.Bytes(), fmt.Errorf("the usage reader exited %d: run ccy --token-usage to see why", code)
		}

		return out.Bytes(), nil
	}
}
