package ccylaunch

// Ports scripts/test-ccy-compose-restore.bash of fedora-desktop: how ccy answers the questions that
// would start a project's compose services, and the launch prompts nobody can answer
// (lib/network-management.bash, lib/common-pure.bash and the launcher's own prompt sites).
//
// A session restored after a reboot found its project's compose network with the containers stopped,
// and stopped at "Start services with podman-compose up -d? [Y/n]" with nobody there. The session
// record now says how the services stood, the restore replays it as --compose start|skip, and a
// question with nobody to answer it (a --headless launch, or stdin that is not a terminal) is refused
// by name instead of reading the session's input or hanging. Each decision is driven in a fresh
// shell, on a pseudo-terminal when a person is supposed to be there, against a stubbed engine and
// compose command, and the real ccy-teams command (built with its test tag, over this checkout)
// answers whether the compose files are the ones a person approved.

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
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

const composeDriver = `set -uo pipefail
cd "@PROJECT@" || exit 99
export CONTAINER_ENGINE=podman CCY_STATE_DIR="@WORK@/state" CCY_LIB="@LIB@" PATH="@BIN@:$PATH"
CONFIG_TEMP="@WORK@/config"
STUB_UP_RC=0 STUB_UP_FAILS=0 STUB_PS_IDS="" STUB_PS_RUNNING=false STUB_SESSION=""
source "@LIB@/common-pure.bash"
source "@LIB@/network-management.bash"
source "@LIB@/session-registry.bash"
source "@LIB@/ssh-handling.bash"
source "@LIB@/unattended-stop.bash"
sleep() { :; }
ccy_tmux_current_session() { printf '%s' "$STUB_SESSION"; }
container_cmd() {
    case "$1 ${2:-}" in
    "network inspect") cat "@RUNNING@" ;;
    "network ls") printf '%s\n' project-a_default ;;
    "inspect "*) printf '%s\n' "$STUB_PS_RUNNING" ;;
    *) return 1 ;;
    esac
}
podman-compose() {
    case "$*" in
    "-f @WORK@/config/"*"/tree/project-a/compose.yml --env-file @WORK@/config/"*"/.env up -d")
        [ -f "$2" ] || return 4
        printf 'up -d\n' >>"@UPLOG@"
        [ "$STUB_UP_RC" -eq 0 ] || return "$STUB_UP_RC"
        [ "$(grep -c . "@UPLOG@")" -gt "$STUB_UP_FAILS" ] || return 3
        printf '1\n' >"@RUNNING@"
        ;;
    "ps -q") printf '%s\n' "$STUB_PS_IDS" ;;
    *) return 1 ;;
    esac
}
@SETTINGS@
( @CALL@; call_rc=$?; echo; echo "ret=$call_rc"; echo "outcome=${CCY_COMPOSE_OUTCOME:-}" )
echo "rc=$?"
`

type composeWorld struct {
	t                      *testing.T
	work, project, upLog   string
	running, bin, libDir   string
	startAsk, savedAsk     string
	noKeyAsk, github443Ask string
	driverRuns             int
}

func newComposeWorld(t *testing.T) *composeWorld {
	t.Helper()

	if _, err := exec.LookPath("script"); err != nil {
		t.Fatalf("script (util-linux) gives a case its terminal and is not installed: %v", err)
	}

	lib := filepath.Join(launcherDir(t), "lib")

	for _, f := range []string{"common-pure", "network-management", "session-registry", "ssh-handling", "unattended-stop", "prompt-read"} {
		fileText(t, filepath.Join(lib, f+".bash"))
	}

	fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	work := t.TempDir()
	w := &composeWorld{
		t: t, work: work, project: filepath.Join(work, "project-a"), upLog: filepath.Join(work, "up.log"),
		running: filepath.Join(work, "running"), bin: filepath.Join(work, "bin"), libDir: lib,
	}

	for _, dir := range []string{w.project, w.bin} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	// The launcher's own private directory, which its EXIT trap removes: the compose copy is made in it.
	if err := os.Mkdir(filepath.Join(work, "config"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(work, "checkout"), []byte(modroot.Dir(t)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), allowedBuildTimeout)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-tags", "ccyteamstest", "-trimpath", "-buildvcs=false", "-o", filepath.Join(w.bin, "ccy-teams"), "./cmd/ccy-teams")
	build.Dir = modroot.Dir(t)

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("ccy-teams does not build: %v\n%s", err, raw)
	}

	prompts := runLibIn(t, work, nil, []string{"common-pure"},
		`printf '%s\n' "$CCY_PROMPT_COMPOSE_START" "$CCY_PROMPT_COMPOSE_START_SAVED" "$CCY_PROMPT_SSH_NO_KEY" "$CCY_PROMPT_GITHUB_443"`)
	texts := strings.Split(prompts.stdout, "\n")

	if len(texts) < 4 || texts[0] == "" || texts[1] == "" || texts[2] == "" || texts[3] == "" {
		t.Fatalf("common-pure.bash does not define the compose, ssh and github prompt texts: %q", prompts.stdout)
	}

	w.startAsk, w.savedAsk, w.noKeyAsk, w.github443Ask = texts[0], texts[1], texts[2], texts[3]

	return w
}

