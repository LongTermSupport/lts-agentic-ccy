package ccylaunch

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports the launcher layer of scripts/test-ccy-image-build-lock.bash of fedora-desktop: the six forms
// in which the launcher calls the lock, the builds and in-place updates it runs under it, what a build
// removes, labels and records, and the checks on the commit an image is built from. The launch scripts
// run the launcher's own functions, cut out of it, beside the real libraries.

func TestImageBuildLockTheLauncherCallsTheLockInSixForms(t *testing.T) {
	t.Parallel()

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	for _, call := range []string{
		`ccy_image_build_locked "$IMAGE_NAME" ccy_base_image_current "$REQUIRED_CONTAINER_VERSION" -- ccy_base_image_build ""`,
		`ccy_image_build_locked "$IMAGE_NAME" false -- ccy_base_image_build --no-cache`,
		`ccy_image_build_locked "$IMAGE_NAME" ccy_base_image_current "$REQUIRED_CONTAINER_VERSION" -- ccy_base_image_build --no-cache`,
		`ccy_image_build_locked "$image_name" ccy_claude_is "$image_name" "$latest_version" -- update_claude_inplace "$image_name"`,
		`ccy_image_build_locked "$IMAGE_NAME" --unless-changed "$IMAGE_NAME" -- update_claude_inplace "$IMAGE_NAME"`,
		`ccy_image_build_locked "$PROJECT_IMAGE_NAME" "${project_current[@]}" -- run_project_build`,
		`project_current=(ccy_project_image_current "$rebuild_reason" "$PROJECT_IMAGE_NAME"`,
	} {
		if !strings.Contains(launcher, call) {
			t.Errorf("the launcher no longer calls the lock as %q", call)
		}
	}

	// The cut-out functions the update and project launches run are the launcher's own.
	for _, piece := range []string{"container_cmd commit", "remove_temp_container", "container_cmd build"} {
		if !strings.Contains(launcher, piece) {
			t.Errorf("the launcher has no %q", piece)
		}
	}
}

func TestImageBuildLockAVersionBumpMakesTwoLaunchesAtOnceRebuildOnce(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)

	want("the first launch", "0", strconv.Itoa(w.launch("base.bash", nil).code))
	w.setVersion("9.9.10")
	w.writeFile(filepath.Join(w.state, "builds.log"), "")

	a, b := w.race("base.bash", []string{iblSlowBuild, "TEST_VERSION=9.9.10"})

	want("the launches", "0 0", strconv.Itoa(a.code)+" "+strconv.Itoa(b.code))
	want("builds", "2", strconv.Itoa(len(w.builds())))
	want("images the launches ended on", "1", strconv.Itoa(distinct(a, b)))
	want("the version of the rebuilt image", "9.9.10", w.imageField("latest", 1))
}

// A file the image copies is a build input as much as the Dockerfile is.
func TestImageBuildLockAChangedContextFileRebuildsTheImageAndAnUncopiedOneDoesNot(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)
	dockerfile := filepath.Join(w.context, "Dockerfile")
	copied := filepath.Join(w.context, "copied.txt")

	w.writeFile(dockerfile, fileText(t, dockerfile)+"COPY copied.txt /copied\n")
	w.writeFile(copied, "one")
	want("the first launch", "0", strconv.Itoa(w.launch("base.bash", nil).code))

	w.writeFile(filepath.Join(w.state, "builds.log"), "")
	w.writeFile(filepath.Join(w.context, "uncopied.txt"), "x")
	want("a launch after an uncopied file changed", "0", strconv.Itoa(w.launch("base.bash", nil).code))
	want("its builds", "0", strconv.Itoa(len(w.builds())))

	w.writeFile(copied, "two")
	want("a launch after a copied file changed", "0", strconv.Itoa(w.launch("base.bash", nil).code))
	want("its builds", "2", strconv.Itoa(len(w.builds())))
}

func TestImageBuildLockRebuildClaudeWithNoImageMakesTwoLaunchesAtOnceBuildItOnce(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)
	a, b := w.race("base.bash", []string{iblSlowBuild}, "missing-for-claude")

	want("the launches", "0 0", strconv.Itoa(a.code)+" "+strconv.Itoa(b.code))
	want("builds", "2", strconv.Itoa(len(w.builds())))
	want("images the launches ended on", "1", strconv.Itoa(distinct(a, b)))
}

