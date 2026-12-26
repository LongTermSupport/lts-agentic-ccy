package tmuxccy_test

import (
	"context"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// A session is dead when every pane it has is: the failed start's "did not start" pane, whose
// process has exited and which tmux keeps for a person to read. A session with one live pane
// is live, however many dead ones sit beside it, so nothing running is ever called dead.
func TestDeadSessionsAreThoseWhoseEveryPaneIsDead(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"tmux", "-L", "ccy", "list-panes", "-a", "-F", "#{session_name} #{?#{||:#{pane_dead},#{@ccy-ended}},1,0}"},
		ok("ccy-dead 1\nccy-live 0\nccy-mixed 1\nccy-mixed 0\n\nccy-twodead 1\nccy-twodead 1\nmy dead session 1\n"))
	got, err := newTmux(f).DeadSessions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"ccy-dead": true, "ccy-twodead": true, "my dead session": true,
		"ccy-live": false, "ccy-mixed": false, "ccy-absent": false,
	} {
		if got[name] != want {
			t.Errorf("%q dead = %v, want %v (all: %v)", name, got[name], want, got)
		}
	}
}

func TestDeadSessionsOfNoServerIsNone(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"tmux"}, fail("no server running on /tmp/x"))
	got, err := newTmux(f).DeadSessions(context.Background())
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestDeadSessionsRefusesALineItCannotRead(t *testing.T) {
	for _, out := range []string{"onlyname\n", "name maybe\n", "name 2\n"} {
		f := &execx.Fake{}
		f.On([]string{"tmux"}, ok(out))
		if _, err := newTmux(f).DeadSessions(context.Background()); err == nil || !strings.Contains(err.Error(), "list-panes") {
			t.Fatalf("%q: got %v", out, err)
		}
	}
	f := &execx.Fake{}
	f.On([]string{"tmux"}, fail("protocol version mismatch"))
	if _, err := newTmux(f).DeadSessions(context.Background()); err == nil {
		t.Fatal("a failing list-panes read as no dead session")
	}
}
