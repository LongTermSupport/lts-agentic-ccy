package ccylaunch

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The launcher's wiring of the team bus: where each call sits relative to the others. These are
// properties of the launcher's text, because the order is the safety (seats are taken last, the
// canonical list replaces the given one before tmux records the session, the chooser runs once).

func countOf(t *testing.T, text, re string) int {
	t.Helper()

	return len(regexp.MustCompile(`(?m)`+re).FindAllString(text, -1))
}

func TestTheLauncherLoadsAndDocumentsTheBusKit(t *testing.T) {
	launcher := launcherText(t)

	for _, lib := range []string{"agent-bus-seats", "agent-bus-membership"} {
		if n := countOf(t, launcher, `^CCY_LIBS=\(.* `+lib+`( |\))`); n != 1 {
			t.Errorf("%s is in CCY_LIBS %d times, want once", lib, n)
		}

		if n := strings.Count(launcher, `source "$SCRIPT_DIR/lib/`+lib+`.bash"`); n != 1 {
			t.Errorf("the launcher sources %s %d times, want once", lib, n)
		}
	}

	for _, flag := range []string{"--no-bus", "--teams"} {
		if n := countOf(t, launcher, `^  `+flag+` `); n != 1 {
			t.Errorf("--help documents %s %d times, want once", flag, n)
		}

		list := regexp.MustCompile(`(?s)ccy_flags=\(.*?\n            \)`).FindString(launcher)
		if !strings.Contains(list, flag) {
			t.Errorf("the did-you-mean list does not know %s", flag)
		}
	}

	if n := strings.Count(launcher, `"${CCY_SEAT_RUN_ARGS[@]}"`); n != 1 {
		t.Errorf("the run line carries the seat arguments %d times, want once", n)
	}
}

func TestTheSeatsAreTakenOnceJustBeforeTheContainerStarts(t *testing.T) {
	launcher := launcherText(t)
	lines := strings.Split(launcher, "\n")

	index := func(substr string) int {
		t.Helper()

		for i, l := range lines {
			if strings.Contains(l, substr) {
				return i
			}
		}

		t.Fatalf("the launcher has no line with %q", substr)

		return -1
	}

	take := `ccy_seats_take "$CCY_SEATS"`
	if n := strings.Count(launcher, take); n != 1 {
		t.Fatalf("seat take is called %d times, want once", n)
	}

	if !strings.Contains(launcher, `"$NO_BUS_MODE" "$CONTAINER_NAME" || exit $?`) {
		t.Error("the take call does not pass --no-bus and the container name")
	}

	run := index(`CLAUDE_CODE_OAUTH_TOKEN="$CLAUDE_OAUTH_TOKEN" GH_TOKEN="$GH_TOKEN" ccy_agent_container run $DOCKER_FLAGS --rm`)
	if gap := run - index(take); gap <= 0 || gap >= 6 {
		t.Errorf("seat take must run just before the container starts: %d lines", gap)
	}

	if rewrite, insulate := index("ccy_teams_canonical_args"), index(`ccy_token_handoff_insulate "$PROJECT_NAME"`); rewrite >= insulate {
		t.Errorf("the canonical list must replace the given one before tmux records the session: %d, %d", rewrite, insulate)
	}

	choose := `ccy-teams choose-teams --type=podman "--attended=$attended" "$TEAMS_LIST"`
	if n := strings.Count(launcher, choose); n != 1 || index(choose) >= index("ccy_teams_canonical_args") {
		t.Errorf("the chooser must run once, before the rewrite so the chosen seat is what is replayed (%d)", n)
	}

	if n := countOf(t, launcher, `for-checkout|ccy_seats_resolve|choose-seat`) + countOf(t, fileText(t, filepath.Join(launcherDir(t), "lib", "agent-bus-seats.bash")), `for-checkout|ccy_seats_resolve|choose-seat`); n != 0 {
		t.Errorf("the launcher keeps no chooser logic of its own: %d hits", n)
	}
}

func TestSeatsAreSetInOnePlaceAndTheChooserIsAskedOnlyWhenAChoiceIsNeeded(t *testing.T) {
	launcher := launcherText(t)

	if n := countOf(t, launcher, `^ *CCY_SEATS=`); n != 2 {
		t.Errorf("CCY_SEATS is set in %d places, want two: cleared, then by ccy_launch_teams's check", n)
	}

	if n := countOf(t, launcher, `^ *ccy_launch_teams`); n != 3 {
		t.Errorf("the flag and the Quick Launch team go through the one function (definition and two calls): %d", n)
	}

	if n := strings.Count(launcher, "ccy-teams describe-seats"); n != 1 {
		t.Errorf("the summary names each seat with its role through ccy-teams: %d", n)
	}

	cond := regexp.MustCompile(`\{ \[ "\$attended" = true \] && \[ -z "\$TEAMS_LIST" \]; \} \|\| \[\[ ",\$TEAMS_LIST" =~ ,\[\^@,\]\+\(,\|\$\) \]\]`)
	if !cond.MatchString(launcher) {
		t.Fatal("the chooser's condition is not as the wiring expects")
	}

	// The chooser: a bare --teams attended, and any team named alone; never a list naming every seat.
	needs := func(list string, attended bool) bool {
		alone := regexp.MustCompile(`(^|,)[^@,]+(,|$)`).MatchString(list)

		return (attended && list == "") || alone
	}

	for _, tc := range []struct {
		list     string
		attended bool
		want     bool
	}{
		{"", true, true}, {"team-a", true, true}, {"1@team-a, team-b", true, true}, {"1@team-a,qa2@team-b", true, false}, {"team-a", false, true}, {"", false, false},
	} {
		if needs(tc.list, tc.attended) != tc.want {
			t.Errorf("the chooser for %q attended=%v: want %v", tc.list, tc.attended, tc.want)
		}
	}

	nobody := regexp.MustCompile(`(?s)ccy_nobody_to_ask \|\| \[ ! -t 2 \] \|\| \[ -n "\$\{CCY_SESSION_RESTORE:-\}" \]\s*\\\s*\|\| \[ -n "\$CCY_RESTART_RELAUNCH_SESSION" \] \|\| attended=true`)
	if !nobody.MatchString(launcher) {
		t.Error("a restore, a restart, headless and no terminal must count as nobody to choose")
	}
}

func TestTheLaunchersCleanupIgnoresHangupsFirstAndTellsTheBusLast(t *testing.T) {
	launcher := launcherText(t)
	body := regexp.MustCompile(`(?ms)^cleanup\(\) \{$(.*?)^\}$`).FindStringSubmatch(launcher)

	if body == nil {
		t.Fatal("the launcher has no cleanup")
	}

	var code []string

	for _, l := range strings.Split(body[1], "\n") {
		if trimmed := strings.TrimSpace(l); trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			code = append(code, l)
		}
	}

	last := len(code) - 1
	if code[0] != "    trap '' HUP INT" || code[last-1] != "    ccy_bus_disconnected" || code[last] != "    trap - HUP INT" {
		t.Errorf("cleanup ignores SIGHUP and SIGINT first, tells what ended without a goodbye last, then puts them back:\n%s", strings.Join([]string{code[0], code[last-1], code[last]}, "\n"))
	}

	if n := countOf(t, launcher, `^trap cleanup EXIT$|^    cleanup$`); n != 2 {
		t.Errorf("cleanup runs at every exit, and before a restart's exec: %d", n)
	}
}
