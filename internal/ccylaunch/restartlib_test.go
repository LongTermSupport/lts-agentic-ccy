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
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// A supervisor inside the container can ask for a restart: it writes a JSON request file and exits
// 75, and the launcher acts on it on the host. The file is container-controlled input that ends up
// in a relaunch argv, so each refusal here is a way a bad or stale file could otherwise start a
// session, and the budget is what stops a crash loop relaunching for ever.

const (
	restartSID = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	restartOld = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	restartNow = "1790000100"
)

const restartPrelude = `set -uo pipefail
for lib in common-pure ssh-handling session-registry restart-request; do
    source "$LIB/$lib.bash"
done
`

type restartWorld struct {
	t    *testing.T
	root string
	lib  string
}

func newRestartWorld(t *testing.T) *restartWorld {
	t.Helper()

	lib := filepath.Join(launcherDir(t), "lib")
	for _, f := range []string{"common-pure", "ssh-handling", "session-registry", "restart-request", "unattended-stop"} {
		fileText(t, filepath.Join(lib, f+".bash"))
	}

	return &restartWorld{t: t, root: t.TempDir(), lib: lib}
}

// run runs script after the libraries are sourced, with stdin closed and no inherited agent.
func (w *restartWorld) run(script string, env []string, args ...string) bashResult {
	w.t.Helper()

	file := filepath.Join(w.root, "script.bash")
	if err := rootfs.WriteFile(file, []byte(restartPrelude+script), 0o600); err != nil {
		w.t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", append([]string{file}, args...)...)

	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "SSH_AUTH_SOCK=") && !strings.HasPrefix(kv, "CCY_RESTART_RELAUNCH") {
			cmd.Env = append(cmd.Env, kv)
		}
	}

	cmd.Env = append(cmd.Env, append([]string{"LIB=" + w.lib}, env...)...)

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	res := bashResult{}

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("bash did not run: %v", err)
		}

		if ctx.Err() != nil {
			w.t.Fatalf("the run did not end in %s: something waited for input\nstdout %q", testbound.Wait, out.String())
		}

		res.code = exit.ExitCode()
	}

	res.stdout, res.stderr = out.String(), errOut.String()

	return res
}

func (w *restartWorld) file(name, content string) string {
	w.t.Helper()

	path := filepath.Join(w.root, name)
	if err := rootfs.WriteFile(path, []byte(content), 0o600); err != nil {
		w.t.Fatal(err)
	}

	return path
}

