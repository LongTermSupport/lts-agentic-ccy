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

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// A restored session on a headless server unlocks its passphrase-protected SSH key through
// SSH_ASKPASS, on the restore path only, and every promise that makes that safe fails silently on a
// live machine, so each is driven here with the real OpenSSH tools and a throwaway encrypted key.
// A recording shim in front of ssh-add sees its argv and environment, then runs the real one.

const fixtureWords = "fixture pass'phrase 7"

const sshAddShim = `#!/usr/bin/env bash
printf 'argv=%s|SSH_ASKPASS=%s|SSH_ASKPASS_REQUIRE=%s|SOCK=%s\n' "$*" "${SSH_ASKPASS:-unset}" \
    "${SSH_ASKPASS_REQUIRE:-unset}" "${SSH_AUTH_SOCK:-unset}" >>"$SHIM_LOG"
if [ -n "${SHIM_RECORD_ONLY:-}" ]; then exit 0; fi
if [ -n "${SHIM_KILL_PARENT:-}" ]; then
    kill "-$SHIM_KILL_PARENT" "$PPID"
    exit 1
fi
exec "$REAL_SSH_ADD" "$@"
`

// unlockDriver runs one case in a fresh shell holding the real libraries. TEST_RESTORE_FILE stands
// for what ccy_restore_passphrase_take set at the top of the launch.
const sshAgentShim = `#!/usr/bin/env bash
[ -z "${SHIM_NO_AGENT:-}" ] || exit 1
exec "$REAL_SSH_AGENT" "$@"
`

const unlockDriver = `set -uo pipefail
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
take-refused)
    if ccy_restore_passphrase_take "$1"; then echo "taken"; fi
    printf 'AFTER=%s\n' "$RESTORE_SSH_PASSPHRASE_FILE"
    ;;
*)
    echo "driver: unknown case $case_name" >&2
    exit 98
    ;;
esac
`

// entrypointSteps runs one of the entrypoint's own restore steps, extracted as written.
const entrypointSteps = `set -euo pipefail
source "$EP_DEFS"
step="$1"
shift
"restore_askpass_$step" "$@"
printf 'LEFT=%s|%s|%s\n' "${SSH_ASKPASS:-unset}" "${SSH_ASKPASS_REQUIRE:-unset}" "${CCY_RESTORE_PP_FILE:-unset}"
`

type askpassWorld struct {
	t          *testing.T
	root       string
	keys       string
	ppFile     string
	bin        string
	runtime    string
	out        string
	shimLog    string
	agentList  string
	driver     string
	realSSHAdd string
	realAgent  string
}

func newAskpassWorld(t *testing.T) *askpassWorld {
	t.Helper()

	for _, tool := range []string{"ssh-keygen", "ssh-agent", "ssh-add", "timeout"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("%s is not installed; this test drives the real OpenSSH tools: %v", tool, err)
		}
	}

	lib := filepath.Join(launcherDir(t), "lib")
	for _, f := range []string{"common-pure", "session-registry", "ssh-handling"} {
		fileText(t, filepath.Join(lib, f+".bash"))
	}

	realAdd, err := exec.LookPath("ssh-add")
	if err != nil {
		t.Fatal(err)
	}

	realAgent, err := exec.LookPath("ssh-agent")
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	w := &askpassWorld{
		t: t, root: root, keys: filepath.Join(root, "keys"), ppFile: filepath.Join(root, "restore-ssh-passphrase"),
		bin: filepath.Join(root, "bin"), runtime: filepath.Join(root, "runtime"), out: filepath.Join(root, "out"),
		shimLog: filepath.Join(root, "shim.log"), agentList: filepath.Join(root, "agent.list"),
		driver: filepath.Join(root, "driver.bash"), realSSHAdd: realAdd, realAgent: realAgent,
	}

	for _, d := range []string{w.keys, w.bin, w.runtime} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	w.keygen("github_fixture", fixtureWords, "restore-fixture")
	w.keygen("github_other", "a different passphrase", "other-fixture")

	if err := rootfs.WriteFile(w.ppFile, []byte(fixtureWords), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(w.driver, []byte(unlockDriver), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(w.bin, "ssh-add"), []byte(sshAddShim), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(w.bin, "ssh-agent"), []byte(sshAgentShim), 0o755); err != nil {
		t.Fatal(err)
	}

	return w
}

