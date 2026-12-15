package ccylaunch

// Ports scripts/test-ccy-container-menus.bash of fedora-desktop: ccy's two container menus
// (lib/docker-health.bash), how the launcher calls them, and the Docker side of the cross-engine
// network cleanup (lib/docker-network-cleanup.bash).
//
// A headless launch in a checkout with another ccy container running once reached the "Existing
// Containers Detected" menu with the session's own input fifo as stdin: `read` kept returning, every
// answer was invalid, and the menu printed "Invalid choice" millions of times. So a launch nobody
// can answer takes the menus' one safe answer, and a menu given no answer, or three wrong ones,
// gives up (2) instead of looping. The listings and stops are asked of the real Go front, built
// here, through a fake podman; the cleanup's fake docker logs each call it gets.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

const menuFakePodman = `#!/usr/bin/env bash
[[ -z "${FAKE_PODMAN_LOG:-}" ]] || printf '%s\n' "$*" >>"$FAKE_PODMAN_LOG"
case "$1" in
rm) printf '%s' "${FAKE_RM_ERR:-}" >&2; exit "${FAKE_RM_EXIT:-0}" ;;
info) echo true; exit 0 ;;
ps) out="${FAKE_PS_OUT-proj_yolo
}"
    code="${FAKE_PS_EXIT:-0}"
    # FAKE_PS_LIVE_ONLY: only the listing of running containers fails, not the stale one.
    [[ " $* " == *" status="* && -n "${FAKE_PS_LIVE_ONLY:-}" ]] && code=0
    # FAKE_PS_RELIST_EXIT: only the listing by one container's own name fails.
    if [[ " $* " != *" name=_"* && -n "${FAKE_PS_RELIST_EXIT:-}" ]]; then
        printf '%s' "${FAKE_PS_ERR:-}" >&2; exit "$FAKE_PS_RELIST_EXIT"
    fi
    [[ " $* " == *" name=_"* || -z "${FAKE_PS_RELIST+set}" ]] || out="$FAKE_PS_RELIST"
    printf '%s' "$out"; printf '%s' "${FAKE_PS_ERR:-}" >&2; exit "$code" ;;
inspect) printf '%s' "${FAKE_INSPECT_OUT-true
}"; printf '%s' "${FAKE_INSPECT_ERR:-}" >&2; exit "${FAKE_INSPECT_EXIT:-0}" ;;
stop) printf '%s' "${FAKE_STOP_ERR:-}" >&2; exit "${FAKE_STOP_EXIT:-0}" ;;
container) exit "${FAKE_EXISTS_EXIT:-0}" ;;
esac
echo "fake podman: unscripted: $*" >&2
exit 99
`

const menuFakeDocker = `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_DOCKER_LOG"
case "$1 ${2:-}" in
"info --format") echo "[name=seccomp,profile=builtin name=rootless]"; exit 0 ;;
"network rm") printf '%s' "${FAKE_DNETRM_ERR:-}" >&2; exit "${FAKE_DNETRM_EXIT:-0}" ;;
"network ls") printf '%s' "${FAKE_DNETLS_OUT-}"; exit 0 ;;
"network prune") printf '%s' "${FAKE_DPRUNE_ERR:-}" >&2; exit "${FAKE_DPRUNE_EXIT:-0}" ;;
esac
case "$1" in
ps)
    if [[ " $* " == *" -a "* || " $* " == *" --all "* ]]; then printf '%s' "${FAKE_DSTORE_OUT-}"; exit 0; fi
    if [[ " $* " == *" network="* ]]; then printf '%s' "${FAKE_DNETPS_OUT-web
db
}"; else printf '%s' "${FAKE_DPS_OUT-web
db
other
}"; fi
    printf '%s' "${FAKE_DPS_ERR:-}" >&2; exit "${FAKE_DPS_EXIT:-0}" ;;
stop) printf '%s' "${FAKE_DSTOP_ERR:-}" >&2; exit "${FAKE_DSTOP_EXIT:-0}" ;;
esac
echo "fake docker: unscripted: $*" >&2
exit 99
`

