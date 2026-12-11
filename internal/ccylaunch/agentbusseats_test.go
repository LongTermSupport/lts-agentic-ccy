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

const seatsFakeAgentBus = `#!/usr/bin/env bash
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

const seatsFakeCcyTeams = `#!/usr/bin/env bash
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

const seatsFakePingbus = `#!/usr/bin/env bash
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

const seatsFakeDate = `#!/usr/bin/env bash
if [ "$*" = "+%s%3N" ] && [ -n "${FAKE_NOW_MS:-}" ]; then
    echo "$FAKE_NOW_MS"
    exit 0
fi
exec "$FAKE_REAL_DATE" "$@"
`

const seatsFakePodman = `#!/usr/bin/env bash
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

	for name, text := range map[string]string{"agent-bus": seatsFakeAgentBus, "ccy-teams": seatsFakeCcyTeams, "pingbus": seatsFakePingbus, "date": seatsFakeDate, "podman": seatsFakePodman} {
		if err := rootfs.WriteFile(filepath.Join(w.bin, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range []string{"ccy-teams", "pingbus"} {
		if err := rootfs.WriteFile(filepath.Join(w.teamsOnlyBin, name), []byte(map[string]string{"ccy-teams": seatsFakeCcyTeams, "pingbus": seatsFakePingbus}[name]), 0o755); err != nil {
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

func (w *seatWorld) calls() string {
	w.t.Helper()

	text := strings.TrimSuffix(w.text("bus.log"), "\n")
	if text == "" {
		return "none"
	}

	return strings.ReplaceAll(text, "\n", "|")
}

// seatsDir makes the checkout's seats directory, which the launcher's cleanup looks for.
func (w *seatWorld) seatsDir() {
	w.t.Helper()

	if err := os.MkdirAll(filepath.Join(w.root, ".claude", "ccy", "pingbus", "seats"), 0o750); err != nil {
		w.t.Fatal(err)
	}
}

// forgetLaunchArgs drops what earlier launch-args calls logged.
func (w *seatWorld) forgetLaunchArgs() {
	w.t.Helper()

	w.write("bus.log.launch", "")
}

func (w *seatWorld) stderrHas(s string) bool { return strings.Contains(w.text("lib.err"), s) }

func same(t *testing.T, label, want, got string) {
	t.Helper()

	if got != want {
		t.Errorf("%s:\n got %q\nwant %q", label, got, want)
	}
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}

	return "no"
}

func TestTheSeatCheckPrintsTheCanonicalListOrRefuses(t *testing.T) {
	w := newSeatWorld(t)

	same(t, "the canonical list", "dev1@team-a,qa2@team-b\nrc=0", w.run(nil, "ccy_seats_check", " dev1@team-a , qa2@team-b", "true"))
	same(t, "given as one argument", "seat check  dev1@team-a , qa2@team-b", w.calls())
	same(t, "64 is passed on", "rc=64", w.run([]string{"FAKE_CHECK_RC=64"}, "ccy_seats_check", "x", "true"))
	same(t, "78 is passed on", "rc=78", w.run([]string{"FAKE_CHECK_RC=78"}, "ccy_seats_check", "x", "true"))
	same(t, "nothing on stdout: refused 78", "rc=78", w.run([]string{"FAKE_CHECK_OUT="}, "ccy_seats_check", "dev1@team-a", "true"))
	same(t, "two lines: refused 78", "rc=78", w.run([]string{"FAKE_CHECK_OUT=a@b\nc@d"}, "ccy_seats_check", "dev1@team-a", "true"))
	same(t, "agent-bus missing, an agent-bus list: 78", "rc=78", w.runIn(w.teamsOnlyBin+":/usr/bin:/bin", nil, false, "ccy_seats_check", "dev1@team-a", "true"))

	if !w.stderrHas("play-agent-bus.yml") {
		t.Error("that refusal does not name the play that installs agent-bus")
	}

	same(t, "agent-bus missing, a teamchat list is checked without it", "1@v2-team\nrc=0", w.runIn(w.teamsOnlyBin+":/usr/bin:/bin", nil, false, "ccy_seats_check", "1@v2-team", "true"))
	same(t, "attended, a team alone is kept for the chooser", "team-a,qa@team-b\nrc=0", w.run(nil, "ccy_seats_check", "team-a,qa@team-b", "true"))
	same(t, "unattended, every seat is asked for", "rc=64", w.run(nil, "ccy_seats_check", "team-a", "false"))
	same(t, "  with --resolved", "seat check team-a --resolved", w.calls())
}

func TestTheSeatedLaunchsConversationIsCcyTeamsDecision(t *testing.T) {
	w := newSeatWorld(t)
	cid := "0f1e2d3c-4b5a-4968-8776-655443322110"

	same(t, "a plain seated launch gets the recorded --resume", "2|--model|x|--resume|"+cid+"|rc=0",
		w.run([]string{"FAKE_SEAT_CONVERSATION=" + cid}, "resume_and_show", "dev1@team-a", "", "--model", "x"))
	same(t, "  with the relaunch value, the list and the list as given", "ccy-teams internal seat-resume --relaunch= dev1@team-a --given=dev1@team-a --before=2", w.calls())

	w.run(nil, "resume_and_show", "dev1@team-a", "1", "--resume", "abc")
	same(t, "a relaunch passes its value on", "ccy-teams internal seat-resume --relaunch=1 dev1@team-a --given=dev1@team-a --before=2", w.calls())
	w.run([]string{"GIVEN=team-a", "PRESET_BEFORE=1"}, "resume_and_show", "dev1@team-a", "", "--model", "x")
	same(t, "the list as the person gave it, and the count already before a --, are what ccy-teams is told",
		"ccy-teams internal seat-resume --relaunch= dev1@team-a --given=team-a --before=1", w.calls())
	same(t, "a refusal is the launch's code, CLAUDE_ARGS untouched", "|--continue|rc=64", w.run(nil, "resume_and_show", "dev1@team-a", "", "--continue"))

	if !w.stderrHas("    ccy --teams dev1@team-a") {
		t.Error("the refusal does not name the plain launch")
	}

	same(t, "an answer without a count: 78, CLAUDE_ARGS untouched", "|--model|x|rc=78", w.run([]string{"FAKE_RESUME_OUT=x"}, "resume_and_show", "dev1@team-a", "", "--model", "x"))

	if !w.stderrHas("seat-resume") {
		t.Error("the refusal does not name the verb")
	}
}

func TestTakingSeatsTellsTheContainerAboutTheBus(t *testing.T) {
	w := newSeatWorld(t)
	mount := "-v|/run/user/1000/ccy/membership/ccy-proj-1:/run/ccy/membership:ro,Z|-e|PINGBUS_MEMBERSHIP=/run/ccy/membership"
	initCall := "ccy-teams internal launch-args"

	same(t, "a list in ccy's tmux: the label, the relabelled read-only mount and the marker", "--label|ccy-session=ccy-proj-1|"+mount+"|rc=0",
		w.run(nil, "take_and_show", "dev1@team-a,qa2@team-b", "false", "false", "yolo-1"))
	same(t, "interactive: the membership first, then take, then the launch block",
		initCall+" ccy-proj-1 "+w.root+" dev1@team-a,qa2@team-b|seat take dev1@team-a,qa2@team-b|ccy-teams describe-seats --block dev1@team-a,qa2@team-b", w.calls())

	w.forgetLaunchArgs()
	w.run(nil, "take_and_show", "dev1@team-a", "false", "false", "yolo-1")
	same(t, "launch-args is given the relabel, then -- and the mounts (none set)", "internal launch-args ccy-proj-1 "+w.root+" dev1@team-a Z --\n", w.text("bus.log.launch"))

	w.forgetLaunchArgs()
	w.run([]string{"CCY_MOUNT_RELABEL="}, "mounts_then_take", "dev1@team-a", "false", "false", "yolo-1")
	same(t, "no relabel is an empty argument; the launcher's three mount arrays follow --",
		"internal launch-args ccy-proj-1 "+w.root+" dev1@team-a  -- -v /a:/b -v /k:/k:ro -v /g:/g\n", w.text("bus.log.launch"))

	if out := w.run(nil, "take_and_show", "dev1@team-a", "false", "false", "yolo-1"); strings.Contains(out, "PINGBUS_SEATS") || strings.Contains(out, "ccy-seats") {
		t.Errorf("the retired PINGBUS_SEATS variable or ccy-seats label came back: %q", out)
	}

	same(t, "take's CHANGED lines go to stderr, never stdout", "rc=0", w.run(nil, "ccy_seats_take", "dev1@team-a", "false", "false", "yolo-1"))

	if !w.stderrHas("CHANGED seat dev1@team-a") || !w.stderrHas("This session is on teams (fake block): dev1@team-a") {
		t.Errorf("take's report and the launch block are shown on stderr: %q", w.text("lib.err"))
	}

	w.run(nil, "ccy_seats_take", "dev1@team-a", "true", "false", "yolo-1")
	same(t, "unattended: --no-prompt", initCall+" ccy-proj-1 "+w.root+" dev1@team-a|seat take dev1@team-a --no-prompt|ccy-teams describe-seats --block dev1@team-a", w.calls())

	same(t, "take's 75 (a held seat) is passed on", "rc=75", w.run([]string{"FAKE_TAKE_RC=75"}, "ccy_seats_take", "dev1@team-a", "false", "false", "yolo-1"))
	same(t, "  and no block is shown for seats that were not taken", initCall+" ccy-proj-1 "+w.root+" dev1@team-a|seat take dev1@team-a", w.calls())
	same(t, "a launch block that cannot be made stops the launch with its code", "rc=70", w.run([]string{"FAKE_BLOCK_RC=70"}, "ccy_seats_take", "dev1@team-a", "false", "false", "yolo-1"))

	if !w.stderrHas("Not starting: ccy-teams describe-seats --block failed (exit 70") {
		t.Error("the failed block is not said, with its code")
	}

	same(t, "take's 78 is passed on", "rc=78", w.run([]string{"FAKE_TAKE_RC=78"}, "ccy_seats_take", "dev1@team-a", "true", "false", "yolo-1"))
}

func TestALaunchWithoutSeatsCarriesNoKit(t *testing.T) {
	w := newSeatWorld(t)

	same(t, "no list, in ccy's tmux: the label, PINGBUS_MEMBERSHIP=off", "--label|ccy-session=ccy-proj-1|-e|PINGBUS_MEMBERSHIP=off|rc=0", w.run(nil, "take_and_show", "", "false", "false", "yolo-1"))
	same(t, "  nothing is called", "none", w.calls())
	same(t, "no list, outside ccy's tmux: no label", "-e|PINGBUS_MEMBERSHIP=off|rc=0", w.run([]string{"FAKE_SESSION="}, "take_and_show", "", "false", "false", "yolo-1"))
	same(t, "  nothing is called", "none", w.calls())
	same(t, "a list outside ccy's tmux: the membership is named after the container, no label",
		"-v|/run/user/1000/ccy/membership/yolo-1:/run/ccy/membership:ro,Z|-e|PINGBUS_MEMBERSHIP=/run/ccy/membership|rc=0",
		w.run([]string{"FAKE_SESSION="}, "take_and_show", "dev1@team-a", "false", "false", "yolo-1"))
	same(t, "no SELinux relabel: the mount is plain :ro",
		"--label|ccy-session=ccy-proj-1|-v|/run/user/1000/ccy/membership/ccy-proj-1:/run/ccy/membership:ro|-e|PINGBUS_MEMBERSHIP=/run/ccy/membership|rc=0",
		w.run([]string{"CCY_MOUNT_RELABEL="}, "take_and_show", "dev1@team-a", "false", "false", "yolo-1"))
	same(t, "--no-bus in ccy's tmux: the label, PINGBUS_MEMBERSHIP=off, no mount", "--label|ccy-session=ccy-proj-1|-e|PINGBUS_MEMBERSHIP=off|rc=0", w.run(nil, "take_and_show", "", "false", "true", "yolo-1"))
	same(t, "  nothing is called", "none", w.calls())
	same(t, "--no-bus with seats: refused 64 before any seat is taken", "rc=64", w.run(nil, "ccy_seats_take", "dev1@team-a", "false", "true", "yolo-1"))
	same(t, "  nothing is called", "none", w.calls())

	if !w.stderrHas("--no-bus leaves the agent team bus out") {
		t.Error("the refusal does not say why")
	}

	same(t, "a membership that cannot be written stops the launch with its code, before any seat", "rc=3", w.run([]string{"FAKE_INIT_RC=3"}, "ccy_seats_take", "dev1@team-a", "false", "false", "yolo-1"))
	same(t, "  only membership-init ran", "ccy-teams internal launch-args ccy-proj-1 "+w.root+" dev1@team-a", w.calls())
	same(t, "a session that cannot be named stops the launch", "rc=1", w.run([]string{"FAKE_SESSION_RC=1"}, "ccy_seats_take", "", "false", "false", "yolo-1"))
}

func TestAMembershipLeftUnderAReusedSessionNameIsRemoved(t *testing.T) {
	w := newSeatWorld(t)
	stale := filepath.Join(w.root, "run", "ccy", "membership", "ccy-proj-1")
	other := filepath.Join(w.root, "run", "ccy", "membership", "yolo-1")

	makeBoth := func() {
		t.Helper()

		for _, d := range []string{stale, other} {
			if err := os.MkdirAll(d, 0o750); err != nil {
				t.Fatal(err)
			}
		}

		w.write("run/ccy/membership/ccy-proj-1/membership.json", "{}\n")
	}

	exists := func(p string) bool {
		_, err := os.Stat(p)

		return err == nil
	}

	makeBoth()
	w.run(nil, "take_and_show", "", "false", "true", "yolo-1")
	same(t, "--no-bus in ccy's tmux removes the membership left under its name", "no", yesNo(exists(stale)))

	makeBoth()
	w.run([]string{"FAKE_SESSION="}, "take_and_show", "", "false", "true", "yolo-1")
	same(t, "outside ccy's tmux it has no name, and nothing is removed", "yes", yesNo(exists(other)))

	makeBoth()
	w.run(nil, "take_and_show", "", "false", "false", "yolo-1")
	same(t, "a launch on no team in ccy's tmux removes it too", "no", yesNo(exists(stale)))

	makeBoth()
	w.run(nil, "take_and_show", "dev1@team-a", "false", "false", "yolo-1")
	same(t, "a launch on the bus leaves its directory to membership-init", "yes", yesNo(exists(stale)))
}

func TestAfterTheContainerPingbusTellsWhatEndedWithoutAGoodbye(t *testing.T) {
	w := newSeatWorld(t)
	seatsRoot := filepath.Join(w.root, ".claude", "ccy", "pingbus", "seats")

	if err := os.MkdirAll(seatsRoot, 0o750); err != nil {
		t.Fatal(err)
	}

	re := regexp.MustCompile(`(?m)^pingbus seat disconnected --root ` + regexp.QuoteMeta(seatsRoot) + ` --session ccy-proj-1 --since [0-9]{13}$`)
	nowMs := "1762000000123"

	same(t, "after the container", "rc=0", w.run([]string{"FAKE_NOW_MS=" + nowMs}, "take_then_disconnect", "dev1@team-a", "false", "false", "yolo-1"))

	if !strings.Contains(w.text("bus.log"), "pingbus seat disconnected --root "+seatsRoot+" --session ccy-proj-1 --since "+nowMs+"\n") {
		t.Errorf("pingbus is not given the seats, the session and the launch's start exactly:\n%s", w.text("bus.log"))
	}

	w.run(nil, "take_then_disconnect", "dev1@team-a", "false", "false", "yolo-1")

	lines := strings.Split(strings.TrimSpace(w.text("bus.log")), "\n")
	if !re.MatchString(lines[len(lines)-1]) {
		t.Errorf("pingbus is not run after the seats were taken, with the clock's thirteen digits: %q", lines)
	}

	w.run(nil, "take_then_disconnect", "", "false", "false", "yolo-1")
	same(t, "a plain session in ccy's tmux: pingbus is not run", "none", w.calls())

	w.run([]string{"FAKE_SESSION="}, "take_then_disconnect", "dev1@team-a", "false", "false", "yolo-1")

	if !regexp.MustCompile(`(?m)^pingbus seat disconnected --root ` + regexp.QuoteMeta(seatsRoot) + ` --session yolo-1 --since [0-9]{13}$`).MatchString(w.text("bus.log")) {
		t.Errorf("outside ccy's tmux the session's report is the container's name:\n%s", w.text("bus.log"))
	}

	w.run(nil, "take_then_disconnect", "", "false", "true", "yolo-1")
	same(t, "--no-bus: pingbus is not run", "none", w.calls())
	w.run([]string{"FAKE_SESSION="}, "take_then_disconnect", "", "false", "false", "yolo-1")
	same(t, "no kit (no list, outside tmux): pingbus is not run", "none", w.calls())

	same(t, "a failure is said on stderr and is not the launcher's", "rc=0", w.run([]string{"FAKE_PINGBUS_RC=1"}, "take_then_disconnect", "dev1@team-a", "false", "false", "yolo-1"))

	if !w.stderrHas("pingbus seat disconnected failed") {
		t.Error("the failure does not name the command")
	}

	same(t, "no cleanup before a launch: nothing is run", "rc=0", w.run(nil, "ccy_bus_disconnected"))
	same(t, "  pingbus is not run", "none", w.calls())

	if err := os.RemoveAll(filepath.Join(w.root, ".claude")); err != nil {
		t.Fatal(err)
	}

	w.run(nil, "take_then_disconnect", "dev1@team-a", "false", "false", "yolo-1")

	if strings.Contains(w.text("bus.log"), "pingbus ") {
		t.Errorf("a checkout with no seats has nothing to tell: %q", w.text("bus.log"))
	}
}

func TestTheLaunchersCleanupSurvivesMashedCtrlCAndRestoresItsSignals(t *testing.T) {
	w := newSeatWorld(t)
	w.seatsDir()

	same(t, "Ctrl-C mashed while the cleanup runs pingbus does not stop it", "rc=0",
		w.runIn(w.bin+":"+os.Getenv("PATH"), []string{"FAKE_PINGBUS_SLEEP=1.5"}, true, "take_then_cleanup_mashed", "dev1@team-a", "false", "false", "yolo-1"))
	same(t, "  pingbus finished", "1", strconv.Itoa(strings.Count(w.text("bus.log"), "pingbus done\n")))

	if w.stderrHas("failed") {
		t.Errorf("nothing was to be said to have failed: %q", w.text("lib.err"))
	}

	same(t, "SIGINT and SIGHUP are the launcher's again afterwards", "rc=0", w.run(nil, "cleanup_then_show_signals", "dev1@team-a", "false", "false", "yolo-1"))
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
	same(t, "  the container's process has ended", "no", yesNo(syscall.Kill(containerPid, 0) == nil))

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

func TestTheDisconnectLogRecordsWhatPingbusAndTheContainerDid(t *testing.T) {
	w := newSeatWorld(t)
	seats := filepath.Join(w.root, ".claude", "ccy", "pingbus")

	if err := os.MkdirAll(filepath.Join(seats, "seats"), 0o750); err != nil {
		t.Fatal(err)
	}

	logPath := ".claude/ccy/pingbus/disconnect.log"

	w.run([]string{"container_rc=75"}, "take_then_disconnect", "dev1@team-a", "false", "false", "yolo-1")

	statuses := strings.Split(strings.TrimSpace(w.text("bus.log.status")), "\n")
	same(t, "a container already gone: ccy-teams is told its exit status (75, a relaunch)", "75", statuses[len(statuses)-1])
	same(t, "  it is not stopped", "0", strconv.Itoa(strings.Count(w.text("bus.log"), "podman stop")))

	if !strings.Contains(w.text(logPath), "pingbus seat disconnected exited 0\n") ||
		!strings.Contains(w.text(logPath), "launcher session=ccy-proj-1 ccy-teams is told the session ended with status 75\n") {
		t.Errorf("the disconnect log has pingbus's exit and the status ccy-teams was given:\n%s", w.text(logPath))
	}

	if err := os.Remove(filepath.Join(w.root, logPath)); err != nil {
		t.Fatal(err)
	}

	w.run([]string{"FAKE_PINGBUS_RC=1"}, "take_then_disconnect", "dev1@team-a", "false", "false", "yolo-1")

	if !strings.Contains(w.text(logPath), "pingbus seat disconnected failed (exit 1") {
		t.Errorf("a pingbus failure is in the disconnect log too:\n%s", w.text(logPath))
	}

	if err := os.Remove(filepath.Join(w.root, logPath)); err != nil {
		t.Fatal(err)
	}

	same(t, "a container that cannot be asked about: said and logged", "rc=0", w.run([]string{"FAKE_PS_RC=125"}, "take_then_disconnect", "dev1@team-a", "false", "false", "yolo-1"))

	if !strings.Contains(w.text(logPath), "could not ask whether the container yolo-1") || !w.stderrHas("could not ask whether the container yolo-1") ||
		!regexp.MustCompile(`(?m)^pingbus seat disconnected `).MatchString(w.text("bus.log")) {
		t.Errorf("the teams must still be told:\n%s\n%s", w.text(logPath), w.text("bus.log"))
	}
}

func TestAPingbusThatHangsIsEndedAtTheBoundAndSaid(t *testing.T) {
	w := newSeatWorld(t)

	if err := os.MkdirAll(filepath.Join(w.root, ".claude", "ccy", "pingbus", "seats"), 0o750); err != nil {
		t.Fatal(err)
	}

	same(t, "a pingbus that hangs is ended at the bound and is not the launcher's", "rc=0",
		w.run([]string{"CCY_BUS_DISCONNECT_TIMEOUT_S=1", "FAKE_PINGBUS_SLEEP=20"}, "take_then_disconnect", "dev1@team-a", "false", "false", "yolo-1"))

	if !w.stderrHas("1 s") {
		t.Errorf("it is said, with the bound: %q", w.text("lib.err"))
	}

	if strings.Contains(w.text("bus.log"), "pingbus done") {
		t.Error("pingbus finished, so it was not ended at the bound")
	}

	membership := fileText(t, filepath.Join(w.libs, "agent-bus-membership.bash"))
	if !strings.Contains(membership, "\nCCY_BUS_DISCONNECT_TIMEOUT_S=\"${CCY_BUS_DISCONNECT_TIMEOUT_S:-60}\"\n") {
		t.Error("the bound is no longer the launcher's own 60 s default")
	}
}

func TestTheTeamsFlagIsRewrittenToItsCanonicalForm(t *testing.T) {
	w := newSeatWorld(t)

	same(t, "--teams <list> becomes --teams <canonical>, the rest untouched", "--token|t|--teams|a@x,b@y|--resume|rc=0",
		w.run(nil, "canon", "3", "4", "a@x,b@y", "--token", "t", "--teams", " a@x , b@y", "--resume"))
	same(t, "--teams=<list> becomes --teams <canonical>", "--teams|a@x|-c|rc=0", w.run(nil, "canon", "1", "1", "a@x", "--teams= a@x", "-c"))
	same(t, "an argument after -- that reads --teams is left alone", "--teams|a@x|--|--teams|z|rc=0",
		w.run(nil, "canon", "1", "2", "a@x", "--teams", "a@x", "--", "--teams", "z"))
}
