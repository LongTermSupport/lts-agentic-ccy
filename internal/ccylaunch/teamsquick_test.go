package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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

// Ports the headless Quick Launch layer of scripts/test-ccy-teams.bash of fedora-desktop: the Quick
// Launch block cut out of the real launcher, run in a project with the Go front beside it (which reads
// and writes the saved choices), against stand-ins for the prompt, ccy-teams and the question of
// whether anybody is there. A launch nobody attends takes the saved choices and never prompts; a saved
// team is only ever taken by a person answering yes.

// quickDriver runs the lifted block the way the launcher reaches it. Its read answers QUICK_ANSWER as
// typed (empty is a bare Enter) and, with QUICK_ANSWER unset, is end of input, so nothing is set.
const quickDriver = `print_error() { printf "ERROR: %s\n" "$*" >&2; }
token_expiry_label() { :; }
read() {
    if [ "$1" = -rp ]; then
        echo PROMPT >>"$PROMPT_LOG"
        [ -n "${QUICK_ANSWER+set}" ] || return 1
        printf -v "$3" "%s" "$QUICK_ANSWER"; return 0
    fi
    builtin read "$@"
}
ccy_launch_teams() { printf "%s\n" "$TEAMS_LIST" >"$TEAMS_LOG"; CCY_SEATS="$TEAMS_LIST"; }
ccy_nobody_to_ask() { [ "${QUICK_NOBODY:-false}" = true ]; }
ccy_launch_unattended() { [ "$HEADLESS_MODE" = true ] || ccy_nobody_to_ask || [ "$SESSION_RESTORE" = true ]; }
ccy-teams() {
    if [ "$1" = describe-seats ]; then printf "%s%s%s\n" "$3" "${4:-none}" "${4:+ (worker)}"; return 0; fi
    printf "%s\n" "$*" >>"$TEAMS_REC"; return "${FAKE_RECORD_RC:-0}"
}
CONFIG_VERSION=2 CCY_VERSION=9.9.9 CCY_HASH=h TOKEN_DIR=/nonexistent CCY_PROMPT_QUICK_LAUNCH="?"
SCRIPT_DIR="$QUICK_FRONT_DIR"
HEADLESS_MODE="$1" SESSION_RESTORE="${QUICK_RESTORE:-false}" NO_SSH_MODE=false SSH_KEYS=() SPECIFIED_TOKEN=""
SPECIFIED_NETWORK="" NO_NETWORK_MODE=false NETWORK_FROM_CONFIG=false
TEAMS_GIVEN="${QUICK_TEAMS_GIVEN:-false}" TEAMS_LIST="${QUICK_TEAMS_LIST:-}" CCY_SEATS="" CCY_ORIG_ARGS=(--orig)
CCY_SESSION_NAME="${QUICK_SESSION-ccy-proj-1}" NO_BUS_MODE="${QUICK_NO_BUS:-false}"
[ "${2:-}" = --no-ssh ] && NO_SSH_MODE=true
. "$QUICK_LIBS/launch-summary.bash"
. "$QUICK_BLOCK" >"$QUICK_OUT"
printf "%s|%s" "$TEAMS_LIST" "${CCY_ORIG_ARGS[*]}" >"$TEAMS_END"
printf "%s" "${quick_kept_team:-}" >"$TEAMS_KEPT"
printf "%s" "$CCY_SEATS" >"$TEAMS_SEATS"
printf "%s" "${CCY_NO_PROJECT_NETWORK:-false}" >"$QUICK_NO_PROJECT_NET"
printf "token=%s keys=%s no_ssh=%s net=%s no_net=%s" "$SPECIFIED_TOKEN" "${SSH_KEYS[*]}" \
    "$NO_SSH_MODE" "$SPECIFIED_NETWORK" "$NO_NETWORK_MODE"
`

// quickFiles are what a run leaves for the case to read; each is emptied before a run.
var quickFiles = []string{"prompt", "out", "err", "teams-launched", "teams-end", "teams-recorded", "teams-kept", "teams-seats", "no-project-net"}

