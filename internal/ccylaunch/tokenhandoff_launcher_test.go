package ccylaunch

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// Ports scripts/test-ccy-token-handoff.bash, second batch: how the real launcher uses the
// hand-off library: where it sources it, what it does with a refused or good file before it can
// end, what its debug log holds, and that the custom-Dockerfile modes carry the token on their exec.

func launcherLines(text string, match func(string) bool) []string {
	var lines []string

	for _, line := range strings.Split(text, "\n") {
		if match(line) {
			lines = append(lines, line)
		}
	}

	return lines
}

// The outer launcher's EXIT trap does not survive its exec of tmux attach-session, so the inner
// launcher must take the file before anything that can end it: the first library it sources,
// ahead of common.bash and of the check that every library is present.
func TestTheLauncherLoadsTheHandoffLibraryFirst(t *testing.T) {
	t.Parallel()

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	entries := launcherLines(launcher, func(line string) bool {
		return strings.Contains(line, ` "$PROJECT_NAME" "$CCY_LAUNCHER_PATH" "$@" || exit 1`)
	})
	if len(entries) != 1 || !strings.Contains(entries[0], "ccy_token_handoff_insulate ") {
		t.Fatalf("want one terminal-insulation entry point through the hand-off, got %q", entries)
	}

	if !regexp.MustCompile(`(?m)^CCY_LIBS=\(([^)]* )?token-handoff[ )]`).MatchString(launcher) {
		t.Error("the launcher's CCY_LIBS does not name token-handoff")
	}

	sourced := regexp.MustCompile(`(?m)^source "\$SCRIPT_DIR/lib/([a-z-]+)\.bash"`).FindStringSubmatchIndex(launcher)
	if sourced == nil || launcher[sourced[2]:sourced[3]] != "token-handoff" {
		t.Fatalf("the first library the launcher sources is not token-handoff: %v", sourced)
	}

	if presence := strings.Index(launcher, "Required library not found"); presence < 0 || sourced[0] > presence {
		t.Error("the library presence check comes before the hand-off library is sourced")
	}
}

// copyLauncher is the launcher and its libraries in a directory of their own, less one library.
func copyLauncher(t *testing.T, without string) string {
	t.Helper()

	dir := t.TempDir()
	src := launcherDir(t)

	for _, name := range []string{"lib", "claude-yolo"} {
		if out, err := exec.CommandContext(t.Context(), "cp", "-r", filepath.Join(src, name), filepath.Join(dir, name)).CombinedOutput(); err != nil {
			t.Fatalf("copying %s: %v: %s", name, err, out)
		}
	}

	if err := os.Remove(filepath.Join(dir, "lib", without)); err != nil {
		t.Fatal(err)
	}

	return dir
}

// A new session's outer launcher has exec'd tmux, so its EXIT trap is gone; the inner one must take
// (and delete) the file even when it then fails: a library is missing here, and common.bash, which
// runs before the library check, can fail first (no container engine).
func TestTheRealLauncherTakesTheFileBeforeAnythingThatCanEndIt(t *testing.T) {
	t.Parallel()

	w := newHandoffWorld(t)
	launcher := filepath.Join(copyLauncher(t, "agent-bus-seats.bash"), "claude-yolo")

	run := func(file string) bashResult {
		return w.bashIn("exec bash \"$1\" --version\n",
			w.environ("XDG_RUNTIME_DIR="+w.runtime, "CCY_GH_TOKEN_HANDOFF="+file), launcher)
	}

	good := run(w.handoff("RealLn", 0o700, 0o600))
	if good.code != 1 {
		t.Errorf("the launcher exits %d, want 1 (a library is missing)", good.code)
	}

	if left := w.leftInRuntime(); len(left) != 0 {
		t.Errorf("the hand-off file was not taken first: %v left", left)
	}

	refused := w.handoff("RealNo", 0o700, 0o644)
	got := run(refused)

	if got.code != 1 {
		t.Errorf("a refused hand-off exits %d, want 1", got.code)
	}

	first := strings.SplitN(got.stderr+got.stdout, "\n", 2)[0]
	if !strings.HasPrefix(first, "ERROR: CCY_GH_TOKEN_HANDOFF="+refused) {
		t.Errorf("the first thing the launcher says is not the refusal: %q", first)
	}
}

// --debug logs everything the launcher traces, so the log holds no token, and only its owner can
// read it. The launcher's own two lines that start the debug log run as it runs them, then set -x
// over the hand-off (any token shape) and lines shaped like the launcher's other token lines.
const handoffDebugDriver = `source "$1/lib/token-handoff.bash" || exit 1
umask 022
TMPDIR=$2
source "$3"
printf '%s\n' "$DEBUG_LOG" >"$2/name"
GH_TOKEN=$4
GH_SHAPED=$5
CLAUDE_OAUTH_TOKEN=$6
set -x
ccy_token_handoff_give && ccy_token_handoff_take
[ -n "${GH_TOKEN:+set}" ]
CLAUDE_CODE_OAUTH_TOKEN="$CLAUDE_OAUTH_TOKEN" GH_TOKEN="$GH_SHAPED" true
set +x
echo "DEBUG-DRIVER-END"
`

