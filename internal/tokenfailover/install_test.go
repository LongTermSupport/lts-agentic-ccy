package tokenfailover

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const timerArg = "ccy-token-failover.timer"

// installRig is an installer over a temporary home and a fake systemctl.
type installRig struct {
	in   Installer
	fake *execx.Fake
	home string
}

func newInstallRig(t *testing.T) *installRig {
	t.Helper()

	home := t.TempDir()
	r := &installRig{home: home}
	r.freshRunner()

	return r
}

// freshRunner swaps in a new fake so the next call's systemctl invocations stand alone. Every
// systemctl --user command succeeds unless a test scripts it otherwise: a later rule wins.
func (r *installRig) freshRunner() {
	r.fake = &execx.Fake{}
	r.fake.On([]string{"systemctl", "--user"}, execx.Result{})
	r.in = Installer{Home: r.home, Runner: r.fake, Lists: testLists}
}

func (r *installRig) unit(name string) string {
	return filepath.Join(r.home, ".config", "systemd", "user", name)
}

// systemctlCalls are the systemctl invocations, each as its arguments.
func systemctlCalls(fake *execx.Fake) []string {
	var out []string

	for _, c := range fake.Calls() {
		if c.Name == "systemctl" {
			out = append(out, strings.Join(c.Args, " "))
		}
	}

	return out
}

func (r *installRig) enable(t *testing.T) bool {
	t.Helper()

	changed, err := r.in.Enable(context.Background())
	if err != nil {
		t.Fatalf("enable: %v", err)
	}

	return changed
}

func TestEnableWritesBothUnitsPrivatelyAndStartsTheTimer(t *testing.T) {
	r := newInstallRig(t)

	if !r.enable(t) {
		t.Fatal("a first enable wrote the units and must say it changed something")
	}

	for _, u := range Units(testLists) {
		got, err := rootfs.ReadFile(r.unit(u.Name))
		if err != nil {
			t.Fatalf("%s not written: %v", u.Name, err)
		}

		if string(got) != u.Text {
			t.Errorf("%s holds %q, want the unit's text", u.Name, got)
		}

		info, err := rootfs.Stat(r.unit(u.Name))
		if err != nil {
			t.Fatal(err)
		}

		if info.Mode().Perm() != 0o600 {
			t.Errorf("%s is %v, want 0600", u.Name, info.Mode().Perm())
		}
	}

	want := "--user daemon-reload|--user enable --now " + timerArg
	if got := strings.Join(systemctlCalls(r.fake), "|"); got != want {
		t.Fatalf("systemctl ran %q, want %q in that order", got, want)
	}
}

func TestASecondEnableChangesNothingButStillMakesSureTheTimerRuns(t *testing.T) {
	r := newInstallRig(t)
	r.enable(t)

	before, err := rootfs.Stat(r.unit("ccy-token-failover.service"))
	if err != nil {
		t.Fatal(err)
	}

	r.freshRunner()

	if r.enable(t) {
		t.Error("a second enable wrote nothing and must say so")
	}

	after, err := rootfs.Stat(r.unit("ccy-token-failover.service"))
	if err != nil {
		t.Fatal(err)
	}

	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("a second enable rewrote an identical unit")
	}

	got := systemctlCalls(r.fake)
	if len(got) != 1 || got[0] != "--user enable --now "+timerArg {
		t.Fatalf("a second enable ran %q, want only the enable of the timer: no reload, and no restart that would re-arm its clock on every restore", got)
	}
}

