package ccylaunch

// Ports scripts/test-ccy-tmux-targets.bash of fedora-desktop: the tmux targets ccy names its
// sessions by, asked of a real tmux server. `ccy-sessions verify-restore` once captured a pane
// with `-t "=name"`, which real tmux refuses (`=name` is a session target; a pane command needs
// `=name:`), while every suite that ran it under a fake tmux passed, because the fake stripped
// the `=`. A fake is only as right as its author's idea of tmux, so these tests ask tmux itself.
//
// Every test starts a private server in a socket directory of its own (TMUX_TMPDIR), never the
// server of a person or of a ccy session, and kills it when the test ends.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/restore"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/transcript"
)

const (
	tmuxName = "ccy-target-test"
	// tmuxPolls is how many tenths of a second a test waits for a pane to show something.
	tmuxPolls = 100
)

type tmuxWorld struct {
	t    *testing.T
	sock string
	work string
}

func newTmuxWorld(t *testing.T) *tmuxWorld {
	t.Helper()

	if _, err := exec.LookPath("tmux"); err != nil {
		t.Fatalf("tmux is not installed; these tests drive a real tmux server and cannot pass without it: %v", err)
	}

	// Not t.TempDir: a unix socket path is limited to 107 bytes, and a test name can pass that.
	sock, err := os.MkdirTemp("", "ccytmux")
	if err != nil {
		t.Fatal(err)
	}

	w := &tmuxWorld{t: t, sock: sock, work: filepath.Join(sock, "project")}

	if err := os.MkdirAll(w.work, 0o750); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		// The test's own context is over by now.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), testbound.Wait)
		defer cancel()

		kill := exec.CommandContext(ctx, "tmux", "-L", "ccy", "kill-server")
		kill.Env = append(inherited(), w.env()...)

		// A server that is already gone is the outcome wanted; any other failure shows in the output.
		if raw, err := kill.CombinedOutput(); err != nil && !strings.Contains(string(raw), "no server running") && !strings.Contains(string(raw), "error connecting to") {
			t.Errorf("killing the test server: %v\n%s", err, raw)
		}

		if err := os.RemoveAll(sock); err != nil {
			t.Error(err)
		}
	})

	return w
}

func (w *tmuxWorld) env(extra ...string) []string {
	return append([]string{"TMUX_TMPDIR=" + w.sock, "TMUX=", "TMUX_PANE=", "SOCK_DIR=" + w.sock, "WORK=" + w.work, "NAME=" + tmuxName}, extra...)
}

// lib runs a script with the real tmux library sourced.
func (w *tmuxWorld) lib(script string, args ...string) bashResult {
	w.t.Helper()

	return runLibIn(w.t, w.work, w.env(), []string{"common-pure", "tmux-session"}, script, args...)
}

func (w *tmuxWorld) must(script string, args ...string) bashResult {
	w.t.Helper()

	got := w.lib(script, args...)
	if got.code != 0 {
		w.t.Fatalf("%s: status %d\n%s%s", script, got.code, got.stdout, got.stderr)
	}

	return got
}

// start makes the server: one session with cat in its pane.
func (w *tmuxWorld) start() {
	w.t.Helper()

	w.must(`ccy_tmux -f /dev/null new-session -d -s "$NAME" -c "$WORK" -x 80 -y 24 cat`)

	got := w.must(`ccy_tmux display-message -p -t "=${NAME}:" '#{socket_path}'`)
	if !strings.HasPrefix(strings.TrimSpace(got.stdout), w.sock+"/") {
		w.t.Fatalf("the test server's socket is %q, outside %s; stopping before touching it", got.stdout, w.sock)
	}
}

// seen polls a pane until it shows want.
func (w *tmuxWorld) seen(target, want string) bool {
	w.t.Helper()

	got := w.lib(`for _ in $(seq `+fmt.Sprint(tmuxPolls)+`); do
    if [[ "$(ccy_tmux capture-pane -p -t "$1")" == *"$2"* ]]; then echo yes; exit 0; fi
    sleep 0.1
done
echo no`, target, want)

	return strings.TrimSpace(got.stdout) == "yes"
}

