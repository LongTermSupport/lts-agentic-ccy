package sessions

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Ports the picker cases of scripts/test-ccy-sessions-take-over.bash that the picker tests did not
// reach: taking over from the menu's own line, the order of a take-over's detach and attach, and a
// key nothing on screen offers.

func TestTheMenusAttachLineOnAnOpenElsewhereRowTakesItOverAfterAYes(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a:/dev/pts/3")
	notInProject(h)
	rig := newPickerRig(h, "|ccy-a", "|Attach", "|YES")
	exitCodeIs(t, h.run(), 0, h)

	if h.count("tmux -L ccy detach-client -s =ccy-a") != 1 || len(s.attached) != 1 || s.attached[0] != "ccy-a" {
		t.Fatalf("%v", h.ran())
	}

	contains(t, "yes row", rig.shown[2], "Yes, take over 'ccy-a'")
	contains(t, "question", flat(rig.argv[2]), "Take over ccy-a? It is open on /dev/pts/3")
}

func TestATakeOverDetachesTheOtherTerminalBeforeThisOneAttachesAndLeavesItTheOnlyOne(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-c")
	s.clients["ccy-c"] = []string{fmt.Sprintf("/dev/pts/4 %d", h.clock.Unix()-600)}
	notInProject(h)
	newPickerRig(h, "ctrl-t|ccy-c", "|YES")
	exitCodeIs(t, h.run(), 0, h)

	ran := h.ran()
	detach := slices.IndexFunc(ran, func(c string) bool { return strings.Contains(c, "detach-client -s =ccy-c") })
	attach := slices.IndexFunc(ran, func(c string) bool { return strings.Contains(c, "attach-session") })

	if detach < 0 || attach < 0 || detach > attach {
		t.Fatalf("want the detach (at %d) before the attach (at %d): %v", detach, attach, ran)
	}

	if len(s.clients["ccy-c"]) != 0 {
		t.Fatalf("the other terminal is still on the session: %v", s.clients["ccy-c"])
	}
}

func TestAKeyNothingOnScreenOffersDoesNothingAndUsesATry(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a:/dev/pts/3")
	notInProject(h)
	rig := newPickerRig(h, "ctrl-q|ccy-a", "ctrl-q|ccy-a", "ctrl-q|ccy-a")
	exitCodeIs(t, h.run(), 1, h)

	contains(t, "unoffered", h.stderr(), "does nothing here", "Nothing attached after 3 tries. Nothing changed.")

	if rig.n != 3 || s.did("detach-client") != 0 || len(s.attached) != 0 {
		t.Fatalf("picks %d, ran %v", rig.n, h.ran())
	}
}
