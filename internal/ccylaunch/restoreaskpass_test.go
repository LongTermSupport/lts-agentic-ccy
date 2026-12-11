package ccylaunch

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports scripts/test-ccy-restore-askpass.bash: how a session restored after a reboot on a headless
// server unlocks its passphrase-protected SSH key with nobody at the keyboard. The real ssh-keygen,
// ssh-agent and ssh-add are used with a throwaway encrypted key, so the askpass protocol is
// OpenSSH's own; a recording shim in front of ssh-add sees its argv and environment, then runs the
// real one. The restore itself, through the Go binary, is covered in internal/sessions.

// askDriver runs one case in a fresh shell holding the real libraries.
const askDriver = `set -uo pipefail
source "$LIB_DIR/common-pure.bash"
source "$LIB_DIR/session-registry.bash"
source "$LIB_DIR/ssh-handling.bash"
command_exists() { command -v "$1" >/dev/null; }
case_name="$1"
shift
case "$case_name" in
probe-unlock)
    RESTORE_SSH_PASSPHRASE_FILE="${TEST_RESTORE_FILE:-}"
    SSH_KEYS=("$@")
    _probe_unlock_keys ccy
    rc=$?
    if [ -n "$CCY_PROBE_AGENT_SOCK" ]; then
        SSH_AUTH_SOCK="$CCY_PROBE_AGENT_SOCK" "$REAL_SSH_ADD" -l >"$AGENT_LIST" 2>&1
    fi
    _probe_agent_stop >/dev/null
    exit "$rc"
    ;;
probe-killed)
    RESTORE_SSH_PASSPHRASE_FILE="${TEST_RESTORE_FILE:-}"
    SSH_KEYS=("$@")
    if [ "${PROBE_GUARD:-1}" = 1 ]; then
        trap _probe_agent_stop EXIT
    else
        trap 'printf "%s\n" "$CCY_PROBE_AGENT_PID" >"$AGENT_LIST"' EXIT
    fi
    _probe_unlock_keys ccy
    echo "the probe returned: the kill did not land"
    ;;
add-key-interactive)
    _probe_agent_add_key "$1"
    ;;
stage)
    ccy_restore_askpass_stage "$1"
    ;;
container)
    SSH_RUN_OPTS=(-e EARLIER=1)
    ccy_restore_askpass_container "$1" || exit 1
    printf 'DIR=%s\n' "$CCY_RESTORE_ASKPASS_DIR"
    printf 'OPT=%s\n' "${SSH_RUN_OPTS[@]}"
    printf 'CHILD=%s\n' "$(bash -c 'printf %s "${CCY_RESTORE_ASKPASS_DIR-unset}"')"
    ;;
take)
    ccy_restore_passphrase_take "$1" || exit 1
    printf 'FILE=%s|ENV=%s\n' "$RESTORE_SSH_PASSPHRASE_FILE" "${CCY_RESTORE_SSH_PASSPHRASE_FILE:-unset}"
    ;;
entry)
    source "$EP_DEFS"
    eval "$(ssh-agent -s)" >/dev/null
    trap 'kill "$SSH_AGENT_PID"' EXIT
    step="$1"
    shift
    "restore_askpass_$step" "$@"
    printf 'LEFT=%s|%s|%s\n' "${SSH_ASKPASS:-unset}" "${SSH_ASKPASS_REQUIRE:-unset}" "${CCY_RESTORE_PP_FILE:-unset}"
    ;;
*)
    echo "driver: unknown case $case_name" >&2
    exit 98
    ;;
esac
`

const askShim = `#!/usr/bin/env bash
printf 'argv=%s|SSH_ASKPASS=%s|SSH_ASKPASS_REQUIRE=%s|SOCK=%s\n' "$*" "${SSH_ASKPASS:-unset}" \
    "${SSH_ASKPASS_REQUIRE:-unset}" "${SSH_AUTH_SOCK:-unset}" >>"$SHIM_LOG"
if [ -n "${SHIM_RECORD_ONLY:-}" ]; then exit 0; fi
if [ -n "${SHIM_KILL_PARENT:-}" ]; then
    kill "-$SHIM_KILL_PARENT" "$PPID"
    exit 1
fi
exec "$REAL_SSH_ADD" "$@"
`