const menuPrelude = `export PATH="$SCRATCH/bin:$PATH" FAKE_DOCKER_LOG="$SCRATCH/docker.log"
SCRIPT_DIR="$SCRATCH"
CONTAINER_ENGINE=podman
container_cmd() { "$CONTAINER_ENGINE" "$@"; }
MENU_INPUT="$SCRATCH/input"
: >"$FAKE_DOCKER_LOG"
# The scan and the per-row stats, stubbed after the library so these definitions win.
stubs() {
    find_zombie_containers() { printf '%s\n' "other_yolo"; }
    get_container_stats() { printf '1%%|1MiB\n'; }
    get_container_uptime() { printf 'a minute\n'; }
}
# menu <function> <args...>: run it with stdin from $MENU_INPUT; sets rc and out.
menu() {
    out=$("$@" <"$MENU_INPUT" 2>&1)
    rc=$?
}
# cleanup <args...>: run ccy_docker_network_cleanup with a fresh docker log; sets rc, out, log.
cleanup() {
    : >"$FAKE_DOCKER_LOG"
    out=$(ccy_docker_network_cleanup "$@" 2>&1)
    rc=$?
    log=$(awk '!/^info /' "$FAKE_DOCKER_LOG" | tr '\n' ';')
}
rc=""; out=""; log=""
`

type menuWorld struct {
	t       *testing.T
	scratch string
}

func newMenuWorld(t *testing.T) *menuWorld {
	t.Helper()

	scratch := t.TempDir()

	ctx, cancel := context.WithTimeout(t.Context(), allowedBuildTimeout)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-o", filepath.Join(scratch, "claude-yolo"), "./cmd/claude-yolo")
	build.Dir = modroot.Dir(t)

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the Go front does not build: %v\n%s", err, raw)
	}

	if err := os.MkdirAll(filepath.Join(scratch, "bin"), 0o750); err != nil {
		t.Fatal(err)
	}

	for _, f := range []struct{ name, text string }{{"podman", menuFakePodman}, {"docker", menuFakeDocker}} {
		if err := rootfs.WriteFile(filepath.Join(scratch, "bin", f.name), []byte(f.text), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	return &menuWorld{t: t, scratch: scratch}
}

type menuResult struct {
	rc            int
	out, log, raw string
}

func (r menuResult) count(what string) int { return strings.Count(r.out, what) }

// run is a case: body runs after the prelude, with the answers typed as $1, and ends with the
// status, output and docker log of its last `menu` or `cleanup`.
func (w *menuWorld) run(body string, typed ...string) menuResult {
	w.t.Helper()

	input := ""
	if len(typed) > 0 {
		input = typed[0]
	}

	got := runLibIn(w.t, w.scratch, []string{"SCRATCH=" + w.scratch},
		[]string{"common-pure", "prompt-read", "docker-health", "docker-network-cleanup"},
		menuPrelude+"printf '%s' \"$1\" >\"$MENU_INPUT\"\n"+body+"\nprintf '@RC=%s\\n@@OUT\\n%s\\n@@LOG\\n%s\\n@@END\\n' \"$rc\" \"$out\" \"$log\"\n", input)

	head := ndSplit(w.t, got.stdout, "@@OUT\n")
	out := ndSplit(w.t, head[1], "\n@@LOG\n")
	logText := ndSplit(w.t, out[1], "\n@@END\n")

	rc, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(head[0], "@RC=")))
	if err != nil {
		w.t.Fatalf("the case printed no status: %q\n%s%s", head[0], got.stdout, got.stderr)
	}

	return menuResult{rc: rc, out: out[0], log: logText[0], raw: got.stderr}
}