func (w *askpassWorld) keygen(name, passphrase, comment string) {
	w.t.Helper()

	cmd := exec.CommandContext(w.t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", passphrase, "-C", comment, "-f", filepath.Join(w.keys, name))
	if raw, err := cmd.CombinedOutput(); err != nil {
		w.t.Fatalf("ssh-keygen: %v\n%s", err, raw)
	}
}

func (w *askpassWorld) key(name string) string { return filepath.Join(w.keys, name) }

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

// run runs argv with stdin closed; its stdout and stderr go to the out file. Its exit status is
// returned: -1 where a signal ended it. A run that does not end in time fails the test.
func (w *askpassWorld) run(extra []string, argv ...string) int {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), tokenRunTimeout)
	defer cancel()

	for _, f := range []string{w.shimLog, w.agentList} {
		if err := os.RemoveAll(f); err != nil {
			w.t.Fatal(err)
		}
	}

	if err := rootfs.WriteFile(w.shimLog, nil, 0o600); err != nil {
		w.t.Fatal(err)
	}

	var out bytes.Buffer

	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append(inherited(), "PATH="+w.bin+":"+os.Getenv("PATH"), "LIB_DIR="+filepath.Join(launcherDir(w.t), "lib"),
		"REAL_SSH_ADD="+w.realSSHAdd, "REAL_SSH_AGENT="+w.realAgent, "SHIM_LOG="+w.shimLog, "AGENT_LIST="+w.agentList, "XDG_RUNTIME_DIR="+w.runtime)
	cmd.Env = append(cmd.Env, extra...)
	cmd.Stdout, cmd.Stderr = &out, &out

	code := 0

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("%v did not run: %v", argv, err)
		}

		if ctx.Err() != nil {
			w.t.Fatalf("%v did not end in time (a prompt loop?):\n%s", argv, out.String())
		}

		code = exit.ExitCode()
	}

	if err := rootfs.WriteFile(w.out, out.Bytes(), 0o600); err != nil {
		w.t.Fatal(err)
	}

	return code
}

func (w *askpassWorld) drive(extra []string, args ...string) int {
	w.t.Helper()

	return w.run(extra, append([]string{"timeout", "30", "bash", w.driver}, args...)...)
}

func (w *askpassWorld) output() string { return fileText(w.t, w.out) }

// leaks says whether the passphrase is in any of the files.
func (w *askpassWorld) leaks(paths ...string) bool {
	w.t.Helper()

	for _, p := range paths {
		if strings.Contains(fileText(w.t, p), fixtureWords) {
			return true
		}
	}

	return false
}

// staged lists the transient copies of the passphrase left under the runtime directory.
func (w *askpassWorld) staged() []string {
	w.t.Helper()

	left, err := filepath.Glob(filepath.Join(w.runtime, "ccy-askpass.*"))
	if err != nil {
		w.t.Fatal(err)
	}

	return left
}

func (w *askpassWorld) shimCalls(substr string) int {
	return strings.Count(fileText(w.t, w.shimLog), substr)
}

func permOf(t *testing.T, path string) os.FileMode {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	return info.Mode().Perm()
}

