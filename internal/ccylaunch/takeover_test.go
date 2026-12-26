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

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// A session can be attached from one terminal only, so a terminal that dropped without letting go
// holds it hostage. Taking over detaches that terminal and attaches this one. The session itself
// must never be harmed, an attach must not go ahead when the other terminal did not let go, and a
// take-over the user did not confirm must not happen. A fake tmux holds the sessions and their
// clients in files and logs every call, and a fake fzf answers the picker from a queue. The real
// ccy-sessions is run under `script`, because the picker demands a terminal.

// fakeTmux keeps tmux's two views of who is on a session apart: the attached count leaves out a
// client told to leave or suspended, while list-clients, which the single-attach hook counts, shows
// both. An unknown call is an error, so a new tmux call in the code under test fails here.
const fakeTmux = `#!/usr/bin/env bash
set -euo pipefail
[ "$1" = "-L" ] && shift 2
printf '%s\n' "$*" >>"$TEST_LOG"
target=""
args=("$@")
for ((i = 0; i < ${#args[@]}; i++)); do
    case "${args[i]}" in -t | -s) target="${args[i + 1]#=}" ;; esac
done
has_session() { awk -v want="$1" '$1 == want { found = 1 } END { exit found ? 0 : 1 }' "$TEST_STATE/sessions"; }
clients_of() { if [ -f "$TEST_STATE/clients/$1" ]; then cat "$TEST_STATE/clients/$1"; fi; }
case "$1" in
list-sessions)
    while read -r name dir; do
        [ -n "$name" ] || continue
        printf '%s %s %s\n' "$name" "$(clients_of "$name" | awk 'NF && $3 == ""' | wc -l)" "$dir"
    done <"$TEST_STATE/sessions"
    ;;
list-panes) ;;
list-clients)
    if ! has_session "$target"; then
        echo "can't find session: $target" >&2
        exit 1
    fi
    clients_of "$target" | awk '{ print $1, $2 }'
    linger="$(cat "$TEST_STATE/linger")"
    if [ -z "${TEST_TMUX_STICKY:-}" ] && [ -f "$TEST_STATE/clients/$target" ] &&
        grep -q ' exiting$' "$TEST_STATE/clients/$target"; then
        if [ "$linger" -gt 0 ]; then
            printf '%s\n' "$((linger - 1))" >"$TEST_STATE/linger"
        else
            next=$(mktemp -- "$TEST_STATE/clients/$target.new.XXXXXXXXXX") || exit 1
            awk '$3 != "exiting"' "$TEST_STATE/clients/$target" >"$next"
            mv "$next" "$TEST_STATE/clients/$target"
        fi
    fi
    ;;
detach-client)
    next=$(mktemp -- "$TEST_STATE/clients/$target.new.XXXXXXXXXX") || exit 1
    awk 'NF { print $1, $2, "exiting" }' "$TEST_STATE/clients/$target" >"$next"
    mv "$next" "$TEST_STATE/clients/$target"
    if [ -n "${TEST_TMUX_END_ON_DETACH:-}" ]; then
        next=$(mktemp -- "$TEST_STATE/sessions.new.XXXXXXXXXX") || exit 1
        awk -v gone="$target" '$1 != gone' "$TEST_STATE/sessions" >"$next"
        mv "$next" "$TEST_STATE/sessions"
    fi
    if [ -z "${TEST_TMUX_STICKY:-}" ] && [ "$(cat "$TEST_STATE/linger")" -eq 0 ]; then
        : >"$TEST_STATE/clients/$target"
    fi
    ;;
attach-session)
    if [ -n "${TEST_TMUX_END_ON_ATTACH:-}" ]; then
        next=$(mktemp -- "$TEST_STATE/sessions.new.XXXXXXXXXX") || exit 1
        awk -v gone="$target" '$1 != gone' "$TEST_STATE/sessions" >"$next"
        mv "$next" "$TEST_STATE/sessions"
    fi
    if [ -n "${TEST_TMUX_RACE_ATTACH:-}" ]; then
        printf '/dev/pts/9 %s\n' "$(date +%s)" >>"$TEST_STATE/clients/$target"
    fi
    if [ -n "$(clients_of "$target" | awk 'NF')" ]; then
        printf 'kicked\n' >"$TEST_STATE/attached"
    else
        printf 'yes\n' >"$TEST_STATE/attached"
    fi
    ;;
set-hook) ;;
display-message)
    case "${!#}" in
    *"#{pane_pid},${TEST_TMUX_PANE_PID:?}}"*) printf '%s\n' "$TEST_TMUX_CURRENT" ;;
    *) printf '\n' ;;
    esac
    ;;
*)
    echo "fake tmux: unexpected call: $*" >&2
    exit 97
    ;;
esac
`