// builtWorld is a world with claude-yolo:latest built and an empty build log.
func builtWorld(t *testing.T) *iblWorld {
	t.Helper()

	w := newIblWorld(t)

	if code := w.launch("base.bash", []string{"TEST_BUILD_SLEEP=0"}).code; code != 0 {
		t.Fatalf("the first build exited %d", code)
	}

	w.writeFile(filepath.Join(w.state, "builds.log"), "")

	return w
}

func TestImageBuildLockTwoInPlaceUpdatesAtOnceCommitOnceAndBothUseItsImage(t *testing.T) {
	t.Parallel()

	w := builtWorld(t)
	want := newWant(t)
	a, b := w.race("update-launch.bash", []string{iblSlowBuild}, "restart")

	want("the launches", "0 0", strconv.Itoa(a.code)+" "+strconv.Itoa(b.code))
	want("commits", "1", strconv.Itoa(w.buildsOf("commit claude-yolo:latest")))
	want("images the launches ended on", "1", strconv.Itoa(distinct(a, b)))
}

func TestImageBuildLockTwoDailyUpdatesAtOnceCommitOnceJudgedByTheClaudeCodeVersion(t *testing.T) {
	t.Parallel()

	w := builtWorld(t)
	want := newWant(t)
	a, b := w.race("update-launch.bash", []string{iblSlowBuild}, "daily")

	want("the launches", "0 0", strconv.Itoa(a.code)+" "+strconv.Itoa(b.code))
	want("commits", "1", strconv.Itoa(w.buildsOf("commit claude-yolo:latest")))
	want("images the launches ended on", "1", strconv.Itoa(distinct(a, b)))
	want("the Claude Code version of the image", "2.0.1", w.imageField("latest", 3))

	// The image is now at the latest version, so a daily update leaves it as it is.
	want("a later daily update", "0", strconv.Itoa(w.launch("update-launch.bash", nil, "daily").code))
	want("commits after it", "1", strconv.Itoa(w.buildsOf("commit claude-yolo:latest")))
}

func TestImageBuildLockTwoProjectLaunchesAtOnceBuildTheProjectImageOnce(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)
	a, b := w.race("project.bash", []string{iblSlowBuild})

	want("the launches", "0 0", strconv.Itoa(a.code)+" "+strconv.Itoa(b.code))
	want("project builds", "1", strconv.Itoa(w.buildsOf("build claude-yolo:proj")))
	want("images the launches ended on", "1", strconv.Itoa(distinct(a, b)))

	sum := md5.Sum([]byte(fileText(t, filepath.Join(w.project, ".claude", "ccy", "Dockerfile"))))
	want("the hash file the build wrote under the lock", hex.EncodeToString(sum[:])[:16], strings.TrimSpace(fileText(t, filepath.Join(w.state, "proj-hash"))))

	if _, err := rootfs.Stat(filepath.Join(w.run, "ccy", "image-builds", "claude-yolo_proj.lock")); err != nil {
		t.Errorf("the project image has no lock of its own: %v", err)
	}

	// A --rebuild asks for a new build, so the check is never satisfied by the image already there.
	want("the --rebuild launch", "0", strconv.Itoa(w.launch("project.bash", nil, "--rebuild flag").code))
	want("project builds after it", "2", strconv.Itoa(w.buildsOf("build claude-yolo:proj")))
}

// removed is the images the fake engine was asked to remove, sorted.
func (w *iblWorld) removed() []string {
	w.t.Helper()

	raw, err := rootfs.ReadFile(filepath.Join(w.state, "removed.log"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		w.t.Fatal(err)
	}

	lines := strings.Fields(string(raw))
	slices.Sort(lines)

	return lines
}

func TestImageBuildLockARebuildRemovesTheImagesItReplacedAndSaysSo(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)

	want("the first build", "0", strconv.Itoa(w.launch("base.bash", []string{"TEST_BUILD_SLEEP=0"}).code))
	want("what a first build replaced", "0", strconv.Itoa(len(w.removed())))

	oldLatest, oldBase := w.imageField("latest", 0), w.imageField("base", 0)
	rebuild := w.launch("base.bash", []string{"TEST_BUILD_SLEEP=0"}, "force")
	wantRemoved := []string{oldBase, oldLatest}

	slices.Sort(wantRemoved)

	want("the rebuild", "0", strconv.Itoa(rebuild.code))
	want("the images it removed", strings.Join(wantRemoved, " "), strings.Join(w.removed(), " "))

	if !strings.Contains(rebuild.stderr(), "removed image "+oldLatest[:12]+" (was localhost/claude-yolo:latest)") {
		t.Errorf("the rebuild did not say it removed the old :latest: %q", rebuild.stderr())
	}

	// An in-place update replaces :latest only.
	w.writeFile(filepath.Join(w.state, "removed.log"), "")

	oldLatest = w.imageField("latest", 0)

	want("the in-place update", "0", strconv.Itoa(w.launch("update-launch.bash", []string{"TEST_BUILD_SLEEP=0"}, "restart").code))
	want("the images it removed", oldLatest, strings.Join(w.removed(), " "))
}

