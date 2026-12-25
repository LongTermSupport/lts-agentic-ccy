package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports the argument and re-attach part of scripts/test-ccy-teams.bash of fedora-desktop: --teams is
// rewritten to its canonical list, a restart or restore keeps it while a plain launch stays plain, and
// the re-attach offer shows only the detached sessions that hold the seats the launch names.

// teamsLibs is the prelude of these cases: $1 is the folder holding lib/, the rest of the arguments
// are the case's own.
const teamsLibs = `LIBROOT="$1"; shift
for lib in common-pure agent-bus-seats session-registry ssh-handling restart-request tmux-session; do
    source "$LIBROOT/lib/$lib.bash" || exit 90
done
`

func (w *seatsWorld) libs(body string, args ...string) string {
	w.t.Helper()

	return w.bashIn(teamsLibs+body, w.environ(), append([]string{w.handoffWorld.lib}, args...)...).stdout
}

func TestTeamsFlagIsRewrittenToItsCanonicalList(t *testing.T) {
	t.Parallel()

	w := newSeatsWorld(t)
	canon := func(args ...string) string {
		return w.libs(`ccy_teams_canonical_args "$@" | tr '\0' '|'`, args...)
	}

	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"--teams <list> becomes --teams <canonical>, the rest untouched", []string{"3", "4", "a@x,b@y", "--token", "t", "--teams", " a@x , b@y", "--resume"}, "--token|t|--teams|a@x,b@y|--resume|"},
		{"--teams=<list> becomes --teams <canonical>", []string{"1", "1", "a@x", "--teams= a@x", "-c"}, "--teams|a@x|-c|"},
		{"an argument after -- that reads --teams is left alone", []string{"1", "2", "a@x", "--teams", "a@x", "--", "--teams", "z"}, "--teams|a@x|--|--teams|z|"},
	} {
		if got := canon(c.args...); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTeamsARestartOrRestoreKeepsTheTeamsAndAPlainLaunchStaysPlain(t *testing.T) {
	t.Parallel()

	w := newSeatsWorld(t)
	sid := "0b4a8d4e-1c2f-4e5a-9b6c-7d8e9f0a1b2c"
	reg := func(args ...string) string {
		return w.libs(`"$@" | tr '\n\0' '||'`, args...)
	}

	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"a restore replays --teams and its list", []string{"ccy_registry_replay_args", "ccy", "--teams", "a@x,b@y", "--no-ssh", "first message"}, "--teams|a@x,b@y|--no-ssh|"},
		{"a restore replays --teams=<list>", []string{"ccy_registry_replay_args", "ccy", "--teams=a@x"}, "--teams=a@x|"},
		{"a plain launch's restore has no --teams", []string{"ccy_registry_replay_args", "ccy", "--no-ssh"}, "--no-ssh|"},
		{"a restart keeps --teams and its list", []string{"ccy_restart_relaunch_args", sid, "--teams", "a@x", "--token", "t"}, "--teams|a@x|--resume|" + sid + "|"},
		{"a restart keeps two teams together", []string{"ccy_restart_relaunch_args", sid, "--teams", "a@x,b@y", "--token", "t"}, "--teams|a@x,b@y|--resume|" + sid + "|"},
		{"a plain launch's restart has no --teams", []string{"ccy_restart_relaunch_args", sid, "--token", "t"}, "--resume|" + sid + "|"},
	} {
		if got := reg(c.args...); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// offerScript is ccy_tmux_offer for project "app", with the tmux listing and the picker replaced. The
// sessions: ccy-app (seat 1@team-a), ccy-app-2 (2@team-a,qa@team-b), ccy-app-3 (no --teams), ccy-app-4
// (no record), all detached in the project directory, and ccy-app-5 (1@team-b) open in another
// terminal. The registry records are real, written by ccy_registry_write.
const offerScript = `. "$LIB_DIR/lib/common-pure.bash"
. "$LIB_DIR/lib/session-registry.bash"
. "$LIB_DIR/lib/tmux-session.bash"
export CCY_STATE_DIR="$OFFER_DIR/state"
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

// offeredIn names the sessions the picker was shown, or none when it was never opened.
func offeredIn(rows string) func() string {
	return func() string {
		text, err := rootfs.ReadFile(rows)
		if err != nil {
			return "none"
		}

		var names []string

		for _, l := range strings.Split(string(text), "\n") {
			if f := strings.Fields(l); len(f) > 0 && l != "Start a new session here" {
				names = append(names, f[0])
			}
		}

		return strings.Join(names, " ")
	}
}

func fileHas(path, fragment string) bool {
	raw, err := rootfs.ReadFile(path)

	return err == nil && strings.Contains(string(raw), fragment)
}

func newWant(t *testing.T) func(name, want, got string) {
	t.Helper()

	return func(name, want, got string) {
		t.Helper()

		if got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func newWantTrue(t *testing.T) func(name string, ok bool) {
	t.Helper()

	return func(name string, ok bool) {
		t.Helper()

		if !ok {
			t.Error(name)
		}
	}
}

func TestTeamsTheReattachOfferKeepsTheTeams(t *testing.T) {
	t.Parallel()

	w := newSeatsWorld(t)
	offerDir := filepath.Join(w.scratch, "offer")
	dir := filepath.Join(offerDir, "work")
	rows := filepath.Join(offerDir, "picker.rows")
	header := filepath.Join(offerDir, "picker.header")
	errFile := filepath.Join(offerDir, "offer.err")

	for _, path := range []string{filepath.Join(offerDir, "state"), dir} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	offer := func(teams, pick string) string {
		t.Helper()

		for _, path := range []string{rows, header} {
			removeIfPresent(t, path)
		}

		sessions, err := filepath.Glob(filepath.Join(offerDir, "state", "sessions", "*"))
		if err != nil {
			t.Fatal(err)
		}

		for _, s := range sessions {
			removeIfPresent(t, s)
		}

		res := w.bashIn("cd \"$WORKDIR\" || exit 91\n"+offerScript,
			w.environ("LIB_DIR="+w.handoffWorld.lib, "OFFER_DIR="+offerDir, "PICK="+pick, "WORKDIR="+dir), teams)
		if err := rootfs.WriteFile(errFile, []byte(res.stderr), 0o600); err != nil {
			t.Fatal(err)
		}

		return res.stdout
	}
	offered, contains, want, wantTrue := offeredIn(rows), fileHas, newWant(t), newWantTrue(t)

	want("no --teams: every detached session is offered, as before", "attach ccy-app-3\nrc=0", offer("", "ccy-app-3"))
	want("  all four", "ccy-app ccy-app-2 ccy-app-3 ccy-app-4", offered())
	wantTrue("  no seats column", !contains(rows, "seats "))
	wantTrue("  starting a new session is a row of its own, not a key", contains(rows, "Start a new session here"))
	want("choosing that row starts a new session", "create\nrc=0", offer("", "Start a new session here"))

	want("--teams 2@team-a: only the session holding it", "attach ccy-app-2\nrc=0", offer("2@team-a", "ccy-app-2"))
	want("  it alone is offered", "ccy-app-2", offered())
	wantTrue("  with the seats it holds", contains(rows, "seats 2@team-a,qa@team-b"))
	wantTrue("  the header says why these", contains(header, "that hold a seat of 2@team-a"))

	offer("1@team-a,qa@team-b", "")
	want("a list sharing one seat with each of two sessions: both", "ccy-app ccy-app-2", offered())

	want("Esc in the filtered offer: quit", "quit\nrc=0", offer("1@team-a", ""))
	want("seats no detached session holds: no offer, a new session", "create\nrc=0", offer("9@team-a", ""))
	want("  the picker never opened", "none", offered())
	wantTrue("  one line says why", strings.Count(fileText(t, errFile), "No detached session here holds 9@team-a") == 1)

	want("a seat only a session open elsewhere holds: no offer, it is named", "create\nrc=0", offer("1@team-b", ""))
	wantTrue("  as open in another terminal", contains(errFile, "Open in other terminals: ccy-app-5"))
}

func TestTeamsTheLaunchsTeamsAreReadFromItsArguments(t *testing.T) {
	t.Parallel()

	w := newSeatsWorld(t)
	arg := func(args ...string) string {
		return strings.TrimSuffix(w.libs(`ccy_tmux_teams_arg "$@"`, args...), "\n")
	}

	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"the launch's --teams is read from its arguments", []string{"--no-ssh", "--teams", "1@a", "-c"}, "1@a"},
		{"  and from --teams=", []string{"--teams=1@a,2@b"}, "1@a,2@b"},
		{"  never after --", []string{"--", "--teams", "1@a"}, ""},
		{"  none: nothing", []string{"--no-ssh"}, ""},
	} {
		if got := arg(c.args...); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// The picker rows ccy_tmux_row prints: the state words are what the pickers test for, and the extra
// column is absent, not blank, when it is not given.
func TestTeamsThePickerRowsAreNameStateAndDirectory(t *testing.T) {
	t.Parallel()

	w := newSeatsWorld(t)
	row := func(args ...string) string {
		out := w.bashIn(teamsLibs+`HOME=/home/u ccy_tmux_row "$@"`, w.environ(), append([]string{w.handoffWorld.lib}, args...)...).stdout

		return strings.Join(strings.Fields(out), " ")
	}

	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"a row is name, state, directory", []string{"ccy-app", "0", "/home/u/code/p"}, "ccy-app detached ~/code/p"},
		{"  an extra column sits before the directory", []string{"ccy-app", "0", "/home/u/code/p", "seats 1@a"}, "ccy-app detached seats 1@a ~/code/p"},
		{"  an attached session says open elsewhere", []string{"ccy-app", "1", "/home/u/code/p"}, "ccy-app open elsewhere ~/code/p"},
	} {
		if got := row(c.args...); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