func TestARestartRequestIsReadOnlyWhenFreshAndWellFormed(t *testing.T) {
	t.Parallel()

	w := newRestartWorld(t)
	upper := strings.ToUpper(restartSID)

	big := `{"session_id": "` + restartSID + `", "requested_at": 1790000000, "reason": "` + strings.Repeat("x", 9000) + `"}`
	if err := os.Mkdir(filepath.Join(w.root, "dir.json"), 0o700); err != nil {
		t.Fatal(err)
	}

	good := w.file("good.json", `{"session_id": "`+restartSID+`", "reason": "max age", "plugin": "restart", "requested_at": 1790000000.5}`)
	if err := os.Symlink(good, filepath.Join(w.root, "link.json")); err != nil {
		t.Fatal(err)
	}

	sid := func(id string) string { return `{"session_id": "` + id + `", "requested_at": 1790000000}` }

	cases := []struct {
		name, file string
		code       int
		want       string
		why        string
	}{
		{"a well-formed fresh request yields the session id", good, 0, restartSID, ""},
		{"no file is status 2, not an error", filepath.Join(w.root, "absent.json"), 2, "", ""},
		{"an upper-case uuid is accepted", w.file("upper.json", sid(upper)), 0, upper, ""},
		{"malformed JSON", w.file("notjson.json", "not json at all"), 1, "", "not valid JSON"},
		{"a non-object", w.file("array.json", `["`+restartSID+`"]`), 1, "", ""},
		{"an empty file", w.file("empty.json", ""), 1, "", "0 bytes"},
		{"a missing session id", w.file("nosid.json", `{"requested_at": 1790000000}`), 1, "", ""},
		{"a session id shaped like an option", w.file("opt.json", sid("--dangerously-skip-permissions")), 1, "", "not a Claude session id"},
		{"a session id with trailing text", w.file("trail.json", sid(restartSID+"; id")), 1, "", ""},
		{"a session id with a trailing newline", w.file("nl.json", sid(restartSID+`\n`)), 1, "", ""},
		{"a non-string session id", w.file("num.json", `{"session_id": 12345, "requested_at": 1790000000}`), 1, "", "not a fresh, well-formed request"},
		{"a stale request", w.file("stale.json", `{"session_id": "`+restartSID+`", "requested_at": 1789990000}`), 1, "", "not a fresh, well-formed request"},
		{"a request from the future", w.file("future.json", `{"session_id": "`+restartSID+`", "requested_at": 1790009999}`), 1, "", "not a fresh, well-formed request"},
		{"a missing timestamp", w.file("notime.json", `{"session_id": "`+restartSID+`"}`), 1, "", ""},
		{"a string timestamp", w.file("strtime.json", `{"session_id": "`+restartSID+`", "requested_at": "1790000000"}`), 1, "", "not a fresh, well-formed request"},
		{"an oversize file", w.file("big.json", big), 1, "", "bytes (allowed"},
		{"a symlink", filepath.Join(w.root, "link.json"), 1, "", "symlink"},
		{"a directory", filepath.Join(w.root, "dir.json"), 1, "", "not a regular file"},
		{"an empty path (the front copies nothing out when there is no file)", "", 2, "", ""},
	}

	for _, tc := range cases {
		res := w.run(`ccy_restart_request_read "$1" "$2"`, nil, tc.file, restartNow)
		if res.code != tc.code || strings.TrimSuffix(res.stdout, "\n") != tc.want {
			t.Errorf("%s: exit %d stdout %q, want exit %d stdout %q\n%s", tc.name, res.code, res.stdout, tc.code, tc.want, res.stderr)
		}

		if tc.code == 1 && (res.stderr == "" || !strings.Contains(res.stderr, tc.why)) {
			t.Errorf("%s: a refusal must say why on stderr (%q): %q", tc.name, tc.why, res.stderr)
		}
	}

	// A reason full of control characters must not reach the terminal raw.
	esc := w.file("esc.json", `{"session_id": "`+restartSID+`", "requested_at": 1790000000, "reason": "a\u001b[31mred"}`)
	if res := w.run(`ccy_restart_request_read "$1" "$2"`, nil, esc, restartNow); strings.ContainsRune(res.stderr, 0x1b) {
		t.Errorf("a control character in the reason reached stderr raw: %q", res.stderr)
	}
}

