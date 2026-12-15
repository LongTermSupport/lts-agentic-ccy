package tokenfailover

import (
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
)

// runningRig is a session on a token that reads pct percent, below the limit and so not moved.
func runningRig(t *testing.T, pct float64) *rig {
	t.Helper()

	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.setUsage(map[string]float64{"alpha": pct})
	// A ceiling above every reading used here, so the token is not over it and nothing is retargeted.
	r.env["CCY_TOKEN_FAILOVER_MAX_USAGE"] = "99"

	return r
}

// Issue 196: a session whose token reads at or above compact-at is compacted while it is idle,
// well before it can reach the limit, so a move rarely meets an uncompacted session.
func TestASessionAtTheCompactAtReadingIsCompactedEarly(t *testing.T) {
	r := runningRig(t, 90)

	res := r.run()
	line := res.line("ccy-a")

	if res.code != 0 || !strings.HasPrefix(line, "ccy-a OK ") {
		t.Fatalf("got %+v", res)
	}

	contains(t, "line", line, "compacted")

	if len(r.compactor.calls) != 1 || r.compactor.calls[0][0] != "ccy-a" {
		t.Fatalf("compacted %v, want ccy-a once", r.compactor.calls)
	}

	// Idle only: the deadline is now, so a session in a turn is left for the next run.
	if !r.compactor.bys[0].Equal(time.Unix(now, 0)) {
		t.Fatalf("deadline %v, want now (%v)", r.compactor.bys[0], time.Unix(now, 0))
	}

	if got := r.tokenOf("ccy-a"); got != "alpha" || len(r.killed) != 0 || len(r.restores) != 0 {
		t.Fatalf("an early compact moved the session: %s, killed %v, restores %v", got, r.killed, r.restores)
	}
}

func TestASessionBelowTheCompactAtReadingIsLeftAlone(t *testing.T) {
	r := runningRig(t, 80)

	if res := r.run(); res.code != 0 || !strings.HasPrefix(res.line("ccy-a"), "ccy-a OK ") {
		t.Fatalf("got %+v", res)
	}

	if len(r.compactor.calls) != 0 {
		t.Fatalf("compacted %v below the threshold", r.compactor.calls)
	}
}

func TestACompactAtSettingMovesTheThreshold(t *testing.T) {
	for _, tc := range []struct {
		name string
		pct  float64
		args []string
		env  string
		want int
	}{
		{"flag lower", 60, []string{"--compact-at", "50"}, "", 1},
		{"flag equals form", 60, []string{"--compact-at=50"}, "", 1},
		{"environment lower", 60, nil, "50", 1},
		{"environment higher", 90, nil, "95", 0},
		{"flag over environment", 90, []string{"--compact-at", "50"}, "95", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runningRig(t, tc.pct)

			if tc.env != "" {
				r.env["CCY_TOKEN_FAILOVER_COMPACT_AT"] = tc.env
			}

			if res := r.run(tc.args...); res.code != 0 {
				t.Fatalf("got %+v", res)
			}

			if len(r.compactor.calls) != tc.want {
				t.Fatalf("compacted %d times, want %d", len(r.compactor.calls), tc.want)
			}
		})
	}
}

func TestABadCompactAtIsAUsageError(t *testing.T) {
	r := runningRig(t, 90)

	if res := r.run("--compact-at", "101"); res.code != exitUsage {
		t.Fatalf("101: %+v", res)
	}

	if res := r.run("--compact-at"); res.code != exitUsage {
		t.Fatalf("no value: %+v", res)
	}

	r.env["CCY_TOKEN_FAILOVER_COMPACT_AT"] = "lots"

	if res := r.run(); res.code != exitUsage {
		t.Fatalf("environment: %+v", res)
	}
}

// A session in a turn is not waited for and not an error: the next run looks again.
func TestABusySessionIsLeftForTheNextRunToCompact(t *testing.T) {
	r := runningRig(t, 90)
	r.compactor.results = []sessclose.Result{{Outcome: sessclose.Unfinished, Busy: true, Note: "still in a turn"}}

	res := r.run()
	line := res.line("ccy-a")

	if res.code != 0 || !strings.HasPrefix(line, "ccy-a OK ") {
		t.Fatalf("got %+v", res)
	}

	contains(t, "busy line", line, "busy")
}

// Nothing since its last compaction: nothing to do, and the line does not claim a compaction.
func TestASessionWithNothingToCompactIsNotSaidToBeCompacted(t *testing.T) {
	r := runningRig(t, 90)
	r.compactor.results = []sessclose.Result{{Outcome: sessclose.Skipped, Note: "nothing since its last compaction"}}

	res := r.run()
	line := res.line("ccy-a")

	if res.code != 0 || !strings.HasPrefix(line, "ccy-a OK ") || strings.Contains(line, "compacted") {
		t.Fatalf("got %+v", res)
	}
}

// A compaction that failed is a failure of the run, said with its reason, never hidden.
func TestAnEarlyCompactionThatFailedIsAFailedRun(t *testing.T) {
	r := runningRig(t, 90)
	r.compactor.results = []sessclose.Result{{Outcome: sessclose.Failed, Note: "the provider refused the call"}}

	res := r.run()
	line := res.line("ccy-a")

	if res.code != exitFailed || !strings.HasPrefix(line, "ccy-a FAILED ") {
		t.Fatalf("got %+v", res)
	}

	contains(t, "failure line", line, "the provider refused the call")
}

func TestADryRunSaysItWouldCompactEarlyAndCompactsNothing(t *testing.T) {
	r := runningRig(t, 90)

	res := r.run("--dry-run")
	line := res.line("ccy-a")

	if res.code != 0 || !strings.HasPrefix(line, "ccy-a OK ") {
		t.Fatalf("got %+v", res)
	}

	contains(t, "line", line, "would compact")

	if len(r.compactor.calls) != 0 {
		t.Fatalf("a dry run compacted %v", r.compactor.calls)
	}
}

// A session that is moved is compacted once, by the move, and not again by the early step.
func TestAMovedSessionIsCompactedOnce(t *testing.T) {
	r := limitedRig(t)

	if res := r.run(); res.code != 0 {
		t.Fatalf("got %+v", res)
	}

	if len(r.compactor.calls) != 1 {
		t.Fatalf("compacted %d times, want once", len(r.compactor.calls))
	}
}