func TestImageBuildLockEveryBuildAndInPlaceUpdateLabelsItsImageWithTheCcyVersion(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)

	if !regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`).MatchString(w.version) {
		t.Fatalf("the launcher's CCY_VERSION is %q", w.version)
	}

	quick := []string{"TEST_BUILD_SLEEP=0"}

	want("the base build", "0", strconv.Itoa(w.launch("base.bash", quick).code))
	want("the base build's :latest", w.version, w.imageField("latest", 4))
	want("the base build's :base", w.version, w.imageField("base", 4))

	// The fake commit labels from the --change it is given, so a label left out of the update shows.
	w.writeFile(filepath.Join(w.state, "images", "claude-yolo_latest"), strings.Repeat("0", 64)+" 9.9.9 x 2.0.0\n")
	want("the in-place update", "0", strconv.Itoa(w.launch("update-launch.bash", quick, "restart").code))
	want("the update's :latest", w.version, w.imageField("latest", 4))

	want("the project build", "0", strconv.Itoa(w.launch("project.bash", quick).code))
	want("the project image", w.version, w.imageField("proj", 4))
}

func TestImageBuildLockAFailedRebuildRemovesNothing(t *testing.T) {
	t.Parallel()

	w := builtWorld(t)
	want := newWant(t)

	w.writeFile(filepath.Join(w.state, "build-fails"), "")

	want("the launch", "1", strconv.Itoa(w.launch("base.bash", []string{"TEST_BUILD_SLEEP=0"}, "force").code))
	want("the images removed", "0", strconv.Itoa(len(w.removed())))

	// An exit of 1 with nothing removed also holds if the rebuild never started.
	if len(w.builds()) == 0 {
		t.Error("the rebuild was never attempted")
	}
}

func TestImageBuildLockASelfPruneThatFailsAfterTheBuildDoesNotFailTheLaunch(t *testing.T) {
	t.Parallel()

	w := builtWorld(t)
	want := newWant(t)

	w.writeFile(filepath.Join(w.state, "ps-fails"), "")

	rebuild := w.launch("base.bash", []string{"TEST_BUILD_SLEEP=0"}, "force")

	want("the launch", "0", strconv.Itoa(rebuild.code))
	want("its last line", "ready "+w.imageField("latest", 0)+"\n", lastLine(rebuild.stdout()))
	want("the images removed", "0", strconv.Itoa(len(w.removed())))

	if !strings.Contains(rebuild.stderr(), "the images the build of claude-yolo replaced were not removed (container-images exit 1)") {
		t.Errorf("the failed prune was not reported: %q", rebuild.stderr())
	}

	w.writeFile(filepath.Join(w.state, "builds.log"), "")

	want("an in-place update", "0", strconv.Itoa(w.launch("update-launch.bash", []string{"TEST_BUILD_SLEEP=0"}, "restart").code))
	want("its commits", "1", strconv.Itoa(w.buildsOf("commit claude-yolo:latest")))
}

func TestImageBuildLockALaunchThatCannotRecordTheImagesBeforeItsBuildDoesNotBuildAndFreesTheLock(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)
	refused := w.launch("base.bash", []string{"TEST_BUILD_SLEEP=0", "CCY_CONTAINER_IMAGES=" + filepath.Join(w.scratch, "no-such-command")}, "force")

	want("the launch", "1", strconv.Itoa(refused.code))
	want("builds", "0", strconv.Itoa(len(w.builds())))
	want("the lock is free", "true", strconv.FormatBool(w.lockFree()))

	if !strings.Contains(refused.stderr(), "could not record the images of claude-yolo before its build") {
		t.Errorf("the launch did not say why: %q", refused.stderr())
	}
}

func TestImageBuildLockBothBuildsAreGivenTheSourceCommitOfTheContext(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)

	want("the launch", "0", strconv.Itoa(w.launch("base.bash", []string{"TEST_BUILD_SLEEP=0"}, "force").code))
	want("the commits the two builds were given", iblSourceCommit+" "+iblSourceCommit, strings.Join(strings.Fields(fileText(t, filepath.Join(w.state, "commits.log"))), " "))
}

func TestImageBuildLockBothBuildsInstallTheClaudeCodeVersionTheHostNames(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)

	want("the launch", "0", strconv.Itoa(w.launch("base.bash", []string{"TEST_BUILD_SLEEP=0"}, "force").code))
	want("the versions the two builds were given", "2.1.300 2.1.300", strings.Join(strings.Fields(fileText(t, filepath.Join(w.state, "claude-versions.log"))), " "))
}

func TestImageBuildLockWithNoSourceCommitTheLaunchFailsNamesTheFileAndBuildsNothing(t *testing.T) {
	t.Parallel()

	w := newIblWorld(t)
	want := newWant(t)
	missing := filepath.Join(w.context, "source-commit")

	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}

	refused := w.launch("base.bash", []string{"TEST_BUILD_SLEEP=0"}, "force")

	want("the launch", "1", strconv.Itoa(refused.code))
	want("builds", "0", strconv.Itoa(len(w.builds())))

	if !strings.Contains(refused.stderr(), missing) {
		t.Errorf("the launch did not name %s: %q", missing, refused.stderr())
	}
}

// stageOf is the lines of the Dockerfile from the FROM of the named stage to the next FROM.
func stageOf(t *testing.T, dockerfile, name string) string {
	t.Helper()

	var stage []string

	in := false

	for _, line := range strings.Split(dockerfile, "\n") {
		if strings.HasPrefix(line, "FROM ") {
			in = strings.HasSuffix(line, " AS "+name)
		}

		if in {
			stage = append(stage, line)
		}
	}

	if len(stage) == 0 {
		t.Fatalf("the Dockerfile has no stage %s", name)
	}

	return strings.Join(stage, "\n")
}

func TestImageBuildLockTheImageCarriesItsImageSourceCommitUnderNoNameThatReadsAsTheCheckoutsCommit(t *testing.T) {
	t.Parallel()

	full := stageOf(t, fileText(t, filepath.Join(launcherDir(t), "Dockerfile")), "full")
	ok := newWantTrue(t)

	ok("the image is labelled with its image-source commit", strings.Contains(full, `LABEL ccy-image-source-commit="${CCY_SOURCE_COMMIT}"`))
	ok("under no other name for it", !strings.Contains(full, "LABEL ccy-source-commit="))
}

func TestImageBuildLockTheImageLabelsTheClaudeCodeVersionItsInstallAskedFor(t *testing.T) {
	t.Parallel()

	dockerfile := fileText(t, filepath.Join(launcherDir(t), "Dockerfile"))
	ok := newWantTrue(t)

	ok("the label follows the install it describes", strings.Contains(dockerfile,
		`RUN npm install -g "@anthropic-ai/claude-code@${CLAUDE_CODE_VERSION}"`+"\n"+
			`LABEL claude-code-version="${CLAUDE_CODE_VERSION}"`+"\n"))
}

func TestImageBuildLockTheBuilderChecksTheTeamchatBinaryAgainstThePinOfItsArchitecture(t *testing.T) {
	t.Parallel()

	builder := stageOf(t, fileText(t, filepath.Join(launcherDir(t), "Dockerfile")), "ccy-builder")
	ok := newWantTrue(t)
	download := strings.Index(builder, `-o /out/optional/teamchat/bin/teamchat`)
	check := strings.Index(builder, `echo "${teamchat_sha}  /out/optional/teamchat/bin/teamchat" | sha256sum -c -`)

	ok("the binary is downloaded", download >= 0)
	ok("its checksum is checked after the download", download >= 0 && check > download)
	ok("amd64 takes the amd64 pin", strings.Contains(builder, `amd64) teamchat_sha="${TEAMCHAT_SHA256_AMD64}"`))
	ok("arm64 takes the arm64 pin", strings.Contains(builder, `arm64) teamchat_sha="${TEAMCHAT_SHA256_ARM64}"`))
	ok("a failed check fails the build", strings.Contains(builder, "RUN set -euo pipefail;") && check >= 0 && !strings.Contains(builder[check:], "||"))
}
