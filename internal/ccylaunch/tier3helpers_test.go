package ccylaunch

// Helpers this branch's remaining suites share, kept from the files whose suites main ports under
// its own names.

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
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// restartStandIn is the launcher the handler execs: the front's own questions go to the real front.
const restartStandIn = `#!/usr/bin/env bash
[ "${1:-}" != --checkout-file ] || exec "$HC_FRONT" "$@"
printf '%s\n' "$@" >"$STUB_RECORD"
printf 'deadline=%s\n' "${CCY_RELAUNCH_DEADLINE_EPOCH-unset}" >"$STUB_RECORD.deadline"
printf 'marker=%s passphrase-file=%s stdin-is-null=%s\n' "${CCY_RESTART_RELAUNCH:-unset}" \
    "${CCY_RESTORE_SSH_PASSPHRASE_FILE:-unset}" "$([ -t 0 ] && echo no || echo yes)" >"$STUB_RECORD.env"
printf 'stage=%s oauth=%s gh=%s compose=%s/%s\n' "${CCY_KEY_STAGE_DIR-unset}" \
    "${CLAUDE_CODE_OAUTH_TOKEN-unset}" "${GH_TOKEN-unset}" "${CCY_COMPOSE_WAS_STARTED-unset}" \
    "${CCY_COMPOSE_CMD-unset}" >"$STUB_RECORD.inherit"
`

const restartTeamsStub = `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$STUB_RECORD.teams"
cat
`

const restartUpdateStub = `update_claude_inplace() { echo "$1" >>"$STUB_UPDATES"; return "$STUB_UPDATE_RC"; }
ccy_image_build_locked() { while [ "$1" != -- ]; do shift; done; shift; "$@"; }
cleanup() { echo cleaned >>"$STUB_CLEANUPS"; }
`

const restartDriver = `set -e
for lib in common-pure ssh-handling session-registry restart-request unattended-stop; do
    source "$HC_LIB_DIR/$lib.bash"
done
source "$HC_WORK/handler.bash"
source "$HC_WORK/update-stub.bash"
if [ -n "${HC_BUILDER_FAILS:-}" ]; then
    ccy_restart_relaunch_args() { printf '%s\0' --no-ssh; return 1; }
fi
cd "$HC_PROJ"
SELECTED_TOKEN="$HC_TOKEN"
GITHUB_SSH_443="$HC_443"
NO_NETWORK_MODE="$HC_NO_NETWORK"
AUTO_CONNECT_NETWORK="$HC_NETWORK"
RESTORE_SSH_PASSPHRASE_FILE="$HC_PP_FILE"
SSH_KEYS=()
if [ -n "$HC_KEYS" ]; then
    IFS=: read -r -a SSH_KEYS <<<"$HC_KEYS"
fi
CCY_ORIG_ARGS=("$@")
ccy_handle_restart_exit
echo "returned"
`

type handlerWorld struct {
	*restartWorld
	front, token, lib, launcher string
}

func newHandlerWorld(t *testing.T) *handlerWorld {
	t.Helper()

	w := &handlerWorld{restartWorld: newRestartWorld(t)}
	w.lib = w.restartWorld.lib
	w.launcher = filepath.Join(launcherDir(t), "claude-yolo")

	text := fileText(t, w.launcher)
	fn := regexp.MustCompile(`(?ms)^ccy_handle_restart_exit\(\) \{\n.*?^\}\n`).FindString(text)

	if fn == "" {
		t.Fatal("ccy_handle_restart_exit was not found in the launcher")
	}

	w.token = filepath.Join(w.root, "tokens", "work.2027-01-01.token")

	for path, content := range map[string]string{
		filepath.Join(w.root, "handler.bash"):        fn,
		filepath.Join(w.root, "update-stub.bash"):    restartUpdateStub,
		filepath.Join(w.root, "driver.bash"):         restartDriver,
		filepath.Join(w.root, "stub", "claude-yolo"): restartStandIn,
		filepath.Join(w.root, "bin", "ccy-teams"):    restartTeamsStub,
		w.token: "placeholder\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		mode := os.FileMode(0o600)
		if strings.Contains(path, "/stub/") || strings.Contains(path, "/bin/") {
			mode = 0o755
		}

		if err := rootfs.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}

	w.front = filepath.Join(w.root, "front", "claude-yolo")

	ctx, cancel := context.WithTimeout(t.Context(), allowedBuildTimeout)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-o", w.front, "./cmd/claude-yolo")
	build.Dir = modroot.Dir(t)

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build claude-yolo: %v\n%s", err, raw)
	}

	return w
}