// askRun starts the driver under a timeout with stdin closed (a prompt loop shows up as a timeout,
// not as a hung suite) and its output in a file.
const askRun = `out=$1
shift
timeout 30 bash "$@" </dev/null >"$out" 2>&1
`

type askWorld struct {
	*handoffWorld
	phrase, ppFile, fixture, other string
	bin, shimLog, agentList        string
	runtime, driver, out, realAdd  string
}

func newAskWorld(t *testing.T) *askWorld {
	t.Helper()

	for _, tool := range []string{"ssh-keygen", "ssh-agent", "ssh-add", "timeout"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed; this suite drives the real OpenSSH tools", tool)
		}
	}

	realAdd, err := exec.LookPath("ssh-add")
	if err != nil {
		t.Fatal(err)
	}

	a := &askWorld{handoffWorld: newHandoffWorld(t), realAdd: realAdd}
	a.phrase = "fixture pass'phrase " + strconv.Itoa(os.Getpid())
	a.bin = filepath.Join(a.scratch, "askbin")
	a.runtime = filepath.Join(a.scratch, "askruntime")
	a.shimLog, a.agentList = filepath.Join(a.scratch, "shim.log"), filepath.Join(a.scratch, "agent.list")
	a.driver, a.out = filepath.Join(a.scratch, "driver.bash"), filepath.Join(a.scratch, "out")
	a.ppFile = filepath.Join(a.scratch, "restore-ssh-passphrase")
	keys := filepath.Join(a.scratch, "askkeys")

	for _, d := range []string{a.bin, a.runtime, keys} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	a.fixture, a.other = filepath.Join(keys, "github_fixture"), filepath.Join(keys, "github_other")

	for key, pair := range map[string][2]string{a.fixture: {a.phrase, "restore-fixture"}, a.other: {"a different passphrase", "other-fixture"}} {
		if out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", pair[0], "-C", pair[1], "-f", key).CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen: %v: %s", err, out)
		}
	}

	for path, body := range map[string]string{
		a.ppFile: a.phrase, a.driver: askDriver, filepath.Join(a.bin, "ssh-add"): askShim,
	} {
		if err := rootfs.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := rootfs.Chmod(filepath.Join(a.bin, "ssh-add"), 0o755); err != nil {
		t.Fatal(err)
	}

	return a
}

// drive runs one driver case and returns its status and everything it printed; the shim's log and
// the agent listing start empty.
func (a *askWorld) drive(extra []string, args ...string) (int, string) {
	a.t.Helper()

	for _, f := range []string{a.shimLog, a.agentList} {
		if err := rootfs.WriteFile(f, nil, 0o600); err != nil {
			a.t.Fatal(err)
		}
	}

	drop := map[string]bool{
		"SSH_ASKPASS": true, "SSH_ASKPASS_REQUIRE": true, "CCY_RESTORE_PP_FILE": true, "DISPLAY": true,
		"CCY_RESTORE_SSH_PASSPHRASE_FILE": true, "TEST_RESTORE_FILE": true, "PATH": true,
	}

	var env []string

	for _, pair := range a.environ() {
		if !drop[strings.SplitN(pair, "=", 2)[0]] {
			env = append(env, pair)
		}
	}

	env = append(env, "PATH="+a.bin+":"+os.Getenv("PATH"), "LIB_DIR="+filepath.Join(a.lib, "lib"),
		"REAL_SSH_ADD="+a.realAdd, "SHIM_LOG="+a.shimLog, "AGENT_LIST="+a.agentList, "XDG_RUNTIME_DIR="+a.runtime)

	got := a.bashIn(askRun, append(env, extra...), append([]string{a.out, a.driver}, args...)...)
	if got.code == 125 || got.code == 126 || got.code == 127 {
		a.t.Fatalf("the driver did not start: %d %q", got.code, got.stderr)
	}

	return got.code, fileText(a.t, a.out)
}

func (a *askWorld) staged() int {
	a.t.Helper()

	entries, err := os.ReadDir(a.runtime)
	if err != nil {
		a.t.Fatal(err)
	}

	n := 0

	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "ccy-askpass.") {
			n++
		}
	}

	return n
}

