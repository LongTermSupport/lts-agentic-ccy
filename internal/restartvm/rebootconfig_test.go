package restartvm

import (
	"strings"
	"testing"
	"time"
)

func TestParseRebootConfigReadsWindowsAndAnOutsideHook(t *testing.T) {
	text := `# when the machine is busy with its own timers
window host-sweep | Mon..Thu *-*-* 04:30:00 | 90m | 15m
window failover | *:0/5 | 2m
hook /usr/local/sbin/outside-reboot --vm one
`

	got, err := ParseRebootConfig(text)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Windows) != 2 {
		t.Fatalf("windows = %+v", got.Windows)
	}
	sweep := got.Windows[0]
	if sweep.Name != "host-sweep" || sweep.Calendar != "Mon..Thu *-*-* 04:30:00" || sweep.Duration != 90*time.Minute || sweep.Margin != 15*time.Minute {
		t.Fatalf("sweep = %+v", sweep)
	}
	if got.Windows[1].Margin != 0 {
		t.Fatalf("a window with no margin has none: %+v", got.Windows[1])
	}
	if strings.Join(got.Hook, " ") != "/usr/local/sbin/outside-reboot --vm one" {
		t.Fatalf("hook = %v", got.Hook)
	}
}

func TestParseRebootConfigReadsTheBusySignalsAndTheWantedOnes(t *testing.T) {
	text := "busy-path /run/example/sweep.lock\nbusy-path /var/lib/example/holders/active\n" +
		"busy-command /usr/local/sbin/drain-in-force --quiet\nwanted-path /var/run/reboot-required\n"

	got, err := ParseRebootConfig(text)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Join(got.BusyPaths, ",") != "/run/example/sweep.lock,/var/lib/example/holders/active" {
		t.Fatalf("busy paths = %v", got.BusyPaths)
	}
	if len(got.BusyCommands) != 1 || strings.Join(got.BusyCommands[0], " ") != "/usr/local/sbin/drain-in-force --quiet" {
		t.Fatalf("busy commands = %v", got.BusyCommands)
	}
	if strings.Join(got.WantedPaths, ",") != "/var/run/reboot-required" {
		t.Fatalf("wanted paths = %v", got.WantedPaths)
	}
}

func TestParseRebootConfigRefusesASignalThatIsNotAnAbsolutePath(t *testing.T) {
	for _, text := range []string{"busy-path\n", "busy-path relative/lock\n", "busy-path /a /b\n", "busy-command\n", "busy-command drain\n", "wanted-path rel\n"} {
		if _, err := ParseRebootConfig("# first\n" + text); err == nil || !strings.Contains(err.Error(), "line 2") {
			t.Errorf("%q: err %v: a signal that is not an absolute path must be refused with its line", text, err)
		}
	}
}

func TestParseRebootConfigReadsHowLongTheWarningSaysAndWhetherThereIsOne(t *testing.T) {
	minutes, err := ParseRebootConfig("notice 15\n")
	if err != nil || minutes.NoNotice || minutes.NoticeMinutes != 15 {
		t.Fatalf("got %+v, %v", minutes, err)
	}
	off, err := ParseRebootConfig("notice off\n")
	if err != nil || !off.NoNotice {
		t.Fatalf("got %+v, %v", off, err)
	}
	none, err := ParseRebootConfig("")
	if err != nil || none.NoNotice || none.NoticeMinutes != 0 {
		t.Fatalf("nothing declared must leave the warning on at its default, got %+v, %v", none, err)
	}
}

func TestParseRebootConfigRefusesANoticeItCannotPlace(t *testing.T) {
	for name, text := range map[string]string{
		"no words":         "notice\n",
		"not a number":     "notice soon\n",
		"zero":             "notice 0\n",
		"negative":         "notice -3\n",
		"a week and a day": "notice 10081\n",
		"twice":            "notice 5\nnotice off\n",
		"extra words":      "notice 5 minutes\n",
	} {
		if _, err := ParseRebootConfig(text); err == nil || !strings.Contains(err.Error(), "notice") {
			t.Errorf("%s: err = %v, want a refusal naming notice", name, err)
		}
	}
}

func TestParseRebootConfigOfNothingDeclaresNothing(t *testing.T) {
	got, err := ParseRebootConfig("# nothing\n\n")

	if err != nil || len(got.Windows) != 0 || got.Hook != nil {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestParseRebootConfigRefusesWhatItCannotPlaceAndNamesTheLine(t *testing.T) {
	cases := map[string]string{
		"an unknown directive":          "timer x | *:0 | 1m\n",
		"a window with too few fields":  "window a | *:0\n",
		"a window with too many fields": "window a | *:0 | 1m | 1m | 1m\n",
		"a window with no name":         "window | *:0 | 1m\n",
		"a name with a space":           "window a b | *:0 | 1m\n",
		"an empty calendar":             "window a |  | 1m\n",
		"a calendar read as an option":  "window a | --help | 1m\n",
		"a duration that is not one":    "window a | *:0 | soon\n",
		"a zero duration":               "window a | *:0 | 0s\n",
		"a negative margin":             "window a | *:0 | 1m | -1m\n",
		"the same window twice":         "window a | *:0 | 1m\nwindow a | *:5 | 1m\n",
		"a hook with no command":        "hook\n",
		"a hook that is not a path":     "hook reboot-it\n",
		"two hooks":                     "hook /a\nhook /b\n",
	}
	for name, text := range cases {
		_, err := ParseRebootConfig("# first\n" + text)

		if err == nil || !strings.Contains(err.Error(), "line ") {
			t.Errorf("%s: err %v: a line it cannot place must be refused with its number", name, err)
		}
	}
}
