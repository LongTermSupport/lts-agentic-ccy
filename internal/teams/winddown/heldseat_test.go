package winddown

import (
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamtest"
)

// What a wind-down does today, not what it should do (Plan 00027 Task 4.4.15, undecided): with a
// held session's membership on the running session's seat, the wind-down goes to the held name
// and the running session is told nothing.
func TestAWindDownGoesToTheHeldNameOnARunningSessionsSeat(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.record("ccy-held", m.Checkout(), "2@alpha")
	m.sessions = append(m.sessions, &session{name: "ccy-held", dir: m.Checkout(), pane: "\n" + screen.EndedText + "\n", over: true})
	teamtest.MustWrite(t, filepath.Join(m.Env["XDG_RUNTIME_DIR"], "ccy", "membership", "ccy-held", "membership.json"),
		`{"v":1,"session":"ccy-held","kind":"ccy","checkout":"`+m.Checkout()+`","generation":1,"written_ms":1,"seats":[{"team":"alpha","seat":"1"}],"farewell":[]}`)
	m.build()
	m.run("alpha", "--yes")
	if typed := m.typed(); len(typed) != 0 {
		t.Fatalf("ccy-proj was typed into: %q\n%s", typed, m.ErrOut.String())
	}
	m.errHas(t, "✗ ccy-held:")
}
