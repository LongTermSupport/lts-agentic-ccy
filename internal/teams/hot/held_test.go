package hot

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/membership"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Issue 363: a cc session that holds only the dead pane of a failed start keeps its tmux name, a
// pane with a pid, and whatever membership was written under the name. It has no agent.

// newHeldCCRig is a cc session on beta whose every pane is over.
func newHeldCCRig(t *testing.T) *rig {
	t.Helper()
	r := newCCRig(t, membership.Seat{Team: "beta", Seat: "1"})
	r.labelled("")
	r.m.deadPanes = ccSession + ":1\n"
	return r
}

func TestAHeldCCSessionIsNotListed(t *testing.T) {
	r := newHeldCCRig(t)
	if code := r.run(t, "list"); code != term.ExitOK || r.Out.Len() != 0 {
		t.Fatalf("a failed start is no running session: exit %d: %q", code, r.Out.String())
	}
}

// SessionsIn serves the take-down of a team. Whether a held session counts there is not decided,
// so it counts, as any session with a pane does.
func TestTakingATeamDownStillCountsAHeldCCSession(t *testing.T) {
	r := newHeldCCRig(t)
	if in, err := r.x.SessionsIn(t.Context(), "beta"); err != nil || !slices.Equal(in, []string{ccSession}) {
		t.Fatalf("in beta: %v %v", in, err)
	}
}

// The screen's Running sessions view is drawn from Sessions.
func TestAHeldCCSessionIsNotAmongTheRunningSessions(t *testing.T) {
	r := newHeldCCRig(t)
	if rows, err := r.x.Sessions(t.Context()); err != nil || len(rows) != 0 {
		t.Fatalf("a failed start is no running session: %+v %v", rows, err)
	}
}

func TestMovingAHeldCCSessionIsRefused(t *testing.T) {
	r := newHeldCCRig(t)
	if code := r.run(t, "move", ccSession, "beta", "alpha/3", "--yes"); code != exitConfig ||
		!strings.Contains(r.ErrOut.String(), "its tmux session is not running") {
		t.Fatalf("exit %d:\n%s", code, r.ErrOut.String())
	}
	if r.Fake.Called("agent-bus seat") {
		t.Fatalf("no seat is taken for a session with no agent: %v", r.Fake.Calls())
	}
}

func TestAddToAHeldCCSessionIsRefused(t *testing.T) {
	r := newHeldCCRig(t)
	if code := r.run(t, "add", ccSession, "alpha/3", "--yes"); code != exitConfig ||
		!strings.Contains(r.ErrOut.String(), "its tmux session is not running") {
		t.Fatalf("exit %d:\n%s", code, r.ErrOut.String())
	}
	if r.Fake.Called("agent-bus seat") {
		t.Fatalf("no seat is taken for a session with no agent: %v", r.Fake.Calls())
	}
}
