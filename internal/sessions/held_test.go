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

// Nothing runs in it to be closed: the restore that follows a re-token closes its pane.
func TestRetokenDoesNotCloseAHeldSessionAsARunningOne(t *testing.T) {
	h := retokenHost(t, "--token", "old")
	h.sessions("cc-proj 0 " + realDir(t, h, "c"))
	h.deadPanes = "cc-proj 1\n"
	exitCodeIs(t, h.run("retoken", "cc-proj", "fresh", "--dry-run"), 0, h)
	lacks(t, "dry run", h.stdout(), "would close")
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
