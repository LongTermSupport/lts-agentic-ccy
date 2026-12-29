package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// Ports the library layer of scripts/test-ccy-teams.bash of fedora-desktop: lib/agent-bus-seats.bash
// against fakes of agent-bus, ccy-teams, pingbus, podman and date. A ccy session is in an agent team
// only when its launch names it; the launcher validates the list on the host, takes the seats just
// before the container starts, tells the container about the bus, and once the container has gone
// has pingbus say which seats ended without their goodbye.

const (
	seatsFakeAgentBus = `#!/usr/bin/env bash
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
        echo "agent-bus seat check: an empty item in '$3' (write the list without spaces, or quote it)" >&2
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
	seatsFakeCcyTeams = `#!/usr/bin/env bash
if [ "$1 $2" = "internal seat-resume" ]; then
    printf 'ccy-teams internal seat-resume %s %s %s\n' "$3" "$6" "$4" >>"$FAKE_BUS_LOG"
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
	seatsFakePingbus = `#!/usr/bin/env bash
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
	seatsFakeDate = `#!/usr/bin/env bash
if [ "$*" = "+%s%3N" ] && [ -n "${FAKE_NOW_MS:-}" ]; then
    echo "$FAKE_NOW_MS"
    exit 0
fi
exec "$FAKE_REAL_DATE" "$@"
`
	seatsFakePodman = `#!/usr/bin/env bash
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
	// seatsRun is the script a case runs: the libraries, then the function named by its arguments.
	seatsRun = `. "$LIB_DIR/lib/common-pure.bash"
. "$LIB_DIR/lib/reader-status.bash"
. "$LIB_DIR/lib/agent-bus-membership.bash"
. "$LIB_DIR/lib/agent-bus-seats.bash"
ccy_tmux_current_session() { [ "${FAKE_SESSION_RC:-0}" -eq 0 ] || return 1; printf '%s' "${FAKE_SESSION-ccy-proj-1}"; }
container_cmd() { podman "$@"; }
. <(awk '/^debug\(\) \{$/,/^\}$/; /^cleanup\(\) \{$/,/^\}$/' "$LIB_DIR/claude-yolo")
_probe_agent_stop() { :; }
ccy_askpass_passphrase_discard() { :; }
ccy_agent_filter_stop() { :; }
DEBUG_CCY=false DEBUG_LOG="" CONFIG_TEMP="$FAKE_CTR_PID.config"
launch_then_wait_on_the_container() {
    ccy_seats_take "$@" >/dev/null || return
    trap cleanup EXIT
    echo "$$" >"$FAKE_LAUNCHER_PID"
    ( echo "$BASHPID" >"$FAKE_CTR_PID"; exec sleep 30 )
}
resume_and_show() {
    local list="$1" relaunch="$2" s=0
    shift 2
    CLAUDE_ARGS=("$@") CLAUDE_ARGS_BEFORE_SEPARATOR=""
    ccy_seats_resume "$list" "$relaunch" "$list" || s=$?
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
"$@"
printf 'rc=%s' "$?"
`
	seatsContainer = "yolo-1"
	seatsSession   = "ccy-proj-1"
	seatsMount     = "-v|/run/user/1000/ccy/membership/ccy-proj-1:/run/ccy/membership:ro,Z|-e|PINGBUS_MEMBERSHIP=/run/ccy/membership"
)

type seatsWorld struct {
	*handoffWorld
	bin, teamsOnly string
	log, errFile   string
}

