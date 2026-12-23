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

// markerPath is where the play's opt-in marker lives for the host's environment.
func markerPath(h *harness) string {
	state := h.env["XDG_STATE_HOME"]
	if state == "" {
		state = filepath.Join(h.env["HOME"], ".local", "state")
	}

	return filepath.Join(state, "ccy", "failover-autostart")
}

// writeMarker is the play opting the host in: an empty file.
func writeMarker(t *testing.T, h *harness) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(markerPath(h)), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(markerPath(h), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// failoverRestoreHost is a host whose restore starts one session and whose systemctl --user
// answers every command. withLists says whether the host declared a token list, withMarker
// whether the play opted the host in to ccy's own failover timer.
func failoverRestoreHost(t *testing.T, withLists, withMarker bool) *harness {
	t.Helper()
	h := newHarness(t)
	restoreHost(h)
	h.fake.On([]string{"systemctl", "--user"}, execx.Result{})
	record(t, h, registry.Record{Name: "ccy-ok", Dir: realDir(t, h, "ok"), Launcher: "/launch/ccy", Prefix: "ccy", Restore: true})

	if withMarker {
		writeMarker(t, h)
	}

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
	h := failoverRestoreHost(t, true, true)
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

// The timer is the play's to opt a host in to (issue 197): a host that has a list but no marker
// runs another scheduler, or none, and restore must not start ccy's.
func TestARestoreOnAHostWithAListButNoMarkerLeavesTheTimerAloneAndSaysSo(t *testing.T) {
	h := failoverRestoreHost(t, true, false)
	exitCodeIs(t, h.run("restore"), 0, h)

	for _, c := range h.fake.Calls() {
		if c.Name == "systemctl" {
			t.Fatalf("a host the play did not opt in ran %q", c.Line())
		}
	}

	if _, err := os.Stat(h.failoverUnit("ccy-token-failover.timer")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("restore wrote the timer unit without the marker: %v", err)
	}

	if got := strings.Count(h.stderr(), "token failover timer not enabled"); got != 1 {
		t.Fatalf("said %d times, want one line: stderr %q", got, h.stderr())
	}

	if !strings.Contains(h.stderr(), markerPath(h)) {
		t.Fatalf("the line names the marker that is missing: stderr %q", h.stderr())
	}
}

func TestTheMarkerIsLookedForUnderXDGStateHomeWhenItIsSet(t *testing.T) {
	h := failoverRestoreHost(t, true, false)
	h.env["XDG_STATE_HOME"] = filepath.Join(h.env["HOME"], "elsewhere")
	writeMarker(t, h)
	exitCodeIs(t, h.run("restore"), 0, h)

	if got := enableCalls(h); got != 1 {
		t.Fatalf("a marker under XDG_STATE_HOME enabled the timer %d times, want once", got)
	}
}

// A relative XDG_STATE_HOME is ignored, as the XDG Base Directory specification says.
func TestARelativeXDGStateHomeIsIgnoredAndTheDefaultUnderHomeIsUsed(t *testing.T) {
	h := failoverRestoreHost(t, true, false)
	writeMarker(t, h)
	h.env["XDG_STATE_HOME"] = "relative/state"
	exitCodeIs(t, h.run("restore"), 0, h)

	if got := enableCalls(h); got != 1 {
		t.Fatalf("a relative XDG_STATE_HOME hid the marker under HOME: enabled %d times, want once", got)
	}
}

// The lists are looked at before the marker: a host that never declared a list is not told it has
// not opted in to a timer it has no use for.
func TestAHostWithNeitherListNorMarkerSaysNothingAndRunsNothing(t *testing.T) {
	h := failoverRestoreHost(t, false, false)
	exitCodeIs(t, h.run("restore"), 0, h)

	for _, c := range h.fake.Calls() {
		if c.Name == "systemctl" {
			t.Fatalf("a host with no list and no marker ran %q", c.Line())
		}
	}

	if strings.Contains(h.stderr(), "token failover") {
		t.Fatalf("a host with no list is told nothing of the timer: stderr %q", h.stderr())
	}
}

func TestAMarkerThatCannotBeLookedAtWarnsAndNeverStopsTheRestore(t *testing.T) {
	h := failoverRestoreHost(t, true, false)

	if err := os.MkdirAll(filepath.Dir(markerPath(h)), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink("failover-autostart", markerPath(h)); err != nil {
		t.Fatal(err)
	}

	exitCodeIs(t, h.run("restore"), 0, h)

	if got := enableCalls(h); got != 0 {
		t.Fatalf("the timer was enabled %d times for a marker nobody could read", got)
	}

	if !strings.Contains(h.stderr(), "token failover timer not enabled") {
		t.Fatalf("an unreadable marker is said: stderr %q", h.stderr())
	}
}

func TestARestoreOnAHostWithNoTokenListMakesNoFailoverCall(t *testing.T) {
	h := failoverRestoreHost(t, false, true)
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
	h := failoverRestoreHost(t, false, true)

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
	h := failoverRestoreHost(t, true, true)
	exitCodeIs(t, h.run("restore", "--dry-run"), 0, h)

	if got := enableCalls(h); got != 0 {
		t.Fatalf("a dry run enabled the timer %d times", got)
	}

	if _, err := os.Stat(h.failoverUnit("ccy-token-failover.timer")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a dry run wrote the timer unit: %v", err)
	}
}

func TestACheckRestoreChangesNoFailoverUnit(t *testing.T) {
	h := failoverRestoreHost(t, true, true)
	h.run("restore", "--check")

	if got := enableCalls(h); got != 0 {
		t.Fatalf("a check enabled the timer %d times", got)
	}
}

func TestASecondRestoreSaysNothingOfTheFailoverTimer(t *testing.T) {
	h := failoverRestoreHost(t, true, true)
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
	h := failoverRestoreHost(t, true, true)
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
	h := failoverRestoreHost(t, true, true)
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
