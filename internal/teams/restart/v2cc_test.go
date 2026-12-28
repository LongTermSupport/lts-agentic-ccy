package restart

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/shutdown"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamtest"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// A cc session runs in a person's own terminal and has no supervisor to restart it, so a restart of
// a teamchat team leaves it running and says so.
func TestAV2CcSessionIsLeftRunning(t *testing.T) {
	const name = "cc-v2"
	w := newV2World(t)
	w.sessions = append(w.sessions, &session{name: name, prefix: "cc", seat: "8", live: true})
	w.record(name, "cc", "8@"+teamtest.V2Team)
	w.converse(name, "cc")
	w.r.V2 = v2Finder{shutdown.V2Found{Sessions: []shutdown.V2Session{{
		Name: name, Handle: "proj.8+local.host", Where: "seat proj.8+local.host, its cc session on this host",
	}}}}

	got := w.run(teamtest.V2Team, "--yes")
	if len(w.closer.closed) != 0 || len(w.started) != 0 {
		t.Errorf("closed %+v, started %q: a cc session is neither", w.closer.closed, w.started)
	}
	if got != term.ExitOK {
		t.Errorf("exit %d\n%s", got, w.ErrOut.String())
	}
	w.errHas(t, "cc-v2: left running: a cc session has no supervisor to restart it",
		"ops: 0 restarted, 0 failed, 1 left as they are.")
}