// handlerCase is one run of the handler: the request, the image update's status, how many restarts
// are already in the budget, and the launch state, which defaults to a token, no keys, no network.
type handlerCase struct {
	name    string
	body    string // "-" for no request file
	update  string // the update's exit status
	history int
	args    []string
	env     []string // HC_* overrides, KEY=VALUE
	link    string   // a link placed at the request
	dirLink string   // a link placed at the state directory
}

type handlerResult struct {
	rc, updates int
	exec        bool
	request     string
}

func (r handlerResult) String() string {
	return fmt.Sprintf("rc=%d update=%d exec=%v request=%s", r.rc, r.updates, r.exec, r.request)
}

func (w *handlerWorld) path(name, ext string) string { return filepath.Join(w.root, name+ext) }

func (w *handlerWorld) prepare(c handlerCase, proj, histDir string) {
	w.t.Helper()

	state := filepath.Join(proj, ".claude", "ccy", "state")
	if err := os.MkdirAll(state, 0o750); err != nil {
		w.t.Fatal(err)
	}

	if c.history > 0 {
		if err := os.MkdirAll(histDir, 0o750); err != nil {
			w.t.Fatal(err)
		}

		sum := exec.CommandContext(w.t.Context(), "md5sum")
		sum.Stdin = strings.NewReader(proj)

		raw, err := sum.Output()
		if err != nil {
			w.t.Fatal(err)
		}

		stamps := strings.Repeat(epochNow(w.t)+"\n", c.history)
		if err := rootfs.WriteFile(filepath.Join(histDir, string(raw[:16])), []byte(stamps), 0o600); err != nil {
			w.t.Fatal(err)
		}
	}

	// The marker the next supervisor reads: the handler leaves it where it is.
	if err := rootfs.WriteFile(filepath.Join(state, "restarted.json"), []byte(`{"session_id": "marker"}`), 0o600); err != nil {
		w.t.Fatal(err)
	}

	switch {
	case c.link != "":
		if err := os.Symlink(c.link, filepath.Join(state, "restart-request.json")); err != nil {
			w.t.Fatal(err)
		}
	case c.dirLink != "":
		if err := os.RemoveAll(state); err != nil {
			w.t.Fatal(err)
		}

		if err := os.Symlink(c.dirLink, state); err != nil {
			w.t.Fatal(err)
		}
	case c.body != "-":
		if err := rootfs.WriteFile(filepath.Join(state, "restart-request.json"), []byte(c.body), 0o600); err != nil {
			w.t.Fatal(err)
		}
	}
}

