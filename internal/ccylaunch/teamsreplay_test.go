package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// A restart or a restore replays the launch's arguments, so a session comes back in the same seats
// and a plain launch stays plain; and the re-attach offer shows only the detached sessions that
// hold a seat of the --teams list it was given. The real libraries run here with the tmux
// listing and the picker replaced.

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

// pipes shows a NUL- or newline-separated answer the way the original did: one word per '|'.
func pipes(s string) string {
	return strings.NewReplacer("\n", "|", "\x00", "|").Replace(s)
}

func TestARestartOrRestoreKeepsTeamsAndAPlainLaunchStaysPlain(t *testing.T) {
	sid := "0b4a8d4e-1c2f-4e5a-9b6c-7d8e9f0a1b2c"
	libs := []string{"common-pure", "session-registry", "ssh-handling", "restart-request"}

	reg := func(args ...string) string {
		t.Helper()

		return pipes(runLibIn(t, t.TempDir(), nil, libs, "\"$@\"\n", args...).stdout)
	}

	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"a restore replays --teams and its list":  {[]string{"ccy_registry_replay_args", "ccy", "--teams", "a@x,b@y", "--no-ssh", "first message"}, "--teams|a@x,b@y|--no-ssh|"},
		"a restore replays --teams=<list>":        {[]string{"ccy_registry_replay_args", "ccy", "--teams=a@x"}, "--teams=a@x|"},
		"a plain launch's restore has no --teams": {[]string{"ccy_registry_replay_args", "ccy", "--no-ssh"}, "--no-ssh|"},
		"a restart keeps --teams and its list":    {[]string{"ccy_restart_relaunch_args", sid, "--teams", "a@x", "--token", "t"}, "--teams|a@x|--resume|" + sid + "|"},
		"a restart keeps two teams together":      {[]string{"ccy_restart_relaunch_args", sid, "--teams", "a@x,b@y", "--token", "t"}, "--teams|a@x,b@y|--resume|" + sid + "|"},
		"a plain launch's restart has no --teams": {[]string{"ccy_restart_relaunch_args", sid, "--token", "t"}, "--resume|" + sid + "|"},
	} {
		if got := reg(tc.args...); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, tc.want)
		}
	}
}

// The sessions: ccy-app (seat 1@team-a), ccy-app-2 (2@team-a,qa@team-b), ccy-app-3 (no --teams),
// ccy-app-4 (no record), all detached in the directory, and ccy-app-5 (1@team-b) open in another
// terminal. The registry records are real, written by ccy_registry_write.
const offerScript = `export CCY_STATE_DIR="$OFFER_DIR/state"
ccy_registry_write ccy-app "$PWD" /l ccy yes --teams 1@team-a
ccy_registry_write ccy-app-2 "$PWD" /l ccy yes --no-ssh --teams 2@team-a,qa@team-b
ccy_registry_write ccy-app-3 "$PWD" /l ccy yes --no-ssh
ccy_registry_write ccy-app-5 "$PWD" /l ccy yes --teams=1@team-b
ccy_tmux_project_sessions() {
    printf '%s 0 %s\n' ccy-app "$PWD" ccy-app-2 "$PWD" ccy-app-3 "$PWD" ccy-app-4 "$PWD"
    printf '%s 1 %s\n' ccy-app-5 "$PWD"
}
ccy_tmux_pick() {
    cat >"$OFFER_DIR/picker.rows"
    printf '%s\n' "$2" >"$OFFER_DIR/picker.header"
    [ -n "$PICK" ] || return 1
    case "$PICK" in
    Start*) printf '%s\n' "$PICK" ;;
    *) printf '%s  detached\n' "$PICK" ;;
    esac
}
ccy_tmux_offer app "$1"
printf 'rc=%s' "$?"
`

type offerWorld struct {
	t   *testing.T
	dir string
	res bashResult
}

func newOfferWorld(t *testing.T) *offerWorld {
	t.Helper()

	w := &offerWorld{t: t, dir: t.TempDir()}

	if err := os.MkdirAll(filepath.Join(w.dir, "state"), 0o750); err != nil {
		t.Fatal(err)
	}

	return w
}

// offer runs ccy_tmux_offer for the project with the list wanted and the picker answering pick.
func (w *offerWorld) offer(want, pick string) string {
	w.t.Helper()

	for _, f := range []string{"picker.rows", "picker.header"} {
		if err := os.RemoveAll(filepath.Join(w.dir, f)); err != nil {
			w.t.Fatal(err)
		}
	}

	if err := os.RemoveAll(filepath.Join(w.dir, "state", "sessions")); err != nil {
		w.t.Fatal(err)
	}

	w.res = runLibIn(w.t, w.dir, []string{"OFFER_DIR=" + w.dir, "PICK=" + pick}, []string{"common-pure", "session-registry", "tmux-session"}, offerScript, want)

	return w.res.stdout
}

