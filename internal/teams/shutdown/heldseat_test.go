package shutdown

import (
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamtest"
)

// A held session's membership on the running session's seat takes nothing from it: the take-down
// acts on the running session.
func TestATakeDownActsOnARunningSessionWhoseSeatAHeldMembershipNames(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.record("ccy-held", "ccy", m.Checkout(), "2@alpha")
	m.sessions = append(m.sessions, &session{name: "ccy-held", dir: m.Checkout(), pane: paneReady, over: true})
	teamtest.MustWrite(t, filepath.Join(m.Env["XDG_RUNTIME_DIR"], "ccy", "membership", "ccy-held", "membership.json"),
		`{"v":1,"session":"ccy-held","kind":"ccy","checkout":"`+m.Checkout()+`","generation":1,"written_ms":1,"seats":[{"team":"alpha","seat":"1"}],"farewell":[]}`)
	m.build()
	m.run("alpha", "--yes")
	if typed := m.typedInto("ccy-proj"); len(typed) == 0 {
		t.Fatalf("ccy-proj was not acted on:\n%s", m.ErrOut.String())
	}
}

// Nor does its record: the running session is acted on and the held one is left alone.
func TestATakeDownActsOnARunningSessionWhoseSeatAHeldRecordNames(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.record("ccy-zheld", "ccy", m.Checkout(), "1@alpha")
	m.sessions = append(m.sessions, &session{name: "ccy-zheld", dir: m.Checkout(), pane: paneReady, over: true})
	m.build()
	m.run("alpha", "--yes")
	if typed, left := m.typedInto("ccy-proj"), m.typedInto("ccy-zheld"); len(typed) == 0 || len(left) != 0 {
		t.Fatalf("ccy-proj typed %q, ccy-zheld typed %q:\n%s", typed, left, m.ErrOut.String())
	}
}