// fakeFzf answers each call from the queue, "<key>|<choice>": a session name (the row starting with
// it), LINE:<text> (the row beginning with it), YES, EXIT, BACK or ABORT (Esc).
const fakeFzf = `#!/usr/bin/env bash
set -euo pipefail
sep=$'\n'
if [[ " $* " == *" --read0 "* ]]; then sep=''; fi
mapfile -t -d "$sep" items
printf '%s\n' "$*" "${items[@]}" >>"$TEST_FZF_LOG"
n=$(($(cat "$TEST_STATE/fzf-calls") + 1))
printf '%s\n' "$n" >"$TEST_STATE/fzf-calls"
answer="$(awk -v n="$n" 'NR == n' "$TEST_ANSWERS")"
key="${answer%%|*}"
choice="${answer#*|}"
first() {
    local item
    for item in "${items[@]}"; do
        if [[ "$2" == word && ("$item" == "$1" || "$item" == "$1 "* || "$item" == "$1"$'\n'*) ]] ||
            [[ "$2" != word && "$item" == "$1"* ]]; then
            printf '%s' "$item"
            return 0
        fi
    done
}
case "$choice" in
ABORT) exit 130 ;;
EXIT) row="Exit" ;;
BACK) row="Back to the list" ;;
LINE:*) row="$(first "${choice#LINE:}" prefix)" ;;
YES) row="$(first "Yes, " prefix)" ;;
"") echo "fake fzf: no answer queued for call $n" >&2; exit 2 ;;
*) row="$(first "$choice" word)" ;;
esac
if [[ "$*" == *--expect* ]]; then
    printf '%s\n' "$key"
fi
printf '%s\n' "$row"
`

type takeWorld struct {
	t                                        *testing.T
	root, bin, state, log, fzfLog, tool, lib string
	now                                      int64
}

