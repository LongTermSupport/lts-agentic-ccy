package sessions

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// installGlancing puts a glancing wind-down fake into h and returns it.
func installGlancing(h *harness) *glancingFake {
	fake := &glancingFake{looks: map[string]screen.State{}, failing: map[string]error{}}
	fake.answers = map[string]sessclose.Result{}
	h.app.WindDown = fake
	return fake
}

// restartRig is a harness with a glancing fake and a record, in a directory that exists, for
// each name.
func restartRig(t *testing.T, recorded ...string) (*harness, *glancingFake) {
	t.Helper()
	h := newHarness(t)
	fake := installGlancing(h)
	for _, name := range recorded {
		h.write(name+"/.git/HEAD", "ref: refs/heads/main\n")
		writeRestartRecord(t, h, name, filepath.Join(h.root, name))
	}
	return h, fake
}

// writeRestartRecord saves a record the restore would accept for name, launched in dir (which
// must be a git work tree for the restore to take it).
func writeRestartRecord(t *testing.T, h *harness, name, dir string) {
	t.Helper()
	record(t, h, registry.Record{Name: name, Dir: dir, Launcher: "/launch/ccy", Prefix: "ccy", Restore: true, Compose: "declined"})
}

// A dry run on idle, recorded sessions prints the ordered steps, types into nothing and exits 0.
func TestRestartVMDryRunPrintsThePlanAndChangesNothing(t *testing.T) {
	h, fake := restartRig(t, "ccy-a", "ccy-b")
	h.sessions("ccy-a 0 /srv/a", "ccy-b 0 /srv/b")
	exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitOK, h)
	contains(t, "plan", h.stdout(), "Plan for 2 session(s)", "wind-down", "reboot", "verify")
	if h.count("tmux -L ccy kill-session") != 0 || h.count("tmux -L ccy send-keys") != 0 || fake.calls != 0 {
		t.Fatalf("a dry run changed something: ran %v, compactions asked %d", h.ran(), fake.calls)
	}
}

// Each blocked session is named with its reason, the exit is 1, and no step is planned.
func TestRestartVMDryRunNamesEachBlockerAndExitsOne(t *testing.T) {
	h, fake := restartRig(t, "ccy-a", "ccy-b")
	h.sessions("ccy-a 0 /srv/a", "ccy-b 0 /srv/b", "ccy-c 0 /srv/c")
	fake.looks["ccy-b"] = screen.Busy
	exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitFailure, h)
	contains(t, "blockers", h.stdout(),
		"BLOCKED ccy-b: its turn is running",
		"BLOCKED ccy-c: it has no session record")
	if strings.Contains(h.stdout(), "reboot") {
		t.Fatalf("a blocked run planned a step: %q", h.stdout())
	}
}

// A screen that cannot be read blocks the run: it is never taken for idle.
func TestRestartVMDryRunTreatsAnUnreadableScreenAsABlocker(t *testing.T) {
	h, fake := restartRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	fake.failing["ccy-a"] = errors.New("no pane")
	exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitFailure, h)
	contains(t, "blocker", h.stdout(), "BLOCKED ccy-a: its screen could not be read")
}

// A record the restore would refuse blocks the run, in the restore's own words.
func TestRestartVMDryRunBlocksOnARecordTheRestoreWouldRefuse(t *testing.T) {
	h := newHarness(t)
	installGlancing(h)
	writeRestartRecord(t, h, "ccy-a", "/nonexistent-dir-for-restart-vm")
	h.sessions("ccy-a 0 /srv/a")
	exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitFailure, h)
	contains(t, "blocker", h.stdout(), "BLOCKED ccy-a: the restore would not restore it:", "no longer exists")
}

// With no live session there is nothing to restart, and that is not a failure.
func TestRestartVMDryRunWithNoSessionSaysSoAndExitsZero(t *testing.T) {
	h := newHarness(t)
	installGlancing(h)
	h.sessions()
	exitCodeIs(t, h.run("restart-vm", "--dry-run"), term.ExitOK, h)
	contains(t, "empty", h.stdout(), "No session to restart")
}

// The run path is not built yet, so a run without --dry-run is refused as a usage mistake and
// nothing is looked at or changed.
func TestRestartVMWithoutDryRunIsRefusedUntilTheRunPathExists(t *testing.T) {
	h, fake := restartRig(t, "ccy-a")
	h.sessions("ccy-a 0 /srv/a")
	exitCodeIs(t, h.run("restart-vm"), term.ExitUsage, h)
	contains(t, "usage", h.stderr(), "--dry-run")
	if fake.glances != 0 || fake.calls != 0 {
		t.Fatalf("a refused run looked at %d screens and compacted %d", fake.glances, fake.calls)
	}
}

// An option that is not --dry-run is a usage mistake.
func TestRestartVMRefusesAnUnknownOption(t *testing.T) {
	h := newHarness(t)
	installGlancing(h)
	exitCodeIs(t, h.run("restart-vm", "--dry-run", "--now"), term.ExitUsage, h)
	contains(t, "usage", h.stderr(), "unknown restart-vm option '--now'")
}