// env is what every command of a case runs under: the approval cases are held at pin level max, and
// the level cases set their own.
func (w *composeWorld) env(extra ...string) []string {
	return append(append(inherited(), "CCY_PIN_LEVEL=max", "CCY_TEST_CHECKOUT_FILE="+filepath.Join(w.work, "checkout")), extra...)
}

// terminalRun runs command on a pseudo-terminal whose input is typed, and returns what it showed.
func (w *composeWorld) terminalRun(command, typed string, env []string) string {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), tokenRunTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "script", "-qec", command, "/dev/null")
	cmd.Dir = w.work
	cmd.Env = env
	cmd.Stdin = strings.NewReader(typed + "\n")

	var shown bytes.Buffer

	cmd.Stdout, cmd.Stderr = &shown, &shown

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("script did not run: %v", err)
		}
	}

	return strings.ReplaceAll(shown.String(), "\r", "")
}

// run is a case: call runs in a fresh shell with the libraries sourced, the engine and podman-compose
// stubbed, and settings (assignments) in force. With a terminal, stdin is a pseudo-terminal fed typed;
// without, it is /dev/null. The call runs in a subshell, so a refusal's `exit` ends only it. The
// output ends with "ret=<call's status>", "outcome=<CCY_COMPOSE_OUTCOME>" and "rc=<subshell status>".
func (w *composeWorld) run(terminal bool, typed, settings, call string) string {
	w.t.Helper()

	w.driverRuns++
	driver := filepath.Join(w.work, "driver-"+strconv.Itoa(w.driverRuns)+".bash")
	text := strings.NewReplacer("@PROJECT@", w.project, "@WORK@", w.work, "@LIB@", w.libDir, "@BIN@", w.bin,
		"@RUNNING@", w.running, "@UPLOG@", w.upLog, "@SETTINGS@", settings, "@CALL@", call).Replace(composeDriver)

	if err := rootfs.WriteFile(driver, []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}

	if terminal {
		return w.terminalRun("bash "+shellQuote(driver), typed, w.env())
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), tokenRunTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", driver)
	cmd.Dir = w.work
	cmd.Env = w.env()
	cmd.Stdin = strings.NewReader("")

	var shown bytes.Buffer

	cmd.Stdout, cmd.Stderr = &shown, &shown

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("bash did not run: %v", err)
		}
	}

	return shown.String()
}

// field is the value of the last line of out that starts key=.
func field(out, key string) string {
	value := ""

	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, key+"=") {
			value = strings.TrimPrefix(line, key+"=")
		}
	}

	return value
}

func (w *composeWorld) ups() int {
	w.t.Helper()

	if _, err := os.Stat(w.upLog); errors.Is(err, os.ErrNotExist) {
		return 0
	}

	return strings.Count(fileText(w.t, w.upLog), "\n")
}

// approve approves the project's compose files as a person does: the real `ccy-teams approve compose`,
// on a pseudo-terminal, answered y.
func (w *composeWorld) approve() {
	w.t.Helper()

	said := w.terminalRun(shellQuote(filepath.Join(w.bin, "ccy-teams"), "approve", "compose", w.project), "y",
		w.env("CCY_STATE_DIR="+filepath.Join(w.work, "state"), "CCY_LIB="+w.libDir))
	if !strings.Contains(said, "✓ Approved") {
		w.t.Fatalf("ccy-teams approve compose did not approve %s: %s", w.project, said)
	}
}

// fresh resets the stubs' state for a case; a compose file made is approved, so a launch nobody
// attends may start it.
func (w *composeWorld) fresh(containers string, withCompose bool) {
	w.t.Helper()

	if err := os.RemoveAll(w.upLog); err != nil {
		w.t.Fatal(err)
	}

	files, err := filepath.Glob(filepath.Join(w.project, "*.yml"))
	if err != nil {
		w.t.Fatal(err)
	}

	for _, f := range files {
		if err := os.Remove(f); err != nil {
			w.t.Fatal(err)
		}
	}

	if err := rootfs.WriteFile(w.running, []byte(containers+"\n"), 0o600); err != nil {
		w.t.Fatal(err)
	}

	if withCompose {
		w.writeCompose("")
		w.approve()
	}
}

