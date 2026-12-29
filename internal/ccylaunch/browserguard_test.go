package ccylaunch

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

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// Every agent-browser session name is its own daemon and its own browser, so an agent that starts a
// new session per task while the old ones still run piles up Chromium after Chromium. The guard sits
// between each browser command and the real binary and refuses a command that would start another
// session once the cap is reached. It runs here against a fake agent-browser that keeps its live
// sessions in a state file, with the behaviour measured on the real CLI: a repeated flag is
// last-wins, --session=NAME is rejected as an unknown command, and the session comes from the flag,
// else AGENT_BROWSER_SESSION, else the config file's session, else default.
const fakeAgentBrowser = `#!/usr/bin/env bash
set -euo pipefail
printf '%q ' "$@" >> "$FAKE_LOG"
echo >> "$FAKE_LOG"
json=0
flag_session=""
config=""
rest=()
while (( $# )); do
    case "$1" in
        --namespace|--headed) shift 2 ;;
        --config) config="$2"; shift 2 ;;
        --json) json=1; shift ;;
        --session) flag_session="$2"; shift 2 ;;
        --session=*) echo "Unknown command: $1" >&2; exit 1 ;;
        *) rest+=("$1"); shift ;;
    esac
done
session="default"
if [[ -n "$config" ]] && grep -q '^session=' "$config"; then
    session="$(grep '^session=' "$config" | cut -d= -f2)"
fi
session="${AGENT_BROWSER_SESSION:-$session}"
session="${flag_session:-$session}"
if [[ "${rest[*]:-}" == "session list" ]]; then
    date +%s%N >> "$FAKE_LOG.times"
    if [[ -n "${FAKE_LIST_JSON:-}" ]]; then echo "$FAKE_LIST_JSON"; exit 0; fi
    if [[ -n "${FAKE_LIST_FAIL:-}" ]]; then echo '{"success":false,"error":"daemon socket dir unreadable"}'; exit 1; fi
    if [[ -n "${FAKE_LIST_GARBAGE:-}" ]]; then echo "Active sessions:"; exit 0; fi
    lingering=()
    if [[ -f "$FAKE_STATE.linger" ]]; then
        n="$(cat "$FAKE_STATE.linger")"
        if (( n > 0 )); then
            lingering=(closing-one)
            echo $((n - 1)) > "$FAKE_STATE.linger"
        fi
    fi
    mapfile -t live < "$FAKE_STATE"
    all=("${live[@]}" "${lingering[@]}")
    if (( ${#all[@]} )); then
        printf '%s\n' "${all[@]}" | jq -R . | jq -cs '{success:true,data:{sessions:.}}'
    else
        echo '{"success":true,"data":{"sessions":[]}}'
    fi
    exit 0
fi
if [[ "${rest[*]:-}" == "session" ]]; then
    if [[ -n "${FAKE_TARGET_FAIL:-}" ]]; then echo "no daemon to ask" >&2; exit 1; fi
    if [[ -n "${FAKE_TARGET_JSON:-}" ]]; then echo "$FAKE_TARGET_JSON"; exit 0; fi
    if (( json )); then jq -cn --arg s "$session" '{data:{session:$s},success:true}'; else echo "$session"; fi
    exit 0
fi
if ! grep -qxF -- "$session" "$FAKE_STATE"; then echo "$session" >> "$FAKE_STATE"; fi
echo "$session ${rest[*]:-}" >> "$FAKE_LOG.launch"
echo "ran: ${rest[*]:-}"
exit "${FAKE_EXIT:-0}"
`

type guardWorld struct {
	t                                  *testing.T
	root, guard, fake, state, log, cfg string
}

type guardRun struct {
	rc       int
	out, err string
	launched bool
	log      string
}