func newTakeWorld(t *testing.T) *takeWorld {
	t.Helper()

	for _, tool := range []string{"script", "awk"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("%s is not installed; the picker needs a terminal from script(1): %v", tool, err)
		}
	}

	libDir := filepath.Join(launcherDir(t), "lib")
	for _, f := range []string{"common-pure", "tmux-session"} {
		fileText(t, filepath.Join(libDir, f+".bash"))
	}

	root := t.TempDir()
	w := &takeWorld{
		t: t, root: root, bin: filepath.Join(root, "bin"), state: filepath.Join(root, "state"),
		log: filepath.Join(root, "calls.log"), fzfLog: filepath.Join(root, "fzf.log"),
		tool: filepath.Join(root, "ccy-sessions"), lib: libDir,
	}

	for _, d := range []string{w.bin, filepath.Join(w.state, "clients")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	for name, text := range map[string]string{"tmux": fakeTmux, "fzf": fakeFzf} {
		if err := rootfs.WriteFile(filepath.Join(w.bin, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	now, err := strconv.ParseInt(epochNow(t), 10, 64)
	if err != nil {
		t.Fatal(err)
	}

	w.now = now

	return w
}

func (w *takeWorld) buildTool() {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Build)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-o", w.tool, "./cmd/ccy-sessions")
	build.Dir = modroot.Dir(w.t)

	if raw, err := build.CombinedOutput(); err != nil {
		w.t.Fatalf("go build ccy-sessions: %v\n%s", err, raw)
	}
}

func (w *takeWorld) write(rel, text string) {
	w.t.Helper()

	if err := rootfs.WriteFile(filepath.Join(w.root, rel), []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// reset makes a fresh server: each spec "<name>[:<tty>]" is a session in the scratch directory,
// attached to <tty> (last active three hours ago) when one is given.
func (w *takeWorld) reset(specs ...string) {
	w.t.Helper()

	clients, err := filepath.Glob(filepath.Join(w.state, "clients", "*"))
	if err != nil {
		w.t.Fatal(err)
	}

	for _, c := range clients {
		if err := os.Remove(c); err != nil {
			w.t.Fatal(err)
		}
	}

	var sessions strings.Builder

	for _, spec := range specs {
		name, tty, attached := strings.Cut(spec, ":")
		sessions.WriteString(name + " " + w.root + "\n")

		if attached {
			w.write("state/clients/"+name, tty+" "+strconv.FormatInt(w.now-3*3600-120, 10)+"\n")
		}
	}

	w.write("state/sessions", sessions.String())

	for rel, text := range map[string]string{"calls.log": "", "fzf.log": "", "state/fzf-calls": "0\n", "state/linger": "0\n", "state/attached": "no\n"} {
		w.write(rel, text)
	}
}

func (w *takeWorld) env(extra ...string) []string {
	return append(inherited(), append([]string{
		"PATH=" + w.bin + ":" + os.Getenv("PATH"), "TEST_LOG=" + w.log, "TEST_STATE=" + w.state, "TEST_FZF_LOG=" + w.fzfLog,
		"TEST_ANSWERS=" + filepath.Join(w.root, "answers"), "CCY_CPU_SAMPLE_SECONDS=0", "CCY_LIB=" + w.lib,
		"CCY_TMUX_TAKE_OVER_WAIT_TENTHS=3", "TMUX=", "TMUX_PANE=",
	}, extra...)...)
}

// picker runs the real ccy-sessions on a terminal, the fake fzf answering in order, and returns its
// output (carriage returns stripped) and exit status.
func (w *takeWorld) picker(extra []string, answers ...string) (string, int) {
	w.t.Helper()

	w.write("answers", strings.Join(answers, "\n")+"\n")

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, "script", "-qec", w.tool, "/dev/null")
	cmd.Dir = w.root
	cmd.Env = w.env(extra...)

	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out

	code := 0

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("script did not run: %v", err)
		}

		if ctx.Err() != nil {
			w.t.Fatalf("the picker did not end in time:\n%s", out.String())
		}

		code = exit.ExitCode()
	}

	return strings.ReplaceAll(out.String(), "\r", ""), code
}

func (w *takeWorld) calls(prefix string) int {
	w.t.Helper()

	n := 0

	for _, l := range strings.Split(fileText(w.t, w.log), "\n") {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}

	return n
}

func (w *takeWorld) exactCalls(line string) int {
	w.t.Helper()

	n := 0

	for _, l := range strings.Split(fileText(w.t, w.log), "\n") {
		if l == line {
			n++
		}
	}

	return n
}

// bash runs a script that has sourced the libraries, with the fakes on PATH.
func (w *takeWorld) bash(script string, extra ...string) bashResult {
	w.t.Helper()

	file := filepath.Join(w.root, "lib-script.bash")
	w.write("lib-script.bash", "set -uo pipefail\nsource \""+w.lib+"/common-pure.bash\"\nsource \""+w.lib+"/tmux-session.bash\"\n"+script)

	cmd := exec.CommandContext(w.t.Context(), "bash", file)
	cmd.Env = w.env(extra...)

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	res := bashResult{}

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

func TestAnAttachThatTheHookKickedIsNotSuccess(t *testing.T) {
	t.Parallel()

	w := newTakeWorld(t)
	w.reset("ccy-a")

	res := w.bash(`ccy_tmux_attach ccy-a`, "TEST_TMUX_RACE_ATTACH=1")
	if res.code != 3 || !strings.Contains(res.stderr, "was not attached") {
		t.Errorf("ccy_tmux_attach when this terminal was not left attached: exit %d %q, want 3 saying so", res.code, res.stderr)
	}
}

func TestAnAttachIsMadeOnlyToASessionNobodyHolds(t *testing.T) {
	t.Parallel()

	w := newTakeWorld(t)

	w.reset("ccy-a")

	if res := w.bash(`ccy_tmux_attach ccy-a`); res.code != 0 {
		t.Errorf("attaching a free session: exit %d\n%s", res.code, res.stderr)
	}

	if w.calls("set-hook -g client-attached ") != 1 || w.exactCalls("attach-session -t =ccy-a") != 1 {
		t.Errorf("the single-attach hook is installed once before the attach:\n%s", fileText(t, w.log))
	}

	w.reset("ccy-a:/dev/pts/3")

	res := w.bash(`ccy_tmux_attach ccy-a`)
	if res.code != 2 || !strings.Contains(res.stderr, "open in another terminal") || w.calls("attach-session") != 0 {
		t.Errorf("a session another terminal holds: exit %d %q, want 2 with nothing attached", res.code, res.stderr)
	}

	w.reset("ccy-a")

	if res := w.bash(`ccy_tmux_attach ccy-a`, "TEST_TMUX_END_ON_ATTACH=1"); res.code != 0 || !strings.Contains(res.stderr, "has ended") {
		t.Errorf("a session that ended while attached is no failure: exit %d %q", res.code, res.stderr)
	}
}

func TestTheLauncherKnowsWhichSessionItIs(t *testing.T) {
	t.Parallel()

	w := newTakeWorld(t)

	script := `sock="/tmp/tmux-1000/$CCY_TMUX_SOCKET,123,0"
case "$1" in
own) TMUX="$sock" TMUX_PANE=%3 TEST_TMUX_PANE_PID=$$ TEST_TMUX_CURRENT=ccy-a ccy_tmux_current_session ;;
trampoline) TMUX="$sock" TMUX_PANE=%3 TEST_TMUX_PANE_PID=$PPID TEST_TMUX_CURRENT=ccy-a ccy_tmux_current_session ;;
other-pane) TMUX="$sock" TMUX_PANE=%3 TEST_TMUX_PANE_PID=1 TEST_TMUX_CURRENT=ccy-a ccy_tmux_current_session ;;
no-pane) TMUX="$sock" TMUX_PANE= TEST_TMUX_PANE_PID=$$ TEST_TMUX_CURRENT=ccy-a ccy_tmux_current_session ;;
users-tmux) TMUX="/tmp/tmux-1000/default,123,0" TMUX_PANE=%3 TEST_TMUX_PANE_PID=$$ TEST_TMUX_CURRENT=ccy-a ccy_tmux_current_session ;;
outside) unset TMUX; TEST_TMUX_CURRENT=ccy-a ccy_tmux_current_session ;;
esac`

	for name, tc := range map[string]struct {
		mode, want string
		asked      int
	}{
		"the pane's own process (tmux ran the launcher itself) names the session":          {"own", "ccy-a", 1},
		"the pane's process is the trampoline that started the launcher":                   {"trampoline", "ccy-a", 1},
		"a launcher started from another session's pane (an agent's shell there): nothing": {"other-pane", "", 1},
		"TMUX with no TMUX_PANE: nothing, and tmux is not asked":                           {"no-pane", "", 0},
		"inside a user's own tmux: nothing, and tmux is not asked":                         {"users-tmux", "", 0},
		"outside tmux: nothing": {"outside", "", 0},
	} {
		w.reset("ccy-a")

		res := w.runMode(script, tc.mode)
		if strings.TrimSpace(res.stdout) != tc.want {
			t.Errorf("%s: got %q (%s), want %q", name, res.stdout, res.stderr, tc.want)
		}

		if got := w.calls("display-message"); got != tc.asked {
			t.Errorf("%s: tmux was asked %d times, want %d", name, got, tc.asked)
		}
	}

	w.reset("ccy-a")
	w.runMode(script, "own")

	if n := w.calls("display-message -p -t %3 "); n != 1 {
		t.Errorf("tmux is asked about this pane, not its most recent session: %d such calls, want 1", n)
	}
}

// runMode runs a library script with its first argument chosen by the case.
func (w *takeWorld) runMode(script, mode string) bashResult {
	w.t.Helper()

	return w.bash("set -- " + mode + "\n" + script)
}

func TestTheSingleAttachHookNamesItsSessionSafely(t *testing.T) {
	t.Parallel()

	w := newTakeWorld(t)
	socket := strings.TrimSpace(w.bash(`printf '%s' "$CCY_TMUX_SOCKET"`).stdout)

	if socket == "" {
		t.Fatal("tmux-session.bash defines no CCY_TMUX_SOCKET")
	}

	hook := w.bash(`ccy_tmux_single_attach_hook`).stdout
	want := "if-shell 'c=$(tmux -L " + socket + ` list-clients -t =#{q:session_name}) || exit 0; test $(echo "$c" | wc -l) -gt 1' 'detach-client'`

	if hook != want {
		t.Errorf("the hook must target the session shell-quoted and exactly:\n got %q\nwant %q", hook, want)
	}

	if strings.Contains(hook, `"#{session_name}"`) {
		t.Error("the hook names its session as a bare, prefix-matching, shell-expanded name")
	}
}

func TestTheSessionsMenuOffersTakingOverWithItsKey(t *testing.T) {
	t.Parallel()

	w := newTakeWorld(t)
	w.buildTool()

	w.reset("ccy-a:/dev/pts/3")

	if _, code := w.picker(nil, "|ccy-a", "|BACK", "|ABORT"); code != 0 {
		t.Errorf("Esc leaves: exit %d, want 0", code)
	}

	shown := fileText(t, w.fzfLog)
	for _, want := range []string{"Enter opens the session's menu", "attach here, taking it from another terminal", "the other terminal on it is detached", "(Ctrl-T)", "ctrl-t"} {
		if !strings.Contains(shown, want) {
			t.Errorf("the picker never showed %q", want)
		}
	}

	if w.calls("attach-session") != 0 || w.calls("detach-client") != 0 {
		t.Errorf("only looking at the menu changed something:\n%s", fileText(t, w.log))
	}
}

func TestTakingOverDetachesTheOtherTerminalOnlyOnceConfirmed(t *testing.T) {
	t.Parallel()

	w := newTakeWorld(t)
	w.buildTool()

	w.reset("ccy-a:/dev/pts/3", "ccy-b")

	if _, code := w.picker(nil, "ctrl-t|ccy-a", "|YES"); code != 0 {
		t.Errorf("Ctrl-T then confirmed: exit %d, want 0 after attaching", code)
	}

	shown := fileText(t, w.fzfLog)
	for _, want := range []string{"/dev/pts/3 (idle 3 h)", "keeps running"} {
		if !strings.Contains(shown, want) {
			t.Errorf("the question must say %q", want)
		}
	}

	if w.exactCalls("detach-client -s =ccy-a") != 1 || w.exactCalls("attach-session -t =ccy-a") != 1 || w.calls("kill") != 0 {
		t.Errorf("the other terminal is detached once, this one attached once, and nothing killed:\n%s", fileText(t, w.log))
	}

	w.reset("ccy-a:/dev/pts/3")

	if _, code := w.picker(nil, "ctrl-t|ccy-a", "|EXIT", "|ABORT"); code != 0 || fileText(t, filepath.Join(w.state, "fzf-calls")) != "3\n" {
		t.Errorf("declining returns to the list, then Esc leaves: exit %d", code)
	}

	if w.calls("detach-client") != 0 || w.calls("attach-session") != 0 {
		t.Errorf("a declined take-over changed something:\n%s", fileText(t, w.log))
	}

	w.reset("ccy-a:/dev/pts/3")

	if _, code := w.picker(nil, "|ccy-a", "|LINE:Attach it here", "|YES"); code != 0 || w.exactCalls("detach-client -s =ccy-a") != 1 {
		t.Errorf("taking over chosen from the menu: exit %d, detach calls %d, want 0 and 1", code, w.exactCalls("detach-client -s =ccy-a"))
	}
}

func TestCtrlTOnADetachedSessionJustAttachesIt(t *testing.T) {
	t.Parallel()

	w := newTakeWorld(t)
	w.buildTool()

	w.reset("ccy-b")

	if _, code := w.picker(nil, "ctrl-t|ccy-b"); code != 0 {
		t.Errorf("exit %d, want 0 after attaching", code)
	}

	if got := fileText(t, filepath.Join(w.state, "fzf-calls")); got != "1\n" {
		t.Errorf("no question is asked: the picker was shown %q times", got)
	}

	if w.calls("detach-client") != 0 || w.exactCalls("attach-session -t =ccy-b") != 1 {
		t.Errorf("a detached session is attached with nothing detached:\n%s", fileText(t, w.log))
	}

	// A client tmux leaves out of the attached count (suspended, or told to leave and stuck) makes
	// the row read detached while the hook still counts it, so Enter would be kicked off again
	// every time. Ctrl-T asks list-clients, finds it, and takes the session over.
	w.reset("ccy-c:/dev/pts/4")
	w.write("state/clients/ccy-c", "/dev/pts/4 "+strconv.FormatInt(w.now-600, 10)+" suspended\n")

	if _, code := w.picker(nil, "ctrl-t|ccy-c", "|YES"); code != 0 {
		t.Errorf("a row that reads detached but has a client the hook counts: exit %d, want 0", code)
	}

	if !strings.Contains(fileText(t, w.fzfLog), "/dev/pts/4 (idle 10 min)") {
		t.Error("the question must name that terminal")
	}

	if w.calls("detach-client") != 1 || fileText(t, filepath.Join(w.state, "attached")) != "yes\n" {
		t.Errorf("the session is detached from it and this terminal is the one left on it:\n%s", fileText(t, w.log))
	}
}

func TestAfterThreeFailedTriesTheLastWordIsTrue(t *testing.T) {
	t.Parallel()

	w := newTakeWorld(t)
	w.buildTool()

	// A key nothing on the screen offers does nothing, and uses a try.
	w.reset("ccy-a:/dev/pts/3")

	out, code := w.picker(nil, "ctrl-z|ccy-a", "ctrl-z|ccy-a", "ctrl-z|ccy-a")
	if code != 1 || !strings.Contains(out, "Nothing changed") {
		t.Errorf("three tries that did nothing: exit %d, want 1 saying nothing changed:\n%s", code, out)
	}

	w.reset("ccy-a:/dev/pts/3", "ccy-b:/dev/pts/4", "ccy-c:/dev/pts/5", "ccy-d:/dev/pts/6")

	out, code = w.picker([]string{"TEST_TMUX_STICKY=1", "TEST_TMUX_END_ON_DETACH=1"},
		"ctrl-t|ccy-a", "|YES", "ctrl-t|ccy-b", "|YES", "ctrl-t|ccy-c", "|YES")
	if code != 1 || w.calls("detach-client") != 3 {
		t.Errorf("three take-overs that did not take: exit %d, %d detaches, want 1 and 3", code, w.calls("detach-client"))
	}

	if strings.Contains(out, "Nothing changed") || !strings.Contains(out, "A take-over was tried on ccy-a ccy-b ccy-c") {
		t.Errorf("it must not claim nothing changed, and must name the sessions tried:\n%s", out)
	}
}
