package ccylaunch

// Ports scripts/test-ccy-image-build-lock.bash of fedora-desktop: ccy's image build lock
// (lib/image-build-lock.bash: the lock, its record and the wait), the checks a launch re-runs once
// it holds the lock (lib/image-build.bash), the self-prune every build runs under it
// (lib/image-build-prune.bash), and the launcher's own project build and in-place update, lifted out
// of it and run under the lock.
//
// Two ccy sessions started at the same moment each rebuilt the container image. Only one launch may
// build an image at a time; every other waits for that build to finish and then uses its result
// without building again. The fake podman here builds slowly, writes every build and commit to a
// log, and keeps its images as files, so each race is a real one: every launch is its own bash
// process, the lock is a real flock and the wait a real wait. `ccy --build-lock`, the Go front that
// shows and stops a hung build, has its own tests in buildlock_test.go.

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// An image is a file in $TEST_STATE/images holding "<id> <version> <hash> <Claude Code version>
// <ccy-version label>": a build has Claude Code 2.0.0, a commit (the in-place update) 2.0.1, and
// `run --entrypoint claude <image> --version` says which. `build` and `commit` append a line to
// builds.log naming the image and the launch (its parent, the launcher's bash), sleep
// $TEST_BUILD_SLEEP, then write the image; `build` fails when $TEST_STATE/build-fails exists, and
// with $TEST_BUILD_LINGER leaves a child behind that outlives it, as podman's pause process can.
const lockFakePodman = `#!/usr/bin/env bash
set -euo pipefail
echo "$$" >>"$TEST_STATE/podman.pids"
img_file() { printf '%s/images/%s' "$TEST_STATE" "${1//[:\/]/_}"; }
new_id() { printf '%064d' "$RANDOM$RANDOM$RANDOM"; }
case "$1" in
info) echo true ;;
images)
    sep=""
    [ "${3:-}" != json ] || printf '['
    for f in "$TEST_STATE"/images/claude-yolo_*; do
        [ -f "$f" ] || continue
        read -r id version _ _ ccyv <"$f"
        name="localhost/claude-yolo:${f##*/claude-yolo_}"
        if [ "${3:-}" != json ]; then echo "$name sha256:$id" && continue; fi
        printf '%s{"Id":"%s","Names":["%s"],"Labels":{"claude-yolo-version":"%s"%s},"Created":0}' \
            "$sep" "$id" "$name" "$version" "${ccyv:+,\"ccy-version\":\"$ccyv\"}"
        sep=","
    done
    [ "${3:-}" != json ] || printf ']\n' ;;
ps) if [ -e "$TEST_STATE/ps-fails" ]; then echo "Error: the storage is locked" >&2; exit 125; fi
    if [ "${!#}" = json ] && [ -f "$TEST_STATE/containers.json" ]; then cat "$TEST_STATE/containers.json"
    elif [ "${!#}" = json ]; then echo '[]'; fi ;;
image)
    if [ "$2" = inspect ] && [ "${4:-}" = json ]; then
        shift 4
        sep="" && printf '['
        for ref in "$@"; do printf '%s{"Id":"%s","RootFS":{"Layers":["sha256:%s"]}}' "$sep" "$ref" "$ref" && sep=","; done
        printf ']\n' && exit 0
    fi
    if [ "$2" = rm ] && [ -e "$TEST_STATE/rm-refuses" ]; then echo "Error: image has dependent child images" >&2; exit 2; fi
    if [ "$2" = rm ]; then echo "$3" >>"$TEST_STATE/removed.log" && exit 0; fi
    shift 2
    format="" name=""
    while [ $# -gt 0 ]; do
        case "$1" in
        --format) format="$2"; shift 2 ;;
        *) name="$1"; shift ;;
        esac
    done
    f="$(img_file "$name")"
    [ -f "$f" ] || { echo "Error: $name: image not known" >&2; exit 125; }
    read -r id version hash claude _ <"$f"
    case "$format" in
    *claude-yolo-version*) echo "$version" ;;
    *dockerfile-hash*) echo "$hash" ;;
    *.Id*) echo "$id" ;;
    *) echo "[]" ;;
    esac ;;
build)
    shift
    tag="" hash="" dockerfile="" ctx="" ccyv=""
    while [ $# -gt 0 ]; do
        case "$1" in
        -t) tag="$2"; shift 2 ;;
        --label) case "$2" in ccy-version=*) ccyv="${2#ccy-version=}" ;; esac; shift 2 ;;
        -f) dockerfile="$2"; shift 2 ;;
        --build-arg)
            case "$2" in
            DOCKERFILE_HASH=*) hash="${2#DOCKERFILE_HASH=}" ;;
            CCY_SOURCE_COMMIT=*) echo "${2#CCY_SOURCE_COMMIT=}" >>"$TEST_STATE/commits.log" ;;
            esac
            shift 2 ;;
        --target) shift 2 ;;
        --*) shift ;;
        *) ctx="$1"; shift ;;
        esac
    done
    [ -n "$dockerfile" ] || dockerfile="$ctx/Dockerfile"
    version="$(awk -F'"' '/^LABEL claude-yolo-version=/ {print $2}' "$dockerfile")"
    echo "build $tag by $PPID" >>"$TEST_STATE/builds.log"
    if [ -n "${TEST_BUILD_LINGER:-}" ]; then
        sleep 300 </dev/null >>"$TEST_STATE/linger.log" 2>&1 &
        echo "$!" >"$TEST_STATE/linger.pid"
    fi
    sleep "${TEST_BUILD_SLEEP:-0}"
    if [ -e "$TEST_STATE/build-fails" ]; then echo "Error: the build failed" >&2; exit 1; fi
    printf '%s %s %s 2.0.0 %s\n' "$(new_id)" "${version:-0}" "${hash:-unknown}" "$ccyv" >"$(img_file "$tag")" ;;
run)
    if [ "${!#}" = --version ]; then
        args=("$@")
        read -r id version hash claude _ <"$(img_file "${args[$# - 2]}")"
        echo "$claude (Claude Code)"
    fi ;;
commit)
    image="${!#}" ccyv=""
    for arg in "$@"; do case "$arg" in "LABEL ccy-version="*) ccyv="${arg#LABEL ccy-version=}" ;; esac; done
    echo "commit $image by $PPID" >>"$TEST_STATE/builds.log"
    sleep "${TEST_BUILD_SLEEP:-0}"
    f="$(img_file "$image")"
    read -r id version hash claude _ <"$f"
    printf '%s %s %s 2.0.1 %s\n' "$(new_id)" "$version" "$hash" "$ccyv" >"$f" ;;
rm) ;;
*) echo "fake podman: unexpected call: $*" >&2; exit 97 ;;
esac
`

