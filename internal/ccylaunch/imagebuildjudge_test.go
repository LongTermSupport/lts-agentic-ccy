package ccylaunch

// The judgements of the image build libraries (lib/image-build.bash, lib/image-build-lock.bash and
// lib/image-build-prune.bash), each called on its own with the engine and the build stubbed. The
// launches in imagebuildlaunch_test.go reach them only through a whole build; these name the answer
// of each one for each input, so a flipped comparison or a dropped step is a failure of its own.

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// judge runs script after the libraries, in a directory of its own named $D, and returns what it printed.
func judge(t *testing.T, libs []string, env []string, script string) bashResult {
	t.Helper()

	dir := t.TempDir()

	return runLibIn(t, dir, append([]string{"D=" + dir}, env...), libs, script)
}

func wantOut(t *testing.T, label string, got bashResult, want string) {
	t.Helper()

	if out := strings.TrimSpace(got.stdout); out != want {
		t.Errorf("%s: printed %q, want %q (stderr %q)", label, out, want, got.stderr)
	}
}

func TestAnImageChangedWhileWaitingIsOneWhoseIdIsNotTheRecordedOne(t *testing.T) {
	t.Parallel()

	const script = `container_cmd() { printf '%s\n' "$FAKE_ID"; return "${FAKE_RC:-0}"; }
ccy_image_changed claude-yolo:latest sha256:aaa; echo rc=$?`

	libs := []string{"image-build-lock"}

	wantOut(t, "the same id", judge(t, libs, []string{"FAKE_ID=sha256:aaa"}, script), "rc=1")
	wantOut(t, "another id", judge(t, libs, []string{"FAKE_ID=sha256:bbb"}, script), "rc=0")
	wantOut(t, "an engine that cannot say is not a change", judge(t, libs, []string{"FAKE_ID=sha256:bbb", "FAKE_RC=1"}, script), "rc=1")
}

func TestTheDailyUpdateIsSeenByTheClaudeCodeVersionTheImageAnswers(t *testing.T) {
	t.Parallel()

	const script = `container_cmd() { printf '%s\n' "$FAKE_PROBE"; return "${FAKE_RC:-0}"; }
CCY_LIMIT_ARGS=()
ccy_claude_is claude-yolo:latest 2.1.5; echo rc=$?`

	libs := []string{"image-build"}

	for _, c := range []struct {
		label, probe, rc, want string
	}{
		{"the version asked for", "2.1.5 (Claude Code)", "0", "rc=0"},
		{"another version", "2.1.6 (Claude Code)", "0", "rc=1"},
		{"an answer with no version in it", "no such entrypoint", "0", "rc=1"},
		{"the first version in the answer is the one judged", "node 20.1.1, claude 2.1.5", "0", "rc=1"},
		{"a run that failed, whatever it printed", "2.1.5 (Claude Code)", "1", "rc=1"},
	} {
		wantOut(t, c.label, judge(t, libs, []string{"FAKE_PROBE=" + c.probe, "FAKE_RC=" + c.rc}, script), c.want)
	}
}

func TestTheProjectImageIsCurrentOnlyWhenItsHashFilesSayItWasBuiltFromThisDockerfileAndBase(t *testing.T) {
	t.Parallel()

	const script = `ccy_image_exists() { [ -z "${NO_IMAGE:-}" ]; }
[ -n "${NO_HASH:-}" ] || printf %s H1 >"$D/hash"
[ -n "${NO_BASE:-}" ] || printf %s B1 >"$D/base"
ccy_project_image_current "${REASON:-a version bump}" proj-image "$D/hash" "${WANT_HASH:-H1}" "$D/base" "${WANT_BASE:-B1}"; echo rc=$?`

	libs := []string{"image-build"}

	for _, c := range []struct {
		label string
		env   []string
		want  string
	}{
		{"every file agrees", nil, "rc=0"},
		{"a launch for another reason takes the current image", []string{"REASON=a version bump"}, "rc=0"},
		{"a --rebuild never takes it", []string{"REASON=--rebuild flag"}, "rc=1"},
		{"an image the engine does not have", []string{"NO_IMAGE=1"}, "rc=1"},
		{"a Dockerfile hash that moved on", []string{"WANT_HASH=H2"}, "rc=1"},
		{"a base image that moved on", []string{"WANT_BASE=B2"}, "rc=1"},
		{"no Dockerfile hash file", []string{"NO_HASH=1"}, "rc=1"},
		{"no base image file", []string{"NO_BASE=1"}, "rc=1"},
	} {
		wantOut(t, c.label, judge(t, libs, c.env, script), c.want)
	}
}

