package ccylaunch

import (
	"path/filepath"
	"regexp"
	"testing"
)

// imageTool is a program the seats' own work relies on, so the image installs it by name and the
// build fails when it is not there. A tool that is present only because another package pulls it in
// leaves with that package (issue 215: xz and gitleaks, gone when the base image changed).
type imageTool struct {
	command string
	// installed is the text that proves the image installs it by name: an apt package line, or a
	// release download whose bytes are checked against a published sha256.
	installed *regexp.Regexp
}

var imageTools = []imageTool{
	{"xz", regexp.MustCompile(`(?m)^\s+xz-utils\s*(?:\\)?$`)},
	{"gitleaks", regexp.MustCompile(`(?s)github\.com/gitleaks/gitleaks/releases/download/.*?sha256sum -c`)},
}

func TestTheImageInstallsTheToolsTheSeatsRelyOnAndChecksTheyAreThere(t *testing.T) {
	final := finalStage(t, fileText(t, filepath.Join(launcherDir(t), "Dockerfile")))

	for _, tool := range imageTools {
		if !tool.installed.MatchString(final) {
			t.Errorf("the image's last stage does not install %s by name", tool.command)
		}

		check := regexp.MustCompile(`(?m)^\s*&&\s+command -v ` + tool.command + `(?:\s|$)`)
		if !check.MatchString(final) {
			t.Errorf("the image's last stage never checks `command -v %s` at build time", tool.command)
		}
	}
}

func TestAnImageToolIsNamedByItsInstallAndItsCheckNotByAPackageThatHappensToPullItIn(t *testing.T) {
	const withoutIt = "FROM base\nRUN apt-get install -y \\\n    curl \\\n    && command -v curl\n"

	if imageTools[0].installed.MatchString(withoutIt) {
		t.Fatalf("%q reads as installing xz", withoutIt)
	}

	if !imageTools[0].installed.MatchString("RUN apt-get install -y \\\n    xz-utils \\\n    curl\n") {
		t.Fatal("an apt line naming xz-utils is not read as installing it")
	}
}