// run drives the handler. Its stdin is closed and the run bounded, so a handler that waited for
// anything fails here instead of hanging the suite.
func (w *handlerWorld) run(c handlerCase, inherited ...string) handlerResult {
	w.t.Helper()

	proj := w.path("proj-"+c.name, "")
	histDir := w.path("history-"+c.name, "")

	for _, kv := range c.env {
		if strings.HasPrefix(kv, "HC_HISTORY_DIR=") {
			histDir = strings.TrimPrefix(kv, "HC_HISTORY_DIR=")
		}
	}

	w.prepare(c, proj, histDir)

	if err := os.MkdirAll(w.path("cfg-"+c.name, ""), 0o750); err != nil {
		w.t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), 60*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", append([]string{filepath.Join(w.root, "driver.bash")}, c.args...)...)
	cmd.Env = append(inheritedEnv(), []string{
		"SCRIPT_DIR=" + filepath.Join(w.root, "stub"), "CCY_LAUNCHER_PATH=" + filepath.Join(w.root, "stub", "claude-yolo"),
		"HC_FRONT=" + w.front, "CONFIG_TEMP=" + w.path("cfg-"+c.name, ""), "VERSION_CHECK_CACHE=" + w.path("cache-"+c.name, ""),
		"IMAGE_NAME=img:tag", "CCY_RESTART_HISTORY_DIR=" + histDir, "PATH=" + filepath.Join(w.root, "bin") + ":" + os.Getenv("PATH"),
		"CCY_SESSION_NAME=ccy-named", "HC_LIB_DIR=" + w.lib, "HC_WORK=" + w.root, "HC_PROJ=" + proj,
		"HC_TOKEN=" + w.token, "HC_KEYS=", "HC_NETWORK=", "HC_443=0", "HC_NO_NETWORK=false", "HC_PP_FILE=", "HC_BUILDER_FAILS=",
		"STUB_RECORD=" + w.path(c.name, ".argv"), "STUB_UPDATES=" + w.path(c.name, ".updates"),
		"STUB_UPDATE_RC=" + c.update, "STUB_CLEANUPS=" + w.path(c.name, ".cleanups"),
	}...)
	cmd.Env = append(cmd.Env, inherited...)
	cmd.Env = append(cmd.Env, c.env...)

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	res := handlerResult{}

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("the handler did not run: %v", err)
		}

		if ctx.Err() != nil {
			w.t.Fatalf("%s: the handler did not end: it waited for something\n%s", c.name, errOut.String())
		}

		res.rc = exit.ExitCode()
	}

	if err := rootfs.WriteFile(w.path(c.name, ".err"), errOut.Bytes(), 0o600); err != nil {
		w.t.Fatal(err)
	}

	if _, err := os.Stat(w.path(c.name, ".updates")); err == nil {
		res.updates = strings.Count(fileText(w.t, w.path(c.name, ".updates")), "\n")
	}

	if _, err := os.Stat(w.path(c.name, ".argv")); err == nil {
		res.exec = true
	}

	res.request = "gone"

	if _, err := os.Lstat(filepath.Join(proj, ".claude", "ccy", "state", "restart-request.json")); err == nil {
		res.request = "present"
	}

	return res
}

func (w *handlerWorld) stderr(name string) string { return fileText(w.t, w.path(name, ".err")) }

func (w *handlerWorld) argv(name string) string {
	return strings.Join(strings.Split(strings.TrimSuffix(fileText(w.t, w.path(name, ".argv")), "\n"), "\n"), "|")
}

// inheritedEnv is the test's environment without any restart or agent state of its own.
func inheritedEnv() []string {
	var env []string

	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "CCY_") && !strings.HasPrefix(kv, "SSH_AUTH_SOCK=") {
			env = append(env, kv)
		}
	}

	return env
}

func goodRequest(t *testing.T) string {
	t.Helper()

	return `{"session_id": "` + restartSID + `", "reason": "max age", "requested_at": ` + epochNow(t) + `}`
}

// epochNow is the host's clock in seconds, asked of date as the launcher asks it: the budget and the
// request's freshness are judged against that clock.
func epochNow(t *testing.T) string {
	t.Helper()

	out, err := exec.CommandContext(t.Context(), "date", "+%s").Output()
	if err != nil {
		t.Fatalf("date: %v", err)
	}

	return strings.TrimSpace(string(out))
}

func wantResult(t *testing.T, what string, got handlerResult, want string) {
	t.Helper()

	if got.String() != want {
		t.Errorf("%s: %s, want %s", what, got, want)
	}
}

// onlyFile is the name of the single file in a directory of the world.
func (w *handlerWorld) onlyFile(dir string) string {
	w.t.Helper()

	entries, err := os.ReadDir(filepath.Join(w.root, dir))
	if err != nil || len(entries) != 1 {
		w.t.Fatalf("%s holds %d entries (%v), want one", dir, len(entries), err)
	}

	return entries[0].Name()
}

// fakeAgentBusSeats: `seat check` prints its list back, `seat take` records its argv and makes
// each seat's directory, as the real one does.
const fakeAgentBusSeats = `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_WORK/agent-bus.calls"
case "$1 $2" in
    "seat check") [ -z "${FAKE_CHECK_RC:-}" ] || exit "$FAKE_CHECK_RC"; [ -n "$3" ] || exit 64; printf '%s\n' "$3" ;;
    "seat take")
        [ -z "${FAKE_TAKE_RC:-}" ] || exit "$FAKE_TAKE_RC"
        IFS=, read -ra refs <<<"$3"
        for ref in "${refs[@]}"; do
            mkdir -p ".claude/ccy/pingbus/seats/${ref#*@}/${ref%@*}"
            printf 'CHANGED\tseat %s\n' "$ref"
        done
        ;;
    *) exit 64 ;;
esac
`

