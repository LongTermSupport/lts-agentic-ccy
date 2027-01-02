package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// menuPrelude sources the libraries the two container menus and the cross-engine cleanup need, then
// gives them what the launcher gives them: the engine's wrapper, the front's folder and the engine.
const menuPrelude = `
for lib in common-pure prompt-read docker-health docker-network-cleanup; do
    source "$LIB/$lib.bash" || exit 90
done
container_cmd() { "$CONTAINER_ENGINE" "$@"; }
SCRIPT_DIR="$FRONT"
CONTAINER_ENGINE=podman
`

// menuStubs replaces the zombie scan and the per-row stats, which a menu test is not about, after the
// library so these definitions win.
const menuStubs = `
find_zombie_containers() { printf '%s\n' "other_yolo"; }
get_container_stats() { printf '1%%|1MiB\n'; }
get_container_uptime() { printf 'a minute\n'; }
`

// fakePodman answers the front's engine calls: ps FAKE_PS_* (FAKE_PS_RELIST, when set, for a listing
// by one container's own name), stop FAKE_STOP_*, container exists FAKE_EXISTS_EXIT, inspect
// FAKE_INSPECT_*.
const fakePodman = `#!/usr/bin/env bash
case "$1" in
ps) out="${FAKE_PS_OUT-proj_yolo
}"
    [[ " $* " == *" name=_"* || -z "${FAKE_PS_RELIST+set}" ]] || out="$FAKE_PS_RELIST"
    printf '%s' "$out"; printf '%s' "${FAKE_PS_ERR:-}" >&2; exit "${FAKE_PS_EXIT:-0}" ;;
inspect) printf '%s' "${FAKE_INSPECT_OUT-true 4f9c2b7d1e80
}";printf '%s' "${FAKE_INSPECT_ERR:-}" >&2; exit "${FAKE_INSPECT_EXIT:-0}" ;;
stop) printf '%s' "${FAKE_STOP_ERR:-}" >&2; exit "${FAKE_STOP_EXIT:-0}" ;;
container) exit "${FAKE_EXISTS_EXIT:-0}" ;;
info) printf 'true\n'; exit 0 ;;
esac
echo "fake podman: unscripted: $*" >&2
exit 99
`

