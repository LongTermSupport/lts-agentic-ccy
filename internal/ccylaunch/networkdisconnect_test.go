package ccylaunch

// Ports scripts/test-ccy-network-disconnect.bash of fedora-desktop: `ccy --disconnect` and the saved
// default network it undoes (lib/network-management.bash). `ccy --connect NET` attaches NET to the
// running container and saves NET as the project's default, which every later plain `ccy` in that
// project connects to again, so a wrong --connect sticks. --disconnect is the undo, and the half
// that matters most is the one a user cannot see: whether the saved default was cleared, kept, or
// never there. So every case checks the saved default as well as the engine calls.
//
// The container engine is a stub function. It answers `ps`, `container inspect` and `network ls`
// from the case's fixture, and records every `network connect`/`disconnect` it is asked for, so a
// case can assert that a refusal made no change at all. `container inspect` answers only the exact
// Go template the library sends, in the shape the real engine prints it, so a changed template
// fails here.

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
)

const ndPrelude = `export HOME="$SCRATCH/home" CCY_STATE_DIR="$SCRATCH/state" CONTAINER_ENGINE=podman
mkdir -p "$HOME" "$SCRATCH/projects/demo"
cd "$SCRATCH/projects/demo" || exit 99
SCRIPT_DIR="$SCRATCH/front"
print_error() { printf 'ERROR: %s\n' "$*" >&2; }

CALLS="$SCRATCH/calls"
declare -A STUB_NETS=()
INSPECT_TEMPLATE="{{range \$k, \$v := .NetworkSettings.Networks}}{{\$k}} {{end}}"
MODE_TEMPLATE="{{.HostConfig.NetworkMode}}"
declare -A STUB_MODE=()
container_cmd() {
    local words=()
    case "$1 ${2:-}" in
        "ps --format")
            if [ -n "${STUB_PS_FAILS:-}" ]; then
                echo "Error: cannot connect to Podman: simulated ps failure" >&2
                return 125
            fi
            [ -n "$STUB_PS" ] && printf '%s\n' "$STUB_PS"
            return 0
            ;;
        "container inspect")
            if [ "${4:-}" = "--format" ] && [ "${5:-}" = "$MODE_TEMPLATE" ] && [ -n "${STUB_NETS[$3]+set}" ]; then
                echo "${STUB_MODE[$3]:-bridge}"
                return 0
            fi
            if [ "${4:-}" != "--format" ] || [ "${5:-}" != "$INSPECT_TEMPLATE" ]; then
                echo "container_cmd stub: container inspect called with an unexpected template: $*" >&2
                return 99
            fi
            if [ -z "${STUB_NETS[$3]+set}" ]; then
                echo "Error: no such container $3" >&2
                return 125
            fi
            read -r -a words <<<"${STUB_NETS[$3]}"
            [ "${#words[@]}" -gt 0 ] && printf '%s ' "${words[@]}"
            printf '\n'
            return 0
            ;;
        "network ls")
            if [ -n "${STUB_LS_FAILS:-}" ]; then
                echo "Error: cannot connect to Podman: simulated network ls failure" >&2
                return 125
            fi
            read -r -a words <<<"$STUB_ALL_NETS"
            printf '%s\n' "${words[@]}"
            return 0
            ;;
        "network disconnect" | "network connect")
            echo "$2 $3 $4" >>"$CALLS"
            if [ "$2" = connect ] && [ "${STUB_MODE[$4]:-bridge}" = pasta ]; then
                echo "Error: \"pasta\" is not supported: invalid network mode" >&2
                return 125
            fi
            if [ "${STUB_FAIL_VERB:-}" = "$2" ]; then
                echo "Error: $2 $3 from $4: netavark: simulated engine failure" >&2
                return 125
            fi
            return 0
            ;;
    esac
    echo "container_cmd stub: unexpected call: $*" >&2
    return 99
}

TTY="$SCRATCH/tty"
export CCY_TTY="$TTY"
# reset: one running container on the default network and the wrong project network.
reset() {
    : >"$CALLS"
    STUB_PS="demo_yolo"
    STUB_NETS=([demo_yolo]="podman wrong-network")
    STUB_MODE=()
    STUB_ALL_NETS="podman wrong-network right-network"
    STUB_FAIL_VERB=""
    STUB_PS_FAILS=""
    STUB_LS_FAILS=""
    : >"$TTY"
    rm -f "$(get_network_persistence_file)"
    rm -rf .claude "$CCY_STATE_DIR"
}
QL=".claude/ccy/.last-launch.conf"
write_quick_launch() {
    mkdir -p .claude/ccy
    "$SCRIPT_DIR/claude-yolo" --write-launch-config "$PWD" <<EOF
# CCY Launch Configuration
# Config Version: 3
SAVED_CONFIG_VERSION=3
SAVED_CCY_VERSION="9.9.9"
SAVED_CCY_HASH="0123abcd"
LAST_TOKEN="demo-token"
LAST_SSH_KEYS="key-one key-two"
LAST_NETWORK="$1"
LAST_LAUNCH_DATE="2026-09-24"
EOF
}
quick_launch_network() {
    (source "$QL" && printf '%s' "${LAST_NETWORK-unset}")
}
write_record() { ccy_registry_write "$1" "$2" /usr/local/bin/ccy "$3" yes "${@:4}"; }
record_args() {
    ccy_registry_read "$CCY_STATE_DIR/sessions/$1" || { echo "(unreadable)"; return; }
    printf '%s' "${REC_ARGS[*]}"
}
saved() {
    local f
    f="$(get_network_persistence_file)"
    if [ -f "$f" ]; then cat "$f"; else echo "(none)"; fi
}
calls() { tr '\n' ';' <"$CALLS"; }
run_disconnect() {
    OUT="$(disconnect_from_network "$2" "_yolo" "ccy" <<<"$1" 2>"$SCRATCH/err")"
    RC=$?
    ERR="$(cat "$SCRATCH/err")"
}
run_connect() {
    OUT="$(connect_to_network "$1" "_yolo" "ccy" 2>&1 </dev/null)"
    RC=$?
    ERR="$OUT"
}
fact() { printf '@%s=%s\n' "$1" "$2"; }
# emit: the facts every case is judged on, then the two streams.
emit() {
    fact RC "$RC"
    fact SAVED "$(saved)"
    fact CALLS "$(calls)"
    printf '@@OUT\n%s\n@@ERR\n%s\n@@END\n' "$OUT" "$ERR"
}
reset
`

