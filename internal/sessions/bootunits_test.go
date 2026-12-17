package sessions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/unitnames"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const enableLine = "systemctl --user enable " + unitnames.RestoreService + " " + unitnames.PostBootService

// calledWith reports whether any systemctl call the host made contains the text.
func calledWith(h *harness, text string) bool {
	for _, c := range h.fake.Calls() {
		if strings.Contains(c.Line(), text) {
			return true
		}
	}

	return false
}

func TestBootUnitsEnableWritesTheThreeUnitsEnablesTwoAndStartsNone(t *testing.T) {
	h := failoverHost(t)
	exitCodeIs(t, h.run("boot-units", "enable"), 0, h)

	if h.stdout() != "boot-units ENABLED (units written)\n" {
		t.Fatalf("stdout %q", h.stdout())
	}

	for _, name := range []string{unitnames.RestoreService, unitnames.SetGoingService, unitnames.PostBootService} {
		if _, err := os.Stat(h.failoverUnit(name)); err != nil {
			t.Fatalf("%s is not installed: %v", name, err)
		}
	}

	if !h.fake.Called(enableLine) {
		t.Fatalf("the restore and the post-boot unit were not enabled in one call: %v", h.fake.Calls())
	}

	// A restore started by an install restarts sessions that are running: nothing starts a unit.
	for _, banned := range []string{"--now", " start", "restart"} {
		if calledWith(h, banned) {
			t.Fatalf("a call contains %q: %v", banned, h.fake.Calls())
		}
	}
}

func TestASecondBootUnitsEnableSaysNothingChanged(t *testing.T) {
	h := failoverHost(t)
	exitCodeIs(t, h.run("boot-units", "enable"), 0, h)
	h.out.Reset()
	exitCodeIs(t, h.run("boot-units", "enable"), 0, h)

	if h.stdout() != "boot-units ENABLED (already installed)\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
}

func TestAPassphraseFileIsAPieceOfTheRestoreThatAnEnableWithoutItRemoves(t *testing.T) {
	h := failoverHost(t)
	dropIn := h.env["HOME"] + "/" + unitnames.UnlockDropIn

	exitCodeIs(t, h.run("boot-units", "enable", "--ssh-passphrase-file", "/secret/phrase"), 0, h)

	text, err := os.ReadFile(filepath.Clean(dropIn))
	if err != nil || !strings.Contains(string(text), `"`+unitnames.UnlockFileEnv+`=/secret/phrase"`) {
		t.Fatalf("the drop-in is %q (%v)", text, err)
	}

	exitCodeIs(t, h.run("boot-units", "enable"), 0, h)

	if _, err := os.Stat(dropIn); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the drop-in outlived the flag: %v", err)
	}
}

func TestACompactFloorIsWrittenIntoTheSetGoingUnit(t *testing.T) {
	h := failoverHost(t)
	exitCodeIs(t, h.run("boot-units", "enable", "--compact-floor-tokens=90000"), 0, h)

	text, err := os.ReadFile(h.failoverUnit(unitnames.SetGoingService))
	if err != nil || !strings.Contains(string(text), "CCY_RESTORE_COMPACT_FLOOR_TOKENS=90000\n") {
		t.Fatalf("the set-going unit is %q (%v)", text, err)
	}
}

func TestBootUnitsRefusesAValueThatCannotBeWrittenAndWritesNothing(t *testing.T) {
	h := failoverHost(t)
	exitCodeIs(t, h.run("boot-units", "enable", "--ssh-passphrase-file", "relative/phrase"), 1, h)

	if !strings.Contains(h.stderr(), "not absolute") || h.stdout() != "" {
		t.Fatalf("stdout %q stderr %q", h.stdout(), h.stderr())
	}

	if _, err := os.Stat(h.failoverUnit(unitnames.RestoreService)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a refused enable still wrote a unit: %v", err)
	}
}

func TestBootUnitsDisableRemovesTheUnitsWithoutStoppingAnything(t *testing.T) {
	h := failoverHost(t)
	exitCodeIs(t, h.run("boot-units", "enable", "--ssh-passphrase-file", "/secret/phrase"), 0, h)
	h.out.Reset()
	exitCodeIs(t, h.run("boot-units", "disable"), 0, h)

	if h.stdout() != "boot-units DISABLED\n" {
		t.Fatalf("stdout %q", h.stdout())
	}

	if calledWith(h, "disable --now") || calledWith(h, " stop") {
		t.Fatalf("disable stopped something: %v", h.fake.Calls())
	}

	if _, err := os.Stat(h.failoverUnit(unitnames.RestoreService + ".d")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the drop-in directory is still there: %v", err)
	}
}

func TestBootUnitsDisableOnAHostThatNeverEnabledSaysThereWasNothing(t *testing.T) {
	h := failoverHost(t)
	exitCodeIs(t, h.run("boot-units", "disable"), 0, h)

	if h.stdout() != "boot-units nothing to remove\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
}

func TestBootUnitsStatusPrintsWhatSystemdSays(t *testing.T) {
	h := failoverHost(t)
	h.fake.On([]string{"systemctl", "--user", "is-enabled"}, execx.Result{Stdout: []byte("enabled\n")})
	h.fake.On([]string{"systemctl", "--user", "is-active"}, execx.Result{Stdout: []byte("inactive\n")})
	exitCodeIs(t, h.run("boot-units", "enable"), 0, h)
	h.out.Reset()
	exitCodeIs(t, h.run("boot-units", "status"), 0, h)

	if h.stdout() != "boot-units installed=yes enabled=enabled active=inactive\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
}

func TestBootUnitsNeedsOneKnownActionAndFlagsOnlyOnEnable(t *testing.T) {
	cases := [][]string{
		{"boot-units"},
		{"boot-units", "start"},
		{"boot-units", "enable", "now"},
		{"boot-units", "disable", "--compact-floor-tokens", "1"},
		{"boot-units", "enable", "--compact-floor-tokens", "abc"},
		{"boot-units", "enable", "--compact-floor-tokens"},
		{"boot-units", "enable", "--no-such-flag"},
		{"boot-units", "enable", "--ssh-passphrase-file="},
		{"boot-units", "enable", "--ssh-passphrase-file", ""},
	}

	for _, args := range cases {
		h := failoverHost(t)
		exitCodeIs(t, h.run(args...), 64, h)

		if !strings.Contains(h.stderr(), "boot-units") {
			t.Fatalf("%v: stderr %q", args, h.stderr())
		}
	}
}
