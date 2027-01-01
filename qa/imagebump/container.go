package imagebump

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
)

// DockerfilePath is the image's Dockerfile, which holds LABEL claude-yolo-version.
const DockerfilePath = "files/var/local/claude-yolo/Dockerfile"

// ContainerPaths are the image's Dockerfile and the Go it builds. With the files the Dockerfile
// copies they are the image's content. A change to the launcher alone is not an image change.
var ContainerPaths = []string{
	DockerfilePath,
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
}

var (
	labelLine    = regexp.MustCompile(`(?m)^LABEL claude-yolo-version="([^"]+)"`)
	requiredLine = regexp.MustCompile(`(?m)^REQUIRED_CONTAINER_VERSION="([^"]+)"`)
)

// ContainerVerdict is what the container-version rule found.
type ContainerVerdict struct {
	Tag      string
	Label    string
	Required string
	// Unmoved holds the image sources changed since Tag while the label is still Tag's.
	Unmoved []string
}

// OK says whether the image carries the version the launcher requires, and a new one when its
// content changed.
func (v ContainerVerdict) OK() bool {
	return v.Label == v.Required && len(v.Unmoved) == 0
}

// Message says what to do about a refusal.
func (v ContainerVerdict) Message() string {
	if v.Label != v.Required {
		return fmt.Sprintf("the Dockerfile's LABEL claude-yolo-version is %q but the launcher's REQUIRED_CONTAINER_VERSION is %q: "+
			"they are one number, move them together", v.Label, v.Required)
	}

	return fmt.Sprintf("the image sources changed since %s but the container version is still %q: bump LABEL claude-yolo-version in %s "+
		"and REQUIRED_CONTAINER_VERSION in %s together (changed: %s)",
		v.Tag, v.Label, DockerfilePath, LauncherPath, strings.Join(v.Unmoved, ", "))
}

// CheckContainer reads the container version at HEAD from both homes, and compares the Dockerfile's
// label with the last release's when the image's content has changed since it. A missing label or
// requirement is an error: the rule has no verdict, and says so.
func CheckContainer(ctx context.Context, git bashlimits.Git, dir string) (ContainerVerdict, error) {
	out, err := git.Run(ctx, dir, "describe", "--tags", "--abbrev=0", "--match", "v*", "HEAD")
	if err != nil {
		return ContainerVerdict{}, fmt.Errorf("the last release tag: %w", err)
	}

	tag := strings.TrimSpace(out)

	label, err := fieldAt(ctx, git, dir, "HEAD", DockerfilePath, labelLine, "LABEL claude-yolo-version")
	if err != nil {
		return ContainerVerdict{}, err
	}

	required, err := fieldAt(ctx, git, dir, "HEAD", LauncherPath, requiredLine, "REQUIRED_CONTAINER_VERSION")
	if err != nil {
		return ContainerVerdict{}, err
	}

	verdict := ContainerVerdict{Tag: tag, Label: label, Required: required}

	copied, err := CopiedPaths(ctx, git, dir)
	if err != nil {
		return ContainerVerdict{}, err
	}

	diffArgs := []string{"diff", "--name-only", tag, "HEAD", "--"}
	for _, path := range append(copied, ContainerPaths...) {
		diffArgs = append(diffArgs, ":(top)"+path)
	}

	changed, err := git.Run(ctx, dir, diffArgs...)
	if err != nil {
		return ContainerVerdict{}, fmt.Errorf("the image sources changed since %s: %w", tag, err)
	}

	if strings.TrimSpace(changed) == "" {
		return verdict, nil
	}

	released, err := fieldAt(ctx, git, dir, tag, DockerfilePath, labelLine, "LABEL claude-yolo-version")
	if err != nil {
		return ContainerVerdict{}, err
	}

	if released == label {
		verdict.Unmoved = strings.Fields(changed)
	}

	return verdict, nil
}

func fieldAt(ctx context.Context, git bashlimits.Git, dir, ref, path string, line *regexp.Regexp, name string) (string, error) {
	text, err := git.Run(ctx, dir, "show", ref+":"+path)
	if err != nil {
		return "", fmt.Errorf("%s at %s: %w", path, ref, err)
	}

	match := line.FindStringSubmatch(text)
	if match == nil {
		return "", errors.New(path + " at " + ref + " has no " + name + " line")
	}

	return match[1], nil
}