func TestTheLibraryReadsAServerThatIsNotThereAsEmpty(t *testing.T) {
	t.Parallel()

	w := newTmuxWorld(t)

	got := w.lib(`ccy_tmux_list`)
	if got.code != 0 || got.stdout != "" || got.stderr != "" {
		t.Errorf("no server: want empty and status 0, got %d %q %q", got.code, got.stdout, got.stderr)
	}
}

func TestTheLibraryReadsRealTmuxWording(t *testing.T) {
	t.Parallel()

	w := newTmuxWorld(t)
	w.start()

	if got := strings.TrimSpace(w.must(`ccy_tmux_list`).stdout); got != tmuxName+" 0 "+w.work {
		t.Errorf("ccy_tmux_list: want the session, unattached, in its directory, got %q", got)
	}

	if got := w.lib(`_ccy_tmux_clients "$NAME"`); got.code != 0 || strings.TrimSpace(got.stdout) != "" || got.stderr != "" {
		t.Errorf("clients of a session with no terminal: want none and status 0, got %d %q %q", got.code, got.stdout, got.stderr)
	}

	if got := w.lib(`_ccy_tmux_clients "$NAME-gone"`); got.code != 2 || got.stdout != "" || got.stderr != "" {
		t.Errorf("clients of a session that does not exist: want silent status 2, got %d %q %q", got.code, got.stdout, got.stderr)
	}
}

var tmuxTargetCall = regexp.MustCompile(`(?:ccy_tmux|tmux -L "\$CCY_TMUX_SOCKET") ([a-z-]+) .*-[ts] "([^"]*)"`)

// fillTarget puts the session's name in a target template.
func fillTarget(template, name string) string {
	return strings.NewReplacer(`${name/%;/\\;}`, name, `${name}`, name, `$name`, name, `$1`, name).Replace(template)
}

type targetCall struct{ where, sub, template string }

// libraryTargets reads every `-t`/`-s` target out of the library's source, not retyped here.
func libraryTargets(t *testing.T) []targetCall {
	t.Helper()

	var calls []targetCall

	for i, line := range strings.Split(fileText(t, filepath.Join(launcherDir(t), "lib", "tmux-session.bash")), "\n") {
		if m := tmuxTargetCall.FindStringSubmatch(line); m != nil {
			calls = append(calls, targetCall{where: fmt.Sprintf("tmux-session.bash:%d", i+1), sub: m[1], template: m[2]})
		}
	}

	return calls
}

// runTarget is the real tmux's answer to one call's target.
func (w *tmuxWorld) runTarget(c targetCall, target string) bashResult {
	w.t.Helper()

	switch c.sub {
	case "capture-pane":
		return w.lib(`ccy_tmux capture-pane -p -t "$1" 2>&1`, target)
	case "send-keys":
		return w.lib(`ccy_tmux send-keys -t "$1" -l " " 2>&1`, target)
	case "list-clients":
		return w.lib(`ccy_tmux list-clients -t "$1" 2>&1`, target)
	case "kill-session":
		w.must(`ccy_tmux new-session -d -s "$NAME-kill" -c "$WORK" cat`)

		return w.lib(`ccy_tmux kill-session -t "$1" 2>&1 && if ccy_tmux has-session -t "=$NAME-kill" 2>/dev/null; then echo "the session outlived kill-session"; exit 99; fi`,
			fillTarget(c.template, tmuxName+"-kill"))
	case "attach-session", "detach-client":
		// These need a terminal (attach) or an attached one (detach), so they are resolved the way
		// tmux resolves every target-session: through has-session.
		return w.lib(`ccy_tmux has-session -t "$1" 2>&1`, target)
	}

	return bashResult{code: 98, stdout: "a tmux command these tests do not know; add it to the case above"}
}