func newSeatsWorld(t *testing.T) *seatsWorld {
	t.Helper()

	w := &seatsWorld{handoffWorld: newHandoffWorld(t)}
	w.bin = filepath.Join(w.scratch, "bus-bin")
	w.teamsOnly = filepath.Join(w.scratch, "teams-only-bin")
	w.log = filepath.Join(w.scratch, "bus.log")
	w.errFile = filepath.Join(w.scratch, "lib.err")

	// The seats the checkout holds; a checkout with none has nothing for pingbus to tell.
	for _, dir := range []string{w.bin, w.teamsOnly, filepath.Join(w.project, ".claude", "ccy", "pingbus", "seats")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	for name, text := range map[string]string{
		"agent-bus": seatsFakeAgentBus, "ccy-teams": seatsFakeCcyTeams, "pingbus": seatsFakePingbus,
		"date": seatsFakeDate, "podman": seatsFakePodman,
	} {
		w.install(w.bin, name, text)

		if name == "ccy-teams" || name == "pingbus" {
			w.install(w.teamsOnly, name, text)
		}
	}

	if err := rootfs.WriteFile(filepath.Join(w.scratch, "lib-run.bash"), []byte(seatsRun), 0o600); err != nil {
		t.Fatal(err)
	}

	return w
}

func (w *seatsWorld) install(dir, name, text string) {
	w.t.Helper()

	if err := rootfs.WriteFile(filepath.Join(dir, name), []byte(text), 0o700); err != nil {
		w.t.Fatal(err)
	}
}

// env is the environment of a case: the fakes first on PATH, the SELinux relabel as the launcher sets
// it (z unless the case says otherwise), and extra on top.
func (w *seatsWorld) env(extra ...string) []string {
	realDate, err := exec.LookPath("date")
	if err != nil {
		w.t.Fatal(err)
	}

	var env []string

	for _, pair := range os.Environ() {
		if !strings.HasPrefix(pair, "PINGBUS_") && !strings.HasPrefix(pair, "GIT_CONFIG_") && !strings.HasPrefix(pair, "FAKE_") &&
			!strings.HasPrefix(pair, "CCY_MOUNT_RELABEL=") && !strings.HasPrefix(pair, "CCY_BUS_") {
			env = append(env, pair)
		}
	}

	base := []string{
		"LIB_DIR=" + w.handoffWorld.lib, "PATH=" + w.bin + ":" + os.Getenv("PATH"), "CCY_MOUNT_RELABEL=z",
		"CCY_TEAMS_PINGBUS=" + filepath.Join(w.bin, "pingbus"), "XDG_RUNTIME_DIR=" + filepath.Join(w.project, "run"),
		"FAKE_BUS_LOG=" + w.log, "FAKE_CTR_PID=" + filepath.Join(w.scratch, "container.pid"),
		"FAKE_LAUNCHER_PID=" + filepath.Join(w.scratch, "launcher.pid"), "FAKE_REAL_DATE=" + realDate,
	}

	// A later entry of a name wins in the child's environment, so extra can override base.
	return append(append(env, base...), extra...)
}

// lib runs the function named by args in the project, with a fresh log, and gives its stdout then rc=N.
func (w *seatsWorld) lib(env []string, args ...string) string {
	w.t.Helper()

	return w.runIn(false, env, args...)
}

// runIn is lib, in a session and process group of its own when own is set.
func (w *seatsWorld) runIn(own bool, env []string, args ...string) string {
	w.t.Helper()

	if err := rootfs.WriteFile(w.log, nil, 0o600); err != nil {
		w.t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", append([]string{filepath.Join(w.scratch, "lib-run.bash")}, args...)...)
	cmd.Dir = w.project
	cmd.Env = w.env(env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: own}

	var out, errOut bytes.Buffer

	cmd.Stdout, cmd.Stderr = &out, &errOut

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("bash did not run: %v\n%s", err, errOut.String())
		}
	}

	if err := rootfs.WriteFile(w.errFile, errOut.Bytes(), 0o600); err != nil {
		w.t.Fatal(err)
	}

	return out.String()
}

// calls is what the fakes were called with, one line each joined by '|', or none.
func (w *seatsWorld) calls() string {
	w.t.Helper()

	text := strings.TrimRight(fileText(w.t, w.log), "\n")
	if text == "" {
		return "none"
	}

	return strings.ReplaceAll(text, "\n", "|")
}

func (w *seatsWorld) said(fragment string) bool {
	w.t.Helper()

	return strings.Contains(fileText(w.t, w.errFile), fragment)
}