// fakeDocker answers the cleanup's Docker calls with FAKE_D*, logging each call.
const fakeDocker = `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_DOCKER_LOG"
case "$1 ${2:-}" in
"network rm") printf '%s' "${FAKE_DNETRM_ERR:-}" >&2; exit "${FAKE_DNETRM_EXIT:-0}" ;;
"network ls") printf '%s' "${FAKE_DNETLS_OUT-}"; exit 0 ;;
"network prune") printf '%s' "${FAKE_DPRUNE_ERR:-}" >&2; exit "${FAKE_DPRUNE_EXIT:-0}" ;;
esac
case "$1" in
info) printf '%s\n' '[name=seccomp,profile=builtin name=rootless]'; exit 0 ;;
ps)
    if [[ " $* " == *" -a "* || " $* " == *" --all "* ]]; then
        named="${*##*name=}"; named="${named%% *}"
        printf '%s' "${FAKE_DSTORE_OUT-$named
}"; exit 0
    fi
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

const (
	lockedErr  = "Error: database is locked"
	deniedErr  = "Error: permission denied"
	daemonErr  = "Cannot connect to the Docker daemon"
	engineFail = "125"
)

// dockerMenuWorld is the real libraries and the real Go front, with a fake podman and a fake docker first
// on PATH, so no real engine is touched.
type dockerMenuWorld struct {
	*allowedWorld
	dockerLog string
}

func newDockerMenuWorld(t *testing.T) *dockerMenuWorld {
	t.Helper()

	w := &dockerMenuWorld{allowedWorld: newAllowedWorld(t)}
	bin := filepath.Join(w.root, "bin")

	for name, body := range map[string]string{"podman": fakePodman, "docker": fakeDocker} {
		if err := rootfs.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	w.dockerLog = filepath.Join(w.root, "docker.log")

	return w
}

// menuRun is what a script ended with, what it said on stdout and stderr together, and the calls
// the fake docker logged, one per line joined by ';'.
type menuRun struct {
	rc  int
	out string
	log string
}

// run runs script after the prelude, with input as its stdin and the fake engines' variables in env
// as KEY=value strings.
func (w *dockerMenuWorld) run(t *testing.T, script, input string, env ...string) menuRun {
	t.Helper()

	if err := rootfs.WriteFile(w.dockerLog, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), testbound.Wait)
	defer cancel()

	// Bash reads the script from a file and stdin stays the menu's answers, so the script is never a
	// -c argument; bash needs no execute bit to run it.
	scriptPath := filepath.Join(w.root, "case.bash")
	if err := rootfs.WriteFile(scriptPath, []byte(menuPrelude+script), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(ctx, "bash", scriptPath)
	cmd.Stdin = strings.NewReader(input)
	cmd.Dir = w.root
	cmd.Env = append(slices.Clone(w.env), "LIB="+w.lib, "FRONT="+w.front, "FAKE_DOCKER_LOG="+w.dockerLog)
	cmd.Env = append(cmd.Env, env...)

	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out

	got := menuRun{}

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("bash did not run: %v", err)
		}

		got.rc = exit.ExitCode()
	}

	raw, err := os.ReadFile(w.dockerLog)
	if err != nil {
		t.Fatal(err)
	}

	// The engine's posture read, the store look-ups and the network look-ups are how the front checks
	// itself; the calls a test is about are the listings, stops, removals and prunes.
	var calls []string

	for line := range strings.SplitSeq(string(raw), "\n") {
		if line != "" && !strings.HasPrefix(line, "info ") && !strings.HasPrefix(line, "ps --all ") &&
			!strings.HasPrefix(line, "network ls ") {
			calls = append(calls, line+";")
		}
	}

	got.out = out.String()
	got.log = strings.Join(calls, "")

	return got
}

// lines is how many lines of text match the pattern, as grep -c counts them.
func lines(text, pattern string) int {
	re := regexp.MustCompile(pattern)
	n := 0

	for line := range strings.SplitSeq(text, "\n") {
		if re.MatchString(line) {
			n++
		}
	}

	return n
}

// expectLines fails the test for each pattern whose count of matching lines is not the one wanted.
func expectLines(t *testing.T, text string, want map[string]int) {
	t.Helper()

	for pattern, n := range want {
		if got := lines(text, pattern); got != n {
			t.Errorf("%d lines match %q, want %d; output:\n%s", got, pattern, n, text)
		}
	}
}

type containerMenuCase struct {
	name   string
	call   string
	input  string
	env    []string
	rc     int
	output map[string]int
}

func runMenuCases(t *testing.T, cases []containerMenuCase) {
	t.Helper()

	w := newDockerMenuWorld(t)

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := w.run(t, menuStubs+c.call, c.input, c.env...)
			if got.rc != c.rc {
				t.Errorf("exit %d, want %d; output:\n%s", got.rc, c.rc, got.out)
			}

			expectLines(t, got.out, c.output)
		})
	}
}

// A headless launch nobody can answer takes the menu's one safe answer, and a menu given no answer,
// or three wrong ones, gives up (2) instead of looping on its own input. The menu once printed
// "Invalid choice" 2.4 million times on a session's input fifo.
// Ports the existing-containers section of scripts/test-ccy-container-menus.bash of fedora-desktop.
func TestTheExistingContainersMenuNeverLoopsOnInputNobodyAnswers(t *testing.T) {
	t.Parallel()

	runMenuCases(t, []containerMenuCase{
		{
			name: "unattended continues alongside without asking", call: "check_project_containers_startup proj yolo true",
			rc: 0, output: map[string]int{
				"Unattended launch: starting alongside 1 running container": 1, "Options:": 0,
			},
		},
		{
			name: "attended with the input closed gives up", call: "check_project_containers_startup proj yolo false",
			rc: 2, output: map[string]int{"No answer: the input closed": 1},
		},
		{
			name: "three wrong answers give up after two re-prompts", call: "check_project_containers_startup proj yolo false",
			input: "x\ny\nz\nc\n", rc: 2, output: map[string]int{"Invalid choice": 2},
		},
		{
			name: "a wrong answer then c continues", call: "check_project_containers_startup proj yolo false",
			input: "x\nc\n", rc: 0,
		},
		{
			name: "q is the person quitting", call: "check_project_containers_startup proj yolo false",
			input: "q\n", rc: 1,
		},
	})
}

// A listing or a stop that failed fails the launch with the engine's own words; it is never read as
// "no containers" or "may already be stopped".
// Ports the listings-and-stops section of scripts/test-ccy-container-menus.bash of fedora-desktop.
func TestListingsAndStopsSayWhatFailed(t *testing.T) {
	t.Parallel()

	psFails := []string{"FAKE_PS_EXIT=" + engineFail, "FAKE_PS_ERR=" + lockedErr}
	stopFails := []string{"FAKE_STOP_EXIT=" + engineFail, "FAKE_STOP_ERR=" + deniedErr}

	runMenuCases(t, []containerMenuCase{
		{
			name: "a listing that failed fails the launch", call: "check_project_containers_startup proj yolo false",
			env: psFails, rc: 2, output: map[string]int{"could not be listed: .*database is locked": 1, "Options:": 0},
		},
		{
			name: "s stops a container and continues", call: "check_project_containers_startup proj yolo false",
			input: "s\n", rc: 0, output: map[string]int{"Stopping proj_yolo... ✓": 1},
		},
		{
			name: "s on a container the store no longer has continues", call: "check_project_containers_startup proj yolo false",
			input: "s\n", env: []string{"FAKE_STOP_EXIT=" + engineFail, "FAKE_EXISTS_EXIT=1"}, rc: 0,
			output: map[string]int{"Stopping proj_yolo... already gone": 1},
		},
		{
			name: "s with a stop that failed fails the launch", call: "check_project_containers_startup proj yolo false",
			input: "s\n", env: stopFails, rc: 2,
			output: map[string]int{"Stopping proj_yolo... ✗ .*permission denied": 1, "may already": 0},
		},
		{
			name: "orphans a with a stop that failed fails the launch", call: "check_zombie_containers_startup yolo false",
			input: "a\n", env: stopFails, rc: 2, output: map[string]int{"All orphaned containers stopped": 0},
		},
		{
			name: "the stale cleanup whose listing failed is a failure", call: "clean_stale_containers_startup yolo",
			env: psFails, rc: 1, output: map[string]int{"database is locked": 1},
		},
		{
			name: "ccy --top whose listing failed is a failure", call: "show_container_top yolo",
			env: psFails, rc: 1, output: map[string]int{"No CCY containers": 0},
		},
	})
}

// The zombie scan is judged as the library defines it: a listing that failed is a failure, an
// inspect that failed on a container still listed is the engine failing, and one that exited
// between the two calls is skipped.
// Ports the zombie-scan cases of scripts/test-ccy-container-menus.bash of fedora-desktop.
func TestTheZombieScanFailsOnAnEngineFailureAndSkipsAContainerThatExited(t *testing.T) {
	t.Parallel()

	w := newDockerMenuWorld(t)

	cases := []struct {
		name   string
		env    []string
		rc     int
		output map[string]int
		want   *string
	}{
		{
			name: "a listing that failed", env: []string{"FAKE_PS_EXIT=" + engineFail, "FAKE_PS_ERR=" + lockedErr},
			rc: 1, output: map[string]int{"database is locked": 1},
		},
		{
			name: "an inspect that failed on a listed container",
			env:  []string{"FAKE_INSPECT_EXIT=" + engineFail, "FAKE_INSPECT_ERR=" + lockedErr}, rc: 1,
			output: map[string]int{"inspect container proj_yolo: .*database is locked": 1},
		},
		{
			name: "a container that exited before its inspect",
			env: []string{
				"FAKE_INSPECT_EXIT=" + engineFail, "FAKE_INSPECT_ERR=Error: no such container", "FAKE_PS_RELIST=",
			},
			rc: 0, want: text(""),
		},
		{name: "a TTY container with no client process", rc: 0, want: text("proj_yolo")},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := w.run(t, "find_zombie_containers yolo", "", c.env...)
			if got.rc != c.rc {
				t.Errorf("exit %d, want %d; output:\n%s", got.rc, c.rc, got.out)
			}

			expectLines(t, got.out, c.output)

			if c.want != nil && strings.TrimSpace(got.out) != *c.want {
				t.Errorf("said %q, want %q", strings.TrimSpace(got.out), *c.want)
			}
		})
	}
}

// The table of --top says what it knows of each row: an orphan only when the scan lists it, and
// unknown when the scan could not look.
func TestTheTopTableCallsAnOrphanOnlyWhatTheScanLists(t *testing.T) {
	t.Parallel()

	const stats = "get_container_stats() { printf '1%%|1MiB\\n'; }\nget_container_uptime() { printf 'a minute\\n'; }\n"

	for want, env := range map[string][]string{
		`orphan\?`: nil,
		"active":   {"FAKE_INSPECT_OUT=false 4f9c2b7d1e80"},
		"unknown":  {"FAKE_INSPECT_EXIT=" + engineFail, "FAKE_INSPECT_ERR=" + lockedErr},
	} {
		got := newDockerMenuWorld(t).run(t, stats+"show_container_top yolo", "q\n", env...)

		expectLines(t, got.out, map[string]int{"proj_yolo .* " + want: 1})
	}
}

// Ports the orphaned-containers section of scripts/test-ccy-container-menus.bash of fedora-desktop.
func TestTheOrphanedContainersMenuNeverLoopsOnInputNobodyAnswers(t *testing.T) {
	t.Parallel()

	runMenuCases(t, []containerMenuCase{
		{
			name: "unattended leaves them running without asking", call: "check_zombie_containers_startup yolo true",
			rc: 0, output: map[string]int{"Unattended launch: leaving 1 container": 1},
		},
		{name: "attended with the input closed gives up", call: "check_zombie_containers_startup yolo false", rc: 2},
		{
			name: "three wrong answers give up", call: "check_zombie_containers_startup yolo false",
			input: "x\ny\nz\n", rc: 2,
		},
		{name: "i continues", call: "check_zombie_containers_startup yolo false", input: "i\n", rc: 0},
	})
}

// The Docker side of the cross-engine network cleanup stops on the first failure, with the engine's
// words, and never goes on to remove or prune what a failed stop or listing left in place.
// Ports the cross-engine section of scripts/test-ccy-container-menus.bash of fedora-desktop.
func TestTheDockerNetworkCleanupStopsOnTheFirstFailure(t *testing.T) {
	t.Parallel()

	w := newDockerMenuWorld(t)

	const (
		projectCall = `ccy_docker_network_cleanup project proj_net`
		allCall     = `ccy_docker_network_cleanup all`
	)

	cases := []struct {
		name   string
		call   string
		env    []string
		rc     int
		log    *string
		output map[string]int
		logs   map[string]int
	}{
		{
			name: "a stops the network's containers then removes it", call: projectCall, rc: 0,
			log: text("ps --filter network=proj_net --format {{.Names}};stop web;stop db;network rm proj_net;"),
		},
		{
			name: "a goes on past a network already gone", call: projectCall + " other_net", rc: 0,
			env:  []string{"FAKE_DNETRM_EXIT=1", "FAKE_DNETRM_ERR=Error: network proj_net not found"},
			logs: map[string]int{"^network rm": 2},
		},
		{
			name: "a stops at a removal that failed", call: projectCall + " other_net", rc: 1,
			env: []string{
				"FAKE_DNETRM_EXIT=1", "FAKE_DNETRM_ERR=Error: network has active endpoints", "FAKE_DNETLS_OUT=proj_net\n",
			},
			output: map[string]int{"could not be removed: .*active endpoints": 1}, logs: map[string]int{"^network rm": 1},
		},
		{
			name: "a stops at a stop that failed and leaves the network", call: projectCall, rc: 1,
			env:    []string{"FAKE_DSTOP_EXIT=1", "FAKE_DSTOP_ERR=" + deniedErr, "FAKE_DSTORE_OUT=web\ndb\n"},
			output: map[string]int{"Stopping web... ✗ .*permission denied": 1}, logs: map[string]int{"network rm": 0},
		},
		{
			name: "a stops at a listing that failed with nothing stopped", call: projectCall, rc: 1,
			env:    []string{"FAKE_DPS_EXIT=1", "FAKE_DPS_ERR=" + daemonErr},
			output: map[string]int{"could not be listed: .*Cannot connect": 1}, logs: map[string]int{"^stop|^network rm": 0},
		},
		{
			name: "a never reads an engine warning as a container name", call: projectCall, rc: 0,
			env:  []string{"FAKE_DPS_ERR=WARNING: a warning\n"},
			logs: map[string]int{"stop WARNING": 0},
		},
		{
			name: "b stops every running container then prunes", call: allCall, rc: 0,
			log: text("ps --format {{.Names}};stop web;stop db;stop other;network prune -f;"),
		},
		{
			name: "b with no container running prunes", call: allCall, rc: 0, env: []string{"FAKE_DPS_OUT="},
			log: text("ps --format {{.Names}};network prune -f;"),
		},
		{
			name: "b stops at a stop that failed with nothing pruned", call: allCall, rc: 1,
			env:    []string{"FAKE_DSTOP_EXIT=1", "FAKE_DSTOP_ERR=" + deniedErr, "FAKE_DSTORE_OUT=web\n"},
			output: map[string]int{"Stopping web... ✗ .*permission denied": 1, "continuing": 0}, logs: map[string]int{"prune": 0},
		},
		{
			name: "b stops at a listing that failed with nothing pruned", call: allCall, rc: 1,
			env:  []string{"FAKE_DPS_EXIT=1", "FAKE_DPS_ERR=" + daemonErr},
			logs: map[string]int{"^stop|^network prune": 0},
		},
		{
			name: "b fails on a prune that failed and never says pruned", call: allCall, rc: 1,
			env:    []string{"FAKE_DPRUNE_EXIT=1", "FAKE_DPRUNE_ERR=Error: prune refused"},
			output: map[string]int{"networks pruned": 0, "prune refused": 1},
		},
		{name: "an unknown mode is refused", call: `ccy_docker_network_cleanup sideways`, rc: 64},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := w.run(t, c.call, "", c.env...)
			if got.rc != c.rc {
				t.Errorf("exit %d, want %d; output:\n%s", got.rc, c.rc, got.out)
			}

			expectLines(t, got.out, c.output)
			expectLines(t, strings.ReplaceAll(got.log, ";", "\n"), c.logs)

			if c.log != nil && got.log != *c.log {
				t.Errorf("docker was called %q, want %q", got.log, *c.log)
			}
		})
	}
}

// The launcher calls the cleanup and the menus the way the library's contract needs: a stop ends the
// launch, a headless launch takes the unattended answers, and a menu with no answer fails the launch
// while q exits cleanly.
// Ports the launcher section of scripts/test-ccy-container-menus.bash of fedora-desktop.
func TestTheLauncherCallsTheMenusAndTheCleanupAsTheLibraryNeeds(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join(launcherDir(t), "claude-yolo"))
	if err != nil {
		t.Fatal(err)
	}

	launcher := string(raw)

	for _, c := range []struct {
		what string
		got  int
		want int
	}{
		{
			"the project cleanup stops the launch on failure",
			strings.Count(launcher, `ccy_docker_network_cleanup project "${DOCKER_NETWORKS[@]}" || exit 1`), 1,
		},
		{
			"the all cleanup stops the launch on failure",
			strings.Count(launcher, `ccy_docker_network_cleanup all || exit 1`), 1,
		},
		{"nothing goes on past a stop", strings.Count(launcher, "could not be stopped (continuing)"), 0},
		{
			"a headless launch takes the unattended answers",
			strings.Count(between(t, launcher, "\nCCY_NO_CONTAINER_PROMPTS=", "\nfi\n"), `if [ "$HEADLESS_MODE" = true ]; then`), 1,
		},
		{
			"both menus are called with CCY_NO_CONTAINER_PROMPTS",
			strings.Count(launcher, `"$CCY_NO_CONTAINER_PROMPTS" || container_menu_rc=$?`), 2,
		},
		{
			"a menu with no answer fails the launch and q takes the cancel status",
			strings.Count(between(t, launcher, "\nccy_container_menu_exit()", "\n}\n"), `[ "$rc" -eq 1 ] && exit "$CCY_CANCEL_STATUS"`), 1,
		},
	} {
		if c.got != c.want {
			t.Errorf("%s: found %d, want %d", c.what, c.got, c.want)
		}
	}
}
