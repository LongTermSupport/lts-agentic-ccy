package imagebump_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/imagebump"
)

// The proof the rule needs: a real repository with a tagged release, a change to the Dockerfile,
// and the rule refusing it until CCY_VERSION moves.
func TestARealRepositoryRefusesAChangedDockerfileUntilTheVersionMoves(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	git := bashlimits.OSGit{}
	run := func(args ...string) {
		t.Helper()

		full := append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)
		if _, err := git.Run(context.Background(), dir, full...); err != nil {
			t.Fatal(err)
		}
	}
	write := func(rel, text string) {
		t.Helper()

		if err := os.WriteFile(filepath.Join(dir, rel), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := git.Run(context.Background(), dir, "init", "-q", "-b", "main"); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(dir, "files", "var", "local", "claude-yolo"), 0o750); err != nil {
		t.Fatal(err)
	}

	write(imagebump.LauncherPath, launcher("1.0.0"))
	write("files/var/local/claude-yolo/Dockerfile", "FROM scratch\n")
	run("add", ".")
	run("commit", "-q", "-m", "release")
	run("tag", "v1.0.0")

	exit := func() int {
		var out, errOut strings.Builder

		return imagebump.Run(context.Background(), git, dir, &out, &errOut)
	}

	if got := exit(); got != imagebump.ExitOK {
		t.Fatalf("the tagged commit itself: exit %d, want %d", got, imagebump.ExitOK)
	}

	write("files/var/local/claude-yolo/Dockerfile", "FROM scratch\nRUN true\n")
	run("commit", "-q", "-a", "-m", "change the image")

	if got := exit(); got != imagebump.ExitFailure {
		t.Fatalf("a changed Dockerfile under the tag's version: exit %d, want %d", got, imagebump.ExitFailure)
	}

	write(imagebump.LauncherPath, launcher("1.0.1"))
	run("commit", "-q", "-a", "-m", "bump")

	if got := exit(); got != imagebump.ExitOK {
		t.Fatalf("the same change with a bumped version: exit %d, want %d", got, imagebump.ExitOK)
	}
}