func (a *askWorld) leaks(texts ...string) bool {
	for _, s := range texts {
		if strings.Contains(s, a.phrase) {
			return true
		}
	}

	return false
}

func (a *askWorld) mode(path string) os.FileMode {
	a.t.Helper()

	info, err := rootfs.Stat(path)
	if err != nil {
		a.t.Fatal(err)
	}

	return info.Mode().Perm()
}

// askHelper runs the staged helper with one prompt and says what it printed and how it ended.
func (a *askWorld) askHelper(helper, prompt, ppFile string) (string, string, int) {
	a.t.Helper()

	cmd := exec.CommandContext(a.t.Context(), helper, prompt)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}

	if ppFile != "" {
		cmd.Env = append(cmd.Env, "CCY_RESTORE_PP_FILE="+ppFile)
	}

	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	code := 0

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			a.t.Fatal(err)
		}

		code = exit.ExitCode()
	}

	return stdout.String(), stderr.String(), code
}

func TestTheRestoreAskpassHelperAnswersTheFirstQuestionAndNothingElse(t *testing.T) {
	a := newAskWorld(t)

	rc, out := a.drive(nil, "stage", a.ppFile)
	stage := strings.TrimSpace(out)

	if rc != 0 || !strings.HasPrefix(stage, a.runtime+string(filepath.Separator)) {
		t.Fatalf("staging: rc %d, stage %q", rc, out)
	}

	for path, want := range map[string]os.FileMode{stage: 0o700, filepath.Join(stage, "pp"): 0o600, filepath.Join(stage, "askpass"): 0o700} {
		if got := a.mode(path); got != want {
			t.Errorf("%s has mode %o, want %o", path, got, want)
		}
	}

	helper, pp := filepath.Join(stage, "askpass"), filepath.Join(stage, "pp")

	if a.leaks(fileText(t, helper)) {
		t.Error("the helper's own text holds the passphrase")
	}

	if stdout, stderr, code := a.askHelper(helper, "Enter passphrase for /root/.ssh/key_0: ", pp); stdout != a.phrase || stderr != "" || code != 0 {
		t.Errorf("a first question: %q %q %d", stdout, stderr, code)
	}

	for _, prompt := range []string{
		"Bad passphrase, try again for /root/.ssh/key_0: ",
		"Are you sure you want to continue connecting (yes/no)? ",
	} {
		stdout, stderr, code := a.askHelper(helper, prompt, pp)
		if code != 1 || stdout != "" || stderr == "" || a.leaks(stderr) {
			t.Errorf("%q: stdout %q stderr %q code %d; want a refusal that says why and holds no passphrase", prompt, stdout, stderr, code)
		}
	}

	if stdout, stderr, code := a.askHelper(helper, "Enter passphrase for k: ", ""); code == 0 || stdout != "" {
		t.Errorf("with no passphrase file named it answered %q (code %d, stderr %q)", stdout, code, stderr)
	}
}

func TestARestoredLaunchUnlocksTheProbeAgentThroughAskpass(t *testing.T) {
	a := newAskWorld(t)
	restore := []string{"TEST_RESTORE_FILE=" + a.ppFile}

	rc, out := a.drive(restore, "probe-unlock", a.fixture)
	if rc != 0 || !strings.Contains(fileText(t, a.agentList), "restore-fixture") {
		t.Fatalf("the key did not unlock unattended: rc %d, agent %q, out %q", rc, fileText(t, a.agentList), out)
	}

	shim := fileText(t, a.shimLog)
	if strings.Count(shim, "SSH_ASKPASS_REQUIRE=force") != 1 || a.leaks(shim, out) || a.staged() != 0 {
		t.Errorf("askpass forced once, no passphrase anywhere, no copy left (%d): shim %q out %q", a.staged(), shim, out)
	}

	rc, out = a.drive(restore, "probe-unlock", a.fixture, a.other)
	if rc != 1 || !strings.Contains(out, "github_other") || a.leaks(out) || a.staged() != 0 {
		t.Errorf("a key the passphrase does not open: rc %d, staged %d, out %q", rc, a.staged(), out)
	}

	gone := filepath.Join(a.scratch, "no-such-file")

	rc, out = a.drive([]string{"TEST_RESTORE_FILE=" + gone}, "probe-unlock", a.fixture)
	if rc != 1 || !strings.Contains(out, gone) || fileText(t, a.shimLog) != "" {
		t.Errorf("a passphrase file gone by launch time: rc %d, shim %q, out %q", rc, fileText(t, a.shimLog), out)
	}
}