// fakeCcyTeams: choose-teams prints the chosen file (exit FAKE_CHOOSE_RC); describe-seats prints a
// block for the list; internal seat-check and seat-take are agent-bus's, as the real verbs are.
const fakeCcyTeams = `#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_WORK/ccy-teams.calls"
case "$1 $2" in
    "choose-teams "*) cat "$FAKE_WORK/chosen"; exit "${FAKE_CHOOSE_RC:-0}" ;;
    "describe-seats --block") [ -z "${FAKE_BLOCK_RC:-}" ] || exit "$FAKE_BLOCK_RC"; printf 'This session is on teams: %s\n' "$3" ;;
    "internal seat-check" | "internal seat-take") verb=${2#seat-}; shift 2; exec agent-bus seat "$verb" "$@" ;;
    *) exit 64 ;;
esac
`

type ccWorld struct {
	t         *testing.T
	root, bin string
	lib, deny string
}

type ccRun struct {
	stdout, stderr string
	code           int
}

func newCcWorld(t *testing.T) *ccWorld {
	t.Helper()

	for _, tool := range []string{"git", "bash"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("%s is not installed: %v", tool, err)
		}
	}

	dir := filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-code")
	w := &ccWorld{t: t, root: t.TempDir(), lib: filepath.Join(dir, "cc-teams.bash"), deny: filepath.Join(dir, "cc-teams-settings.json")}
	w.bin = filepath.Join(w.root, "bin")

	fileText(t, w.lib)
	fileText(t, filepath.Join(launcherDir(t), "lib", "common-pure.bash"))

	if err := os.MkdirAll(w.bin, 0o750); err != nil {
		t.Fatal(err)
	}

	for name, text := range map[string]string{"agent-bus": fakeAgentBusSeats, "ccy-teams": fakeCcyTeams} {
		if err := rootfs.WriteFile(filepath.Join(w.bin, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	w.set("chosen", "")
	w.set("ccy-teams.calls", "")
	w.set("agent-bus.calls", "")

	return w
}

func (w *ccWorld) set(name, text string) {
	w.t.Helper()

	if err := rootfs.WriteFile(filepath.Join(w.root, name), []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func (w *ccWorld) text(name string) string {
	w.t.Helper()

	return fileText(w.t, filepath.Join(w.root, name))
}

func (w *ccWorld) lines(name string) []string {
	w.t.Helper()

	text := strings.TrimSuffix(w.text(name), "\n")
	if text == "" {
		return nil
	}

	return strings.Split(text, "\n")
}

// run sources the libraries as cc does, replaces tmux's session name with FAKE_SESSION
// ("" is outside ccy's tmux), and runs the body in dir.
func (w *ccWorld) run(dir string, env []string, body string) ccRun {
	w.t.Helper()

	script := "set -uo pipefail\nsource \"" + filepath.Join(launcherDir(w.t), "lib", "common-pure.bash") + "\"\nsource \"" + w.lib +
		"\"\nCC_TEAMS_CCY_TEAMS=\"" + filepath.Join(w.bin, "ccy-teams") + "\"\n" +
		"ccy_tmux_current_session() { printf '%s\\n' \"${FAKE_SESSION-cc-proj}\"; }\n" + body
	file := filepath.Join(w.root, "driver.bash")

	if err := rootfs.WriteFile(file, []byte(script), 0o600); err != nil {
		w.t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), tokenRunTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", file)
	cmd.Dir = dir
	cmd.Env = append(inherited(), append([]string{"PATH=" + w.bin + ":" + os.Getenv("PATH"), "FAKE_WORK=" + w.root}, env...)...)

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	res := ccRun{}

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("bash did not run: %v", err)
		}

		res.code = exit.ExitCode()
	}

	res.stdout, res.stderr = out.String(), errOut.String()

	return res
}

const splitReport = `rc=$?; printf '%s|%s|%s|%s' "$rc" "$CC_TEAMS_GIVEN|$CC_TEAMS_BUS" "$CC_TEAMS_LIST" "${CC_TEAMS_REST[*]}"`

// runArgs runs cc_teams_split_args with these arguments and returns its report.
func (w *ccWorld) runArgs(args []string, env ...string) string {
	w.t.Helper()

	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = strconv.Quote(a)
	}

	return w.run(w.root, env, "cc_teams_split_args "+strings.Join(quoted, " ")+"\n"+splitReport+"\n").stdout
}

// repoDir makes an empty git repository named name under the world's root.
func (w *ccWorld) repoDir(name string) string {
	w.t.Helper()

	dir := filepath.Join(w.root, name)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		w.t.Fatal(err)
	}

	if raw, err := exec.CommandContext(w.t.Context(), "git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		w.t.Fatalf("git init: %v\n%s", err, raw)
	}

	return dir
}

