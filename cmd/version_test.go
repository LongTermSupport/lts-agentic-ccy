// Package cmd_test holds the tests that judge every command in this directory together.
package cmd_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
)

const (
	linkedRelease = "v9.9.9"
	buildTimeout  = 10 * time.Minute
	runTimeout    = 30 * time.Second
)

// TestEveryCommandAnswersVersionWithItsRelease builds every command in this directory with a
// release linked in, as the release build does, and runs each with --version: it prints the
// release and a newline on stdout, nothing on stderr, and exits 0. The release smoke on both
// architectures asks exactly this of the shipped binaries. A command added later is found by its
// directory, so it cannot be left out.
func TestEveryCommandAnswersVersionWithItsRelease(t *testing.T) {
	root := modroot.Dir(t)
	entries, err := os.ReadDir(filepath.Join(root, "cmd"))
	if err != nil {
		t.Fatal(err)
	}

	out := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), buildTimeout)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath",
		"-ldflags", "-X github.com/LongTermSupport/lts-agentic-ccy/version.release="+linkedRelease,
		"-o", out+string(filepath.Separator), "./cmd/...")
	build.Dir = root

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/...: %v\n%s", err, raw)
	}

	for _, entry := range entries {
		// A directory with no main.go is no command (a tool may keep its own state here).
		if !entry.IsDir() {
			continue
		}

		if _, err := os.Stat(filepath.Join(root, "cmd", entry.Name(), "main.go")); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			t.Fatal(err)
		}

		t.Run(entry.Name(), func(t *testing.T) {
			t.Parallel()

			runCtx, runCancel := context.WithTimeout(context.Background(), runTimeout)
			defer runCancel()

			var stdout, stderr bytes.Buffer

			cmd := exec.CommandContext(runCtx, filepath.Join(out, entry.Name()), "--version")
			cmd.Stdout, cmd.Stderr = &stdout, &stderr

			if err := cmd.Run(); err != nil {
				t.Fatalf("%s --version: %v\nstdout: %q\nstderr: %q", entry.Name(), err, stdout.String(), stderr.String())
			}

			if want := linkedRelease + "\n"; stdout.String() != want {
				t.Errorf("%s --version printed %q, want %q", entry.Name(), stdout.String(), want)
			}

			if stderr.Len() != 0 {
				t.Errorf("%s --version wrote %q to stderr, want nothing", entry.Name(), stderr.String())
			}
		})
	}
}
