package sessions

import (
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/restore"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// endedPane is a pane held on the trampoline's line: the launcher returned with a failure.
var endedPane = "ccy: launch failed: helper missing\n\nccy exited with status 1. " + screen.EndedText + "\n"

// paneOf answers capture-pane with the text, for every session.
func paneOf(h *harness, text string) {
	h.fake.On([]string{"tmux", "-L", "ccy", "capture-pane"}, execx.Result{Stdout: []byte(text)})
}

func entryOf(t *testing.T, h *harness, name string) restore.Entry {
	t.Helper()
	for _, e := range manifestOf(t, h).Entries {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("no manifest entry for %s", name)
	return restore.Entry{}
}

// A restore counted a session as started once its tmux session existed, so a launch that died at
// once (the launcher removed a leftover container, then failed) still printed "1 started, 0 failed"
// (issue 173, fedora-desktop#620).
func TestALaunchThatDiesAtOnceIsAFailureNotAStart(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	paneOf(h, endedPane)
	dir := realDir(t, h, "a")
	record(t, h, registry.Record{Name: "ccy-a", Dir: dir, Launcher: "/launch/ccy", Prefix: "ccy", Restore: true})

	code := h.run("restore")

	exitCodeIs(t, code, 1, h)
	contains(t, "summary", h.stderr(), "ccy session restore: 0 started, 1 failed.\n", "ccy-a")
	if strings.Contains(h.stderr(), "restored ccy-a in") {
		t.Fatalf("a dead launch is reported as restored: %q", h.stderr())
	}
	contains(t, "reason", h.stderr(), "ccy-a died after it was started: its launcher exited",
		"Once the cause is put right: ccy-sessions restore ccy-a\n")
	got := entryOf(t, h, "ccy-a")
	if got.Going != restore.GoingNotStarted || got.Detail != restore.DetailLauncherExited {
		t.Fatalf("the manifest holds %+v, want a not-started entry saying launcher-exited", got)
	}
}

func TestASessionThatIsGoneAfterItsStartIsAFailure(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	h.tmuxFail("capture-pane", "can't find session: ccy-a")
	dir := realDir(t, h, "a")
	record(t, h, registry.Record{Name: "ccy-a", Dir: dir, Launcher: "/launch/ccy", Prefix: "ccy", Restore: true})

	code := h.run("restore")

	exitCodeIs(t, code, 1, h)
	contains(t, "summary", h.stderr(), "ccy session restore: 0 started, 1 failed.\n")
	if got := entryOf(t, h, "ccy-a"); got.Going != restore.GoingNotStarted || got.Detail != whySessionGone {
		t.Fatalf("the manifest holds %+v, want a not-started entry saying %s", got, whySessionGone)
	}
}

// A capture that failed for a reason other than a missing session is not a verdict that the
// launch died: it is a failure of the restore's own look, reported as unconfirmed, and the
// manifest entry is left for verify-restore to judge from the pane.
func TestACaptureThatFailsForAnotherReasonIsUnconfirmedNotDead(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	h.tmuxFail("capture-pane", "server exited unexpectedly")
	dir := realDir(t, h, "a")
	record(t, h, registry.Record{Name: "ccy-a", Dir: dir, Launcher: "/launch/ccy", Prefix: "ccy", Restore: true})

	exitCodeIs(t, h.run("restore"), 1, h)

	contains(t, "unconfirmed", h.stderr(), "ccy-a could not be confirmed", "ccy session restore: 0 started, 1 failed.\n")
	if strings.Contains(h.stderr(), "died") {
		t.Fatalf("an unreadable pane is reported as a death: %q", h.stderr())
	}
	if got := entryOf(t, h, "ccy-a"); got.Going == restore.GoingNotStarted {
		t.Fatalf("the entry is marked not started on no evidence: %+v", got)
	}
}

// A pane held on the unattended-stop line is the verdict restore.Judge gives it, so verify-restore
// and the restore itself agree: its record is kept for the next restore.
func TestAnUnattendedStopIsTheVerdictJudgeGivesIt(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	paneOf(h, "ccy: "+screen.UnattendedWhyText+"\nccy "+screen.UnattendedStopText+" "+screen.EndedText+"\n")
	dir := realDir(t, h, "a")
	record(t, h, registry.Record{Name: "ccy-a", Dir: dir, Launcher: "/launch/ccy", Prefix: "ccy", Restore: true})

	exitCodeIs(t, h.run("restore"), 1, h)

	if got := entryOf(t, h, "ccy-a"); got.Going != restore.GoingNotStarted || got.Detail != restore.DetailUnattendedStop {
		t.Fatalf("the manifest holds %+v, want not-started unattended-stop", got)
	}
}

// One dead launch does not hide the live ones, and the live ones are still counted.
func TestOneDeadLaunchAmongLiveOnesIsCountedOnItsOwn(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	h.fake.OnFunc([]string{"tmux", "-L", "ccy", "capture-pane"}, func(c execx.Cmd) (execx.Result, error) {
		if strings.Contains(c.Line(), "=ccy-b:") {
			return execx.Result{Stdout: []byte(endedPane)}, nil
		}
		return execx.Result{Stdout: []byte("Claude Code\n")}, nil
	})
	a, b := realDir(t, h, "a"), realDir(t, h, "b")
	record(t, h, registry.Record{Name: "ccy-a", Dir: a, Launcher: "/launch/ccy", Prefix: "ccy", Restore: true})
	record(t, h, registry.Record{Name: "ccy-b", Dir: b, Launcher: "/launch/ccy", Prefix: "ccy", Restore: true})

	exitCodeIs(t, h.run("restore"), 1, h)

	contains(t, "summary", h.stderr(), "ccy session restore: 1 started, 1 failed.\n")
	if got := entryOf(t, h, "ccy-a"); got.Going == restore.GoingNotStarted {
		t.Fatalf("the live session is reported not started: %+v", got)
	}
	if got := entryOf(t, h, "ccy-b"); got.Going != restore.GoingNotStarted {
		t.Fatalf("the dead session is not reported: %+v", got)
	}
}

// The wait is one for the whole restore, not one for each session: a boot's user manager waits
// for the restore to return.
func TestTheSettleWaitIsTakenOnceForAllTheSessionsStarted(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	h.env["CCY_SESSIONS_RESTORE_SETTLE_SECONDS"] = "3"
	paneOf(h, "Claude Code\n")
	a, b := realDir(t, h, "a"), realDir(t, h, "b")
	record(t, h, registry.Record{Name: "ccy-a", Dir: a, Launcher: "/launch/ccy", Prefix: "ccy", Restore: true})
	record(t, h, registry.Record{Name: "ccy-b", Dir: b, Launcher: "/launch/ccy", Prefix: "ccy", Restore: true})

	exitCodeIs(t, h.run("restore"), 0, h)

	waits := 0
	for _, p := range h.pauses {
		if p == 3*time.Second {
			waits++
		}
	}
	if waits != 1 {
		t.Fatalf("the settle wait was taken %d times (%v), want once", waits, h.pauses)
	}
}

func TestADryRunOrARestoreThatStartedNothingWaitsForNothingAndLooksAtNoPane(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	h.env["CCY_SESSIONS_RESTORE_SETTLE_SECONDS"] = "3"
	dir := realDir(t, h, "a")
	record(t, h, registry.Record{Name: "ccy-a", Dir: dir, Launcher: "/launch/ccy", Prefix: "ccy", Restore: true})

	exitCodeIs(t, h.run("restore", "--dry-run"), 0, h)

	if len(h.pauses) != 0 || h.count("tmux -L ccy capture-pane") != 0 {
		t.Fatalf("a dry run waited %v and looked at %d panes", h.pauses, h.count("tmux -L ccy capture-pane"))
	}
}