// A kill lands inside ssh-add and skips the probe's own RETURN trap, so the launcher's guard must
// clean up; the unguarded run shows the hazard is real and this check can see it.
func TestAKilledProbeLeavesNoPassphraseCopyAndNoUnlockedAgent(t *testing.T) {
	a := newAskWorld(t)

	a.drive([]string{"TEST_RESTORE_FILE=" + a.ppFile, "SHIM_KILL_PARENT=TERM", "PROBE_GUARD=0"}, "probe-killed", a.fixture)

	if a.staged() != 1 {
		t.Fatalf("unguarded, a killed probe leaves %d passphrase copies, want 1", a.staged())
	}

	pid, err := strconv.Atoi(strings.TrimSpace(fileText(t, a.agentList)))
	if err != nil {
		t.Fatalf("no agent pid recorded: %v", err)
	}

	if err := syscall.Kill(pid, 0); err != nil {
		t.Errorf("the unguarded probe agent %d is not running: %v", pid, err)
	}

	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		t.Errorf("stopping the leftover agent: %v", err)
	}

	entries, err := os.ReadDir(a.runtime)
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(a.runtime, e.Name())); err != nil {
			t.Fatal(err)
		}
	}

	for _, sig := range []string{"TERM", "HUP"} {
		code, out := a.drive([]string{"TEST_RESTORE_FILE=" + a.ppFile, "SHIM_KILL_PARENT=" + sig}, "probe-killed", a.fixture)
		sock := regexp.MustCompile(`\|SOCK=(.*)`).FindStringSubmatch(fileText(t, a.shimLog))

		if strings.Contains(out, "the kill did not land") || a.staged() != 0 || sock == nil {
			t.Errorf("SIG%s: launcher survived or left a copy (%d), sock %v, rc %d, out %q", sig, a.staged(), sock, code, out)

			continue
		}

		if _, err := os.Stat(sock[1]); err == nil {
			t.Errorf("SIG%s: the probe agent's socket %s is still there", sig, sock[1])
		}
	}
}

func TestAnOrdinaryLaunchNeverUsesAskpass(t *testing.T) {
	a := newAskWorld(t)

	a.drive([]string{"SHIM_RECORD_ONLY=1"}, "add-key-interactive", a.fixture)

	shim := fileText(t, a.shimLog)
	if strings.Count(shim, "SSH_ASKPASS=unset|") != 1 || strings.Count(shim, "SSH_ASKPASS_REQUIRE=unset") != 1 {
		t.Errorf("ssh-add saw askpass on an ordinary launch: %q", shim)
	}

	rc, out := a.drive(nil, "probe-unlock", a.fixture)
	if rc != 0 || fileText(t, a.shimLog) != "" || a.staged() != 0 {
		t.Errorf("without a terminal an ordinary launch unlocks nothing: rc %d, shim %q, staged %d, out %q", rc, fileText(t, a.shimLog), a.staged(), out)
	}
}

func TestTheLauncherTakesThePassphraseFileOnlyFromARestore(t *testing.T) {
	a := newAskWorld(t)
	file := "CCY_RESTORE_SSH_PASSPHRASE_FILE=" + a.ppFile
	gone := filepath.Join(a.scratch, "no-such-file")
	empty := filepath.Join(a.scratch, "empty-pp")

	if err := rootfs.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name    string
		env     []string
		restore string
		rc      int
		says    string
	}{
		{"an ordinary launch with nothing set takes no askpass", nil, "false", 0, "FILE=|ENV=unset"},
		{"the file named on a launch that is not a restore is refused", []string{file}, "false", 1, ""},
		{"a restore takes it and removes it from the environment", []string{file}, "true", 0, "FILE=" + a.ppFile + "|ENV=unset"},
		{"a restore whose file is missing fails and names it", []string{"CCY_RESTORE_SSH_PASSPHRASE_FILE=" + gone}, "true", 1, "is missing: " + gone},
		{"an empty file is refused", []string{"CCY_RESTORE_SSH_PASSPHRASE_FILE=" + empty}, "true", 1, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			a.t = t

			rc, out := a.drive(c.env, "take", c.restore)
			if rc != c.rc || !strings.Contains(out, c.says) {
				t.Errorf("rc %d, want %d; says %q, want %q", rc, c.rc, out, c.says)
			}
		})
	}

	t.Run("a file others can read is refused", func(t *testing.T) {
		a.t = t

		if err := rootfs.Chmod(a.ppFile, 0o644); err != nil {
			t.Fatal(err)
		}

		rc, out := a.drive([]string{file}, "take", "true")
		if rc != 1 || !strings.Contains(out, "mode 644") {
			t.Errorf("rc %d, out %q", rc, out)
		}
	})
}