func (w *composeWorld) writeCompose(text string) {
	w.t.Helper()

	if err := rootfs.WriteFile(filepath.Join(w.project, "compose.yml"), []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func (w *composeWorld) stateDir() string { return filepath.Join(w.work, "state", "sessions") }

// freshState empties the session registry and, when record is set, puts one restore record in it.
func (w *composeWorld) freshState(record string) {
	w.t.Helper()

	if err := os.RemoveAll(filepath.Join(w.work, "state")); err != nil {
		w.t.Fatal(err)
	}

	if err := os.MkdirAll(w.stateDir(), 0o750); err != nil {
		w.t.Fatal(err)
	}

	if record != "" {
		if err := rootfs.WriteFile(filepath.Join(w.stateDir(), "ccy-project-a"), []byte(record), 0o600); err != nil {
			w.t.Fatal(err)
		}
	}
}

// record is a restore record as the launcher writes it; extra lines go before the arguments.
func (w *composeWorld) record(extra string) string {
	return "ccy-session-record 1\nname=ccy-project-a\ndir=" + w.project + "\nlauncher=/launch/ccy\nprefix=ccy\nrestore=yes\n" + extra + "arg=--token\narg=work\n"
}

func (w *composeWorld) recordLines(want string) int {
	w.t.Helper()

	count := 0

	for _, line := range strings.Split(fileText(w.t, filepath.Join(w.stateDir(), "ccy-project-a")), "\n") {
		if line == want {
			count++
		}
	}

	return count
}

func eq(t *testing.T, label string, got, want any) {
	t.Helper()

	if got != want {
		t.Errorf("%s: got %v, want %v", label, got, want)
	}
}

func has(t *testing.T, label, out, text string, present bool) {
	t.Helper()

	if strings.Contains(out, text) != present {
		t.Errorf("%s: %q present is not %v in:\n%s", label, text, present, out)
	}
}

// before reports whether a line containing note comes before the first line that starts with ask.
func before(out, note, ask string) bool {
	noteAt, askAt := -1, -1

	for i, line := range strings.Split(out, "\n") {
		if noteAt < 0 && strings.Contains(line, note) {
			noteAt = i
		}

		if askAt < 0 && strings.HasPrefix(line, ask) {
			askAt = i
		}
	}

	return noteAt >= 0 && askAt >= 0 && noteAt < askAt
}

func lineCount(out, text string) int {
	count := 0

	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, text) {
			count++
		}
	}

	return count
}

const startCall = "_do_compose_start project-a_default project-a"

func TestWhoCanAnswerALaunchPrompt(t *testing.T) {
	w := newComposeWorld(t)

	for _, c := range []struct {
		label, typed, settings, call, want string
		terminal                           bool
	}{
		{"stdin that is not a terminal: nobody", "", "", "ccy_nobody_to_ask", "0", false},
		{"a terminal: someone", "", "", "ccy_nobody_to_ask", "1", true},
		{"a --headless launch on a terminal: nobody (its input is the session's)", "", "HEADLESS_MODE=true", "ccy_nobody_to_ask", "0", true},
		{"a restore on a terminal: the launch is unattended", "", "CCY_UNATTENDED_LAUNCH=true", "ccy_launch_unattended", "0", true},
		{"a launch from a terminal by a person is attended", "", "", "ccy_launch_unattended", "1", true},
	} {
		eq(t, c.label, field(w.run(c.terminal, c.typed, c.settings, c.call), "ret"), c.want)
	}

	out := w.run(false, "", "", `ccy_prompt_refuse token-select "Launch with --token NAME."`)
	has(t, "a refusal names the prompt", out, "token-select", true)
	has(t, "and what to launch with instead", out, "Launch with --token NAME.", true)
}

func TestComposeStartNeedsNoTerminalAndAFreshLaunchEndsOnAStackThatWillNotStart(t *testing.T) {
	w := newComposeWorld(t)

	w.fresh("0", true)
	out := w.run(false, "", "COMPOSE_MODE=start", startCall)
	eq(t, "no terminal is needed: the call returns", field(out, "ret"), "0")
	eq(t, "up -d ran once", w.ups(), 1)
	eq(t, "the outcome is started", field(out, "outcome"), "started")
	has(t, "it says why it did not ask", out, "--compose start", true)
	has(t, "and no question was printed", out, w.startAsk, false)

	// A person who gave --compose start at a terminal chose it for a launch they are watching: a stack
	// that will not start ends that fresh launch, with the reason.
	w.fresh("0", true)
	out = w.run(false, "", "COMPOSE_MODE=start STUB_UP_RC=3", startCall)
	eq(t, "not a restore: a stack that will not start ends the launch", field(out, "rc"), "1")
	eq(t, "it never returned to carry on", field(out, "ret"), "")
	has(t, "and the reason is named", out, "could not be started", true)
	eq(t, "after one try", w.ups(), 1)
}

