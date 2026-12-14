package seats

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/flow"
)

// After restore is turned off the refreshed list shows the seat's restore as no, and turning
// it on again shows yes.
func TestTheRefreshedListShowsARestoreThatWasTurnedOffAndOnAgain(t *testing.T) {
	h := newRig(t)
	h.Script.Fzf = []string{"|YES"}
	snap := h.pass(t)
	if got := h.row(t, snap, "1").Restore; got != "yes" {
		t.Fatalf("restore starts as %q", got)
	}
	res, err := h.s.ToggleRestore(t.Context(), snap, h.row(t, snap, "1"))
	if err != nil || res != flow.Done {
		t.Fatalf("%v %v", res, err)
	}
	snap = h.pass(t)
	if got := h.row(t, snap, "1").Restore; got != "no" {
		t.Fatalf("the list shows restore %q after it was turned off", got)
	}
	if _, err := h.s.ToggleRestore(t.Context(), snap, h.row(t, snap, "1")); err != nil {
		t.Fatal(err)
	}
	if got := h.row(t, h.pass(t), "1").Restore; got != "yes" {
		t.Fatalf("the list shows restore %q after it was turned on", got)
	}
}
