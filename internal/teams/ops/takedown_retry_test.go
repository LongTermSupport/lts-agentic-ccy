package ops

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/declare"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// A launcher the Element play did not remove leaves nothing else undone: the stopped sessions
// come off the team and its seats' records go, since the team is down.
func TestRemoveWhoseElementPlayFailsStillTidiesTheTeam(t *testing.T) {
	r := removeRig(t)
	r.declareElement(t, "alpha")
	r.files[r.ops.ElementLauncher("alpha")] = true
	r.fake.OnFunc(strings.Fields(opsElementPlay), func(execx.Cmd) (execx.Result, error) {
		return execx.Result{}, errors.New("the play failed")
	})
	var forgot, takenOff []string
	r.ops.ForgetTeam = func(team string) error { forgot = append(forgot, team); return nil }
	r.ops.StoppedIn = func(string) ([]string, error) { return []string{"ccy-a"}, nil }
	r.ops.TakeStoppedOff = func(_ string, names []string) error { takenOff = names; return nil }
	if code := r.ops.Remove(context.Background(), []string{"alpha"}); code != 1 {
		t.Fatalf("code %d: %s", code, r.said())
	}
	if !slices.Equal(forgot, []string{"alpha"}) || !slices.Equal(takenOff, []string{"ccy-a"}) {
		t.Errorf("forgot %v, taken off %v", forgot, takenOff)
	}
	if !strings.Contains(r.said(), "ccy-teams remove alpha removes the launcher.") {
		t.Errorf("said %q", r.said())
	}
}

// A second remove of a team already down finishes the launcher that is still there.
func TestRemoveOfATeamDownWithItsLauncherLeftRemovesTheLauncher(t *testing.T) {
	for _, state := range []declare.ApplyState{declare.ApplyRemoved, declare.ApplyAbsent} {
		r := removeRig(t)
		r.declareElement(t, "alpha")
		launcher := r.ops.ElementLauncher("alpha")
		r.files[launcher] = true
		r.statuses = []map[string]declare.Status{{"alpha": st(state, "")}}
		r.fake.OnFunc(strings.Fields(opsElementPlay), func(execx.Cmd) (execx.Result, error) {
			delete(r.files, launcher)
			return execx.Result{}, nil
		})
		if code := r.ops.Remove(context.Background(), []string{"alpha"}); code != 0 {
			t.Fatalf("%s: code %d: %s", state, code, r.said())
		}
		if got := r.lines(); !slices.Equal(got, []string{opsElementPlay + r.hostVarsArg()}) {
			t.Errorf("%s: calls %q", state, got)
		}
		if r.files[launcher] {
			t.Errorf("%s: the launcher is still there", state)
		}
	}
}

// A second remove that cannot run the Element play says what is done and what is left.
func TestRemoveOfATeamDownWithoutTheElementPlaySaysItsLauncherStays(t *testing.T) {
	r := removeRig(t)
	r.declareElement(t, "alpha")
	r.files[r.ops.ElementLauncher("alpha")] = true
	delete(r.files, r.ops.Cfg.ElementPlay)
	r.statuses = []map[string]declare.Status{{"alpha": st("removed", "")}}
	if code := r.ops.Remove(context.Background(), []string{"alpha"}); code != 1 {
		t.Fatalf("code %d: %s", code, r.said())
	}
	if !strings.Contains(r.said(), "team alpha is down, but its Element launcher is not removed: ") {
		t.Errorf("said %q", r.said())
	}
}

// With no launcher left, a team already down is refused as before; a name the declaration does
// not hold is never acted on.
func TestRemoveOfATeamDownWithNothingLeftIsRefused(t *testing.T) {
	for name, statuses := range map[string]map[string]declare.Status{
		"launcher gone":     {"alpha": st("removed", "")},
		"not a listed team": {},
	} {
		r := removeRig(t)
		r.declareElement(t, "alpha")
		r.files[r.ops.ElementLauncher("alpha")] = name == "not a listed team"
		r.statuses = []map[string]declare.Status{statuses}
		if code := r.ops.Remove(context.Background(), []string{"alpha"}); code != 64 {
			t.Errorf("%s: code %d: %s", name, code, r.said())
		}
		if len(r.lines()) != 0 {
			t.Errorf("%s: calls %q", name, r.lines())
		}
	}
}