func (r menuResult) want(t *testing.T, label string, rc int) {
	t.Helper()

	if r.rc != rc {
		t.Errorf("%s: status %d, want %d\n%s", label, r.rc, rc, r.out)
	}
}

func (r menuResult) says(t *testing.T, label, text string, times int) {
	t.Helper()

	if got := r.count(text); got != times {
		t.Errorf("%s: %q appears %d times, want %d\n%s", label, text, got, times, r.out)
	}
}

func TestTheExistingContainersMenuTakesTheSafeAnswerWhenNobodyCanAnswer(t *testing.T) {
	w := newMenuWorld(t)

	r := w.run("stubs; menu check_project_containers_startup proj yolo true")
	r.want(t, "unattended continues alongside without asking", 0)
	r.says(t, "and says so", "Unattended launch: starting alongside 1 running container", 1)
	r.says(t, "and shows no menu", "Options:", 0)

	r = w.run("stubs; menu check_project_containers_startup proj yolo false")
	r.want(t, "attended, input closed: gives up", 2)
	r.says(t, "saying no answer came", "No answer: the input closed", 1)

	r = w.run("stubs; menu check_project_containers_startup proj yolo false", "x\ny\nz\nc\n")
	r.want(t, "three wrong answers give up", 2)
	r.says(t, "after two re-prompts", "Invalid choice", 2)

	r = w.run("stubs; menu check_project_containers_startup proj yolo false", "x\nc\n")
	r.want(t, "a wrong answer, then c: continues", 0)

	r = w.run("stubs; menu check_project_containers_startup proj yolo false", "q\n")
	r.want(t, "q: the person quits", 1)
}

func TestListingsAndStopsSayWhatFailed(t *testing.T) {
	w := newMenuWorld(t)
	menu := "menu check_project_containers_startup proj yolo false"

	r := w.run(`stubs; FAKE_PS_EXIT=125 FAKE_PS_ERR="Error: database is locked" menu check_project_containers_startup proj yolo false`)
	r.want(t, "a listing that failed fails the launch, never 'no containers'", 2)
	r.says(t, "with the engine's cause", "database is locked", 1)
	r.says(t, "and shows no menu", "Options:", 0)

	r = w.run("stubs; "+menu, "s\n")
	r.want(t, "s: a stopped container continues", 0)
	r.says(t, "ticked", "Stopping proj_yolo... ✓", 1)

	r = w.run(`stubs; FAKE_STOP_EXIT=125 FAKE_EXISTS_EXIT=1 `+menu, "s\n")
	r.want(t, "s: a container the store no longer has is already gone, and continues", 0)
	r.says(t, "said so", "Stopping proj_yolo... already gone", 1)

	r = w.run(`stubs; FAKE_STOP_EXIT=125 FAKE_STOP_ERR="Error: permission denied" `+menu, "s\n")
	r.want(t, "s: a stop that failed fails the launch", 2)
	r.says(t, "with the engine's cause", "permission denied", 1)
	r.says(t, "never 'may already be stopped'", "may already", 0)

	r = w.run(`stubs; FAKE_STOP_EXIT=125 FAKE_STOP_ERR="Error: permission denied" menu check_zombie_containers_startup yolo false`, "a\n")
	r.want(t, "orphans, a: a stop that failed fails the launch", 2)
	r.says(t, "and does not say they all stopped", "All orphaned containers stopped", 0)

	r = w.run(`stubs; FAKE_PS_EXIT=125 FAKE_PS_ERR="Error: database is locked" menu clean_stale_containers_startup yolo`)
	r.want(t, "the stale cleanup whose listing failed is a failure", 1)
	r.says(t, "with the engine's cause", "database is locked", 1)

	r = w.run(`stubs; FAKE_PS_EXIT=125 FAKE_PS_ERR="Error: database is locked" menu show_container_top yolo`)
	r.want(t, "ccy --top whose listing failed is a failure", 1)
	r.says(t, "never 'No CCY containers currently running'", "No CCY containers", 0)

	r = w.run(`stubs; FAKE_PS_LIVE_ONLY=1 FAKE_PS_EXIT=125 FAKE_PS_ERR="Error: database is locked" menu show_container_top yolo`)
	r.want(t, "ccy --top whose live listing failed after a good stale cleanup is a failure", 1)
	r.says(t, "never 'No CCY containers currently running'", "No CCY containers", 0)

	r = w.run(`FAKE_PS_EXIT=125 FAKE_PS_ERR="Error: database is locked" menu check_zombie_containers_startup yolo false`)
	r.want(t, "the orphan menu whose own scan failed fails the launch", 2)
	r.says(t, "and shows no menu", "Options:", 0)
}