type ndWorld struct {
	t       *testing.T
	scratch string
}

func newNDWorld(t *testing.T) *ndWorld {
	t.Helper()

	for _, lib := range []string{"common-pure", "network-management", "session-registry", "network-policy"} {
		fileText(t, filepath.Join(launcherDir(t), "lib", lib+".bash"))
	}

	scratch := t.TempDir()

	// The Quick Launch config is read and rewritten only by the Go front beside the launcher (F16),
	// which the library runs as $SCRIPT_DIR/claude-yolo: the real one, built here.
	ctx, cancel := context.WithTimeout(t.Context(), allowedBuildTimeout)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-o", filepath.Join(scratch, "front", "claude-yolo"), "./cmd/claude-yolo")
	build.Dir = modroot.Dir(t)

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the Go front does not build: %v\n%s", err, raw)
	}

	return &ndWorld{t: t, scratch: scratch}
}

type ndResult struct {
	facts    map[string]string
	out, err string
}

func (r ndResult) says(t *testing.T, label, stream, want string, present bool) {
	t.Helper()

	text := r.out
	if stream == "ERR" {
		text = r.err
	}

	if strings.Contains(text, want) != present {
		t.Errorf("%s: %s %q in %s:\n%s", label, map[bool]string{true: "missing", false: "has"}[present], want, stream, text)
	}
}

// ndSplit splits s at the first sep, which the output must hold.
func ndSplit(t *testing.T, s, sep string) []string {
	t.Helper()

	parts := strings.SplitN(s, sep, 2)
	if len(parts) != 2 {
		t.Fatalf("the case's output has no %q:\n%s", sep, s)
	}

	return parts
}

