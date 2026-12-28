package shutdown

import (
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamtest"
)

// What a take-down does today, not what it should do (Plan 00027 Task 4.4.15, undecided): with a
// held session's membership on the running session's seat, the running session is left alone.
func TestATakeDownLeavesARunningSessionWhoseSeatAHeldMembershipNames(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.record("ccy-held", "ccy", m.Checkout(), "2@alpha")
	m.sessions = append(m.sessions, &session{name: "ccy-held", dir: m.Checkout(), pane: paneReady, over: true})
	teamtest.MustWrite(t, filepath.Join(m.Env["XDG_RUNTIME_DIR"], "ccy", "membership", "ccy-held", "membership.json"),
		`{"v":1,"session":"ccy-held","kind":"ccy","checkout":"`+m.Checkout()+`","generation":1,"written_ms":1,"seats":[{"team":"alpha","seat":"1"}],"farewell":[]}`)
	m.build()
	m.run("alpha", "--yes")
	if typed := m.typedInto("ccy-proj"); len(typed) != 0 || m.killed() {
		t.Fatalf("ccy-proj was acted on: typed %q, killed %v\n%s", typed, m.killed(), m.ErrOut.String())
	}
}
