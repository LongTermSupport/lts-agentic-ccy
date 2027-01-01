// Package imagebump is the QA rule that an image built from changed sources carries a new
// version: the launcher's CCY_VERSION is the release number, so a commit that changes what the
// image is built from while CCY_VERSION still equals the last release's names an image the last
// release already is. The rule compares HEAD with the last tag.
package imagebump

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
)

// LauncherPath is the bash launcher, which holds CCY_VERSION.
const LauncherPath = "files/var/local/claude-yolo/claude-yolo"

// ImagePaths are the paths the image and its launcher are built from: the build context, and the
// Go the image's builder stage compiles (ccy-start-claude and what it imports).
var ImagePaths = []string{
	"files/var/local/claude-yolo",
	"files/opt/claude-yolo",
	"cmd/ccy-start-claude",
	"cmd/ccy-defect-report",
	"cmd/ccy-session-token-name",
	"cmd/ccy-pin-host-keys",
	"cmd/ccy-cache-cap",
	"internal/cachecap",
	"internal/ccystart",
	"internal/defectreport",
	"internal/gitenv",
	"internal/hostkeys", // GitHub's SSH host keys, pinned at start-up
	"internal/launchpolicy",
	"internal/onesession",
	"internal/rootfs",
	"internal/seatstyle",
	"internal/sessiontoken",
	"version",
	"go.mod",
	"go.sum",
}

var versionLine = regexp.MustCompile(`(?m)^CCY_VERSION="([^"]+)"`)

// Verdict is what the rule found.
type Verdict struct {
	Tag     string
	Version string
	Changed []string
}

// OK is whether the image sources are unchanged since the tag, or carry a version of their own.
func (v Verdict) OK() bool {
	return len(v.Changed) == 0
}

// Message says what to do about a refusal.
func (v Verdict) Message() string {
	return fmt.Sprintf("the image sources changed since %s but CCY_VERSION is still %q: bump it in %s (changed: %s)",
		v.Tag, v.Version, LauncherPath, strings.Join(v.Changed, ", "))
}

// Check compares HEAD with the last release tag. A repository with no tag, or a launcher with no
// CCY_VERSION line at either commit, is an error: the rule has no verdict, and says so.
func Check(ctx context.Context, git bashlimits.Git, dir string) (Verdict, error) {
	out, err := git.Run(ctx, dir, "describe", "--tags", "--abbrev=0", "--match", "v*", "HEAD")
	if err != nil {
		return Verdict{}, fmt.Errorf("the last release tag: %w", err)
	}

	tag := strings.TrimSpace(out)

	// ":(top)" makes each path the repository's, whatever directory git is asked from.
	diffArgs := []string{"diff", "--name-only", tag, "HEAD", "--"}
	for _, path := range ImagePaths {
		diffArgs = append(diffArgs, ":(top)"+path)
	}

	changed, err := git.Run(ctx, dir, diffArgs...)
	if err != nil {
		return Verdict{}, fmt.Errorf("the image sources changed since %s: %w", tag, err)
	}

	released, err := versionAt(ctx, git, dir, tag)
	if err != nil {
		return Verdict{}, err
	}

	current, err := versionAt(ctx, git, dir, "HEAD")
	if err != nil {
		return Verdict{}, err
	}

	verdict := Verdict{Tag: tag, Version: current}
	if released != current {
		return verdict, nil
	}

	verdict.Changed = strings.Fields(changed)

	return verdict, nil
}

func versionAt(ctx context.Context, git bashlimits.Git, dir, ref string) (string, error) {
	text, err := git.Run(ctx, dir, "show", ref+":"+LauncherPath)
	if err != nil {
		return "", fmt.Errorf("the launcher at %s: %w", ref, err)
	}

	match := versionLine.FindStringSubmatch(text)
	if match == nil {
		return "", errors.New("the launcher at " + ref + " has no CCY_VERSION line")
	}

	return match[1], nil
}

// Exit codes: findings are 1, a rule that could not reach a verdict is 2.
const (
	ExitOK        = 0
	ExitFailure   = 1
	ExitCannotRun = 2
)

// Run checks the repository in dir and reports on out and errOut, returning the exit code.
func Run(ctx context.Context, git bashlimits.Git, dir string, out, errOut io.Writer) int {
	verdict, err := Check(ctx, git, dir)
	if err != nil {
		fmt.Fprintf(errOut, "✗ image-version-bump: %v\n", err)

		return ExitCannotRun
	}

	container, err := CheckContainer(ctx, git, dir)
	if err != nil {
		fmt.Fprintf(errOut, "✗ image-version-bump: %v\n", err)

		return ExitCannotRun
	}

	code := ExitOK

	if !verdict.OK() {
		fmt.Fprintf(errOut, "✗ image-version-bump: %s\n", verdict.Message())

		code = ExitFailure
	}

	if !container.OK() {
		fmt.Fprintf(errOut, "✗ image-version-bump: %s\n", container.Message())

		code = ExitFailure
	}

	if code == ExitOK {
		fmt.Fprintf(out, "✓ image-version-bump: image sources agree with %s, and the container version is %s\n", verdict.Tag, container.Label)
	}

	return code
}
