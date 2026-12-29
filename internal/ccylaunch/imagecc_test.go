package ccylaunch

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// cgo, and so `go test -race`, needs a C compiler and the libc headers; the image's Go has neither
// without them (issue 160). The same layer proves it by running a -race test at build time, so an
// image that cannot build one is never produced.
var (
	imageCompiler = regexp.MustCompile(`apt-get install -y --no-install-recommends(?:\s|\\)+gcc(?:\s|\\)+libc6-dev\b`)
	imageRaceTest = regexp.MustCompile(`go test -race\b`)
)

func TestTheImageInstallsACompilerForCgo(t *testing.T) {
	t.Parallel()

	text := fileText(t, filepath.Join(launcherDir(t), "Dockerfile"))
	if !imageCompiler.MatchString(text) {
		t.Error("the Dockerfile does not install gcc and libc6-dev in one apt-get install (issue 160)")
	}
}

// The image records what its base ships, before anything is installed on it, so the command
// triage in fedora-desktop (Plan 00286) can tell the base's commands from the ones the image adds
// (issue 162). It is the first RUN of the base stage, and the build fails when it finds nothing.
func TestTheImageRecordsItsBaseCommandsBeforeInstallingAnything(t *testing.T) {
	t.Parallel()

	const stage = "FROM node:lts-slim AS base"

	text := fileText(t, filepath.Join(launcherDir(t), "Dockerfile"))

	at := strings.Index(text, stage)
	if at < 0 {
		t.Fatal("the Dockerfile has no `" + stage + "` stage")
	}

	base := text[at+len(stage):]

	first := regexp.MustCompile(`(?m)^RUN\b`).FindStringIndex(base)
	if first == nil {
		t.Fatal("the base stage has no RUN")
	}

	run := base[first[0]:]
	if end := strings.Index(run, "\n\n"); end >= 0 {
		run = run[:end]
	}

	for _, want := range []string{"/opt/claude-yolo/base-path.manifest", "test -s /opt/claude-yolo/base-path.manifest", "chmod 444"} {
		if !strings.Contains(run, want) {
			t.Errorf("the base stage's first RUN does not contain %q (issue 162):\n%s", want, run)
		}
	}
}

func TestTheImageBuildRunsARaceTest(t *testing.T) {
	t.Parallel()

	text := fileText(t, filepath.Join(launcherDir(t), "Dockerfile"))
	if !imageRaceTest.MatchString(text) {
		t.Error("the Dockerfile never runs `go test -race`, so an image that cannot build one would be produced (issue 160)")
	}
}
