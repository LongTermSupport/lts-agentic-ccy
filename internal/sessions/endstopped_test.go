package sessions

import (
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// stoppedHost is a host with one stopped ccy session, ccy-stale: live in tmux, with no container
// and no ccy launcher in its panes, and a restore record of its own.
func stoppedHost(t *testing.T) *harness {
	t.Helper()
	h := staleHost(t)
	h.sessions("ccy-stale 0 " + h.root)
	h.tmuxOut("list-panes", "ccy-stale 200\n")
	h.fake.On([]string{"ps"}, execx.Result{Stdout: []byte("200 1 bash\n")})
	h.tmuxOut("kill-session", "")
	return h
}

// end-stopped ends a session with no container and no launcher, and its record goes with it, as
// ending it from the list does: nothing would ever start it again, and the record would only be
// started again by the next restore.
func TestEndStoppedEndsAStoppedSessionAndItsRecord(t *testing.T) {
	h := stoppedHost(t)
	exitCodeIs(t, h.run("end-stopped"), 0, h)
	if h.stdout() != "ccy-stale ENDED\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
	if h.count("tmux -L ccy kill-session -t =ccy-stale") != 1 {
		t.Fatalf("the session is ended once:\n%s", h.stderr())
	}
	if _, err := os.Stat(recordFile(t, h, "ccy-stale")); !os.IsNotExist(err) {
		t.Fatalf("the record goes with the session: %v", err)
	}
}

// A session holding only a failed start is one of the stopped ones, and this ends it.
func TestEndStoppedEndsAHeldSession(t *testing.T) {
	h := stoppedHost(t)
	h.deadPanes = "ccy-stale 1\n"
	exitCodeIs(t, h.run("end-stopped"), 0, h)
	if h.stdout() != "ccy-stale ENDED\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
}

// A dry run says what would end and ends nothing.
func TestEndStoppedDryRunEndsNothing(t *testing.T) {
	h := stoppedHost(t)
	exitCodeIs(t, h.run("end-stopped", "--dry-run"), 0, h)
	if !strings.Contains(h.stdout(), "would end ccy-stale") {
		t.Fatalf("stdout %q", h.stdout())
	}
	if h.count("kill-session") != 0 {
		t.Fatal("a dry run ends nothing")
	}
	if _, err := os.Stat(recordFile(t, h, "ccy-stale")); err != nil {
		t.Fatalf("the record is kept: %v", err)
	}
}

// A session still at ccy's startup prompts (its launcher runs) and a session that is not a ccy
// session are never ended: only a session with no container and no launcher is stopped.
func TestEndStoppedLeavesAStartingSessionAndACcSession(t *testing.T) {
	h := newHarness(t)
	h.sessions("ccy-starting 0 "+h.root, "cc-a 1 "+h.root)
	h.tmuxOut("list-panes", "ccy-starting 100\ncc-a 300\n")
	h.fake.On([]string{"ps"}, execx.Result{Stdout: []byte("100 1 bash\n110 100 bash /var/local/claude-yolo/claude-yolo.bash\n300 1 bash\n")})
	exitCodeIs(t, h.run("end-stopped"), 0, h)
	if h.stdout() != "no stopped ccy sessions\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
	if h.count("kill-session") != 0 {
		t.Fatal("neither is ended")
	}
}

// A live ccy session with a container is left alone beside a stopped one that is ended.
func TestEndStoppedLeavesASessionWithAContainer(t *testing.T) {
	h := stoppedHost(t)
	h.sessions("ccy-live 0 "+h.root, "ccy-stale 0 "+h.root)
	h.tmuxOut("list-panes", "ccy-live 100\nccy-stale 200\n")
	h.fake.On([]string{"ps"}, execx.Result{Stdout: []byte(
		"100 1 bash\n101 100 podman run --rm -it --name a_yolo_1 claude-yolo:latest\n200 1 bash\n")})
	exitCodeIs(t, h.run("end-stopped"), 0, h)
	if h.stdout() != "ccy-stale ENDED\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
	if h.count("kill-session -t =ccy-live") != 0 {
		t.Fatal("a session with a container is never ended")
	}
}

// Sessions that cannot be matched to their containers end nothing.
func TestEndStoppedWithAnUnreadableProcessTableEndsNothing(t *testing.T) {
	h := stoppedHost(t)
	h.fake.On([]string{"ps"}, execx.Result{ExitCode: 1})
	exitCodeIs(t, h.run("end-stopped"), 1, h)
	if h.count("kill-session") != 0 {
		t.Fatal("nothing is ended")
	}
}

// A session list that cannot be read ends nothing: a session it hid might be running.
func TestEndStoppedWithAnUnreadableListEndsNothing(t *testing.T) {
	h := stoppedHost(t)
	h.tmuxFail("list-sessions", "boom")
	exitCodeIs(t, h.run("end-stopped"), 1, h)
	if h.count("kill-session") != 0 {
		t.Fatal("nothing is ended")
	}
	if _, err := os.Stat(recordFile(t, h, "ccy-stale")); err != nil {
		t.Fatalf("the record is kept: %v", err)
	}
}

// A session that ended since the list was drawn is just as ended, and its record still goes.
func TestEndStoppedTakesASessionThatAlreadyEnded(t *testing.T) {
	h := stoppedHost(t)
	h.tmuxFail("kill-session", "can't find session: ccy-stale")
	exitCodeIs(t, h.run("end-stopped"), 0, h)
	if h.stdout() != "ccy-stale ENDED\n" {
		t.Fatalf("stdout %q", h.stdout())
	}
	if _, err := os.Stat(recordFile(t, h, "ccy-stale")); !os.IsNotExist(err) {
		t.Fatalf("the record goes: %v", err)
	}
}

// Anything but --dry-run is a usage mistake.
func TestEndStoppedRefusesAnArgument(t *testing.T) {
	h := stoppedHost(t)
	exitCodeIs(t, h.run("end-stopped", "ccy-stale"), 64, h)
	if h.count("kill-session") != 0 {
		t.Fatal("nothing is ended")
	}
}