type quickWorld struct {
	*handoffWorld
	front, failing, block, driver, tellBin, tellLog, proj string
}

func newQuickWorld(t *testing.T) *quickWorld {
	t.Helper()

	w := &quickWorld{handoffWorld: newHandoffWorld(t)}
	w.front = filepath.Join(w.scratch, "front")
	w.failing = filepath.Join(w.scratch, "front-fails")
	w.proj = filepath.Join(w.scratch, "proj")
	w.block = filepath.Join(w.scratch, "quick.bash")
	w.driver = filepath.Join(w.scratch, "quick-driver.bash")
	w.tellBin = filepath.Join(w.scratch, "tell-bin")
	w.tellLog = filepath.Join(w.scratch, "tell.log")

	for _, dir := range []string{w.front, w.failing, w.tellBin, filepath.Join(w.proj, ".claude", "ccy")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	buildFront(t, filepath.Join(w.front, "claude-yolo"))

	// A front that cannot read the file, as for a permissions or read error (which root cannot be
	// given on a regular file).
	failing := "#!/bin/bash\necho \"ccy: cannot read the saved launch configuration " + w.conf() + ": permission denied\" >&2\nexit 1\n"
	// The front tells the team's coordinator through ccy-teams on PATH: a stand-in records the tell.
	tell := "#!/bin/bash\nprintf '%s\\n' \"$*\" >>" + w.tellLog + "\n"

	for path, text := range map[string]string{
		filepath.Join(w.failing, "claude-yolo"): failing, filepath.Join(w.tellBin, "ccy-teams"): tell,
		w.driver: quickDriver, w.block: w.liftBlock(),
	} {
		if err := rootfs.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	return w
}

// buildFront builds the Go front, the way the install lays it, at path.
func buildFront(t *testing.T, path string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), testbound.Build)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false", "-o", path, "./cmd/claude-yolo")
	build.Dir = modroot.Dir(t)

	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build claude-yolo: %v\n%s", err, raw)
	}
}

// liftBlock is load_launch_config and the Quick Launch block of the launcher, cut out of it.
func (w *quickWorld) liftBlock() string {
	w.t.Helper()

	launcher := fileText(w.t, filepath.Join(w.lib, "claude-yolo"))
	function := "load_launch_config() {" + between(w.t, launcher, "\nload_launch_config() {", "\n}\n") + "\n}\n"
	block := between(w.t, launcher, "\n# Try to load previous launch configuration", "\n# A headless launch never unlocks an SSH key")

	text := function + "# Try to load previous launch configuration" + block + "\n"
	if !strings.Contains(text, "if load_launch_config; then") {
		w.t.Fatal("the Quick Launch block was not found in the launcher")
	}

	return text
}

func (w *quickWorld) conf() string {
	return filepath.Join(w.proj, ".claude", "ccy", ".last-launch.conf")
}

func (w *quickWorld) file(name string) string { return filepath.Join(w.scratch, name+".txt") }

func (w *quickWorld) env(extra ...string) []string {
	var env []string

	for _, pair := range os.Environ() {
		drop := false

		for _, prefix := range []string{"QUICK_", "TEAMS_", "FAKE_", "LAST_", "CCY_PIN_", "PROMPT_LOG", "GIT_CONFIG_"} {
			drop = drop || strings.HasPrefix(pair, prefix)
		}

		if !drop {
			env = append(env, pair)
		}
	}

	base := []string{
		"QUICK_BLOCK=" + w.block, "QUICK_LIBS=" + filepath.Join(w.lib, "lib"), "QUICK_FRONT_DIR=" + w.front,
		"PROMPT_LOG=" + w.file("prompt"), "QUICK_OUT=" + w.file("out"), "TEAMS_LOG=" + w.file("teams-launched"),
		"TEAMS_END=" + w.file("teams-end"), "TEAMS_REC=" + w.file("teams-recorded"), "TEAMS_KEPT=" + w.file("teams-kept"),
		"TEAMS_SEATS=" + w.file("teams-seats"), "QUICK_NO_PROJECT_NET=" + w.file("no-project-net"),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
	}

	return append(append(env, base...), extra...)
}