// A restored session's record goes when its launcher returns, so a restore that ended on a stack that
// would not start would never be restored again. Right after a boot `up -d` fails for passing
// reasons, so it is tried again, and then the question is asked in the pane.
func TestAFailedStartInARestoreNeverEndsTheLaunch(t *testing.T) {
	w := newComposeWorld(t)

	w.fresh("0", true)
	out := w.run(false, "", "COMPOSE_MODE=start SESSION_RESTORE=true STUB_UP_FAILS=2", startCall)
	eq(t, "a passing failure: tried again until it starts", field(out, "ret")+"|"+field(out, "outcome"), "0|started")
	eq(t, "after three tries", w.ups(), 3)
	has(t, "and nothing was asked", out, w.startAsk, false)

	w.fresh("0", true)
	out = w.run(true, "n", "COMPOSE_MODE=start SESSION_RESTORE=true STUB_UP_RC=3", startCall)
	eq(t, "it keeps failing: the launch carries on", field(out, "rc")+"|"+field(out, "ret"), "0|1")
	eq(t, "after every try", w.ups(), 3)
	has(t, "the question is asked in the pane", out, w.startAsk, true)

	if !before(out, "did not start after", w.startAsk) {
		t.Errorf("the reason does not come on a line before the question:\n%s", out)
	}

	has(t, "and says how many tries it made", out, "did not start after 3 tries", true)
	eq(t, "and n there is not the record's answer: no outcome is noted", field(out, "outcome"), "")

	w.fresh("0", true)
	out = w.run(true, "y", "COMPOSE_MODE=start SESSION_RESTORE=true STUB_UP_FAILS=3", startCall)
	eq(t, "y there tries again, and a start then is started", field(out, "ret")+"|"+field(out, "outcome"), "0|started")
	eq(t, "on the fourth try", w.ups(), 4)

	// The record itself, end to end: a restored session whose stack will not start keeps its record,
	// compose=started included, so the next boot tries again.
	w.freshState(w.record("compose=started\n"))
	w.fresh("0", true)
	out = w.run(true, "n", "COMPOSE_MODE=start SESSION_RESTORE=true STUB_UP_RC=3 STUB_SESSION=ccy-project-a",
		startCall+"; ccy_compose_record_outcome")
	eq(t, "a failed up -d in a restore leaves the launch running", field(out, "rc"), "0")
	eq(t, "and the record in place, still compose=started", w.recordLines("compose=started"), 1)
}

func TestTheOutcomeReachesTheSessionsRecord(t *testing.T) {
	w := newComposeWorld(t)

	w.freshState(w.record(""))
	out := w.run(false, "", "STUB_SESSION=ccy-project-a CCY_COMPOSE_OUTCOME=running", "ccy_compose_record_outcome")
	eq(t, "an outcome is written into this session's record", field(out, "ret")+"|"+strconv.Itoa(w.recordLines("compose=running")), "0|1")
	eq(t, "the rest of the record as it was", w.recordLines("arg=--token")+w.recordLines("arg=work"), 2)

	w.freshState(w.record(""))
	out = w.run(false, "", "STUB_SESSION=ccy-project-a", "ccy_compose_record_outcome")
	eq(t, "no outcome: nothing written", field(out, "ret")+"|"+strconv.Itoa(w.recordLines("compose=running")+w.recordLines("compose=started")), "0|0")

	out = w.run(false, "", "STUB_SESSION= CCY_COMPOSE_OUTCOME=started", "ccy_compose_record_outcome")
	eq(t, "no CCY session: nothing written, not a failure", field(out, "ret")+"|"+strconv.Itoa(w.recordLines("compose=started")), "0|0")

	w.fresh("0", true)
	w.run(false, "", "COMPOSE_MODE=start STUB_SESSION=ccy-project-a", startCall+"; ccy_compose_record_outcome")
	eq(t, "a start noted by the compose code lands in the record", w.recordLines("compose=started"), 1)
}

func TestAComposeFileChangedSinceItsApprovalIsRefused(t *testing.T) {
	w := newComposeWorld(t)

	w.fresh("0", true)
	w.writeCompose("services: {}\n")
	out := w.run(false, "", "COMPOSE_MODE=start SESSION_RESTORE=true", startCall)
	// 88 is CCY_EXIT_UNATTENDED_STOP: the pane's trampoline keeps the session's record.
	eq(t, "the restore stops, 88, and up -d never ran", field(out, "rc")+"|"+strconv.Itoa(w.ups()), "88|0")
	has(t, "naming the file", out, "compose.yml", true)
	has(t, "saying it changed", out, "changed since it was approved", true)
	has(t, "and printing the verb that approves it", out, "ccy-teams approve compose "+w.project, true)

	w.approve()
	out = w.run(false, "", "COMPOSE_MODE=start SESSION_RESTORE=true", startCall)
	eq(t, "approved again, the same restore starts it", field(out, "ret")+"|"+strconv.Itoa(w.ups())+"|"+field(out, "outcome"), "0|1|started")
}