// One launch's base image step, as the launcher runs it. $1 is the check (current: the launcher's
// own; force: a --rebuild, which always builds). Prints "ready <image id>".
const lockBaseLaunch = `source "$LIB_DIR/common.bash" || exit 90
source "$LIB_DIR/image-build-lock.bash" || exit 91
source "$LIB_DIR/image-build.bash" || exit 92
IMAGE_NAME=claude-yolo:latest
BASE_IMAGE_NAME=claude-yolo:base
DOCKERFILE_DIR="$TEST_CONTEXT"
REQUIRED_CONTAINER_VERSION="${TEST_VERSION:-9.9.9}"
VERSION_CHECK_CACHE="$TEST_STATE/update-checks"
set -e
if [ "${1:-current}" = force ]; then
    ccy_image_build_locked "$IMAGE_NAME" false -- ccy_base_image_build --no-cache
elif [ "$1" = missing-for-claude ]; then
    ccy_image_build_locked "$IMAGE_NAME" ccy_base_image_current "$REQUIRED_CONTAINER_VERSION" -- ccy_base_image_build --no-cache
else
    ccy_image_build_locked "$IMAGE_NAME" ccy_base_image_current "$REQUIRED_CONTAINER_VERSION" -- ccy_base_image_build ""
fi
echo "ready $(podman image inspect "$IMAGE_NAME" --format '{{.Id}}')"
`

// One launch's in-place update of claude-yolo:latest. restart: as the restart path and
// --rebuild=claude run it (--unless-changed). daily: as auto_update_claude_code runs it, which has
// asked the image's Claude Code version and the latest one first (ccy_claude_is).
const lockUpdateLaunch = `source "$LIB_DIR/common.bash" || exit 90
source "$LIB_DIR/image-build-lock.bash" || exit 91
source "$LIB_DIR/image-build.bash" || exit 92
debug() { :; }
source "$TEST_UPDATE" || exit 93
set -e
if [ "$1" = daily ]; then
    podman run --rm --entrypoint claude claude-yolo:latest --version
    ccy_image_build_locked claude-yolo:latest ccy_claude_is claude-yolo:latest 2.0.1 -- update_claude_inplace claude-yolo:latest
else
    ccy_image_build_locked claude-yolo:latest --unless-changed claude-yolo:latest -- update_claude_inplace claude-yolo:latest
fi
echo "ready $(podman image inspect claude-yolo:latest --format '{{.Id}}')"
`

// One launch's project image step: the launcher's check and its own build function.
const lockProjectLaunch = `source "$LIB_DIR/common.bash" || exit 90
source "$LIB_DIR/image-build-lock.bash" || exit 91
source "$LIB_DIR/image-build.bash" || exit 92
source "$TEST_PROJECT_BUILD" || exit 93
cd "$TEST_PROJECT" || exit 94
PROJECT_IMAGE_NAME=claude-yolo:proj
PROJECT_DOCKERFILE=.claude/ccy/Dockerfile
PROJECT_DOCKERFILE_HASH_FILE="$TEST_STATE/proj-hash"
PROJECT_BASE_IMAGE_FILE="$TEST_STATE/proj-base"
current_project_hash="$(md5sum "$PROJECT_DOCKERFILE" | cut -c1-16)"
project_dockerfile_hash="$current_project_hash"
current_base_image=base-id-1
rebuild_reason="${1:-first time}"
build_log="$(mktemp "$TEST_STATE/build-XXXXXX.log")"
set -e
ccy_image_build_locked "$PROJECT_IMAGE_NAME" ccy_project_image_current "$rebuild_reason" "$PROJECT_IMAGE_NAME" \
    "$PROJECT_DOCKERFILE_HASH_FILE" "$current_project_hash" "$PROJECT_BASE_IMAGE_FILE" "$current_base_image" -- run_project_build
echo "ready $(podman image inspect "$PROJECT_IMAGE_NAME" --format '{{.Id}}')"
`

const lockSourceCommit = "0123456789abcdef0123456789abcdef01234567"

type lockWorld struct {
	t                              *testing.T
	scratch, bin, state, home, run string
	context, project, lockFile     string
	ccyVersion                     string
	waiting                        sync.WaitGroup
	started                        []*lockProc
}

type lockProc struct {
	cmd         *exec.Cmd
	out, errOut bytes.Buffer
	done        chan struct{}
	rc          int
}

