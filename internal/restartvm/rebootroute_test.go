package restartvm

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// powerCut is every word that would end the machine without its own orderly shutdown.
var powerCut = []string{"--force", "-f", "-ff", "--force-force", "poweroff", "halt", "--now", "-n", "sysrq"}

func TestWithNoHookDeclaredTheRebootIsTheInVMOneAndNothingElse(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl", "reboot"}, execx.Result{})

	err := RebooterFor(RebootConfig{}, f).Reboot(context.Background())

	calls := f.Calls()
	if err != nil || len(calls) != 1 || calls[0].Line() != "systemctl reboot" {
		t.Fatalf("err %v, calls %v: the in-VM reboot is exactly systemctl reboot", err, calls)
	}
}

func TestADeclaredHookIsTheRouteAndTheInVMRebootIsNotAlsoRun(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"/usr/local/sbin/outside-reboot", "--vm", "one"}, execx.Result{})
	cfg := RebootConfig{Hook: []string{"/usr/local/sbin/outside-reboot", "--vm", "one"}}

	err := RebooterFor(cfg, f).Reboot(context.Background())

	calls := f.Calls()
	if err != nil || len(calls) != 1 || calls[0].Name != "/usr/local/sbin/outside-reboot" {
		t.Fatalf("err %v, calls %v", err, calls)
	}
}

func TestARebootThatFailsIsAnErrorNamingTheRoute(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemctl", "reboot"}, execx.Result{ExitCode: 1, Stderr: []byte("Access denied\n")})
	hook := &execx.Fake{}
	hook.On([]string{"/h"}, execx.Result{ExitCode: 3})

	inVM := RebooterFor(RebootConfig{}, f).Reboot(context.Background())
	outside := RebooterFor(RebootConfig{Hook: []string{"/h"}}, hook).Reboot(context.Background())

	if inVM == nil || !strings.Contains(inVM.Error(), "systemctl reboot") || !strings.Contains(inVM.Error(), "Access denied") {
		t.Errorf("in-VM: %v", inVM)
	}
	if outside == nil || !strings.Contains(outside.Error(), "/h") {
		t.Errorf("outside: %v", outside)
	}
}

func TestNoRouteRunsAnythingThatCutsThePower(t *testing.T) {
	in := &execx.Fake{}
	in.On([]string{"systemctl", "reboot"}, execx.Result{})
	if err := RebooterFor(RebootConfig{}, in).Reboot(context.Background()); err != nil {
		t.Fatal(err)
	}

	for _, c := range in.Calls() {
		for _, word := range append([]string{c.Name}, c.Args...) {
			if slices.Contains(powerCut, word) {
				t.Errorf("the in-VM route ran %q: a reboot is the orderly one, never a power cut", word)
			}
		}
	}
	if got := Routes(); !slices.Equal(got, []string{"in-vm", "outside-hook"}) {
		t.Errorf("routes = %v: a new route needs its own review against a power cut", got)
	}
}

func TestTheHostLooksAtAPathAndSaysPlainlyWhenItIsNotThere(t *testing.T) {
	host := SystemHost{Run: &execx.Fake{}}
	dir := t.TempDir()

	missing, err := host.Exists(dir + "/absent")
	if err != nil || missing {
		t.Fatalf("absent: %v, %v", missing, err)
	}
	present, err := host.Exists(dir)
	if err != nil || !present {
		t.Fatalf("present: %v, %v", present, err)
	}
}

func TestTheHostReadsACommandsExitCodeAndAFailureToStartIsAnError(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"/bin/drain"}, execx.Result{ExitCode: 1})
	f.On([]string{"/bin/busy"}, execx.Result{})
	host := SystemHost{Run: f}

	one, err := host.Exit(context.Background(), []string{"/bin/drain"})
	if err != nil || one != 1 {
		t.Fatalf("exit 1: %v, %v", one, err)
	}
	zero, err := host.Exit(context.Background(), []string{"/bin/busy"})
	if err != nil || zero != 0 {
		t.Fatalf("exit 0: %v, %v", zero, err)
	}
	if _, err := host.Exit(context.Background(), []string{"/bin/missing"}); err == nil {
		t.Fatal("a command that cannot start must be an error, not an exit code")
	}
}

const analyzeOutput = `  Original form: Mon..Thu *-*-* 04:30:00
Normalized form: Mon..Thu *-*-* 04:30:00
    Next elapse: Wed 2026-12-16 04:30:00 UTC
       From now: 12h ago
   Iteration #2: Thu 2026-12-17 04:30:00 UTC
       From now: 11h left
`

func TestTheSystemdCalendarIsReadAsUTCAndAskedForTheStartsAfterTheBase(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemd-analyze", "calendar", "--iterations=2", "--base-time=2026-12-16T00:00:00Z", "Mon..Thu *-*-* 04:30:00"},
		execx.Result{Stdout: []byte(analyzeOutput)})
	base := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)

	got, err := SystemdCalendar{Run: f}.Elapses(context.Background(), "Mon..Thu *-*-* 04:30:00", base, 2)
	if err != nil {
		t.Fatal(err)
	}

	want := []time.Time{time.Date(2026, 12, 16, 4, 30, 0, 0, time.UTC), time.Date(2026, 12, 17, 4, 30, 0, 0, time.UTC)}
	if len(got) != 2 || !got[0].Equal(want[0]) || !got[1].Equal(want[1]) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if env := f.Calls()[0].Env; !slices.Contains(env, "TZ=UTC") {
		t.Fatalf("env %v: the calendar is read in UTC so the answer is the same on every machine", env)
	}
}

func TestACalendarThatNeverElapsesHasNoStartsAndIsNotAnError(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemd-analyze", "calendar"}, execx.Result{Stdout: []byte("Normalized form: 2001-01-01 00:00:00\n    Next elapse: n/a\n")})

	got, err := SystemdCalendar{Run: f}.Elapses(context.Background(), "2001-01-01", noon, 3)

	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestACalendarSystemdRefusesOrAnOutputItDoesNotRecogniseIsAnError(t *testing.T) {
	refused := &execx.Fake{}
	refused.On([]string{"systemd-analyze", "calendar"}, execx.Result{ExitCode: 1, Stderr: []byte("Failed to parse calendar specification\n")})
	garbled := &execx.Fake{}
	garbled.On([]string{"systemd-analyze", "calendar"}, execx.Result{Stdout: []byte("    Next elapse: Wed 2026-12-16 04:30:00 CET\n")})

	_, errRefused := SystemdCalendar{Run: refused}.Elapses(context.Background(), "bad", noon, 1)
	_, errGarbled := SystemdCalendar{Run: garbled}.Elapses(context.Background(), "x", noon, 1)

	if errRefused == nil || !strings.Contains(errRefused.Error(), "Failed to parse") {
		t.Errorf("refused: %v", errRefused)
	}
	if errGarbled == nil {
		t.Error("an elapse in a zone other than UTC must be refused, not read as UTC")
	}
	if errors.Is(errGarbled, errRefused) {
		t.Error("distinct failures")
	}
}