// The real zombie scan, judged before it is stubbed.
func TestTheZombieScanFailsWhenTheEngineFailsAndSkipsOnlyARace(t *testing.T) {
	w := newMenuWorld(t)

	r := w.run(`out=$(FAKE_PS_EXIT=125 FAKE_PS_ERR="Error: database is locked" find_zombie_containers yolo 2>&1); rc=$?`)
	r.want(t, "a scan whose listing failed is a failure", 1)
	r.says(t, "with the engine's cause", "database is locked", 1)

	r = w.run(`out=$(FAKE_INSPECT_EXIT=125 FAKE_INSPECT_ERR="Error: database is locked" find_zombie_containers yolo 2>&1); rc=$?`)
	r.want(t, "a scan whose inspect failed on a listed container is a failure", 1)
	r.says(t, "with the engine's words, never 'not a zombie'", "proj_yolo could not be inspected: ", 1)
	r.says(t, "and the cause", "database is locked", 1)

	r = w.run(`out=$(FAKE_INSPECT_EXIT=125 FAKE_INSPECT_ERR="Error: database is locked" FAKE_PS_RELIST_EXIT=125 find_zombie_containers yolo 2>&1); rc=$?`)
	r.want(t, "a scan whose re-listing of an uninspectable container failed is a failure", 1)

	r = w.run(`out=$(FAKE_INSPECT_EXIT=125 FAKE_INSPECT_ERR="Error: no such container" FAKE_PS_RELIST="" find_zombie_containers yolo 2>&1); rc=$?`)
	r.want(t, "a container that exited before its inspect is skipped", 0)

	if r.out != "" {
		t.Errorf("the skipped container left output: %q", r.out)
	}

	r = w.run(`out=$(find_zombie_containers yolo 2>&1); rc=$?`)
	if r.out != "proj_yolo" {
		t.Errorf("a TTY container with no run process is a zombie: %q", r.out)
	}
}

func TestTheOrphanedContainersMenuTakesTheSafeAnswerWhenNobodyCanAnswer(t *testing.T) {
	w := newMenuWorld(t)

	r := w.run("stubs; menu check_zombie_containers_startup yolo true")
	r.want(t, "unattended leaves them running without asking", 0)
	r.says(t, "and says so", "Unattended launch: leaving 1 container", 1)

	r = w.run("stubs; menu check_zombie_containers_startup yolo false")
	r.want(t, "attended, input closed: gives up", 2)

	r = w.run("stubs; menu check_zombie_containers_startup yolo false", "x\ny\nz\n")
	r.want(t, "three wrong answers give up", 2)

	r = w.run("stubs; menu check_zombie_containers_startup yolo false", "i\n")
	r.want(t, "i: continues", 0)
}