type lockResult struct {
	rc       int
	out, err string
}

// lift cuts a function out of text: from the line that matches start through the first line that is
// a closing brace indented as the opening line is.
func lift(t *testing.T, text, start string) string {
	t.Helper()

	opening := regexp.MustCompile(start)
	lines := strings.Split(text, "\n")

	for i, line := range lines {
		if !opening.MatchString(line) {
			continue
		}

		closing := line[:len(line)-len(strings.TrimLeft(line, " "))] + "}"

		for j := i; j < len(lines); j++ {
			if lines[j] == closing {
				return strings.Join(lines[i:j+1], "\n") + "\n"
			}
		}
	}

	t.Fatalf("the launcher has no function matching %q", start)

	return ""
}

func newLockWorld(t *testing.T) *lockWorld {
	t.Helper()

	lib := filepath.Join(launcherDir(t), "lib")
	for _, f := range []string{"common", "image-build-lock", "image-build", "image-build-prune"} {
		fileText(t, filepath.Join(lib, f+".bash"))
	}

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
	scratch := t.TempDir()
	w := &lockWorld{
		t: t, scratch: scratch, bin: filepath.Join(scratch, "bin"), state: filepath.Join(scratch, "state"),
		home: filepath.Join(scratch, "home"), run: filepath.Join(scratch, "run"), context: filepath.Join(scratch, "context"),
		project: filepath.Join(scratch, "project"),
	}
	w.lockFile = filepath.Join(w.run, "ccy", "image-builds", "claude-yolo_latest.lock")

	for _, dir := range []string{w.bin, w.context, filepath.Join(w.project, ".claude", "ccy")} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	w.build("./cmd/container-images", "container-images")
	w.write(filepath.Join(w.bin, "podman"), lockFakePodman, 0o755)
	w.write(filepath.Join(scratch, "base.bash"), lockBaseLaunch, 0o600)
	w.write(filepath.Join(scratch, "update-launch.bash"), lockUpdateLaunch, 0o600)
	w.write(filepath.Join(scratch, "project.bash"), lockProjectLaunch, 0o600)
	w.write(filepath.Join(scratch, "update.bash"),
		lift(t, launcher, `^update_claude_inplace[(][)] [{]$`)+lift(t, launcher, `^remove_temp_container[(][)] [{]$`), 0o600)
	w.write(filepath.Join(scratch, "project-build.bash"), lift(t, launcher, `^ +run_project_build[(][)] [{]$`), 0o600)
	w.write(filepath.Join(w.project, ".claude", "ccy", "Dockerfile"), "FROM claude-yolo:latest\nRUN true\n", 0o600)

	version := regexp.MustCompile(`(?m)^CCY_VERSION="([^"]*)"`).FindStringSubmatch(launcher)
	if version == nil {
		t.Fatal("the launcher has no CCY_VERSION line")
	}

	w.ccyVersion = version[1]

	t.Cleanup(w.cleanup)

	return w
}

func (w *lockWorld) write(path, text string, mode os.FileMode) {
	w.t.Helper()

	if err := rootfs.WriteFile(path, []byte(text), mode); err != nil {
		w.t.Fatal(err)
	}
}

func (w *lockWorld) build(pkg, name string) {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), allowedBuildTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-o", filepath.Join(w.bin, name), pkg)
	cmd.Dir = modroot.Dir(w.t)

	if raw, err := cmd.CombinedOutput(); err != nil {
		w.t.Fatalf("%s does not build: %v\n%s", name, err, raw)
	}
}

// killFakes ends every fake podman and the child a build left behind.
func (w *lockWorld) killFakes() {
	w.t.Helper()

	for _, name := range []string{"podman.pids", "linger.pid"} {
		path := filepath.Join(w.state, name)
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			continue
		}

		for _, field := range strings.Fields(fileText(w.t, path)) {
			pid, err := strconv.Atoi(field)
			if err != nil {
				w.t.Fatalf("%s holds %q: %v", path, field, err)
			}

			if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
				w.t.Fatalf("kill %d: %v", pid, err)
			}
		}
	}
}

func (w *lockWorld) cleanup() {
	for _, p := range w.started {
		if err := p.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			w.t.Errorf("kill a launch: %v", err)
		}
	}

	w.waiting.Wait()
	w.killFakes()
}

// reset makes a clean world: no images, no builds, the store confirmed clean, a Dockerfile of the
// version the launches require and the source commit the play writes beside it.
func (w *lockWorld) reset() {
	const version = "9.9.9"

	w.t.Helper()

	w.killFakes()

	for _, dir := range []string{w.state, w.run, w.home} {
		if err := os.RemoveAll(dir); err != nil {
			w.t.Fatal(err)
		}
	}

	for _, dir := range []string{filepath.Join(w.state, "images"), filepath.Join(w.home, ".local", "state", "fedora-desktop")} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			w.t.Fatal(err)
		}
	}

	if err := os.Mkdir(w.run, 0o700); err != nil {
		w.t.Fatal(err)
	}

	w.write(w.cleanMarker(), "clean\n", 0o600)
	w.write(filepath.Join(w.state, "builds.log"), "", 0o600)
	w.write(filepath.Join(w.context, "Dockerfile"), "FROM scratch\nLABEL claude-yolo-version=\""+version+"\"\n", 0o600)
	w.write(filepath.Join(w.context, "source-commit"), lockSourceCommit+"\n", 0o600)
}

// cleanMarker is what play-podman.yml writes once root's probe finds the store clean; without it the
// self-prune removes nothing.
func (w *lockWorld) cleanMarker() string {
	return filepath.Join(w.home, ".local", "state", "fedora-desktop", "container-images.store-clean")
}

