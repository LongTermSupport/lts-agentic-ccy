package sessions

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/restartvm"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func TestVerifyLinesGiveEachSessionItsOwnOutcome(t *testing.T) {
	out := "ccy-a OK\nccy-b DEAD its container exited\nccy-c WAITING-AT-PROMPT trust the folder\nother OK\n"

	got := verifyOutcomes(out, []string{"ccy-a", "ccy-b", "ccy-c", "ccy-d"})

	want := []restartvm.Outcome{
		{Session: "ccy-a", OK: true},
		{Session: "ccy-b", Reason: "DEAD its container exited"},
		{Session: "ccy-c", Reason: "WAITING-AT-PROMPT trust the folder"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want only the sessions it was given a line for: %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("outcome %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestAStateWordThatIsNotOKIsNeverTakenForOK(t *testing.T) {
	for _, word := range []string{"STARTING", "SETTING-GOING", "NOT-SET-GOING", "NOT-STARTED", "OKAY", "ok"} {
		got := verifyOutcomes("ccy-a "+word+" why\n", []string{"ccy-a"})
		if len(got) != 1 || got[0].OK {
			t.Fatalf("%s was taken for OK: %+v", word, got)
		}
	}
}

func TestGoingFaultsNameEachSessionLeftUntouchedAsAFault(t *testing.T) {
	said := "left ccy-a untouched: its prompt never drew\n" +
		"left ccy-b alone, as expected: waiting at a prompt; a person answers it\n" +
		"some other line\n"

	faults := goingFaults(said)

	if len(faults) != 1 || faults["ccy-a"] != "its prompt never drew" {
		t.Fatalf("faults = %v, want only ccy-a with its reason: an expected leave is not a fault", faults)
	}
}

func TestGoingOutcomesFailEverySessionWhenTheRunFailedWithoutNamingOne(t *testing.T) {
	got := goingOutcomes([]string{"ccy-a", "ccy-b"}, "nothing named\n", term.ExitFailure)

	for _, o := range got {
		if o.OK || !strings.Contains(o.Reason, "exited 1") {
			t.Fatalf("outcome %+v, want a failure naming the exit code", o)
		}
	}
}

func TestGoingOutcomesFailOnlyTheNamedSessionsWhenTheRunNamedThem(t *testing.T) {
	got := goingOutcomes([]string{"ccy-a", "ccy-b"}, "left ccy-b untouched: it is dead\n", term.ExitFailure)

	if !got[0].OK || got[1].OK || got[1].Reason != "it is dead" {
		t.Fatalf("outcomes %+v, want ccy-a ok and ccy-b failed with its reason", got)
	}
}

func TestGoingOutcomesPassEverySessionWhenTheRunPassed(t *testing.T) {
	for _, o := range goingOutcomes([]string{"ccy-a"}, "", term.ExitOK) {
		if !o.OK {
			t.Fatalf("outcome %+v, want ok", o)
		}
	}
}