func TestTheCrossEngineCleanupsDockerSideStopsOnTheFirstFailure(t *testing.T) {
	w := newMenuWorld(t)

	r := w.run("cleanup project proj_net")
	r.want(t, "a: stops the network's containers, then removes it", 0)

	if want := "ps --filter network=proj_net --format {{.Names}};stop web;stop db;network rm proj_net;"; r.log != want {
		t.Errorf("a: the front asked docker for %q, want %q", r.log, want)
	}

	r = w.run(`FAKE_DNETRM_EXIT=1 FAKE_DNETRM_ERR="Error: network proj_net not found" cleanup project proj_net other_net`)
	r.want(t, "a: a network already gone goes on to the next", 0)

	if got := strings.Count(r.log, "network rm"); got != 2 {
		t.Errorf("a: %d removals, want 2: %s", got, r.log)
	}

	r = w.run(`FAKE_DNETRM_EXIT=1 FAKE_DNETRM_ERR="Error: network has active endpoints" FAKE_DNETLS_OUT=$'proj_net\n' cleanup project proj_net other_net`)
	r.want(t, "a: a removal that failed stops the cleanup", 1)
	r.says(t, "with the engine's words", "could not be removed: ", 1)

	if got := strings.Count(r.log, "network rm"); got != 1 {
		t.Errorf("a: %d removals before the stop, want 1: %s", got, r.log)
	}

	r = w.run(`FAKE_DSTOP_EXIT=1 FAKE_DSTOP_ERR="Error: permission denied" FAKE_DSTORE_OUT=$'web\ndb\n' cleanup project proj_net`)
	r.want(t, "a: a stop that failed stops the cleanup", 1)
	r.says(t, "with the engine's words", "Stopping web... ✗ ", 1)

	if strings.Contains(r.log, "network rm") {
		t.Errorf("a: the network was removed after a failed stop: %s", r.log)
	}

	r = w.run(`FAKE_DPS_EXIT=1 FAKE_DPS_ERR="Cannot connect to the Docker daemon" cleanup project proj_net`)
	r.want(t, "a: a listing that failed stops the cleanup", 1)
	r.says(t, "with the engine's words", "could not be listed: ", 1)

	if strings.Contains(r.log, "stop") || strings.Contains(r.log, "network rm") {
		t.Errorf("a: something ran after a failed listing: %s", r.log)
	}

	r = w.run(`FAKE_DPS_ERR=$'WARNING: a warning\n' cleanup project proj_net`)
	r.want(t, "a: an engine warning succeeds", 0)

	if strings.Contains(r.log, "stop WARNING") {
		t.Errorf("a: an engine warning was read as a container name: %s", r.log)
	}
}

func TestTheCrossEngineCleanupsEveryModeStopsBeforePruning(t *testing.T) {
	w := newMenuWorld(t)

	r := w.run("cleanup all")
	r.want(t, "b: stops every running container, then prunes", 0)
	r.says(t, "and says the networks were pruned", "Docker networks pruned", 1)

	if want := "ps --format {{.Names}};stop web;stop db;stop other;network prune -f;"; r.log != want {
		t.Errorf("b: the front asked docker for %q, want %q", r.log, want)
	}

	r = w.run(`FAKE_DPS_OUT="" cleanup all`)
	r.want(t, "b: no container running: prunes", 0)

	if want := "ps --format {{.Names}};network prune -f;"; r.log != want {
		t.Errorf("b: with nothing running docker was asked %q, want %q", r.log, want)
	}

	r = w.run(`FAKE_DSTOP_EXIT=1 FAKE_DSTOP_ERR="Error: permission denied" FAKE_DSTORE_OUT=$'web\n' cleanup all`)
	r.want(t, "b: a stop that failed stops the cleanup", 1)
	r.says(t, "with the engine's words", "Stopping web... ✗ ", 1)
	r.says(t, "never '(continuing)'", "continuing", 0)

	if strings.Contains(r.log, "prune") {
		t.Errorf("b: the networks were pruned after a failed stop: %s", r.log)
	}

	r = w.run(`FAKE_DPS_EXIT=1 FAKE_DPS_ERR="Cannot connect to the Docker daemon" cleanup all`)
	r.want(t, "b: a listing that failed stops the cleanup", 1)

	if strings.Contains(r.log, "stop") || strings.Contains(r.log, "prune") {
		t.Errorf("b: something ran after a failed listing: %s", r.log)
	}

	r = w.run(`FAKE_DPRUNE_EXIT=1 FAKE_DPRUNE_ERR="Error: prune refused" cleanup all`)
	r.want(t, "b: a prune that failed is a failure", 1)
	r.says(t, "never 'pruned'", "networks pruned", 0)
	r.says(t, "with the engine's words", "prune refused", 1)

	r = w.run("cleanup sideways")
	r.want(t, "an unknown mode is refused", 64)
}