func (w *lockWorld) env(extra ...string) []string {
	base := []string{
		"LIB_DIR=" + filepath.Join(launcherDir(w.t), "lib"), "HOME=" + w.home, "TEST_STATE=" + w.state,
		"TEST_CONTEXT=" + w.context, "XDG_RUNTIME_DIR=" + w.run, "CCY_IMAGE_BUILD_REPORT_SECONDS=1",
		"PATH=" + w.bin + ":" + os.Getenv("PATH"), "CCY_VERSION=" + w.ccyVersion, "TEST_BUILD_SLEEP=2",
		"TEST_UPDATE=" + filepath.Join(w.scratch, "update.bash"),
		"TEST_PROJECT_BUILD=" + filepath.Join(w.scratch, "project-build.bash"), "TEST_PROJECT=" + w.project,
	}

	return append(append(inherited(), base...), extra...)
}

// start begins a launch (a script of the world with its arguments) and returns at once.
func (w *lockWorld) start(extra []string, script string, args ...string) *lockProc {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), 60*time.Second)
	p := &lockProc{cmd: exec.CommandContext(ctx, "bash", append([]string{filepath.Join(w.scratch, script)}, args...)...), done: make(chan struct{})}
	p.cmd.Dir = w.scratch
	p.cmd.Env = w.env(extra...)
	p.cmd.Stdout, p.cmd.Stderr = &p.out, &p.errOut

	if err := p.cmd.Start(); err != nil {
		cancel()
		w.t.Fatalf("bash did not start: %v", err)
	}

	w.started = append(w.started, p)
	w.waiting.Add(1)

	go func() {
		defer w.waiting.Done()
		defer cancel()
		defer close(p.done)

		if err := p.cmd.Wait(); err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				p.rc = exit.ExitCode()
			} else {
				p.rc = -1
			}
		}
	}()

	return p
}

func (p *lockProc) wait() lockResult {
	<-p.done

	return lockResult{rc: p.rc, out: p.out.String(), err: p.errOut.String()}
}

func (p *lockProc) alive() bool {
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

// launch runs a launch to its end.
func (w *lockWorld) launch(extra []string, script string, args ...string) lockResult {
	w.t.Helper()

	return w.start(extra, script, args...).wait()
}

// race runs two launches of the script at once.
func (w *lockWorld) race(script string, args ...string) (a, b lockResult) {
	w.t.Helper()

	first := w.start(nil, script, args...)
	second := w.start(nil, script, args...)

	return first.wait(), second.wait()
}

// waitFor waits up to ten seconds for text to appear in the file.
func (w *lockWorld) waitFor(path, text string) {
	w.t.Helper()

	for range 100 {
		if raw, err := rootfs.ReadFile(path); err == nil && strings.Contains(string(raw), text) {
			return
		}

		time.Sleep(100 * time.Millisecond)
	}

	w.t.Fatalf("gave up waiting for %q in %s", text, path)
}

func (w *lockWorld) lines(name string) []string {
	w.t.Helper()

	path := filepath.Join(w.state, name)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}

	var out []string

	for _, line := range strings.Split(fileText(w.t, path), "\n") {
		if line != "" {
			out = append(out, line)
		}
	}

	return out
}

func (w *lockWorld) builds() int { return len(w.lines("builds.log")) }

// buildsOf counts the lines of builds.log that start with prefix.
func (w *lockWorld) buildsOf(prefix string) int {
	count := 0

	for _, line := range w.lines("builds.log") {
		if strings.HasPrefix(line, prefix) {
			count++
		}
	}

	return count
}

func (w *lockWorld) truncate(name string) { w.write(filepath.Join(w.state, name), "", 0o600) }

// distinct is how many different images the launches ended on ("ready <id>").
func distinct(results ...lockResult) int {
	seen := map[string]bool{}

	for _, r := range results {
		for _, line := range strings.Split(r.out, "\n") {
			if strings.HasPrefix(line, "ready ") {
				seen[line] = true
			}
		}
	}

	return len(seen)
}

// imageField is field n (1 is the id) of the image file of a tag of the fake engine.
func (w *lockWorld) imageField(tag string, n int) string {
	w.t.Helper()

	fields := strings.Fields(fileText(w.t, filepath.Join(w.state, "images", "claude-yolo_"+tag)))
	if len(fields) < n {
		return ""
	}

	return fields[n-1]
}

func (w *lockWorld) lockFree() bool {
	w.t.Helper()

	return exec.CommandContext(w.t.Context(), "flock", "-n", w.lockFile, "true").Run() == nil
}

func (w *lockWorld) recordSize() int {
	w.t.Helper()

	return len(fileText(w.t, w.lockFile))
}

func (w *lockWorld) removed() []string {
	lines := w.lines("removed.log")
	sort.Strings(lines)

	return lines
}

func ok(t *testing.T, label string, r lockResult) {
	t.Helper()

	if r.rc != 0 {
		t.Errorf("%s: status %d\n%s", label, r.rc, r.err)
	}
}

