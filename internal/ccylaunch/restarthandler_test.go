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
)

// The launcher's own ccy_handle_restart_exit is lifted out of the launcher, so its real text runs,
// and driven under set -e in a throwaway project holding the launch state a launcher that got this
// far would hold. The stand-in launcher it execs records its argv and environment. The handler
// reaches the request only through the Go front (--checkout-file), which is built here.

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

func TestAValidRestartUpdatesTheImageAndRelaunchesTheSession(t *testing.T) {
	w := newHandlerWorld(t)
	good := goodRequest(t)
	manual := "ccy --resume " + restartSID

	ok := w.run(handlerCase{name: "ok", body: good, update: "0", args: []string{"--token", "work", "-c"}})
	wantResult(t, "a valid request updates, execs the launcher and consumes the file", ok, "rc=0 update=1 exec=true request=gone")

	if got, want := w.argv("ok"), "--token|"+w.token+"|--no-ssh|--resume|"+restartSID; got != want {
		t.Errorf("the relaunch carries the token file the session used, not the name it was given: %q, want %q", got, want)
	}

	for what, tc := range map[string]struct{ file, want string }{
		"the update was of the launcher's image":                                     {"ok.updates", "img:tag"},
		"the relaunch arguments went through ccy-teams restart-args for the session": {"ok.argv.teams", "internal restart-args ccy-named"},
		"the relaunch is marked unattended with its stdin closed":                    {"ok.argv.env", "marker=" + restartSID + " passphrase-file=unset stdin-is-null=yes"},
		"this launch's staged files are cleaned before the exec":                     {"ok.cleanups", "cleaned"},
	} {
		if got := strings.TrimSpace(fileText(t, filepath.Join(w.root, tc.file))); got != tc.want {
			t.Errorf("%s: %q, want %q", what, got, tc.want)
		}
	}

	if got := strings.Count(fileText(t, filepath.Join(w.root, "history-ok", w.onlyFile("history-ok"))), "\n"); got != 1 {
		t.Errorf("the budget history is created in its own directory with one entry, got %d", got)
	}

	// exec hands the relaunch this launch's exported state: the key staging directory names a
	// directory the cleanup just removed, and the token values are re-derived from the --token file.
	// The compose pair stays: the first launch started that stack, so the resumed session offers to stop it.
	got := w.run(handlerCase{name: "inherit", body: good, update: "0"},
		"CCY_KEY_STAGE_DIR="+filepath.Join(w.root, "gone-stage"), "CLAUDE_CODE_OAUTH_TOKEN=tok-value", "GH_TOKEN=gh-value",
		"CCY_COMPOSE_WAS_STARTED=true", "CCY_COMPOSE_CMD=podman-compose")
	wantResult(t, "a relaunch with this launch's state exported still execs", got, "rc=0 update=1 exec=true request=gone")

	if got := strings.TrimSpace(fileText(t, w.path("inherit.argv", ".inherit"))); got != "stage=unset oauth=unset gh=unset compose=true/podman-compose" {
		t.Errorf("the relaunch inherits no staging directory and no token value, but keeps compose: %q", got)
	}

	// A launch where every choice was made at a prompt: none of them is in the original argv.
	key := newKeyWorldIn(t, w.restartWorld).key("key-open")
	asked := w.run(handlerCase{
		name: "asked", body: good, update: "0", args: []string{"--max-age", "3d"},
		env: []string{"HC_KEYS=" + key, "HC_NETWORK=proj-net", "HC_443=1"},
	})
	wantResult(t, "an interactive launch relaunches with nobody there", asked, "rc=0 update=1 exec=true request=gone")

	want := "--token|" + w.token + "|--ssh-key|" + key + "|--github-443|--network|proj-net|--max-age|3d|--resume|" + restartSID
	if got := w.argv("asked"); got != want {
		t.Errorf("the relaunch carries the token, key, 443 mode and network chosen at the prompts: %q, want %q", got, want)
	}

	again := w.run(handlerCase{
		name: "again", body: good, update: "0", args: strings.Split(w.argv("asked"), "|"),
		env: []string{"HC_KEYS=" + key, "HC_NETWORK=proj-net", "HC_443=1"},
	})
	wantResult(t, "a restart of a restart", again, "rc=0 update=1 exec=true request=gone")

	if w.argv("again") != w.argv("asked") {
		t.Errorf("a restart of a restart relaunches with the same arguments, not a growing list: %q vs %q", w.argv("again"), w.argv("asked"))
	}

	sentinel := w.restartWorld.run(`printf '%s' "$SSH_AGENT_SENTINEL"`, nil).stdout
	w.run(handlerCase{name: "agent", body: good, update: "0", env: []string{"HC_KEYS=" + sentinel, "HC_NO_NETWORK=true"}})

	if got, want := w.argv("agent"), "--token|"+w.token+"|--ssh-agent|--no-network|--resume|"+restartSID; got != want {
		t.Errorf("a forwarded agent and --no-network are carried: %q, want %q", got, want)
	}

	if !strings.Contains(w.stderr("ok"), "Updating Claude Code in img:tag") || manual == "" {
		t.Errorf("the handler must say it is updating the image: %q", w.stderr("ok"))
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

func TestARestartThatCannotRunUnattendedStopsBeforeAnyUpdate(t *testing.T) {
	w := newHandlerWorld(t)
	good := goodRequest(t)
	manual := "ccy --resume " + restartSID

	keys := newKeyWorldIn(t, w.restartWorld)
	locked := keys.key("key-locked")

	// 88 is the unattended stop: a refusal keeps the session's record for the next restore.
	res := w.run(handlerCase{name: "locked", body: good, update: "0", env: []string{"HC_KEYS=" + locked}})
	wantResult(t, "a key that needs a passphrase stops the restart before the budget or an update", res, "rc=88 update=0 exec=false request=gone")

	if e := w.stderr("locked"); !strings.Contains(e, locked) || !strings.Contains(e, manual) {
		t.Errorf("the stop must name the key and the manual resume: %q", e)
	}

	if _, err := os.Stat(w.path("history-locked", "")); err == nil {
		t.Error("a refused restart spent budget")
	}

	pp := w.path("pp-file", "")
	res = w.run(handlerCase{name: "ppfile", body: good, update: "0", env: []string{"HC_KEYS=" + locked, "HC_PP_FILE=" + pp}})
	wantResult(t, "the same key with a server restore's passphrase file relaunches", res, "rc=0 update=1 exec=true request=gone")

	if got := strings.TrimSpace(fileText(t, w.path("ppfile.argv", ".env"))); got != "marker="+restartSID+" passphrase-file="+pp+" stdin-is-null=yes" {
		t.Errorf("the file's path is handed on, never its content: %q", got)
	}

	res = w.run(handlerCase{name: "notoken", body: good, update: "0", env: []string{"HC_TOKEN="}})
	wantResult(t, "a session with no token on record stops before the budget or an update", res, "rc=1 update=0 exec=false request=gone")

	if !strings.Contains(w.stderr("notoken"), manual) {
		t.Errorf("the stop must name the manual resume: %q", w.stderr("notoken"))
	}

	res = w.run(handlerCase{name: "budget", body: good, update: "0", history: 3})
	wantResult(t, "an exhausted budget stops the restart before any update", res, "rc=88 update=0 exec=false request=gone")

	if !strings.Contains(w.stderr("budget"), manual) {
		t.Errorf("the budget stop must name the manual resume: %q", w.stderr("budget"))
	}

	res = w.run(handlerCase{name: "nohist", body: good, update: "0", env: []string{"HC_HISTORY_DIR=" + keys.key("key-open") + "/history"}})
	wantResult(t, "a history directory that cannot be created stops the restart", res, "rc=1 update=0 exec=false request=gone")

	res = w.run(handlerCase{name: "updfail", body: good, update: "1"})
	wantResult(t, "a failed image update stops the restart, no relaunch", res, "rc=1 update=1 exec=false request=gone")

	res = w.run(handlerCase{name: "builderfail", body: good, update: "0", env: []string{"HC_BUILDER_FAILS=1"}})
	wantResult(t, "a relaunch-args builder that fails part way stops the restart", res, "rc=1 update=0 exec=false request=gone")

	if !strings.Contains(w.stderr("builderfail"), "could not build the relaunch arguments") {
		t.Errorf("the stop must say it could not build the relaunch arguments: %q", w.stderr("builderfail"))
	}
}

func TestAnUnusableRestartRequestIsNotARestart(t *testing.T) {
	w := newHandlerWorld(t)
	good := goodRequest(t)

	res := w.run(handlerCase{name: "nofile", body: "-", update: "0"})
	wantResult(t, "status 75 with no file is not a restart", res, "rc=0 update=0 exec=false request=gone")

	if !strings.Contains(w.stderr("nofile"), "not a restart") {
		t.Errorf("it must say so: %q", w.stderr("nofile"))
	}

	// A container can put a link at the request, or at the directory above it: the front copies
	// nothing through it, and the host file the link names is never read as a request nor removed.
	hostState := w.path("host-state", "")
	if err := os.MkdirAll(hostState, 0o750); err != nil {
		t.Fatal(err)
	}

	hostFile := filepath.Join(hostState, "restart-request.json")
	if err := rootfs.WriteFile(hostFile, []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}

	res = w.run(handlerCase{name: "link", body: good, update: "0", link: hostFile})
	wantResult(t, "a link at the request: not a restart, the link only is discarded", res, "rc=0 update=0 exec=false request=gone")

	res = w.run(handlerCase{name: "statelink", body: good, update: "0", dirLink: hostState})
	wantResult(t, "a linked state directory: refused, nothing removed through it", res, "rc=1 update=0 exec=false request=present")

	if _, err := os.Stat(hostFile); err != nil {
		t.Errorf("the host file behind a link was removed: %v", err)
	}

	res = w.run(handlerCase{name: "bad", body: "not json", update: "0"})
	wantResult(t, "status 75 with a bad file: not a restart, the file is discarded", res, "rc=0 update=0 exec=false request=gone")
}
