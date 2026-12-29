package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/flock"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// The world of the image build lock suite (ported from scripts/test-ccy-image-build-lock.bash of
// fedora-desktop). Two ccy sessions started at the same moment each rebuilt the container image; only
// one launch may build an image at a time and every other waits and then uses that build. The fake
// engine here builds slowly, writes every build and commit to a log and keeps its images as files, so
// each race is a real one: every launch is its own bash process, the lock a real flock and the wait a
// real wait. The real bash libraries and the real container-images command are driven; only podman and
// the clock's reading of the marker are stood in for.

// iblFakePodman is the fake engine. An image is a file in $TEST_STATE/images holding "<id> <version>
// <hash> <Claude Code version> <ccy-version label>": a build has Claude Code 2.0.0, a commit (the
// in-place update) 2.0.1. `build` and `commit` append a line to builds.log naming the image and the
// launch (its parent, the launcher's bash), sleep $TEST_BUILD_SLEEP, then write the image; `build`
// fails when $TEST_STATE/build-fails exists, and with $TEST_BUILD_LINGER leaves a child behind that
// outlives it, as podman's pause process can. `image rm <ref>` appends the ref to removed.log.
const iblFakePodman = `#!/usr/bin/env bash
set -euo pipefail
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
    if [ -e "$TEST_STATE/inspect-fails" ]; then echo "Error: the storage is locked" >&2; exit 125; fi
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
            CLAUDE_CODE_VERSION=*) echo "${2#CLAUDE_CODE_VERSION=}" >>"$TEST_STATE/claude-versions.log" ;;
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

// iblBase is one launch's base image step as the launcher runs it. $1 is force (a --rebuild, which
// always builds), missing-for-claude (--rebuild=claude with no image) or, by default, the launcher's own
// check. It prints "ready <image id>".
const iblBase = `source "$LIB_DIR/common.bash" || exit 90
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

// iblUpdate is one launch's in-place update of claude-yolo:latest. $1 restart runs it as the restart
// path and --rebuild=claude do (--unless-changed). $1 daily runs it as auto_update_claude_code does,
// which has asked the image's Claude Code version and the latest one first (ccy_claude_is).
const iblUpdate = `source "$LIB_DIR/common.bash" || exit 90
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

// iblProject is one launch's project image step: the launcher's check and its own build function.
const iblProject = `source "$LIB_DIR/common.bash" || exit 90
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

const (
	iblSourceCommit = "0123456789abcdef0123456789abcdef01234567"
	// iblStoreClean is what play-podman.yml writes once root's probe finds the store clean; without
	// it the self-prune removes nothing.
	iblStoreClean = "2026-01-01T00:00:00Z\n"
)

var iblCcyVersion = regexp.MustCompile(`(?m)^CCY_VERSION="([^"]+)"`)

type iblWorld struct {
	t                                          *testing.T
	lib, scratch, bin, state, context, project string
	home, run, lock, version                   string
	launches                                   []*iblLaunch
}

// iblLaunch is one launch process, in a process group of its own, its output in files so that a child
// it leaves behind cannot hold a pipe open.
type iblLaunch struct {
	w                *iblWorld
	pid, code        int
	outPath, errPath string
	done             chan struct{}
}

