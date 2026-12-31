// Command ccy-session-token-failover keeps every declared ccy session, and every session's restore
// record, on a token its declaration permits that has usage left (issue 149). It never reads a
// token's value. It is the machine-only command the issue 96 prefix renames to
// _ccy-session-token-failover; Go does not build a directory whose name starts with an underscore,
// so it keeps this name until that rename is made for every command at once.
package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"math/big"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tokenfailover"
	"github.com/LongTermSupport/lts-agentic-ccy/version"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

func main() {
	os.Exit(start(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// start answers the version question, or runs the failover; it is main without the exit, so a test
// can reach both.
func start(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if code, asked := version.Answer(args, stdout, stderr); asked {
		return code
	}

	return run(args, stdin, stdout, stderr)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, syscall.SIGTERM, syscall.SIGINT)

	defer signal.Stop(interrupts)

	alive, children := sessclose.SystemProcesses()

	deps := tokenfailover.Deps{
		Alive:      alive,
		Children:   children,
		Lookup:     os.LookupEnv,
		Runner:     execx.OS{},
		Now:        time.Now,
		Sleep:      sleep,
		Rand:       chance,
		Stdin:      stdin,
		Stdout:     stdout,
		Stderr:     stderr,
		Interrupts: interrupts,
	}

	return tokenfailover.Main(context.Background(), deps, args)
}

// sleep waits for d, or until the context ends.
func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// chance is a number from 0 up to, not including, limit.
func chance(limit int64) (int64, error) {
	return chanceFrom(rand.Reader, limit)
}

// chanceFrom is chance over a given source of randomness, so a source that fails can be tried.
func chanceFrom(source io.Reader, limit int64) (int64, error) {
	n, err := rand.Int(source, big.NewInt(limit))
	if err != nil {
		return 0, fmt.Errorf("no random number: %w", err)
	}

	return n.Int64(), nil
}
