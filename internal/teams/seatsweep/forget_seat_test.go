package seatsweep

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/status"
)

// ccy#193: `seats forget <team> <seat>` takes one named free seat of a team out of the pool, and
// nothing else: the team's other seats, held or free, another checkout and another team stay.
func TestForgetVerbWithASeatTakesOnlyThatSeatOut(t *testing.T) {
	w, key := abandonWorld(t)
	gone := w.free(key, "dead", seat1)
	neighbour := w.free(key, "dead", seat2)
	other := w.free(w.key("/work/other"), "dead", seat1)
	ops := w.free(key, "ops", seat1)

	if code := w.run("forget", "dead", seat1); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.errOut.String())
	}

	if want := "forgot seat " + seat1 + " of team dead\n"; w.out.String() != want {
		t.Errorf("stdout %q, want %q", w.out.String(), want)
	}

	if exists(t, gone.Dir()) || !exists(t, neighbour.Dir()) || !exists(t, other.Dir()) || !exists(t, ops.Dir()) {
		t.Errorf("took the wrong seats: named %v, neighbour %v, other checkout %v, ops %v",
			!exists(t, gone.Dir()), exists(t, neighbour.Dir()), exists(t, other.Dir()), exists(t, ops.Dir()))
	}
}

// The team being known is the point of the one-seat form, so it needs no --allow-known-team, and
// the seats beside it stay, held or free.
func TestForgetVerbWithASeatNeedsNoOverrideForAKnownTeam(t *testing.T) {
	w, key := abandonWorld(t)
	gone := w.free(key, "dead", seat1)
	held := w.hold(key, "dead", seat2, "s2")
	w.cmd.Status = func(paths.TeamID) (status.Record, bool, error) { return status.Record{}, true, nil }

	if code := w.run("forget", "dead", seat1); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.errOut.String())
	}

	if exists(t, gone.Dir()) || !exists(t, held.Held()) {
		t.Errorf("named seat gone %v, held neighbour kept %v", !exists(t, gone.Dir()), exists(t, held.Held()))
	}
}

// A seat a session holds is refused (exit 75) and kept, naming the seat and the way on.
func TestForgetVerbWithASeatRefusesAHeldSeat(t *testing.T) {
	w, key := abandonWorld(t)
	held := w.hold(key, "dead", seat1, "s1")
	free := w.free(key, "dead", seat2)

	if code := w.run("forget", "dead", seat1); code != term.ExitBusy {
		t.Fatalf("exit %d: %s", code, w.errOut.String())
	}

	if !exists(t, held.Held()) || !exists(t, free.Dir()) {
		t.Errorf("held kept %v, free neighbour kept %v", exists(t, held.Held()), exists(t, free.Dir()))
	}

	if msg := w.errOut.String(); !strings.Contains(msg, "seat "+seat1+" of team dead") || !strings.Contains(msg, "abandon") {
		t.Errorf("stderr %q does not name the held seat and the way on", msg)
	}
}

// A seat the pool does not have is refused (78) and says so, and nothing else is taken on a guess;
// run again after the seat is gone, it is the same answer and changes nothing.
func TestForgetVerbWithASeatRefusesASeatThePoolDoesNotHaveAndIsSafeTwice(t *testing.T) {
	w, key := abandonWorld(t)
	neighbour := w.free(key, "dead", seat2)

	for run := 1; run <= 2; run++ {
		if code := w.run("forget", "dead", seat1); code != term.ExitConfig {
			t.Fatalf("run %d: exit %d: %s", run, code, w.errOut.String())
		}

		if !exists(t, neighbour.Dir()) {
			t.Fatalf("run %d: took a seat that was not named", run)
		}
	}

	if msg := w.errOut.String(); !strings.Contains(msg, seat1) || !strings.Contains(msg, "no seat") {
		t.Errorf("stderr %q does not say the pool has no such seat", msg)
	}
}

// A seat is matched by its whole name: one whose name only extends the named one stays, and naming
// the longer one when the pool holds only the shorter takes nothing.
func TestForgetVerbWithASeatMatchesTheWholeName(t *testing.T) {
	const longer = seat1 + "2"

	w, key := abandonWorld(t)
	short := w.free(key, "dead", seat1)
	long := w.free(key, "dead", longer)

	if code := w.run("forget", "dead", seat1); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.errOut.String())
	}

	if exists(t, short.Dir()) || !exists(t, long.Dir()) {
		t.Fatalf("named seat gone %v, lookalike kept %v", !exists(t, short.Dir()), exists(t, long.Dir()))
	}

	if code := w.run("forget", "dead", seat1); code != term.ExitConfig || !exists(t, long.Dir()) {
		t.Fatalf("second run: exit %d, lookalike kept %v: %s", code, exists(t, long.Dir()), w.errOut.String())
	}
}

// The override that repeats the team is accepted beside a seat and changes nothing, since the
// one-seat form never needed it.
func TestForgetVerbWithASeatAcceptsTheMatchingOverrideAndTakesOnlyThatSeat(t *testing.T) {
	w, key := abandonWorld(t)
	gone := w.free(key, "dead", seat1)
	neighbour := w.free(key, "dead", seat2)

	if code := w.run("forget", "dead", seat1, "--allow-known-team", "dead"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.errOut.String())
	}

	if exists(t, gone.Dir()) || !exists(t, neighbour.Dir()) {
		t.Errorf("named seat gone %v, neighbour kept %v", !exists(t, gone.Dir()), exists(t, neighbour.Dir()))
	}
}

// A second run after a real forget changes nothing and does not stop a caller: the same refusal.
func TestForgetVerbWithASeatTwiceAfterItWasTakenSaysSoAndKeepsTheRest(t *testing.T) {
	w, key := abandonWorld(t)
	w.free(key, "dead", seat1)
	neighbour := w.free(key, "dead", seat2)

	if code := w.run("forget", "dead", seat1); code != term.ExitOK {
		t.Fatalf("first run: exit %d: %s", code, w.errOut.String())
	}

	if code := w.run("forget", "dead", seat1); code != term.ExitConfig || !exists(t, neighbour.Dir()) {
		t.Fatalf("second run: exit %d, neighbour kept %v: %s", code, exists(t, neighbour.Dir()), w.errOut.String())
	}
}

// A seat that is not a seat name, a third positional and a reason are usage errors (64).
func TestForgetVerbWithASeatRefusesUsage(t *testing.T) {
	w, key := abandonWorld(t)
	pool := w.free(key, "dead", seat1)

	for _, args := range [][]string{
		{"forget", "dead", "Not A Seat"},
		{"forget", "dead", seat1, "extra"},
		{"forget", "dead", seat1, "--reason", "x"},
		{"forget", "dead", seat1, "--allow-known-team", "ops"},
	} {
		if code := w.run(args...); code != term.ExitUsage {
			t.Errorf("%q: exit %d, want 64", args, code)
		}
	}

	if !exists(t, pool.Dir()) {
		t.Error("a usage error took a seat")
	}
}