// run is a case: the body runs after a reset, with args as $1 and up, and ends with emit.
func (w *ndWorld) run(body string, args ...string) ndResult {
	w.t.Helper()

	got := runLibIn(w.t, w.scratch, []string{"SCRATCH=" + w.scratch},
		[]string{"common-pure", "network-management", "session-registry", "network-policy"}, ndPrelude+body+"\nemit\n", args...)

	head := ndSplit(w.t, got.stdout, "@@OUT\n")
	out := ndSplit(w.t, head[1], "\n@@ERR\n")
	errText := ndSplit(w.t, out[1], "\n@@END\n")
	facts := map[string]string{}

	for _, line := range strings.Split(head[0], "\n") {
		if !strings.HasPrefix(line, "@") {
			continue
		}

		if k, v, found := strings.Cut(strings.TrimPrefix(line, "@"), "="); found {
			facts[k] = v
		}
	}

	return ndResult{facts: facts, out: out[0], err: errText[0]}
}

// expect checks the facts a case states; the others are not judged.
func (r ndResult) expect(t *testing.T, label string, want ...string) {
	t.Helper()

	for i := 0; i+1 < len(want); i += 2 {
		if got := r.facts[want[i]]; got != want[i+1] {
			t.Errorf("%s: %s is %q, want %q\nout: %s\nerr: %s", label, want[i], got, want[i+1], r.out, r.err)
		}
	}
}

func TestANamedNetworkIsDetachedAndTheDefaultThatNamedItIsCleared(t *testing.T) {
	w := newNDWorld(t)

	r := w.run(`save_network_preference wrong-network; run_disconnect "" wrong-network`)
	r.expect(t, "a named, attached network is detached", "RC", "0", "CALLS", "disconnect wrong-network demo_yolo;", "SAVED", "(none)")
	r.says(t, "the default was cleared", "OUT", "Cleared the saved default network: wrong-network", true)

	r = w.run(`save_network_preference right-network; run_disconnect "" wrong-network`)
	r.expect(t, "another network saved as the default is kept", "RC", "0", "SAVED", "right-network", "CALLS", "disconnect wrong-network demo_yolo;")
	r.says(t, "the output names the default that stays", "OUT", "right-network", true)

	r = w.run(`run_disconnect "" wrong-network`)
	r.expect(t, "no saved default", "RC", "0", "CALLS", "disconnect wrong-network demo_yolo;")
	r.says(t, "the output says there is none", "OUT", "No saved default network", true)

	r = w.run(`save_network_preference wrong-network; run_disconnect "" right-network`)
	r.expect(t, "a named network the container is not on is refused", "RC", "1", "CALLS", "", "SAVED", "wrong-network")
	r.says(t, "the refusal names what IS attached", "ERR", "wrong-network", true)
}

func TestAnEngineThatRefusesTheDetachLeavesTheDefaultAlone(t *testing.T) {
	w := newNDWorld(t)

	r := w.run(`save_network_preference wrong-network; STUB_FAIL_VERB=disconnect; run_disconnect "" wrong-network`)
	r.expect(t, "an engine failure fails the command", "RC", "1", "SAVED", "wrong-network")
	r.says(t, "the engine's own message is shown", "ERR", "simulated engine failure", true)
}