func TestPinLevelsRelaxedStartsAChangedFileAndBalancedApprovesWithNoTerminal(t *testing.T) {
	w := newComposeWorld(t)

	w.fresh("0", true)
	w.writeCompose("services: {}\n")
	out := w.run(false, "", "export CCY_PIN_LEVEL=relaxed; COMPOSE_MODE=start SESSION_RESTORE=true", startCall)
	eq(t, "relaxed: a restore with the file changed starts it cleanly", field(out, "ret")+"|"+strconv.Itoa(w.ups())+"|"+field(out, "outcome"), "0|1|started")
	has(t, "warning of the change at its level", out, "pin level relaxed", true)

	w.writeCompose("services:\n  web:\n    image: example\n    ports: [\"8080:80\"]\n")

	ctx, cancel := context.WithTimeout(t.Context(), tokenRunTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, filepath.Join(w.bin, "ccy-teams"), "approve", "compose", w.project)
	cmd.Dir = w.work
	cmd.Env = w.env("CCY_STATE_DIR="+filepath.Join(w.work, "state"), "CCY_LIB="+w.libDir, "CCY_PIN_LEVEL=balanced")
	cmd.Stdin = strings.NewReader("")

	said, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("balanced: ccy-teams approve with no terminal failed: %v\n%s", err, said)
	}

	has(t, "balanced: ccy-teams approve with no terminal approves", string(said), "Approved", true)

	if err := os.RemoveAll(w.upLog); err != nil {
		t.Fatal(err)
	}

	out = w.run(false, "", "COMPOSE_MODE=start SESSION_RESTORE=true", startCall)
	eq(t, "and a restore at max then starts it", field(out, "ret")+"|"+strconv.Itoa(w.ups())+"|"+field(out, "outcome"), "0|1|started")
}

func TestComposeSkipReturnsAsANoDoes(t *testing.T) {
	w := newComposeWorld(t)

	w.fresh("0", true)
	out := w.run(false, "", "COMPOSE_MODE=skip", startCall)
	eq(t, "it returns as a no does (1: no services)", field(out, "ret"), "1")
	eq(t, "up -d never ran", w.ups(), 0)
	eq(t, "the outcome is declined", field(out, "outcome"), "declined")
}

func TestAskWithNobodyToAnswerIsRefusedByNameNeverRead(t *testing.T) {
	w := newComposeWorld(t)

	w.fresh("0", true)
	out := w.run(false, "", "", startCall)
	eq(t, "no terminal: the launch stops, 88", field(out, "rc"), "88")
	eq(t, "without returning to carry on", field(out, "ret"), "")
	has(t, "naming the prompt", out, "compose-start", true)
	has(t, "and the flags that answer it", out, "--compose start", true)
	eq(t, "up -d never ran", w.ups(), 0)

	w.fresh("0", true)
	out = w.run(true, "y", "HEADLESS_MODE=true", startCall)
	eq(t, "--headless on a terminal: refused too, its input is not an answer", field(out, "rc")+"|"+strconv.Itoa(w.ups()), "88|0")
}

func TestAskWithAPersonAtTheTerminal(t *testing.T) {
	w := newComposeWorld(t)

	for _, c := range []struct{ label, typed, want string }{
		{"y starts the services", "y", "0|1|started"},
		{"Enter takes the default, yes", "", "0|1|started"},
		{"n declines", "n", "1|0|declined"},
		{"a typo is asked again, not taken", "maybe\nn", "1|0|declined"},
	} {
		w.fresh("0", true)
		out := w.run(true, c.typed, "", startCall)
		eq(t, c.label, field(out, "ret")+"|"+strconv.Itoa(w.ups())+"|"+field(out, "outcome"), c.want)

		if c.typed == "y" {
			has(t, "after asking", out, w.startAsk, true)
		}
	}

	// A record written before compose= existed has no answer. A restore of it still asks, in the pane,
	// and says why first: verify-restore reads the last line, which must be the prompt.
	w.fresh("0", true)
	out := w.run(true, "y", "SESSION_RESTORE=true", startCall)
	eq(t, "a restore with no recorded answer asks", field(out, "ret")+"|"+field(out, "outcome"), "0|started")

	if !before(out, "holds no compose answer", w.startAsk) {
		t.Errorf("the reason is not on a line before the question:\n%s", out)
	}

	eq(t, "an unprovisioned record may predate the key", lineCount(out, "older than 3.89.1"), 1)

	// A provisioned record is not an old one: ccy-sessions restore says so in
	// CCY_RESTORE_NO_COMPOSE_WHY, and the pane gives that reason instead of the version.
	w.fresh("0", true)
	out = w.run(true, "y", "SESSION_RESTORE=true CCY_RESTORE_NO_COMPOSE_WHY=provisioned-without-one", startCall)
	eq(t, "a provisioned record's pane says it was provisioned without one", lineCount(out, "holds no compose answer (provisioned-without-one)"), 1)
	eq(t, "and does not give the version", lineCount(out, "3.89.1"), 0)

	w.fresh("0", true)
	out = w.run(false, "", "COMPOSE_MODE=sometimes", startCall)
	eq(t, "an unknown --compose answer is refused", field(out, "rc")+"|"+strconv.Itoa(w.ups()), "1|0")
}