// The askpass helper answers ssh-add's first question with the passphrase, and nothing else.
func TestTheRestoreAskpassHelperAnswersOnlyTheFirstPassphraseQuestion(t *testing.T) {
	w := newAskpassWorld(t)

	if rc := w.drive(nil, "stage", w.ppFile); rc != 0 {
		t.Fatalf("staging exit %d:\n%s", rc, w.output())
	}

	stage := strings.TrimSpace(w.output())
	if !strings.HasPrefix(stage, w.runtime+"/") {
		t.Fatalf("the stage %q is not under XDG_RUNTIME_DIR", stage)
	}

	for path, want := range map[string]os.FileMode{stage: 0o700, filepath.Join(stage, "pp"): 0o600, filepath.Join(stage, "askpass"): 0o700} {
		if got := permOf(t, path); got != want {
			t.Errorf("%s is %o, want %o (owner only)", path, got, want)
		}
	}

	if strings.Contains(fileText(t, filepath.Join(stage, "askpass")), fixtureWords) {
		t.Error("the helper's own text holds the passphrase")
	}

	ask := func(env []string, question string) (string, string, int) {
		cmd := exec.CommandContext(t.Context(), filepath.Join(stage, "askpass"), question)
		cmd.Env = append(inherited(), env...)

		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr

		code := 0

		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatal(err)
			}

			code = exit.ExitCode()
		}

		return stdout.String(), stderr.String(), code
	}

	file := []string{"CCY_RESTORE_PP_FILE=" + filepath.Join(stage, "pp")}

	if out, errText, code := ask(file, "Enter passphrase for /root/.ssh/key_0: "); out != fixtureWords || errText != "" || code != 0 {
		t.Errorf("first question: stdout %q stderr %q exit %d, want exactly the passphrase and nothing on stderr", out, errText, code)
	}

	// A retry means the passphrase was wrong: real ssh-add would ask again for ever.
	out, errText, code := ask(file, "Bad passphrase, try again for /root/.ssh/key_0: ")
	if code != 1 || out != "" || errText == "" || strings.Contains(errText, fixtureWords) {
		t.Errorf("a retry: stdout %q stderr %q exit %d, want refused, explained, with no passphrase", out, errText, code)
	}

	if out, _, code := ask(file, "Are you sure you want to continue connecting (yes/no)? "); out != "" || code != 1 {
		t.Errorf("any other question: stdout %q exit %d, want refused", out, code)
	}

	if out, _, code := ask(nil, "Enter passphrase for k: "); out != "" || code == 0 {
		t.Errorf("with no passphrase file named: stdout %q exit %d, want a failure, never an empty answer", out, code)
	}
}

// The restore path unlocks the probe agent through askpass, unattended, and the passphrase reaches
// ssh-add and nothing else.
func TestARestoreUnlocksTheProbeAgentThroughAskpassUnattended(t *testing.T) {
	w := newAskpassWorld(t)
	restore := []string{"TEST_RESTORE_FILE=" + w.ppFile}

	if rc := w.drive(restore, "probe-unlock", w.key("github_fixture")); rc != 0 {
		t.Fatalf("the key does not unlock with stdin closed and no terminal: exit %d\n%s", rc, w.output())
	}

	if !strings.Contains(fileText(t, w.agentList), "restore-fixture") {
		t.Errorf("the probe agent does not hold the key: %q", fileText(t, w.agentList))
	}

	if n := w.shimCalls("SSH_ASKPASS_REQUIRE=force"); n != 1 {
		t.Errorf("ssh-add ran through askpass, forced, %d times, want 1", n)
	}

	if w.leaks(w.shimLog, w.out) {
		t.Error("the passphrase is in ssh-add's argv or in what the launcher printed")
	}

	if left := w.staged(); len(left) != 0 {
		t.Errorf("passphrase copies are left once the key is added: %v", left)
	}

	if rc := w.drive(restore, "probe-unlock", w.key("github_fixture"), w.key("github_other")); rc != 1 {
		t.Errorf("a key the passphrase does not open: exit %d, want 1", rc)
	}

	if !strings.Contains(w.output(), "github_other") || w.leaks(w.out) || len(w.staged()) != 0 {
		t.Errorf("the failure must name that key, print no passphrase and leave no copy (%v left):\n%s", w.staged(), w.output())
	}

	empty := filepath.Join(w.root, "empty-pp")
	if err := rootfs.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if rc := w.drive([]string{"TEST_RESTORE_FILE=" + empty}, "probe-unlock", w.key("github_fixture")); rc != 1 || w.shimCalls("argv=") != 0 {
		t.Errorf("an empty passphrase file: exit %d, ssh-add asked %d times; want 1, refused before ssh-add is asked", rc, w.shimCalls("argv="))
	}

	if rc := w.drive(append([]string{"SHIM_NO_AGENT=1"}, restore...), "probe-unlock", w.key("github_fixture")); rc != 1 ||
		!strings.Contains(w.output(), "no probe ssh-agent") {
		t.Errorf("a restore with no probe agent: exit %d, want 1 saying so:\n%s", rc, w.output())
	}

	missing := filepath.Join(w.root, "no-such-file")
	if rc := w.drive([]string{"TEST_RESTORE_FILE=" + missing}, "probe-unlock", w.key("github_fixture")); rc != 1 ||
		!strings.Contains(w.output(), missing) || w.shimCalls("argv=") != 0 {
		t.Errorf("a passphrase file gone by launch time: exit %d, ssh-add asked %d times; want 1, naming the file, ssh-add never asked:\n%s",
			rc, w.shimCalls("argv="), w.output())
	}
}