func TestEnableRewritesAUnitThatDiffersAndReloadsFirst(t *testing.T) {
	r := newInstallRig(t)
	r.enable(t)

	if err := rootfs.WriteFile(r.unit(timerArg), []byte("stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	r.freshRunner()

	if !r.enable(t) {
		t.Error("a stale unit was rewritten and enable must say it changed something")
	}

	got, err := rootfs.ReadFile(r.unit(timerArg))
	if err != nil || string(got) != Units(testLists)[1].Text {
		t.Fatalf("the timer holds %q (%v), want the unit's text", got, err)
	}

	if calls := systemctlCalls(r.fake); len(calls) != 2 || calls[0] != "--user daemon-reload" {
		t.Fatalf("a changed unit must be reloaded first, ran %q", calls)
	}
}

func TestAFailingSystemctlIsLoudAndNamesTheCommand(t *testing.T) {
	r := newInstallRig(t)
	r.fake.OnError([]string{"systemctl", "--user", "enable"}, errors.New("no bus"))

	_, err := r.in.Enable(context.Background())
	if err == nil {
		t.Fatal("a failed systemctl enable must fail the enable")
	}

	if !strings.Contains(err.Error(), "systemctl --user enable --now "+timerArg) || !strings.Contains(err.Error(), "no bus") {
		t.Fatalf("the error %q does not name the command and its cause", err)
	}
}

// The fake answers every systemctl call, so the only thing that can refuse is the home itself.
func TestEnableRefusesAHomeThatIsNotAbsolute(t *testing.T) {
	fake := &execx.Fake{}
	fake.On([]string{"systemctl", "--user"}, execx.Result{})
	in := Installer{Home: "relative/home", Runner: fake, Lists: testLists}

	if _, err := in.Enable(context.Background()); err == nil {
		t.Fatal("a relative home would put the units under the cwd of whoever ran this")
	}

	if got := systemctlCalls(fake); len(got) != 0 {
		t.Fatalf("a refused home still touched systemd: %q", got)
	}
}

// A rewrite keeps the mode the file had, so a unit that was loose must come out private.
func TestEnableTightensAStaleUnitThatWasLoose(t *testing.T) {
	r := newInstallRig(t)
	r.enable(t)

	path := r.unit(timerArg)
	if err := rootfs.WriteFile(path, []byte("stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}

	r.freshRunner()
	r.enable(t)

	info, err := rootfs.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != 0o600 {
		t.Fatalf("the rewritten timer is %v, want 0600", info.Mode().Perm())
	}
}

func TestDisableStopsTheTimerRemovesBothUnitsAndReloads(t *testing.T) {
	r := newInstallRig(t)
	r.enable(t)
	r.freshRunner()

	removed, err := r.in.Disable(context.Background())
	if err != nil {
		t.Fatalf("disable: %v", err)
	}

	if !removed {
		t.Error("disable removed both units and must say it removed something")
	}

	for _, u := range Units(testLists) {
		if _, err := rootfs.Stat(r.unit(u.Name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s is still there after disable (%v)", u.Name, err)
		}
	}

	want := "--user disable --now " + timerArg + "|--user daemon-reload"
	if got := strings.Join(systemctlCalls(r.fake), "|"); got != want {
		t.Fatalf("systemctl ran %q, want %q in that order", got, want)
	}
}

// A write that failed between the two units, or a unit removed by hand, leaves one behind:
// disable must clear what is there, not wait for a pair.
func TestDisableClearsAHalfInstalledPair(t *testing.T) {
	for _, gone := range []string{"ccy-token-failover.service", timerArg} {
		r := newInstallRig(t)
		r.enable(t)

		if err := os.Remove(r.unit(gone)); err != nil {
			t.Fatal(err)
		}

		r.freshRunner()

		removed, err := r.in.Disable(context.Background())
		if err != nil || !removed {
			t.Fatalf("without %s: removed %v, err %v", gone, removed, err)
		}

		for _, u := range Units(testLists) {
			if _, err := rootfs.Stat(r.unit(u.Name)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("without %s: %s is still there (%v)", gone, u.Name, err)
			}
		}

		timerStopped := r.fake.Called("systemctl --user disable --now " + timerArg)
		if timerStopped != (gone != timerArg) {
			t.Errorf("without %s: the timer was stopped=%v, want it only when its file was there", gone, timerStopped)
		}
	}
}

func TestDisableWithNothingInstalledIsNotAnError(t *testing.T) {
	r := newInstallRig(t)

	removed, err := r.in.Disable(context.Background())
	if err != nil {
		t.Fatalf("disable on a host that never enabled the failover: %v", err)
	}

	if removed {
		t.Error("disable with nothing installed must say it removed nothing")
	}

	if got := systemctlCalls(r.fake); len(got) != 0 {
		t.Fatalf("disable with nothing installed touched systemd: %q", got)
	}
}

// A user manager that is not running exits non-zero with nothing on stdout and the reason on
// stderr: that is no answer, and a blank enabled= active= would read as one.
func TestStatusOfADownUserManagerIsAnErrorCarryingStderr(t *testing.T) {
	r := newInstallRig(t)
	r.fake.On([]string{"systemctl", "--user", "is-enabled"}, execx.Result{
		ExitCode: 1, Stderr: []byte("Failed to connect to bus: No medium found\n"),
	})

	_, err := r.in.Status(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Failed to connect to bus") {
		t.Fatalf("a down user manager must be an error with its reason: %v", err)
	}
}

func TestStatusFailsWhenSystemctlCannotRunAtAll(t *testing.T) {
	r := newInstallRig(t)
	r.fake.OnError([]string{"systemctl", "--user", "is-enabled"}, errors.New("no bus"))

	_, err := r.in.Status(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no bus") {
		t.Fatalf("a systemctl that cannot run is not an answer: %v", err)
	}
}

func TestStatusReportsWhatSystemdSaysAndWhetherTheUnitsAreInstalled(t *testing.T) {
	r := newInstallRig(t)
	r.fake.On([]string{"systemctl", "--user", "is-enabled"}, execx.Result{Stdout: []byte("enabled\n")})
	r.fake.On([]string{"systemctl", "--user", "is-active"}, execx.Result{Stdout: []byte("active\n")})
	r.enable(t)

	got, err := r.in.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if !got.Installed || got.Enabled != "enabled" || got.Active != "active" {
		t.Fatalf("status %+v, want installed, enabled and active", got)
	}
}

func TestStatusOfAHostThatNeverEnabledItSaysNotInstalled(t *testing.T) {
	r := newInstallRig(t)
	r.fake.On([]string{"systemctl", "--user", "is-enabled"}, execx.Result{Stdout: []byte("disabled\n"), ExitCode: 1})
	r.fake.On([]string{"systemctl", "--user", "is-active"}, execx.Result{Stdout: []byte("inactive\n"), ExitCode: 3})

	got, err := r.in.Status(context.Background())
	if err != nil {
		t.Fatalf("a disabled timer is an answer, not an error: %v", err)
	}

	if got.Installed || got.Enabled != "disabled" || got.Active != "inactive" {
		t.Fatalf("status %+v, want not installed, disabled and inactive", got)
	}
}
