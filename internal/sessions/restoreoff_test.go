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

func TestRestoreOffRefusesANameWithNoRecord(t *testing.T) {
	h := staleHost(t)
	exitCodeIs(t, h.run("restore-off", "ccy-nothing"), 64, h)
	contains(t, "no record", h.stderr(), "ccy-nothing")
}
