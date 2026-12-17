package bootunits

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/compactfloor"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/unitnames"
)

// The three units a machine restart is finished by, and where each goes under the owner's home.
func TestUnitsNameTheThreeUnitsAndWhereTheyGo(t *testing.T) {
	got := mustUnits(t, Options{})

	want := []Unit{
		{Name: unitnames.RestoreService, Path: ".config/systemd/user/" + unitnames.RestoreService},
		{Name: unitnames.SetGoingService, Path: ".config/systemd/user/" + unitnames.SetGoingService},
		{Name: unitnames.PostBootService, Path: ".config/systemd/user/" + unitnames.PostBootService},
	}

	if len(got) != len(want) {
		t.Fatalf("want %d units, got %d", len(want), len(got))
	}

	for i, w := range want {
		if got[i].Name != w.Name || got[i].Path != w.Path || got[i].Text == "" {
			t.Errorf("unit %d is %q at %q (text %d bytes), want %q at %q", i, got[i].Name, got[i].Path, len(got[i].Text), w.Name, w.Path)
		}
	}
}

// A user manager started at boot has none of ~/.local/bin on its PATH: every unit carries it, and
// runs its command by an absolute path.
func TestEveryUnitHasTheLocalBinOnItsPathAndRunsAnAbsoluteCommand(t *testing.T) {
	for _, u := range mustUnits(t, Options{}) {
		sections := unitSections(u.Text)

		if !slices.Contains(sections["Service"], "Environment=PATH=%h/.local/bin:/usr/local/bin:/usr/bin") {
			t.Errorf("%s has no PATH line under [Service]: %v", u.Name, sections)
		}

		exec := firstWithPrefix(sections["Service"], "ExecStart=")
		if !strings.HasPrefix(exec, "ExecStart=%h/.local/bin/") && !strings.HasPrefix(exec, "ExecStart=/usr/bin/bash ") {
			t.Errorf("%s runs %q, not a command by absolute path", u.Name, exec)
		}
	}
}

func TestTheRestoreIsAOneshotThatWantsSetGoingAndIsWantedByTheDefaultTarget(t *testing.T) {
	text := unitText(t, unitnames.RestoreService)

	wantIn(t, text, map[string][]string{
		"Unit":    {"Wants=" + unitnames.SetGoingService},
		"Service": {"Type=oneshot", "ExecStart=%h/.local/bin/ccy-sessions restore"},
		"Install": {"WantedBy=default.target"},
	})
}

func TestSetGoingRunsAfterTheRestoreAndStaysUpWhileItWaitsForPrompts(t *testing.T) {
	text := unitText(t, unitnames.SetGoingService)

	wantIn(t, text, map[string][]string{
		"Unit":    {"After=" + unitnames.RestoreService},
		"Service": {"Type=exec", "ExecStart=%h/.local/bin/ccy-sessions set-going"},
	})
}

// The post-boot unit is ordered by the names ccy itself defines, and waits out the set-going unit
// by the same name: the two sessions type into the same prompts.
func TestThePostBootUnitOrdersAfterTheRestoreAndSetGoingByTheirDefinedNames(t *testing.T) {
	sections := unitSections(unitText(t, unitnames.PostBootService))

	for _, after := range []string{unitnames.RestoreService, unitnames.SetGoingService} {
		if !slices.Contains(sections["Unit"], "After="+after) {
			t.Errorf("[Unit] lacks After=%s: %v", after, sections["Unit"])
		}
	}

	exec := firstWithPrefix(sections["Service"], "ExecStart=")
	for _, part := range []string{"is-active --quiet " + unitnames.SetGoingService, "ccy-sessions restart-vm --post-boot"} {
		if !strings.Contains(exec, part) {
			t.Errorf("ExecStart %q lacks %q", exec, part)
		}
	}

	wantIn(t, unitText(t, unitnames.PostBootService), map[string][]string{
		"Service": {"Type=exec"},
		"Install": {"WantedBy=default.target"},
	})
}

// The coordinator's ordering test, in its general form: a unit text that names a ccy unit names one
// this package defines, so a rename cannot leave an ordering line pointing at nothing.
func TestNoUnitTextNamesAUnitThatIsNotDefined(t *testing.T) {
	named := regexp.MustCompile(`ccy-[a-z-]+\.(service|timer)`)
	defined := []string{unitnames.RestoreService, unitnames.SetGoingService, unitnames.PostBootService}

	for _, u := range mustUnits(t, Options{PassphraseFile: "/secret/phrase", CompactFloorTokens: 90000}) {
		for _, n := range named.FindAllString(u.Text, -1) {
			if !slices.Contains(defined, n) {
				t.Errorf("%s names %q, which no unit here defines", u.Name, n)
			}
		}
	}
}

func TestACompactFloorIsWrittenIntoSetGoingOnlyWhenAsked(t *testing.T) {
	line := "Environment=" + compactfloor.Env + "=90000"

	if strings.Contains(unitText(t, unitnames.SetGoingService), compactfloor.Env) {
		t.Errorf("no floor was asked for, yet the set-going unit sets %s", compactfloor.Env)
	}

	units := mustUnits(t, Options{CompactFloorTokens: 90000})
	for _, u := range units {
		has := slices.Contains(unitSections(u.Text)["Service"], line)
		if has != (u.Name == unitnames.SetGoingService) {
			t.Errorf("%s: floor line present is %v", u.Name, has)
		}
	}
}

// The passphrase file is a drop-in on the restore: the path is quoted, so a space in it stays in the
// value, and its contents are never read here.
func TestAPassphraseFileIsADropInOnTheRestoreOnlyWhenAsked(t *testing.T) {
	if len(mustUnits(t, Options{})) != 3 {
		t.Fatalf("a drop-in was written with no passphrase file asked for")
	}

	units := mustUnits(t, Options{PassphraseFile: "/home/o/my phrase"})
	last := units[len(units)-1]

	if last.Path != unitnames.UnlockDropIn {
		t.Fatalf("the last unit is at %q, want the drop-in at %q", last.Path, unitnames.UnlockDropIn)
	}

	wantIn(t, last.Text, map[string][]string{
		"Service": {`Environment="` + unitnames.UnlockFileEnv + `=/home/o/my phrase"`},
	})
}

func TestAValueThatCannotBeWrittenSafelyIsRefusedWithTheReason(t *testing.T) {
	cases := map[string]struct {
		opts Options
		want string
	}{
		"relative path":   {Options{PassphraseFile: "phrase"}, "not absolute"},
		"newline in path": {Options{PassphraseFile: "/a\n[Service]"}, "control character"},
		"specifier":       {Options{PassphraseFile: "/a/%h"}, "systemd specifier"},
		"negative floor":  {Options{CompactFloorTokens: -1}, "floor"},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Units(c.opts)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error containing %q", err, c.want)
			}
		})
	}
}

func mustUnits(t *testing.T, o Options) []Unit {
	t.Helper()

	units, err := Units(o)
	if err != nil {
		t.Fatalf("Units(%+v): %v", o, err)
	}

	return units
}

func unitText(t *testing.T, name string) string {
	t.Helper()

	for _, u := range mustUnits(t, Options{}) {
		if u.Name == name {
			return u.Text
		}
	}

	t.Fatalf("no unit named %q", name)

	return ""
}

func firstWithPrefix(lines []string, prefix string) string {
	for _, l := range lines {
		if strings.HasPrefix(l, prefix) {
			return l
		}
	}

	return ""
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