// Killed mid-probe, the probe's own RETURN trap never runs, so the launcher's guard must: first
// without it, to show the hazard is real and this check can see it.
func TestAKilledProbeLeavesNeitherACopyNorAnAgentBehind(t *testing.T) {
	w := newAskpassWorld(t)

	w.drive([]string{"TEST_RESTORE_FILE=" + w.ppFile, "SHIM_KILL_PARENT=TERM", "PROBE_GUARD=0"}, "probe-killed", w.key("github_fixture"))

	left := w.staged()
	if len(left) != 1 {
		t.Fatalf("unguarded, a killed probe leaves %d passphrase copies, want 1 (the hazard must be visible)", len(left))
	}

	if err := os.RemoveAll(left[0]); err != nil {
		t.Fatal(err)
	}

	agent, err := strconv.Atoi(strings.TrimSpace(fileText(t, w.agentList)))
	if err != nil {
		t.Fatalf("the unguarded probe agent's pid: %v", err)
	}

	if err := syscall.Kill(agent, 0); err != nil {
		t.Errorf("the unguarded probe agent %d is not still running: %v", agent, err)
	} else if err := syscall.Kill(agent, syscall.SIGTERM); err != nil {
		t.Errorf("stopping the unguarded probe agent %d: %v", agent, err)
	}

	for _, sig := range []string{"TERM", "HUP"} {
		w.drive([]string{"TEST_RESTORE_FILE=" + w.ppFile, "SHIM_KILL_PARENT=" + sig}, "probe-killed", w.key("github_fixture"))

		if strings.Contains(w.output(), "the kill did not land") {
			t.Errorf("SIG%s: the launcher was not killed", sig)
		}

		if left := w.staged(); len(left) != 0 {
			t.Errorf("SIG%s: passphrase copies are left: %v", sig, left)
		}

		sock := regexp.MustCompile(`\|SOCK=(.*)`).FindStringSubmatch(fileText(t, w.shimLog))
		if sock == nil {
			t.Fatalf("SIG%s: ssh-add never saw an agent socket", sig)
		}

		if _, err := os.Stat(sock[1]); err == nil {
			t.Errorf("SIG%s: the probe agent's socket %s is still there", sig, sock[1])
		}
	}
}

// An ordinary launch never uses askpass: ssh-add sees none, and without a terminal an ordinary
// launch unlocks nothing and stages nothing.
func TestAnOrdinaryLaunchNeverUsesAskpass(t *testing.T) {
	w := newAskpassWorld(t)

	w.drive([]string{"SHIM_RECORD_ONLY=1"}, "add-key-interactive", w.key("github_fixture"))

	if w.shimCalls("SSH_ASKPASS=unset|") != 1 || w.shimCalls("SSH_ASKPASS_REQUIRE=unset") != 1 {
		t.Errorf("ssh-add saw an askpass variable: %q", fileText(t, w.shimLog))
	}

	if rc := w.drive(nil, "probe-unlock", w.key("github_fixture")); rc != 0 || w.shimCalls("argv=") != 0 || len(w.staged()) != 0 {
		t.Errorf("an ordinary launch without a terminal: exit %d, ssh-add run %d times, %v staged; want 0, 0, none:\n%s",
			rc, w.shimCalls("argv="), w.staged(), w.output())
	}
}

