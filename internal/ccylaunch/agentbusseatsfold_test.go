package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// A ccy session is in an agent team only when its launch names it. lib/agent-bus-seats.bash asks
// ccy-teams to check the list and take the seats, and lib/agent-bus-membership.bash tells the
// container about the bus and, once the container has gone, has the host's pingbus tell each team
// of a seat that ended without its goodbye. The real libraries run here against a fake agent-bus,
// ccy-teams, pingbus, podman and clock that log every call; the launcher's own cleanup is cut out
// of the launcher and run, because its trap ordering is what a closed terminal exercises.

const abfSeatsFakeAgentBus = `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_BUS_LOG"
if [ "$1 $2" = "seat check" ]; then
    if [ "${FAKE_CHECK_RC:-0}" -ne 0 ]; then
        echo "agent-bus seat check: refused (fake)" >&2
        exit "$FAKE_CHECK_RC"
    fi
    if [ -n "${FAKE_CHECK_OUT+set}" ]; then
        printf '%s' "$FAKE_CHECK_OUT"
        exit 0
    fi
    list="${3//[[:space:]]/}"
    case ",$list," in
    *,,*)
        echo "agent-bus seat check: an empty item in '$3'" >&2
        exit 64
        ;;
    esac
    if [ "${4:-}" = --resolved ] && [[ ",$list," =~ ,[a-z][a-z0-9-]*, ]]; then
        echo "agent-bus seat check: a team alone is answered on a terminal (fake)" >&2
        exit 64
    fi
    printf '%s\n' "$list"
    exit 0
fi
if [ "$1 $2" = "seat take" ]; then
    echo "CHANGED seat $3 fake-handle"
    exit "${FAKE_TAKE_RC:-0}"
fi
echo "fake agent-bus: unexpected call: $*" >&2
exit 70
`

const abfSeatsFakeCcyTeams = `#!/usr/bin/env bash
if [ "$1 $2" = "internal seat-resume" ]; then
    printf 'ccy-teams internal seat-resume %s %s %s %s\n' "$3" "$6" "$4" "$5" >>"$FAKE_BUS_LOG"
    list=$6 before=${5#--before=}
    shift 7
    [ -z "${FAKE_RESUME_OUT+x}" ] || { printf '%s' "$FAKE_RESUME_OUT" && exit 0; }
    for a in "$@"; do
        case "$a" in --continue | -c) printf 'ccy: refuses --continue in a team seat.\n  Resume the conversation the seats recorded:\n    ccy --teams %s\n' "$list" >&2 && exit 64 ;; esac
    done
    printf '%s\0' "$before" "$@"
    case " $* " in *" --resume "* | *" -r "*) ;; *) [ -z "${FAKE_SEAT_CONVERSATION:-}" ] || printf '%s\0' --resume "$FAKE_SEAT_CONVERSATION" ;; esac
    exit 0
fi
case "$1 $2 $3" in
"internal seat-check "*@v2-*) printf '%s\n' "$3" && exit 0 ;;
"internal seat-take "*@v2-*) exit 0 ;;
esac
case "$1 $2" in
"internal seat-check" | "internal seat-take")
    command -v agent-bus >/dev/null || {
        echo "ccy-teams: internal $2: agent-bus is not installed; an agent-bus (v1) team needs it: install it with play-agent-bus.yml, or launch on teamchat teams only." >&2
        exit 78
    } ;;
esac
case "$1 $2" in
"internal seat-check") shift 2 && exec agent-bus seat check "$@" ;;
"internal seat-take") shift 2 && exec agent-bus seat take "$@" ;;
"internal bus-disconnected") printf '%s\n' "$3" >>"$FAKE_BUS_LOG.status" && shift 3 && exec "$@" ;;
esac
if [ "$1 $2" = "internal launch-args" ]; then
    printf 'ccy-teams internal launch-args %s %s %s\n' "$3" "$4" "$5" >>"$FAKE_BUS_LOG"
    printf '%s\n' "$*" >>"$FAKE_BUS_LOG.launch"
    [ "${FAKE_INIT_RC:-0}" -eq 0 ] || { echo "ccy-teams: launch-args refused (fake)" >&2; exit "$FAKE_INIT_RC"; }
    printf '%s\n' "$4/.claude/ccy/pingbus/seats" -v "/run/user/1000/ccy/membership/$3:/run/ccy/membership:ro${6:+,Z}" \
        -e PINGBUS_MEMBERSHIP=/run/ccy/membership
    exit 0
fi
printf 'ccy-teams %s\n' "$*" >>"$FAKE_BUS_LOG"
if [ "$1 $2" = "describe-seats --block" ]; then
    printf 'This session is on teams (fake block): %s\n' "$3"
    exit "${FAKE_BLOCK_RC:-0}"
fi
[ "${FAKE_CHOOSE_TEAMS_RC:-0}" -eq 0 ] || exit "$FAKE_CHOOSE_TEAMS_RC"
[ -z "${FAKE_CHOOSE_TEAMS-x}" ] || printf '%s\n' "${FAKE_CHOOSE_TEAMS-2@team-a}"
`