func (w *seatsWorld) want(name, want, got string) {
	w.t.Helper()

	if got != want {
		w.t.Errorf("%s: %q, want %q", name, got, want)
	}
}

func (w *seatsWorld) wantSaid(name, fragment string) {
	w.t.Helper()

	if !w.said(fragment) {
		w.t.Errorf("%s: stderr %q does not say %q", name, fileText(w.t, w.errFile), fragment)
	}
}

func TestSeatsCheckIsTheListValidatedOnTheHost(t *testing.T) {
	t.Parallel()

	w := newSeatsWorld(t)

	w.want("seat check prints the canonical list", "dev1@team-a,qa2@team-b\nrc=0", w.lib(nil, "ccy_seats_check", " dev1@team-a , qa2@team-b", "true"))
	w.want("seat check is given the list as one argument", "seat check  dev1@team-a , qa2@team-b", w.calls())
	w.want("seat check's 64 is passed on", "rc=64", w.lib([]string{"FAKE_CHECK_RC=64"}, "ccy_seats_check", "x", "true"))
	w.want("seat check's 78 is passed on", "rc=78", w.lib([]string{"FAKE_CHECK_RC=78"}, "ccy_seats_check", "x", "true"))
	w.want("a seat check with nothing on stdout is refused, 78", "rc=78", w.lib([]string{"FAKE_CHECK_OUT="}, "ccy_seats_check", "dev1@team-a", "true"))
	w.want("a seat check printing two lines is refused, 78", "rc=78", w.lib([]string{"FAKE_CHECK_OUT=a@b\nc@d"}, "ccy_seats_check", "dev1@team-a", "true"))

	// A host with ccy-teams but no agent-bus (a teamchat-only host).
	only := []string{"PATH=" + w.teamsOnly + ":/usr/bin:/bin"}
	w.want("agent-bus not installed, an agent-bus list: ccy-teams' 78 is passed on", "rc=78", w.lib(only, "ccy_seats_check", "dev1@team-a", "true"))
	w.wantSaid("that refusal names the play that installs it", "play-agent-bus.yml")
	w.want("agent-bus not installed, a teamchat list: checked without it", "1@v2-team\nrc=0", w.lib(only, "ccy_seats_check", "1@v2-team", "true"))

	w.want("attended, a team alone is kept for the chooser", "team-a,qa@team-b\nrc=0", w.lib(nil, "ccy_seats_check", "team-a,qa@team-b", "true"))
	w.want("unattended, the check asks for every seat named", "rc=64", w.lib(nil, "ccy_seats_check", "team-a", "false"))
	w.want("  with --resolved", "seat check team-a --resolved", w.calls())
}

// The seated launch's conversation is ccy-teams internal seat-resume's decision; the library hands it
// claude's words and the relaunch value, and takes back the count before any -- and the words.
func TestSeatsResumeTakesBackTheWordsTheSeatsRecorded(t *testing.T) {
	t.Parallel()

	w := newSeatsWorld(t)
	cid := "0f1e2d3c-4b5a-4968-8776-655443322110"

	w.want("a plain seated launch: claude's words with the recorded --resume added", "2|--model|x|--resume|"+cid+"|rc=0",
		w.lib([]string{"FAKE_SEAT_CONVERSATION=" + cid}, "resume_and_show", "dev1@team-a", "", "--model", "x"))
	w.want("  it was given the relaunch value, the list and the list as given",
		"ccy-teams internal seat-resume --relaunch= dev1@team-a --given=dev1@team-a", w.calls())

	w.lib(nil, "resume_and_show", "dev1@team-a", "1", "--resume", "abc")
	w.want("a relaunch passes its value on", "ccy-teams internal seat-resume --relaunch=1 dev1@team-a --given=dev1@team-a", w.calls())

	w.want("a refusal is the launch's code (64), CLAUDE_ARGS untouched", "|--continue|rc=64", w.lib(nil, "resume_and_show", "dev1@team-a", "", "--continue"))
	w.wantSaid("  the refusal names the plain launch", "    ccy --teams dev1@team-a")

	w.want("an answer without a count: refused, 78, CLAUDE_ARGS untouched", "|--model|x|rc=78",
		w.lib([]string{"FAKE_RESUME_OUT=x"}, "resume_and_show", "dev1@team-a", "", "--model", "x"))
	w.wantSaid("  it names the verb", "seat-resume")
}