// The launcher takes the passphrase file only from an unattended launch: a restore, or a restart
// whose marker it validated.
func TestThePassphraseFileIsTakenOnlyFromARestore(t *testing.T) {
	w := newAskpassWorld(t)
	named := []string{"CCY_RESTORE_SSH_PASSPHRASE_FILE=" + w.ppFile}

	w.drive(nil, "take", "false")

	if got := strings.TrimSpace(w.output()); got != "FILE=|ENV=unset" {
		t.Errorf("an ordinary launch with nothing set: %q, want no askpass", got)
	}

	if rc := w.drive(named, "take", "false"); rc != 1 {
		t.Errorf("a file named on a launch that is no restore: exit %d, want 1", rc)
	}

	if w.drive(named, "take-refused", "false"); !strings.Contains(w.output(), "AFTER=\n") || strings.Contains(w.output(), "taken") {
		t.Errorf("a refused file must leave nothing to unlock with: %q", w.output())
	}

	w.drive(named, "take", "true")

	if got := strings.TrimSpace(w.output()); got != "FILE="+w.ppFile+"|ENV=unset" {
		t.Errorf("a restore: %q, want it taken and removed from the environment", got)
	}

	missing := filepath.Join(w.root, "no-such-file")
	if rc := w.drive([]string{"CCY_RESTORE_SSH_PASSPHRASE_FILE=" + missing}, "take", "true"); rc != 1 || !strings.Contains(w.output(), missing) {
		t.Errorf("a restore whose file is missing: exit %d, output %q, want 1 naming it", rc, w.output())
	}

	if err := syscall.Chmod(w.ppFile, 0o644); err != nil {
		t.Fatal(err)
	}

	if rc := w.drive(named, "take", "true"); rc != 1 {
		t.Errorf("a passphrase file others can read: exit %d, want it refused", rc)
	}

	empty := filepath.Join(w.root, "empty-pp")
	if err := rootfs.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if rc := w.drive([]string{"CCY_RESTORE_SSH_PASSPHRASE_FILE=" + empty}, "take", "true"); rc != 1 {
		t.Errorf("an empty passphrase file: exit %d, want it refused", rc)
	}
}

// startAgent starts a real ssh-agent the test stops, and returns its socket.
func startAgent(t *testing.T) string {
	t.Helper()

	raw, err := exec.CommandContext(t.Context(), "ssh-agent", "-s").Output()
	if err != nil {
		t.Fatal(err)
	}

	sock := regexp.MustCompile(`SSH_AUTH_SOCK=([^;]+)`).FindSubmatch(raw)
	pid := regexp.MustCompile(`SSH_AGENT_PID=([0-9]+)`).FindSubmatch(raw)

	if sock == nil || pid == nil {
		t.Fatalf("ssh-agent said %q", raw)
	}

	agent, err := strconv.Atoi(string(pid[1]))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := syscall.Kill(agent, syscall.SIGTERM); err != nil {
			t.Logf("the fixture agent %d was already gone: %v", agent, err)
		}
	})

	return string(sock[1])
}

// parseContainerRun reads the container case's output: the stage, what the launcher's children see
// of it, and the options appended, joined.
func parseContainerRun(output string) (dir, child, opts string) {
	var all []string

	for _, line := range strings.Split(output, "\n") {
		switch {
		case strings.HasPrefix(line, "DIR="):
			dir = strings.TrimPrefix(line, "DIR=")
		case strings.HasPrefix(line, "OPT="):
			all = append(all, strings.TrimPrefix(line, "OPT="))
		case strings.HasPrefix(line, "CHILD="):
			child = strings.TrimPrefix(line, "CHILD=")
		}
	}

	return dir, child, strings.Join(all, " ")
}