func TestThePickerOffersOnlyProjectNetworksAndAsksAgainOnABadChoice(t *testing.T) {
	w := newNDWorld(t)

	r := w.run(`run_disconnect "1" ""`)
	r.expect(t, "one project network: choice 1 detaches it", "RC", "0", "CALLS", "disconnect wrong-network demo_yolo;")
	r.says(t, "the engine's default network is never offered", "ERR", "podman", false)

	r = w.run(`STUB_NETS[demo_yolo]="podman alpha-network wrong-network"; run_disconnect "2" ""`)
	r.expect(t, "several networks: choice 2 detaches the second", "CALLS", "disconnect wrong-network demo_yolo;")
	r.says(t, "both were offered", "ERR", "alpha-network", true)

	r = w.run(`run_disconnect "$1" ""`, "x\n9\n1")
	r.expect(t, "a typo and an out-of-range choice re-prompt, then a good choice works", "RC", "0", "CALLS", "disconnect wrong-network demo_yolo;")
	r.says(t, "the typo was named", "ERR", "'x' is not a choice", true)

	r = w.run(`save_network_preference wrong-network; run_disconnect "$1" ""`, "x\ny\nz")
	r.expect(t, "three bad answers give up", "RC", "1", "CALLS", "", "SAVED", "wrong-network")

	r = w.run(`OUT="$(disconnect_from_network "" "_yolo" "ccy" </dev/null 2>"$SCRATCH/err")"; RC=$?; ERR=""`)
	r.expect(t, "end of input cancels", "RC", "1", "CALLS", "")

	r = w.run(`STUB_NETS[demo_yolo]="podman"; run_disconnect "" ""`)
	r.expect(t, "a container on no project network has nothing to pick", "RC", "0", "CALLS", "")
	r.says(t, "and it says so", "OUT", "no project network to disconnect", true)
}

func TestEveryContainerOfTheProjectOnTheNetworkIsDetached(t *testing.T) {
	w := newNDWorld(t)

	r := w.run(`STUB_PS=$'demo_yolo\ndemo_yolo_2'; STUB_NETS[demo_yolo_2]="podman wrong-network"; run_disconnect "" wrong-network`)
	r.expect(t, "every container on the network is detached", "CALLS", "disconnect wrong-network demo_yolo;disconnect wrong-network demo_yolo_2;")

	r = w.run(`STUB_PS=$'demo_yolo\ndemo_yolo_2'; STUB_NETS[demo_yolo_2]="podman"; run_disconnect "" wrong-network`)
	r.expect(t, "a container not on it is left alone", "CALLS", "disconnect wrong-network demo_yolo;")
}

func TestWithNoRunningContainerOnlyTheSavedDefaultCanBeCleared(t *testing.T) {
	w := newNDWorld(t)

	r := w.run(`STUB_PS=""; run_disconnect "" wrong-network`)
	r.expect(t, "no container and no saved default is refused", "RC", "1")
	r.says(t, "and says no container is running", "ERR", "No running containers found for project: demo", true)

	r = w.run(`STUB_PS=""; save_network_preference wrong-network; run_disconnect "" wrong-network`)
	r.expect(t, "no container: the saved default it names is still cleared", "RC", "0", "SAVED", "(none)", "CALLS", "")

	r = w.run(`STUB_PS=""; save_network_preference right-network; run_disconnect "" wrong-network`)
	r.expect(t, "no container, a name that is not the saved default is refused", "RC", "1", "SAVED", "right-network")
	r.says(t, "and it is refused as no container, never put to the terminal as a question", "ERR", "No running containers found for project: demo", true)
	r.says(t, "and nothing was asked", "ERR", "every plain launch in this project joins it", false)
	r.says(t, "and it names the saved default and the command that clears it", "ERR", "The saved default network is right-network; 'ccy --disconnect right-network' clears it.", true)
}