func TestTheRestartBudgetRefusesTheOneAfterTheLimit(t *testing.T) {
	t.Parallel()

	w := newRestartWorld(t)
	hist := filepath.Join(w.root, "hist")

	take := func(path, now, limit, window string) bashResult {
		return w.run(`ccy_restart_budget_take "$@"`, nil, path, now, limit, window)
	}

	for i, now := range []string{"1000", "1100", "1200"} {
		if res := take(hist, now, "3", "600"); res.code != 0 {
			t.Fatalf("restart %d in a window: exit %d\n%s", i+1, res.code, res.stderr)
		}
	}

	res := take(hist, "1300", "3", "600")
	if res.code != 1 || !regexp.MustCompile(`3 .*600`).MatchString(res.stderr) {
		t.Errorf("the 4th restart in the window: exit %d, stderr %q, want it refused naming the limit", res.code, res.stderr)
	}

	if lines := strings.Count(fileText(t, hist), "\n"); lines != 3 {
		t.Errorf("a refusal recorded something: %d history lines, want 3", lines)
	}

	if res := take(hist, "1701", "3", "600"); res.code != 0 {
		t.Errorf("once the oldest ages out, one more must be allowed: exit %d\n%s", res.code, res.stderr)
	}

	aged := w.file("hist-edge", "1000\n1100\n1200\n")
	if res := take(aged, "1600", "3", "600"); res.code != 0 {
		t.Errorf("an entry exactly one window old has aged out: exit %d\n%s", res.code, res.stderr)
	}

	if res := take(w.file("hist-zero", ""), "1000", "3", "0"); res.code != 1 || !strings.Contains(res.stderr, "at least 1 second") {
		t.Errorf("a window of 0: exit %d %q, want it refused as under a second", res.code, res.stderr)
	}

	if res := take(w.file("hist-corrupt", "garbage\n"), "1000", "3", "600"); res.code != 1 || !strings.Contains(res.stderr, "corrupt") {
		t.Errorf("a corrupt history: exit %d %q, want it refused as corrupt", res.code, res.stderr)
	}

	for name, tc := range map[string]struct{ path, limit string }{
		"a corrupt history is an error, not a free pass": {w.file("hist2", "garbage\n"), "3"},
		"a limit of 0 refuses every restart":             {filepath.Join(w.root, "hist3"), "0"},
		"a non-numeric limit is an error":                {filepath.Join(w.root, "hist4"), "abc"},
		"an unwritable history is an error":              {filepath.Join(w.root, "nodir", "hist5"), "3"},
	} {
		if res := take(tc.path, "1000", tc.limit, "600"); res.code != 1 {
			t.Errorf("%s: exit %d, want 1", name, res.code)
		}
	}
}

// joinedWords runs a function that writes NUL-separated words and renders each with a bar after it.
const joinedWords = `fn="$1"; shift
tmp=$(mktemp)
"$fn" "$@" >"$tmp" 2>/dev/null
rc=$?
if [ "$rc" -ne 0 ]; then printf 'rc=%s' "$rc"; exit 0; fi
mapfile -d '' -t out <"$tmp"
for a in "${out[@]}"; do printf '%s|' "$a"; done
`

func TestTheRelaunchArgumentsCarryTheSessionAndNothingStale(t *testing.T) {
	t.Parallel()

	w := newRestartWorld(t)
	resume := "--resume|" + restartSID + "|"

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no args: just --resume <id>", nil, resume},
		{"--continue is replaced", []string{"--continue", "--model", "opus"}, "--model|opus|" + resume},
		{"-c is replaced", []string{"-c"}, resume},
		{"an old --resume <id> is replaced, id and all", []string{"--resume", restartOld}, resume},
		{"after -- the id of a replaced -r goes with it", []string{"--", "-r", restartOld}, "--|" + resume},
		{"-r <id> is replaced", []string{"-r", restartOld}, resume},
		{"--resume=<id> is replaced", []string{"--resume=" + restartOld}, resume},
		{"a bare --resume does not eat the next option", []string{"--resume", "--model", "opus"}, "--model|opus|" + resume},
		{"ccy options that are not launch choices are kept", []string{"--supervise", "--engine", "podman", "--max-age", "3d", "-c"}, "--supervise|--engine|podman|--max-age|3d|" + resume},
		{"launch choices are taken out", []string{"--token", "work", "--ssh-key", "/k", "--ssh-agent", "--no-ssh", "--network", "n", "--no-network", "--github-443", "--supervise"}, "--supervise|" + resume},
		{"a launch choice after -- is claude's and stays", []string{"--", "--token", "x"}, "--|--token|x|" + resume},
		{"one-shot options are dropped", []string{"--rebuild=claude", "--debug"}, resume},
		{"--prompt and its text are dropped", []string{"--prompt", "do the thing"}, resume},
		{"a bare opening message is dropped", []string{"fix the bug"}, resume},
		{"an unknown flag's value is kept", []string{"--model", "opus"}, "--model|opus|" + resume},
		{"after -- resume flags are still replaced", []string{"--", "--continue", "--model", "opus"}, "--|--model|opus|" + resume},
		{"after -- a literal word is kept", []string{"--", "keep me"}, "--|keep me|" + resume},
		{"--session-id is dropped (it conflicts with --resume)", []string{"--session-id", restartOld}, resume},
		{"an argument with a newline survives", []string{"--model", "a\nb"}, "--model|a\nb|" + resume},
	}

	for _, tc := range cases {
		res := w.run(joinedWords, nil, append([]string{"ccy_restart_relaunch_args", restartSID}, tc.args...)...)
		if res.stdout != tc.want {
			t.Errorf("%s: got %q, want %q\n%s", tc.name, res.stdout, tc.want, res.stderr)
		}
	}

	if res := w.run(`ccy_restart_relaunch_args "not-a-uuid"`, nil); res.code != 1 || res.stdout != "" {
		t.Errorf("a malformed session id: exit %d stdout %q, want it refused with no output", res.code, res.stdout)
	}
}

