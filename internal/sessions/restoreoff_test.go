package sessions

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
)

// restore-off marks one record so no boot starts it, keeping the rest of it, and is safe to run
// twice (issue 234).
func TestRestoreOffKeepsTheRecordAndTurnsItsRestoreOff(t *testing.T) {
	h := staleHost(t)
	before, err := registry.ReadFile(recordFile(t, h, "ccy-stale"))
	if err != nil {
		t.Fatal(err)
	}
	if !before.Restore {
		t.Fatalf("the record starts with its restore off, so the verb would prove nothing: %+v", before)
	}

	for range 2 {
		exitCodeIs(t, h.run("restore-off", "ccy-stale"), 0, h)
	}

	after, err := registry.ReadFile(recordFile(t, h, "ccy-stale"))
	if err != nil {
		t.Fatal(err)
	}
	if after.Restore || after.Dir != before.Dir || after.Launcher != before.Launcher {
		t.Fatalf("the record became %+v from %+v", after, before)
	}
	contains(t, "said", h.stdout(), "ccy-stale RESTORE-OFF")
}

// A live session's record is marked too, as a launch with --no-restore leaves one.
func TestRestoreOffMarksALiveSession(t *testing.T) {
	h := staleHost(t)
	h.sessions("ccy-stale 0 " + h.root)
	exitCodeIs(t, h.run("restore-off", "--", "ccy-stale"), 0, h)
	after, err := registry.ReadFile(recordFile(t, h, "ccy-stale"))
	if err != nil || after.Restore {
		t.Fatalf("record %+v, %v", after, err)
	}
}

func TestRestoreOffRefusesNoNameAndABadName(t *testing.T) {
	h := staleHost(t)
	exitCodeIs(t, h.run("restore-off"), 64, h)
	exitCodeIs(t, h.run("restore-off", "../x"), 1, h)
}

func TestRestoreOffRefusesANameWithNoRecord(t *testing.T) {
	h := staleHost(t)
	exitCodeIs(t, h.run("restore-off", "ccy-nothing"), 64, h)
	contains(t, "no record", h.stderr(), "ccy-nothing")
}
