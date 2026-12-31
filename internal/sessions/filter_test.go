package sessions

import (
	"slices"
	"testing"
)

// fzf is fuzzy unless told otherwise, and fuzzy lists a card that merely has the typed letters
// somewhere in order.
func TestEveryListFiltersOnWhatIsTyped(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	notInProject(h)
	// Leaving the menu goes back to the list, which is then left.
	rig := newPickerRig(h, "ccy-a", "|ABORT", "|ABORT")
	exitCodeIs(t, h.run(), 0, h)
	if len(rig.args) != 3 {
		t.Fatalf("want the list, a session's menu and the list again, got %d screens", len(rig.args))
	}
	for i, args := range rig.args {
		for _, want := range []string{"--exact", "--ignore-case"} {
			if !slices.Contains(args, want) {
				t.Errorf("screen %d: %s is missing from %q", i, want, args)
			}
		}
	}
}
