package screen

import (
	"regexp"
	"strings"
)

// imageBuildLine is the launcher's own announcement of a project image build and what podman
// prints while it runs (files/var/local/claude-yolo/claude-yolo, lib/image-build.bash).
var imageBuildLine = regexp.MustCompile(`^(?:` +
	`Building project-specific image` +
	`|Building Claude YOLO container image` +
	`|Project Dockerfile changed, rebuilding image` +
	`|Updating Claude Code and rebuilding project image` +
	`|Rebuilding to include:` +
	`|━{10,}$` +
	`|STEP \d+/\d+:` +
	`|--> ` +
	`)`)

// AtImageBuild says whether a pane is in the middle of an image build: no Claude Code drawn, and
// the last line on it is a build's own output. A session starts its project image build before
// claude runs, which can take longer than set-going waits for a prompt (lts-agentic-ccy#224).
// Only the last line counts, so a launch that has gone on from a finished build, and then hangs,
// is not taken for one that is still building.
func AtImageBuild(pane string) bool {
	switch ClaudeState(pane) {
	case Ready, Busy, Typed:
		return false
	case NotDrawn:
	}

	lines := strings.Split(strings.TrimRight(Plain(pane), " \t\r\n"), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])

	return imageBuildLine.MatchString(last)
}
