package winddown

import (
	"os"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// WC2's strict twin: a session with something at its transcript's path that cannot be read is
// not one with no turn, and fails the run.
func TestATranscriptThereButUnreadableStillFailsTheRun(t *testing.T) {
	for how, make := range map[string]func(path string) error{
		"a link to itself": func(path string) error { return os.Symlink(path, path) },
		"a directory":      func(path string) error { return os.Mkdir(path, 0o700) },
	} {
		m := newMachine(t)
		m.noLxc()
		path := m.proj().transcript
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := make(path); err != nil {
			t.Fatal(err)
		}
		if got := m.run("alpha", "--yes"); got != term.ExitFailure {
			t.Fatalf("%s: exit %d\n%s", how, got, m.ErrOut.String())
		}
		m.errHas(t, "✗ ccy-proj: /goal clear and the wind-down went in, but it was not compacted: ")
	}
}

// WC2: a session that had no turn before its wind-down is not compacted, and that is not a
// failure. A transcript that is not there reads as no turn, also one that has gone since its
// turns, as here.
func TestASessionWithNoTurnIsNotCompactedAndDoesNotFail(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	if err := os.Remove(m.proj().transcript); err != nil {
		t.Fatal(err)
	}
	if got := m.run("alpha", "--yes"); got != term.ExitOK {
		t.Fatalf("exit %d\n%s", got, m.ErrOut.String())
	}
	m.errHas(t, "✓ ccy-proj: /goal clear and the wind-down typed; not compacted: it had no turn before this wind-down")
	if len(m.proj().entered) != 2 {
		t.Fatalf("entered %q", m.proj().entered)
	}
}
