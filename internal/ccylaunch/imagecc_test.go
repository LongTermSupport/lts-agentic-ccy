package ccylaunch

import (
	"path/filepath"
	"regexp"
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
	text := fileText(t, filepath.Join(launcherDir(t), "Dockerfile"))
	if !imageCompiler.MatchString(text) {
		t.Error("the Dockerfile does not install gcc and libc6-dev in one apt-get install (issue 160)")
	}
}

func TestTheImageBuildRunsARaceTest(t *testing.T) {
	text := fileText(t, filepath.Join(launcherDir(t), "Dockerfile"))
	if !imageRaceTest.MatchString(text) {
		t.Error("the Dockerfile never runs `go test -race`, so an image that cannot build one would be produced (issue 160)")
	}
}