func TestTheLauncherStopsOnACleanupFailureAndTakesTheUnattendedAnswers(t *testing.T) {
	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	if got := strings.Count(launcher, `ccy_docker_network_cleanup project "${DOCKER_NETWORKS[@]}" || exit 1`); got != 1 {
		t.Errorf("the cross-engine menu's a runs the cleanup and stops on its failure %d times, want 1", got)
	}

	if got := strings.Count(launcher, `ccy_docker_network_cleanup all || exit 1`); got != 1 {
		t.Errorf("the cross-engine menu's b runs the cleanup and stops on its failure %d times, want 1", got)
	}

	if strings.Contains(launcher, "could not be stopped (continuing)") {
		t.Error("the launcher goes on past a stop that failed")
	}

	if !strings.Contains(launcherBlock(t, "CCY_NO_CONTAINER_PROMPTS=", "fi"), `if [ "$HEADLESS_MODE" = true ]; then`) {
		t.Error("a headless launch does not take the unattended answers")
	}

	if got := strings.Count(launcher, `"$CCY_NO_CONTAINER_PROMPTS" || container_menu_rc=$?`); got != 2 {
		t.Errorf("%d menus are called with CCY_NO_CONTAINER_PROMPTS, want 2", got)
	}

	if !strings.Contains(launcherBlock(t, "ccy_container_menu_exit()", "}"), `[ "$rc" -eq 1 ] && exit 0`) {
		t.Error("a menu's q (1) does not exit 0")
	}
}

// A stop that is attempted fails the launch here, so a selection that reaches the stop is told
// from one that was refused by the status alone.
const menuStopFails = `FAKE_STOP_EXIT=125 FAKE_STOP_ERR="Error: permission denied" `

func TestTheOrphanMenusSelectionStopsOnlyWhatIsInRange(t *testing.T) {
	w := newMenuWorld(t)
	menu := menuStopFails + "menu check_zombie_containers_startup yolo false"

	r := w.run("stubs; "+menu, "s\n1\n")
	r.want(t, "s: container 1 of 1 is chosen and its stop fails the launch", 2)

	r = w.run("stubs; "+menu, "s\n0\n")
	r.want(t, "s: 0 is out of range, nothing is stopped", 0)
	r.says(t, "and says so", "Invalid selection: 0 (skipped)", 1)

	r = w.run("stubs; "+menu, "s\n2\n")
	r.want(t, "s: one past the last is out of range, nothing is stopped", 0)
	r.says(t, "and says so", "Invalid selection: 2 (skipped)", 1)

	r = w.run("stubs; "+menu, "s\n\n")
	r.want(t, "s: choosing nothing stops nothing", 0)

	r = w.run("stubs; "+menu, "x\ny\nz\ni\n")
	r.want(t, "three wrong answers give up before a fourth is read", 2)
	r.says(t, "after two re-prompts", "Invalid choice", 2)
	r.says(t, "naming the tries", "No valid answer in 3 tries", 1)
}

