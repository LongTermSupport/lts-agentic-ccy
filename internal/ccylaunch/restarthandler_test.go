package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// The second half of the port of scripts/test-ccy-restart-request.bash: whether a restart may run with
// nobody there (the keys), the launcher's own restart handler through stubs, the launcher's prompt
// gates read against a relaunch's arguments, and how the launcher and the image wire the library in.

const rrPassphrase = "fixture-passphrase-not-a-secret"

// rrHandlerNow is the instant the handler's clock (a date on PATH) reads; the requests are stamped
// with it, so they stay fresh and the budget sees a fixed window.
const rrHandlerNow = "1790000000"

// rrKeygen makes an ed25519 key at path, with the passphrase (none when empty).
func rrKeygen(t *testing.T, path, passphrase string) {
	t.Helper()

	out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", passphrase, "-C", "", "-f", path).CombinedOutput()
	if err != nil {
		t.Fatalf("ssh-keygen %s: %v\n%s", path, err, out)
	}
}

// rrAgent starts an ssh-agent on a socket in dir and gives the socket's path.
func rrAgent(t *testing.T, dir string) string {
	t.Helper()

	sock := filepath.Join(dir, "agent.sock")
	agent := exec.CommandContext(context.WithoutCancel(t.Context()), "ssh-agent", "-D", "-a", sock)

	if err := agent.Start(); err != nil {
		t.Fatalf("ssh-agent: %v", err)
	}

	t.Cleanup(func() {
		var exit *exec.ExitError
		if err := agent.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Errorf("ssh-agent: %v", err)
		}

		if err := agent.Wait(); err != nil && !errors.As(err, &exit) {
			t.Errorf("ssh-agent: %v", err)
		}
	})

	for polling := testbound.Polling(); polling(); {
		if _, err := os.Stat(sock); err == nil {
			return sock
		}

		time.Sleep(50 * time.Millisecond)
	}

	t.Fatalf("ssh-agent made no socket at %s", sock)

	return ""
}

// rrAddToAgent loads key into the agent, answering its passphrase prompt from a script.
func rrAddToAgent(t *testing.T, sock, askpass, key string) {
	t.Helper()

	add := exec.CommandContext(t.Context(), "ssh-add", "-q", key)
	add.Env = append(os.Environ(), "SSH_AUTH_SOCK="+sock, "SSH_ASKPASS_REQUIRE=force", "SSH_ASKPASS="+askpass)

	if out, err := add.CombinedOutput(); err != nil {
		t.Fatalf("ssh-add %s: %v\n%s", key, err, out)
	}
}

