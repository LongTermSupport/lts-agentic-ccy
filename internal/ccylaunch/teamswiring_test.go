package ccylaunch

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// Ports the wiring layer of scripts/test-ccy-teams.bash of fedora-desktop: how the launcher is joined
// to the seats and the bus libraries, read from the launcher itself. The cases of that layer which
// check the fedora-desktop pin and play (that the pin's ccy_libs names each lib, and that the play
// installs them) live with that pin and play, not here.

// wiringLauncher is the text of the launcher.
func wiringLauncher(t *testing.T) string {
	t.Helper()

	return fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
}

// lineOf is the number of the first line matching re in text, or 0.
func lineOf(text, pattern string) int {
	re := regexp.MustCompile(pattern)

	for i, line := range strings.Split(text, "\n") {
		if re.MatchString(line) {
			return i + 1
		}
	}

	return 0
}

// lastLineOf is the number of the last line matching re in text, or 0.
func lastLineOf(text, pattern string) int {
	re := regexp.MustCompile(pattern)
	number := 0

	for i, line := range strings.Split(text, "\n") {
		if re.MatchString(line) {
			number = i + 1
		}
	}

	return number
}

func countOf(text, pattern string) string {
	return strconv.Itoa(len(regexp.MustCompile(pattern).FindAllString(text, -1)))
}

func TestWiringTheLauncherLoadsTheBusLibrariesAndKnowsTheFlags(t *testing.T) {
	t.Parallel()

	launcher := wiringLauncher(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)

	for _, lib := range []string{"agent-bus-seats", "agent-bus-membership"} {
		want(lib+" is in CCY_LIBS", "1", countOf(launcher, `(?m)^CCY_LIBS=\(.* `+lib+`( |\))`))
		want("the launcher sources "+lib, "1", strconv.Itoa(strings.Count(launcher, `source "$SCRIPT_DIR/lib/`+lib+`.bash"`)))
	}

	flagList := between(t, launcher, "            ccy_flags=(", "\n            )")

	want("--help documents --no-bus", "1", countOf(launcher, `(?m)^  --no-bus `))
	wantTrue("the did-you-mean list knows --no-bus", strings.Contains(flagList, "--no-bus"))
	want("the take call passes --no-bus and the container name", "1",
		strconv.Itoa(strings.Count(launcher, `"$NO_BUS_MODE" "$CONTAINER_NAME" || exit $?`)))
	want("--help documents --teams", "1", countOf(launcher, `(?m)^  --teams `))
	wantTrue("the did-you-mean list knows --teams", strings.Contains(flagList, "--teams"))
	want("the run line carries the seat arguments", "1", strconv.Itoa(strings.Count(launcher, `"${CCY_SEAT_RUN_ARGS[@]}"`)))
}

func TestWiringSeatTakeRunsJustBeforeTheContainerAndAfterTheChooser(t *testing.T) {
	t.Parallel()

	launcher := wiringLauncher(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)

	takeCall := `ccy_seats_take "$CCY_SEATS"`
	take := lineOf(launcher, regexp.QuoteMeta(takeCall))
	run := lineOf(launcher, regexp.QuoteMeta(`CLAUDE_CODE_OAUTH_TOKEN="$CLAUDE_OAUTH_TOKEN" GH_TOKEN="$GH_TOKEN" ccy_agent_container run $DOCKER_FLAGS --rm`))

	want("seat take is called once", "1", strconv.Itoa(strings.Count(launcher, takeCall)))
	wantTrue("seat take runs just before the container starts", take > 0 && run > 0 && take < run && run-take < 6)

	rewrite := lineOf(launcher, `ccy_teams_canonical_args`)
	insulate := lineOf(launcher, regexp.QuoteMeta(`ccy_token_handoff_insulate "$PROJECT_NAME"`))
	wantTrue("the canonical list replaces the given one before tmux records the session", rewrite > 0 && insulate > 0 && rewrite < insulate)

	chooseCall := `ccy-teams choose-teams --type=podman "--attended=$attended" "$TEAMS_LIST"`
	choose := lineOf(launcher, regexp.QuoteMeta(chooseCall))
	wantTrue("the chooser runs once, before the rewrite (so the chosen seat is what is replayed)",
		strings.Count(launcher, chooseCall) == 1 && rewrite > 0 && choose < rewrite)

	both := launcher + "\n" + fileText(t, filepath.Join(launcherDir(t), "lib", "agent-bus-seats.bash"))
	want("the launcher keeps no chooser logic of its own: no for-checkout, no resolve loop", "0",
		countOf(both, `for-checkout|ccy_seats_resolve|choose-seat`))
}