// save writes the saved choices through the front, as the launcher does, so they are the pinned
// content a launch nobody attends takes.
func (w *quickWorld) save(token, keys, network string, teams ...string) {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, filepath.Join(w.front, "claude-yolo"), "--write-launch-config", w.proj)
	cmd.Env = w.env()
	cmd.Stdin = strings.NewReader(saveText(token, keys, network, teams...))

	if raw, err := cmd.CombinedOutput(); err != nil {
		w.t.Fatalf("the front did not save the launch choices: %v\n%s", err, raw)
	}
}

// saveText is a format-2 file's text, as the launcher writes it.
func saveText(token, keys, network string, teams ...string) string {
	return fmt.Sprintf("SAVED_CONFIG_VERSION=2\nSAVED_CCY_VERSION=\"9.9.9\"\nSAVED_CCY_HASH=\"h\"\nLAST_TOKEN=%q\nLAST_SSH_KEYS=%q\nLAST_NETWORK=%q\nLAST_TEAMS=%q\n",
		token, keys, network, strings.Join(teams, ""))
}

// quick runs the Quick Launch block, in the project, and gives the choices it left, whether a prompt
// was reached and the exit code, as one line.
func (w *quickWorld) quick(env []string, headless bool, flags ...string) string {
	w.t.Helper()

	for _, name := range quickFiles {
		if err := rootfs.WriteFile(w.file(name), nil, 0o600); err != nil {
			w.t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", append([]string{w.driver, strconv.FormatBool(headless)}, flags...)...)
	cmd.Dir = w.proj
	cmd.Env = w.env(env...)

	var out, errOut bytes.Buffer

	cmd.Stdout, cmd.Stderr = &out, &errOut
	code := 0

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("bash did not run: %v", err)
		}

		code = exit.ExitCode()
	}

	if err := rootfs.WriteFile(w.file("err"), errOut.Bytes(), 0o600); err != nil {
		w.t.Fatal(err)
	}

	return fmt.Sprintf("%s rc=%d prompt=%s", out.String(), code, yesNo(strings.TrimSpace(fileText(w.t, w.file("prompt"))) != ""))
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}

	return "no"
}

// said is whether the last run said fragment on stderr; wrote is what it left in a file.
func (w *quickWorld) said(fragment string) bool {
	w.t.Helper()

	return strings.Contains(fileText(w.t, w.file("err")), fragment)
}

func (w *quickWorld) wrote(name string) string {
	w.t.Helper()

	return fileText(w.t, w.file(name))
}

// teamsAfter is whether the team launch ran, for what list, and the arguments a restart would replay.
func (w *quickWorld) teamsAfter(env []string, headless bool) string {
	w.t.Helper()
	w.quick(env, headless)

	return fmt.Sprintf("ran=%s end=%s", strings.ReplaceAll(w.wrote("teams-launched"), "\n", ""), w.wrote("teams-end"))
}

// recordedAfter is what the launch put into its session's record (ccy-teams record-seats calls), or none.
func (w *quickWorld) recordedAfter(env []string, headless bool) string {
	w.t.Helper()
	w.quick(env, headless)

	rec := strings.TrimRight(w.wrote("teams-recorded"), "\n")
	if rec == "" {
		return "none"
	}

	return strings.ReplaceAll(rec, "\n", "|")
}

func (w *quickWorld) tellHas(fragment string) bool {
	w.t.Helper()

	return strings.Contains(fileText(w.t, w.tellLog), fragment)
}

func (w *quickWorld) resetTell() {
	w.t.Helper()

	if err := rootfs.WriteFile(w.tellLog, nil, 0o600); err != nil {
		w.t.Fatal(err)
	}
}

const (
	savedChoices = "token=personal keys=/keys/id_a no_ssh=false net=proj_net no_net=false rc=0 prompt=no"
	noSavedTeam  = "ran= end=|--orig"
)

