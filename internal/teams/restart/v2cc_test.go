package restart

import (
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/shutdown"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamtest"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// The record's prefix says which launcher a session is, not its name; a session with no record
// cannot be told apart and is never closed.
func TestAV2SessionIsToldCcOrCcyByItsRecord(t *testing.T) {
	cases := []struct {
		name, session, recorded string
		closed                  int
	}{
		{"a cc name recorded as ccy is closed as ccy is", "cc-v2", "ccy", 1},
		{"a ccy name recorded as cc is left running", "ccy-named", "cc", 0},
		{"a cc name with no record is not closed", "cc-v2", "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newV2World(t)
			w.sessions = append(w.sessions, &session{name: c.session, prefix: "ccy", seat: "8", live: true})
			if c.recorded != "" {
				w.record(c.session, c.recorded, "8@"+teamtest.V2Team)
				w.converse(c.session, c.recorded)
			}
			w.r.V2 = v2Finder{shutdown.V2Found{Sessions: []shutdown.V2Session{{
				Name: c.session, Handle: "proj.8+local.host", Where: "seat proj.8+local.host",
			}}}}
			w.run(teamtest.V2Team, "--yes")
			if len(w.closer.closed) != c.closed {
				t.Fatalf("closed %+v, want %d\n%s", w.closer.closed, c.closed, w.ErrOut.String())
			}
		})
	}
}

// A cc session runs in a person's own terminal and has no supervisor to restart it, so a restart of
// a teamchat team leaves it running and says so, with the way on that works there: a second
// restart would start nothing. The help says the same, and names a command it lists.
func TestAV2CcSessionIsLeftRunning(t *testing.T) {
	const (
		name = "cc-v2"
		way  = "/exit it, then resume it with cc (ccy-teams seats recent, in its checkout)"
	)
	w := newV2World(t)
	w.sessions = append(w.sessions, &session{name: name, prefix: "cc", seat: "8", live: true})
	w.record(name, "cc", "8@"+teamtest.V2Team)
	w.converse(name, "cc")
	w.r.V2 = v2Finder{shutdown.V2Found{Sessions: []shutdown.V2Session{{
		Name:   name,
		Handle: "proj.8+local.host",
		Where:  "seat proj.8+local.host, its cc session on this host",
	}}}}

	got := w.run(teamtest.V2Team, "--yes")
	if len(w.closer.closed) != 0 || len(w.started) != 0 {
		t.Errorf("closed %+v, started %q: a cc session is neither", w.closer.closed, w.started)
	}
	if got != term.ExitOK {
		t.Errorf("exit %d\n%s", got, w.ErrOut.String())
	}
	w.errHas(t, "cc-v2: left running: a cc session has no supervisor to restart it; "+way,
		"ops: 0 restarted, 0 failed, 1 left as it is.")

	help, err := os.ReadFile("../usage.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(help), "\n  ccy-teams seats recent ") {
		t.Error("the help has no entry for the command the sentence names")
	}
	if !strings.Contains(strings.Join(strings.Fields(string(help)), " "), way) {
		t.Errorf("the help does not give the way on: %q", way)
	}
}
