package tmuxccy_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// bashTrampoline is the wrapper a new session's pane runs, as the launcher's library prints it.
func bashTrampoline(t *testing.T, record, name string) string {
	t.Helper()
	lib := filepath.Join(modroot.Dir(t), "files/var/local/claude-yolo/lib/session-registry.bash")
	res, err := execx.OS{}.Run(context.Background(), execx.Cmd{
		Name: "bash",
		Args: []string{"-c", "set -euo pipefail\nsource \"$1\"\nccy_registry_trampoline \"$2\" \"$3\" ccy", "bash", lib, record, name},
		Env:  []string{"CCY_STATE_DIR=" + t.TempDir()},
	})
	if err != nil {
		t.Fatalf("bash: %v\nstderr: %s", err, res.Stderr)
	}
	return string(res.Stdout)
}

// startHeld starts, for each way a launch ends at a held pane, one session under each wrapper,
// and names them.
func startHeld(ctx context.Context, t *testing.T, tm *tmuxccy.Tmux, dir string) []string {
	t.Helper()
	var held []string
	for _, end := range []struct{ kind, status string }{{"failed", "7"}, {"unattended", "88"}} {
		goName, bashName := "ccy-go-"+end.kind, "ccy-bash-"+end.kind
		spec := tmuxccy.StartSpec{
			Name: goName, Dir: dir, RecordPath: filepath.Join(dir, goName), Prefix: "ccy",
			Command: []string{"sh", "-c", "exit " + end.status},
		}
		if err := tm.StartDetached(ctx, spec); err != nil {
			t.Fatal(err)
		}
		if _, err := tm.Run(ctx, "new-session", "-d", "-s", bashName, "-c", dir, "--",
			"bash", "-c", bashTrampoline(t, filepath.Join(dir, bashName), bashName), "ccy-tmux", "sh", "-c", "exit "+end.status); err != nil {
			t.Fatal(err)
		}
		held = append(held, goName, bashName)
	}
	return held
}

// awaitShown waits for the session's pane to show the words.
func awaitShown(ctx context.Context, t *testing.T, tm *tmuxccy.Tmux, name, words string) {
	t.Helper()
	var shown string
	for polling := testbound.Polling(); polling(); {
		var err error
		if shown, err = tm.CapturePane(ctx, name, false); err == nil && strings.Contains(shown, words) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%s never showed %q: %q", name, words, shown)
}

// A wrapper that is not the pane's own process, as one run by a test or a script from a person's
// pane is not, leaves that pane unmarked: marked, the person's session would read as over and a
// restore would close it.
func TestAWrapperRunFromInsideAPaneLeavesItUnmarkedWithRealTmux(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Fatalf("tmux is required, a real server is what this test proves against: %v", err)
	}
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")
	tm := startRig(&execx.Fake{})
	tm.Runner = scopeless{}
	tm.Socket = "ccy-own-pane"
	ctx := context.Background()
	t.Cleanup(func() {
		if _, err := tm.Run(context.Background(), "kill-server"); err != nil && !strings.Contains(err.Error(), "no server running") {
			t.Logf("kill-server: %v", err)
		}
	})
	dir := t.TempDir()
	wrappers := map[string]string{
		"ccy-runs-go":   registry.Trampoline(filepath.Join(dir, "go"), "go", "ccy"),
		"ccy-runs-bash": bashTrampoline(t, filepath.Join(dir, "bash"), "bash"),
	}
	for name, wrapper := range wrappers {
		if _, err := tm.Run(ctx, "new-session", "-d", "-s", name, "-c", dir, "--",
			"sh", "-c", `bash -c "$1" ccy-tmux sh -c 'exit 7' </dev/null; echo the wrapper returned; exec sleep 600`, "sh", wrapper); err != nil {
			t.Fatal(err)
		}
	}
	for name := range wrappers {
		awaitShown(ctx, t, tm, name, "the wrapper returned")
	}

	over, err := tm.DeadSessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for name := range wrappers {
		if over[name] {
			t.Errorf("%s still runs its own command and reads as not running", name)
		}
	}
}

// A launch that is refused leaves its pane held at the wrapper's last line, waiting for Enter: the
// launcher is gone, so the session is not running, whichever wrapper holds it. A pane that only
// shows that line while its command still runs is running (issue 102).
func TestASessionHeldAtAFailedStartIsNotRunningWithRealTmux(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Fatalf("tmux is required, a real server is what this test proves against: %v", err)
	}
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")
	tm := startRig(&execx.Fake{})
	tm.Runner = scopeless{}
	tm.Socket = "ccy-held-pane"
	ctx := context.Background()
	t.Cleanup(func() {
		if _, err := tm.Run(context.Background(), "kill-server"); err != nil && !strings.Contains(err.Error(), "no server running") {
			t.Logf("kill-server: %v", err)
		}
	})
	dir := t.TempDir()

	held := startHeld(ctx, t, tm, dir)
	if _, err := tm.Run(ctx, "new-session", "-d", "-s", "ccy-live", "-c", dir, "--",
		"sh", "-c", "echo '"+screen.EndedText+"'; exec sleep 600"); err != nil {
		t.Fatal(err)
	}

	for _, name := range append(held, "ccy-live") {
		awaitShown(ctx, t, tm, name, screen.EndedText)
	}

	over, err := tm.DeadSessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range held {
		if !over[name] {
			t.Errorf("%s is held at a failed start and reads as running", name)
		}
	}
	if over["ccy-live"] {
		t.Error("ccy-live still runs its command and reads as not running")
	}

	// List answers the same in its own one question.
	sessions, err := tm.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != len(held)+1 {
		t.Errorf("listed %d sessions, want %d", len(sessions), len(held)+1)
	}
	for _, s := range sessions {
		if s.Over != over[s.Name] {
			t.Errorf("List says %q is over: %v", s.Name, s.Over)
		}
	}
}