func newIblWorld(t *testing.T) *iblWorld {
	t.Helper()

	w := &iblWorld{t: t, lib: launcherDir(t), scratch: t.TempDir()}
	w.bin = filepath.Join(w.scratch, "bin")
	w.state = filepath.Join(w.scratch, "state")
	w.context = filepath.Join(w.scratch, "context")
	w.project = filepath.Join(w.scratch, "project")
	w.home = filepath.Join(w.scratch, "home")
	w.run = filepath.Join(w.scratch, "run")
	w.lock = filepath.Join(w.run, "ccy", "image-builds", "claude-yolo_latest.lock")

	for _, dir := range []string{w.bin, w.context, filepath.Join(w.project, ".claude", "ccy")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	w.build("container-images")
	// The launcher asks the Go front whether an image exists.
	w.build("claude-yolo")

	// The self-prune the lock runs every build through is the real command, found on PATH as the launcher finds it.
	launcher := fileText(t, filepath.Join(w.lib, "claude-yolo"))
	match := iblCcyVersion.FindStringSubmatch(launcher)

	if match == nil {
		t.Fatal("the launcher sets no CCY_VERSION")
	}

	w.version = match[1]

	update := "update_claude_inplace() {" + between(t, launcher, "update_claude_inplace() {", "\n}\n") + "\n}\n" +
		"remove_temp_container() {" + between(t, launcher, "remove_temp_container() {", "\n}\n") + "\n}\n"
	projectBuild := "run_project_build() {" + between(t, launcher, "run_project_build() {", "\n        }\n") + "\n        }\n"

	for path, text := range map[string]string{
		filepath.Join(w.bin, "podman"):                           iblFakePodman,
		filepath.Join(w.scratch, "base.bash"):                    iblBase,
		filepath.Join(w.scratch, "update-launch.bash"):           iblUpdate,
		filepath.Join(w.scratch, "project.bash"):                 iblProject,
		filepath.Join(w.scratch, "update.bash"):                  update,
		filepath.Join(w.scratch, "project-build.bash"):           projectBuild,
		filepath.Join(w.project, ".claude", "ccy", "Dockerfile"): "FROM claude-yolo:latest\nRUN true\n",
	} {
		if err := rootfs.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	t.Cleanup(w.killAll)
	w.reset("9.9.9")

	return w
}

// build puts the real Go command, built from this repository, in the world's bin.
func (w *iblWorld) build(command string) {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Build)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-o", filepath.Join(w.bin, command), "./cmd/"+command)
	build.Dir = modroot.Dir(w.t)

	if raw, err := build.CombinedOutput(); err != nil {
		w.t.Fatalf("go build %s: %v\n%s", command, err, raw)
	}
}

// buildLock runs `ccy --build-lock` of the real Go front, built from this repository, answering the
// question it asks with the given text; it gives the exit code and what the front printed.
func (w *iblWorld) buildLock(answer string) (int, string) {
	w.t.Helper()

	if _, err := rootfs.Stat(filepath.Join(w.bin, "claude-yolo")); err != nil {
		w.build("claude-yolo")
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	front := exec.CommandContext(ctx, filepath.Join(w.bin, "claude-yolo"), "--build-lock")
	front.Env = w.env()
	front.Stdin = strings.NewReader(answer)

	var out, errOut bytes.Buffer

	front.Stdout, front.Stderr = &out, &errOut

	code := w.exitCode(front.Run())
	if errOut.Len() > 0 {
		w.t.Logf("ccy --build-lock said on stderr: %s", errOut.String())
	}

	return code, out.String()
}

// reset is a fresh world: no image, an empty log, the build context at the given version with the
// commit the play writes beside the Dockerfile, the store marked clean.
func (w *iblWorld) reset(version string) {
	w.t.Helper()
	w.killAll()

	for _, dir := range []string{w.state, w.run, w.home} {
		if err := os.RemoveAll(dir); err != nil {
			w.t.Fatal(err)
		}
	}

	for _, dir := range []string{filepath.Join(w.state, "images"), w.run, filepath.Join(w.home, ".local", "state", "fedora-desktop")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			w.t.Fatal(err)
		}
	}

	if err := rootfs.Chmod(w.run, 0o700); err != nil {
		w.t.Fatal(err)
	}

	w.writeFile(filepath.Join(w.home, ".local", "state", "fedora-desktop", "container-images.store-clean"), iblStoreClean)
	w.writeFile(filepath.Join(w.state, "builds.log"), "")
	w.setVersion(version)
	w.writeFile(filepath.Join(w.context, "source-commit"), iblSourceCommit+"\n")
	// An exact version in the host's file, so the real container-images asks no registry.
	if err := os.MkdirAll(filepath.Join(w.home, ".config", "claude-yolo"), 0o700); err != nil {
		w.t.Fatal(err)
	}
	w.writeFile(filepath.Join(w.home, ".config", "claude-yolo", "claude-code-version"), "2.1.300\n")
}

func (w *iblWorld) setVersion(version string) {
	w.t.Helper()
	w.writeFile(filepath.Join(w.context, "Dockerfile"), fmt.Sprintf("FROM scratch\nLABEL claude-yolo-version=%q\n", version))
}

func (w *iblWorld) writeFile(path, text string) {
	w.t.Helper()

	if err := rootfs.WriteFile(path, []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// env is the environment of a launch: the fakes first on PATH, every path in the world's own
// directory, and extra on top.
func (w *iblWorld) env(extra ...string) []string {
	var env []string

	for _, pair := range os.Environ() {
		drop := false

		for _, prefix := range []string{"HOME=", "TEST_", "XDG_RUNTIME_DIR=", "CCY_", "PATH=", "LIB_DIR=", "SCRIPT_DIR=", "CONTAINER_ENGINE="} {
			drop = drop || strings.HasPrefix(pair, prefix)
		}

		if !drop {
			env = append(env, pair)
		}
	}

	base := []string{
		"HOME=" + w.home, "XDG_RUNTIME_DIR=" + w.run, "PATH=" + w.bin + ":" + os.Getenv("PATH"), "LIB_DIR=" + filepath.Join(w.lib, "lib"),
		"SCRIPT_DIR=" + w.bin,
		"TEST_STATE=" + w.state, "TEST_CONTEXT=" + w.context, "TEST_UPDATE=" + filepath.Join(w.scratch, "update.bash"),
		"TEST_PROJECT_BUILD=" + filepath.Join(w.scratch, "project-build.bash"), "TEST_PROJECT=" + w.project,
		"CCY_IMAGE_BUILD_REPORT_SECONDS=1", "CCY_VERSION=" + w.version, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
	}

	return append(append(env, base...), extra...)
}

// start runs a launch script in the background.
func (w *iblWorld) start(script string, env []string, args ...string) *iblLaunch {
	w.t.Helper()

	l := &iblLaunch{w: w, done: make(chan struct{})}
	l.outPath = filepath.Join(w.scratch, fmt.Sprintf("launch-%d.out", len(w.launches)))
	l.errPath = filepath.Join(w.scratch, fmt.Sprintf("launch-%d.err", len(w.launches)))

	out, err := rootfs.OpenFile(l.outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		w.t.Fatal(err)
	}

	errFile, err := rootfs.OpenFile(l.errPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		w.t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	cmd := exec.CommandContext(ctx, "bash", append([]string{filepath.Join(w.scratch, script)}, args...)...)
	cmd.Env = w.env(env...)
	cmd.Dir = w.scratch
	cmd.Stdout, cmd.Stderr = out, errFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }

	if err := cmd.Start(); err != nil {
		cancel()
		w.t.Fatal(err)
	}

	for _, f := range []*os.File{out, errFile} {
		if err := f.Close(); err != nil {
			w.t.Fatal(err)
		}
	}

	l.pid = cmd.Process.Pid
	w.launches = append(w.launches, l)

	go func() {
		defer close(l.done)
		defer cancel()

		l.code = w.exitCode(cmd.Wait())
	}()

	return l
}

func (w *iblWorld) exitCode(err error) int {
	if err == nil {
		return 0
	}

	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		w.t.Error(err)

		return -1
	}

	return exit.ExitCode()
}

// killAll ends every process group a launch started, the children it left behind too.
func (w *iblWorld) killAll() {
	for _, l := range w.launches {
		if err := syscall.Kill(-l.pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			w.t.Error(err)
		}
	}

	w.launches = nil
}

// wait is the launch's exit code once it has ended.
func (l *iblLaunch) wait() int {
	l.w.t.Helper()

	select {
	case <-l.done:
	case <-l.w.t.Context().Done():
		l.w.t.Fatal("the test ended before the launch did")
	}

	return l.code
}

func (l *iblLaunch) ended() bool {
	select {
	case <-l.done:
		return true
	default:
		return false
	}
}

func (l *iblLaunch) stdout() string { return fileText(l.w.t, l.outPath) }
func (l *iblLaunch) stderr() string { return fileText(l.w.t, l.errPath) }

// launch runs a launch script to its end.
func (w *iblWorld) launch(script string, env []string, args ...string) *iblLaunch {
	w.t.Helper()

	l := w.start(script, env, args...)
	l.wait()

	return l
}

// race starts two launches of the script at once and waits for both.
func (w *iblWorld) race(script string, env []string, args ...string) (a, b *iblLaunch) {
	w.t.Helper()

	a = w.start(script, env, args...)
	b = w.start(script, env, args...)
	a.wait()
	b.wait()

	return a, b
}

// waitFor waits for the text to appear in the file, written by the launch l; a launch that has ended
// first will never write it.
func (w *iblWorld) waitFor(l *iblLaunch, path, text string) {
	w.t.Helper()

	waitUntil(w.t, fmt.Sprintf("%q in %s", text, filepath.Base(path)), func() bool { return fileHas(path, text) || l.ended() })

	if !fileHas(path, text) {
		w.t.Fatalf("launch %d ended before %q appeared in %s", l.pid, text, path)
	}
}

// builds is the lines of builds.log.
func (w *iblWorld) builds() []string {
	w.t.Helper()

	text := strings.TrimRight(fileText(w.t, filepath.Join(w.state, "builds.log")), "\n")
	if text == "" {
		return nil
	}

	return strings.Split(text, "\n")
}

// buildsOf counts the builds.log lines that start with the prefix.
func (w *iblWorld) buildsOf(prefix string) int {
	w.t.Helper()

	n := 0

	for _, line := range w.builds() {
		if strings.HasPrefix(line, prefix) {
			n++
		}
	}

	return n
}

// builders is how many different launches the builds were made by.
func (w *iblWorld) builders() int {
	w.t.Helper()

	seen := map[string]bool{}

	for _, line := range w.builds() {
		seen[line[strings.LastIndex(line, " ")+1:]] = true
	}

	return len(seen)
}

// distinct is how many different images the launches ended on ("ready <id>").
func distinct(launches ...*iblLaunch) int {
	seen := map[string]bool{}

	for _, l := range launches {
		for _, line := range strings.Split(l.stdout(), "\n") {
			if strings.HasPrefix(line, "ready ") {
				seen[line] = true
			}
		}
	}

	return len(seen)
}

// imageField is a field of an image's file in the fake store: 0 the id, 1 the version, 2 the hash,
// 3 the Claude Code version, 4 the ccy-version label.
func (w *iblWorld) imageField(image string, field int) string {
	w.t.Helper()

	fields := strings.Fields(fileText(w.t, filepath.Join(w.state, "images", "claude-yolo_"+image)))
	if field >= len(fields) {
		return ""
	}

	return fields[field]
}

// holderPID is the process the lock's record names.
func (w *iblWorld) holderPID() int {
	w.t.Helper()

	fields := strings.Fields(fileText(w.t, w.lock))
	if len(fields) == 0 {
		w.t.Fatal("the lock holds no record")
	}

	pid, err := strconv.Atoi(fields[0])
	if err != nil {
		w.t.Fatal(err)
	}

	return pid
}

// lockFree is whether a flock on the image's lock file is granted at once.
func (w *iblWorld) lockFree() bool {
	w.t.Helper()

	held, err := rootfs.OpenFile(w.lock, os.O_RDONLY, 0)
	if err != nil {
		w.t.Fatal(err)
	}

	busy, flockErr := flock.Busy(held, syscall.LOCK_EX)

	if err := held.Close(); err != nil {
		w.t.Fatal(err)
	}

	if flockErr != nil {
		w.t.Fatal(flockErr)
	}

	return !busy
}

// alive is whether the process still runs.
func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

// recordSize is the number of bytes in the lock file's record.
func (w *iblWorld) recordSize() int64 {
	w.t.Helper()

	info, err := rootfs.Stat(w.lock)
	if err != nil {
		w.t.Fatal(err)
	}

	return info.Size()
}