// offered is the names the picker was shown, the new-session row left out, or "none".
func (w *offerWorld) offered() string {
	w.t.Helper()

	raw, err := rootfs.ReadFile(filepath.Join(w.dir, "picker.rows"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "none"
		}

		w.t.Fatal(err)
	}

	var names []string

	for _, l := range strings.Split(string(raw), "\n") {
		if l == "" || l == "Start a new session here" {
			continue
		}

		names = append(names, strings.Fields(l)[0])
	}

	return strings.Join(names, " ")
}

func (w *offerWorld) file(name string) string {
	w.t.Helper()

	return fileText(w.t, filepath.Join(w.dir, name))
}

func TestTheReattachOfferKeepsTeams(t *testing.T) {
	w := newOfferWorld(t)

	same(t, "no --teams: every detached session is offered, as before", "attach ccy-app-3\nrc=0", w.offer("", "ccy-app-3"))
	same(t, "  all four", "ccy-app ccy-app-2 ccy-app-3 ccy-app-4", w.offered())

	rows := w.file("picker.rows")
	if strings.Contains(rows, "seats ") {
		t.Errorf("no seats column without --teams: %q", rows)
	}

	if !strings.Contains(rows, "Start a new session here") {
		t.Errorf("starting a new session is a row of its own, not a key: %q", rows)
	}

	same(t, "choosing that row starts a new session", "create\nrc=0", w.offer("", "Start a new session here"))
	same(t, "--teams 2@team-a: only the session holding it", "attach ccy-app-2\nrc=0", w.offer("2@team-a", "ccy-app-2"))
	same(t, "  it alone is offered", "ccy-app-2", w.offered())

	if !strings.Contains(w.file("picker.rows"), "seats 2@team-a,qa@team-b") {
		t.Errorf("it is shown with the seats it holds: %q", w.file("picker.rows"))
	}

	if !strings.Contains(w.file("picker.header"), "that hold a seat of 2@team-a") {
		t.Errorf("the header says why these: %q", w.file("picker.header"))
	}

	w.offer("1@team-a,qa@team-b", "")
	same(t, "a list sharing one seat with each of two sessions: both", "ccy-app ccy-app-2", w.offered())
	same(t, "Esc in the filtered offer: quit", "quit\nrc=0", w.offer("1@team-a", ""))
	same(t, "seats no detached session holds: no offer, a new session", "create\nrc=0", w.offer("9@team-a", ""))
	same(t, "  the picker never opened", "none", w.offered())

	if strings.Count(w.res.stderr, "No detached session here holds 9@team-a") != 1 {
		t.Errorf("one line says why: %q", w.res.stderr)
	}

	same(t, "a seat only a session open elsewhere holds: no offer, it is named", "create\nrc=0", w.offer("1@team-b", ""))

	if !strings.Contains(w.res.stderr, "Open in other terminals: ccy-app-5") {
		t.Errorf("it is named as open in another terminal: %q", w.res.stderr)
	}
}

func TestTheLaunchsTeamsListIsReadFromItsArguments(t *testing.T) {
	arg := func(args ...string) string {
		t.Helper()

		return runLibIn(t, t.TempDir(), nil, []string{"tmux-session"}, "ccy_tmux_teams_arg \"$@\"\n", args...).stdout
	}

	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"read from its arguments": {[]string{"--no-ssh", "--teams", "1@a", "-c"}, "1@a"},
		"and from --teams=":       {[]string{"--teams=1@a,2@b"}, "1@a,2@b"},
		"never after --":          {[]string{"--", "--teams", "1@a"}, ""},
		"none: nothing":           {[]string{"--no-ssh"}, ""},
	} {
		if got := strings.TrimSpace(arg(tc.args...)); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestAPickerRowIsNameStateDirectoryWithAnOptionalColumn(t *testing.T) {
	row := func(args ...string) string {
		t.Helper()

		res := runLibIn(t, t.TempDir(), []string{"HOME=/home/u"}, []string{"tmux-session"}, "ccy_tmux_row \"$@\"\n", args...)

		return strings.Join(strings.Fields(res.stdout), " ")
	}

	same(t, "a row is name, state, directory", "ccy-app detached ~/code/p", row("ccy-app", "0", "/home/u/code/p"))
	same(t, "an extra column sits before the directory", "ccy-app detached seats 1@a ~/code/p", row("ccy-app", "0", "/home/u/code/p", "seats 1@a"))
	same(t, "an attached session says open elsewhere", "ccy-app open elsewhere ~/code/p", row("ccy-app", "1", "/home/u/code/p"))
}