func TestTheContainerIsGivenTheHelperAndNoAskpassVariable(t *testing.T) {
	a := newAskWorld(t)

	rc, out := a.drive(nil, "container", a.ppFile)
	if rc != 0 {
		t.Fatalf("staging the container's askpass: rc %d, out %q", rc, out)
	}

	dir := regexp.MustCompile(`(?m)^DIR=(.*)$`).FindStringSubmatch(out)
	if dir == nil {
		t.Fatalf("no stage directory in %q", out)
	}

	opts := strings.Join(regexp.MustCompile(`(?m)^OPT=(.*)$`).FindAllString(out, -1), " ")
	opts = strings.ReplaceAll(opts, "OPT=", "")

	if !strings.Contains(opts, "-v "+dir[1]+":/run/ccy/restore-askpass") {
		t.Errorf("the stage is not mounted where the entrypoint looks: %q", opts)
	}

	if regexp.MustCompile(`-e (SSH_ASKPASS|SSH_ASKPASS_REQUIRE|CCY_RESTORE_PP_FILE)=`).MatchString(opts) {
		t.Errorf("an askpass variable is in the container's configuration: %q", opts)
	}

	if !strings.Contains(opts, "-e EARLIER=1 -v") || a.leaks(opts) || !strings.Contains(out, "CHILD=unset") {
		t.Errorf("earlier options lost, passphrase in argv, or the stage path exported: %q", out)
	}

	if !strings.Contains(fileText(t, filepath.Join(a.lib, "entrypoint.sh")), "\nRESTORE_ASKPASS_MOUNT=/run/ccy/restore-askpass\n") {
		t.Error("the entrypoint looks for the stage somewhere the launcher does not mount it")
	}
}

// entrypointFunctions is the entrypoint's two askpass steps, cut out as written.
func entrypointFunctions(t *testing.T, path string) string {
	t.Helper()

	var defs []string

	text := fileText(t, path)

	for _, name := range []string{"restore_askpass_ssh_add", "restore_askpass_finish"} {
		m := regexp.MustCompile(`(?ms)^` + name + `\(\) \{.*?^\}$`).FindString(text)
		if m == "" {
			t.Fatalf("entrypoint.sh does not define %s", name)
		}

		defs = append(defs, m)
	}

	return strings.Join(defs, "\n")
}

