package picker

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Issue 363: a session that holds only the dead pane of a failed start is listed by ccy's tmux
// and has no agent, so the picker treats it as not running wherever it would act on the agent.

// holdOnly makes every pane of the session name the dead pane of a failed start.
func (h rig) holdOnly(name string) {
	h.On("tmux -L ccy list-panes", name+":1\n", 0)
}

func TestASeatWhoseSessionHoldsOnlyAFailedStartTakesARunningSession(t *testing.T) {
	h := newRig(t)
	h.holdOnly("ccy-proj")
	r := h.run1(t)
	labels := h.labels(r, h.row(t, r.snap, "1"))
	if slices.Contains(labels, addThisSession) {
		t.Fatalf("a failed start has no session to add to a team: %q", labels)
	}
	if !slices.ContainsFunc(labels, func(l string) bool { return strings.HasPrefix(l, addToSeat) }) {
		t.Fatalf("the seat's session does not run, so its seat can take one: %q", labels)
	}
	// It is still attached, to read why the start failed.
	if !slices.Contains(labels, "Attach this terminal to the seat's session") {
		t.Fatalf("a held session stays attachable: %q", labels)
	}
}

func TestAHeldSessionWhoseRecordRestoresItsSeatIsTakenOver(t *testing.T) {
	h := newRig(t)
	h.devRecord(t, "yes")
	h.holdOnly("ccy-old")
	r := h.run1(t)
	r.snap.Live["ccy-old"] = 0
	if got := r.restoredBy(h.row(t, r.snap, "dev")); got != "ccy-old" {
		t.Fatalf("the record still starts ccy-old into the seat, got %q", got)
	}
}

func TestThePickerLeavesWhenItCannotTellWhichSessionsAreHeld(t *testing.T) {
	h := newRig(t)
	h.On("tmux -L ccy list-panes", "", 1)
	h.Script.Fzf = []string{"|ABORT"}
	if code := h.run(); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	h.wantErr(t, "which sessions hold only a failed start could not be read")
}