func TestTheRelaunchCarriesTheChoicesTheSessionRanWith(t *testing.T) {
	t.Parallel()

	w := newRestartWorld(t)
	sentinel := w.run(`printf '%s' "$SSH_AGENT_SENTINEL"`, nil).stdout

	if sentinel == "" {
		t.Fatal("ssh-handling.bash defines no SSH_AGENT_SENTINEL")
	}

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"a token, a key and a network become the launcher's options", []string{"/t/work.2027-01-01.token", "0", "false", "proj-net", "/k/id"}, "--token|/t/work.2027-01-01.token|--ssh-key|/k/id|--network|proj-net|"},
		{"no keys is --no-ssh, so the key picker is not offered", []string{"/t/w", "0", "false", ""}, "--token|/t/w|--no-ssh|"},
		{"the agent sentinel is --ssh-agent, beside a key file", []string{"/t/w", "0", "false", "", sentinel, "/k/id"}, "--token|/t/w|--ssh-agent|--ssh-key|/k/id|"},
		{"443 mode is carried", []string{"/t/w", "1", "false", ""}, "--token|/t/w|--no-ssh|--github-443|"},
		{"--no-network is carried, and outranks a network name", []string{"/t/w", "0", "true", "proj-net"}, "--token|/t/w|--no-ssh|--no-network|"},
		{"a value with a space or a newline survives", []string{"/t/a b", "0", "false", "", "/k/x\ny"}, "--token|/t/a b|--ssh-key|/k/x\ny|"},
		{"no token is refused, not relaunched into the token picker", []string{"", "0", "false", ""}, "rc=1"},
		{"a 443 state other than 0/1 is refused", []string{"/t/w", "yes", "false", ""}, "rc=1"},
		{"a no-network state other than true/false is refused", []string{"/t/w", "0", "1", ""}, "rc=1"},
		{"an empty key entry is refused", []string{"/t/w", "0", "false", "", ""}, "rc=1"},
	}

	for _, tc := range cases {
		res := w.run(joinedWords, nil, append([]string{"ccy_restart_choice_args"}, tc.args...)...)
		if res.stdout != tc.want {
			t.Errorf("%s: got %q, want %q\n%s", tc.name, res.stdout, tc.want, res.stderr)
		}
	}
}

func TestTheRestartMarkIsTakenOnlyAsASessionID(t *testing.T) {
	t.Parallel()

	w := newRestartWorld(t)

	mark := func(value string) string {
		script := `if [ "$1" != - ]; then export CCY_RESTART_RELAUNCH="$1"; fi
rc=0
ccy_restart_marker_take 2>/dev/null || rc=$?
printf 'rc=%s session=%s env=%s' "$rc" "$CCY_RESTART_RELAUNCH_SESSION" "${CCY_RESTART_RELAUNCH+set}"`

		return w.run(script, nil, value).stdout
	}

	for name, tc := range map[string]struct{ value, want string }{
		"an ordinary launch has no restart session":                    {"-", "rc=0 session= env="},
		"a restart's session id is taken and removed from the environ": {restartSID, "rc=0 session=" + restartSID + " env="},
		"a mark that is not a session id is refused":                   {"yes", "rc=1 session= env="},
	} {
		if got := mark(tc.value); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}

	manual := "ccy --resume " + restartSID

	res := w.run(`ccy_restart_marker_take`, []string{"CCY_RESTART_RELAUNCH=" + restartSID})
	if res.code != 0 || !strings.Contains(res.stderr, manual) {
		t.Errorf("a restart must say how to resume by hand (%q): exit %d %q", manual, res.code, res.stderr)
	}

	if res := w.run(`ccy_restart_marker_take`, []string{"CCY_RESTART_RELAUNCH=yes"}); res.code != 1 || !strings.Contains(res.stderr, "not to a Claude session id") {
		t.Errorf("a mark that is no session id: exit %d %q, want it refused and said so", res.code, res.stderr)
	}

	refuse := w.run(`ccy_restart_refuse "$1" "a test reason"`, nil, restartSID)
	if !strings.Contains(refuse.stderr, "a test reason") || !strings.Contains(refuse.stderr, manual) {
		t.Errorf("ccy_restart_refuse must give the reason and the manual resume %q: %q", manual, refuse.stderr)
	}
}

