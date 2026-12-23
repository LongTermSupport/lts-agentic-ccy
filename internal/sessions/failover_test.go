package sessions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// failoverHost is a host whose systemctl --user answers every command, with the units' directory
// under the harness's home.
func failoverHost(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	h.fake.On([]string{"systemctl", "--user"}, execx.Result{})

	return h
}

func (h *harness) failoverUnit(name string) string {
	return filepath.Join(h.env["HOME"], ".config", "systemd", "user", name)
}

func TestFailoverEnableInstallsTheUnitsAndSaysSo(t *testing.T) {
	h := failoverHost(t)
	exitCodeIs(t, h.run("failover", "enable"), 0, h)

	if h.stdout() != "failover ENABLED (units written)\n" {
		t.Fatalf("stdout %q", h.stdout())
	}

	for _, name := range []string{"ccy-token-failover.service", "ccy-token-failover.timer"} {
		if _, err := os.Stat(h.failoverUnit(name)); err != nil {
			t.Fatalf("%s is not installed: %v", name, err)
		}
	}

	if !h.fake.Called("systemctl --user enable --now ccy-token-failover.timer") {
		t.Fatalf("the timer was not enabled: %v", h.fake.Calls())
	}
}

func TestASecondFailoverEnableSaysNothingChanged(t *testing.T) {
	h := failoverHost(t)
	exitCodeIs(t, h.run("failover", "enable"), 0, h)
	h.out.Reset()
	exitCodeIs(t, h.run("failover", "enable"), 0, h)

	if h.stdout() != "failover ENABLED (already installed)\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
}

func TestFailoverDisableRemovesTheUnits(t *testing.T) {
	h := failoverHost(t)
	exitCodeIs(t, h.run("failover", "enable"), 0, h)
	h.out.Reset()
	exitCodeIs(t, h.run("failover", "disable"), 0, h)

	if h.stdout() != "failover DISABLED\n" {
		t.Fatalf("stdout %q", h.stdout())
	}

	if _, err := os.Stat(h.failoverUnit("ccy-token-failover.timer")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the timer is still installed: %v", err)
	}
}

func TestFailoverDisableOnAHostThatNeverEnabledSaysThereWasNothing(t *testing.T) {
	h := failoverHost(t)
	exitCodeIs(t, h.run("failover", "disable"), 0, h)

	if h.stdout() != "failover nothing to remove\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
}

func TestFailoverStatusWithNoUserManagerFailsRatherThanPrintingBlanks(t *testing.T) {
	h := failoverHost(t)
	h.fake.On([]string{"systemctl", "--user", "is-enabled"}, execx.Result{
		ExitCode: 1, Stderr: []byte("Failed to connect to bus\n"),
	})
	exitCodeIs(t, h.run("failover", "status"), 1, h)

	if h.stdout() != "" || !strings.Contains(h.stderr(), "Failed to connect to bus") {
		t.Fatalf("stdout %q stderr %q", h.stdout(), h.stderr())
	}
}

func TestFailoverStatusPrintsWhatSystemdSays(t *testing.T) {
	h := failoverHost(t)
	h.fake.On([]string{"systemctl", "--user", "is-enabled"}, execx.Result{Stdout: []byte("enabled\n")})
	h.fake.On([]string{"systemctl", "--user", "is-active"}, execx.Result{Stdout: []byte("active\n")})
	exitCodeIs(t, h.run("failover", "enable"), 0, h)
	h.out.Reset()
	exitCodeIs(t, h.run("failover", "status"), 0, h)

	if h.stdout() != "failover installed=yes enabled=enabled active=active\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
}

func TestFailoverNeedsOneKnownAction(t *testing.T) {
	for _, args := range [][]string{{"failover"}, {"failover", "start"}, {"failover", "enable", "now"}} {
		h := failoverHost(t)
		exitCodeIs(t, h.run(args...), 64, h)

		if !strings.Contains(h.stderr(), "failover takes one of enable, disable or status") {
			t.Fatalf("%v: stderr %q", args, h.stderr())
		}
	}
}

func TestFailoverEnableFailsLoudlyWhenSystemctlFails(t *testing.T) {
	h := failoverHost(t)
	h.fake.OnError([]string{"systemctl", "--user", "enable"}, errors.New("no bus"))
	exitCodeIs(t, h.run("failover", "enable"), 1, h)

	if !strings.Contains(h.stderr(), "no bus") || h.stdout() != "" {
		t.Fatalf("stdout %q stderr %q", h.stdout(), h.stderr())
	}
}

// With the units already installed the enable writes nothing, and a failing systemctl is still
// the whole outcome: the error must not depend on whether anything was written.
func TestFailoverEnableFailsWhenSystemctlFailsOnAnInstalledHost(t *testing.T) {
	h := failoverHost(t)
	exitCodeIs(t, h.run("failover", "enable"), 0, h)
	h.out.Reset()
	h.fake.OnError([]string{"systemctl", "--user", "enable"}, errors.New("no bus"))
	exitCodeIs(t, h.run("failover", "enable"), 1, h)

	if h.stdout() != "" || !strings.Contains(h.stderr(), "no bus") {
		t.Fatalf("stdout %q stderr %q", h.stdout(), h.stderr())
	}
}

func TestFailoverRefusesAHostWithNoHome(t *testing.T) {
	h := failoverHost(t)
	delete(h.env, "HOME")
	exitCodeIs(t, h.run("failover", "enable"), 1, h)

	if !strings.Contains(h.stderr(), "HOME") {
		t.Fatalf("stderr %q", h.stderr())
	}
}

// The unit names the file the engine and this command read: under another state home both follow
// it, whichever way the timer got installed.
func TestFailoverEnableNamesTheListsFileOfThisHostsStateDirectory(t *testing.T) {
	h := failoverHost(t)
	state := filepath.Join(h.root, "elsewhere")
	delete(h.env, "CCY_STATE_DIR")
	h.env["XDG_STATE_HOME"] = state

	exitCodeIs(t, h.run("failover", "enable"), 0, h)

	text, err := os.ReadFile(h.failoverUnit("ccy-token-failover.service"))
	if err != nil {
		t.Fatal(err)
	}

	want := "ConditionPathExists=" + filepath.Join(state, "ccy", "session-token-lists") + "\n"
	if !strings.Contains(string(text), want) || strings.Contains(string(text), "%S") {
		t.Fatalf("the unit does not name this host's lists file:\n%s", text)
	}
}

func TestFailoverEnableRefusesAStateHomeThatIsNotAbsoluteAndWritesNothing(t *testing.T) {
	h := failoverHost(t)
	delete(h.env, "CCY_STATE_DIR")
	h.env["XDG_STATE_HOME"] = "relative/state"

	exitCodeIs(t, h.run("failover", "enable"), 1, h)

	if _, err := os.Stat(h.failoverUnit("ccy-token-failover.service")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a unit was written: %v", err)
	}

	if !strings.Contains(h.stderr(), "XDG_STATE_HOME") {
		t.Fatalf("stderr %q does not say which setting is wrong", h.stderr())
	}
}

// Removing and reporting need no lists file, so a state home that cannot be resolved does not
// stop them.
func TestFailoverStatusAndDisableNeedNoStateDirectory(t *testing.T) {
	for _, verb := range []string{"status", "disable"} {
		h := failoverHost(t)
		delete(h.env, "CCY_STATE_DIR")
		h.env["XDG_STATE_HOME"] = "relative/state"

		exitCodeIs(t, h.run("failover", verb), 0, h)
	}
}
