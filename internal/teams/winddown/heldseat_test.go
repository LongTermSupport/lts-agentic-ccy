package winddown

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamtest"
)

// A held session's membership on the running session's seat takes nothing from it: the wind-down
// goes to the running session.
func TestAWindDownGoesToARunningSessionWhoseSeatAHeldMembershipNames(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.record("ccy-held", m.Checkout(), "2@alpha")
	m.sessions = append(m.sessions, &session{name: "ccy-held", dir: m.Checkout(), pane: "\n" + screen.EndedText + "\n", over: true})
	teamtest.MustWrite(t, filepath.Join(m.Env["XDG_RUNTIME_DIR"], "ccy", "membership", "ccy-held", "membership.json"),
		`{"v":1,"session":"ccy-held","kind":"ccy","checkout":"`+m.Checkout()+`","generation":1,"written_ms":1,"seats":[{"team":"alpha","seat":"1"}],"farewell":[]}`)
	m.build()
	m.run("alpha", "--yes")
	if typed := m.typed(); len(typed) == 0 {
		t.Fatalf("ccy-proj was told nothing:\n%s", m.ErrOut.String())
	}
}

// Nor does its record: the running session is told and the held one is no job.
func TestAWindDownGoesToARunningSessionWhoseSeatAHeldRecordNames(t *testing.T) {
	m := newMachine(t)
	m.noLxc()
	m.record("ccy-zheld", m.Checkout(), "1@alpha")
	m.sessions = append(m.sessions, &session{name: "ccy-zheld", dir: m.Checkout(), pane: "\n" + screen.EndedText + "\n", over: true})
	m.build()
	m.run("alpha", "--yes")
	if typed := m.typed(); len(typed) == 0 || strings.Contains(m.ErrOut.String(), "ccy-zheld") {
		t.Fatalf("ccy-proj typed %q:\n%s", typed, m.ErrOut.String())
	}
}