// keyWorld holds throwaway keys and an agent.
type keyWorld struct {
	*restartWorld
	sock string
}

func newKeyWorld(t *testing.T) *keyWorld {
	t.Helper()

	return newKeyWorldIn(t, newRestartWorld(t))
}

// newKeyWorldIn adds the throwaway keys and an agent to a restart world.
func newKeyWorldIn(t *testing.T, rw *restartWorld) *keyWorld {
	t.Helper()

	for _, tool := range []string{"ssh-keygen", "ssh-agent", "ssh-add"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("%s is not installed; the key cases drive the real OpenSSH tools: %v", tool, err)
		}
	}

	w := &keyWorld{restartWorld: rw}
	w.sock = filepath.Join(w.root, "agent.sock")

	for name, pass := range map[string]string{"key-open": "", "key-locked": "fixture words 1", "key-other": "fixture words 2", "key-held2": "fixture words 3"} {
		cmd := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", pass, "-C", "", "-f", filepath.Join(w.root, name))
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen %s: %v\n%s", name, err, raw)
		}
	}

	raw, err := exec.CommandContext(t.Context(), "ssh-agent", "-s", "-a", w.sock).Output()
	if err != nil {
		t.Fatal(err)
	}

	pid := regexp.MustCompile(`SSH_AGENT_PID=([0-9]+)`).FindSubmatch(raw)
	if pid == nil {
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

	return w
}

func (w *keyWorld) key(name string) string { return filepath.Join(w.root, name) }

// load puts a key into the agent; a passphrase key is answered by a helper that knows its words.
func (w *keyWorld) load(name, words string) {
	w.t.Helper()

	askpass := filepath.Join(w.root, "askpass")
	if err := rootfs.WriteFile(askpass, []byte("#!/bin/sh\necho '"+words+"'\n"), 0o700); err != nil {
		w.t.Fatal(err)
	}

	cmd := exec.CommandContext(w.t.Context(), "ssh-add", "-q", w.key(name))
	cmd.Env = append(os.Environ(), "SSH_AUTH_SOCK="+w.sock, "SSH_ASKPASS="+askpass, "SSH_ASKPASS_REQUIRE=force")

	if raw, err := cmd.CombinedOutput(); err != nil {
		w.t.Fatalf("ssh-add %s: %v\n%s", name, err, raw)
	}
}

// unattended is ccy_restart_keys_unattended for these keys, with or without the agent in reach.
func (w *keyWorld) unattended(agent bool, passphraseFile string, keys ...string) bashResult {
	w.t.Helper()

	var env []string
	if agent {
		env = []string{"SSH_AUTH_SOCK=" + w.sock}
	}

	return w.run(`ccy_restart_keys_unattended "$@"`, env, append([]string{passphraseFile}, keys...)...)
}

// forwarded is the keys the launch would forward, which the check and the launch decide as one.
func (w *keyWorld) forwarded(keys ...string) string {
	w.t.Helper()

	return w.run(`ccy_agent_forward_select "$@" >/dev/null 2>&1; printf '%s' "${CCY_AGENT_FORWARD_KEYS[*]}"`,
		[]string{"SSH_AUTH_SOCK=" + w.sock}, keys...).stdout
}