func TestTheLauncherCallsTheLockTheWayTheseLaunchesDo(t *testing.T) {
	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	for _, line := range []string{
		`ccy_image_build_locked "$IMAGE_NAME" ccy_base_image_current "$REQUIRED_CONTAINER_VERSION" -- ccy_base_image_build ""`,
		`ccy_image_build_locked "$IMAGE_NAME" false -- ccy_base_image_build --no-cache`,
		`ccy_image_build_locked "$IMAGE_NAME" ccy_base_image_current "$REQUIRED_CONTAINER_VERSION" -- ccy_base_image_build --no-cache`,
		`ccy_image_build_locked "$image_name" ccy_claude_is "$image_name" "$latest_version" -- update_claude_inplace "$image_name"`,
		`ccy_image_build_locked "$IMAGE_NAME" --unless-changed "$IMAGE_NAME" -- update_claude_inplace "$IMAGE_NAME"`,
		`project_current=(ccy_project_image_current "$rebuild_reason" "$PROJECT_IMAGE_NAME"`,
		`ccy_image_build_locked "$PROJECT_IMAGE_NAME" "${project_current[@]}" -- run_project_build`,
	} {
		has(t, "the launcher calls: "+line[:min(60, len(line))], launcher, line, true)
	}

	w := newLockWorld(t)
	has(t, "update_claude_inplace was found in the launcher", fileText(t, filepath.Join(w.scratch, "update.bash")), "container_cmd commit", true)
	has(t, "run_project_build was found in the launcher", fileText(t, filepath.Join(w.scratch, "project-build.bash")), "container_cmd build", true)
}

func TestTwoLaunchesAtOnceBuildTheMissingImageOnce(t *testing.T) {
	w := newLockWorld(t)
	w.reset()
	w.write(filepath.Join(w.state, "update-checks"), "stale\n", 0o600)

	a, b := w.race("base.bash")
	ok(t, "launch a", a)
	ok(t, "launch b", b)

	if _, err := os.Stat(filepath.Join(w.state, "update-checks")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a base build leaves the version-check cache in place: %v", err)
	}

	eq(t, "one build_container_with_hash: the base stage and the full image, once", w.builds(), 2)

	launches := map[string]bool{}

	for _, line := range w.lines("builds.log") {
		launches[strings.Fields(line)[3]] = true
	}

	eq(t, "both builds by one launch", len(launches), 1)
	eq(t, "both launches use the same image", distinct(a, b), 1)

	waited := a.err + b.err
	has(t, "the waiter said whose build it waits for", waited, "to finish building claude-yolo:latest", true)
	has(t, "the waiter was told how to stop it", waited, "ccy --build-lock", true)
	has(t, "the waiter said it used the holder's image", waited, "claude-yolo:latest was built while this launch waited", true)
	has(t, "nothing on stdout but the result", a.out, "waiting", false)
	has(t, "nothing on the other's stdout but the result", b.out, "waiting", false)
	eq(t, "the record is emptied once the build is done", w.recordSize(), 0)

	dir, err := os.Stat(filepath.Dir(w.lockFile))
	if err != nil {
		t.Fatal(err)
	}

	file, err := os.Stat(w.lockFile)
	if err != nil {
		t.Fatal(err)
	}

	eq(t, "the lock directory is private", dir.Mode().Perm(), os.FileMode(0o700))
	eq(t, "the lock file is private", file.Mode().Perm(), os.FileMode(0o600))

	c := w.launch(nil, "base.bash")
	ok(t, "a launch that finds the image current", c)
	eq(t, "builds nothing", w.builds(), 2)
	has(t, "and waits for nothing", c.err, "waiting", false)
}

func TestAVersionBumpAndAMissingImageForClaudeEachRebuildOnce(t *testing.T) {
	w := newLockWorld(t)
	w.reset()
	ok(t, "the first build", w.launch(nil, "base.bash"))
	w.write(filepath.Join(w.context, "Dockerfile"), "FROM scratch\nLABEL claude-yolo-version=\"9.9.10\"\n", 0o600)
	w.truncate("builds.log")

	first := w.start([]string{"TEST_VERSION=9.9.10"}, "base.bash")
	second := w.start([]string{"TEST_VERSION=9.9.10"}, "base.bash")
	a, b := first.wait(), second.wait()
	ok(t, "a version bump, launch a", a)
	ok(t, "a version bump, launch b", b)
	eq(t, "one rebuild", w.builds(), 2)
	eq(t, "both use the rebuilt image", distinct(a, b), 1)

	w.reset()

	a, b = w.race("base.bash", "missing-for-claude")
	ok(t, "--rebuild=claude with no image, launch a", a)
	ok(t, "--rebuild=claude with no image, launch b", b)
	eq(t, "one build", w.builds(), 2)
	eq(t, "both use it", distinct(a, b), 1)
}

func TestAForcedRebuildWaitsForTheBuildBeforeItThenBuildsItsOwn(t *testing.T) {
	w := newLockWorld(t)
	w.reset()

	first := w.start(nil, "base.bash", "force")

	w.waitFor(filepath.Join(w.state, "builds.log"), "build claude-yolo:base")

	b := w.launch(nil, "base.bash", "force")
	ok(t, "the second", b)
	ok(t, "the first", first.wait())
	eq(t, "two whole builds, one after the other", w.builds(), 4)
	has(t, "the second waited", b.err, "to finish building claude-yolo:latest", true)
}

func TestTwoInPlaceUpdatesAtOnceCommitOnce(t *testing.T) {
	w := newLockWorld(t)
	w.reset()
	ok(t, "the first build", w.launch(nil, "base.bash"))
	w.truncate("builds.log")

	a, b := w.race("update-launch.bash", "restart")
	ok(t, "restart update a", a)
	ok(t, "restart update b", b)
	eq(t, "one commit", w.buildsOf("commit claude-yolo:latest"), 1)
	eq(t, "both use the updated image", distinct(a, b), 1)

	w.reset()
	ok(t, "the first build", w.launch(nil, "base.bash"))
	w.truncate("builds.log")

	a, b = w.race("update-launch.bash", "daily")
	ok(t, "daily update a", a)
	ok(t, "daily update b", b)
	eq(t, "one commit, judged by the Claude Code version", w.buildsOf("commit claude-yolo:latest"), 1)
	eq(t, "both use the updated image", distinct(a, b), 1)

	w.launch(nil, "update-launch.bash", "daily")
	eq(t, "an image already at the latest version is not updated again", w.buildsOf("commit claude-yolo:latest"), 1)
}

