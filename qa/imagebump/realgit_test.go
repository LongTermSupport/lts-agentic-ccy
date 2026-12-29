package imagebump_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/imagebump"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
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
		// Not OSGit: "init" runs where there is no work tree yet.
		res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: append([]string{"git"}, full...), Dir: dir})
		if err != nil || res.CutShort() != nil || res.Code != 0 {
			t.Fatalf("git %v: %v %v %s", args, err, res.CutShort(), res.Stderr)
		}
	}
	write := func(rel, text string) {
		t.Helper()

		if err := os.WriteFile(filepath.Join(dir, rel), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	run("init", "-q", "-b", "main")

	if err := os.MkdirAll(filepath.Join(dir, "files", "var", "local", "claude-yolo"), 0o750); err != nil {
		t.Fatal(err)
	}

	write(imagebump.LauncherPath, launcher("1.0.0"))
	write(imagebump.DockerfilePath, dockerfile("1"))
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

	write(imagebump.DockerfilePath, dockerfile("1")+"RUN true\n")
	run("commit", "-q", "-a", "-m", "change the image")

	if got := exit(); got != imagebump.ExitFailure {
		t.Fatalf("a changed Dockerfile under the tag's version: exit %d, want %d", got, imagebump.ExitFailure)
	}

	write(imagebump.LauncherPath, launcher("1.0.1"))
	run("commit", "-q", "-a", "-m", "bump the release")

	if got := exit(); got != imagebump.ExitFailure {
		t.Fatalf("a bumped release under the tag's container version: exit %d, want %d", got, imagebump.ExitFailure)
	}

	write(imagebump.DockerfilePath, dockerfile("2")+"RUN true\n")
	write(imagebump.LauncherPath, strings.Replace(launcher("1.0.1"), `REQUIRED_CONTAINER_VERSION="1"`, `REQUIRED_CONTAINER_VERSION="2"`, 1))
	run("commit", "-q", "-a", "-m", "bump the container")

	if got := exit(); got != imagebump.ExitOK {
		t.Fatalf("the same change with both versions bumped: exit %d, want %d", got, imagebump.ExitOK)
	}
}
