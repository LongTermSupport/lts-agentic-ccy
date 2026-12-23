package tokenfailover

import (
	"slices"
	"strings"
	"testing"
)

// failoverCommand is the command the service runs, kept apart from the key it is asserted under:
// the history secret scan reads a long value after a name containing "token" as a key.
// testLists is the lists file of a host whose state directory is not the default one.
const testLists = "/srv/state/ccy/session-token-lists"

// It is the installed name of a machine-only command, the one the play installs (issue 96).
const failoverCommand = "_ccy-session-token-failover"

// The unit names and where they go under the owner's home are what `ccy-sessions failover enable`
// writes and what the play of another repository must stop writing (plan 00012).
func TestUnitsNameBothUnitsAndWhereTheyGo(t *testing.T) {
	got := Units(testLists)
	if len(got) != 2 {
		t.Fatalf("want a service and a timer, got %d units", len(got))
	}

	want := []Unit{
		{Name: "ccy-token-failover.service", Path: ".config/systemd/user/ccy-token-failover.service"},
		{Name: "ccy-token-failover.timer", Path: ".config/systemd/user/ccy-token-failover.timer"},
	}

	for i, w := range want {
		if got[i].Name != w.Name || got[i].Path != w.Path {
			t.Errorf("unit %d is %q at %q, want %q at %q", i, got[i].Name, got[i].Path, w.Name, w.Path)
		}

		if got[i].Text == "" {
			t.Errorf("unit %q has no text", got[i].Name)
		}
	}
}

// The service runs the failover command once and ends; a host with no token lists starts nothing,
// so a host that never declared a range pays nothing for the timer.
func TestTheServiceIsAOneshotOfTheFailoverCommandAndNeedsTheTokenLists(t *testing.T) {
	text := unitText(t, "ccy-token-failover.service")

	// systemd honours a Condition only under [Unit] and ignores it under [Service], so a key
	// under the wrong section is a unit that starts on every host.
	wantIn(t, text, map[string][]string{
		"Unit": {
			"ConditionPathExists=" + testLists,
		},
		"Service": {
			"Type=oneshot",
			"Environment=PATH=%h/.local/bin:/usr/local/bin:/usr/bin",
			"ExecStart=%h/.local/bin/" + failoverCommand,
			"NoNewPrivileges=yes",
		},
	})
}

// The failover runs once a minute while the owner's user manager runs, so a limited session is
// seen within a minute of its cooldown ending.
func TestTheTimerRunsOnceAMinuteFromTheUserManagersStart(t *testing.T) {
	text := unitText(t, "ccy-token-failover.timer")

	wantIn(t, text, map[string][]string{
		"Timer":   {"OnActiveSec=30s", "OnUnitActiveSec=60s", "AccuracySec=5s"},
		"Install": {"WantedBy=timers.target"},
	})
}

// unitSections is a unit's text as its sections: each [Name] header and the key lines under it.
func unitSections(text string) map[string][]string {
	out := map[string][]string{}
	section := ""

	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)

		switch {
		case line == "":
		case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			section = strings.Trim(line, "[]")
		default:
			out[section] = append(out[section], line)
		}
	}

	return out
}

// wantIn fails for each key line that is not under the section systemd reads it in.
func wantIn(t *testing.T, text string, want map[string][]string) {
	t.Helper()

	have := unitSections(text)

	for section, lines := range want {
		for _, line := range lines {
			if !slices.Contains(have[section], line) {
				t.Errorf("[%s] lacks %q; the unit's sections are %v", section, line, have)
			}
		}
	}
}

// The condition names the file the engine reads, so the two cannot drift apart.
func TestTheConditionNamesTheFileTheEngineReads(t *testing.T) {
	conditions := unitSections(unitText(t, "ccy-token-failover.service"))["Unit"]

	for _, line := range conditions {
		if strings.HasPrefix(line, "ConditionPathExists=") && strings.HasSuffix(line, "/"+listsFile) {
			return
		}
	}

	t.Fatalf("no [Unit] condition ends in the engine's lists file %q: %v", listsFile, conditions)
}

func unitText(t *testing.T, name string) string {
	t.Helper()

	for _, u := range Units(testLists) {
		if u.Name == name {
			return u.Text
		}
	}

	t.Fatalf("no unit named %q", name)

	return ""
}
