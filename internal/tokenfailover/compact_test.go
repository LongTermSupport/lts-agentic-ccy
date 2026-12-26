package tokenfailover

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// fakeCompactor stands in for the host's wind-down: it records each call and answers from results,
// one per call with the last one repeated, or Compacted when it has none.
type fakeCompactor struct {
	results []sessclose.Result
	calls   [][]string
	bys     []time.Time
	during  func()
	silent  bool // answers for no session at all

	awaitCancel bool // after during, waits for its context to be cancelled
	cancelled   bool // its context was cancelled
}

func (f *fakeCompactor) CompactAll(ctx context.Context, names []string, by time.Time) []sessclose.Result {
	f.calls = append(f.calls, slices.Clone(names))
	f.bys = append(f.bys, by)

	if f.during != nil {
		f.during()
	}

	if f.awaitCancel {
		select {
		case <-ctx.Done():
			f.cancelled = true
		case <-time.After(testbound.Wait):
		}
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

// softRig is a session at 60% that a --move-at of 50 moves: a soft limit, where the provider still
// takes a compaction.
func softRig(t *testing.T) *rig {
	t.Helper()

	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.setUsage(map[string]float64{"alpha": 60})
	r.onRestore = func() { r.restoreOnto("beta") }

	return r
}

// The compact is bounded: it gives up at the deadline the setting names, and at a short one for a
// session at its limit, which the provider will not let compact, so it cannot hold the run up.
func TestTheCompactIsBoundedByTheCompactWait(t *testing.T) {
	for _, tc := range []struct {
		name string
		hard bool
		env  string
		want time.Duration
	}{
		{"the default", false, "", 300 * time.Second},
		{"the setting", false, "90", 90 * time.Second},
		{"a session at its limit", true, "", hardCompactWait},
		{"a session at its limit and a short setting", true, "10", 10 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := softRig(t)
			args := []string{"--max-usage", "90", "--move-at", "50"}

			if tc.hard {
				r = limitedRig(t)
				args = nil
			}

			if tc.env != "" {
				r.env["CCY_TOKEN_FAILOVER_COMPACT_WAIT"] = tc.env
			}

			if res := r.run(args...); res.code != 0 {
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
		{"it was unfinished with no reason", sessclose.Result{Outcome: sessclose.Unfinished}, "not compacted within 30s"},
		{"it was pending", sessclose.Result{Outcome: sessclose.Pending}, "not compacted within 30s"},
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

// The wind-down also answers Skipped for a pane where claude is not running, with nothing typed.
// The failover has already judged that pane running, so moving it is deliberate and said here.
func TestASkipBecauseClaudeIsNotRunningStillMovesTheSession(t *testing.T) {
	r := limitedRig(t)
	r.compactor.results = []sessclose.Result{{Outcome: sessclose.Skipped, Note: "claude is not running in it (DEAD); nothing was typed"}}

	if res := r.run(); res.code != 0 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") {
		t.Fatalf("got %+v", res)
	}
}

// A stop during the compact does not wait out the deadline: the compactor's context is cancelled,
// and nothing is written back, since nothing was changed.
func TestAnInterruptDuringTheCompactCancelsItAndChangesNothing(t *testing.T) {
	r := limitedRig(t)
	r.compactor.awaitCancel = true
	r.compactor.during = func() { r.interrupts <- syscall.SIGTERM }

	res := r.run()
	line := res.line("ccy-a")

	if res.code != exitFailed || !strings.HasPrefix(line, "ccy-a FAILED ") {
		t.Fatalf("got %+v", res)
	}

	contains(t, "line", line, "interrupted while compacting")

	if !r.compactor.cancelled {
		t.Fatal("the compactor's context was not cancelled by the interrupt")
	}

	requireUntouched(t, r)
}

// A session that ended while it was being compacted has no record any more, and the move must not
// write the one it read before the wait: the next restore would start a session someone closed.
func TestASessionThatEndedDuringTheCompactIsNotStartedAgain(t *testing.T) {
	r := limitedRig(t)
	r.compactor.during = func() { r.must(r.store.RemoveSession("ccy-a")) }

	res := r.run()
	line := res.line("ccy-a")

	if res.code != exitFailed || !strings.HasPrefix(line, "ccy-a FAILED ") {
		t.Fatalf("got %+v", res)
	}

	contains(t, "line", line, "record")

	if _, err := r.store.Get("ccy-a"); err == nil {
		t.Fatal("the move wrote back the record of a session that ended")
	}

	if len(r.killed) != 0 || len(r.restores) != 0 {
		t.Fatalf("killed %v restores %v", r.killed, r.restores)
	}
}

// With no Compactor given, the run builds the production one over its own tmux server and registry,
// and reaches the tmux the rig fakes.
func TestWithoutACompactorTheRunBuildsTheProductionOne(t *testing.T) {
	r := limitedRig(t)
	r.ownCompactor = true

	res := r.run()
	line := res.line("ccy-a")

	if !strings.HasPrefix(line, "ccy-a NOT-COMPACTED ") && !strings.HasPrefix(line, "ccy-a MOVED ") && !strings.HasPrefix(line, "ccy-a FAILED ") {
		t.Fatalf("the production compactor gave no answer: %+v", res)
	}

	if len(r.compactor.calls) != 0 {
		t.Fatalf("the injected compactor was used: %v", r.compactor.calls)
	}
}

// registryDirOf is the session registry directory of a rig, the one the report is told.
func registryDirOf(r *rig) string { return filepath.Join(r.base, "sessions") }

// A session that stays where it is for want of a compaction is recorded, so the daily check can
// name it: a human decides about a session that cannot compact, and nobody does if it stalls
// silently.
func TestASessionThatCouldNotBeCompactedIsRecordedForTheReport(t *testing.T) {
	r := limitedRig(t)
	r.compactor.results = []sessclose.Result{{Outcome: sessclose.Failed, Note: "the provider refused the call"}}

	if res := r.run(); res.code != exitRefused {
		t.Fatalf("got %+v", res)
	}

	got, err := Uncompacted(registryDirOf(r))
	if err != nil {
		t.Fatal(err)
	}

	want := []UncompactedSession{{Session: "ccy-a", Token: "alpha", Reason: "the provider refused the call", Since: now}}
	if !slices.Equal(got, want) {
		t.Fatalf("recorded %+v, want %+v", got, want)
	}
}

// The record says since when, and a later failed run does not move that back.
func TestTheRecordKeepsWhenTheSessionFirstCouldNotBeCompacted(t *testing.T) {
	r := limitedRig(t)
	r.compactor.results = []sessclose.Result{{Outcome: sessclose.Failed, Note: "the provider refused the call"}}

	if res := r.run(); res.code != exitRefused {
		t.Fatalf("first run %+v", res)
	}

	r.clock += 600

	if res := r.run(); res.code != exitRefused {
		t.Fatalf("second run %+v", res)
	}

	got, err := Uncompacted(registryDirOf(r))
	if err != nil || len(got) != 1 || got[0].Since != now {
		t.Fatalf("recorded %+v, %v: want one, since %d", got, err, now)
	}
}

// Whatever ends the trouble ends the record: a move, or a session no longer limited.
func TestTheRecordGoesWhenTheSessionMovesOrIsNoLongerLimited(t *testing.T) {
	for _, tc := range []struct {
		name  string
		after func(r *rig)
	}{
		{"it is moved", func(r *rig) { r.compactor.results = nil }},
		{"it is no longer limited", func(r *rig) { r.snapshot(dirA, 10) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := limitedRig(t)
			r.compactor.results = []sessclose.Result{{Outcome: sessclose.Failed, Note: "the provider refused the call"}}

			if res := r.run(); res.code != exitRefused {
				t.Fatalf("first run %+v", res)
			}

			tc.after(r)

			if res := r.run(); res.code != 0 {
				t.Fatalf("second run %+v", res)
			}

			if got, err := Uncompacted(registryDirOf(r)); err != nil || len(got) != 0 {
				t.Fatalf("still recorded: %+v, %v", got, err)
			}
		})
	}
}

// A dry run records nothing, and a move that was not asked for leaves no record.
func TestADryRunRecordsNoUncompactedSession(t *testing.T) {
	r := limitedRig(t)
	r.compactor.results = []sessclose.Result{{Outcome: sessclose.Failed, Note: "the provider refused the call"}}

	if res := r.run("--dry-run"); res.code != 0 {
		t.Fatalf("got %+v", res)
	}

	if got, err := Uncompacted(registryDirOf(r)); err != nil || len(got) != 0 {
		t.Fatalf("recorded %+v, %v", got, err)
	}
}

// A host the failover never ran on has nothing recorded, and a record that cannot be read is an
// error, never an empty list.
func TestReadingTheUncompactedSessions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sessions")

	if got, err := Uncompacted(dir); err != nil || len(got) != 0 {
		t.Fatalf("no state: %+v, %v", got, err)
	}

	state := filepath.Join(filepath.Dir(dir), "token-failover", "uncompacted")
	writeFile(t, filepath.Join(state, "ccy-a"), "not an epoch alpha why\n")

	if _, err := Uncompacted(dir); err == nil {
		t.Fatal("a record that is not '<epoch> <token> <reason>' was read as empty")
	}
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