// Nothing says WHICH network was meant when there is no container and no name, so clearing the
// saved default is confirmed on the terminal first, and anything but a yes keeps it.
func TestWithNoContainerAndNoNameClearingTheDefaultIsAskedOnTheTerminal(t *testing.T) {
	w := newNDWorld(t)

	for _, c := range []struct{ label, typed, saved, rc, says string }{
		{"a yes clears the saved default", "y\n", "(none)", "0", "saved default network is wrong-network"},
		{"a no keeps it and fails, since nothing was done", "n\n", "wrong-network", "1", "Kept the saved default network: wrong-network"},
		{"a bare Enter is the default No", "\n", "wrong-network", "1", ""},
		{"end of input keeps it", "", "wrong-network", "1", ""},
		{"a typo re-prompts, then a yes clears", "maybe\ny\n", "(none)", "0", "'maybe' is not y or n"},
		{"three bad answers give up and keep it", "a\nb\nc\ny\n", "wrong-network", "1", ""},
	} {
		r := w.run(`STUB_PS=""; save_network_preference wrong-network; printf '%s' "$1" >"$TTY"; run_disconnect "" ""`, c.typed)
		r.expect(t, c.label, "SAVED", c.saved, "RC", c.rc)

		if c.says != "" {
			r.says(t, c.label, "ERR", c.says, true)
		}
	}

	r := w.run(`STUB_PS=""; save_network_preference wrong-network; CCY_TTY="$SCRATCH/no-such-terminal" run_disconnect "" ""`)
	r.expect(t, "no terminal: the saved default is kept", "SAVED", "wrong-network", "RC", "1")
	r.says(t, "it says there was no terminal to ask on", "ERR", "no terminal", true)
	r.says(t, "and says to name the network instead", "ERR", "ccy --disconnect wrong-network", true)
	r.says(t, "and bash's raw redirection error is not what the user reads", "ERR", "no-such-terminal: No such file or directory", false)
	r.says(t, "but the reason is kept", "ERR", "(No such file or directory)", true)

	r = w.run(`STUB_PS=""; save_network_preference wrong-network; printf 'y\n' >"$TTY"; run_disconnect "n" ""`)
	r.expect(t, "the answer is read from the terminal, not stdin", "SAVED", "(none)")
}

// The usual undo: the session was launched with --network <saved>, so that network is the
// container's only one. Detaching it would cut the session off entirely, the Claude API included,
// so it is refused; the saved default that names it is still cleared, so the next launch does not
// join it again.
func TestTheContainersLastNetworkIsNeverDetached(t *testing.T) {
	w := newNDWorld(t)

	r := w.run(`STUB_NETS[demo_yolo]="wrong-network"; save_network_preference wrong-network; run_disconnect "" wrong-network`)
	r.expect(t, "a container's only network is not detached", "RC", "1", "CALLS", "", "SAVED", "(none)")
	r.says(t, "the refusal says the session would lose all networking", "ERR", "lose all networking", true)
	r.says(t, "and says what to do instead", "ERR", "ccy --no-network", true)
	r.says(t, "and the output says the default was cleared", "OUT", "Cleared the saved default network: wrong-network", true)

	r = w.run(`STUB_NETS[demo_yolo]="wrong-network"; save_network_preference right-network; run_disconnect "" wrong-network`)
	r.expect(t, "the last network is refused with another default saved, which is kept", "RC", "1", "SAVED", "right-network")

	r = w.run(`STUB_NETS[demo_yolo]="wrong-network"; run_disconnect "1" ""`)
	r.expect(t, "picked from the list, a container's only network is still refused", "RC", "1", "CALLS", "")

	r = w.run(`STUB_PS=$'demo_yolo\ndemo_yolo_2'; STUB_NETS[demo_yolo_2]="wrong-network"; run_disconnect "" wrong-network`)
	r.expect(t, "one container would be stranded: none is detached", "CALLS", "")
	r.says(t, "and the refusal names that container", "ERR", "demo_yolo_2", true)
}

// An engine failure is not "no containers": read that way, a bare --disconnect would clear the
// saved default and report success.
func TestAnEngineThatCannotListItsContainersIsNotAnEmptyList(t *testing.T) {
	w := newNDWorld(t)

	r := w.run(`STUB_PS_FAILS=1; save_network_preference wrong-network; printf 'y\n' >"$TTY"; run_disconnect "" ""`)
	r.expect(t, "bare --disconnect fails when ps fails", "RC", "1", "SAVED", "wrong-network")
	r.says(t, "the engine's own message is shown", "ERR", "simulated ps failure", true)
	r.says(t, "and it says the containers could not be listed", "ERR", "could not list the running containers", true)

	r = w.run(`STUB_PS_FAILS=1; save_network_preference wrong-network; run_disconnect "" wrong-network`)
	r.expect(t, "named --disconnect fails when ps fails", "RC", "1", "SAVED", "wrong-network", "CALLS", "")

	r = w.run(`STUB_PS_FAILS=1; run_connect right-network`)
	r.expect(t, "--connect fails when ps fails", "RC", "1", "SAVED", "(none)", "CALLS", "")
	r.says(t, "and says the containers could not be listed", "OUT", "could not list the running containers", true)
}

