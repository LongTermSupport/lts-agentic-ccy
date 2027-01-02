package hot

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/membership"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// newHeldTeamchatCCRig is a cc session on teamchat's team alpha whose every pane is over.
func newHeldTeamchatCCRig(t *testing.T) (*rig, *fakeV2) {
	t.Helper()
	r := newCCRig(t, membership.Seat{Team: "alpha", Seat: "1"})
	if err := os.RemoveAll(r.dir()); err != nil {
		t.Fatal(err)
	}
	r.labelled("")
	v2 := &fakeV2{
		t: t, applied: true, pool: map[string][2]string{"beta": {"2", "proj.2+local.host"}},
		desired: state.Desired{
			Generation: 1, Seats: []state.DesiredSeat{{Team: mustTeam(t, "alpha"), Seat: "1"}},
			Farewell: []state.Farewell{}, Inbound: state.InboundAccept,
		},
	}
	r.x.Teamchat = func(_, _, kind string) (TeamchatSeats, bool, error) {
		v2.kind = MemberType(kind)
		return v2, true, nil
	}
	r.m.deadPanes = ccSession + ":1\n"
	return r, v2
}

func TestAddAndMoveOfAHeldTeamchatCCSessionAreRefused(t *testing.T) {
	for _, args := range [][]string{
		{"add", ccSession, "beta", "--yes"},
		{"move", ccSession, "alpha", "beta", "--yes"},
	} {
		r, v2 := newHeldTeamchatCCRig(t)
		if code := r.run(t, args...); code != exitConfig ||
			!strings.Contains(r.ErrOut.String(), "its tmux session is not running") {
			t.Errorf("%s: exit %d:\n%s", args[0], code, r.ErrOut.String())
		}
		if len(v2.calls) != 0 {
			t.Errorf("%s: nothing is joined or left for a session with no agent: %v", args[0], v2.calls)
		}
	}
}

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

// SessionsIn serves the take-down of a team. A held session counts there, as any session with a
// pane does, so that it is taken off the team; it is said to be not started.
func TestTakingATeamDownStillCountsAHeldCCSession(t *testing.T) {
	r := newHeldCCRig(t)
	if in, err := r.x.SessionsIn(t.Context(), "beta"); err != nil || !slices.Equal(in, []string{ccSession}) {
		t.Fatalf("in beta: %v %v", in, err)
	}
}

// It is cleaned like any other, and no line of it says it runs.
func TestAHeldCCSessionTakenOffATeamIsSaidNotToHaveStarted(t *testing.T) {
	r := newHeldCCRig(t)
	if !r.x.TakeOut(t.Context(), ccSession, "beta") {
		t.Fatalf("not taken off:\n%s", r.ErrOut.String())
	}
	if said := r.ErrOut.String(); !strings.Contains(said, "session "+ccSession+": not started") ||
		strings.Contains(said, ": running, can be hot-controlled") {
		t.Fatalf("said:\n%s", said)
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