func TestQuickHeadlessTakesTheSavedChoicesAndNeverPrompts(t *testing.T) {
	t.Parallel()

	w := newQuickWorld(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)

	w.save("personal", "/keys/id_a", "proj_net")
	want("headless with saved choices: taken, no prompt", savedChoices, w.quick(nil, true))
	wantTrue("  the Quick Launch banner went to stderr, nothing to stdout",
		strings.TrimSpace(w.wrote("out")) == "" && w.said("Headless launch: using the previous configuration"))

	w.save("personal", "/keys/id_a", "proj_net")
	wantTrue("interactive with saved choices: the prompt is still asked", strings.Contains(w.quick(nil, false), "prompt=yes"))

	// No saved network is what an interactive launch onto the default network saves too, so a headless
	// replay of it joins the default network, as that launch did, and skips the project-network
	// detection and its offers. It is not --no-network.
	w.save("personal", "", "")
	want("headless, saved with no key and no network: those are the choices, not a menu",
		"token=personal keys= no_ssh=true net= no_net=false rc=0 prompt=no", w.quick(nil, true))
	want("  no project network, but not --no-network: the default network, without detection", "true", w.wrote("no-project-net"))

	w.save("personal", "/keys/id_a", "")
	w.quick(nil, false)
	want("  interactive, the same record: detection as before", "false", w.wrote("no-project-net"))

	w.save("", "/keys/id_a", "")
	wantTrue("headless, saved with no token: refused, no prompt", strings.Contains(w.quick(nil, true), "rc=1 prompt=no"))

	if err := os.Remove(w.conf()); err != nil {
		t.Fatal(err)
	}

	wantTrue("headless with no saved choices: refused, no prompt", strings.Contains(w.quick(nil, true), "rc=1 prompt=no"))
	wantTrue("  it says how to launch instead", w.said("--token"))
}

func TestQuickChoicesAContainerRewroteAreNotTakenUnattended(t *testing.T) {
	t.Parallel()

	w := newQuickWorld(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)
	tellPath := "PATH=" + w.tellBin + ":" + os.Getenv("PATH")
	rewritten := func() {
		w.save("personal", "/keys/id_a", "proj_net")

		if err := rootfs.WriteFile(w.conf(), []byte(saveText("personal", "/home/u/.ssh/id_other", "evil_net")), 0o600); err != nil {
			t.Fatal(err)
		}

		w.resetTell()
	}

	// The hazard: a container rewrote the saved choices (another key, its own network). A launch nobody
	// attends refuses them, naming the file and the verb that approves it. An attended one with no
	// terminal on its stdin and stderr is refused the same way, and the launcher asks each choice.
	rewritten()
	wantTrue("max, headless, choices ccy did not write: refused, no prompt",
		strings.Contains(w.quick([]string{"CCY_PIN_LEVEL=max", tellPath}, true), "rc=1 prompt=no"))
	wantTrue("  it names the file and the approve verb",
		w.said(w.conf()) && w.said("ccy-teams approve last-launch "+w.proj))
	wantTrue("  and the refusal is told to the team's coordinator", w.tellHas("internal checkout-pin tell "+w.proj+" ccy did not take"))

	got := w.quick([]string{"CCY_PIN_LEVEL=max", tellPath}, false)
	wantTrue("  interactive with no terminal to ask at: the choices are not taken",
		!strings.Contains(got, "id_other") && !strings.Contains(got, "evil_net"))
	wantTrue("  it names the approve verb, and asks each choice instead",
		w.said("ccy-teams approve last-launch "+w.proj) && w.said("Reconfiguring"))

	// The default level (relaxed): a restore nobody attends starts with the changed choices, warns on
	// stderr and tells the team's coordinator.
	rewritten()
	want("default level, a restore with changed choices: taken cleanly, no prompt",
		"token=personal keys=/home/u/.ssh/id_other no_ssh=false net=evil_net no_net=false rc=0 prompt=no",
		w.quick([]string{"CCY_PIN_LEVEL=", "QUICK_RESTORE=true", tellPath}, false))
	wantTrue("  warned of on stderr, and told to the team's coordinator",
		w.said("pin level relaxed") && w.tellHas("internal checkout-pin tell "+w.proj+" ccy applied"))

	want("headless with a launch-choice flag: the block is not entered",
		"token= keys= no_ssh=true net= no_net=false rc=0 prompt=no", w.quick(nil, true, "--no-ssh"))
}