func (w *ccWorld) privateDir() string {
	w.t.Helper()

	dir := filepath.Join(w.root, "tmp")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		w.t.Fatal(err)
	}

	return dir
}

// runLibIn runs a script file with the libraries named, sourced from the launcher's lib directory.
func runLibIn(t *testing.T, dir string, env []string, libs []string, script string, args ...string) bashResult {
	t.Helper()

	return runLibStdin(t, dir, env, libs, script, "", args...)
}

// runLibStdin is runLibIn with the script's standard input given.
func runLibStdin(t *testing.T, dir string, env []string, libs []string, script, stdin string, args ...string) bashResult {
	t.Helper()

	var src strings.Builder

	for _, l := range libs {
		fileText(t, filepath.Join(launcherDir(t), "lib", l+".bash"))
		src.WriteString(". \"$LIB_DIR/" + l + ".bash\"\n")
	}

	file := filepath.Join(t.TempDir(), "run.bash")
	if err := rootfs.WriteFile(file, []byte(src.String()+script), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), tokenRunTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", append([]string{file}, args...)...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = append(inherited(), append([]string{"LIB_DIR=" + filepath.Join(launcherDir(t), "lib")}, env...)...)

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	res := bashResult{}

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("bash did not run: %v", err)
		}

		res.code = exit.ExitCode()
	}

	res.stdout, res.stderr = out.String(), errOut.String()

	return res
}

var askpassStripped = []string{"SSH_ASKPASS", "SSH_ASKPASS_REQUIRE", "CCY_RESTORE_PP_FILE", "DISPLAY", "CCY_RESTORE_SSH_PASSPHRASE_FILE", "TEST_RESTORE_FILE"}

// inherited is the environment of the test with no askpass in it, whoever runs the test.
func inherited() []string {
	var env []string

	for _, kv := range os.Environ() {
		skip := false

		for _, name := range askpassStripped {
			skip = skip || strings.HasPrefix(kv, name+"=")
		}

		if !skip {
			env = append(env, kv)
		}
	}

	return env
}

type qlWorld struct {
	t                                *testing.T
	root, proj, front, failing, conf string
	out                              string
	block                            string
}

func newQlWorld(t *testing.T) *qlWorld {
	t.Helper()

	w := &qlWorld{t: t, root: t.TempDir()}
	w.proj, w.front, w.failing = filepath.Join(w.root, "proj"), filepath.Join(w.root, "front"), filepath.Join(w.root, "front-fails")
	w.out = filepath.Join(w.root, "out")
	w.conf = filepath.Join(w.proj, ".claude", "ccy", ".last-launch.conf")

	for _, d := range []string{filepath.Join(w.proj, ".claude", "ccy"), w.front, w.failing, w.out, filepath.Join(w.root, "tell-bin")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), allowedBuildTimeout)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-o", filepath.Join(w.front, "claude-yolo"), "./cmd/claude-yolo")
	build.Dir = modroot.Dir(t)

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build claude-yolo: %v\n%s", err, raw)
	}

	// A front that cannot read the file, as for a permissions or read error (which root cannot be
	// given on a regular file).
	failing := "#!/bin/bash\necho \"ccy: cannot read the saved launch configuration " + w.conf + ": permission denied\" >&2\nexit 1\n"
	// A front that records how it was asked, then answers as the real one does.
	spy := "#!/bin/bash\nprintf '%s\\n' \"$*\" >>\"" + filepath.Join(w.root, "front-asked.log") + "\"\nexec \"" + filepath.Join(w.front, "claude-yolo") + "\" \"$@\"\n"
	if err := os.MkdirAll(filepath.Join(w.root, "front-spy"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(w.root, "front-spy", "claude-yolo"), []byte(spy), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(w.failing, "claude-yolo"), []byte(failing), 0o755); err != nil {
		t.Fatal(err)
	}

	tell := "#!/bin/bash\nprintf '%s\\n' \"$*\" >>\"" + filepath.Join(w.root, "tell.log") + "\"\n"
	if err := rootfs.WriteFile(filepath.Join(w.root, "tell-bin", "ccy-teams"), []byte(tell), 0o755); err != nil {
		t.Fatal(err)
	}

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
	fn := regexp.MustCompile(`(?ms)^load_launch_config\(\) \{$.*?^\}\n`).FindString(launcher)
	from, to := strings.Index(launcher, "# Try to load previous launch configuration"), strings.Index(launcher, "# A headless launch never unlocks an SSH key")

	if fn == "" || from < 0 || to < from {
		t.Fatal("the launcher's Quick Launch block was not found")
	}

	w.block = fn + launcher[from:to]
	w.save("personal", "/keys/id_a", "proj_net", "")

	return w
}

