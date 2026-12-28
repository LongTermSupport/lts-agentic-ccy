package picker

import (
	"slices"
	"strings"
	"testing"
)

// Issue 363: a session that holds only the dead pane of a failed start is listed by ccy's tmux
// and has no agent, so the picker treats it as not running wherever it would act on the agent.

// holdOnly makes name the one session of ccy's tmux, listed as over.
func (h rig) holdOnly(name string) {
	h.On("tmux -L ccy list-sessions", ":"+name+":0:"+h.Checkout()+"\n", 0)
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
	if got := r.restoredBy(h.row(t, r.snap, "dev")); got != "ccy-old" {
		t.Fatalf("the record still starts ccy-old into the seat, got %q", got)
	}
}