func TestEveryTargetTheLibraryNamesReachesItsSessionOnRealTmux(t *testing.T) {
	t.Parallel()

	w := newTmuxWorld(t)
	w.start()

	calls := libraryTargets(t)
	if len(calls) == 0 {
		t.Fatal("the library holds no tmux targets to test: the pattern no longer matches its source")
	}

	for _, c := range calls {
		target := fillTarget(c.template, tmuxName)
		if strings.Contains(target, "$") {
			t.Errorf("%s: %s's target %q names something other than the session", c.where, c.sub, c.template)

			continue
		}

		if got := w.runTarget(c, target); got.code != 0 {
			t.Errorf("%s: %s -t %s does not reach the session on real tmux: status %d %s", c.where, c.sub, c.template, got.code, got.stdout)
		}
	}
}

func TestAPaneCommandNeedsTheColonAndTheBareFormIsRefused(t *testing.T) {
	t.Parallel()

	w := newTmuxWorld(t)
	w.start()

	// The Go port builds every pane target in one function; its form is read from there.
	panes := fileText(t, filepath.Join(modroot.Dir(t), "internal", "tmuxccy", "panes.go"))
	if !strings.Contains(panes, `return "=" + name + ":"`) {
		t.Fatal("the pane-target function no longer builds =name:; this test reads its form from the source")
	}

	pane := "=" + tmuxName + ":"
	marker := "typed-through-" + fmt.Sprint(os.Getpid())

	w.must(`ccy_tmux send-keys -t "$1" -l "$2" && ccy_tmux send-keys -t "$1" Enter`, pane, marker)

	if !w.seen(pane, marker) {
		t.Errorf("keys sent to %s do not show on the screen captured from it", pane)
	}

	bare := strings.TrimSuffix(pane, ":")

	for _, script := range []string{`ccy_tmux capture-pane -p -t "$1" 2>&1`, `ccy_tmux send-keys -t "$1" -l x 2>&1`} {
		got := w.lib(script, bare)
		if got.code == 0 || !strings.Contains(got.stdout, "can't find pane") {
			t.Errorf("%s with %s (no colon) must be refused with \"can't find pane\": status %d %q", script, bare, got.code, got.stdout)
		}
	}
}

const whoProbe = `source "$1/common-pure.bash"
source "$1/tmux-session.bash"
out=$(ccy_tmux_current_session 2>&1)
rc=$?
tmp=$(mktemp -- "$2.tmp.XXXXXXXXXX") || exit 1
printf '%s rc=%s\n' "$out" "$rc" >"$tmp"
mv "$tmp" "$2"
`