func TestSeatsTakeTellsTheContainerAboutTheBus(t *testing.T) {
	t.Parallel()

	w := newSeatsWorld(t)
	list := "dev1@team-a,qa2@team-b"
	initCall := "ccy-teams internal launch-args " + seatsSession + " " + w.project + " "
	take := func(env []string, args ...string) string {
		return w.lib(env, append([]string{"take_and_show"}, args...)...)
	}

	w.want("take with a list in ccy's tmux: the label, the read-only relabelled mount and the marker",
		"--label|ccy-session=ccy-proj-1|"+seatsMount+"|rc=0", take(nil, list, "false", "false", seatsContainer))
	w.want("take, interactive: the membership first, no --no-prompt, then the launch block for the list",
		initCall+list+"|seat take "+list+"|ccy-teams describe-seats --block "+list, w.calls())

	removeIfPresent(t, w.log+".launch")

	take(nil, "dev1@team-a", "false", "false", seatsContainer)
	w.want("launch-args is given the relabel, then -- and the launcher's mounts (none set here)",
		"internal launch-args ccy-proj-1 "+w.project+" dev1@team-a Z --", strings.TrimSpace(fileText(t, w.log+".launch")))

	removeIfPresent(t, w.log+".launch")

	w.lib([]string{"CCY_MOUNT_RELABEL="}, "mounts_then_take", "dev1@team-a", "false", "false", seatsContainer)
	w.want("  no relabel is an empty argument; the launcher's three mount arrays follow --",
		"internal launch-args ccy-proj-1 "+w.project+" dev1@team-a  -- -v /a:/b -v /k:/k:ro -v /g:/g", strings.TrimSpace(fileText(t, w.log+".launch")))

	got := take(nil, "dev1@team-a", "false", "false", seatsContainer)
	if strings.Contains(got, "PINGBUS_SEATS") || strings.Contains(got, "ccy-seats") {
		t.Errorf("the PINGBUS_SEATS variable and the ccy-seats label are retired: %q", got)
	}

	w.want("take's CHANGED lines go to stderr, never stdout", "rc=0", w.lib(nil, "ccy_seats_take", "dev1@team-a", "false", "false", seatsContainer))
	w.wantSaid("they are shown", "CHANGED seat dev1@team-a")
	w.wantSaid("the launch block is shown on stderr", "This session is on teams (fake block): dev1@team-a")

	w.lib(nil, "ccy_seats_take", "dev1@team-a", "true", "false", seatsContainer)
	w.want("take, unattended: --no-prompt",
		initCall+"dev1@team-a|seat take dev1@team-a --no-prompt|ccy-teams describe-seats --block dev1@team-a", w.calls())

	w.want("take's 75 (a held seat) is passed on", "rc=75", w.lib([]string{"FAKE_TAKE_RC=75"}, "ccy_seats_take", "dev1@team-a", "false", "false", seatsContainer))
	w.want("  and no block is shown for seats that were not taken", initCall+"dev1@team-a|seat take dev1@team-a", w.calls())
	w.want("a launch block that cannot be made stops the launch with its code", "rc=70",
		w.lib([]string{"FAKE_BLOCK_RC=70"}, "ccy_seats_take", "dev1@team-a", "false", "false", seatsContainer))
	w.wantSaid("  and says so, with the code", "Not starting: ccy-teams describe-seats --block failed (exit 70")
	w.want("take's 78 is passed on", "rc=78", w.lib([]string{"FAKE_TAKE_RC=78"}, "ccy_seats_take", "dev1@team-a", "true", "false", seatsContainer))
}