func TestConnectSaysWhatItSavedAndHowToUndoIt(t *testing.T) {
	w := newNDWorld(t)

	r := w.run(`run_connect right-network`)
	r.expect(t, "a connect saves the default", "SAVED", "right-network")
	r.says(t, "and says every plain launch will reconnect", "OUT", "every plain ccy launch in this project connects to it", true)
	r.says(t, "and names the undo", "OUT", "ccy --disconnect right-network", true)
}

// A --no-network session runs on pasta (and a headless replay of an empty saved network is
// --no-network), which the engine can attach no network to; its own answer is a puzzle.
func TestASessionStartedWithoutANetworkCannotJoinOne(t *testing.T) {
	w := newNDWorld(t)

	r := w.run(`STUB_NETS=([demo_yolo]=""); STUB_MODE=([demo_yolo]="pasta"); run_connect right-network`)
	r.expect(t, "--connect to a pasta session fails, asks the engine for nothing and saves no default", "RC", "1", "CALLS", "", "SAVED", "(none)")
	r.says(t, "it says a session started without a network cannot join one", "OUT",
		"demo_yolo was started without a network (pasta), and a session started without one cannot join one", true)
	r.says(t, "and names the way out", "OUT", "Relaunch it with --network right-network", true)
	r.says(t, "and does not call it unusual", "OUT", "This is unusual", false)

	r = w.run(`STUB_PS=$'demo_yolo\ndemo_yolo2'; STUB_NETS=([demo_yolo]="podman" [demo_yolo2]=""); STUB_MODE=([demo_yolo2]="pasta"); run_connect right-network`)
	r.expect(t, "the bridge one is still connected", "CALLS", "connect right-network demo_yolo;")
	r.says(t, "the pasta one is refused plainly", "OUT", "demo_yolo2 was started without a network (pasta)", true)
	r.says(t, "and counted as an error", "OUT", "Errors: 1", true)
}

// A launch onto a network writes it into the Quick Launch config as LAST_NETWORK; the next plain
// ccy offers that config and a session restore takes it unasked. So the saved default is only one
// of the places a network comes back from.
func TestTheQuickLaunchConfigForgetsTheNetworkToo(t *testing.T) {
	w := newNDWorld(t)
	rest := `# CCY Launch Configuration
# Config Version: 3
SAVED_CONFIG_VERSION=3
SAVED_CCY_VERSION="9.9.9"
SAVED_CCY_HASH="0123abcd"
LAST_TOKEN="demo-token"
LAST_SSH_KEYS="key-one key-two"
LAST_LAUNCH_DATE="2026-09-24"`

	r := w.run(`save_network_preference wrong-network; write_quick_launch wrong-network; run_disconnect "" wrong-network
fact QLNET "$(quick_launch_network)"; fact QLMODE "$(stat -c %a "$QL")"; fact QLREST "$(grep -v '^LAST_NETWORK=' "$QL" | tr '\n' '~')"`)
	r.expect(t, "a detach clears LAST_NETWORK when it names that network, keeps every other line and the private mode",
		"QLNET", "", "QLMODE", "600", "QLREST", strings.ReplaceAll(rest, "\n", "~")+"~")
	r.says(t, "and the output says Quick Launch forgot it", "OUT", "Quick Launch", true)

	r = w.run(`write_quick_launch right-network; run_disconnect "" wrong-network; fact QLNET "$(quick_launch_network)"`)
	r.expect(t, "LAST_NETWORK naming another network is left alone", "QLNET", "right-network")

	r = w.run(`write_quick_launch wrong-network; run_disconnect "" wrong-network; fact QLNET "$(quick_launch_network)"`)
	r.expect(t, "with no saved default, Quick Launch still forgets the network, and the detach succeeds", "QLNET", "", "RC", "0")

	r = w.run(`STUB_NETS[demo_yolo]="wrong-network"; save_network_preference wrong-network; write_quick_launch wrong-network
run_disconnect "" wrong-network; fact QLNET "$(quick_launch_network)"`)
	r.expect(t, "the last-network refusal clears LAST_NETWORK too, and still refuses", "QLNET", "", "RC", "1")
	r.says(t, "and does not tell the user to wait for a default that is already gone", "ERR", "once no saved default", false)

	r = w.run(`write_quick_launch wrong-network; STUB_FAIL_VERB=disconnect; run_disconnect "" wrong-network; fact QLNET "$(quick_launch_network)"`)
	r.expect(t, "an engine refusal leaves the Quick Launch config alone", "QLNET", "wrong-network")

	r = w.run(`STUB_PS=""; write_quick_launch wrong-network; run_disconnect "" wrong-network; fact QLNET "$(quick_launch_network)"`)
	r.expect(t, "no container, named: a network only Quick Launch remembers is forgotten, and that succeeds", "QLNET", "", "RC", "0")

	r = w.run(`STUB_PS=""; write_quick_launch wrong-network; run_disconnect "" ""; fact QLNET "$(quick_launch_network)"`)
	r.expect(t, "no container, no name, no saved default: nothing is changed", "QLNET", "wrong-network")
	r.says(t, "and the refusal names the Quick Launch network", "ERR", "ccy --disconnect wrong-network", true)
}

