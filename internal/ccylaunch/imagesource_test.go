package ccylaunch

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// launcherDir is the directory a release carries the launcher and the image's Dockerfile in.
func launcherDir(t *testing.T) string {
	t.Helper()

	return filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-yolo")
}

func fileText(t *testing.T, path string) string {
	t.Helper()

	raw, err := rootfs.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(raw)
}

// The image build of a release must not reach into fedora-desktop: once that repository drops its
// copy of ccy, no commit there holds these sources (issue 156). It builds ccy's own commands from
// this repository, at the commit a release names in its source-commit file.
func TestTheImageBuildsFromThisRepositoryNotFedoraDesktop(t *testing.T) {
	dockerfile := fileText(t, filepath.Join(launcherDir(t), "Dockerfile"))

	if strings.Contains(dockerfile, "fedora-desktop.git") {
		t.Error("the Dockerfile fetches fedora-desktop: a release cannot build its own image once that tree is gone")
	}

	if !strings.Contains(dockerfile, "https://github.com/LongTermSupport/lts-agentic-ccy.git") {
		t.Error("the Dockerfile's builder stage does not fetch this repository")
	}
}

var (
	dockerfileTeamchat = regexp.MustCompile(`(?m)^ARG TEAMCHAT_VERSION="(v[0-9]+\.[0-9]+\.[0-9]+)"`)
	goModTeamchat      = regexp.MustCompile(`(?m)lts-agentic-teamchat (v[0-9]+\.[0-9]+\.[0-9]+)`)
)

// The teamchat in the image and the teamchat this module is built against are one release: a
// second pin to keep in step is a pin that drifts.
func TestTheImagesTeamchatIsTheReleaseGoModPins(t *testing.T) {
	dockerfile := dockerfileTeamchat.FindStringSubmatch(fileText(t, filepath.Join(launcherDir(t), "Dockerfile")))
	if dockerfile == nil {
		t.Fatal(`the Dockerfile has no ARG TEAMCHAT_VERSION="vX.Y.Z"`)
	}

	goMod := goModTeamchat.FindStringSubmatch(fileText(t, filepath.Join(modroot.Dir(t), "go.mod")))
	if goMod == nil {
		t.Fatal("go.mod requires no lts-agentic-teamchat release")
	}

	if dockerfile[1] != goMod[1] {
		t.Errorf("the image takes teamchat %s, go.mod pins %s", dockerfile[1], goMod[1])
	}
}

// Every release asset of the image's teamchat is pinned by checksum for both architectures.
func TestTheImagesTeamchatIsPinnedByChecksumForBothArchitectures(t *testing.T) {
	dockerfile := fileText(t, filepath.Join(launcherDir(t), "Dockerfile"))

	for _, arg := range []string{"TEAMCHAT_SHA256_AMD64", "TEAMCHAT_SHA256_ARM64"} {
		if !regexp.MustCompile(`(?m)^ARG ` + arg + `="[0-9a-f]{64}"`).MatchString(dockerfile) {
			t.Errorf("the Dockerfile has no 64-hex ARG %s", arg)
		}
	}
}

// The launcher's CCY_VERSION is the release version, which a release names without its v: the
// front, the launcher and the release tag are then one number (issue 156).
func TestTheLaunchersVersionIsAReleaseNumber(t *testing.T) {
	line := versionLine.FindStringSubmatch(fileText(t, filepath.Join(launcherDir(t), "claude-yolo")))
	if line == nil {
		t.Fatal("the launcher has no CCY_VERSION line")
	}

	if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(line[1]) {
		t.Errorf("CCY_VERSION is %q, want MAJOR.MINOR.PATCH, the release without its v", line[1])
	}
}