func TestHowTheServicesStoodIsRecordedEvenWhenNothingWasAsked(t *testing.T) {
	w := newComposeWorld(t)

	w.fresh("1", true)
	out := w.run(false, "", "", "check_and_start_compose_services project-a_default project-a")
	eq(t, "containers up and a compose file: running, nothing asked", field(out, "ret")+"|"+field(out, "outcome")+"|"+strconv.Itoa(w.ups()), "0|running|0")

	w.fresh("1", false)
	out = w.run(false, "", "", "check_and_start_compose_services project-a_default project-a")
	eq(t, "containers up and no compose file: no compose stack to speak of", field(out, "ret")+"|"+field(out, "outcome"), "0|")

	w.fresh("0", true)
	out = w.run(false, "", "COMPOSE_MODE=start", "check_and_start_compose_services project-a_default project-a")
	eq(t, "containers down, --compose start: started without a question", field(out, "ret")+"|"+field(out, "outcome")+"|"+strconv.Itoa(w.ups()), "0|started|1")

	w.fresh("0", true)
	out = w.run(false, "", "STUB_PS_IDS=abc123 STUB_PS_RUNNING=true", "offer_compose_start project-a_default project-a")
	eq(t, "the saved network gone but the services up: running, nothing asked", field(out, "ret")+"|"+field(out, "outcome")+"|"+strconv.Itoa(w.ups()), "0|running|0")
}

// asked is how often a fresh launch asked either wording of the compose question.
func (w *composeWorld) asked(out string) int {
	return strings.Count(out, w.startAsk) + strings.Count(out, w.savedAsk)
}

func TestANoIsAskedOnlyOncePerLaunch(t *testing.T) {
	w := newComposeWorld(t)

	w.fresh("0", true)
	out := w.run(true, "n", "", startCall+"; "+startCall)
	eq(t, "a second offer after n: not asked again, a no, the launch carries on", strconv.Itoa(w.asked(out))+"|"+field(out, "rc")+"|"+field(out, "ret")+"|"+field(out, "outcome")+"|"+strconv.Itoa(w.ups()), "1|0|1|declined|0")

	// The launcher's network handling as it stands, where the project's saved network is gone:
	// offer_compose_start asks, and on n the launcher's own "Compose Files Detected" block used to ask
	// the same thing straight after.
	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
	block := regexp.MustCompile(`(?ms)^# Handle network flags$.*?^fi  # End of network flag handling[^\n]*\n`).FindString(launcher)

	if !strings.Contains(block, `offer_compose_start "$PERSISTED_NETWORK"`) {
		t.Fatal("the launcher's network handling was not found")
	}

	blockFile := filepath.Join(w.work, "network.bash")
	if err := rootfs.WriteFile(blockFile, []byte(block), 0o600); err != nil {
		t.Fatal(err)
	}

	launchNet := `SPECIFIED_NETWORK= NO_NETWORK_MODE=false CCY_RESTART_RELAUNCH_SESSION= PROJECT_NAME=project-a NETWORK_FROM_CONFIG=false COMPOSE_ALREADY_HANDLED=
load_network_preference() { printf '%s\n' project-a_default; }
docker() { :; }
container_cmd() { case "$1 ${2:-}" in "network ls") ;; *) return 1 ;; esac; }`

	for _, reply := range []string{"n", "N", "no"} {
		w.fresh("0", true)
		out = w.run(true, reply, launchNet, "source "+blockFile)
		eq(t, "saved network gone, '"+reply+"': asked once, the launch carries on, nothing started",
			strconv.Itoa(w.asked(out))+"|"+field(out, "rc")+"|"+field(out, "ret")+"|"+field(out, "outcome")+"|"+strconv.Itoa(w.ups()), "1|0|0|declined|0")
	}

	w.fresh("0", true)
	out = w.run(true, "y", launchNet, "source "+blockFile)
	eq(t, "saved network gone, y: asked once, started once", strconv.Itoa(w.asked(out))+"|"+field(out, "rc")+"|"+field(out, "outcome")+"|"+strconv.Itoa(w.ups()), "1|0|started|1")
}

