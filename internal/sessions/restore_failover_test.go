package sessions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const enableTimerLine = "systemctl --user enable --now ccy-token-failover.timer"

// failoverRestoreHost is a host whose restore starts one session and whose systemctl --user
// answers every command. withLists says whether the host declared a token list.
func failoverRestoreHost(t *testing.T, withLists bool) *harness {
	t.Helper()
	h := newHarness(t)
	restoreHost(h)
	h.fake.On([]string{"systemctl", "--user"}, execx.Result{})
	record(t, h, registry.Record{Name: "ccy-ok", Dir: realDir(t, h, "ok"), Launcher: "/launch/ccy", Prefix: "ccy", Restore: true})

	if withLists {
		regdir, err := registry.Dir(h.app.Getenv)
		if err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(filepath.Dir(regdir), "session-token-lists"), []byte("ccy-ok tok-a tok-b\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return h
}

// enableCalls counts the times the failover timer was enabled.
func enableCalls(h *harness) int {
	n := 0

	for _, c := range h.fake.Calls() {
		if c.Line() == enableTimerLine {
			n++
		}
	}

	return n
}

func TestARestoreOnAHostWithATokenListEnablesTheFailoverTimerOnce(t *testing.T) {
	h := failoverRestoreHost(t, true)
	exitCodeIs(t, h.run("restore"), 0, h)

	if got := enableCalls(h); got != 1 {
		t.Fatalf("the timer was enabled %d times, want once", got)
	}

	if !strings.Contains(h.stderr(), "token failover timer enabled") {
		t.Fatalf("a first enable says so: stderr %q", h.stderr())
	}

	// The user's own unit directory is where systemd looks, not the working directory's.
	if _, err := os.Stat(h.failoverUnit("ccy-token-failover.timer")); err != nil {
		t.Fatalf("the timer unit is not under HOME: %v", err)
	}
}

func TestARestoreOnAHostWithNoTokenListMakesNoFailoverCall(t *testing.T) {
	h := failoverRestoreHost(t, false)
	exitCodeIs(t, h.run("restore"), 0, h)

	for _, c := range h.fake.Calls() {
		if c.Name == "systemctl" {
			t.Fatalf("a host with no token list ran %q", c.Line())
		}
	}
}

// Only a missing list means the host declared none. A list that cannot be looked at is a host
// whose failover would silently never run, so it is said.
func TestAListThatCannotBeLookedAtWarnsAndNeverStopsTheRestore(t *testing.T) {
	h := failoverRestoreHost(t, false)

	regdir, err := registry.Dir(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}

	loop := filepath.Join(filepath.Dir(regdir), "session-token-lists")
	if err := os.Symlink("session-token-lists", loop); err != nil {
		t.Fatal(err)
	}

	exitCodeIs(t, h.run("restore"), 0, h)

	if !strings.Contains(h.stderr(), "token failover timer not enabled") {
		t.Fatalf("an unreadable list is said: stderr %q", h.stderr())
	}

	if got := enableCalls(h); got != 0 {
		t.Fatalf("the timer was enabled %d times for a list nobody could read", got)
	}
}

func TestADryRunRestoreChangesNoFailoverUnit(t *testing.T) {
	h := failoverRestoreHost(t, true)
	exitCodeIs(t, h.run("restore", "--dry-run"), 0, h)

	if got := enableCalls(h); got != 0 {
		t.Fatalf("a dry run enabled the timer %d times", got)
	}

	if _, err := os.Stat(h.failoverUnit("ccy-token-failover.timer")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a dry run wrote the timer unit: %v", err)
	}
}

func TestACheckRestoreChangesNoFailoverUnit(t *testing.T) {
	h := failoverRestoreHost(t, true)
	h.run("restore", "--check")

	if got := enableCalls(h); got != 0 {
		t.Fatalf("a check enabled the timer %d times", got)
	}
}

func TestASecondRestoreSaysNothingOfTheFailoverTimer(t *testing.T) {
	h := failoverRestoreHost(t, true)
	exitCodeIs(t, h.run("restore"), 0, h)
	h.errOut.Reset()
	exitCodeIs(t, h.run("restore"), 0, h)

	if strings.Contains(h.stderr(), "failover") {
		t.Fatalf("an already enabled timer is silent: stderr %q", h.stderr())
	}
}

// The failover is a convenience beside the restore: a systemd that will not enable it must not
// keep a session from coming back.
func TestAFailingFailoverEnableWarnsAndNeverStopsTheRestore(t *testing.T) {
	h := failoverRestoreHost(t, true)
	h.fake.OnError([]string{"systemctl", "--user", "enable"}, errors.New("no bus"))
	exitCodeIs(t, h.run("restore"), 0, h)

	if !strings.Contains(h.stderr(), "token failover timer not enabled") || !strings.Contains(h.stderr(), "no bus") {
		t.Fatalf("the failure is said once with its reason: stderr %q", h.stderr())
	}

	if !h.fake.Called("systemd-run") {
		t.Fatal("the session was not restored after the failover failed")
	}
}

// The restore installs the unit with the lists file of the state directory it just read.
func TestARestoreInstallsAUnitNamingThisHostsListsFile(t *testing.T) {
	h := failoverRestoreHost(t, true)
	exitCodeIs(t, h.run("restore"), 0, h)

	regdir, err := registry.Dir(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}

	text, err := os.ReadFile(h.failoverUnit("ccy-token-failover.service"))
	if err != nil {
		t.Fatal(err)
	}

	want := "ConditionPathExists=" + filepath.Join(filepath.Dir(regdir), "session-token-lists") + "\n"
	if !strings.Contains(string(text), want) {
		t.Fatalf("the unit does not name the lists file the restore read:\n%s", text)
	}
}