// A config no approval covers (a container can write it) is never pinned again by a forget, which
// would approve its other choices: it is removed, and the output says so.
func TestAQuickLaunchConfigNoApprovalCoversIsRemovedNotRepinned(t *testing.T) {
	w := newNDWorld(t)

	r := w.run(`save_network_preference wrong-network; write_quick_launch wrong-network
awk '/^LAST_SSH_KEYS=/ { print "LAST_SSH_KEYS=\"planted\""; next } { print }' "$QL" >"$QL.next" && mv "$QL.next" "$QL"
run_disconnect "" wrong-network; fact QLEXISTS "$([ -e "$QL" ] && echo yes || echo no)"`)
	r.expect(t, "an unapproved Quick Launch config naming the network is removed", "RC", "0", "QLEXISTS", "no")
	r.says(t, "and the output says which file and why", "OUT", "Removed the Quick Launch configuration (", true)
}

// A hand-edited LAST_NETWORK line (trailing space, a CR from another editor, a comment) is not a
// line ccy writes. The command must then fail and name the file and the line, never report the
// network cleared while the config may still name it.
func TestAHandEditedNetworkLineFailsTheCommandNamingTheLine(t *testing.T) {
	w := newNDWorld(t)

	for _, c := range []struct{ variant, suffix string }{{"space", " "}, {"cr", "\r"}, {"comment", " # hand-edited"}} {
		r := w.run(`save_network_preference wrong-network; write_quick_launch wrong-network
awk -v s="$1" '/^LAST_NETWORK=/ { print $0 s; next } { print }' "$QL" >"$QL.next" && mv "$QL.next" "$QL"
run_disconnect "" wrong-network; fact WHERE "$PWD/$QL: line 8"`, c.suffix)
		r.expect(t, "a hand-edited LAST_NETWORK line ("+c.variant+") fails the command", "RC", "1")
		r.says(t, "and it does not claim Quick Launch was cleared ("+c.variant+")", "OUT", "Cleared wrong-network from the Quick Launch", false)
		r.says(t, "and it names the file and the line ("+c.variant+")", "ERR", r.facts["WHERE"], true)
	}
}