func TestTheLaunchersArgumentLoopSetsComposeMode(t *testing.T) {
	w := newComposeWorld(t)
	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	// The loop is taken from the launcher as it stands and run on real argv: a replayed
	// `--compose start` must reach COMPOSE_MODE as start.
	loop := regexp.MustCompile(`(?ms)^# Check for wrapper flags$.*?^done$`).FindString(launcher)
	if !strings.Contains(loop, "COMPOSE_MODE=ask") {
		t.Fatal("the launcher's argument loop was not found")
	}

	loopFile := filepath.Join(w.work, "parse.bash")
	if err := rootfs.WriteFile(loopFile, []byte(loop), 0o600); err != nil {
		t.Fatal(err)
	}

	parse := func(args ...string) bashResult {
		return runLibIn(t, w.work, []string{"PARSE=" + loopFile}, []string{"common-pure"},
			`source "$PARSE"; printf 'mode=%s dangling=%s\n' "$COMPOSE_MODE" "$NEXT_IS_COMPOSE"`, args...)
	}

	for _, c := range []struct {
		label, want string
		args        []string
	}{
		{"no flag: ask", "mode=ask dangling=false", []string{"--token", "work"}},
		{"--compose start", "mode=start dangling=false", []string{"--token", "work", "--compose", "start"}},
		{"--compose skip", "mode=skip dangling=false", []string{"--compose", "skip", "--no-network"}},
		{"--compose ask", "mode=ask dangling=false", []string{"--compose", "ask"}},
		{"after --, --compose is claude's word", "mode=ask dangling=false", []string{"--", "--compose", "start"}},
		{"--compose at the end is left wanting a value", "mode=ask dangling=true", []string{"--token", "work", "--compose"}},
	} {
		got := parse(c.args...)
		eq(t, c.label, strings.TrimSpace(got.stdout), c.want)
	}

	eq(t, "and that refusal covers it", strings.Count(launcher, `compose:"$NEXT_IS_COMPOSE"`), 1)

	got := parse("--compose", "sometimes")
	eq(t, "a value that is none of the three exits 64", got.code, 64)
	has(t, "naming it", got.stdout+got.stderr, "sometimes", true)
}

func TestTheSSHQuestionsWithNobodyToAnswer(t *testing.T) {
	w := newComposeWorld(t)
	noKeyHome := filepath.Join(w.work, "nokey-home")

	if err := os.MkdirAll(filepath.Join(noKeyHome, ".ssh"), 0o750); err != nil {
		t.Fatal(err)
	}

	out := w.run(false, "", "HOME="+noKeyHome+"; unset SSH_AUTH_SOCK; CCY_UNATTENDED_LAUNCH=true", "discover_and_select_ssh_keys ccy")
	eq(t, "no key at all, a restore: carries on without one", field(out, "ret"), "0")
	has(t, "saying so", out, "continuing WITHOUT an SSH key", true)
	has(t, "and nothing asked", out, w.noKeyAsk, false)

	out = w.run(true, "", "HOME="+noKeyHome+"; unset SSH_AUTH_SOCK", "discover_and_select_ssh_keys ccy")
	eq(t, "no key at all, a person: Enter carries on", field(out, "ret"), "0")
	has(t, "after being asked", out, w.noKeyAsk, true)

	addLog := filepath.Join(w.work, "ssh-add.log")
	out = w.run(false, "", "CCY_PROBE_AGENT_SOCK="+filepath.Join(w.work, "agent.sock")+"; ssh-add() { printf 'x\\n' >>'"+addLog+"'; return 1; }", "_probe_agent_add_key /k/id_one")
	eq(t, "a passphrase that did not open the key, no terminal: refused after one try", field(out, "rc")+"|"+strconv.Itoa(strings.Count(fileText(t, addLog), "\n")), "88|1")
	has(t, "by name", out, "ssh-passphrase-retry", true)

	out = w.run(false, "", "CCY_UNATTENDED_LAUNCH=true", "ccy_github_443_answer")
	eq(t, "GitHub over 443, a restore: yes", field(out, "ret"), "0")
	has(t, "nothing asked", out, w.github443Ask, false)

	out = w.run(false, "", "", "ccy_github_443_answer")
	eq(t, "GitHub over 443, no terminal: yes", field(out, "ret"), "0")

	out = w.run(true, "n", "", "ccy_github_443_answer")
	eq(t, "GitHub over 443, a person says n: no", field(out, "ret"), "1")
	has(t, "after being asked", out, w.github443Ask, true)

	out = w.run(true, "", "", "ccy_github_443_answer")
	eq(t, "GitHub over 443, a person presses Enter: yes", field(out, "ret"), "0")

	lib := fileText(t, filepath.Join(w.libDir, "ssh-handling.bash"))
	eq(t, "the 443 question is asked only through ccy_github_443_answer",
		strings.Count(lib, `read -rp "$CCY_PROMPT_GITHUB_443`)*10+strings.Count(lib, "if ccy_github_443_answer; then"), 11)
}

func TestHeadlessIsSeenBeforeTheArgumentsAreParsedAndDebugIsRefusedFirst(t *testing.T) {
	w := newComposeWorld(t)

	out := w.run(true, "", "", "ccy_args_headless --token t --headless --prompt go")
	eq(t, "--headless among the launcher's arguments is seen", field(out, "ret"), "0")

	out = w.run(true, "", "", "ccy_args_headless --token t -- --headless")
	eq(t, "--headless after -- is claude's word", field(out, "ret"), "1")

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
	eq(t, "the old-session-directories question honours --headless (it runs before the parse)",
		strings.Count(launcher, `if ccy_nobody_to_ask || ccy_args_headless "$@" || [ -n "${CCY_SESSION_RESTORE:-}" ]; then`), 1)

	guardAt, chooserAt := -1, -1

	for i, line := range strings.Split(launcher, "\n") {
		if guardAt < 0 && strings.Contains(line, `SHOW_DEBUG_CHOOSER" = true ] && ccy_nobody_to_ask`) {
			guardAt = i
		}

		if chooserAt < 0 && strings.Contains(line, "Enter layer numbers") {
			chooserAt = i
		}
	}

	if guardAt < 0 || chooserAt < 0 || guardAt > chooserAt {
		t.Errorf("--debug is not refused with nobody to answer its chooser before the chooser (guard line %d, chooser line %d)", guardAt, chooserAt)
	}
}