const abfSeatsFakePingbus = `#!/usr/bin/env bash
printf 'pingbus %s\n' "$*" >>"$FAKE_BUS_LOG"
if [ -n "${FAKE_PINGBUS_SLEEP:-}" ]; then
    sleep "$FAKE_PINGBUS_SLEEP" </dev/null >>"$FAKE_BUS_LOG.sleep" 2>>"$FAKE_BUS_LOG.sleep"
    echo "pingbus done" >>"$FAKE_BUS_LOG"
fi
if [ "${FAKE_PINGBUS_RC:-0}" -ne 0 ]; then
    echo "pingbus: refused (fake)" >&2
fi
exit "${FAKE_PINGBUS_RC:-0}"
`

const abfSeatsFakeDate = `#!/usr/bin/env bash
if [ "$*" = "+%s%3N" ] && [ -n "${FAKE_NOW_MS:-}" ]; then
    echo "$FAKE_NOW_MS"
    exit 0
fi
exec "$FAKE_REAL_DATE" "$@"
`

const abfSeatsFakePodman = `#!/usr/bin/env bash
printf 'podman %s\n' "$*" >>"$FAKE_BUS_LOG"
pid=""
if [ -f "${FAKE_CTR_PID:-}" ]; then pid=$(cat "$FAKE_CTR_PID"); fi
case "$1" in
ps)
    [ "${FAKE_PS_RC:-0}" -eq 0 ] || { echo "podman: ps refused (fake)" >&2; exit "$FAKE_PS_RC"; }
    if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then echo 0123456789ab; fi
    ;;
stop) kill "$pid" && rm -f "$FAKE_CTR_PID" && echo "$4" ;;
*) echo "fake podman: unexpected call: $*" >&2 && exit 70 ;;
esac
`

// seatsDriver is what every case runs: the libraries, the launcher's debug and cleanup cut out of
// it, stubs for the steps that need keys, and the helper functions the cases call.
const seatsDriver = `. "$LIB_DIR/common-pure.bash"
. "$LIB_DIR/agent-bus-membership.bash"
. "$LIB_DIR/agent-bus-seats.bash"
ccy_tmux_current_session() { [ "${FAKE_SESSION_RC:-0}" -eq 0 ] || return 1; printf '%s' "${FAKE_SESSION-ccy-proj-1}"; }
container_cmd() { podman "$@"; }
. "$LIFTED"
_probe_agent_stop() { :; }
ccy_askpass_passphrase_discard() { :; }
ccy_agent_filter_stop() { :; }
DEBUG_CCY=false DEBUG_LOG="" CONFIG_TEMP="$FAKE_CTR_PID.config"
launch_then_wait_on_the_container() {
    ccy_seats_take "$@" >/dev/null || return
    trap cleanup EXIT
    echo "$$" >"$FAKE_LAUNCHER_PID"
    sh -c 'echo "$$" >"$FAKE_CTR_PID" && exec sleep 30'
}
resume_and_show() {
    local list="$1" relaunch="$2" s=0
    shift 2
    CLAUDE_ARGS=("$@") CLAUDE_ARGS_BEFORE_SEPARATOR="${PRESET_BEFORE-}"
    ccy_seats_resume "$list" "$relaunch" "${GIVEN:-$list}" || s=$?
    printf '%s|' "$CLAUDE_ARGS_BEFORE_SEPARATOR" "${CLAUDE_ARGS[@]}"
    return "$s"
}
take_and_show() {
    ccy_seats_take "$@"
    local s=$?
    printf '%s|' "${CCY_SEAT_RUN_ARGS[@]}"
    return "$s"
}
mounts_then_take() {
    local DOCKER_MOUNTS=(-v /a:/b) SSH_MOUNTS=(-v /k:/k:ro) GUI_MOUNTS=(-v /g:/g)
    ccy_seats_take "$@"
}
take_then_disconnect() {
    ccy_seats_take "$@" >/dev/null || return
    ccy_bus_disconnected
}
take_then_cleanup_mashed() {
    ccy_seats_take "$@" >/dev/null || return
    (for _ in 1 2 3 4 5; do sleep 0.2; kill -INT 0; done) &
    cleanup
}
cleanup_then_show_signals() {
    ccy_seats_take "$@" >/dev/null || return
    cleanup
    trap -p INT HUP
}
canon() {
    ccy_teams_canonical_args "$@" | tr "\0" "|"
}
"$@"
printf 'rc=%s' "$?"
`

