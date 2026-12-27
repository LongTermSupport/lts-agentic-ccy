package screen

import (
	"regexp"
	"strings"
)

// imageBuildStart is what the launcher and podman print once a project image build has begun or
// is queued (files/var/local/claude-yolo/claude-yolo, lib/image-build-lock.bash): the
// announcements, the build's own header and numbered steps, and the line of a launch waiting for
// another session's build.
var imageBuildStart = regexp.MustCompile(`^(?:` +
	`Building project-specific image` +
	`|Building Claude YOLO container image` +
	`|Building container image ` +
	`|Project Dockerfile changed, rebuilding image` +
	`|Updating Claude Code (?:and rebuilding project image|in project image)` +
	`|Force rebuild requested` +
	`|Rebuilding to include:` +
	`|Building with Docker BuildKit` +
	`|Tip: apt/npm packages are cached` +
	`|STEP \d+/\d+:` +
	`|ccy: waiting for (?:process \d+ to finish building|another build of|the build lock of)` +
	`)`)

// imageBuildEnd is what a build prints when it has finished or failed, after which the pane is a
// launch going on, or a build that failed and waits for a person.
var imageBuildEnd = regexp.MustCompile(`^(?:Successfully tagged |Error:|ERRO|error building )`)

// AtImageBuild says whether a pane is in the middle of an image build: no Claude Code drawn, a
// build's start seen, and nothing after it that ends the build or asks a person something. A
// session starts its project image build before claude runs, which can take longer than set-going
// waits for a prompt (lts-agentic-ccy#224). A build step's own output (a package manager's
// lines) is neither a start nor an end, so it leaves the pane a build in progress, and a launch
// that has gone on from a finished build, and then hangs, is not taken for one that is building.
func AtImageBuild(pane string) bool {
	switch ClaudeState(pane) {
	case Ready, Busy, Typed:
		return false
	case NotDrawn:
	}

	building := false

	for line := range strings.SplitSeq(Plain(pane), "\n") {
		line = strings.TrimSpace(line)

		switch {
		case imageBuildStart.MatchString(line):
			building = true
		case imageBuildEnd.MatchString(line), atKnownPrompt(line):
			building = false
		}
	}

	return building
}
