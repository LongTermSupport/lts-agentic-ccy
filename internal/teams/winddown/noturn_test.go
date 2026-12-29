package winddown

import (
	"os"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// WC2: a session that had no turn before its wind-down is not compacted, and that is not a
// failure.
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