func TestTwoProjectLaunchesAtOnceBuildTheProjectImageOnce(t *testing.T) {
	w := newLockWorld(t)
	w.reset()

	a, b := w.race("project.bash")
	ok(t, "project a", a)
	ok(t, "project b", b)
	eq(t, "one project build", w.buildsOf("build claude-yolo:proj"), 1)
	eq(t, "both use it", distinct(a, b), 1)

	sum, err := exec.CommandContext(t.Context(), "md5sum", filepath.Join(w.project, ".claude", "ccy", "Dockerfile")).Output()
	if err != nil {
		t.Fatal(err)
	}

	eq(t, "the hash file was written by the build, under the lock", strings.TrimSpace(fileText(t, filepath.Join(w.state, "proj-hash"))), string(sum)[:16])

	if _, err := os.Stat(filepath.Join(w.run, "ccy", "image-builds", "claude-yolo_proj.lock")); err != nil {
		t.Errorf("the project image's lock is not its own: %v", err)
	}

	w.launch(nil, "project.bash", "--rebuild flag")
	eq(t, "a --rebuild of the project image builds again", w.buildsOf("build claude-yolo:proj"), 2)
}

func TestBuildsOfDifferentImagesDoNotWaitForEachOther(t *testing.T) {
	w := newLockWorld(t)
	w.reset()

	base := w.start([]string{"TEST_BUILD_SLEEP=4"}, "base.bash")

	w.waitFor(filepath.Join(w.state, "builds.log"), "build claude-yolo:base")

	project := w.launch([]string{"TEST_BUILD_SLEEP=0"}, "project.bash")
	ok(t, "the project build ran", project)
	eq(t, "while the base build still runs", base.alive(), true)
	has(t, "without waiting", project.err, "waiting", false)
	ok(t, "the base build", base.wait())
}

func TestAChildTheBuildLeavesBehindDoesNotHoldTheLock(t *testing.T) {
	w := newLockWorld(t)
	w.reset()

	ok(t, "the build", w.launch([]string{"TEST_BUILD_LINGER=1", "TEST_BUILD_SLEEP=0"}, "base.bash", "force"))

	pid, err := strconv.Atoi(strings.TrimSpace(fileText(t, filepath.Join(w.state, "linger.pid"))))
	if err != nil {
		t.Fatal(err)
	}

	eq(t, "its child still runs", syscall.Kill(pid, 0), error(nil))
	eq(t, "the lock is free", w.lockFree(), true)
}

func TestAFailedBuildFailsTheLaunchAndFreesTheLock(t *testing.T) {
	w := newLockWorld(t)
	w.reset()
	w.write(filepath.Join(w.state, "build-fails"), "", 0o600)

	r := w.launch([]string{"TEST_BUILD_SLEEP=0"}, "base.bash")
	eq(t, "the launch fails", r.rc, 1)
	eq(t, "the lock is free", w.lockFree(), true)
	eq(t, "the record is emptied", w.recordSize(), 0)
}