// entrypointStepRunner runs one of the entrypoint's own restore steps, extracted from entrypoint.sh
// as written and run in a strict shell as the entrypoint runs it. It also holds the entrypoint to
// looking for the stage where the launcher mounts it.
func entrypointStepRunner(t *testing.T, w *askpassWorld) func(extra []string, args ...string) int {
	t.Helper()

	entrypoint := fileText(t, filepath.Join(launcherDir(t), "entrypoint.sh"))
	if !regexp.MustCompile(`(?m)^RESTORE_ASKPASS_MOUNT=/run/ccy/restore-askpass$`).MatchString(entrypoint) {
		t.Error("the entrypoint does not look for the stage where the launcher mounts it")
	}

	defs := regexp.MustCompile(`(?ms)^restore_askpass_(?:ssh_add|finish)\(\) \{.*?^\}`).FindAllString(entrypoint, -1)
	if len(defs) != 2 {
		t.Fatalf("entrypoint.sh defines %d of restore_askpass_ssh_add and restore_askpass_finish, want 2", len(defs))
	}

	defsFile, runFile := filepath.Join(w.root, "ep-defs.bash"), filepath.Join(w.root, "ep-run.bash")
	if err := rootfs.WriteFile(defsFile, []byte(strings.Join(defs, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(runFile, []byte(entrypointSteps), 0o600); err != nil {
		t.Fatal(err)
	}

	return func(extra []string, args ...string) int {
		return w.run(append([]string{"EP_DEFS=" + defsFile}, extra...), append([]string{"timeout", "30", "bash", runFile}, args...)...)
	}
}

// The container's entrypoint unlocks through the same helper, then removes it; no askpass variable
// is put in the container's configuration, which every later exec inherits.
func TestTheContainerUnlocksThroughTheStageAndRemovesIt(t *testing.T) {
	w := newAskpassWorld(t)

	if rc := w.drive(nil, "container", w.ppFile); rc != 0 {
		t.Fatalf("the container stage is not built: exit %d\n%s", rc, w.output())
	}

	dir, child, joined := parseContainerRun(w.output())

	if !strings.Contains(joined, "-v "+dir+":/run/ccy/restore-askpass") {
		t.Errorf("the stage is not mounted at /run/ccy/restore-askpass: %q", joined)
	}

	if regexp.MustCompile(`-e (SSH_ASKPASS|SSH_ASKPASS_REQUIRE|CCY_RESTORE_PP_FILE)=`).MatchString(joined) {
		t.Errorf("an askpass variable is in the container's configuration: %q", joined)
	}

	if !strings.Contains(joined, "-e EARLIER=1 -v") || strings.Contains(joined, fixtureWords) {
		t.Errorf("the options already there must be kept, and no passphrase put in the engine's argv: %q", joined)
	}

	if child != "unset" {
		t.Errorf("the stage's path is exported to what the launcher starts: %q", child)
	}

	step := entrypointStepRunner(t, w)

	if rc := step([]string{"SSH_AUTH_SOCK=" + startAgent(t)}, "ssh_add", dir, w.key("github_fixture")); rc != 0 {
		t.Fatalf("the container's ssh-add does not unlock the key unattended: exit %d\n%s", rc, w.output())
	}

	if w.shimCalls("SSH_ASKPASS="+dir+"/askpass|SSH_ASKPASS_REQUIRE=force") != 1 {
		t.Errorf("ssh-add did not run through the stage's helper, forced: %q", fileText(t, w.shimLog))
	}

	if !strings.Contains(w.output(), "LEFT=unset|unset|unset") || w.leaks(w.out) {
		t.Errorf("an askpass variable is left behind, or a passphrase printed:\n%s", w.output())
	}

	step([]string{"SHIM_RECORD_ONLY=1"}, "ssh_add", filepath.Join(w.root, "no-stage"), w.key("github_fixture"))

	if w.shimCalls("SSH_ASKPASS=unset|SSH_ASKPASS_REQUIRE=unset|") != 1 {
		t.Errorf("an ordinary container start's ssh-add used askpass: %q", fileText(t, w.shimLog))
	}

	if rc := step(nil, "finish", dir); rc != 0 {
		t.Errorf("finishing: exit %d", rc)
	}

	for _, gone := range []string{"pp", "askpass"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); err == nil {
			t.Errorf("%s is still in the stage once the key is added", gone)
		}
	}

	if rc := step(nil, "finish", filepath.Join(w.root, "no-stage")); rc != 0 {
		t.Errorf("an ordinary container start must pass through finishing untouched: exit %d", rc)
	}
}

// lineOf is the 1-based number of the first line of text that is exactly want, or 0.
func lineOf(text, want string) int {
	for i, l := range strings.Split(text, "\n") {
		if l == want {
			return i + 1
		}
	}

	return 0
}

// Each piece is called where the production path runs: the order in the entrypoint, and the
// launcher's guard, cleanup and calls.
func TestEachRestoreAskpassPieceIsCalledWhereTheProductionPathRuns(t *testing.T) {
	entrypoint := fileText(t, filepath.Join(launcherDir(t), "entrypoint.sh"))
	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	add := strings.Index(entrypoint, `restore_askpass_ssh_add "$RESTORE_ASKPASS_MOUNT" "$key"`)
	finish := lineOf(entrypoint, `restore_askpass_finish "$RESTORE_ASKPASS_MOUNT"`)
	start := lineOf(entrypoint, `exec /usr/local/bin/_ccy-start-claude "$@"`)

	if add < 0 {
		t.Fatal("the entrypoint's key loop no longer adds each key through restore_askpass_ssh_add")
	}

	if addLine := 1 + strings.Count(entrypoint[:add], "\n"); finish <= addLine || start <= finish {
		t.Errorf("the entrypoint must finish (line %d) after its ssh-add (%d) and before exec (%d)", finish, addLine, start)
	}

	// An unattended launch takes the file, and a restart of a restored session is one too.
	for _, want := range []string{`ccy_restore_passphrase_take "$CCY_UNATTENDED_LAUNCH" || exit 1`, `CCY_UNATTENDED_LAUNCH="$SESSION_RESTORE"`} {
		if n := strings.Count(launcher, "\n"+want+"\n"); n != 1 {
			t.Errorf("the launcher holds the line %q %d times, want once", want, n)
		}
	}

	for _, want := range []string{`ccy_restore_askpass_container "$RESTORE_SSH_PASSPHRASE_FILE" || exit 1`, `"${SSH_RUN_OPTS[@]}"`} {
		if n := strings.Count(launcher, want); n != 1 {
			t.Errorf("the launcher holds %q %d times, want once", want, n)
		}
	}

	cleanup := regexp.MustCompile(`(?ms)^cleanup\(\) \{.*?^\}`).FindString(launcher)
	for _, want := range []string{"CCY_RESTORE_ASKPASS_DIR", "\n    _probe_agent_stop\n", "\n    ccy_askpass_passphrase_discard\n", "\n    ccy_agent_filter_stop\n"} {
		if !strings.Contains(cleanup, want) {
			t.Errorf("the launcher's cleanup does not hold %q", strings.TrimSpace(want))
		}
	}

	guard := lineOf(launcher, "trap '_probe_agent_stop; ccy_askpass_passphrase_discard; ccy_agent_filter_stop' EXIT")
	probe := lineOf(launcher, `build_ssh_mounts_and_validate "ccy" || exit 1`)
	filter := lineOf(launcher, "ccy_agent_filter_start || exit 1")

	if guard == 0 || probe == 0 || guard >= probe {
		t.Errorf("the launcher must guard its probe (line %d) before running it (%d)", guard, probe)
	}

	if filter <= guard || filter >= probe {
		t.Errorf("the one-key agent (line %d) must start after the guard (%d) and before the probe (%d)", filter, guard, probe)
	}
}

// The stage is mounted read-write (the entrypoint removes the copy once its keys are added) and
// relabelled for SELinux only when the launcher runs with it on.
func TestTheStageMountIsRelabelledOnlyWhereSELinuxIsOn(t *testing.T) {
	const mount = ":/run/ccy/restore-askpass"

	for _, tc := range []struct {
		name string
		env  []string
		want string
	}{
		{"unset", nil, mount},
		{"off", []string{"CCY_SELINUX_MODE=off"}, mount},
		{"enforcing", []string{"CCY_SELINUX_MODE=enforcing"}, mount + ":Z"},
		{"permissive", []string{"CCY_SELINUX_MODE=permissive"}, mount + ":Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newAskpassWorld(t)

			if rc := w.drive(tc.env, "container", w.ppFile); rc != 0 {
				t.Fatalf("the container stage is not built: exit %d\n%s", rc, w.output())
			}

			_, _, opts := parseContainerRun(w.output())
			if !strings.HasSuffix(opts, tc.want) {
				t.Errorf("the mount option does not end with %q: %q", tc.want, opts)
			}
		})
	}
}

// A stage the entrypoint cannot empty (a read-only mount fails the removal the same way) stops the
// container start with an error; the passphrase copy is never left behind in silence.
func TestAStageTheEntrypointCannotEmptyStopsTheStart(t *testing.T) {
	w := newAskpassWorld(t)
	stage := filepath.Join(w.root, "unremovable-stage")

	if err := os.MkdirAll(filepath.Join(stage, "pp"), 0o750); err != nil {
		t.Fatal(err)
	}

	step := entrypointStepRunner(t, w)

	rc := step(nil, "finish", stage)
	if rc != 1 {
		t.Errorf("finishing a stage that cannot be emptied: exit %d, want 1\n%s", rc, w.output())
	}

	if !strings.Contains(w.output(), "could not remove the session-restore passphrase copy in "+stage) {
		t.Errorf("the failure is not reported:\n%s", w.output())
	}
}
