// Command ccy-pin-host-keys pins GitHub's SSH host keys in the container's known_hosts at start-up.
// It asks GitHub for the keys with a retry and, if the network never answers, pins the keys GitHub
// publishes that this image carries, so git over ssh never meets an empty known_hosts. See
// internal/hostkeys.
//
// It reads HOME, GITHUB_SSH_443=1 (also pin [ssh.github.com]:443) and SSH_KNOWN_HOSTS_PINS
// (space-separated host:port pairs an ssh alias points at).
package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/hostkeys"
	"github.com/LongTermSupport/lts-agentic-ccy/version"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func main() {
	if code, asked := version.Answer(os.Args[1:], os.Stdout, os.Stderr); asked {
		os.Exit(code)
	}
	client := &http.Client{}
	code := run(os.Getenv, hostkeys.HTTPFetcher(client), time.Sleep, os.Stdout, os.Stderr)
	os.Exit(int(code))
}

func run(getenv func(string) string, fetch hostkeys.Fetcher, sleep hostkeys.Sleeper, stdout, stderr io.Writer) term.ExitCode {
	home := getenv("HOME")
	if home == "" {
		put(stderr, "ccy-pin-host-keys: HOME is not set, so there is no known_hosts to write\n")
		return term.ExitFailure
	}
	opts := hostkeys.Options{Github443: getenv("GITHUB_SSH_443") == "1", Pins: pins(getenv(hostkeys.PinsVariable))}
	if err := hostkeys.CheckPins(opts.Pins); err != nil {
		put(stderr, fmt.Sprintf("ccy-pin-host-keys: %v\n", err))
		return term.ExitFailure
	}

	keys := hostkeys.Fetch(context.Background(), fetch, sleep)
	if err := hostkeys.Pin(filepath.Join(home, ".ssh"), hostkeys.Lines(keys.Keys, opts)); err != nil {
		put(stderr, fmt.Sprintf("ccy-pin-host-keys: %v\n", err))
		return term.ExitFailure
	}

	if keys.Fallback != "" {
		if !put(stderr, "⚠ Could not fetch GitHub SSH host keys ("+keys.Fallback+
			"): pinned the keys GitHub publishes, which this image carries\n") {
			return term.ExitFailure
		}
		return term.ExitOK
	}
	said := "✓ GitHub SSH host keys pinned in known_hosts\n"
	if opts.Github443 {
		said += "✓ GitHub SSH host keys also pinned for ssh.github.com:443\n"
	}
	if !put(stdout, said) {
		return term.ExitFailure
	}
	return term.ExitOK
}

// put writes s and says whether it was written: a message that cannot be written has no better
// place to be reported than the stream that failed.
func put(w io.Writer, s string) bool {
	_, err := io.WriteString(w, s)
	return err == nil
}

// pins splits the space-separated host:port pairs the launcher passes.
func pins(list string) []string {
	return strings.Fields(list)
}