func newGuardWorld(t *testing.T) *guardWorld {
	t.Helper()

	for _, tool := range []string{"jq", "bash"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("%s is not installed; the fake agent-browser needs it: %v", tool, err)
		}
	}

	root := t.TempDir()
	w := &guardWorld{
		t: t, root: root, guard: filepath.Join(launcherDir(t), "agent-browser-session-guard"),
		fake: filepath.Join(root, "fake-agent-browser"), state: filepath.Join(root, "state"),
		log: filepath.Join(root, "log"), cfg: filepath.Join(root, "cfg"),
	}

	fileText(t, w.guard)

	if err := rootfs.WriteFile(w.fake, []byte(fakeAgentBrowser), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(w.cfg, []byte("session=task-a\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	return w
}

// reset starts a case with exactly these sessions live.
func (w *guardWorld) reset(live ...string) {
	w.t.Helper()

	state := ""
	for _, s := range live {
		state += s + "\n"
	}

	for path, text := range map[string]string{w.state: state, w.log: "", w.log + ".launch": "", w.log + ".times": ""} {
		if err := rootfs.WriteFile(path, []byte(text), 0o600); err != nil {
			w.t.Fatal(err)
		}
	}

	if err := os.RemoveAll(w.state + ".linger"); err != nil {
		w.t.Fatal(err)
	}
}

func (w *guardWorld) linger(n string) {
	w.t.Helper()

	if err := rootfs.WriteFile(w.state+".linger", []byte(n+"\n"), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// run runs the guard as the headless wrapper would, the caller's words after the --.
func (w *guardWorld) run(env []string, args ...string) guardRun {
	w.t.Helper()

	return w.runAs("agent-browser-headless", []string{"--namespace", "headless", "--headed", "false"}, env, args...)
}

func (w *guardWorld) runAs(wrapper string, wrapperFlags, env []string, args ...string) guardRun {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	argv := append([]string{w.guard, wrapper, w.fake}, wrapperFlags...)
	argv = append(append(argv, "--"), args...)

	cmd := exec.CommandContext(ctx, "bash", argv...)
	cmd.Env = append(os.Environ(), append([]string{"FAKE_STATE=" + w.state, "FAKE_LOG=" + w.log}, env...)...)

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	res := guardRun{}

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("the guard did not run: %v", err)
		}

		if ctx.Err() != nil {
			w.t.Fatalf("the guard did not end in time:\n%s", errOut.String())
		}

		res.rc = exit.ExitCode()
	}

	res.out, res.err = strings.TrimSuffix(out.String(), "\n"), errOut.String()
	res.launched = strings.TrimSpace(fileText(w.t, w.log+".launch")) != ""
	res.log = fileText(w.t, w.log)

	return res
}

type guardCase struct {
	name  string
	live  []string
	env   []string
	args  []string
	want  string // "ran <command text>", "refused", "owned", "loud", "starts-nothing" or "listed"
	needs []string
}

func (w *guardWorld) check(c guardCase) {
	w.t.Helper()

	w.reset(c.live...)

	for i, a := range c.args {
		c.args[i] = strings.ReplaceAll(a, "{cfg}", w.cfg)
	}

	res := w.run(c.env, c.args...)
	ok := false

	parts := strings.SplitN(c.want, " ", 2)
	text := ""

	if len(parts) == 2 {
		text = parts[1]
	}

	switch parts[0] {
	case "ran":
		ok = res.rc == 0 && res.out == "ran: "+text
	case "refused":
		ok = res.rc == 3 && res.out == "" && !res.launched
	case "owned":
		ok = res.rc == 2 && res.out == "" && !res.launched && strings.Contains(res.err, "set by agent-browser-headless itself")
	case "loud":
		ok = res.rc == 1 && res.out == "" && !res.launched && res.err != ""
	case "starts-nothing":
		ok = res.rc != 0 && !res.launched
	case "listed":
		ok = res.rc == 0 && strings.Contains(res.out, "task-a")
	}

	for _, needle := range c.needs {
		ok = ok && strings.Contains(res.err, needle)
	}

	if !ok {
		w.t.Errorf("%s: rc=%d stdout=%q stderr=%q launched=%v, want %s %v", c.name, res.rc, res.out, res.err, res.launched, c.want, c.needs)
	}
}

func TestTheGuardLetsAnyoneStartTheFirstSessionAndReuseALiveOne(t *testing.T) {
	t.Parallel()

	w := newGuardWorld(t)
	open := "open https://example.com"

	for _, c := range []guardCase{
		{name: "first open on the default session", args: []string{"open", "https://example.com"}, want: "ran " + open},
		{name: "first open on a named session", args: []string{"--session", "task-a", "open", "https://example.com"}, want: "ran " + open},
		{name: "second open on default reuses it", live: []string{"default"}, args: []string{"open", "https://example.com"}, want: "ran " + open},
		{name: "--session naming the live session", live: []string{"task-a"}, args: []string{"--session", "task-a", "snapshot", "-i"}, want: "ran snapshot -i"},
		{name: "AGENT_BROWSER_SESSION naming the live session", live: []string{"task-a"}, env: []string{"AGENT_BROWSER_SESSION=task-a"}, args: []string{"get", "url"}, want: "ran get url"},
		{name: "a repeated --session whose last value is the open one is reuse", live: []string{"task-a"}, args: []string{"--session", "task-b", "--session", "task-a", "open", "https://example.com"}, want: "ran " + open},
		{name: "a --config naming the open session is reuse (the probes see it too)", live: []string{"task-a"}, args: []string{"--config", "{cfg}", "open", "https://example.com"}, want: "ran " + open},
	} {
		w.check(c)
	}
}

func TestTheGuardRefusesANewSessionWhileOneIsLive(t *testing.T) {
	t.Parallel()

	w := newGuardWorld(t)
	open := []string{"open", "https://example.com"}

	for _, c := range []guardCase{
		{
			name: "export lost, command falls back to default", live: []string{"task-a"}, args: open, want: "refused",
			needs: []string{"task-a", "agent-browser-headless --session task-a <command>", "agent-browser-headless --session task-a close"},
		},
		{name: "a new --session name", live: []string{"default"}, args: append([]string{"--session", "task-b"}, open...), want: "refused", needs: []string{"default"}},
		{name: "a repeated --session: the last one wins, as in the CLI", live: []string{"task-a"}, args: append([]string{"--session", "task-a", "--session", "task-b"}, open...), want: "refused", needs: []string{"task-a"}},
		{name: "--session=name starts nothing (the CLI rejects that form)", live: []string{"task-a"}, args: append([]string{"--session=task-b"}, open...), want: "starts-nothing"},
		{name: "--session after the command", live: []string{"default"}, args: append(append([]string{}, open...), "--session", "task-b"), want: "refused", needs: []string{"default"}},
		{name: "a new AGENT_BROWSER_SESSION", live: []string{"default"}, env: []string{"AGENT_BROWSER_SESSION=task-c"}, args: open, want: "refused", needs: []string{"default"}},
		{name: "a non-open command also starts a browser", live: []string{"default"}, args: []string{"--session", "task-b", "get", "url"}, want: "refused", needs: []string{"default"}},
		{name: "a boolean flag before the command", live: []string{"default"}, args: []string{"--json", "--session", "task-b", "snapshot"}, want: "refused", needs: []string{"default"}},
		{name: "a value flag before the command", live: []string{"default"}, args: []string{"--session", "task-b", "--profile", "/tmp/p", "open", "https://example.com"}, want: "refused", needs: []string{"default"}},
		{name: "--session close is a session name, not the close command", live: []string{"default"}, args: append([]string{"--session", "close"}, open...), want: "refused", needs: []string{"default"}},
		{name: "a --profile value named skills", live: []string{"default"}, args: []string{"--profile", "skills", "open", "https://example.com", "--session", "task-b"}, want: "refused", needs: []string{"default"}},
	} {
		w.check(c)
	}
}

func TestACommandThatStartsNoBrowserIsNeverRefused(t *testing.T) {
	t.Parallel()

	w := newGuardWorld(t)

	for _, c := range []guardCase{
		{name: "close --all", live: []string{"task-a"}, args: []string{"close", "--all"}, want: "ran close --all"},
		{name: "bare close on a session that is not live", live: []string{"task-a"}, args: []string{"close"}, want: "ran close"},
		{name: "close naming another session", live: []string{"task-a"}, args: []string{"--session", "task-b", "close"}, want: "ran close"},
		{name: "session list", live: []string{"task-a"}, args: []string{"session", "list"}, want: "listed"},
		{name: "skills get core --full", live: []string{"task-a"}, args: []string{"skills", "get", "core", "--full"}, want: "ran skills get core --full"},
		{name: "--version", live: []string{"task-a"}, args: []string{"--version"}, want: "ran --version"},
		{name: "-V", live: []string{"task-a"}, args: []string{"-V"}, want: "ran -V"},
		{name: "--help", live: []string{"task-a"}, args: []string{"--help"}, want: "ran --help"},
		{name: "-h", live: []string{"task-a"}, args: []string{"-h"}, want: "ran -h"},
		{name: "install", live: []string{"task-a"}, args: []string{"--session", "task-b", "install"}, want: "ran install"},
		{name: "upgrade", live: []string{"task-a"}, args: []string{"--session", "task-b", "upgrade"}, want: "ran upgrade"},
		{name: "profiles", live: []string{"task-a"}, args: []string{"--session", "task-b", "profiles"}, want: "ran profiles"},
		{name: "a boolean flag's false is not the command word", live: []string{"task-a"}, args: []string{"--json", "false", "close"}, want: "ran false close"},
		{name: "no arguments at all", live: []string{"task-a"}, want: "ran "},
		{name: "doctor", live: []string{"task-a"}, args: []string{"--session", "task-b", "doctor"}, want: "ran doctor"},
		{name: "a boolean flag's true is not the command word", live: []string{"task-a"}, args: []string{"--json", "true", "close"}, want: "ran true close"},
		{name: "a value flag's value is not the command word", live: []string{"task-a"}, args: []string{"--session-name", "close", "open", "https://example.com"}, want: "refused"},
	} {
		w.check(c)
	}
}

func TestTheSessionCapIsConfigurableAndValidated(t *testing.T) {
	t.Parallel()

	w := newGuardWorld(t)
	open := []string{"open", "https://example.com"}

	w.check(guardCase{
		name: "cap 2 allows a second session", live: []string{"task-a"}, env: []string{"CCY_BROWSER_MAX_SESSIONS=2"},
		args: append([]string{"--session", "task-b"}, open...), want: "ran open https://example.com",
	})
	w.check(guardCase{
		name: "cap 2 refuses a third", live: []string{"task-a", "task-b"}, env: []string{"CCY_BROWSER_MAX_SESSIONS=2"},
		args: append([]string{"--session", "task-c"}, open...), want: "refused",
		needs: []string{
			"task-a", "task-b", "2 sessions are", "CCY allows 2 at a time",
			"agent-browser-headless --session <one of the above> <command>", "agent-browser-headless --session <yours> close",
		},
	})
	w.check(guardCase{
		name: "one open session is named as one", live: []string{"task-a"}, args: append([]string{"--session", "task-b"}, open...),
		want: "refused", needs: []string{"1 session is already", "CCY allows 1 at a time"},
	})

	for _, bad := range []string{"0", "-1", "abc", "1.5", ""} {
		w.check(guardCase{
			name: "invalid cap '" + bad + "' fails loudly and runs nothing", env: []string{"CCY_BROWSER_MAX_SESSIONS=" + bad},
			args: open, want: "loud", needs: []string{"CCY_BROWSER_MAX_SESSIONS"},
		})
	}

	w.check(guardCase{
		name: "an invalid cap does not stop close --all", env: []string{"CCY_BROWSER_MAX_SESSIONS=abc"},
		args: []string{"close", "--all"}, want: "ran close --all",
	})
}

func TestACallersCopyOfAFlagTheWrapperSetsIsRefused(t *testing.T) {
	t.Parallel()

	w := newGuardWorld(t)
	open := []string{"open", "https://example.com"}

	for _, c := range []guardCase{
		{name: "--namespace would take the browser out of the counted namespace", args: append([]string{"--namespace", "escaped", "--session", "task-a"}, open...), want: "owned"},
		{name: "--namespace=value too", args: append([]string{"--namespace=escaped"}, open...), want: "owned"},
		{name: "--headed true would open a window from agent-browser-headless", args: append([]string{"--headed", "true"}, open...), want: "owned"},
		{name: "--headed after the command", args: append(append([]string{}, open...), "--headed"), want: "owned"},
	} {
		w.check(c)
	}

	w.reset()

	res := w.runAs("agent-browser-lite-headless", []string{"--namespace", "lightpanda", "--config", "/dev/null"}, nil,
		append([]string{"--config", "/tmp/other.json"}, open...)...)
	if res.rc != 2 || !strings.Contains(res.err, "--config is set by agent-browser-lite-headless itself") || res.launched {
		t.Errorf("the lite wrapper owns --config (a second one would swap the engine's config): rc=%d %q launched=%v", res.rc, res.err, res.launched)
	}
}

func TestAJustClosedSessionStillListedIsWaitedOut(t *testing.T) {
	t.Parallel()

	w := newGuardWorld(t)
	open := []string{"--session", "task-b", "open", "https://example.com"}

	w.reset()
	w.linger("3")

	if res := w.run(nil, open...); res.rc != 0 || res.out != "ran: open https://example.com" {
		t.Errorf("close --all then open: the lingering session is waited out: rc=%d %q %q", res.rc, res.out, res.err)
	}

	w.reset()
	w.linger("1000")

	if res := w.run(nil, open...); res.rc != 3 || res.launched || !strings.Contains(res.err, "closing-one") {
		t.Errorf("a session that never goes away is still refused: rc=%d %q launched=%v", res.rc, res.err, res.launched)
	}
}

func TestAProbeThatFailsFailsLoudlyAndRunsNothing(t *testing.T) {
	t.Parallel()

	w := newGuardWorld(t)

	w.reset()

	res := w.run([]string{"FAKE_LIST_FAIL=1"}, "open", "https://example.com")
	if res.rc == 0 || res.rc == 3 || res.out != "" || res.launched || !strings.Contains(res.err, "could not run 'session list'") || !strings.Contains(res.err, "socket dir unreadable") {
		t.Errorf("session list failing: rc=%d out=%q err=%q launched=%v", res.rc, res.out, res.err, res.launched)
	}

	w.reset()

	res = w.run([]string{"FAKE_LIST_GARBAGE=1"}, "open", "https://example.com")
	if res.rc == 0 || res.rc == 3 || res.out != "" || res.err == "" || res.launched {
		t.Errorf("session list output that is not the expected JSON: rc=%d out=%q err=%q launched=%v", res.rc, res.out, res.err, res.launched)
	}
}

func TestThePassThroughIsExact(t *testing.T) {
	t.Parallel()

	w := newGuardWorld(t)

	w.reset()

	if res := w.run([]string{"FAKE_EXIT=7"}, "open", "https://example.com"); res.rc != 7 {
		t.Errorf("the binary's exit code is not preserved: %d, want 7", res.rc)
	}

	w.reset()

	res := w.run(nil, "fill", "@e1", "two words", "--session", "default")
	if !strings.Contains(res.log, "--namespace headless --headed false fill @e1 two\\ words --session default \n") {
		t.Errorf("wrapper flags first, caller args unchanged: %q", res.log)
	}
}

func TestTheGuardIsWiredIntoTheImage(t *testing.T) {
	t.Parallel()

	dockerfile := fileText(t, filepath.Join(launcherDir(t), "Dockerfile"))

	for _, mode := range []string{"headed", "headless", "lite-headless"} {
		prefix := `"exec /opt/claude-yolo/agent-browser-session-guard agent-browser-` + mode + ` $REAL `
		found := ""

		for _, l := range strings.Split(dockerfile, "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), prefix) {
				found = l
			}
		}

		if found == "" || !strings.Contains(found, ` -- \"\$@\""`) {
			t.Errorf("agent-browser-%s must exec the guard with -- before the caller's args (line %q)", mode, found)
		}
	}

	if !strings.Contains(dockerfile, "\nCOPY agent-browser-session-guard /opt/claude-yolo/agent-browser-session-guard\n") {
		t.Error("the Dockerfile does not copy the guard into the image")
	}
}

// A probe answer the guard cannot use is a loud failure with exit 1 and a message naming the
// probe, never a guess and never a run of the command.
func TestAProbeAnswerTheGuardCannotUseFailsWithExitOneNamingTheProbe(t *testing.T) {
	t.Parallel()

	w := newGuardWorld(t)
	open := []string{"open", "https://example.com"}

	for _, c := range []guardCase{
		{
			name: "the target probe fails", env: []string{"FAKE_TARGET_FAIL=1"}, args: open, want: "loud",
			needs: []string{"could not ask agent-browser which session this command targets", "no daemon to ask"},
		},
		{
			name: "the target probe names no session", env: []string{"FAKE_TARGET_JSON={\"data\":{\"session\":\"\"},\"success\":true}"}, args: open, want: "loud",
			needs: []string{"unexpected answer naming the target session"},
		},
		{
			name: "the target probe names a non-string session", env: []string{"FAKE_TARGET_JSON={\"data\":{\"session\":7},\"success\":true}"}, args: open, want: "loud",
			needs: []string{"unexpected answer naming the target session"},
		},
		{
			name: "session list says it did not succeed", env: []string{"FAKE_LIST_JSON={\"success\":false,\"data\":{\"sessions\":[]}}"}, args: open, want: "loud",
			needs: []string{"unexpected 'session list' output"},
		},
		{
			name: "session list holds no array", env: []string{"FAKE_LIST_JSON={\"success\":true,\"data\":{\"sessions\":\"x\"}}"}, args: open, want: "loud",
			needs: []string{"unexpected 'session list' output"},
		},
		{
			name: "session list holds an object, which would iterate as sessions", env: []string{"FAKE_LIST_JSON={\"success\":true,\"data\":{\"sessions\":{\"a\":\"x\"}}}"}, args: open, want: "loud",
			needs: []string{"unexpected 'session list' output"},
		},
		{
			name: "session list fails", env: []string{"FAKE_LIST_FAIL=1"}, args: open, want: "loud",
			needs: []string{"could not run 'session list'", "daemon socket dir unreadable"},
		},
	} {
		w.check(c)
	}
}

// The probes see what the command will: the wrapper's flags, the caller's config, the caller's
// sessions. And a session that is going away is waited out by polling, not by one look.
func TestTheProbesSeeTheWrapperFlagsTheConfigAndThePollsAreSpaced(t *testing.T) {
	t.Parallel()

	w := newGuardWorld(t)

	w.reset()

	res := w.run(nil, "--config", w.cfg, "--session", "task-b", "open", "https://example.com")
	if res.rc != 0 {
		t.Fatalf("the open: rc=%d %q", res.rc, res.err)
	}

	for _, want := range []string{
		"--namespace headless --headed false --config " + w.cfg + " --session task-b --json session \n",
		"--namespace headless --headed false --config " + w.cfg + " --json session list \n",
	} {
		if !strings.Contains(res.log, want) {
			t.Errorf("a probe is not run as %q:\n%s", want, res.log)
		}
	}

	w.reset()
	w.linger("3")

	if res := w.run(nil, "--session", "task-b", "open", "https://example.com"); res.rc != 0 {
		t.Fatalf("the lingering session is waited out: rc=%d %q", res.rc, res.err)
	}

	times := strings.Fields(fileText(t, w.log+".times"))
	if len(times) != 4 {
		t.Fatalf("session list was asked %d times, want 4 (three that still show the closing session, then none): %v", len(times), times)
	}

	first, last := atoi64(t, times[0]), atoi64(t, times[len(times)-1])
	if last-first < 250_000_000 {
		t.Errorf("four looks %d ns apart: the guard does not wait between them", last-first)
	}
}

func atoi64(t *testing.T, text string) int64 {
	t.Helper()

	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		t.Fatal(err)
	}

	return n
}

// The guard is called from the generated wrappers only; a call that is not shaped like theirs is
// refused with exit 1 and says so.
func TestTheGuardRefusesACallThatIsNotShapedLikeTheWrappers(t *testing.T) {
	t.Parallel()

	w := newGuardWorld(t)

	for _, c := range []struct {
		name string
		argv []string
		want string
	}{
		{"no arguments", nil, "usage: agent-browser-session-guard <command-name> <binary> [wrapper-flag...] -- [arg...]"},
		{"one argument", []string{"agent-browser-headless"}, "usage: agent-browser-session-guard"},
		{"no -- before the caller's arguments", []string{"agent-browser-headless", w.fake, "--namespace", "headless"}, "internal: no -- between the wrapper flags and the caller's arguments"},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), testbound.Wait)

		cmd := exec.CommandContext(ctx, "bash", append([]string{w.guard}, c.argv...)...)
		cmd.Env = os.Environ()

		var errOut bytes.Buffer

		cmd.Stderr = &errOut

		err := cmd.Run()

		cancel()

		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(errOut.String(), c.want) {
			t.Errorf("%s: %v %q, want exit 1 saying %q", c.name, err, errOut.String(), c.want)
		}
	}
}