func TestSeatsALaunchWithNoListIsAPlainSession(t *testing.T) {
	t.Parallel()

	w := newSeatsWorld(t)
	take := func(env []string, args ...string) string {
		return w.lib(env, append([]string{"take_and_show"}, args...)...)
	}
	outside := []string{"FAKE_SESSION="}

	w.want("no list, in ccy's tmux (a plain session): the label, PINGBUS_MEMBERSHIP=off, no v1 kit",
		"--label|ccy-session=ccy-proj-1|-e|PINGBUS_MEMBERSHIP=off|rc=0", take(nil, "", "false", "false", seatsContainer))
	w.want("  nothing is called: the image has no v1 kit, so no v1 membership is written", "none", w.calls())
	w.want("no list, outside ccy's tmux: no label, no kit", "-e|PINGBUS_MEMBERSHIP=off|rc=0", take(outside, "", "false", "false", seatsContainer))
	w.want("  nothing is called", "none", w.calls())
	w.want("a list outside ccy's tmux: the membership is named after the container, no label",
		"-v|/run/user/1000/ccy/membership/yolo-1:/run/ccy/membership:ro,Z|-e|PINGBUS_MEMBERSHIP=/run/ccy/membership|rc=0",
		take(outside, "dev1@team-a", "false", "false", seatsContainer))
	w.want("no SELinux relabel (Permissive off, or a forwarded agent): the mount is plain :ro",
		"--label|ccy-session=ccy-proj-1|-v|/run/user/1000/ccy/membership/ccy-proj-1:/run/ccy/membership:ro|-e|PINGBUS_MEMBERSHIP=/run/ccy/membership|rc=0",
		take([]string{"CCY_MOUNT_RELABEL="}, "dev1@team-a", "false", "false", seatsContainer))
	w.want("--no-bus in ccy's tmux: the label, PINGBUS_MEMBERSHIP=off, no mount",
		"--label|ccy-session=ccy-proj-1|-e|PINGBUS_MEMBERSHIP=off|rc=0", take(nil, "", "false", "true", seatsContainer))
	w.want("  nothing is called", "none", w.calls())

	// tmux reuses a name once its session ends, so a launch with no bus removes the membership an
	// earlier session left under its name; with no name it has none to remove.
	stale := filepath.Join(w.project, "run", "ccy", "membership", seatsSession)
	other := filepath.Join(w.project, "run", "ccy", "membership", seatsContainer)

	for _, dir := range []string{stale, other} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	if err := rootfs.WriteFile(filepath.Join(stale, "membership.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	exists := func(path string) bool { _, err := os.Stat(path); return err == nil }

	take(nil, "", "false", "true", seatsContainer)

	if exists(stale) {
		t.Error("--no-bus in ccy's tmux removes the membership left under its name")
	}

	take(outside, "", "false", "true", seatsContainer)

	if !exists(other) {
		t.Error("outside ccy's tmux a launch has no name, and nothing is removed")
	}

	for _, c := range []struct {
		name, list string
		kept       bool
	}{
		{"a launch on no team in ccy's tmux removes it too", "", false},
		{"a launch on the bus leaves its directory to membership-init", "dev1@team-a", true},
	} {
		if err := os.MkdirAll(stale, 0o700); err != nil {
			t.Fatal(err)
		}

		take(nil, c.list, "false", "false", seatsContainer)

		if exists(stale) != c.kept {
			t.Errorf("%s: directory present %v, want %v", c.name, exists(stale), c.kept)
		}
	}

	w.want("--no-bus with seats (a Quick Launch team): refused 64 before any seat is taken", "rc=64",
		w.lib(nil, "ccy_seats_take", "dev1@team-a", "false", "true", seatsContainer))
	w.want("  nothing is called", "none", w.calls())
	w.wantSaid("  and it says why", "--no-bus leaves the agent team bus out")

	w.want("a membership that cannot be written stops the launch with its code, before any seat", "rc=3",
		w.lib([]string{"FAKE_INIT_RC=3"}, "ccy_seats_take", "dev1@team-a", "false", "false", seatsContainer))
	w.want("  only membership-init ran", "ccy-teams internal launch-args "+seatsSession+" "+w.project+" dev1@team-a", w.calls())
	w.want("a session that cannot be named stops the launch", "rc=1",
		w.lib([]string{"FAKE_SESSION_RC=1"}, "ccy_seats_take", "", "false", "false", seatsContainer))
}

// Once the container has gone, the launcher has pingbus tell each team about a seat the session held
// that ended without its goodbye, naming the session's report and the launch's start in epoch
// milliseconds.
func TestSeatsOnceTheContainerHasGonePingbusTellsWhatEndedWithoutAGoodbye(t *testing.T) {
	t.Parallel()

	w := newSeatsWorld(t)
	seatsRoot := filepath.Join(w.project, ".claude", "ccy", "pingbus", "seats")

	if err := os.MkdirAll(seatsRoot, 0o700); err != nil {
		t.Fatal(err)
	}

	disconnect := func(env []string, list string) string {
		return w.lib(env, "take_then_disconnect", list, "false", "false", seatsContainer)
	}
	told := func(session string) int {
		return strings.Count(fileText(t, w.log), "pingbus seat disconnected --root "+seatsRoot+" --session "+session+" --since ")
	}

	const nowMS = "1762000000123"

	w.want("after the container, pingbus is asked to tell what ended without a goodbye", "rc=0",
		disconnect([]string{"FAKE_NOW_MS=" + nowMS}, "dev1@team-a"))

	line := "pingbus seat disconnected --root " + seatsRoot + " --session " + seatsSession + " --since " + nowMS

	if lines := strings.Split(strings.TrimSpace(fileText(t, w.log)), "\n"); lines[len(lines)-1] != line {
		t.Errorf("with the seats, the session and the launch's start, after the seats were taken: last call %q, want %q", lines[len(lines)-1], line)
	}

	disconnect(nil, "")
	w.want("a plain session in ccy's tmux (no team, so no kit): pingbus is not run", "none", w.calls())

	disconnect([]string{"FAKE_SESSION="}, "dev1@team-a")

	if told("yolo-1") != 1 {
		t.Errorf("outside ccy's tmux the session's report is the container's name: %q", fileText(t, w.log))
	}

	w.lib(nil, "take_then_disconnect", "", "false", "true", seatsContainer)
	w.want("--no-bus: nothing to tell, pingbus is not run", "none", w.calls())

	disconnect([]string{"FAKE_SESSION="}, "")
	w.want("no kit (no list, outside tmux): pingbus is not run", "none", w.calls())

	w.want("a failure is said on stderr and is not the launcher's (a restart still goes ahead)", "rc=0",
		disconnect([]string{"FAKE_PINGBUS_RC=1"}, "dev1@team-a"))
	w.wantSaid("  it names the command", "pingbus seat disconnected failed")

	w.want("Ctrl-C mashed while the launcher's cleanup runs pingbus does not stop it", "rc=0",
		w.runIn(true, []string{"FAKE_PINGBUS_SLEEP=1.5"}, "take_then_cleanup_mashed", "dev1@team-a", "false", "false", seatsContainer))

	if strings.Count(fileText(t, w.log), "pingbus done\n") != 1 {
		t.Errorf("pingbus finished: %q", fileText(t, w.log))
	}

	if w.said("failed") {
		t.Errorf("and nothing was said to have failed: %q", fileText(t, w.errFile))
	}

	w.want("SIGINT and SIGHUP are the launcher's again afterwards (a restart's exec inherits them)", "rc=0",
		w.lib(nil, "cleanup_then_show_signals", "dev1@team-a", "false", "false", seatsContainer))

	w.want("no cleanup before a launch: nothing is run", "rc=0", w.lib(nil, "ccy_bus_disconnected"))
	w.want("  pingbus is not run", "none", w.calls())

	if err := os.RemoveAll(filepath.Join(w.project, ".claude")); err != nil {
		t.Fatal(err)
	}

	disconnect(nil, "dev1@team-a")

	if strings.Count(fileText(t, w.log), "pingbus") != 0 {
		t.Errorf("a checkout with no seats has nothing to tell: pingbus is not run: %q", fileText(t, w.log))
	}
}

func TestSeatsTheBoundOnPingbusIsTheLaunchersOwn(t *testing.T) {
	t.Parallel()

	w := newSeatsWorld(t)

	w.want("a pingbus that hangs is ended at the bound, said, and not the launcher's", "rc=0",
		w.lib([]string{"CCY_BUS_DISCONNECT_TIMEOUT_S=1", "FAKE_PINGBUS_SLEEP=20"}, "take_then_disconnect", "dev1@team-a", "false", "false", seatsContainer))
	w.wantSaid("  it is said, with the bound", "1 s")

	if strings.Contains(fileText(t, w.log), "pingbus done") {
		t.Error("pingbus did not finish")
	}

	if !strings.Contains(fileText(t, filepath.Join(w.handoffWorld.lib, "lib", "agent-bus-membership.bash")), `CCY_BUS_DISCONNECT_TIMEOUT_S="${CCY_BUS_DISCONNECT_TIMEOUT_S:-60}"`) {
		t.Error("the bound is the launcher's own by default")
	}
}

// A closed tmux window: the launcher (the pane's session leader) gets SIGHUP while podman runs in the
// foreground; bash runs its EXIT trap at once, without waiting for podman, which hears of the hangup
// only once the launcher has gone. So the cleanup finds the container still running, and holding the
// seats: it is stopped first. A second SIGHUP during the cleanup is ignored.
func TestSeatsAHangupStopsTheContainerThenTellsTheTeams(t *testing.T) {
	t.Parallel()

	w := newSeatsWorld(t)
	disconnectLog := filepath.Join(w.project, ".claude", "ccy", "pingbus", "disconnect.log")

	if err := rootfs.WriteFile(w.log, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), "bash", filepath.Join(w.scratch, "lib-run.bash"),
		"launch_then_wait_on_the_container", "dev1@team-a", "false", "false", seatsContainer)
	cmd.Dir = w.project
	cmd.Env = w.env("FAKE_PINGBUS_SLEEP=1.5")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	waited := make(chan error, 1)

	go func() { waited <- cmd.Wait() }()

	ctrPID := filepath.Join(w.scratch, "container.pid")
	launcherPID := filepath.Join(w.scratch, "launcher.pid")

	waitUntil(t, "the container to start", func() bool { return hasContent(ctrPID) && hasContent(launcherPID) })

	container := pidIn(t, ctrPID)

	hangUp(t, pidIn(t, launcherPID))
	waitUntil(t, "pingbus to run", func() bool { return strings.Contains(fileText(t, w.log), "pingbus seat disconnected") })
	hangUp(t, pidIn(t, launcherPID))

	if err := <-waited; err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
	}

	var calls []string

	for _, l := range strings.Split(fileText(t, w.log), "\n") {
		switch {
		case strings.HasPrefix(l, "pingbus seat disconnected"):
			calls = append(calls, "pingbus")
		case strings.HasPrefix(l, "podman"), strings.HasPrefix(l, "pingbus"):
			calls = append(calls, l)
		}
	}

	w.want("a hangup while the container runs: the container is stopped, then pingbus is run, to its end",
		"podman ps -q --filter name=^yolo-1$|podman stop -t 10 yolo-1|pingbus|pingbus done", strings.Join(calls, "|"))

	waitForTheSignalToLand(t, func() bool { return errors.Is(syscall.Kill(container, 0), syscall.ESRCH) },
		"the container's process has not ended")

	statuses := strings.Split(strings.TrimSpace(fileText(t, w.log+".status")), "\n")
	w.want("ccy-teams is told the container still ran (its id, not an exit status)", "0123456789ab", statuses[len(statuses)-1])

	info, err := os.Stat(disconnectLog)
	if err != nil {
		t.Fatal(err)
	}

	text := fileText(t, disconnectLog)

	if info.Mode().Perm() != 0o600 || !strings.Contains(text, "launcher session=ccy-proj-1 the container yolo-1 still ran at the launcher's exit") ||
		!strings.Contains(text, "launcher session=ccy-proj-1 pingbus seat disconnected exited 0\n") {
		t.Errorf("the disconnect log says so, owner-only: mode %v, %q", info.Mode().Perm(), text)
	}
}