func TestEveryComposeQuestionGoesThroughOneAnswerFunction(t *testing.T) {
	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
	all := launcher

	libs, err := filepath.Glob(filepath.Join(launcherDir(t), "lib", "*.bash"))
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range libs {
		all += fileText(t, f)
	}

	eq(t, "no compose question is read directly any more", strings.Count(all, `read -rp "$CCY_PROMPT_COMPOSE_START`), 0)
	eq(t, "the launcher's own two compose questions use ccy_compose_answer", strings.Count(launcher, "ccy_compose_answer "), 2)
	eq(t, "and note started for the record, each of them", strings.Count(launcher, "ccy_compose_outcome_set started"), 2)
	eq(t, "and declined, each of them", strings.Count(launcher, "ccy_compose_outcome_set declined"), 2)
	eq(t, "--compose is parsed", strings.Count(launcher, `"$arg" = "--compose"`), 1)
	eq(t, "--compose is in the help", len(regexp.MustCompile(`(?m)^  --compose start\|skip\|ask`).FindAllString(launcher, -1)), 1)
}

var (
	guardOpen     = regexp.MustCompile(`(^|\s)(el)?if (ccy_nobody_to_ask|ccy_launch_unattended)[^;]*; then$`)
	quickGuard    = regexp.MustCompile(`^\s*ccy_quick_mode$`)
	asksInsideAny = regexp.MustCompile(`(read -rp? *|ccy_read [A-Za-z_][A-Za-z0-9_]* +)"\$\{?CCY_PROMPT_(NETWORK_PRUNE|TOKEN_REPLACE|NETWORK_PICK)`)
	asksQuestion  = regexp.MustCompile(`(read -rp? *|ccy_read [A-Za-z_][A-Za-z0-9_]* +)"\$\{?CCY_PROMPT_`)
	guardLine     = regexp.MustCompile(`if (ccy_nobody_to_ask|ccy_launch_unattended); then$`)
)

// guardGaps is the line numbers of the questions in text with no guard of their own. A guard is a
// block opener (the line ends in `then`): a one-line `if ccy_launch_unattended; then flag=true; ...; fi`
// guards no question. The three questions asked only inside another question's own loop, after a
// person has answered that one (network-prune, token-replace, network-pick), need none.
func guardGaps(text string) []int {
	var gaps []int

	guarded := false

	for i, line := range strings.Split(text, "\n") {
		switch {
		case guardOpen.MatchString(line), quickGuard.MatchString(line):
			guarded = true
		case asksInsideAny.MatchString(line):
		case asksQuestion.MatchString(line):
			if !guarded {
				gaps = append(gaps, i+1)
			}

			guarded = false
		}
	}

	return gaps
}

func TestNoLauncherQuestionIsReadWhereNobodyCanAnswerIt(t *testing.T) {
	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
	eq(t, "every launcher question has a guard of its own", len(guardGaps(launcher)), 0)

	// The check has to see one guard go missing, wherever it is: drop each guard block in turn (the
	// line that tests, through the `exit` or `fi` that ends it) from a copy and require the question it
	// protects to be named.
	lines := strings.Split(launcher, "\n")
	blocks := 0

	for i, line := range lines {
		if !guardLine.MatchString(line) {
			continue
		}

		blocks++

		without := strings.Join(append(append([]string{}, lines[:i]...), lines[min(i+4, len(lines)):]...), "\n")
		if len(guardGaps(without)) == 0 {
			t.Errorf("removing the guard at line %d goes unseen", i+1)
		}
	}

	if blocks < 10 {
		t.Errorf("only %d guard blocks to remove one at a time, want at least ten", blocks)
	}

	eq(t, "a one-line flag-setting if is not taken for the next question's guard",
		len(guardGaps("if ccy_launch_unattended; then f=true; else f=false; fi\nread -rp \"$CCY_PROMPT_X \" a\n")), 1)

	if n := strings.Count(launcher, "ccy_nobody_to_ask") + strings.Count(launcher, "ccy_launch_unattended"); n < 10 {
		t.Errorf("only %d guards in the launcher, want at least ten", n)
	}
}

func TestEveryComposeCopyWasMadeInTheLaunchersPrivateDirectoryAndRemovedAgain(t *testing.T) {
	w := newComposeWorld(t)

	w.fresh("0", true)
	w.run(false, "", "COMPOSE_MODE=start", startCall)

	left, err := os.ReadDir(filepath.Join(w.work, "config"))
	if err != nil {
		t.Fatal(err)
	}

	eq(t, "nothing is left in the private directory", len(left), 0)
}