// A session started with --network NET replays it on the restore after a reboot. After
// --disconnect NET, that record would bring NET back.
func TestARestoreRecordForgetsTheNetworkToo(t *testing.T) {
	w := newNDWorld(t)

	for _, c := range []struct{ label, setup, want string }{
		{
			"a detach removes --network NET from this project's restore record",
			`write_record demo_yolo "$PWD" ccy --network wrong-network --token demo-token`, "--token demo-token",
		},
		{
			"only the --network pair goes; every other flag and value stays in order",
			`write_record demo_yolo "$PWD" ccy --ssh-key key-one --network wrong-network --model opus --no-ssh`, "--ssh-key key-one --model opus --no-ssh",
		},
		{
			"a record on another network is left alone",
			`write_record demo_yolo "$PWD" ccy --network right-network`, "--network right-network",
		},
		{
			"words after -- are claude's and are left alone",
			`write_record demo_yolo "$PWD" ccy -- --network wrong-network`, "-- --network wrong-network",
		},
	} {
		r := w.run(c.setup + `; run_disconnect "" wrong-network; fact REC "$(record_args demo_yolo)"`)
		r.expect(t, c.label, "REC", c.want)
	}

	r := w.run(`write_record demo_yolo "$PWD" ccy --network wrong-network; run_disconnect "" wrong-network; fact REC "$(record_args demo_yolo)"`)
	r.says(t, "the output names the record", "OUT", "demo_yolo", true)

	r = w.run(`write_record other_yolo "$SCRATCH/projects/other" ccy --network wrong-network; run_disconnect "" wrong-network; fact REC "$(record_args other_yolo)"`)
	r.expect(t, "another project's record is left alone", "REC", "--network wrong-network")

	r = w.run(`write_record demo_cc "$PWD" cc --network wrong-network; run_disconnect "" wrong-network; fact REC "$(record_args demo_cc)"`)
	r.expect(t, "a cc record (every word is claude's) is left alone", "REC", "--network wrong-network")

	r = w.run(`STUB_NETS[demo_yolo]="wrong-network"; write_record demo_yolo "$PWD" ccy --network wrong-network; run_disconnect "" wrong-network; fact REC "$(record_args demo_yolo)"`)
	r.expect(t, "the last-network refusal also removes it from the restore record", "REC", "")

	r = w.run(`STUB_PS=""; write_record demo_yolo "$PWD" ccy --network wrong-network; run_disconnect "" wrong-network; fact REC "$(record_args demo_yolo)"`)
	r.expect(t, "no container, named: a network only a restore record remembers is forgotten, and that succeeds", "REC", "", "RC", "0")

	r = w.run(`write_record demo_yolo "$PWD" ccy --network wrong-network; mkdir -p "$CCY_STATE_DIR/sessions"; printf 'not a record\n' >"$CCY_STATE_DIR/sessions/broken"
run_disconnect "" wrong-network; fact REC "$(record_args demo_yolo)"`)
	r.expect(t, "an unreadable record fails the command, but the readable one is still fixed", "RC", "1", "REC", "")
	r.says(t, "and it names that record", "ERR", "sessions/broken", true)
}

// A `network ls` that fails is not an answer. Read as one it says "Network not found", "no longer
// exists" or "No user-defined networks found", and none of those is the cause.
func TestAnEngineThatCannotListItsNetworksIsNotAnEmptyList(t *testing.T) {
	w := newNDWorld(t)

	r := w.run(`STUB_LS_FAILS=1; run_connect right-network`)
	r.expect(t, "named --connect fails when network ls fails, connecting and saving nothing", "RC", "1", "CALLS", "", "SAVED", "(none)")
	r.says(t, "it says the networks could not be listed", "OUT", "could not list its networks", true)
	r.says(t, "and does not claim the network is missing", "OUT", "Network not found", false)

	r = w.run(`STUB_LS_FAILS=1; save_network_preference right-network; run_connect ""`)
	r.expect(t, "bare --connect with a saved default fails when network ls fails", "RC", "1")
	r.says(t, "and does not claim the saved network is gone", "OUT", "no longer exists", false)
	r.says(t, "and says the networks could not be listed", "OUT", "could not list its networks", true)

	r = w.run(`STUB_LS_FAILS=1; run_connect ""`)
	r.expect(t, "bare --connect with no saved default fails when network ls fails", "RC", "1")
	r.says(t, "and does not claim there are no networks", "OUT", "No user-defined networks found", false)
	r.says(t, "and says the networks could not be listed", "OUT", "could not list its networks", true)
}
