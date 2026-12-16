package restartvm_test

import (
	"context"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/restartvm"
)

// fakeStage answers each session OK unless the test names a reason it was not, and records the
// sessions it was asked about.
type fakeStage struct {
	failed map[string]string
	asked  []string
}

func (f *fakeStage) answer(ids []string) []restartvm.Outcome {
	f.asked = append(f.asked, ids...)
	out := make([]restartvm.Outcome, len(ids))
	for i, id := range ids {
		out[i] = restartvm.Outcome{Session: id, OK: true}
		if why, bad := f.failed[id]; bad {
			out[i] = restartvm.Outcome{Session: id, Reason: why}
		}
	}
	return out
}

func (f *fakeStage) RestoreAll(_ context.Context, ids []string) []restartvm.Outcome {
	return f.answer(ids)
}

func (f *fakeStage) SetGoing(_ context.Context, ids []string) []restartvm.Outcome {
	return f.answer(ids)
}

func (f *fakeStage) Verify(_ context.Context, ids []string) []restartvm.Outcome {
	return f.answer(ids)
}

func compactedRows() []restartvm.Row {
	return []restartvm.Row{
		{Session: "s-a", Kind: restartvm.Container, Compacted: true},
		{Session: "s-b", Kind: restartvm.Container, Compacted: true},
	}
}

func TestEverySessionThroughEveryStageIsAFullRow(t *testing.T) {
	restore, going, verify := &fakeStage{}, &fakeStage{}, &fakeStage{}

	rows := restartvm.Resume(context.Background(), compactedRows(), restore, going, verify)

	for _, r := range rows {
		if !r.Compacted || !r.Restored || !r.Verified || r.Reason != "" {
			t.Fatalf("row %+v, want compacted, restored and verified with no reason", r)
		}
	}
	if restartvm.Failed(rows) {
		t.Fatalf("rows %+v reported as failed", rows)
	}
}

func TestASessionThatDidNotRestoreIsNotSetGoingOrVerifiedAndNamesWhy(t *testing.T) {
	restore := &fakeStage{failed: map[string]string{"s-b": "its token has no usage left"}}
	going, verify := &fakeStage{}, &fakeStage{}

	rows := restartvm.Resume(context.Background(), compactedRows(), restore, going, verify)

	if rows[1].Restored || rows[1].Verified || !strings.Contains(rows[1].Reason, "restore: its token has no usage left") {
		t.Fatalf("row %+v, want s-b unrestored with the stage and reason", rows[1])
	}
	for _, stage := range []*fakeStage{going, verify} {
		for _, id := range stage.asked {
			if id == "s-b" {
				t.Fatalf("s-b was passed on to a later stage after it failed to restore")
			}
		}
	}
	if !restartvm.Failed(rows) {
		t.Fatalf("a failed row must make the run fail")
	}
}

func TestASessionThatFailedToGoOrVerifyKeepsItsEarlierSuccesses(t *testing.T) {
	going := &fakeStage{failed: map[string]string{"s-a": "its screen is busy"}}
	verify := &fakeStage{failed: map[string]string{"s-b": "its conversation did not resume"}}

	rows := restartvm.Resume(context.Background(), compactedRows(), &fakeStage{}, going, verify)

	if !rows[0].Restored || rows[0].Verified || !strings.Contains(rows[0].Reason, "set-going: its screen is busy") {
		t.Fatalf("row %+v, want s-a restored but not going", rows[0])
	}
	if !rows[1].Restored || rows[1].Verified || !strings.Contains(rows[1].Reason, "verify: its conversation did not resume") {
		t.Fatalf("row %+v, want s-b restored but not verified", rows[1])
	}
}

func TestASessionThatDidNotCompactIsNeverRestoredByThisRunAndFails(t *testing.T) {
	before := []restartvm.Row{{Session: "s-a", Kind: restartvm.Container, Reason: "wind-down: it was still in a turn"}}
	restore := &fakeStage{}

	rows := restartvm.Resume(context.Background(), before, restore, &fakeStage{}, &fakeStage{})

	if len(restore.asked) != 0 {
		t.Fatalf("restore was asked about %v, want nothing: the run stopped at the barrier", restore.asked)
	}
	if !restartvm.Failed(rows) || rows[0].Reason != "wind-down: it was still in a turn" {
		t.Fatalf("rows = %+v, want the wind-down failure kept", rows)
	}
}

func TestAStageThatGivesNoAnswerForASessionFailsIt(t *testing.T) {
	rows := restartvm.Resume(context.Background(), compactedRows(), silentStage{}, &fakeStage{}, &fakeStage{})

	for _, r := range rows {
		if r.Restored || !strings.Contains(r.Reason, "restore: no answer") {
			t.Fatalf("row %+v, want the missing answer named as a failure", r)
		}
	}
}

// silentStage answers nothing for any session, at any stage.
type silentStage struct{}

func (silentStage) RestoreAll(context.Context, []string) []restartvm.Outcome { return nil }

func TestTheTableShowsEachRowAndOnlyIds(t *testing.T) {
	rows := []restartvm.Row{
		{Session: "s-a", Kind: restartvm.Container, Compacted: true, Restored: true, Verified: true},
		{Session: "s-b", Kind: restartvm.LXC, Compacted: true, Reason: "restore: its token has no usage left"},
	}

	table := restartvm.Table(rows)

	for _, want := range []string{
		"SESSION", "KIND", "COMPACTED", "RESTORED", "VERIFIED", "REASON",
		"s-a", "container", "s-b", "lxc", "restore: its token has no usage left",
	} {
		if !strings.Contains(table, want) {
			t.Fatalf("table = %q, missing %q", table, want)
		}
	}
	lines := strings.Split(strings.TrimRight(table, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("table has %d lines, want a header and two rows: %q", len(lines), table)
	}
}

func TestAnEmptyTableIsJustItsHeader(t *testing.T) {
	if got := strings.Count(restartvm.Table(nil), "\n"); got != 1 {
		t.Fatalf("empty table has %d lines, want only the header", got)
	}
}