func TestQuickASavedTeamIsOnlyTakenByAPersonSayingYes(t *testing.T) {
	t.Parallel()

	w := newQuickWorld(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)
	team := func(teams ...string) { w.save("personal", "/keys/id_a", "proj_net", teams...) }

	// A plain launch is on no team. Only --teams, or a person answering the Quick Launch offer that
	// shows the team, may put a session in one; nobody answers a headless launch, a launch with no
	// terminal or a restore, so their saved seats are never taken.
	team("dev1@team-a")
	want("headless, a saved team: not launched into, a restart would replay none", noSavedTeam, w.teamsAfter(nil, true))
	wantTrue("  it says the saved team is not taken", w.said("not its team"))

	team("dev1@team-a")
	wantTrue("  the rest of the saved choices are still taken",
		strings.Contains(w.quick(nil, true), "token=personal keys=/keys/id_a"))

	team("dev1@team-a")
	want("  and it records nothing", "none", w.recordedAfter(nil, true))

	team("dev1@team-a")
	want("no terminal to ask on, a saved team: not launched into", noSavedTeam, w.teamsAfter([]string{"QUICK_NOBODY=true"}, false))
	wantTrue("  it says the saved team is not taken", w.said("not its team"))
	wantTrue("  the summary says no team, never the saved one's seat and role", w.said("Team:    none") && !w.said("(worker)"))

	team("dev1@team-a")
	w.quick([]string{"QUICK_ANSWER=y"}, false)
	wantTrue("interactive: the summary shows the team, its seat and its role", w.said("Team:    dev1@team-a (worker)"))

	team("dev1@team-a,qa2@team-b")
	want("  several seats are kept together",
		"ran=dev1@team-a,qa2@team-b end=dev1@team-a,qa2@team-b|--orig --teams dev1@team-a,qa2@team-b",
		w.teamsAfter([]string{"QUICK_ANSWER=y"}, false))

	team("dev1@team-a")
	want("interactive, y typed: the team comes with it", "ran=dev1@team-a end=dev1@team-a|--orig --teams dev1@team-a",
		w.teamsAfter([]string{"QUICK_ANSWER=y"}, false))

	// A plain ccy whose Quick Launch takes the saved seats leaves them in CCY_SEATS in the launcher's
	// own shell, which the one ccy_seats_take below is given, so the launch block is printed as for
	// --teams.
	team("dev1@team-a")
	w.quick([]string{"QUICK_ANSWER=y"}, false)
	want("  the seats are the launch's own to take (CCY_SEATS)", "dev1@team-a", w.wrote("teams-seats"))

	team("dev1@team-a")
	want("interactive, a bare Enter (the default yes): the team comes with it",
		"ran=dev1@team-a end=dev1@team-a|--orig --teams dev1@team-a", w.teamsAfter([]string{"QUICK_ANSWER="}, false))

	team("dev1@team-a")
	want("interactive, n typed: no team", noSavedTeam, w.teamsAfter([]string{"QUICK_ANSWER=n"}, false))
	wantTrue("  and no saved choice is taken", strings.HasPrefix(w.quick([]string{"QUICK_ANSWER=n"}, false), "token= keys= "))

	team("dev1@team-a")
	want("interactive, end of input (Ctrl-D) is not a yes: no team", noSavedTeam, w.teamsAfter(nil, false))
	wantTrue("  it says the saved team is not taken", w.said("not its team"))

	team("dev1@team-a")
	want("  and it records nothing", "none", w.recordedAfter(nil, false))

	team("dev1@team-a")
	want("a session restore never takes the saved team: it is in a team only if its own record says so", noSavedTeam,
		w.teamsAfter([]string{"QUICK_RESTORE=true"}, false))
	want("  and it records nothing", "none", w.recordedAfter([]string{"QUICK_RESTORE=true"}, false))
}

