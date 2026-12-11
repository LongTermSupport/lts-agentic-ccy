package ccylaunch

import (
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Quick Launch and the team: a plain launch is on no team. Only --teams, or a person answering the
// offer that shows the team, puts a session in one; nobody answers a headless launch, a launch
// with no terminal or a restore, so their saved seats are never taken (Plan 00161 M2.9).

const noTeam = "ran= end=|--orig"

func TestASavedTeamIsNeverTakenWhenNobodyAnswers(t *testing.T) {
	w := newQuickWorld(t)
	w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a")

	for name, tc := range map[string]struct {
		headless bool
		env      []string
	}{
		"headless":               {true, nil},
		"no terminal to ask on":  {false, []string{"QUICK_NOBODY=true"}},
		"a session restore":      {false, []string{"QUICK_RESTORE=true"}},
		"end of input (Ctrl-D)":  {false, nil},
		"a launch on no team, n": {false, []string{"QUICK_NO_BUS=true", "QUICK_ANSWER=n"}},
		"a launch on no team, y": {false, []string{"QUICK_NO_BUS=true", "QUICK_ANSWER=y"}},
		"interactive, n typed":   {false, []string{"QUICK_ANSWER=n"}},
	} {
		res := w.run(tc.headless, tc.env...)
		if got := "ran=" + res.ran + " end=" + res.end; got != noTeam || res.recorded != "" {
			t.Errorf("%s: no team launched into, a restart would replay none, nothing recorded: %q recorded %q", name, got, res.recorded)
		}
	}

	if res := w.run(true); !strings.Contains(res.stderr, "not its team") || !strings.Contains(res.choices, "token=personal keys=/keys/id_a") {
		t.Errorf("headless: it says the saved team is not taken, the rest of the saved choices are: %+v", res)
	}

	for name, res := range map[string]quickRun{"no terminal": w.run(false, "QUICK_NOBODY=true"), "headless": w.run(true), "restore": w.run(false, "QUICK_RESTORE=true")} {
		if !strings.Contains(res.stderr, "Team:    none") || strings.Contains(res.stderr, "(worker)") {
			t.Errorf("%s: the summary says no team, never the saved one's seat and role: %q", name, res.stderr)
		}
	}

	if res := w.run(false); !strings.Contains(res.stderr, "not its team") {
		t.Errorf("end of input says the saved team is not taken: %q", res.stderr)
	}

	if res := w.run(false, "QUICK_ANSWER=n"); res.choices != "token= keys= no_ssh=false net= no_net=false" {
		t.Errorf("interactive, n typed: no saved choice is taken: %+v", res)
	}
}

func TestAPersonsYesTakesTheSavedTeamAndRecordsItInTheSession(t *testing.T) {
	w := newQuickWorld(t)
	w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a")

	res := w.run(false, "QUICK_ANSWER=y")
	if !strings.Contains(res.stderr, "Team:    dev1@team-a (worker)") {
		t.Errorf("interactive: the summary shows the team, its seat and its role: %q", res.stderr)
	}

	if got := "ran=" + res.ran + " end=" + res.end; got != "ran=dev1@team-a end=dev1@team-a|--orig --teams dev1@team-a" || res.seats != "dev1@team-a" {
		t.Errorf("y typed: the team comes with it, and the seats are the launch's own to take: %q seats %q", got, res.seats)
	}

	if res.recorded != "record-seats ccy-proj-1 dev1@team-a" {
		t.Errorf("a quick-launched team goes into the session's own record: %q", res.recorded)
	}

	if res := w.run(false, "QUICK_ANSWER="); res.ran != "dev1@team-a" || res.end != "dev1@team-a|--orig --teams dev1@team-a" {
		t.Errorf("a bare Enter (the default yes): the team comes with it: %+v", res)
	}

	if res := w.run(false, "QUICK_ANSWER=y", "QUICK_SESSION="); res.recorded != "" {
		t.Errorf("a launch that is no session of its own records nothing: %q", res.recorded)
	}

	if res := w.run(false, "QUICK_ANSWER=y", "FAKE_RECORD_RC=1"); res.rc != 1 {
		t.Errorf("a record that cannot be written stops the launch: rc=%d", res.rc)
	}

	w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a,qa2@team-b")

	res = w.run(false, "QUICK_ANSWER=y")
	if res.ran != "dev1@team-a,qa2@team-b" || res.recorded != "record-seats ccy-proj-1 dev1@team-a,qa2@team-b" {
		t.Errorf("several seats are kept together and recorded together: %+v", res)
	}
}

func TestALaunchOnNoTeamKeepsTheSavedOneToWriteBack(t *testing.T) {
	w := newQuickWorld(t)
	w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a")

	for _, answer := range []string{"y", "n"} {
		res := w.run(false, "QUICK_NO_BUS=true", "QUICK_ANSWER="+answer)
		if res.kept != "dev1@team-a" || strings.Contains(res.stderr, "Team:    dev1@team-a") {
			t.Errorf("no bus kit, %s typed: the saved team is kept and no Team line offers it: kept %q\n%s", answer, res.kept, res.stderr)
		}
	}

	if res := w.run(false, "QUICK_NO_BUS=true", "QUICK_ANSWER=y"); !strings.HasPrefix(res.choices, "token=personal keys=/keys/id_a") {
		t.Errorf("no bus kit, y typed: the other saved choices are taken: %q", res.choices)
	}

	if res := w.run(false, "QUICK_ANSWER=y"); res.kept != "" {
		t.Errorf("a launch with the bus keeps nothing aside: %q", res.kept)
	}
}

func TestAnExplicitTeamsOverridesTheSavedTeam(t *testing.T) {
	w := newQuickWorld(t)
	w.save("personal", "/keys/id_a", "proj_net", "dev1@team-a")

	res := w.run(true, "QUICK_TEAMS_GIVEN=true", "QUICK_TEAMS_LIST=other-team")
	if res.ran != "" || res.end != "other-team|--orig" || !strings.Contains(res.stderr, "Team:    other-team") || strings.Contains(res.stderr, "dev1@team-a") {
		t.Errorf("an explicit --teams overrides the saved team, and the summary shows it: %+v", res)
	}

	if res.choices != personalChoices || res.prompted {
		t.Errorf("only --teams given: the offer still runs, the other choices from the file: %+v", res)
	}

	if res := w.run(false, "QUICK_TEAMS_GIVEN=true", "QUICK_TEAMS_LIST=other-team", "QUICK_ANSWER=y"); res.recorded != "" {
		t.Errorf("an explicit --teams records nothing here, the launch's arguments carry it: %q", res.recorded)
	}

	w.save("personal", "/keys/id_a", "proj_net", "")

	if res := w.run(false, "QUICK_ANSWER=y"); res.recorded != "" || res.ran != "" {
		t.Errorf("a launch with no saved team records nothing: %+v", res)
	}

	if res := w.run(true); res.ran != "" || !strings.Contains(res.stderr, "Team:    none") {
		t.Errorf("saved with no team: none is launched into, the summary says none: %+v", res)
	}
}

// savedAs writes a file as another ccy wrote it, leaving out the line for key.
func (w *quickWorld) savedAs(format, version, hash, leaveOut string) {
	w.t.Helper()

	var lines []string

	if format != "" {
		lines = append(lines, format)
	}

	lines = append(lines, "SAVED_CCY_VERSION=\""+version+"\"", "SAVED_CCY_HASH=\""+hash+"\"", "LAST_TOKEN=\"personal\"", "LAST_SSH_KEYS=\"/keys/id_a\"",
		"LAST_NETWORK=\"proj_net\"", "LAST_TEAMS=\"\"")

	kept := lines[:0:0]

	for _, l := range lines {
		if leaveOut == "" || !strings.HasPrefix(l, leaveOut+"=") {
			kept = append(kept, l)
		}
	}

	w.writeThroughFront(strings.Join(kept, "\n") + "\n")
}

func (w *quickWorld) fileKept() bool {
	w.t.Helper()

	_, err := os.Stat(w.conf)

	return err == nil
}

func TestTheSavedFilesFormatDecidesNotTheCcyVersion(t *testing.T) {
	w := newQuickWorld(t)

	w.savedAs("SAVED_CONFIG_VERSION=2", "3.80.0", "old", "")

	res := w.run(true)
	if res.choices != personalChoices || res.rc != 0 || !w.fileKept() || strings.Contains(res.stderr, "version changed") {
		t.Errorf("another ccy version, same format: taken headless, file kept, no discard announced: %+v", res)
	}

	if res := w.run(false); !res.prompted {
		t.Error("another ccy version, same format: interactive still offers them")
	}

	w.savedAs("SAVED_CONFIG_VERSION=2", "9.9.9", "other-hash", "")

	res = w.run(true)
	if res.choices != personalChoices || !strings.Contains(res.stderr, "without version bump") {
		t.Errorf("same version, another hash: warned of the developer error, choices kept: %+v", res)
	}

	w.savedAs("SAVED_CONFIG_VERSION=3", "9.9.9", "h", "")

	res = w.run(true)
	if res.rc != 1 || res.prompted || !w.fileKept() || !strings.Contains(res.stderr, "format") {
		t.Errorf("another format: not taken, so headless is refused; the file is kept, the discard names the format: %+v", res)
	}

	w.savedAs("", "3.80.0", "old", "")

	if res := w.run(true); res.rc != 1 || res.prompted || !w.fileKept() {
		t.Errorf("no format line: not taken: %+v", res)
	}

	for _, key := range []string{"LAST_NETWORK", "LAST_TEAMS", "LAST_TOKEN"} {
		w.savedAs("SAVED_CONFIG_VERSION=2", "3.80.0", "old", key)

		res := w.run(true, "LAST_TOKEN=leaked", "LAST_NETWORK=leaked", "LAST_TEAMS=leaked")
		if res.rc != 1 || res.prompted || !w.fileKept() || !strings.Contains(res.stderr, key) {
			t.Errorf("a format-2 file missing %s: not taken, kept, the key named, never filled from the environment: %+v", key, res)
		}
	}
}

func TestASavedFileThatDoesNotReadIsKeptNeverDeletedOnAGuess(t *testing.T) {
	w := newQuickWorld(t)

	w.savedAs("SAVED_CONFIG_VERSION=2", "9.9.9", "h", "")

	res := w.run(true, "FRONT=failing")
	if res.rc != 1 || res.prompted || !w.fileKept() || !strings.Contains(res.stderr, "permission denied") || !strings.Contains(res.stderr, "it is kept") {
		t.Errorf("a file the front cannot read: headless refused, file kept, the cause shown, and said to be kept: %+v", res)
	}

	if res := w.run(false, "FRONT=failing"); !strings.Contains(res.stderr, "Reconfiguring") || !w.fileKept() {
		t.Errorf("interactive: the prompts are asked again, the file kept: %q", res.stderr)
	}

	w.savedAs("SAVED_CONFIG_VERSION=2", "9.9.9", "h", "")

	malformed := fileText(t, w.conf) + "LAST_LAUNCH_DATE=$(touch pwned)\n"
	if err := rootfs.WriteFile(w.conf, []byte(malformed), 0o600); err != nil {
		t.Fatal(err)
	}

	res = w.run(true)
	if res.rc != 1 || !w.fileKept() || fileText(t, w.conf) != malformed {
		t.Errorf("a malformed line (once sourced, run): refused, the file kept as it was: %+v", res)
	}

	if !strings.Contains(res.stderr, "line 8") || !strings.Contains(res.stderr, ".last-launch.conf") {
		t.Errorf("the line is named, with the path: %q", res.stderr)
	}

	if _, err := os.Stat(w.proj + "/pwned"); err == nil {
		t.Error("something in the malformed file ran")
	}
}
