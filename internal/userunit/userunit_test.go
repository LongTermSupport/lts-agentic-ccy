package userunit_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/userunit"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

func installer(t *testing.T, f *execx.Fake) userunit.Installer {
	t.Helper()

	return userunit.Installer{
		Home:   t.TempDir(),
		Runner: f,
		Units:  []userunit.Unit{{Name: "x.service", Path: ".config/systemd/user/x.service", Text: "[Service]\n"}},
		Main:   "x.service",

		RestartRunning: true,
	}
}

// systemd is a fake whose systemctl --user answers every command.
func systemd() *execx.Fake {
	f := &execx.Fake{}
	f.On([]string{"systemctl", "--user"}, execx.Result{})

	return f
}

func ran(f *execx.Fake) []string {
	var out []string
	for _, c := range f.Calls() {
		out = append(out, c.Line())
	}

	return out
}

func TestEnableWritesReloadsAndStartsTheNamedUnitThenIsIdempotent(t *testing.T) {
	f := systemd()
	in := installer(t, f)

	changed, err := in.Enable(context.Background())
	if err != nil || !changed {
		t.Fatalf("changed %v, err %v", changed, err)
	}

	info, err := os.Stat(filepath.Join(in.Home, in.Units[0].Path))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("unit not written 0600: %v %v", info, err)
	}

	if got := strings.Join(ran(f), "|"); got != "systemctl --user daemon-reload|systemctl --user try-restart x.service|systemctl --user enable --now x.service" {
		t.Fatalf("ran %q: a running unit must be restarted onto the new text before enable", got)
	}

	f2 := systemd()
	in.Runner = f2

	if changed, err := in.Enable(context.Background()); err != nil || changed {
		t.Fatalf("second run changed %v, err %v", changed, err)
	}

	if got := strings.Join(ran(f2), "|"); got != "systemctl --user try-restart x.service|systemctl --user enable --now x.service" {
		t.Fatalf("second run ran %q: no reload when nothing was written, but a restart so a new binary takes effect", got)
	}
}

func TestAnUnmetRequirementRefusesBeforeAnythingIsWritten(t *testing.T) {
	f := systemd()
	in := installer(t, f)
	in.Requires = func(context.Context) error { return errors.New("needs the notice verb") }

	if _, err := in.Enable(context.Background()); err == nil || !strings.Contains(err.Error(), "needs the notice verb") {
		t.Fatalf("err %v, want the requirement's reason", err)
	}

	if len(ran(f)) != 0 {
		t.Fatalf("ran %v: nothing is run for a service that cannot work", ran(f))
	}

	if _, err := os.Stat(filepath.Join(in.Home, in.Units[0].Path)); err == nil {
		t.Fatal("a unit was written")
	}
}

func TestATimerIsNotRestartedByEnableSoItsClockIsNotReArmed(t *testing.T) {
	f := systemd()
	in := installer(t, f)
	in.RestartRunning = false

	if _, err := in.Enable(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := strings.Join(ran(f), "|"); got != "systemctl --user daemon-reload|systemctl --user enable --now x.service" {
		t.Fatalf("ran %q: no restart unless the installer is told to", got)
	}
}

func TestAUnitWhoseBinaryIsMissingIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	f := systemd()
	in := installer(t, f)
	in.Binary = ".local/bin/prog"

	if _, err := in.Enable(context.Background()); err == nil || !strings.Contains(err.Error(), filepath.Join(in.Home, ".local/bin/prog")) {
		t.Fatalf("err %v: the missing binary must be named by its path", err)
	}

	if _, err := os.Stat(filepath.Join(in.Home, in.Units[0].Path)); err == nil {
		t.Fatal("a unit was written for a binary that is not there")
	}

	if len(f.Calls()) != 0 {
		t.Fatalf("systemd was driven: %v", ran(f))
	}

	if err := os.MkdirAll(filepath.Join(in.Home, ".local/bin"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(in.Home, ".local/bin/prog"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := in.Enable(context.Background()); err != nil {
		t.Fatalf("with the binary there: %v", err)
	}
}

func TestARelativeHomeIsRefusedByEveryVerb(t *testing.T) {
	in := userunit.Installer{Home: "rel", Runner: &execx.Fake{}, Units: nil, Main: "x.service"}

	if _, err := in.Enable(context.Background()); err == nil {
		t.Fatal("enable accepted a relative home")
	}

	if _, err := in.Disable(context.Background()); err == nil {
		t.Fatal("disable accepted a relative home")
	}

	if _, err := in.Status(context.Background()); err == nil {
		t.Fatal("status accepted a relative home")
	}
}

func TestDisableStopsTheNamedUnitRemovesTheFilesAndHasNothingToDoTwice(t *testing.T) {
	f := systemd()
	in := installer(t, f)

	if _, err := in.Enable(context.Background()); err != nil {
		t.Fatal(err)
	}

	f2 := systemd()
	in.Runner = f2

	removed, err := in.Disable(context.Background())
	if err != nil || !removed {
		t.Fatalf("removed %v, err %v", removed, err)
	}

	if got := strings.Join(ran(f2), "|"); got != "systemctl --user disable --now x.service|systemctl --user daemon-reload" {
		t.Fatalf("ran %q", got)
	}

	if removed, err := in.Disable(context.Background()); err != nil || removed {
		t.Fatalf("second disable removed %v, err %v", removed, err)
	}
}

func TestStatusTakesDisabledAndInactiveAsAnswersAndAMissingUserManagerAsAnError(t *testing.T) {
	f := &execx.Fake{}
	f.OnError([]string{"systemctl", "--user", "is-enabled"}, &execx.ExitError{Code: 1})
	in := installer(t, f)

	if _, err := in.Status(context.Background()); err == nil {
		t.Fatal("a non-zero exit with no word was taken as an answer")
	}

	g := &execx.Fake{}
	g.On([]string{"systemctl", "--user", "is-enabled"}, execx.Result{Stdout: []byte("enabled\n")})
	g.On([]string{"systemctl", "--user", "is-active"}, execx.Result{Stdout: []byte("active\n")})
	in.Runner = g

	st, err := in.Status(context.Background())
	if err != nil || st.Enabled != "enabled" || st.Active != "active" || st.Installed {
		t.Fatalf("status %+v, err %v", st, err)
	}
}

func TestAFailingSystemctlIsAnError(t *testing.T) {
	f := &execx.Fake{}
	f.OnError([]string{"systemctl", "--user", "daemon-reload"}, errors.New("no user manager"))

	if _, err := installer(t, f).Enable(context.Background()); err == nil || !strings.Contains(err.Error(), "no user manager") {
		t.Fatalf("err %v", err)
	}
}