type seatWorld struct {
	t                *testing.T
	root, bin, libs  string
	log, lifted, drv string
	teamsOnlyBin     string
}

func newSeatWorld(t *testing.T) *seatWorld {
	t.Helper()

	for _, tool := range []string{"bash", "setsid", "timeout", "tr"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("%s is not installed: %v", tool, err)
		}
	}

	libs := filepath.Join(launcherDir(t), "lib")
	for _, f := range []string{"common-pure", "agent-bus-membership", "agent-bus-seats"} {
		fileText(t, filepath.Join(libs, f+".bash"))
	}

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
	lifted := regexp.MustCompile(`(?ms)^(?:debug|cleanup)\(\) \{\n.*?^\}\n`).FindAllString(launcher, -1)

	if len(lifted) != 2 {
		t.Fatalf("expected the launcher's debug and cleanup, found %d functions", len(lifted))
	}

	root := t.TempDir()
	w := &seatWorld{
		t: t, root: root, bin: filepath.Join(root, "bin"), libs: libs,
		log: filepath.Join(root, "bus.log"), lifted: filepath.Join(root, "lifted.bash"), drv: filepath.Join(root, "lib-run.bash"),
		teamsOnlyBin: filepath.Join(root, "teams-only-bin"),
	}

	for _, d := range []string{w.bin, w.teamsOnlyBin} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	for name, text := range map[string]string{"agent-bus": abfSeatsFakeAgentBus, "ccy-teams": abfSeatsFakeCcyTeams, "pingbus": abfSeatsFakePingbus, "date": abfSeatsFakeDate, "podman": abfSeatsFakePodman} {
		if err := rootfs.WriteFile(filepath.Join(w.bin, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range []string{"ccy-teams", "pingbus"} {
		if err := rootfs.WriteFile(filepath.Join(w.teamsOnlyBin, name), []byte(map[string]string{"ccy-teams": abfSeatsFakeCcyTeams, "pingbus": abfSeatsFakePingbus}[name]), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	w.write("lifted.bash", strings.Join(lifted, "\n"))
	w.write("lib-run.bash", seatsDriver)

	return w
}

func (w *seatWorld) write(name, text string) {
	w.t.Helper()

	if err := rootfs.WriteFile(filepath.Join(w.root, name), []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func (w *seatWorld) text(name string) string {
	w.t.Helper()

	raw, err := rootfs.ReadFile(filepath.Join(w.root, name))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ""
		}

		w.t.Fatal(err)
	}

	return string(raw)
}

func (w *seatWorld) env(path string, extra ...string) []string {
	date, err := exec.LookPath("date")
	if err != nil {
		w.t.Fatal(err)
	}

	return append(inherited(), append([]string{
		"LIB_DIR=" + w.libs, "PATH=" + path, "CCY_MOUNT_RELABEL=z", "CCY_TEAMS_PINGBUS=" + filepath.Join(w.bin, "pingbus"),
		"XDG_RUNTIME_DIR=" + filepath.Join(w.root, "run"), "FAKE_BUS_LOG=" + w.log, "FAKE_CTR_PID=" + filepath.Join(w.root, "container.pid"),
		"FAKE_LAUNCHER_PID=" + filepath.Join(w.root, "launcher.pid"), "FAKE_REAL_DATE=" + date, "LIFTED=" + w.lifted,
	}, extra...)...)
}

// run runs one driver function with the fakes first on PATH and returns its stdout, ending in
// "rc=<n>". Later environment entries win over earlier ones.
func (w *seatWorld) run(env []string, args ...string) string {
	w.t.Helper()

	return w.runIn(w.bin+":"+os.Getenv("PATH"), env, false, args...)
}

func (w *seatWorld) runIn(path string, env []string, ownGroup bool, args ...string) string {
	w.t.Helper()

	w.write("bus.log", "")

	ctx, cancel := context.WithTimeout(w.t.Context(), tokenRunTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", append([]string{w.drv}, args...)...)
	cmd.Dir = w.root
	cmd.Env = w.env(path, env...)

	if ownGroup {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	}

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	if err := cmd.Run(); err != nil && out.Len() == 0 {
		w.t.Fatalf("the driver did not run: %v\n%s", err, errOut.String())
	}

	w.write("lib.err", errOut.String())

	return out.String()
}

// seatsDir makes the checkout's seats directory, which the launcher's cleanup looks for.
func (w *seatWorld) seatsDir() {
	w.t.Helper()

	if err := os.MkdirAll(filepath.Join(w.root, ".claude", "ccy", "pingbus", "seats"), 0o750); err != nil {
		w.t.Fatal(err)
	}
}

func abfYesNo(b bool) string {
	if b {
		return "yes"
	}

	return "no"
}

// waitFor polls until cond holds or ten seconds pass.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()

	for range 100 {
		if cond() {
			return
		}

		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("timed out waiting for %s", what)
}

func TestAClosedTerminalStopsTheContainerBeforePingbusIsRun(t *testing.T) {
	w := newSeatWorld(t)
	disconnectLog := filepath.Join(w.root, ".claude", "ccy", "pingbus", "disconnect.log")

	w.seatsDir()

	w.write("bus.log", "")

	ctx, cancel := context.WithTimeout(t.Context(), tokenRunTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", w.drv, "launch_then_wait_on_the_container", "dev1@team-a", "false", "false", "yolo-1")
	cmd.Dir = w.root
	cmd.Env = w.env(w.bin+":"+os.Getenv("PATH"), "FAKE_PINGBUS_SLEEP=1.5")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the container to start", func() bool {
		return strings.TrimSpace(w.text("container.pid")) != "" && strings.TrimSpace(w.text("launcher.pid")) != ""
	})

	containerPid, err := strconv.Atoi(strings.TrimSpace(w.text("container.pid")))
	if err != nil {
		t.Fatal(err)
	}

	launcherPid, err := strconv.Atoi(strings.TrimSpace(w.text("launcher.pid")))
	if err != nil {
		t.Fatal(err)
	}

	hangup := func() {
		t.Helper()

		if err := syscall.Kill(launcherPid, syscall.SIGHUP); err != nil {
			t.Fatal(err)
		}
	}

	hangup()
	waitFor(t, "pingbus to be run", func() bool { return strings.Contains(w.text("bus.log"), "pingbus seat disconnected") })
	hangup()

	if err := cmd.Wait(); err != nil && ctx.Err() != nil {
		t.Fatalf("the launcher did not end: %v", err)
	}

	order := regexp.MustCompile(`(?m)^(podman|pingbus).*$`).FindAllString(w.text("bus.log"), -1)
	for i, l := range order {
		if strings.HasPrefix(l, "pingbus seat disconnected") {
			order[i] = "pingbus"
		}
	}

	same(t, "a hangup while the container runs: it is stopped, then pingbus is run, to its end",
		"podman ps -q --filter name=^yolo-1$|podman stop -t 10 yolo-1|pingbus|pingbus done", strings.Join(order, "|"))
	same(t, "  the container's process has ended", "no", abfYesNo(syscall.Kill(containerPid, 0) == nil))

	statuses := strings.Split(strings.TrimSpace(w.text("bus.log.status")), "\n")
	same(t, "  ccy-teams is told the container still ran (its id, not an exit status)", "0123456789ab", statuses[len(statuses)-1])

	info, err := os.Stat(disconnectLog)
	if err != nil {
		t.Fatal(err)
	}

	logText := w.text(".claude/ccy/pingbus/disconnect.log")
	if !strings.Contains(logText, "launcher session=ccy-proj-1 ccy-teams is told the session ended with status 0123456789ab\n") {
		t.Errorf("the log names the container id ccy-teams was given:\n%s", logText)
	}

	if info.Mode().Perm() != 0o600 || strings.Count(logText, "launcher session=ccy-proj-1 the container yolo-1 still ran at the launcher's exit") != 1 ||
		strings.Count(logText, "launcher session=ccy-proj-1 pingbus seat disconnected exited 0\n") != 1 {
		t.Errorf("the disconnect log says so, owner-only: mode %v\n%s", info.Mode().Perm(), logText)
	}
}
