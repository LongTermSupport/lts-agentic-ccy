package tokenfailover

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
)

// A session held at a failed start is not running: nothing of it is ended or moved, and its
// record goes to a token with room for the restore that starts it.
func TestAHeldSessionIsNotMoved(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.setUsage(map[string]float64{"alpha": 100})
	r.held["ccy-a"] = true
	delete(r.containers, "ccy-session=ccy-a")

	res := r.run()
	if len(r.killed) != 0 || len(r.restores) != 0 {
		t.Fatalf("killed %v, restores %v: %+v", r.killed, r.restores, res)
	}

	line := res.line("ccy-a")
	if !strings.HasPrefix(line, "ccy-a RETARGETED ") || !strings.Contains(line, "only its pane is held") {
		t.Fatalf("got %+v", res)
	}

	if got := r.tokenOf("ccy-a"); got != "beta" {
		t.Fatalf("its record names %s: %+v", got, res)
	}
}

// A held session with the copy of an unfinished move is put back as any stopped one is.
func TestAHeldSessionWithAKeptCopyHasItsRecordPutBack(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")

	raw, err := r.store.Raw("ccy-a")
	r.must(err)
	r.must(r.stateDir().ensure())
	r.must(r.stateDir().keepMoved("ccy-a", raw))
	r.held["ccy-a"] = true

	res := r.run()
	if !strings.Contains(res.line("ccy-a"), "its record is put back") || len(r.killed) != 0 {
		t.Fatalf("killed %v: %+v", r.killed, res)
	}
}

// The restore a move starts would start a held session too, so the move says so and is not made.
func TestAMoveCountsAHeldSessionTheRestoreWouldStart(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.must(r.store.Write(registry.Record{
		Name: "ccy-b", Dir: dirB, Launcher: "claude-yolo", Prefix: "ccy", Restore: true,
		FreshIfNoConversation: true, Args: []string{"--token", "alpha"},
	}))
	r.tmux["ccy-b"] = "1:" + dirB
	r.held["ccy-b"] = true

	res := r.run()
	if !strings.Contains(res.line("ccy-a"), "the restore would also start ccy-b") || len(r.killed) != 0 {
		t.Fatalf("killed %v: %+v", r.killed, res)
	}
}

// A moved session that comes back only as a held pane is not back.
func TestAMoveIsNotConfirmedByAHeldPane(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.onRestore = func() {
		r.restoreOnto("beta")
		r.held["ccy-a"] = true
	}

	res := r.run()
	if !strings.Contains(res.line("ccy-a"), "was not back on beta") {
		t.Fatalf("got %+v", res)
	}
}

// A held pane with no process does not hold its directory against another session's move.
func TestAHeldSessionDoesNotHoldItsDirectory(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.snapshot(dirA, 100)
	r.tmux["ccy-x"] = "1:" + dirA
	r.held["ccy-x"] = true
	r.onRestore = func() { r.restoreOnto("beta") }

	res := r.run()
	if !strings.HasPrefix(res.line("ccy-a"), "ccy-a MOVED ") {
		t.Fatalf("got %+v", res)
	}
}

// A lost record is declared again from its held pane.
func TestAHeldPaneWithNoRecordIsStillDeclaredAgain(t *testing.T) {
	r := newRig(t)
	r.seat("ccy-a", dirA, "alpha", "beta")
	r.declare(map[string]string{"ccy-a": dirA})
	r.must(os.Remove(filepath.Join(r.base, "sessions", "ccy-a")))
	r.panes["ccy-a"] = heldPane
	r.held["ccy-a"] = true
	delete(r.containers, "ccy-session=ccy-a")

	res := r.run("--dry-run")
	if !strings.HasPrefix(res.line("ccy-a"), "ccy-a WOULD-RECREATE ") {
		t.Fatalf("got %+v", res)
	}
}
