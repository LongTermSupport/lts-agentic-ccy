package sessions

import "testing"

// A session holding only the dead pane of a failed start runs nothing, so a command that
// protects a running session does not protect it.

func TestAHeldSessionsOldConversationCanBeRetired(t *testing.T) {
	h, dir := renamedHost(t, true)
	h.sessions("ccy-old 0 " + dir)
	h.deadPanes = "ccy-old 1\n"
	exitCodeIs(t, h.run("retire-conversation", dir, "ccy-old"), 0, h)
	if h.stdout() != "ccy-old RETIRED\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
}

func TestAConversationIsKeptWhenWhatIsHeldCannotBeRead(t *testing.T) {
	h, dir := renamedHost(t, true)
	h.sessions("ccy-old 0 " + dir)
	h.deadPanes = "ccy-old maybe\n"
	exitCodeIs(t, h.run("retire-conversation", dir, "ccy-old"), 1, h)
	contains(t, "unreadable", h.stderr(), "could not be read")
	oldKept(t, dir)
}

func TestAHeldSessionDoesNotDeferADeclare(t *testing.T) {
	h := newHarness(t)
	dir := declareHost(h)
	h.sessions("ccy-proj 0 " + dir)
	h.deadPanes = "ccy-proj 1\n"
	exitCodeIs(t, h.run(declare("--fresh-if-no-conversation", dir, "--")...), 0, h)
	if h.stdout() != "ccy-proj DECLARED\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
}
