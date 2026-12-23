package restartvm_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/restartvm"
)

func ready(id string, kind restartvm.Kind) restartvm.Session {
	return restartvm.Session{ID: id, Kind: kind, Screen: restartvm.ScreenReady, Record: restartvm.RecordOK}
}

func TestAnInventoryWithNoBlockerPlansTheStepsInOrder(t *testing.T) {
	plan := restartvm.Plan([]restartvm.Session{ready("s-a", restartvm.Container), ready("s-b", restartvm.LXC)})

	if len(plan.Blockers) != 0 {
		t.Fatalf("blockers = %v, want none", plan.Blockers)
	}
	want := []restartvm.Step{
		restartvm.StepWindDown, restartvm.StepBarrier, restartvm.StepReboot,
		restartvm.StepRestore, restartvm.StepSetGoing, restartvm.StepVerify,
	}
	if len(plan.Steps) != len(want) {
		t.Fatalf("steps = %v, want %v", plan.Steps, want)
	}
	for i := range want {
		if plan.Steps[i] != want[i] {
			t.Fatalf("step %d = %v, want %v", i, plan.Steps[i], want[i])
		}
	}
}

func TestTwoSessionsWithOneIdBlockTheRunBecauseOneWouldStandForTheOther(t *testing.T) {
	plan := restartvm.Plan([]restartvm.Session{ready("same", restartvm.Container), ready("same", restartvm.LXC)})

	if len(plan.Blockers) != 1 || plan.Blockers[0].Session != "same" || !strings.Contains(plan.Blockers[0].Reason, "more than one session") {
		t.Fatalf("blockers = %+v, want one naming the shared id", plan.Blockers)
	}
	if len(plan.Steps) != 0 {
		t.Fatalf("steps = %v, want none", plan.Steps)
	}
}

func TestAGuestsRefusalIsWordedAsTheGuestsNotAsTheRestores(t *testing.T) {
	guest := ready("guest-a", restartvm.LXC)
	guest.RestoreRefusal = "guest guest-a: no record for s-1"

	plan := restartvm.Plan([]restartvm.Session{guest})

	if len(plan.Blockers) != 1 || strings.Contains(plan.Blockers[0].Reason, "restore") || !strings.Contains(plan.Blockers[0].Reason, "no record for s-1") {
		t.Fatalf("blockers = %+v", plan.Blockers)
	}
}

func TestEachRefusalNamesItsSessionAndReasonAndStopsTheRunBeforeAnyStep(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*restartvm.Session)
		reason string
	}{
		{"busy", func(s *restartvm.Session) { s.Screen = restartvm.ScreenBusy }, "turn is running"},
		{"unsent text", func(s *restartvm.Session) { s.Screen = restartvm.ScreenTyped }, "unsent text"},
		{"prompt not drawn", func(s *restartvm.Session) { s.Screen = restartvm.ScreenNotDrawn }, "prompt is not drawn"},
		{"screen unreadable", func(s *restartvm.Session) { s.Screen = restartvm.ScreenUnreadable }, "screen could not be read"},
		{"no record", func(s *restartvm.Session) { s.Record = restartvm.RecordMissing }, "no session record"},
		{"record unreadable", func(s *restartvm.Session) { s.Record = restartvm.RecordUnreadable }, "record could not be read"},
		{"restore refused", func(s *restartvm.Session) { s.RestoreRefusal = "token has no usage left" }, "would not restore it: token has no usage left"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bad := ready("s-bad", restartvm.Container)
			c.mutate(&bad)
			plan := restartvm.Plan([]restartvm.Session{ready("s-ok", restartvm.Container), bad})

			if len(plan.Steps) != 0 {
				t.Fatalf("steps = %v, want none: a blocker stops the run before the first change", plan.Steps)
			}
			if len(plan.Blockers) != 1 {
				t.Fatalf("blockers = %v, want exactly the one for s-bad", plan.Blockers)
			}
			b := plan.Blockers[0]
			if b.Session != "s-bad" || !strings.Contains(b.Reason, c.reason) {
				t.Fatalf("blocker = %+v, want session s-bad and a reason containing %q", b, c.reason)
			}
		})
	}
}

func TestASessionWithSeveralProblemsGivesOneBlockerForEach(t *testing.T) {
	bad := ready("s-bad", restartvm.Container)
	bad.Record = restartvm.RecordMissing
	bad.RestoreRefusal = "token has no usage left"

	plan := restartvm.Plan([]restartvm.Session{bad})

	if len(plan.Blockers) != 2 {
		t.Fatalf("blockers = %v, want two", plan.Blockers)
	}
}

func TestAnEmptyInventoryHasNothingToRestartAndSaysSo(t *testing.T) {
	plan := restartvm.Plan(nil)

	if len(plan.Steps) != 0 || len(plan.Blockers) != 0 {
		t.Fatalf("plan = %+v, want empty", plan)
	}
	if !strings.Contains(plan.Render(), "No session") {
		t.Fatalf("render = %q, want it to say there is no session", plan.Render())
	}
}

func TestTheRenderedPlanListsEachBlockerOrEachStepAndNothingElse(t *testing.T) {
	bad := ready("s-bad", restartvm.Container)
	bad.Screen = restartvm.ScreenBusy
	blocked := restartvm.Plan([]restartvm.Session{bad}).Render()
	if !strings.Contains(blocked, "BLOCKED s-bad") || strings.Contains(blocked, "reboot") {
		t.Fatalf("blocked render = %q", blocked)
	}

	unblocked := restartvm.Plan([]restartvm.Session{ready("s-a", restartvm.Container)}).Render()
	for _, word := range []string{"wind-down", "barrier", "reboot", "restore", "set-going", "verify"} {
		if !strings.Contains(unblocked, word) {
			t.Fatalf("unblocked render = %q, missing %q", unblocked, word)
		}
	}
	if strings.Contains(unblocked, "BLOCKED") {
		t.Fatalf("unblocked render = %q, must not carry a blocker", unblocked)
	}
}

func TestEveryStepHasAName(t *testing.T) {
	for _, s := range []restartvm.Step{
		restartvm.StepWindDown, restartvm.StepBarrier, restartvm.StepReboot,
		restartvm.StepRestore, restartvm.StepSetGoing, restartvm.StepVerify,
	} {
		if s.String() == "" || strings.HasPrefix(s.String(), "step(") {
			t.Fatalf("step %d has no name: %q", int(s), s.String())
		}
	}
	if got := restartvm.Step(99).String(); got != "step(99)" {
		t.Fatalf("unknown step = %q, want step(99)", got)
	}
}