// Whether a restart may run with nobody at the keyboard: a key opens unattended when it has no
// passphrase, when the launch forwards it from the session's ssh-agent, or when a server restore
// names the file holding its passphrase.
func TestRestartKeysOpenUnattendedOnlyWhenNobodyIsAsked(t *testing.T) {
	t.Parallel()

	w := newRRWorld(t)
	open, locked, other, held2 := filepath.Join(w.scratch, "key-open"), filepath.Join(w.scratch, "key-locked"),
		filepath.Join(w.scratch, "key-other"), filepath.Join(w.scratch, "key-held2")

	rrKeygen(t, open, "")

	for _, key := range []string{locked, other, held2} {
		rrKeygen(t, key, rrPassphrase)
	}

	errFile := filepath.Join(w.scratch, "keys.err")
	check := func(env []string, args ...string) (string, string) {
		got := w.run(`ccy_restart_keys_unattended "$@" </dev/null 2>"$ERRF"; echo $?`, append([]string{"ERRF=" + errFile}, env...), args...)

		return strings.TrimSpace(got.stdout), fileText(t, errFile)
	}
	want := func(name, status string, env []string, args ...string) string {
		t.Helper()

		got, said := check(env, args...)
		if got != status {
			t.Errorf("%s: status %q, want %s", name, got, status)
		}

		return said
	}

	want("a key without a passphrase opens unattended", "0", nil, "", open)
	want("a forwarded agent needs nothing", "0", nil, "", w.sentinel)
	want("no keys need nothing", "0", nil, "")

	said := want("a key with a passphrase does not (and nothing waits for one)", "1", nil, "", open, locked)
	if !strings.Contains(said, locked) || !strings.Contains(said, "ssh-add "+locked) {
		t.Errorf("the refusal names the key and says to load it into the agent: %q", said)
	}

	want("a named passphrase file (a server restore) lets it through", "0", nil, filepath.Join(w.scratch, "pp-file"), locked)
	want("a key that cannot be read is refused", "1", nil, "", filepath.Join(w.scratch, "no-such-key"))

	// A real agent: a passphrase key it holds opens unattended (ccy forwards that one key from it),
	// matched by fingerprint, with or without the .pub beside the key file.
	askpass := filepath.Join(w.scratch, "askpass")
	if err := rootfs.WriteFile(askpass, []byte("#!/bin/sh\necho "+rrPassphrase+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	sock := rrAgent(t, w.scratch)
	agent := []string{"SSH_AUTH_SOCK=" + sock}

	rrAddToAgent(t, sock, askpass, open)

	want("a passphrase key the agent does not hold is still refused", "1", agent, "", locked)
	rrAddToAgent(t, sock, askpass, locked)
	want("a passphrase key the agent holds opens unattended", "0", agent, "", locked)

	pub := locked + ".pub"
	kept := fileText(t, pub)

	if err := os.Remove(pub); err != nil {
		t.Fatal(err)
	}

	want("...matched from the key file itself when no .pub is beside it", "0", agent, "", locked)

	if err := rootfs.WriteFile(pub, []byte(kept), 0o600); err != nil {
		t.Fatal(err)
	}

	want("...but another passphrase key beside it, not held, still refuses", "1", agent, "", locked, other)
	want("with no agent at all it refuses as before", "1", nil, "", locked)

	// The check and the launch take one decision over the whole selection (ccy_agent_forward_select).
	forwarded := func(keys ...string) string {
		got := w.run(`ccy_agent_forward_select "$@" </dev/null 2>/dev/null; printf '%s' "${CCY_AGENT_FORWARD_KEYS[*]}"`, agent, keys...)

		return got.stdout
	}

	want("a held passphrase key beside a key with no passphrase opens unattended", "0", agent, "", locked, open)

	if got := forwarded(locked, open); got != locked {
		t.Errorf("the launch forwards the held key and mounts the other: %q, want %q", got, locked)
	}

	if got := forwarded(locked, other); got != "" {
		t.Errorf("a held passphrase key beside one the agent does not hold: the launch forwards nothing: %q", got)
	}

	want("a held passphrase key beside --ssh-agent is refused (the launch forwards no key then)", "1", agent, "", locked, w.sentinel)

	if got := forwarded(locked, w.sentinel); got != "" {
		t.Errorf("...and the launch forwards nothing: %q", got)
	}

	rrAddToAgent(t, sock, askpass, held2)

	if got := forwarded(locked, held2); got != locked+" "+held2 {
		t.Errorf("two held passphrase keys are both forwarded: %q", got)
	}

	// A .pub beside the key that is another key's public half never makes ccy forward that key.
	if err := rootfs.WriteFile(pub, []byte(fileText(t, held2+".pub")), 0o600); err != nil {
		t.Fatal(err)
	}

	said = want("a .pub naming another key the agent holds is not trusted: refused", "1", agent, "", locked)
	if !strings.Contains(said, "key-locked.pub is not the public half") {
		t.Errorf("...and says the .pub is not the key's: %q", said)
	}

	if got := forwarded(locked); got != "" {
		t.Errorf("...and nothing is forwarded for it: %q", got)
	}
}

// rrCase is one run of the launcher's restart handler against a throwaway project.
type rrCase struct {
	name        string
	body        string // the request file's text; empty means no file
	updateRC    string
	history     int // lines of restart history already spent
	args        []string
	token       string // "-" means none on record; empty means the default token
	keys        string // colon separated
	network     string
	h443        string
	noNetwork   string
	passphrase  string
	historyDir  string
	link        string // a link at the request, to this path
	stateLink   string // a link in place of the state directory, to this path
	builderFail bool
	env         []string
}

type rrOutcome struct {
	status string // rc, updates, exec, request
	argv   string
}

type rrHandlerWorld struct {
	*rrWorld
	front, work, token string
}

func newRRHandlerWorld(t *testing.T) *rrHandlerWorld {
	t.Helper()

	w := &rrHandlerWorld{rrWorld: newRRWorld(t)}
	w.work = filepath.Join(w.scratch, "handler")
	w.front = filepath.Join(w.work, "front")
	w.token = filepath.Join(w.work, "tokens", "work.2027-01-01.token")

	for _, dir := range []string{w.front, filepath.Join(w.work, "stub"), filepath.Join(w.work, "bin"), filepath.Dir(w.token)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), testbound.Build)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-o", filepath.Join(w.front, "claude-yolo"), "./cmd/claude-yolo")
	build.Dir = modroot.Dir(t)

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build claude-yolo: %v\n%s", err, raw)
	}

	launcher := fileText(t, filepath.Join(w.lib, "claude-yolo"))
	handler := "ccy_handle_restart_exit() {" + between(t, launcher, "\nccy_handle_restart_exit() {", "\n}\n") + "\n}\n"

	// ccy-teams' restart-args takes the seats from the session's record (tested where that lives);
	// here it passes the argv through and says it was asked.
	for path, text := range map[string]string{
		"handler.bash": handler,
		"stub/claude-yolo": `#!/usr/bin/env bash
[ "${1:-}" != --checkout-file ] || exec "$HC_FRONT" "$@"
printf '%s\n' "$@" >"$STUB_RECORD"
printf 'marker=%s passphrase-file=%s stdin-is-null=%s\n' "${CCY_RESTART_RELAUNCH:-unset}" \
    "${CCY_RESTORE_SSH_PASSPHRASE_FILE:-unset}" "$([ -t 0 ] && echo no || echo yes)" >"$STUB_RECORD.env"
printf 'stage=%s oauth=%s gh=%s compose=%s/%s\n' "${CCY_KEY_STAGE_DIR-unset}" \
    "${CLAUDE_CODE_OAUTH_TOKEN-unset}" "${GH_TOKEN-unset}" "${CCY_COMPOSE_WAS_STARTED-unset}" \
    "${CCY_COMPOSE_CMD-unset}" >"$STUB_RECORD.inherit"
`,
		"bin/ccy-teams": "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >>\"$STUB_RECORD.teams\"\ncat\n",
		"bin/date": `#!/usr/bin/env bash
[ "${1:-}" != "+%s" ] || { echo ` + rrHandlerNow + `; exit 0; }
exec "$REAL_DATE" "$@"
`,
		"update-stub.bash": `update_claude_inplace() { echo "$1" >>"$STUB_UPDATES"; return "$STUB_UPDATE_RC"; }
ccy_image_build_locked() { while [ "$1" != -- ]; do shift; done; shift; "$@"; }
cleanup() { echo cleaned >>"$STUB_CLEANUPS"; }
`,
		// The driver runs the lifted function the way the launcher does: under set -e, in the project
		// directory, holding the launch state a launcher that got this far would hold.
		"driver.bash": `set -e
for lib in reader-status common-pure ssh-handling session-registry restart-request unattended-stop; do
    source "$HC_LIB_DIR/lib/$lib.bash"
done
source "$HC_WORK/handler.bash"
source "$HC_WORK/update-stub.bash"
if [ -n "${HC_BUILDER_FAILS:-}" ]; then
    ccy_restart_relaunch_args() { printf '%s\0' --no-ssh; return 1; }
fi
if [ -n "${HC_NO_CHOICES:-}" ]; then
    ccy_restart_choice_args() { :; }
fi
if [ -n "${HC_WAIT_LOSES_STATUS:-}" ]; then
    wait() { return 255; }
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
`,
	} {
		mode := os.FileMode(0o600)
		if strings.HasPrefix(path, "stub/") || strings.HasPrefix(path, "bin/") {
			mode = 0o700
		}

		if err := rootfs.WriteFile(filepath.Join(w.work, path), []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}

	return w
}

func (w *rrHandlerWorld) good() string {
	return fmt.Sprintf(`{"session_id": %q, "reason": "max age", "requested_at": %s}`, rrSession, rrHandlerNow)
}

// run drives the handler for c with its stdin closed and the run bounded, so a handler that waited
// for anything would show here as a failed run, not hang the suite.
func (w *rrHandlerWorld) run(c rrCase) rrOutcome {
	w.t.Helper()

	proj := filepath.Join(w.work, "proj-"+c.name)
	state := filepath.Join(proj, ".claude", "ccy", "state")
	request := filepath.Join(state, "restart-request.json")
	record := filepath.Join(w.work, c.name+".argv")
	histDir := c.historyDir

	if histDir == "" {
		histDir = filepath.Join(w.work, "history-"+c.name)
	}

	for _, dir := range []string{state, filepath.Join(w.work, "cfg-"+c.name)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			w.t.Fatal(err)
		}
	}

	w.seedHistory(proj, histDir, c.history)
	w.placeRequest(c, state, request)

	token := c.token

	switch token {
	case "":
		token = w.token
	case "-":
		token = ""
	}

	realDate, err := exec.LookPath("date")
	if err != nil {
		w.t.Fatal(err)
	}

	builder := ""
	if c.builderFail {
		builder = "1"
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", append([]string{filepath.Join(w.work, "driver.bash")}, c.args...)...)
	cmd.Env = append(w.environ(c.env...),
		"SCRIPT_DIR="+filepath.Join(w.work, "stub"), "CCY_LAUNCHER_PATH="+filepath.Join(w.work, "stub", "claude-yolo"),
		"HC_FRONT="+filepath.Join(w.front, "claude-yolo"), "CONFIG_TEMP="+filepath.Join(w.work, "cfg-"+c.name),
		"VERSION_CHECK_CACHE="+filepath.Join(w.work, "cache-"+c.name), "IMAGE_NAME=img:tag",
		"CCY_RESTART_HISTORY_DIR="+histDir, "PATH="+filepath.Join(w.work, "bin")+":"+os.Getenv("PATH"),
		"CCY_SESSION_NAME=ccy-named", "REAL_DATE="+realDate, "HC_BUILDER_FAILS="+builder,
		"HC_LIB_DIR="+w.lib, "HC_WORK="+w.work, "HC_PROJ="+proj, "HC_TOKEN="+token, "HC_KEYS="+c.keys,
		"HC_NETWORK="+c.network, "HC_443="+orDefault(c.h443, "0"), "HC_NO_NETWORK="+orDefault(c.noNetwork, "false"),
		"HC_PP_FILE="+c.passphrase, "STUB_RECORD="+record, "STUB_UPDATES="+filepath.Join(w.work, c.name+".updates"),
		"STUB_UPDATE_RC="+orDefault(c.updateRC, "0"), "STUB_CLEANUPS="+filepath.Join(w.work, c.name+".cleanups"))

	var errOut bytes.Buffer

	cmd.Stderr = &errOut

	code := 0

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("%s: bash did not run: %v", c.name, err)
		}

		code = exit.ExitCode()
	}

	if err := rootfs.WriteFile(filepath.Join(w.work, c.name+".err"), errOut.Bytes(), 0o600); err != nil {
		w.t.Fatal(err)
	}

	updates := 0
	if _, err := os.Stat(filepath.Join(w.work, c.name+".updates")); err == nil {
		updates = strings.Count(fileText(w.t, filepath.Join(w.work, c.name+".updates")), "\n")
	}

	execed, argv := "no", ""
	if _, err := os.Stat(record); err == nil {
		execed, argv = "yes", strings.ReplaceAll(strings.TrimSuffix(fileText(w.t, record), "\n"), "\n", "|")
	}

	present := "gone"
	if _, err := os.Lstat(request); err == nil {
		present = "present"
	}

	return rrOutcome{status: fmt.Sprintf("rc=%d update=%d exec=%s request=%s", code, updates, execed, present), argv: argv}
}