// qlSaveText is a format-2 saved file's text, as the launcher writes it.
func qlSaveText(token, keys, network, team string) string {
	return "SAVED_CONFIG_VERSION=2\nSAVED_CCY_VERSION=\"9.9.9\"\nSAVED_CCY_HASH=\"h\"\nLAST_TOKEN=\"" + token + "\"\nLAST_SSH_KEYS=\"" + keys +
		"\"\nLAST_NETWORK=\"" + network + "\"\nLAST_TEAMS=\"" + team + "\"\n"
}

// writeThroughFront pins the content as the launcher's own save does, so a launch nobody attends
// takes it (Plan 00266 K5).
func (w *qlWorld) writeThroughFront(text string) {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), tokenRunTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, filepath.Join(w.front, "claude-yolo"), "--write-launch-config", w.proj)
	cmd.Stdin = strings.NewReader(text)

	if raw, err := cmd.CombinedOutput(); err != nil {
		w.t.Fatalf("the front did not save the launch choices: %v\n%s", err, raw)
	}
}

func (w *qlWorld) save(token, keys, network, team string) {
	w.t.Helper()

	w.writeThroughFront(qlSaveText(token, keys, network, team))
}

// qlRun is what the block did.
type qlRun struct {
	choices, stderr, stdout string
	rc                      int
	prompted                bool
	ran, end, kept, seats   string
	noProjectNet            bool
	netFromConfig           bool
	roles                   string
	recorded                string
}