func TestTheProjectMenusSelectionStopsOnlyWhatIsInRange(t *testing.T) {
	w := newMenuWorld(t)
	menu := menuStopFails + "menu check_project_containers_startup proj yolo false"

	r := w.run("stubs; "+menu, "m\n1\n")
	r.want(t, "m: container 1 of 1 is chosen and its stop fails the launch", 2)

	r = w.run("stubs; "+menu, "m\n0\n")
	r.want(t, "m: 0 is out of range, nothing is stopped", 0)

	r = w.run("stubs; "+menu, "m\n2\n")
	r.want(t, "m: one past the last is out of range, nothing is stopped", 0)

	r = w.run("stubs; "+menu, "m\n\n")
	r.want(t, "m: choosing nothing stops nothing", 0)

	r = w.run("stubs; "+menu, "s\n")
	r.want(t, "s: stop all, and its failure fails the launch", 2)

	r = w.run(`FAKE_PS_OUT=$'\nproj_yolo\n\n' menu check_project_containers_startup proj yolo true`)
	r.says(t, "blank lines in a listing are not containers", "alongside 1 running", 1)
}

func TestCcyTopSelectionStopsOnlyWhatIsInRange(t *testing.T) {
	w := newMenuWorld(t)
	menu := menuStopFails + "menu show_container_top yolo"

	r := w.run("stubs; "+menu, "0\nq\n")
	r.want(t, "0 is out of range, then q quits", 0)
	r.says(t, "and says the range", "Invalid number: 0 (valid range: 1-1)", 1)
	r.says(t, "and asks again", "Invalid input", 1)

	r = w.run("stubs; "+menu, "2\nq\n")
	r.want(t, "one past the last is out of range, then q quits", 0)
	r.says(t, "and says the range", "Invalid number: 2 (valid range: 1-1)", 1)

	r = w.run("stubs; "+menu, "1\n")
	r.want(t, "1 is chosen and its failed stop fails ccy --top", 1)

	r = w.run("stubs; "+menu, "a\n")
	r.want(t, "a: stop all, and its failure fails ccy --top", 1)

	r = w.run(`stubs; FAKE_PS_OUT="" menu show_container_top yolo`)
	r.want(t, "nothing running is not an error", 0)
	r.says(t, "and says so", "No CCY containers currently running", 1)
}

func TestTheStaleCleanupAsksForExitedAndCreatedAndSaysWhatFailed(t *testing.T) {
	w := newMenuWorld(t)

	r := w.run(`FAKE_PODMAN_LOG="$SCRATCH/podman.log" menu clean_stale_containers_startup yolo; out="$out|$(<"$SCRATCH/podman.log")"`)
	r.want(t, "one stale container is removed", 0)
	r.says(t, "and counted", "Cleaned up 1 stale container(s)", 1)
	r.says(t, "asked for the suffix's name", "name=_yolo", 1)
	r.says(t, "asked for exited", "status=exited", 1)
	r.says(t, "asked for created", "status=created", 1)

	r = w.run(`FAKE_RM_EXIT=1 FAKE_RM_ERR="Error: busy" menu clean_stale_containers_startup yolo`)
	r.want(t, "a removal that failed is shown, not the cleanup's failure", 0)
	r.says(t, "with its cause", "✗ (Error: busy)", 1)
	r.says(t, "counted as failed", "Cleaned 0, failed to remove 1 container(s)", 1)
	r.says(t, "never as cleaned up", "Cleaned up", 0)

	r = w.run(`FAKE_PS_OUT="" menu clean_stale_containers_startup yolo`)
	r.want(t, "nothing stale is success", 0)
	r.says(t, "and prints no banner", "Cleaning Up Stale Containers", 0)

	r = w.run(`FAKE_PS_OUT=$'\n\n' menu clean_stale_containers_startup yolo`)
	r.says(t, "blank lines in the listing are not containers", "Cleaning Up Stale Containers", 0)

	r = w.run(`stubs; FAKE_RM_EXIT=1 FAKE_RM_ERR="Error: busy" menu show_container_top yolo`, "q\n")
	r.want(t, "ccy --top goes on past a removal that failed", 0)
}