func removeIfPresent(t *testing.T, path string) {
	t.Helper()

	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

// waitUntil polls until done holds.
func waitUntil(t *testing.T, what string, done func() bool) {
	t.Helper()

	for polling := testbound.Polling(); polling(); {
		if done() {
			return
		}

		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("timed out waiting for %s", what)
}

func hasContent(path string) bool {
	raw, err := rootfs.ReadFile(path)

	return err == nil && len(bytes.TrimSpace(raw)) > 0
}

func pidIn(t *testing.T, path string) int {
	t.Helper()

	var pid int

	if _, err := fmt.Sscan(fileText(t, path), &pid); err != nil {
		t.Fatal(err)
	}

	return pid
}

func hangUp(t *testing.T, pid int) {
	t.Helper()

	if err := syscall.Kill(pid, syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
}

func TestSeatsAContainerAlreadyGoneIsToldByItsExitStatus(t *testing.T) {
	t.Parallel()

	w := newSeatsWorld(t)
	disconnectLog := filepath.Join(w.project, ".claude", "ccy", "pingbus", "disconnect.log")
	seatsRoot := filepath.Join(w.project, ".claude", "ccy", "pingbus", "seats")

	if err := os.MkdirAll(seatsRoot, 0o700); err != nil {
		t.Fatal(err)
	}

	disconnect := func(env []string) string {
		return w.lib(env, "take_then_disconnect", "dev1@team-a", "false", "false", seatsContainer)
	}
	lastStatus := func() string {
		lines := strings.Split(strings.TrimSpace(fileText(t, w.log+".status")), "\n")

		return lines[len(lines)-1]
	}

	disconnect([]string{"container_rc=75"})
	w.want("a container already gone: ccy-teams is told its exit status (75, a relaunch)", "75", lastStatus())

	if strings.Contains(fileText(t, w.log), "podman stop") || !strings.Contains(fileText(t, disconnectLog), "pingbus seat disconnected exited 0\n") {
		t.Errorf("a container already gone is not stopped; the disconnect log has pingbus's exit: %q", fileText(t, disconnectLog))
	}

	if !strings.Contains(fileText(t, disconnectLog), "launcher session=ccy-proj-1 ccy-teams is told the session ended with status 75\n") {
		t.Errorf("the disconnect log names the status ccy-teams was given: %q", fileText(t, disconnectLog))
	}

	if err := os.Remove(disconnectLog); err != nil {
		t.Fatal(err)
	}

	disconnect([]string{"FAKE_PINGBUS_RC=1"})

	if !strings.Contains(fileText(t, disconnectLog), "pingbus seat disconnected failed (exit 1") {
		t.Errorf("a pingbus failure is in the disconnect log too: %q", fileText(t, disconnectLog))
	}

	if err := os.Remove(disconnectLog); err != nil {
		t.Fatal(err)
	}

	w.want("a container that cannot be asked about: said, logged, and the teams are still told", "rc=0", disconnect([]string{"FAKE_PS_RC=125"}))
	w.wantSaid("  on stderr too", "could not ask whether the container yolo-1")

	if !strings.Contains(fileText(t, disconnectLog), "could not ask whether the container yolo-1") || strings.Count(fileText(t, w.log), "pingbus seat disconnected") != 1 {
		t.Errorf("logged, and the teams are still told: %q / %q", fileText(t, disconnectLog), fileText(t, w.log))
	}
}