const qlDriver = `print_error() { printf "ERROR: %s\n" "$*" >&2; }
token_expiry_label() { :; }
read() {
    if [ "$1" = -rp ]; then
        echo PROMPT >>"$OUT/prompt.log"
        [ -n "${QUICK_ANSWER+set}" ] || return 1
        printf -v "$3" "%s" "$QUICK_ANSWER"; return 0
    fi
    builtin read "$@"
}
ccy_launch_teams() { printf "%s\n" "$TEAMS_LIST" >"$OUT/teams-launched.log"; CCY_SEATS="$TEAMS_LIST"; }
ccy_nobody_to_ask() { [ "${QUICK_NOBODY:-false}" = true ]; }
ccy_launch_unattended() { [ "$HEADLESS_MODE" = true ] || ccy_nobody_to_ask || [ "$SESSION_RESTORE" = true ]; }
ccy-teams() {
    if [ "$1" = describe-seats ]; then printf "%s%s%s\n" "$3" "${4:-none}" "${4:+ (worker)}"; return 0; fi
    printf "%s\n" "$*" >>"$OUT/teams-recorded.log"; return "${FAKE_RECORD_RC:-0}"
}
CONFIG_VERSION=2 CCY_VERSION=9.9.9 CCY_HASH=h TOKEN_DIR=/nonexistent CCY_PROMPT_QUICK_LAUNCH="?"
SCRIPT_DIR="$FRONT_DIR"
HEADLESS_MODE="$HEADLESS" SESSION_RESTORE="${QUICK_RESTORE:-false}" NO_SSH_MODE="${QUICK_NO_SSH:-false}" SSH_KEYS=(${QUICK_KEYS:-}) SPECIFIED_TOKEN="${QUICK_TOKEN:-}"
SPECIFIED_NETWORK="${QUICK_NETWORK:-}" NO_NETWORK_MODE="${QUICK_NO_NETWORK:-false}" NETWORK_FROM_CONFIG=false
CREATE_TOKEN_MODE="${QUICK_CREATE_TOKEN:-}" UPDATE_TOKEN_MODE="${QUICK_UPDATE_TOKEN:-}"
TEAMS_GIVEN="${QUICK_TEAMS_GIVEN:-false}" TEAMS_LIST="${QUICK_TEAMS_LIST:-}" CCY_SEATS="" CCY_ORIG_ARGS=(--orig)
CCY_SESSION_NAME="${QUICK_SESSION-ccy-proj-1}" NO_BUS_MODE="${QUICK_NO_BUS:-false}"
. "$BLOCK" >"$OUT/stdout.txt"
printf "%s|%s" "$TEAMS_LIST" "${CCY_ORIG_ARGS[*]}" >"$OUT/teams-end.txt"
printf "%s" "${quick_kept_team:-}" >"$OUT/teams-kept.txt"
printf "%s" "$CCY_SEATS" >"$OUT/teams-seats.txt"
printf "%s" "${CCY_NO_PROJECT_NETWORK:-false}" >"$OUT/no-project-net.txt"
printf "%s" "$NETWORK_FROM_CONFIG" >"$OUT/net-from-config.txt"
printf "%s" "${quick_roles:-}" >"$OUT/roles.txt"
printf "token=%s keys=%s no_ssh=%s net=%s no_net=%s" "$SPECIFIED_TOKEN" "${SSH_KEYS[*]}" "$NO_SSH_MODE" "$SPECIFIED_NETWORK" "$NO_NETWORK_MODE"
`

// run runs the block in the project; headless is the launch's --headless, env knobs QUICK_*.
func (w *qlWorld) run(headless bool, env ...string) qlRun {
	w.t.Helper()

	for _, f := range []string{"prompt.log", "teams-launched.log", "teams-recorded.log", "stdout.txt"} {
		if err := rootfs.WriteFile(filepath.Join(w.out, f), nil, 0o600); err != nil {
			w.t.Fatal(err)
		}
	}

	blockFile := filepath.Join(w.root, "quick.bash")
	if err := rootfs.WriteFile(blockFile, []byte(w.block), 0o600); err != nil {
		w.t.Fatal(err)
	}

	hl := "false"
	if headless {
		hl = "true"
	}

	front := w.front
	for _, e := range env {
		if e == "FRONT=spy" {
			front = filepath.Join(w.root, "front-spy")
		}

		if e == "FRONT=failing" {
			front = w.failing
		}
	}

	res := runLibIn(w.t, w.proj, append([]string{"OUT=" + w.out, "BLOCK=" + blockFile, "HEADLESS=" + hl, "FRONT_DIR=" + front, "PATH=" + filepath.Join(w.root, "tell-bin") + ":" + os.Getenv("PATH")}, env...),
		[]string{"launch-summary"}, qlDriver)

	read := func(name string) string {
		w.t.Helper()

		b, err := rootfs.ReadFile(filepath.Join(w.out, name))
		if err != nil {
			return ""
		}

		return string(b)
	}

	return qlRun{
		choices: res.stdout, stderr: res.stderr, stdout: read("stdout.txt"), rc: res.code, prompted: strings.TrimSpace(read("prompt.log")) != "",
		ran: strings.TrimSuffix(read("teams-launched.log"), "\n"), end: read("teams-end.txt"), kept: read("teams-kept.txt"), seats: read("teams-seats.txt"),
		noProjectNet: read("no-project-net.txt") == "true", netFromConfig: read("net-from-config.txt") == "true", roles: read("roles.txt"), recorded: strings.Join(strings.Split(strings.TrimSuffix(read("teams-recorded.log"), "\n"), "\n"), "|"),
	}
}

const personalChoices = "token=personal keys=/keys/id_a no_ssh=false net=proj_net no_net=false"