func TestTheDebugLogHoldsNoTokenAndOnlyItsOwnerCanReadIt(t *testing.T) {
	t.Parallel()

	w := newHandoffWorld(t)
	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	logStart := regexp.MustCompile(`^ *(DEBUG_LOG=|exec > >\(tee)`)

	setup := launcherLines(launcher, logStart.MatchString)
	if len(setup) != 2 {
		t.Fatalf("the launcher starts its debug log in %d lines, want 2", len(setup))
	}

	setupFile := filepath.Join(w.scratch, "debug-setup.bash")
	if err := rootfs.WriteFile(setupFile, []byte(strings.Join(setup, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	debugTmp := filepath.Join(w.scratch, "debug-tmp")
	if err := os.MkdirAll(debugTmp, 0o700); err != nil {
		t.Fatal(err)
	}

	ghShaped := "gh" + "o_" + strings.Repeat("Q", 36)
	claudeShaped := "sk-" + "ant-oat01-" + strings.Repeat("R", 40)

	got := w.bashIn(handoffDebugDriver, w.environ("XDG_RUNTIME_DIR="+w.runtime),
		w.lib, debugTmp, setupFile, w.token, ghShaped, claudeShaped)
	if got.code != 0 {
		t.Fatalf("the driver exits %d: %q", got.code, got.stderr)
	}

	name, err := rootfs.ReadFile(filepath.Join(debugTmp, "name"))
	if err != nil {
		t.Fatal(err)
	}

	logPath := strings.TrimSpace(string(name))

	var log string

	// The log is written by a process the launcher does not wait for.
	for polling := testbound.Polling(); polling(); {
		raw, readErr := rootfs.ReadFile(logPath)
		if readErr == nil && strings.Contains(string(raw), "DEBUG-DRIVER-END") {
			log = string(raw)

			break
		}

		time.Sleep(100 * time.Millisecond)
	}

	if log == "" {
		t.Fatalf("the debug log %s never held the end of the run", logPath)
	}

	if !strings.Contains(log, "ccy_token_handoff_take") {
		t.Error("the log did not trace the hand-off")
	}

	for what, secret := range map[string]string{"hand-off token": w.token, "GitHub-shaped token": ghShaped, "Claude-shaped token": claudeShaped} {
		if strings.Contains(log, secret) {
			t.Errorf("the debug log holds the %s", what)
		}
	}

	info, err := rootfs.Stat(logPath)
	if err != nil {
		t.Fatal(err)
	}

	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("the debug log is mode %o, want 600", mode)
	}
}

// The custom-Dockerfile modes run before insulation and end in exec, which gives the new launcher
// only what is exported: each exec must set the token in its own environment, and what they
// re-run is the program that started this launch, never a fixed name.
func TestTheCustomDockerfileModesReRunTheLauncherWithTheToken(t *testing.T) {
	t.Parallel()

	dockerfileCustom := fileText(t, filepath.Join(launcherDir(t), "lib", "dockerfile-custom.bash"))

	if got := strings.Count(dockerfileCustom, `exec "$script_path"`); got != 4 {
		t.Errorf("dockerfile-custom.bash re-runs the launcher by exec %d times, want 4", got)
	}

	if got := strings.Count(dockerfileCustom, `GH_TOKEN="${GH_TOKEN:-}" exec "$script_path"`); got != 4 {
		t.Errorf("%d of those execs are given the caller's GH_TOKEN, want 4", got)
	}

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	if got := strings.Count(launcher, `"$CCY_LAUNCHER_PATH" "ccy"`); got != 2 {
		t.Errorf("the launcher gives both modes %d times the launch's own program, want 2", got)
	}

	if got := strings.Count(launcher, `exec "$CCY_LAUNCHER_PATH" "${choice_args[@]}" "${relaunch_args[@]}"`); got != 1 {
		t.Errorf("the restart relaunches the launch's own program %d times, want 1", got)
	}

	const fixed = `"$SCRIPT_DIR/claude-yolo"`

	question := regexp.MustCompile(`"\$SCRIPT_DIR/claude-yolo" --[a-z0-9-]+( |$)`)
	selfGuard := `[ "$SCRIPT_DIR/claude-yolo" -ef "${BASH_SOURCE[0]}" ]`

	named := launcherLines(launcher, func(line string) bool {
		return strings.Contains(line, fixed) && !question.MatchString(line) && !strings.Contains(line, selfGuard)
	})
	if len(named) != 0 {
		t.Errorf("the launcher names the front by a fixed name outside its questions: %q", named)
	}

	if got := strings.Count(launcher, selfGuard); got != 2 {
		t.Errorf("the launcher refuses to be its own front %d times, want 2", got)
	}

	for _, flag := range []string{"--read-launch-config ", "--check-network ", "--claude-versions "} {
		if got := strings.Count(launcher, fixed+" "+flag); got != 1 {
			t.Errorf("the front is asked %q %d times, want once", flag, got)
		}
	}
}

// A prefix on exec reaches the program bash runs, with the variable unexported: what the four
// execs above rely on.
func TestAPrefixOnExecReachesTheProgramWithTheVariableUnexported(t *testing.T) {
	t.Parallel()

	w := newHandoffWorld(t)

	script := "export -n GH_TOKEN\nGH_TOKEN=\"${GH_TOKEN:-}\" exec bash -c 'printf %s \"${GH_TOKEN-unset}\"'\n"

	got := w.bashIn(script, w.environ("GH_TOKEN="+w.token))
	if got.code != 0 || got.stdout != w.token {
		t.Fatalf("the program holds %q (exit %d), want the token", got.stdout, got.code)
	}
}
