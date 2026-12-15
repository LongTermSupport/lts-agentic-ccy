package tokenfailover

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
)

// fakeCompactor stands in for the host's wind-down: it records each call and answers from results,
// one per call with the last one repeated, or Compacted when it has none.
type fakeCompactor struct {
	results []sessclose.Result
	calls   [][]string
	bys     []time.Time
	during  func()
	silent  bool // answers for no session at all
}

func (f *fakeCompactor) CompactAll(_ context.Context, names []string, by time.Time) []sessclose.Result {
	f.calls = append(f.calls, slices.Clone(names))
	f.bys = append(f.bys, by)

	if f.during != nil {
		f.during()
	}

	if f.silent {
		return nil
	}

	res := sessclose.Result{Outcome: sessclose.Compacted, Compacted: true}
	if n := len(f.results); n > 0 {
		res = f.results[min(len(f.calls)-1, n-1)]
	}

	res.Name = names[0]

	return []sessclose.Result{res}
}

// limitedRig is a session at its limit with room on the next token, whose restore lands on it.
func limitedRig(t *testing.T) *rig {
	t.Helper()

	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.onRestore = func() { r.restoreOnto("beta") }

	return r
}

// requireUntouched is the proof that a move that did not start changed nothing: the record is on
// its old token, no session was killed, no restore was started, no copy of the record was kept
// and the old token was not noted out of usage.
func requireUntouched(t *testing.T, r *rig) {
	t.Helper()

	if got := r.tokenOf("ccy-a"); got != "alpha" {
		t.Fatalf("the record was rewritten to %s", got)
	}

	if len(r.killed) != 0 || len(r.restores) != 0 {
		t.Fatalf("killed %v restores %v", r.killed, r.restores)
	}

	st := r.stateDir()
	if _, found, err := st.moved("ccy-a"); err != nil || found {
		t.Fatalf("a copy of the record was kept: %v %v", found, err)
	}

	if got := holdOf(t, st, now); got.held {
		t.Fatal("the old token was noted out of usage for a move that never started")
	}
}

// Issue 196: a session is compacted before anything about it is changed, so it starts again on
// the new token with its work in a summary.
func TestAMoveCompactsTheSessionBeforeAnythingIsChanged(t *testing.T) {
	r := limitedRig(t)

	var tokenThen string

	var killedThen, restoresThen int

	r.compactor.during = func() {
		tokenThen, killedThen, restoresThen = r.tokenOf("ccy-a"), len(r.killed), len(r.restores)
	}

	res := r.run()
	if res.code != 0 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") {
		t.Fatalf("got %+v", res)
	}

	if !slices.Equal(slices.Concat(r.compactor.calls...), []string{"ccy-a"}) || len(r.compactor.calls) != 1 {
		t.Fatalf("compacted %v, want ccy-a once", r.compactor.calls)
	}

	if tokenThen != "alpha" || killedThen != 0 || restoresThen != 0 {
		t.Fatalf("at the compact the record was on %q, %d killed, %d restores: it must still be as it was", tokenThen, killedThen, restoresThen)
	}
}

// The compact is bounded: it gives up at the deadline the setting names.
func TestTheCompactIsBoundedByTheCompactWait(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  string
		want time.Duration
	}{
		{"the default", "", 300 * time.Second},
		{"the setting", "90", 90 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := limitedRig(t)

			if tc.env != "" {
				r.env["CCY_TOKEN_FAILOVER_COMPACT_WAIT"] = tc.env
			}

			if res := r.run(); res.code != 0 {
				t.Fatalf("got %+v", res)
			}

			if len(r.compactor.bys) != 1 || !r.compactor.bys[0].Equal(time.Unix(now, 0).Add(tc.want)) {
				t.Fatalf("deadline %v, want %v after the start", r.compactor.bys, tc.want)
			}
		})
	}
}