func TestALauncherIsASessionOnlyWhenItsPaneWasStartedForIt(t *testing.T) {
	t.Parallel()

	w := newTmuxWorld(t)
	w.start()

	probe := filepath.Join(w.sock, "who.bash")
	if err := rootfs.WriteFile(probe, []byte(whoProbe), 0o600); err != nil {
		t.Fatal(err)
	}

	lib := filepath.Join(launcherDir(t), "lib")
	tramp := strings.TrimSpace(runLibIn(t, w.work, w.env(), []string{"session-registry"},
		`ccy_registry_trampoline "$SOCK_DIR/who-record" who-record ccy`).stdout)

	if !strings.HasPrefix(tramp, "rm -f -- ") || !strings.Contains(tramp, " CCY_UNATTENDED_STOP_FILE=") || !strings.Contains(tramp, ` "$@";`) {
		t.Fatalf("the registry did not build its trampoline: %q", tramp)
	}

	// who: what the probe printed from a pane running the command.
	who := func(name string, command ...string) string {
		t.Helper()

		out := filepath.Join(w.sock, name+".out")
		args := append([]string{name, out}, command...)
		got := w.must(`name=$1; out=$2; shift 2
ccy_tmux new-session -d -s "$name" -c "$WORK" -- "$@"
for _ in $(seq 50); do
    if [ -f "$out" ]; then cat "$out"; exit 0; fi
    sleep 0.1
done
echo "no answer in 5 s"`, args...)

		return strings.TrimSpace(got.stdout)
	}

	direct := filepath.Join(w.sock, "who-direct.out")
	if got := who("who-direct", "bash", probe, lib, direct); got != "who-direct rc=0" {
		t.Errorf("a launcher that is the pane's own process is that session: got %q", got)
	}

	viaTramp := filepath.Join(w.sock, "who-tramp.out")
	if got := who("who-tramp", "bash", "-c", tramp, "ccy-tmux", "bash", probe, lib, viaTramp); got != "who-tramp rc=0" {
		t.Errorf("a launcher that is the registry trampoline's child is that session: got %q", got)
	}

	// A pane of another tmux server is not a ccy session, whatever its name.
	otherOut := filepath.Join(w.sock, "who-other.out")
	if got := w.must(`tmux -L other -f /dev/null new-session -d -s who-other -c "$WORK" -- bash "$1" "$2" "$3"
for _ in $(seq 50); do
    if [ -f "$3" ]; then cat "$3"; break; fi
    sleep 0.1
done`, probe, lib, otherOut); strings.TrimSpace(got.stdout) != "rc=0" {
		t.Errorf("a launcher in a pane of another tmux server has no name: got %q", got.stdout)
	}

	nestedOut := filepath.Join(w.sock, "who-nested.out")
	if got := who("who-nested", "bash", "-c", "bash -c 'bash "+probe+" "+lib+" "+nestedOut+"; :'; :"); got != "rc=0" {
		t.Errorf("a launcher run by a shell inside the pane (an agent's command) has no name: got %q", got)
	}
}

const semicolonShimSystemdRun = `#!/usr/bin/env bash
while [ "$#" -gt 0 ] && [ "$1" != "--" ]; do shift; done
shift
exec "$@"
`

const semicolonShimEscape = `#!/usr/bin/env bash
printf '%s\n' "${!#}"
`

const semicolonShimPane = `out="$1"
shift
tmp=$(mktemp -- "$out.tmp.XXXXXXXXXX") || exit 1
{ pwd; printf '%s\n' "$@"; } >"$tmp" && mv "$tmp" "$out"
exec sleep 60
`