// needsChooser is whether the launcher's condition for asking the chooser holds for the list and
// whether anybody is there to ask.
func needsChooser(t *testing.T, condition, list, attended string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "needs-chooser.bash")
	script := "TEAMS_LIST=\"$1\" attended=\"$2\"\n" + condition + "\n echo yes\n else echo no\n fi\n"

	if err := rootfs.WriteFile(path, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), testbound.Wait)
	defer cancel()

	out, err := exec.CommandContext(ctx, "bash", path, list, attended).Output()

	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("bash did not run: %v", err)
	}

	return strings.TrimSpace(string(out))
}

func TestWiringTheChooserIsAskedForABareTeamsAndATeamAlone(t *testing.T) {
	t.Parallel()

	launcher := wiringLauncher(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)

	// The chooser is asked, attended, for a bare --teams and for a team named alone, never for a list
	// that already names every seat (so a saved Quick Launch list needs no ccy-teams). With nobody to
	// ask it is still asked for a team alone, told so, and takes a clear seat; a bare --teams then goes
	// to the seat check, which refuses it.
	var conditions []string

	for _, line := range strings.Split(launcher, "\n") {
		if strings.Contains(line, `TEAMS_LIST" =~ ,[^@,]+`) {
			conditions = append(conditions, line)
		}
	}

	if len(conditions) != 1 {
		t.Fatalf("the launcher holds %d chooser conditions, want 1: %q", len(conditions), conditions)
	}

	want("a bare --teams asks the chooser", "yes", needsChooser(t, conditions[0], "", "true"))
	want("a team alone asks it", "yes", needsChooser(t, conditions[0], "team-a", "true"))
	want("  and so does a team alone among seats", "yes", needsChooser(t, conditions[0], "1@team-a, team-b", "true"))
	want("a list naming every seat does not", "no", needsChooser(t, conditions[0], "1@team-a,qa2@team-b", "true"))
	want("with nobody to ask a team alone still asks it", "yes", needsChooser(t, conditions[0], "team-a", "false"))
	want("  but a bare --teams does not", "no", needsChooser(t, conditions[0], "", "false"))

	lines := strings.Split(launcher, "\n")
	start := lineOf(launcher, `^    ccy_nobody_to_ask \|\| \[ ! -t 2 \]`)
	wantTrue("the check for nobody to choose was found", start > 0)

	nobody := strings.Join(lines[start-1:min(start+2, len(lines))], " ")
	wantTrue("a restore, a restart, headless and no terminal count as nobody to choose",
		strings.Contains(nobody, "ccy_nobody_to_ask") && strings.Contains(nobody, "CCY_SESSION_RESTORE") &&
			strings.Contains(nobody, "CCY_RESTART_RELAUNCH_SESSION") && strings.Contains(nobody, "|| attended=true"))

	want("Quick Launch's summary names each seat with its role, through ccy-teams", "1",
		strconv.Itoa(strings.Count(launcher, "ccy-teams describe-seats")))
	want("the flag and the Quick Launch team go through the one function (definition and two calls)", "3",
		countOf(launcher, `(?m)^ *ccy_launch_teams`))
}

func TestWiringEveryRouteThatTakesASeatEndsInTheOneTake(t *testing.T) {
	t.Parallel()

	launcher := wiringLauncher(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)

	// Every launch route that takes a seat (--teams, the Quick Launch's saved seats, a restart or
	// restore replaying --teams) ends in CCY_SEATS, set only by ccy_launch_teams, and the one take after
	// them all is given it, so each prints the block.
	want("CCY_SEATS is set in two places only: cleared, then by ccy_launch_teams's check", "2", countOf(launcher, `(?m)^ *CCY_SEATS=`))
	want("  the seats are taken once, with CCY_SEATS", "1", countOf(launcher, `(?m)^ccy_seats_take "[$]CCY_SEATS" `))

	quick := lastLineOf(launcher, `^ +ccy_launch_teams$`)
	take := lastLineOf(launcher, `^ccy_seats_take "[$]CCY_SEATS" `)
	wantTrue("  after the Quick Launch's ccy_launch_teams", quick > 0 && take > quick)
}

func TestWiringCleanupTellsWhatEndedWithoutAGoodbyeAndRunsAtEveryExit(t *testing.T) {
	t.Parallel()

	launcher := wiringLauncher(t)
	want := newWant(t)

	// The cleanup ignores SIGHUP and SIGINT first, tells what ended without a goodbye last, then puts
	// them back.
	var first, previous, last string

	for _, line := range strings.Split(between(t, launcher, "\ncleanup() {\n", "\n}\n"), "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}

		if first == "" {
			first = line
		}

		previous, last = last, line
	}

	want("the launcher's cleanup ignores SIGHUP and SIGINT first, tells what ended without a goodbye last, then puts them back",
		"    trap '' HUP INT|    ccy_bus_disconnected|    trap - HUP INT", first+"|"+previous+"|"+last)
	want("  cleanup runs at every exit, and before a restart's exec", "2", countOf(launcher, `(?m)^trap cleanup EXIT$|^    cleanup$`))
}