func TestTheEntrypointUnlocksThroughTheStageThenRemovesIt(t *testing.T) {
	a := newAskWorld(t)
	defs := filepath.Join(a.scratch, "ep-defs.bash")

	if err := rootfs.WriteFile(defs, []byte(entrypointFunctions(t, filepath.Join(a.lib, "entrypoint.sh"))), 0o600); err != nil {
		t.Fatal(err)
	}

	env := []string{"EP_DEFS=" + defs}

	rc, out := a.drive(nil, "container", a.ppFile)
	staged := regexp.MustCompile(`(?m)^DIR=(.*)$`).FindStringSubmatch(out)

	if rc != 0 || staged == nil {
		t.Fatalf("no stage to unlock through: rc %d, out %q", rc, out)
	}

	stage := staged[1]

	rc, out = a.drive(env, "entry", "ssh_add", stage, a.fixture)
	shim := fileText(t, a.shimLog)

	if rc != 0 || strings.Count(shim, "SSH_ASKPASS="+stage+"/askpass|SSH_ASKPASS_REQUIRE=force") != 1 ||
		!strings.Contains(out, "LEFT=unset|unset|unset") || a.leaks(out) {
		t.Errorf("the container's ssh-add: rc %d, shim %q, out %q", rc, shim, out)
	}

	a.drive(append(env, "SHIM_RECORD_ONLY=1"), "entry", "ssh_add", filepath.Join(a.scratch, "no-stage"), a.fixture)

	if !strings.Contains(fileText(t, a.shimLog), "SSH_ASKPASS=unset|SSH_ASKPASS_REQUIRE=unset|") {
		t.Errorf("an ordinary container start's ssh-add used askpass: %q", fileText(t, a.shimLog))
	}

	if rc, out := a.drive(env, "entry", "finish", stage); rc != 0 {
		t.Fatalf("finishing: rc %d, out %q", rc, out)
	}

	for _, name := range []string{"pp", "askpass"} {
		if _, err := os.Stat(filepath.Join(stage, name)); err == nil {
			t.Errorf("%s is still in the stage after finishing", name)
		}
	}

	if rc, out := a.drive(env, "entry", "finish", filepath.Join(a.scratch, "no-stage")); rc != 0 {
		t.Errorf("an ordinary container start must pass through finishing: rc %d, out %q", rc, out)
	}
}

// lineIndex is the 1-based line of the first line equal to want, or 0.
func lineIndex(lines []string, want string) int {
	for i, l := range lines {
		if l == want {
			return i + 1
		}
	}

	return 0
}

func TestEachPieceIsCalledWhereTheProductionPathRuns(t *testing.T) {
	a := newAskWorld(t)
	launcher := strings.Split(fileText(t, filepath.Join(a.lib, "claude-yolo")), "\n")
	entry := strings.Split(fileText(t, filepath.Join(a.lib, "entrypoint.sh")), "\n")

	add := 0
	fin := lineIndex(entry, `restore_askpass_finish "$RESTORE_ASKPASS_MOUNT"`)
	launch := lineIndex(entry, `exec /usr/local/bin/_ccy-start-claude "$@"`)

	for i, l := range entry {
		if strings.Contains(l, `restore_askpass_ssh_add "$RESTORE_ASKPASS_MOUNT" "$key"`) {
			add = i + 1
		}
	}

	if add == 0 || add >= fin || fin >= launch {
		t.Errorf("the entrypoint adds keys through the stage (%d), finishes (%d) before it execs (%d)", add, fin, launch)
	}

	for _, want := range []string{
		`ccy_restore_passphrase_take "$CCY_UNATTENDED_LAUNCH" || exit 1`,
		`CCY_UNATTENDED_LAUNCH="$SESSION_RESTORE"`,
	} {
		if lineIndex(launcher, want) == 0 {
			t.Errorf("the launcher has no line %q", want)
		}
	}

	if !strings.Contains(strings.Join(launcher, "\n"), `ccy_restore_askpass_container "$RESTORE_SSH_PASSPHRASE_FILE" || exit 1`) {
		t.Error("the launcher never stages the container's askpass on a restore")
	}

	guard := lineIndex(launcher, `trap '_probe_agent_stop; ccy_askpass_passphrase_discard; ccy_agent_filter_stop' EXIT`)
	filter := lineIndex(launcher, `ccy_agent_filter_start || exit 1`)
	probe := lineIndex(launcher, `build_ssh_mounts_and_validate "ccy" || exit 1`)

	if guard == 0 || guard >= filter || filter >= probe {
		t.Errorf("the guard (%d) must precede the one-key agent (%d), which must precede the probe (%d)", guard, filter, probe)
	}

	cleanup := regexp.MustCompile(`(?ms)^cleanup\(\) \{.*?^\}$`).FindString(strings.Join(launcher, "\n"))

	for _, want := range []string{"CCY_RESTORE_ASKPASS_DIR", "\n    _probe_agent_stop\n", "\n    ccy_askpass_passphrase_discard\n", "\n    ccy_agent_filter_stop\n"} {
		if !strings.Contains(cleanup, want) {
			t.Errorf("the launcher's cleanup lacks %q", strings.TrimSpace(want))
		}
	}
}
