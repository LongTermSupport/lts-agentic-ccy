// Command ccy-cache-cap keeps a session container's package caches (npm, pip, composer) under one
// size limit. With no argument it checks at start and every few minutes until it is stopped;
// --once checks once and exits. Above the limit it prunes each cache with its own tool's command,
// says every failure, and retries at the next check. It never stops the session it runs beside.
// See internal/cachecap.
//
// It reads HOME and CCY_CACHE_LIMIT_MIB (a whole number of mebibytes, default 1024).
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/cachecap"
	"github.com/LongTermSupport/lts-agentic-ccy/version"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// checkEvery is how often a watching run looks at the caches.
const checkEvery = 5 * time.Minute

// onceTimeout bounds the check the container's start waits for, so a hung tool cannot hold the start.
const onceTimeout = 2 * time.Minute

const (
	onceOption = "--once"
	usage      = "ccy-cache-cap: usage: ccy-cache-cap [--once]\n"
)

func main() {
	if code, asked := version.Answer(os.Args[1:], os.Stdout, os.Stderr); asked {
		os.Exit(code)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	ticker := time.NewTicker(checkEvery)
	code := run(ctx, os.Args[1:], os.Getenv, execx.OS{}, exec.LookPath, ticker.C, os.Stderr)
	ticker.Stop()
	stop()
	os.Exit(int(code))
}

func run(ctx context.Context, args []string, getenv func(string) string, runner execx.Runner,
	lookPath func(string) (string, error), ticks <-chan time.Time, stderr io.Writer,
) term.ExitCode {
	once := false
	switch {
	case len(args) == 0:
	case len(args) == 1 && args[0] == onceOption:
		once = true
	default:
		return fail(stderr, fmt.Sprintf("ccy-cache-cap: unknown argument %q\n%s", args[0], usage), term.ExitUsage)
	}
	home := getenv("HOME")
	if home == "" {
		return fail(stderr, "ccy-cache-cap: HOME is not set, so there are no caches to find\n", term.ExitFailure)
	}
	limit, err := cachecap.ParseLimit(getenv(cachecap.LimitSetting))
	if err != nil {
		return fail(stderr, fmt.Sprintf("ccy-cache-cap: %v\n", err), term.ExitFailure)
	}
	capper := &cachecap.Capper{
		Runner: runner, LookPath: lookPath, Err: stderr, Limit: limit, Caches: cachecap.DefaultCaches(home),
	}
	if once {
		// Once has said every failure on stderr; only a bad setting or HOME, refused above, stops the start.
		onceCtx, cancel := context.WithTimeout(ctx, onceTimeout)
		defer cancel()
		if err := capper.Once(onceCtx); err != nil {
			return fail(stderr, "ccy-cache-cap: the start goes on with the caches as they are\n", term.ExitOK)
		}
		return term.ExitOK
	}
	if err := capper.Watch(ctx, ticks); err != nil && !errors.Is(err, context.Canceled) {
		return fail(stderr, fmt.Sprintf("ccy-cache-cap: %v\n", err), term.ExitFailure)
	}
	return term.ExitOK
}

// fail says why on stderr and is the code to exit with: the code even when the saying failed.
func fail(stderr io.Writer, text string, code term.ExitCode) term.ExitCode {
	var p term.Printer
	p.Print(stderr, text)
	return code
}
