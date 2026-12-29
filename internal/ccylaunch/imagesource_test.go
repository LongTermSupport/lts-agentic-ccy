package ccylaunch

import (
	"fmt"
	"io/fs"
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
	t.Parallel()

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
	t.Parallel()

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

// The seats' threads of questions and the registration fix need teamchat 0.1.24: an image that
// bundles an older one leaves every seat container without them, whatever the host runs.
func TestTheImagesTeamchatIsNotOlderThanTheOneTheSeatsNeed(t *testing.T) {
	t.Parallel()

	const wantMajor, wantMinor, wantPatch = 0, 1, 24

	dockerfile := dockerfileTeamchat.FindStringSubmatch(fileText(t, filepath.Join(launcherDir(t), "Dockerfile")))
	if dockerfile == nil {
		t.Fatal(`the Dockerfile has no ARG TEAMCHAT_VERSION="vX.Y.Z"`)
	}

	var major, minor, patch int
	if _, err := fmt.Sscanf(dockerfile[1], "v%d.%d.%d", &major, &minor, &patch); err != nil {
		t.Fatalf("the image's teamchat %q is not vX.Y.Z: %v", dockerfile[1], err)
	}

	got, want := [3]int{major, minor, patch}, [3]int{wantMajor, wantMinor, wantPatch}
	if got[0] < want[0] || (got[0] == want[0] && (got[1] < want[1] || (got[1] == want[1] && got[2] < want[2]))) {
		t.Errorf("the image bundles teamchat %s, the seats need v%d.%d.%d or newer", dockerfile[1], wantMajor, wantMinor, wantPatch)
	}
}

// Every release asset of the image's teamchat is pinned by checksum for both architectures.
func TestTheImagesTeamchatIsPinnedByChecksumForBothArchitectures(t *testing.T) {
	t.Parallel()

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
	t.Parallel()

	line := versionLine.FindStringSubmatch(fileText(t, filepath.Join(launcherDir(t), "claude-yolo")))
	if line == nil {
		t.Fatal("the launcher has no CCY_VERSION line")
	}

	if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(line[1]) {
		t.Errorf("CCY_VERSION is %q, want MAJOR.MINOR.PATCH, the release without its v", line[1])
	}
}

// The kit's plugin comes from the teamchat repository at one commit, which must be a full commit
// id: a branch or a short id would move or fail to fetch.
func TestTheImagesTeamchatKitIsTakenFromAFullCommit(t *testing.T) {
	t.Parallel()

	dockerfile := fileText(t, filepath.Join(launcherDir(t), "Dockerfile"))

	if !regexp.MustCompile(`(?m)^ARG TEAMCHAT_COMMIT="[0-9a-f]{40}"`).MatchString(dockerfile) {
		t.Error(`the Dockerfile has no ARG TEAMCHAT_COMMIT="<40 hex>"`)
	}

	if !strings.Contains(dockerfile, "cp -a /teamchat-src/plugin/. /out/optional/teamchat/") {
		t.Error("the builder stage does not put the teamchat plugin and settings.json into the kit")
	}
}

// What a release ships must be what its own Dockerfile and libraries expect (issue 157): no v1
// kit, which the Dockerfile refuses, and the one-key agent beside the libraries that run it.
func TestTheReleaseShipsNoV1KitAndTheAgentFilterBesideItsLibrary(t *testing.T) {
	t.Parallel()

	root := modroot.Dir(t)

	if _, err := rootfs.Stat(filepath.Join(root, "files", "opt", "claude-yolo", "optional", "agent-bus")); err == nil {
		t.Error("files/opt/claude-yolo/optional/agent-bus exists: the Dockerfile fails a build whose context holds the v1 kit")
	}

	if _, err := rootfs.Stat(filepath.Join(launcherDir(t), "lib", "ssh_agent_filter.py")); err != nil {
		t.Errorf("lib/ssh_agent_filter.py is not shipped beside lib/ssh-handling.bash: %v", err)
	}
}

// A tool that runs a shipped script leaves bytecode beside it; the tarball packs files/ whole, so
// a committed one ships (v0.1.2 did).
func TestTheReleaseShipsNoBytecode(t *testing.T) {
	t.Parallel()

	root := filepath.Join(modroot.Dir(t), "files")

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() && entry.Name() == "__pycache__" || strings.HasSuffix(path, ".pyc") {
			t.Errorf("%s ships in the tarball", path)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// teamchat refuses a kit file others can write at seat start, and git archive writes files 0664
// by default: the builder stage sets the modes itself, and the image build fails on a writable
// kit file, whatever put it there.
func TestTheImagesKitHasNoWritableFiles(t *testing.T) {
	t.Parallel()

	dockerfile := fileText(t, filepath.Join(launcherDir(t), "Dockerfile"))

	for _, want := range []string{
		"find /out/optional/teamchat -type d -exec chmod 755 {} +",
		"find /out/optional/teamchat -type f -exec chmod 644 {} +",
		"find /opt/claude-yolo/optional -perm /022",
	} {
		if !strings.Contains(dockerfile, want) {
			t.Errorf("the Dockerfile lacks %q", want)
		}
	}
}
