package board

import (
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamtest"
)

// A session that is over has no agent, so the membership it left behind takes no seat from the
// running session whose record names it.
func TestAHeldSessionsMembershipTakesNoSeatFromARunningOne(t *testing.T) {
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
	if got := s.SeatSession[h.Checkout()+"|1@alpha"]; got != "ccy-proj" {
		t.Fatalf("seat 1 is named %q", got)
	}
}

// Nor does its record, though it is read after the running session's; a seat only the held
// session's record names stays its.
func TestAHeldSessionsRecordTakesNoSeatFromARunningOne(t *testing.T) {
	h := populated(t)
	h.On("tmux -L ccy list-sessions", ":ccy-zheld:0:"+h.Checkout()+"\nccy-proj:0:"+h.Checkout()+"\n", 0)
	teamtest.MustWrite(t, filepath.Join(h.Root, "home/.local/state/ccy/sessions/ccy-zheld"),
		"ccy-session-record 1\nname=ccy-zheld\ndir="+h.Checkout()+"\nlauncher=/x/ccy\nprefix=ccy\nrestore=yes\narg=--teams\narg=1@alpha,8@alpha\n")
	s := NewSnapshot()
	if err := h.c.collectSessions(t.Context(), s); err != nil {
		t.Fatal(err)
	}
	if got := s.SeatSession[h.Checkout()+"|1@alpha"]; got != "ccy-proj" {
		t.Errorf("seat 1 is named %q", got)
	}
	if got := s.SeatSession[h.Checkout()+"|8@alpha"]; got != "ccy-zheld" {
		t.Errorf("seat 8 is named %q", got)
	}
}
