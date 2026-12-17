package userunit_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/userunit"
)

const (
	restoreUnit  = ".config/systemd/user/r.service"
	postBootUnit = ".config/systemd/user/p.service"
	dropIn       = ".config/systemd/user/r.service.d/x.conf"
)

// boot is units that boot starts, not the install: enabled for the next boot and started by
// nothing here, because starting a restore would restart sessions that are running.
func boot(t *testing.T) userunit.Installer {
	t.Helper()

	return userunit.Installer{
		Home:   t.TempDir(),
		Runner: systemd(),
		Units: []userunit.Unit{
			{Name: "r.service", Path: restoreUnit, Text: "[Service]\n"},
			{Name: "p.service", Path: postBootUnit, Text: "[Service]\n"},
		},
		Main:    "r.service",
		Also:    []string{"p.service"},
		NoStart: true,
	}
}

func writeFile(t *testing.T, path string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte("[Service]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestEnableWithNoStartEnablesEveryNamedUnitAndStartsNone(t *testing.T) {
	in := boot(t)
	f := systemd()
	in.Runner = f

	if changed, err := in.Enable(context.Background()); err != nil || !changed {
		t.Fatalf("changed %v, err %v", changed, err)
	}

	got := strings.Join(ran(f), "|")
	if got != "systemctl --user daemon-reload|systemctl --user enable r.service p.service" {
		t.Fatalf("ran %q: want a reload and one enable of both units, and nothing that starts one", got)
	}

	f2 := systemd()
	in.Runner = f2

	if changed, err := in.Enable(context.Background()); err != nil || changed {
		t.Fatalf("second run changed %v, err %v", changed, err)
	}

	if got := strings.Join(ran(f2), "|"); got != "systemctl --user enable r.service p.service" {
		t.Fatalf("second run ran %q: no reload when nothing was written", got)
	}
}

func TestAStaleUnitIsRemovedWithItsEmptiedDirectory(t *testing.T) {
	in := boot(t)
	in.Stale = []userunit.Unit{{Name: "x.conf", Path: dropIn}}
	stale := filepath.Join(in.Home, dropIn)
	writeFile(t, stale)

	f := systemd()
	in.Runner = f

	if changed, err := in.Enable(context.Background()); err != nil || !changed {
		t.Fatalf("changed %v, err %v", changed, err)
	}

	if _, err := os.Stat(filepath.Dir(stale)); !os.IsNotExist(err) {
		t.Fatalf("the stale drop-in and its emptied directory should be gone: %v", err)
	}

	if got := strings.Join(ran(f), "|"); !strings.HasPrefix(got, "systemctl --user daemon-reload") {
		t.Fatalf("ran %q: systemd must reload after a unit file is removed", got)
	}
}

func TestAStaleUnitsDirectoryThatHoldsOtherFilesStays(t *testing.T) {
	in := boot(t)
	in.Stale = []userunit.Unit{{Name: "x.conf", Path: dropIn}}
	stale := filepath.Join(in.Home, dropIn)
	other := filepath.Join(filepath.Dir(stale), "mine.conf")

	writeFile(t, stale)
	writeFile(t, other)

	if _, err := in.Enable(context.Background()); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(other); err != nil {
		t.Fatalf("a file that is not ours must stay: %v", err)
	}

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("the stale file should be gone: %v", err)
	}
}

func TestDisableWithNoStartDisablesWithoutStoppingAndRemovesTheDropInDirectory(t *testing.T) {
	in := boot(t)
	in.Units = append(in.Units, userunit.Unit{Name: "x.conf", Path: dropIn, Text: "[Service]\n"})

	if _, err := in.Enable(context.Background()); err != nil {
		t.Fatal(err)
	}

	f := systemd()
	in.Runner = f

	if found, err := in.Disable(context.Background()); err != nil || !found {
		t.Fatalf("found %v, err %v", found, err)
	}

	if got := strings.Join(ran(f), "|"); got != "systemctl --user disable r.service p.service|systemctl --user daemon-reload" {
		t.Fatalf("ran %q: disabling must not stop a restore or a post-boot run that is under way", got)
	}

	if _, err := os.Stat(filepath.Dir(filepath.Join(in.Home, dropIn))); !os.IsNotExist(err) {
		t.Fatalf("the emptied drop-in directory should be gone: %v", err)
	}
}