// A session with nothing since its last compaction has nothing to lose: it is moved.
func TestASessionWithNothingToCompactIsMoved(t *testing.T) {
	r := limitedRig(t)
	r.compactor.results = []sessclose.Result{{Outcome: sessclose.Skipped, Note: "nothing since its last compaction"}}

	res := r.run()
	if res.code != 0 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") {
		t.Fatalf("got %+v", res)
	}
}

// No move without a compact that succeeded: whatever way it did not, the session is left running
// on its token, its record untouched, and said so.
func TestASessionThatCouldNotBeCompactedIsNotMoved(t *testing.T) {
	for _, tc := range []struct {
		name string
		got  sessclose.Result
		said string
	}{
		{"it failed", sessclose.Result{Outcome: sessclose.Failed, Note: "the provider refused the call"}, "the provider refused the call"},
		{"it was unfinished", sessclose.Result{Outcome: sessclose.Unfinished, Busy: true, Note: "still in a turn"}, "still in a turn"},
		{"it was unfinished with no reason", sessclose.Result{Outcome: sessclose.Unfinished}, "not compacted within 5m0s"},
		{"it was pending", sessclose.Result{Outcome: sessclose.Pending}, "not compacted within 5m0s"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := limitedRig(t)
			r.compactor.results = []sessclose.Result{tc.got}

			res := r.run()
			if res.code != exitRefused {
				t.Fatalf("exit %d, want %d: %+v", res.code, exitRefused, res)
			}

			line := res.line("ccy-a")
			if !strings.HasPrefix(line, "ccy-a NOT-COMPACTED ") {
				t.Fatalf("line %q", line)
			}

			contains(t, "line", line, tc.said, "alpha", "tries again")
			requireUntouched(t, r)
		})
	}
}

// A compact that did not work is not the end of the session: the next run tries again and moves it.
func TestTheNextRunMovesASessionThatCouldNotBeCompactedBefore(t *testing.T) {
	r := limitedRig(t)
	r.compactor.results = []sessclose.Result{
		{Outcome: sessclose.Failed, Note: "the provider refused the call"},
		{Outcome: sessclose.Compacted, Compacted: true},
	}

	if res := r.run(); res.code != exitRefused {
		t.Fatalf("first run %+v", res)
	}

	res := r.run()
	if res.code != 0 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") {
		t.Fatalf("second run %+v", res)
	}

	if len(r.compactor.calls) != 2 {
		t.Fatalf("compacted %d times, want 2", len(r.compactor.calls))
	}
}

// A compactor that answers for no session is a failure and not a reason to move.
func TestACompactorThatAnswersForNoSessionStopsTheMove(t *testing.T) {
	r := limitedRig(t)
	r.compactor.silent = true

	res := r.run()
	if res.code != exitFailed || !strings.HasPrefix(res.line("ccy-a"), "ccy-a FAILED ") {
		t.Fatalf("got %+v", res)
	}

	requireUntouched(t, r)
}

// A dry run says it would compact first, and compacts nothing.
func TestADryRunSaysItWouldCompactFirstAndCompactsNothing(t *testing.T) {
	r := limitedRig(t)

	res := r.run("--dry-run")
	line := res.line("ccy-a")

	if !strings.HasPrefix(line, "ccy-a WOULD-MOVE ") {
		t.Fatalf("line %q", line)
	}

	contains(t, "line", line, "compact")

	if len(r.compactor.calls) != 0 {
		t.Fatalf("a dry run compacted %v", r.compactor.calls)
	}

	requireUntouched(t, r)
}

// A session that is not moved is not compacted: only a move asks for it.
func TestASessionThatIsNotMovedIsNotCompacted(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.setUsage(map[string]float64{"alpha": 10})

	if res := r.run(); res.code != 0 {
		t.Fatalf("got %+v", res)
	}

	if len(r.compactor.calls) != 0 {
		t.Fatalf("a session on a token with room was compacted: %v", r.compactor.calls)
	}
}
