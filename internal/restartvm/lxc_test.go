package restartvm_test

import (
	"context"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/restartvm"
)

// recordingWinder compacts every session it is given and keeps which ones, in order.
type recordingWinder struct{ asked []string }

func (w *recordingWinder) CompactAll(_ context.Context, ids []string) []restartvm.Result {
	w.asked = append(w.asked, ids...)
	out := make([]restartvm.Result, len(ids))
	for i, id := range ids {
		out[i] = restartvm.Result{Session: id, Compacted: true}
	}
	return out
}

func TestByKindSendsEachSessionToTheWinderOfItsKind(t *testing.T) {
	containers, guests := &recordingWinder{}, &recordingWinder{}
	winder := restartvm.ByKind{
		Kinds:     map[string]restartvm.Kind{"s-a": restartvm.Container, "g-1": restartvm.LXC, "s-b": restartvm.Container},
		Container: containers,
		LXC:       guests,
	}

	got := winder.CompactAll(context.Background(), []string{"s-a", "g-1", "s-b"})

	if len(containers.asked) != 2 || containers.asked[0] != "s-a" || containers.asked[1] != "s-b" {
		t.Fatalf("container winder was asked %v", containers.asked)
	}
	if len(guests.asked) != 1 || guests.asked[0] != "g-1" {
		t.Fatalf("lxc winder was asked %v", guests.asked)
	}
	if len(got) != 3 {
		t.Fatalf("results %+v, want one per session", got)
	}
}

func TestByKindNeverLosesASessionOfAKindItDoesNotKnow(t *testing.T) {
	winder := restartvm.ByKind{Kinds: map[string]restartvm.Kind{}, Container: &recordingWinder{}, LXC: &recordingWinder{}}

	got := winder.CompactAll(context.Background(), []string{"s-x"})

	if len(got) != 1 || got[0].Session != "s-x" || got[0].Compacted || got[0].Reason == "" {
		t.Fatalf("results %+v, want s-x not compacted with a reason, never dropped", got)
	}
}

func TestAnLXCSessionIsOnlyVerifiedAfterTheBootNeverRestoredOrSetGoing(t *testing.T) {
	stages := &passingStages{}
	before := []restartvm.Row{
		{Session: "s-a", Kind: restartvm.Container, Compacted: true},
		{Session: "g-1", Kind: restartvm.LXC, Compacted: true},
	}

	rows := restartvm.Resume(context.Background(), before, stages, stages, stages)

	if len(stages.restored) != 1 || stages.restored[0] != "s-a" {
		t.Fatalf("restore saw %v, want only the container session", stages.restored)
	}
	if len(stages.going) != 1 || stages.going[0] != "s-a" {
		t.Fatalf("set-going saw %v, want only the container session", stages.going)
	}
	if len(stages.verified) != 2 {
		t.Fatalf("verify saw %v, want both sessions", stages.verified)
	}
	if !rows[1].Verified || rows[1].Restored {
		t.Fatalf("lxc row %+v, want verified and not restored", rows[1])
	}
}

// passingStages passes every session at every stage and keeps who each stage was asked about.
type passingStages struct{ restored, going, verified []string }

func (p *passingStages) pass(ids []string) []restartvm.Outcome {
	out := make([]restartvm.Outcome, len(ids))
	for i, id := range ids {
		out[i] = restartvm.Outcome{Session: id, OK: true}
	}
	return out
}

func (p *passingStages) RestoreAll(_ context.Context, ids []string) []restartvm.Outcome {
	p.restored = append(p.restored, ids...)
	return p.pass(ids)
}

func (p *passingStages) SetGoing(_ context.Context, ids []string) []restartvm.Outcome {
	p.going = append(p.going, ids...)
	return p.pass(ids)
}

func (p *passingStages) Verify(_ context.Context, ids []string) []restartvm.Outcome {
	p.verified = append(p.verified, ids...)
	return p.pass(ids)
}