func TestWordsEndingInASemicolonReachTmuxAsWordsNeverAsACommandSeparator(t *testing.T) {
	t.Parallel()

	w := newTmuxWorld(t)
	w.start()

	shim := filepath.Join(w.sock, "word-bin")
	if err := os.MkdirAll(shim, 0o750); err != nil {
		t.Fatal(err)
	}

	for _, f := range []struct{ name, text string }{{"systemd-run", semicolonShimSystemdRun}, {"systemd-escape", semicolonShimEscape}, {"pane.sh", semicolonShimPane}} {
		if err := rootfs.WriteFile(filepath.Join(shim, f.name), []byte(f.text), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	wordDir := filepath.Join(w.sock, "dir;")
	state := filepath.Join(w.sock, "state")

	for _, d := range []string{wordDir, state} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	ran := filepath.Join(w.sock, "ran")
	words := []string{"word;", "set-option", "-g", "@injected", "yes;", "run-shell", "touch " + ran, ";", `\;`, `a\;`, `b\\;`, `c\`, "#{session_name}", "plain"}
	out := filepath.Join(w.sock, "words")

	env := w.env("PATH="+shim+":"+os.Getenv("PATH"), "CCY_STATE_DIR="+state)
	args := append([]string{wordDir, filepath.Join(shim, "pane.sh"), out}, words...)

	if got := runLibIn(t, w.work, env, []string{"common-pure", "tmux-session", "session-registry"},
		`d=$1; shift; ccy_tmux_start_detached "ccy-semi;" "$d" sh "$@"`, args...); got.code != 0 {
		t.Fatalf("ccy_tmux_start_detached did not start a session whose name, directory and words end in ';': %d %s%s", got.code, got.stdout, got.stderr)
	}

	got := w.lib(`for _ in $(seq 100); do [ -f "$1" ] && break; sleep 0.05; done; cat "$1"`, out)
	if want := strings.Join(append([]string{wordDir}, words...), "\n") + "\n"; got.stdout != want {
		t.Errorf("the pane is not handed its directory and every word as given:\nwant %q\ngot  %q", want, got.stdout)
	}

	if _, err := os.Stat(ran); err == nil {
		t.Error("a word ran as run-shell")
	}

	if got := w.lib(`ccy_tmux show-options -gqv @injected 2>&1`); got.stdout != "" {
		t.Errorf("a word ran as set-option: %q", got.stdout)
	}

	if got := w.lib(`ccy_tmux show-hooks -g 2>&1`); !strings.Contains(got.stdout, "client-attached") {
		t.Errorf("the single-attach hook after the words is not installed: %q", got.stdout)
	}

	if got := w.lib(`ccy_tmux set-option -g @word 'v;' 2>&1 && ccy_tmux show-options -gv @word 2>&1`); strings.TrimSpace(got.stdout) != "v;" {
		t.Errorf("ccy_tmux does not set and read back a value ending in ';' whole: %q", got.stdout)
	}
}

// The wrapper marks only a pane whose own process it is, so the launcher's own way of starting a
// session must make it that process: started any other way the mark would never be set.
func TestTheLaunchersOwnStartMarksAFailedStartsPane(t *testing.T) {
	t.Parallel()

	w := newTmuxWorld(t)
	shim := filepath.Join(w.sock, "shim")
	state := filepath.Join(w.sock, "state")

	for _, d := range []string{shim, state} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	for _, f := range []struct{ name, text string }{{"systemd-run", semicolonShimSystemdRun}, {"systemd-escape", semicolonShimEscape}} {
		if err := rootfs.WriteFile(filepath.Join(shim, f.name), []byte(f.text), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	env := w.env("PATH="+shim+":"+os.Getenv("PATH"), "CCY_STATE_DIR="+state)

	if got := runLibIn(t, w.work, env, []string{"common-pure", "tmux-session", "session-registry"},
		`ccy_tmux_start_detached ccy-held "$1" sh -c 'exit 7'`, w.work); got.code != 0 {
		t.Fatalf("ccy_tmux_start_detached did not start the session: %d %s%s", got.code, got.stdout, got.stderr)
	}

	if !w.seen("=ccy-held:", "Press Enter to close this session.") {
		t.Fatal("the failed start's pane never showed its held line")
	}

	if got := strings.TrimSpace(w.must(`ccy_tmux display-message -p -t =ccy-held: '#{@ccy-ended}'`).stdout); got != "1" {
		t.Errorf("the held pane is not marked as ended: %q", got)
	}
}

// sessionsTool builds the real ccy-sessions.
func sessionsTool(t *testing.T) string {
	t.Helper()

	tool := filepath.Join(t.TempDir(), "ccy-sessions")

	ctx, cancel := context.WithTimeout(t.Context(), testbound.Build)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-o", tool, "./cmd/ccy-sessions")
	build.Dir = modroot.Dir(t)

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ccy-sessions: %v\n%s", err, raw)
	}

	return tool
}

// sessionsRun runs the built tool against the world's real server.
func (w *tmuxWorld) sessionsRun(tool string, extra []string, args ...string) bashResult {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, tool, args...)
	cmd.Env = append(inherited(), w.env(append([]string{
		"HOME=" + filepath.Join(w.sock, "home"), "CCY_LIB=" + filepath.Join(launcherDir(w.t), "lib"), "CCY_STATE_DIR=" + filepath.Join(w.sock, "state"),
		"CCY_BOOT_ID_FILE=" + filepath.Join(w.sock, "boot_id"), "CCY_CPU_SAMPLE_SECONDS=0", "CCY_SESSIONS_SUBMIT_DELAY=0.1",
	}, extra...)...)...)

	var stdout, stderr strings.Builder

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	code := 0

	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			w.t.Fatalf("%s %v: %v", tool, args, err)
		}

		code = ee.ExitCode()
	}

	return bashResult{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

func TestTheGoBinaryCapturesAndTypesThroughTheRealServer(t *testing.T) {
	t.Parallel()

	w := newTmuxWorld(t)
	w.start()

	tool := sessionsTool(t)
	home := filepath.Join(w.sock, "home")

	for _, d := range []string{home, filepath.Join(w.sock, "state")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	if err := rootfs.WriteFile(filepath.Join(w.sock, "boot_id"), []byte("target-test-boot\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	listed := w.sessionsRun(tool, nil, "--list")
	if listed.code != 0 {
		t.Fatalf("--list on the real server: status %d\n%s%s", listed.code, listed.stdout, listed.stderr)
	}

	found := false

	for _, line := range strings.Split(listed.stdout, "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == tmuxName && f[1] == "detached" {
			found = true
		}
	}

	if !found {
		t.Errorf("--list does not show the session, detached, as the real server reports it:\n%s", listed.stdout)
	}

	// A second session whose pane draws Claude's empty input box, then echoes what it is typed.
	w.must(`rule=$(printf '─%.0s' $(seq 1 20))
ccy_tmux new-session -d -s "$NAME-go" -c "$WORK" -x 80 -y 24 bash -c "printf '%s\n❯ \n%s\n' '$rule' '$rule'; exec cat"`)

	if !w.seen("="+tmuxName+"-go:", "❯") {
		t.Fatal("the prompt session did not draw its input box")
	}

	dir, err := transcript.Dir("cc", w.work, filepath.Join(home, ".claude"))
	if err != nil {
		t.Fatal(err)
	}
	conv := filepath.Join(dir, "conversation.jsonl")

	if err := os.MkdirAll(filepath.Dir(conv), 0o750); err != nil {
		t.Fatal(err)
	}

	usage := `{"type":"assistant","message":{"model":"m","usage":{"input_tokens":2,"cache_creation_input_tokens":0,"cache_read_input_tokens":98}}}` + "\n"
	if err := rootfs.WriteFile(conv, []byte(usage), 0o600); err != nil {
		t.Fatal(err)
	}

	store := restore.NewStore(filepath.Join(w.sock, "state", "sessions"), filepath.Join(w.sock, "boot_id"))
	if err := store.Write([]restore.Entry{
		{Name: tmuxName, Prefix: "cc", Dir: w.work, Going: restore.GoingNone},
		{Name: tmuxName + "-go", Prefix: "cc", Dir: w.work, Going: restore.GoingPending},
	}); err != nil {
		t.Fatalf("the restore manifest was not written: %v", err)
	}

	report := w.sessionsRun(tool, nil, "verify-restore")
	if got, want := strings.ReplaceAll(strings.TrimSpace(report.stdout), "\n", "|")+fmt.Sprintf(":%d", report.code), tmuxName+" OK|"+tmuxName+"-go SETTING-GOING"+fmt.Sprintf(":%d", term.ExitBusy); got != want {
		t.Errorf("verify-restore on real tmux, named by state: want %q, got %q (status %d)", want, got, report.code)
	}

	if got := w.sessionsRun(tool, []string{"CCY_SESSIONS_SET_GOING_WAIT=10"}, "set-going"); got.code != 0 {
		t.Errorf("set-going types into the pane through =name: and exits 0: status %d\n%s", got.code, got.stderr)
	}

	if !w.seen("="+tmuxName+"-go:", "continue") {
		t.Error("what set-going typed does not show on the real screen")
	}
}
