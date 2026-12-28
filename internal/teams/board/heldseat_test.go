package board

import (
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamtest"
)

// What the board does today, not what it should do (Plan 00027 Task 4.4.15, undecided): a session
// that is over and left a membership naming a seat takes that seat from the running session whose
// record names it.
func TestAHeldSessionsMembershipStillTakesTheSeatFromARunningOne(t *testing.T) {
	h := populated(t)
	runtime := t.TempDir()
	h.Env["XDG_RUNTIME_DIR"] = runtime
	h.On("tmux -L ccy list-sessions", ":ccy-held:0:"+h.Checkout()+"\nccy-proj:0:"+h.Checkout()+"\n", 0)
	teamtest.MustWrite(t, filepath.Join(h.Root, "home/.local/state/ccy/sessions/ccy-held"),
		"ccy-session-record 1\nname=ccy-held\ndir="+h.Checkout()+"\nlauncher=/x/ccy\nprefix=ccy\nrestore=yes\narg=--teams\narg=2@alpha\n")
	teamtest.MustWrite(t, filepath.Join(runtime, "ccy", "membership", "ccy-held", "membership.json"),
		`{"v":1,"session":"ccy-held","kind":"ccy","checkout":"`+h.Checkout()+`","generation":1,"written_ms":1,"seats":[{"team":"alpha","seat":"1"}],"farewell":[]}`)
	s := NewSnapshot()
	if err := h.c.collectSessions(t.Context(), s); err != nil {
		t.Fatal(err)
	}
	if got := s.SeatSession[h.Checkout()+"|1@alpha"]; got != "ccy-held" {
		t.Fatalf("seat 1 is named %q", got)
	}
}