func TestABaseImageBuildClearsTheUpdateCheckStampsOnlyWhenTheBuildSucceeded(t *testing.T) {
	t.Parallel()

	const script = `print_error() { echo "ERROR: $*" >&2; }
build_container_with_hash() { echo "built $1 $3"; return "${BUILD_RC:-0}"; }
IMAGE_NAME=claude-yolo:latest BASE_IMAGE_NAME=claude-yolo:base
DOCKERFILE_DIR="$D/context" VERSION_CHECK_CACHE="$D/stamps"
mkdir -p "$D/context" "$D/stamps"
[ -n "${NO_DOCKERFILE:-}" ] || : >"$D/context/Dockerfile"
: >"$D/stamps/one"
ccy_base_image_build --no-cache; echo rc=$?
if [ -e "$D/stamps" ]; then echo stamps=kept; else echo stamps=cleared; fi`

	libs := []string{"image-build"}

	got := judge(t, libs, nil, script)
	wantOut(t, "a build that succeeds", got, "built claude-yolo:latest --no-cache\n✓ Container image built\nrc=0\nstamps=cleared")

	got = judge(t, libs, []string{"BUILD_RC=1"}, script)
	wantOut(t, "a build that fails keeps the stamps", got, "built claude-yolo:latest --no-cache\nrc=1\nstamps=kept")

	got = judge(t, libs, []string{"NO_DOCKERFILE=1"}, script)
	wantOut(t, "no Dockerfile builds nothing", got, "rc=1\nstamps=kept")

	if !strings.Contains(got.stderr, "Dockerfile not found at") {
		t.Errorf("no Dockerfile: the refusal does not say so: %q", got.stderr)
	}
}

func TestAContextThatCannotBeHashedBuildsNothingAndJudgesNothing(t *testing.T) {
	t.Parallel()

	// context-hash fails and every other verb answers. An image with no hash label answers the hash
	// question with nothing, as an unanswered hash would read.
	const stubs = `fake_images() { [ "$1" != context-hash ] || return 3; echo 2.1.5; }
container_cmd() { case "$*" in *claude-yolo-version*) echo 1.0.0 ;; *inspect*) echo ;; *) echo "engine $1" ;; esac; }
CCY_CONTAINER_IMAGES=fake_images CCY_VERSION=0.9.9
mkdir -p "$D/context" && echo abc >"$D/context/source-commit" && : >"$D/context/Dockerfile"
`

	libs := []string{"common"}
	env := []string{"CCY_CONTAINER_ENGINE=true"}

	wantOut(t, "a build", judge(t, libs, env, stubs+`build_container_with_hash claude-yolo:latest "$D/context"; echo rc=$?`), "rc=3")
	wantOut(t, "a check of the image",
		judge(t, libs, env, stubs+`(validate_container_version claude-yolo:latest "$D/context/Dockerfile" 1.0.0); echo rc=$?`), "rc=1")
}

// fakeContainerImages stands in for the container-images command: it logs each call and answers
// `before` with a record, `replaced` and `stale` with the exit codes the case gives.
const fakeContainerImages = `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$D/images.log"
case "$3" in
before) echo "record"; exit "${BEFORE_RC:-0}" ;;
replaced) exit "${REPLACED_RC:-0}" ;;
stale) exit "${STALE_RC:-0}" ;;
esac
exit 99
`

func TestAPrunedBuildRecordsFirstAndReportsWhatItCouldNotRemoveWithoutFailingTheBuild(t *testing.T) {
	t.Parallel()

	const script = `build() { echo ran >>"$D/ran"; return "${BUILD_RC:-0}"; }
CCY_CONTAINER_IMAGES="$D/container-images" CONTAINER_ENGINE=podman CCY_VERSION=0.9.9
ccy_image_build_pruned lock claude-yolo build; echo rc=$?
if [ -e "$D/ran" ]; then echo build=ran; else echo build=not-run; fi
cat "$D/images.log"`

	libs := []string{"image-build-prune"}

	run := func(env ...string) bashResult {
		t.Helper()

		dir := t.TempDir()
		if err := rootfs.WriteFile(filepath.Join(dir, "container-images"), []byte(fakeContainerImages), 0o755); err != nil {
			t.Fatal(err)
		}

		return runLibIn(t, dir, append([]string{"D=" + dir}, env...), libs, script)
	}

	got := run()
	wantOut(t, "every step succeeds", got, "rc=0\nbuild=ran\n--engine podman before claude-yolo\n--engine podman replaced --lock lock claude-yolo /dev/stdin\n--engine podman stale --lock lock --yes 0.9.9")

	got = run("BEFORE_RC=1")
	wantOut(t, "a record that could not be made builds nothing", got, "rc=1\nbuild=not-run\n--engine podman before claude-yolo")

	if !strings.Contains(got.stderr, "could not record the images of claude-yolo before its build, so it was not built") {
		t.Errorf("a failed record: the refusal does not say so: %q", got.stderr)
	}

	got = run("BUILD_RC=5")
	wantOut(t, "a build that failed is its own failure and removes nothing", got, "rc=5\nbuild=ran\n--engine podman before claude-yolo")

	got = run("REPLACED_RC=3")
	if !strings.Contains(strings.TrimSpace(got.stdout), "rc=0\nbuild=ran") {
		t.Errorf("a removal the engine refused fails the build: %q", got.stdout)
	}

	if !strings.Contains(got.stderr, "were not removed (container-images exit 3); the daily prune removes them.") {
		t.Errorf("a removal the engine refused is not reported with its exit: %q", got.stderr)
	}

	got = run("STALE_RC=4")
	if !strings.Contains(got.stderr, "were not all removed (container-images exit 4).") {
		t.Errorf("a stale removal that failed is not reported with its exit: %q", got.stderr)
	}
}
