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

type crComposeWorld struct {
	t                      *testing.T
	work, project, upLog   string
	running, bin, libDir   string
	startAsk, savedAsk     string
	noKeyAsk, github443Ask string
	driverRuns             int
}

func crNewComposeWorld(t *testing.T) *crComposeWorld {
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
	w := &crComposeWorld{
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
func (w *crComposeWorld) env(extra ...string) []string {
	return append(append(inherited(), "CCY_PIN_LEVEL=max", "CCY_TEST_CHECKOUT_FILE="+filepath.Join(w.work, "checkout")), extra...)
}

// terminalRun runs command on a pseudo-terminal whose input is typed, and returns what it showed.
func (w *crComposeWorld) terminalRun(command, typed string, env []string) string {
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
func (w *crComposeWorld) run(terminal bool, typed, settings, call string) string {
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

func (w *crComposeWorld) ups() int {
	w.t.Helper()

	if _, err := os.Stat(w.upLog); errors.Is(err, os.ErrNotExist) {
		return 0
	}

	return strings.Count(fileText(w.t, w.upLog), "\n")
}

// approve approves the project's compose files as a person does: the real `ccy-teams approve compose`,
// on a pseudo-terminal, answered y.
func (w *crComposeWorld) approve() {
	w.t.Helper()

	said := w.terminalRun(shellQuote(filepath.Join(w.bin, "ccy-teams"), "approve", "compose", w.project), "y",
		w.env("CCY_STATE_DIR="+filepath.Join(w.work, "state"), "CCY_LIB="+w.libDir))
	if !strings.Contains(said, "✓ Approved") {
		w.t.Fatalf("ccy-teams approve compose did not approve %s: %s", w.project, said)
	}
}

// fresh resets the stubs' state for a case; a compose file made is approved, so a launch nobody
// attends may start it.
func (w *crComposeWorld) fresh(containers string, withCompose bool) {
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

func (w *crComposeWorld) writeCompose(text string) {
	w.t.Helper()

	if err := rootfs.WriteFile(filepath.Join(w.project, "compose.yml"), []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// record is a restore record as the launcher writes it; extra lines go before the arguments.
func (w *crComposeWorld) record(extra string) string {
	return "ccy-session-record 1\nname=ccy-project-a\ndir=" + w.project + "\nlauncher=/launch/ccy\nprefix=ccy\nrestore=yes\n" + extra + "arg=--token\narg=work\n"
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

const startCall = "_do_compose_start project-a_default project-a"

func TestAskWithNobodyToAnswerIsRefusedByNameNeverRead(t *testing.T) {
	w := crNewComposeWorld(t)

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
