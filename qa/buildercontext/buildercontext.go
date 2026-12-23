// Package buildercontext is the QA gate for the image's builder stage: it builds ccy-start-claude
// from exactly the paths the Dockerfile archives from the pinned commit, so a package the command
// imports that the archive leaves out fails here rather than in every image build (issue 161).
package buildercontext

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/imagebump"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/proc"
)

// DockerfilePath is the Dockerfile whose builder stage is checked.
const DockerfilePath = "files/var/local/claude-yolo/Dockerfile"

// The exit codes of the gate.
const (
	ExitOK        = 0
	ExitFailure   = 1
	ExitCannotRun = 2
)

// stagedDirMode and stagedFileMode are the permissions of the copy the build runs in.
const (
	stagedDirMode  = 0o750
	stagedFileMode = 0o600
)

// archiveLine is the builder stage's `git archive` of the pinned commit, up to the pipe into tar.
var archiveLine = regexp.MustCompile(`git -C /repo archive FETCH_HEAD -- ([^|]+?)\s*\|`)

// buildLine is a `go build` of a command in the builder stage, on one line: its flags, then the
// ./cmd/<name> package.
var buildLine = regexp.MustCompile(`(?m)^[^#\n]*\bgo build\b[^;\n]*?\s(\./cmd/[A-Za-z0-9_-]+)`)

// BuildTargets are the commands the Dockerfile's builder stage compiles, in order, as the
// ./cmd/<name> packages its `go build` lines name.
func BuildTargets(dockerfile string) ([]string, error) {
	var targets []string
	for _, match := range buildLine.FindAllStringSubmatch(dockerfile, -1) {
		targets = append(targets, match[1])
	}

	if len(targets) == 0 {
		return nil, errors.New("no `go build ... ./cmd/<name>` line in the Dockerfile's builder stage")
	}

	return targets, nil
}

// FindRoot is the repository root at or above start: the nearest directory holding the Dockerfile.
func FindRoot(start string) (string, error) {
	for dir := start; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, DockerfilePath)); err == nil {
			return dir, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}

		if dir == filepath.Dir(dir) {
			return "", fmt.Errorf("no %s at or above %s", DockerfilePath, start)
		}
	}
}

// ArchivePaths are the paths the Dockerfile's builder stage archives from the pinned commit.
func ArchivePaths(dockerfile string) ([]string, error) {
	match := archiveLine.FindStringSubmatch(dockerfile)
	if match == nil {
		return nil, errors.New("no `git -C /repo archive FETCH_HEAD -- <paths> |` line in the Dockerfile's builder stage")
	}

	return strings.Fields(match[1]), nil
}

// Run builds ccy-start-claude from only the paths the Dockerfile archives, copied from the
// repository at root into a clean directory, and reports on out and errOut.
func Run(ctx context.Context, runner proc.Runner, root string, out, errOut io.Writer) (code int) {
	fsys := os.DirFS(root)

	dockerfile, err := fs.ReadFile(fsys, DockerfilePath)
	if err != nil {
		return cannotRun(errOut, err)
	}

	paths, err := ArchivePaths(string(dockerfile))
	if err != nil {
		return cannotRun(errOut, err)
	}

	targets, err := BuildTargets(string(dockerfile))
	if err != nil {
		return cannotRun(errOut, err)
	}

	staged, err := os.MkdirTemp("", "builder-context-")
	if err != nil {
		return cannotRun(errOut, err)
	}

	defer func() {
		if err := os.RemoveAll(staged); err != nil {
			fmt.Fprintf(errOut, "✗ builder-context: removing %s: %v\n", staged, err)

			code = ExitCannotRun
		}
	}()

	for _, path := range paths {
		if err := stage(fsys, path, staged); err != nil {
			return cannotRun(errOut, err)
		}
	}

	if missed := unwatched(paths); len(missed) > 0 {
		fmt.Fprintf(errOut, "✗ builder-context: the builder stage archives %s, which qa/imagebump's ImagePaths and ContainerPaths "+
			"do not both list, so a change there demands no version bump.\n  Add each to both.\n", strings.Join(missed, " "))

		return ExitFailure
	}

	for _, target := range targets {
		res, err := runner.Run(ctx, proc.Cmd{
			Argv: []string{"go", "build", "-o", os.DevNull, target},
			Dir:  staged,
			Env:  []string{"GOTOOLCHAIN=local", "CGO_ENABLED=0", "GOFLAGS=-mod=readonly"},
		})
		if err != nil {
			return cannotRun(errOut, err)
		}

		if err := res.CutShort(); err != nil {
			return cannotRun(errOut, fmt.Errorf("go build %s %w", target, err))
		}

		if res.Code != 0 {
			fmt.Fprintf(errOut, "✗ builder-context: %s does not build from the paths the Dockerfile's builder stage archives (%s):\n%s%s\n"+
				"  Add the directory of each package it names to the `git archive FETCH_HEAD --` line in %s, and to the image's source lists in qa/imagebump.\n",
				target, strings.Join(paths, " "), res.Stderr, res.Stdout, DockerfilePath)

			return ExitFailure
		}
	}

	fmt.Fprintf(out, "✓ builder-context: %s build from the %d paths the builder stage archives\n", strings.Join(targets, " and "), len(paths))

	return ExitOK
}

// unwatched are the archived Go package directories the image-version rules do not both watch.
func unwatched(paths []string) []string {
	var missed []string

	for _, path := range paths {
		if !strings.HasPrefix(path, "cmd/") && !strings.HasPrefix(path, "internal/") {
			continue
		}

		if !slices.Contains(imagebump.ImagePaths, path) || !slices.Contains(imagebump.ContainerPaths, path) {
			missed = append(missed, path)
		}
	}

	return missed
}

// cannotRun reports a gate that could not reach a verdict.
func cannotRun(errOut io.Writer, err error) int {
	fmt.Fprintf(errOut, "✗ builder-context: %v\n", err)

	return ExitCannotRun
}

// stage copies path (a file or a directory, relative to the repository) into dest at the same
// relative place, as `git archive | tar -x` lays it.
func stage(fsys fs.FS, path, dest string) error {
	if !filepath.IsLocal(path) {
		return fmt.Errorf("the Dockerfile archives %q, which is not a path inside the repository", path)
	}

	info, err := fs.Stat(fsys, path)
	if err != nil {
		return fmt.Errorf("the Dockerfile archives %q, which is not in the repository: %w", path, err)
	}

	if !info.IsDir() {
		return copyFile(fsys, path, filepath.Join(dest, path))
	}

	return fs.WalkDir(fsys, path, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		return copyFile(fsys, name, filepath.Join(dest, name))
	})
}

// copyFile writes the repository's file name to target, making its directories.
func copyFile(fsys fs.FS, name, target string) error {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(target), stagedDirMode); err != nil {
		return err
	}

	return os.WriteFile(target, data, stagedFileMode)
}