func TestARebuildRemovesTheImagesItReplacedAndLabelsWhatItBuilds(t *testing.T) {
	w := newLockWorld(t)
	w.reset()
	quick := []string{"TEST_BUILD_SLEEP=0"}

	ok(t, "the first build", w.launch(quick, "base.bash"))
	eq(t, "a first build replaces nothing", len(w.removed()), 0)

	oldLatest, oldBase := w.imageField("latest", 1), w.imageField("base", 1)
	r := w.launch(quick, "base.bash", "force")
	ok(t, "the rebuild", r)

	want := []string{oldLatest, oldBase}
	sort.Strings(want)
	eq(t, "the old :latest and the old :base are removed, once each", strings.Join(w.removed(), " "), strings.Join(want, " "))
	has(t, "and it says so", r.err, "removed image "+oldLatest[:12]+" (was localhost/claude-yolo:latest)", true)

	w.truncate("removed.log")

	oldLatest = w.imageField("latest", 1)
	ok(t, "an in-place update", w.launch(quick, "update-launch.bash", "restart"))
	eq(t, "an in-place update removes the :latest it replaced", strings.Join(w.removed(), " "), oldLatest)

	if !regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`).MatchString(w.ccyVersion) {
		t.Errorf("the launcher's CCY_VERSION was not read: %q", w.ccyVersion)
	}

	eq(t, ":latest's in-place update is labelled with the ccy that made it", w.imageField("latest", 5), w.ccyVersion)
	eq(t, ":base's build is labelled", w.imageField("base", 5), w.ccyVersion)

	w.launch(quick, "project.bash")
	eq(t, "a project build is labelled", w.imageField("proj", 5), w.ccyVersion)
}

func TestABuildRemovesTheProjectImagesAnOlderCcyBuiltAndNamesASessionKeepingOne(t *testing.T) {
	w := newLockWorld(t)
	w.reset()
	quick := []string{"TEST_BUILD_SLEEP=0"}

	ok(t, "the first build", w.launch(quick, "base.bash"))
	w.truncate("removed.log")

	id := func(n int) string { return strings.Repeat("0", 63) + strconv.Itoa(n) }
	images := filepath.Join(w.state, "images")
	w.write(filepath.Join(images, "claude-yolo_old-a"), id(1)+" 0 x 2.0.0 0.0.1\n", 0o600)
	w.write(filepath.Join(images, "claude-yolo_old-b"), id(2)+" 0 x 2.0.0\n", 0o600)
	w.write(filepath.Join(images, "claude-yolo_old-c"), id(3)+" 0 x 2.0.0 0.0.1\n", 0o600)
	w.write(filepath.Join(images, "claude-yolo_current"), id(4)+" 0 x 2.0.0 "+w.ccyVersion+"\n", 0o600)
	w.write(filepath.Join(w.state, "containers.json"),
		`[{"Id":"s1","Names":["old-session"],"ImageID":"`+id(3)+`","Created":"2026-09-01T00:00:00Z","State":"exited"}]`+"\n", 0o600)

	r := w.launch(quick, "base.bash", "force")
	ok(t, "the rebuild", r)

	var tags []string

	for _, line := range w.removed() {
		if strings.HasPrefix(line, "localhost/") {
			tags = append(tags, line)
		}
	}

	eq(t, "the older ccy's and the unlabelled project tags are removed, and only those",
		strings.Join(tags, " "), "localhost/claude-yolo:old-a localhost/claude-yolo:old-b")
	has(t, "it says why", r.err, "removed tag localhost/claude-yolo:old-a: built by ccy 0.0.1, older than the installed "+w.ccyVersion+", and no container uses it", true)
	has(t, "it names the stopped session keeping one", r.err,
		"but the stopped container old-session (exited, created 2026-09-01) uses it; ccy never removes a container", true)
	has(t, "and logs it", fileText(t, filepath.Join(w.home, ".local", "state", "fedora-desktop", "container-images.log")), "\theld\told-session\t"+id(3)+"\t", true)
}

func TestARebuildThatFailsOrCannotPruneNeverFailsOrRemovesWhatItShouldNot(t *testing.T) {
	w := newLockWorld(t)
	w.reset()
	quick := []string{"TEST_BUILD_SLEEP=0"}

	ok(t, "the first build", w.launch(quick, "base.bash"))
	w.truncate("removed.log")
	w.write(filepath.Join(w.state, "build-fails"), "", 0o600)

	eq(t, "a failed rebuild: the launch fails", w.launch(quick, "base.bash", "force").rc, 1)
	eq(t, "and nothing is removed", len(w.removed()), 0)

	// The engine refuses the removal: reported, and the launch goes on.
	w.reset()
	ok(t, "the first build", w.launch(quick, "base.bash"))
	w.write(filepath.Join(w.state, "rm-refuses"), "", 0o600)

	r := w.launch(quick, "base.bash", "force")
	ok(t, "a removal the engine refuses", r)
	has(t, "it uses the new image", r.out, "ready "+w.imageField("latest", 1), true)
	has(t, "the refusal is reported", r.err, "could not remove image", true)
	has(t, "and names the daily prune", r.err, "the daily prune (container-images-prune.timer) removes it", true)

	// A self-prune that fails after the build does not fail the launch.
	w.reset()
	ok(t, "the first build", w.launch(quick, "base.bash"))
	w.truncate("removed.log")
	w.write(filepath.Join(w.state, "ps-fails"), "", 0o600)

	r = w.launch(quick, "base.bash", "force")
	ok(t, "a self-prune that fails", r)
	has(t, "it uses the new image", r.out, "ready "+w.imageField("latest", 1), true)
	has(t, "the failure is reported", r.err, "the images the build of claude-yolo replaced were not removed (container-images exit 1)", true)
	eq(t, "nothing is removed", len(w.removed()), 0)

	w.truncate("builds.log")
	ok(t, "an in-place update succeeds too", w.launch(quick, "update-launch.bash", "restart"))
	eq(t, "and committed once", w.buildsOf("commit claude-yolo:latest"), 1)
}

func TestARebuildRemovesNothingWhileAnotherBuildRunsOrTheStoreIsNotConfirmedClean(t *testing.T) {
	w := newLockWorld(t)
	w.reset()
	quick := []string{"TEST_BUILD_SLEEP=0"}

	ok(t, "the first build", w.launch(quick, "base.bash"))
	w.truncate("removed.log")

	other := filepath.Join(w.run, "ccy", "image-builds", "claude-yolo_proj.lock")
	holder := exec.CommandContext(t.Context(), "flock", other, "sleep", "60")

	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := holder.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Errorf("kill the lock holder: %v", err)
		}

		if err := holder.Wait(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Errorf("wait for the lock holder: %v", err)
			}
		}
	})

	for range 100 {
		if exec.CommandContext(t.Context(), "flock", "-n", other, "true").Run() != nil {
			break
		}

		time.Sleep(100 * time.Millisecond)
	}

	r := w.launch(quick, "base.bash", "force")
	ok(t, "the rebuild while another build of the repository runs", r)
	eq(t, "nothing is removed", len(w.removed()), 0)
	has(t, "it says why", r.err, "another ccy image build is running (claude-yolo_proj.lock is held)", true)

	w.reset()
	ok(t, "the first build", w.launch(quick, "base.bash"))
	w.truncate("removed.log")

	if err := os.Remove(w.cleanMarker()); err != nil {
		t.Fatal(err)
	}

	r = w.launch(quick, "base.bash", "force")
	ok(t, "the rebuild while the store is not confirmed clean", r)
	has(t, "it uses the new image", r.out, "ready "+w.imageField("latest", 1), true)
	eq(t, "nothing is removed", len(w.removed()), 0)
	has(t, "it says why", r.err,
		"the podman store has not been confirmed free of old-range files (Plan 00235 Q6); nothing removed; run play-podman.yml", true)
}

func TestALaunchThatCannotRecordTheImagesBeforeItsBuildDoesNotBuild(t *testing.T) {
	w := newLockWorld(t)
	w.reset()

	r := w.launch([]string{"CCY_CONTAINER_IMAGES=" + filepath.Join(w.scratch, "no-such-command"), "TEST_BUILD_SLEEP=0"}, "base.bash", "force")
	eq(t, "the launch fails", r.rc, 1)
	eq(t, "nothing was built", w.builds(), 0)
	has(t, "it says why", r.err, "could not record the images of claude-yolo before its build", true)
	eq(t, "the lock is free", w.lockFree(), true)
}

func TestAHolderKilledMidBuildLeavesTheWaiterToBuildTheImageItself(t *testing.T) {
	w := newLockWorld(t)
	w.reset()

	holder := w.start([]string{"TEST_BUILD_SLEEP=30"}, "base.bash")

	w.waitFor(filepath.Join(w.state, "builds.log"), "build claude-yolo:base")

	victim := strings.Fields(fileText(t, w.lockFile))[0]

	// The record's readers are plan_image_build (the plan library) and ccy --build-lock: the second
	// field is the build's start epoch, the third the image the lock is keyed by. A writer that wrote a
	// process start time or the lock file's name would pass every other test while a reader said "no
	// build" during a build.
	if record := fileText(t, w.lockFile); !regexp.MustCompile(`^` + victim + ` [0-9]{9,} claude-yolo:latest\n$`).MatchString(record) {
		t.Errorf("the live record is not <holder pid> <start epoch> <image>: %q", record)
	}

	waiter := w.start([]string{"TEST_BUILD_SLEEP=0"}, "base.bash")

	waitForErr(t, waiter, "process "+victim+" to finish building")

	pid, err := strconv.Atoi(victim)
	if err != nil {
		t.Fatal(err)
	}

	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}

	r := waiter.wait()
	ok(t, "the waiter", r)
	has(t, "the waiter named the holder", r.err, "process "+victim+" to finish building claude-yolo:latest", true)
	eq(t, "the waiter built the image", w.buildsOf("build claude-yolo:latest by"), 1)
	has(t, "and uses it", r.out, "ready "+w.imageField("latest", 1), true)

	holder.wait()
}

// waitForErr waits up to ten seconds for text on the launch's standard error.
func waitForErr(t *testing.T, p *lockProc, text string) {
	t.Helper()

	for range 100 {
		if strings.Contains(p.errOut.String(), text) {
			return
		}

		if !p.alive() {
			break
		}

		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("gave up waiting for %q on the launch's stderr: %s", text, p.errOut.String())
}

func TestARecordWhoseProcessHasGoneIsNamedStaleAndIgnored(t *testing.T) {
	w := newLockWorld(t)
	w.reset()

	gone := exec.CommandContext(t.Context(), "true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}

	dead := strconv.Itoa(gone.Process.Pid)

	dir := filepath.Dir(w.lockFile)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	w.write(w.lockFile, dead+" 1 1 claude-yolo:latest\n", 0o600)

	holder := exec.CommandContext(t.Context(), "flock", w.lockFile, "sleep", "2")
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}

	time.Sleep(300 * time.Millisecond)

	r := w.launch([]string{"TEST_BUILD_SLEEP=0"}, "base.bash", "force")
	ok(t, "the waiter", r)
	has(t, "it says the record is stale", r.err, "process "+dead+", which has gone: that record is stale and is ignored", true)

	if err := holder.Wait(); err != nil {
		t.Fatalf("the lock holder: %v", err)
	}
}

func TestTheLaunchersBuildClonesWhatThePlayDeployedAndRefusesWithoutIt(t *testing.T) {
	w := newLockWorld(t)
	w.reset()

	if err := os.RemoveAll(filepath.Join(w.state, "commits.log")); err != nil {
		t.Fatal(err)
	}

	ok(t, "the build", w.launch([]string{"TEST_BUILD_SLEEP=0"}, "base.bash", "force"))
	eq(t, "both builds are given the context's source-commit", strings.Join(w.lines("commits.log"), " "), lockSourceCommit+" "+lockSourceCommit)

	w.reset()

	if err := os.Remove(filepath.Join(w.context, "source-commit")); err != nil {
		t.Fatal(err)
	}

	r := w.launch([]string{"TEST_BUILD_SLEEP=0"}, "base.bash", "force")
	eq(t, "with no source-commit the launch fails", r.rc, 1)
	has(t, "naming the file", r.err, filepath.Join(w.context, "source-commit"), true)
	eq(t, "nothing was built", w.builds(), 0)
}

func TestTheLockRefusesADirectoryThatIsNotTheUsersOwn(t *testing.T) {
	w := newLockWorld(t)
	w.reset()

	elsewhere := filepath.Join(w.scratch, "elsewhere")
	if err := os.MkdirAll(elsewhere, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(w.run, "ccy"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(elsewhere, filepath.Join(w.run, "ccy", "image-builds")); err != nil {
		t.Fatal(err)
	}

	r := w.launch([]string{"TEST_BUILD_SLEEP=0"}, "base.bash", "force")
	eq(t, "the launch fails", r.rc, 1)
	has(t, "naming the lock", r.err, "image build lock", true)
	eq(t, "nothing was built", w.builds(), 0)
}