func TestAKeyOpensUnattendedOnlyWhenNothingWaitsForItsPassphrase(t *testing.T) {
	t.Parallel()

	w := newKeyWorld(t)
	open, locked, other := w.key("key-open"), w.key("key-locked"), w.key("key-other")
	sentinel := w.run(`printf '%s' "$SSH_AGENT_SENTINEL"`, nil).stdout

	expect := func(what string, res bashResult, code int) {
		t.Helper()

		if res.code != code {
			t.Errorf("%s: exit %d, want %d\n%s", what, res.code, code, res.stderr)
		}
	}

	expect("a key without a passphrase", w.unattended(false, "", open), 0)
	expect("a forwarded agent needs nothing", w.unattended(false, "", sentinel), 0)
	expect("no keys need nothing", w.unattended(false, ""), 0)

	res := w.unattended(false, "", open, locked)
	expect("a key with a passphrase, nothing waiting for one", res, 1)

	if !strings.Contains(res.stderr, locked) || !strings.Contains(res.stderr, "ssh-add "+locked) {
		t.Errorf("the refusal must name the key and say to load it into the agent: %q", res.stderr)
	}

	expect("a named passphrase file (a server restore) lets it through", w.unattended(false, filepath.Join(w.root, "pp-file"), locked), 0)
	expect("a key that cannot be read", w.unattended(false, "", filepath.Join(w.root, "no-such-key")), 1)

	w.load("key-open", "")
	expect("a passphrase key the agent does not hold", w.unattended(true, "", locked), 1)

	w.load("key-locked", "fixture words 1")
	expect("a passphrase key the agent holds", w.unattended(true, "", locked), 0)

	pub := locked + ".pub"
	kept := fileText(t, pub)

	if err := os.Remove(pub); err != nil {
		t.Fatal(err)
	}

	expect("matched from the key file itself when no .pub is beside it", w.unattended(true, "", locked), 0)

	if err := rootfs.WriteFile(pub, []byte(kept), 0o600); err != nil {
		t.Fatal(err)
	}

	expect("another passphrase key beside it, not held", w.unattended(true, "", locked, other), 1)
	expect("no agent at all", w.unattended(false, "", locked), 1)
	expect("a held passphrase key beside one with no passphrase", w.unattended(true, "", locked, open), 0)
	expect("a held passphrase key beside --ssh-agent: the launch forwards no key then", w.unattended(true, "", locked, sentinel), 1)

	for what, tc := range map[string]struct {
		keys []string
		want string
	}{
		"the launch forwards the held key and mounts the other": {[]string{locked, open}, locked},
		"a held key beside one not held: nothing is forwarded":  {[]string{locked, other}, ""},
		"a held key beside --ssh-agent: nothing is forwarded":   {[]string{locked, sentinel}, ""},
	} {
		if got := w.forwarded(tc.keys...); got != tc.want {
			t.Errorf("%s: forwarded %q, want %q", what, got, tc.want)
		}
	}

	w.load("key-held2", "fixture words 3")

	if got, want := w.forwarded(locked, w.key("key-held2")), locked+" "+w.key("key-held2"); got != want {
		t.Errorf("two held passphrase keys are both forwarded: %q, want %q", got, want)
	}

	// A .pub that is another key's public half never makes ccy forward the key it sits beside.
	if err := rootfs.WriteFile(pub, []byte(fileText(t, w.key("key-held2.pub"))), 0o600); err != nil {
		t.Fatal(err)
	}

	spoof := w.unattended(true, "", locked)
	expect("a .pub naming another held key is not trusted", spoof, 1)

	if !strings.Contains(spoof.stderr, "key-locked.pub is not the public half") {
		t.Errorf("the refusal must say the .pub is not the key's: %q", spoof.stderr)
	}

	if got := w.forwarded(locked); got != "" {
		t.Errorf("nothing may be forwarded for a key whose .pub is another's: %q", got)
	}
}