func TestQuickALaunchOnNoTeamKeepsTheSavedTeamToWriteBack(t *testing.T) {
	t.Parallel()

	w := newQuickWorld(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)

	// A launch on no team (--no-bus, or --opencode, which sets it) is asked as usual, takes the saved
	// choices on a yes, but not the team, which it keeps to write back for the next launch.
	for _, answer := range []string{"y", "n"} {
		env := []string{"QUICK_NO_BUS=true", "QUICK_ANSWER=" + answer}

		w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a")
		want("no bus kit, "+answer+" typed: no team is launched into", noSavedTeam, w.teamsAfter(env, false))
		want("  the saved team is kept to write back", "dev1@team-a", w.wrote("teams-kept"))
		wantTrue("  no Team line offers it", !w.said("Team:    dev1@team-a"))

		w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a")
		want("  and it records nothing", "none", w.recordedAfter(env, false))
	}

	w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a")
	got := w.quick([]string{"QUICK_NO_BUS=true", "QUICK_ANSWER=y"}, false)
	wantTrue("no bus kit, y typed: the other saved choices are taken", strings.HasPrefix(got, "token=personal keys=/keys/id_a "))

	w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a")
	w.quick([]string{"QUICK_ANSWER=y"}, false)
	want("a launch with the bus keeps nothing aside", "", w.wrote("teams-kept"))
}

func TestQuickATeamGoesIntoTheSessionsRecordAsAnExplicitOneDoes(t *testing.T) {
	t.Parallel()

	w := newQuickWorld(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)
	yes := []string{"QUICK_ANSWER=y"}

	w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a")
	want("a quick-launched team goes into the session's own record, as an explicit --teams does",
		"record-seats ccy-proj-1 dev1@team-a", w.recordedAfter(yes, false))

	w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a,qa2@team-b")
	want("  two quick-launched teams go into the record together",
		"record-seats ccy-proj-1 dev1@team-a,qa2@team-b", w.recordedAfter(yes, false))

	w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a")
	want("  a launch that is no session of its own (run from inside another session's pane) records nothing", "none",
		w.recordedAfter([]string{"QUICK_SESSION=", "QUICK_ANSWER=y"}, false))

	w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a")
	wantTrue("  a record that cannot be written stops the launch",
		strings.Contains(w.quick([]string{"FAKE_RECORD_RC=1", "QUICK_ANSWER=y"}, false), "rc=1 prompt="))

	w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a")
	want("an explicit --teams records nothing here (the launch's arguments carry it)", "none",
		w.recordedAfter([]string{"QUICK_TEAMS_GIVEN=true", "QUICK_TEAMS_LIST=other-team", "QUICK_ANSWER=y"}, false))

	w.save("personal", "/keys/id_a", "proj_net", "")
	want("a launch with no saved team records nothing", "none", w.recordedAfter(yes, false))

	w.save("personal", "/keys/id_a", "proj_net", "")
	want("saved with no team: none is launched into", noSavedTeam, w.teamsAfter(nil, true))
	wantTrue("  the summary says none", w.said("Team:    none"))

	given := []string{"QUICK_TEAMS_GIVEN=true", "QUICK_TEAMS_LIST=other-team"}

	w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a")
	want("an explicit --teams overrides the saved team", "ran= end=other-team|--orig", w.teamsAfter(given, true))
	wantTrue("  the summary shows the team given, not the saved one", w.said("Team:    other-team"))
	wantTrue("  the saved one is not shown", !w.said("dev1@team-a"))

	w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a")
	want("only --teams given: the Quick Launch offer still runs (token, keys and network from the file)", savedChoices,
		w.quick(given, true))

	// A launch on no team that left a saved one alone writes that one back.
	launcher := fileText(t, filepath.Join(w.lib, "claude-yolo"))
	want("the launcher saves the team it launched into", "1",
		strconv.Itoa(strings.Count(launcher, `LAST_TEAMS="${CCY_SEATS:-${quick_kept_team:-}}"`)))
}