// seedHistory spends n restarts of the project's budget, in the file the library names by the project.
func (w *rrHandlerWorld) seedHistory(proj, histDir string, n int) {
	w.t.Helper()

	if n == 0 {
		return
	}

	sum := exec.CommandContext(w.t.Context(), "bash", "-s", "--", proj)
	sum.Stdin = strings.NewReader(`printf '%s' "$1" | md5sum | cut -c1-16`)

	hash, err := sum.Output()
	if err != nil {
		w.t.Fatal(err)
	}

	if err := os.MkdirAll(histDir, 0o700); err != nil {
		w.t.Fatal(err)
	}

	lines := strings.Repeat(rrHandlerNow+"\n", n)
	if err := rootfs.WriteFile(filepath.Join(histDir, strings.TrimSpace(string(hash))), []byte(lines), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// placeRequest puts the case's request where the container would: a file, a link at it, or a link in
// place of the state directory above it.
func (w *rrHandlerWorld) placeRequest(c rrCase, state, request string) {
	w.t.Helper()

	var err error

	switch {
	case c.link != "":
		err = os.Symlink(c.link, request)
	case c.stateLink != "":
		if err = os.RemoveAll(state); err == nil {
			err = os.Symlink(c.stateLink, state)
		}
	case c.body != "":
		err = rootfs.WriteFile(request, []byte(c.body), 0o600)
	}

	if err != nil {
		w.t.Fatal(err)
	}
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}

	return value
}

// said is what a case wrote on stderr, or a launcher file the case wrote beside its record.
func (w *rrHandlerWorld) said(name, suffix string) string {
	w.t.Helper()

	path := filepath.Join(w.work, name+suffix)
	if suffix == ".err" {
		return fileText(w.t, path)
	}

	if _, err := os.Stat(path); err != nil {
		return "absent"
	}

	return strings.TrimSpace(fileText(w.t, path))
}

func TestRestartHandlerRelaunchesOnlyWhatItMayAndSaysWhyNot(t *testing.T) {
	t.Parallel()

	w := newRRHandlerWorld(t)
	good := w.good()
	status := w.status

	ok := status("ok", "rc=0 update=1 exec=yes request=gone", rrCase{body: good, args: []string{"--token", "work", "-c"}})

	if want := "--token|" + w.token + "|--no-ssh|--resume|" + rrSession; ok.argv != want {
		t.Errorf("the relaunch carries the token file the session used, not the name it was given: %q, want %q", ok.argv, want)
	}

	for suffix, want := range map[string]string{
		".updates":      "img:tag",
		".argv.teams":   "internal restart-args ccy-named",
		".argv.env":     "marker=" + rrSession + " passphrase-file=unset stdin-is-null=yes",
		".cleanups":     "cleaned",
		".argv.inherit": "stage=unset oauth=unset gh=unset compose=unset/unset",
	} {
		if got := w.said("ok", suffix); got != want {
			t.Errorf("a valid request, %s: %q, want %q", suffix, got, want)
		}
	}

	if entries, err := os.ReadDir(filepath.Join(w.work, "history-ok")); err != nil || len(entries) != 1 {
		t.Errorf("the budget history is created in its own directory: %v, %v", entries, err)
	}

	// bash can lose the status of a process substitution on a busy host, so the handler must get a
	// builder's status from somewhere other than wait.
	status("lostwait", "rc=0 update=1 exec=yes request=gone", rrCase{
		body: good, args: []string{"--token", "work", "-c"}, env: []string{"HC_WAIT_LOSES_STATUS=1"},
	})

	// exec hands the relaunch this launch's exported state. The key staging directory names a
	// directory the cleanup just removed, and the token values are re-derived from the --token file,
	// so neither is inherited; the compose pair is kept on purpose: the resumed session offers to
	// stop the stack the first launch started.
	status("inherit", "rc=0 update=1 exec=yes request=gone", rrCase{body: good, env: []string{
		"CCY_KEY_STAGE_DIR=" + filepath.Join(w.work, "gone-stage"), "CLAUDE_CODE_OAUTH_TOKEN=tok-value", "GH_TOKEN=gh-value",
		"CCY_COMPOSE_WAS_STARTED=true", "CCY_COMPOSE_CMD=podman-compose",
	}})

	if got, want := w.said("inherit", ".argv.inherit"), "stage=unset oauth=unset gh=unset compose=true/podman-compose"; got != want {
		t.Errorf("the relaunch inherits no key staging directory and no token value, but keeps compose: %q, want %q", got, want)
	}

	cached, err := filepath.Glob(filepath.Join(w.work, "cache-ok", "*history*"))
	if err != nil || len(cached) != 0 {
		t.Errorf("nothing of the restart history is in the disposable update-check cache: %v, %v", cached, err)
	}

	// A launch where every choice was made at a prompt: none of them is in the original argv.
	open := filepath.Join(w.scratch, "key-open")
	rrKeygen(t, open, "")

	asked := status("asked", "rc=0 update=1 exec=yes request=gone", rrCase{
		body: good, keys: open, network: "proj-net", h443: "1", args: []string{"--max-age", "3d"},
	})
	if want := "--token|" + w.token + "|--ssh-key|" + open + "|--github-443|--network|proj-net|--max-age|3d|--resume|" + rrSession; asked.argv != want {
		t.Errorf("the relaunch carries the token, key, 443 mode and network chosen at the prompts: %q, want %q", asked.argv, want)
	}

	again := status("again", "rc=0 update=1 exec=yes request=gone", rrCase{
		body: good, keys: open, network: "proj-net", h443: "1", args: strings.Split(asked.argv, "|"),
	})
	if again.argv != asked.argv {
		t.Errorf("a restart of a restart relaunches with the same arguments, not a growing list: %q, want %q", again.argv, asked.argv)
	}

	agent := status("agent", "rc=0 update=1 exec=yes request=gone", rrCase{body: good, keys: w.sentinel, noNetwork: "true"})
	if want := "--token|" + w.token + "|--ssh-agent|--no-network|--resume|" + rrSession; agent.argv != want {
		t.Errorf("a forwarded agent and --no-network are carried: %q, want %q", agent.argv, want)
	}
}

// status runs the case under name and compares its outcome with want.
func (w *rrHandlerWorld) status(name, want string, c rrCase) rrOutcome {
	w.t.Helper()

	c.name = name
	got := w.run(c)

	if got.status != want {
		w.t.Errorf("%s: %q, want %q; the handler said %q", name, got.status, want, w.said(name, ".err"))
	}

	return got
}

func (w *rrHandlerWorld) saysResume(name string) {
	w.t.Helper()

	if said := w.said(name, ".err"); !strings.Contains(said, "ccy --resume "+rrSession) {
		w.t.Errorf("%s: stderr does not name the manual resume: %q", name, said)
	}
}

func TestRestartHandlerRefusesWhatItMustAndSaysWhy(t *testing.T) {
	t.Parallel()

	w := newRRHandlerWorld(t)
	good := w.good()
	status, saysResume := w.status, w.saysResume
	open := filepath.Join(w.scratch, "key-open")

	rrKeygen(t, open, "")

	// 88 is CCY_EXIT_UNATTENDED_STOP: a refusal keeps the session's record for the next restore.
	locked := filepath.Join(w.scratch, "key-locked")
	rrKeygen(t, locked, rrPassphrase)

	status("locked", "rc=88 update=0 exec=no request=gone", rrCase{body: good, keys: locked})

	if said := w.said("locked", ".err"); !strings.Contains(said, locked) || !strings.Contains(said, "ccy --resume "+rrSession) {
		t.Errorf("a key that needs a passphrase stops the restart naming the key and the manual resume: %q", said)
	}

	if _, err := os.Stat(filepath.Join(w.work, "history-locked")); err == nil {
		t.Error("a refused restart spends no budget")
	}

	passphrase := filepath.Join(w.scratch, "pp-file")
	status("ppfile", "rc=0 update=1 exec=yes request=gone", rrCase{body: good, keys: locked, passphrase: passphrase})

	if got, want := w.said("ppfile", ".argv.env"), "marker="+rrSession+" passphrase-file="+passphrase+" stdin-is-null=yes"; got != want {
		t.Errorf("the same key with a server restore's passphrase file relaunches, handing the file's path on, never its content: %q, want %q", got, want)
	}

	status("notoken", "rc=1 update=0 exec=no request=gone", rrCase{body: good, token: "-"})
	saysResume("notoken")

	// The status and the count say what stopped, where the builder itself printed nothing.
	if said := w.said("notoken", ".err"); !strings.Contains(said, "status 1, 0 options") {
		t.Errorf("a launch-choices builder that stops the restart says how it ended: %q", said)
	}

	status("nofile", "rc=0 update=0 exec=no request=gone", rrCase{})

	if said := w.said("nofile", ".err"); !strings.Contains(said, "not a restart") {
		t.Errorf("status 75 with no file says it is not a restart: %q", said)
	}

	// A container can put a link at the request, or at the directory above it: the front copies
	// nothing through it, and the host file the link names is never read as a request nor removed.
	hostState := filepath.Join(w.scratch, "host-state")
	if err := os.MkdirAll(hostState, 0o700); err != nil {
		t.Fatal(err)
	}

	hostRequest := filepath.Join(hostState, "restart-request.json")
	if err := rootfs.WriteFile(hostRequest, []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}

	status("link", "rc=0 update=0 exec=no request=gone", rrCase{link: hostRequest})

	if fileText(t, hostRequest) != good {
		t.Error("a link at the request: the file it named is still there, unread and unremoved")
	}

	status("statelink", "rc=1 update=0 exec=no request=present", rrCase{stateLink: hostState})

	if fileText(t, hostRequest) != good {
		t.Error("a linked state directory: nothing is removed through it")
	}

	status("bad", "rc=0 update=0 exec=no request=gone", rrCase{body: "not json"})

	status("budget", "rc=88 update=0 exec=no request=gone", rrCase{body: good, history: 3})
	saysResume("budget")

	status("nohist", "rc=1 update=0 exec=no request=gone", rrCase{body: good, historyDir: filepath.Join(open, "history")})
	status("updfail", "rc=1 update=1 exec=no request=gone", rrCase{body: good, updateRC: "1"})

	// A builder that succeeds and gives nothing is refused too, and the two numbers say which it was.
	status("nochoices", "rc=1 update=0 exec=no request=gone", rrCase{body: good, env: []string{"HC_NO_CHOICES=1"}})

	if said := w.said("nochoices", ".err"); !strings.Contains(said, "status 0, 0 options") {
		t.Errorf("a launch-choices builder that gives nothing is refused and says so: %q", said)
	}

	status("builderfail", "rc=1 update=0 exec=no request=gone", rrCase{body: good, builderFail: true})

	if said := w.said("builderfail", ".err"); !strings.Contains(said, "could not build the relaunch arguments (status 1,") {
		t.Errorf("a relaunch-args builder that fails part way stops the restart and says so: %q", said)
	}
}

// The launcher's own parser and prompt gates, lifted out and fed the arguments a relaunch is given:
// a relaunch of a session whose every choice was made at a prompt must meet no prompt.
func TestRestartRelaunchMeetsNoPromptGate(t *testing.T) {
	t.Parallel()

	w := newRRHandlerWorld(t)
	launcher := fileText(t, filepath.Join(w.lib, "claude-yolo"))
	lines := strings.Split(launcher, "\n")

	from := indexOfLine(lines, 0, func(l string) bool { return l == "FORCE_REBUILD=false" })
	to := indexOfLine(lines, from, func(l string) bool { return l == "done" })

	if from < 0 || to < 0 {
		t.Fatal("the launcher's argument parser was not found")
	}

	script := "print_error() { printf 'ERROR: %s\\n' \"$*\" >&2; }\n" + strings.Join(lines[from:to+1], "\n") + "\n"

	// The first line of each gate's if, exactly as the launcher has it. enters means the prompt runs.
	for _, gate := range []struct{ name, start string }{
		{"quick-launch", `if [[ "$NO_SSH_MODE" = false ]] && [[ ${#SSH_KEYS[@]} -eq 0 ]] && \`},
		{"key-picker", `if [ "$NO_SSH_MODE" = false ] && [ ${#SSH_KEYS[@]} -eq 0 ]; then`},
		{"token-flag", `if [ -n "$SPECIFIED_TOKEN" ]; then`},
		{"network-flag", `if [[ -n "$SPECIFIED_NETWORK" ]]; then`},
	} {
		first := indexOfLine(lines, 0, func(l string) bool { return l == gate.start })
		last := indexOfLine(lines, first, func(l string) bool { return strings.HasSuffix(l, " then") })

		if first < 0 || last < 0 {
			t.Fatalf("the %s gate was not found in the launcher", gate.name)
		}

		script += strings.Join(lines[first:last+1], "\n") + "\n    echo " + gate.name + "=enters\nelse\n    echo " + gate.name + "=skips\nfi\n"
	}

	scriptPath := filepath.Join(w.scratch, "gates.bash")
	if err := rootfs.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}

	gates := func(args ...string) string {
		t.Helper()

		cmd := exec.CommandContext(t.Context(), "bash", append([]string{scriptPath}, args...)...)
		cmd.Env = w.environ()

		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("the gates run: %v", err)
		}

		return strings.Join(strings.Fields(string(out)), " ")
	}

	open := filepath.Join(w.scratch, "key-open")
	rrKeygen(t, open, "")

	asked := w.run(rrCase{
		name: "gates", body: w.good(), keys: open, network: "proj-net", h443: "1", args: []string{"--max-age", "3d"},
	})
	if !strings.HasPrefix(asked.status, "rc=0 ") {
		t.Fatalf("the relaunch to read: %q", asked.status)
	}

	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"an ordinary launch with no flags meets every prompt (the gates are live)", nil, "quick-launch=enters key-picker=enters token-flag=skips network-flag=skips"},
		{"the relaunch of an all-prompts launch meets none", strings.Split(asked.argv, "|"), "quick-launch=skips key-picker=skips token-flag=enters network-flag=enters"},
		{
			"a relaunch with no keys and no project network meets none of the pickers",
			[]string{"--token", w.token, "--no-ssh", "--resume", rrSession},
			"quick-launch=skips key-picker=skips token-flag=enters network-flag=skips",
		},
	} {
		if got := gates(c.args...); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func indexOfLine(lines []string, from int, match func(string) bool) int {
	if from < 0 {
		return -1
	}

	for i := from; i < len(lines); i++ {
		if match(lines[i]) {
			return i
		}
	}

	return -1
}

// How the launcher and the image carry the library: sourced, listed, its status captured, its stale
// request discarded, and every prompt of the launch path inside the window where a restart's stdin
// is closed.
func TestRestartTheLauncherAndTheImageCarryTheLibrary(t *testing.T) {
	t.Parallel()

	dir := launcherDir(t)
	launcher := fileText(t, filepath.Join(dir, "claude-yolo"))
	dockerfile := fileText(t, filepath.Join(dir, "Dockerfile"))
	lines := strings.Split(launcher, "\n")
	exact := func(line string) int {
		n := 0

		for _, l := range lines {
			if l == line {
				n++
			}
		}

		return n
	}
	pattern := func(re string) int { return len(regexp.MustCompile(re).FindAllString(launcher, -1)) }
	count := func(fixed string) int { return strings.Count(launcher, fixed) }

	type wiring struct {
		what      string
		got, want int
	}

	for _, c := range []wiring{
		{"the launcher sources the library", count(`source "$SCRIPT_DIR/lib/restart-request.bash"`), 1},
		{"the launcher lists the library in CCY_LIBS", pattern(`(?m)^CCY_LIBS=\(.* restart-request( |\))`), 1},
		{"the launcher captures the container status instead of dying on it", count("container_rc=$?"), 1},
		{
			"the launcher discards a stale request before the run",
			pattern(`(?m)^"[$]SCRIPT_DIR/claude-yolo" --checkout-file "[$]PWD" remove [.]claude/ccy/state/restart-request[.]json [|][|] exit 1$`), 1,
		},
		{"the restart history has its own directory under ~/.cache", exact(`CCY_RESTART_HISTORY_DIR="$HOME/.cache/claude-yolo-restart-history"`), 1},
		{"...which no rebuild deletes", count(`rm -rf "$CCY_RESTART_HISTORY_DIR"`), 0},
		{"...and the handler keeps no history in the update-check cache", count("VERSION_CHECK_CACHE/restart-history"), 0},
		{"the launcher reads the restart mark once", exact("ccy_restart_marker_take || exit 1"), 1},
		{"the launcher closes stdin once, saving the descriptor", count("exec {CCY_RESTART_TTY_FD}<&0 </dev/null"), 1},
		{"the launcher hands the terminal back once", count(`exec <&"$CCY_RESTART_TTY_FD"`), 1},
		{"the launcher closes the saved descriptor once", count("exec {CCY_RESTART_TTY_FD}<&-"), 1},
		{
			"a restart rejoins its network without the compose-start offer",
			count(`|| check_and_start_compose_services "$SPECIFIED_NETWORK" "$PROJECT_NAME"; then`), 1,
		},
		{"zombie containers take the unattended answer on a restart too", count(`check_zombie_containers_startup "yolo" "$CCY_NO_CONTAINER_PROMPTS"`), 1},
		{
			"sibling containers take the unattended answer on a restart too",
			count(`check_project_containers_startup "$PROJECT_NAME" "yolo" "$CCY_NO_CONTAINER_PROMPTS"`), 1,
		},
		{"the unattended answer is set once", exact(`CCY_NO_CONTAINER_PROMPTS="$CCY_UNATTENDED_LAUNCH"`), 1},
		{"a restart may use a server restore's passphrase file", exact(`ccy_restore_passphrase_take "$CCY_UNATTENDED_LAUNCH" || exit 1`), 1},
		{
			"the old-sessions migration is not asked on a restart",
			count(`if [ -d ".claude/ccy/sessions" ] && [ -z "$CCY_RESTART_RELAUNCH_SESSION" ]; then`), 1,
		},
		{
			"keys, an expired token and a failed token refuse a restart rather than ask",
			pattern(`(?m)ccy_unattended_stop (ssh-passphrase-needed "an SSH key needs|token-expired \\$|token-invalid \\$)`), 3,
		},
		{"the image sets CLAUDE_CODE_DISABLE_AGENT_VIEW=1", strings.Count(dockerfile, "ENV CLAUDE_CODE_DISABLE_AGENT_VIEW=1\n"), 1},
		{
			"the image leaves background tasks on",
			len(regexp.MustCompile(`CLAUDE_CODE_DISABLE_BACKGROUND_TASKS|disableBackgroundTasks`).FindAllString(dockerfile, -1)), 0,
		},
	} {
		if c.got != c.want {
			t.Errorf("%s: found %d, want %d", c.what, c.got, c.want)
		}
	}

	// Every prompt the launcher itself holds on the launch path must fall where a restart's stdin is
	// /dev/null: after the restart mark is read and before the terminal is handed back, which is
	// before the container runs. The libraries' prompts are reached only through launcher calls
	// inside the window, so the closed stdin covers them too.
	at := func(match func(string) bool) int { return indexOfLine(lines, 0, match) }
	marker := at(func(l string) bool { return l == "ccy_restart_marker_take || exit 1" })
	restore := at(func(l string) bool { return strings.Contains(l, `exec <&"$CCY_RESTART_TTY_FD"`) })
	run := at(func(l string) bool {
		return strings.Contains(l, `CLAUDE_CODE_OAUTH_TOKEN="$CLAUDE_OAUTH_TOKEN" GH_TOKEN="$GH_TOKEN" ccy_agent_container run $DOCKER_FLAGS --rm`)
	})

	if marker < 0 || restore < 0 || run < 0 || restore > run {
		t.Fatalf("the restart window is not where it must be: mark at %d, terminal back at %d, container run at %d", marker, restore, run)
	}

	prompts := regexp.MustCompile(`read -r?p `)
	inside := 0

	for i, l := range lines[:run] {
		if !prompts.MatchString(l) {
			continue
		}

		if i <= marker || i >= restore {
			t.Errorf("prompt outside the closed-stdin window at launcher line %d", i+1)
		}

		inside++
	}

	if inside == 0 {
		t.Error("the launch path holds no prompt at all: the window check would prove nothing")
	}

	chain := func(re string) int {
		return at(func(l string) bool { return regexp.MustCompile(re).MatchString(l) })
	}
	noNetwork := chain(`^elif \[\[ "\$NO_NETWORK_MODE" = true \]\]; then$`)
	restart := chain(`^elif \[\[ -n "\$CCY_RESTART_RELAUNCH_SESSION" \|\| "\$\{CCY_NO_PROJECT_NETWORK:-\}" = true \]\]; then$`)
	detect := chain(`# No network flags - check for persisted network preference first`)

	if noNetwork < 0 || restart < 0 || detect < 0 || noNetwork >= restart || restart >= detect {
		t.Errorf("the network chain has a restart branch between --no-network and detection: %d %d %d", noNetwork, restart, detect)
	}
}
