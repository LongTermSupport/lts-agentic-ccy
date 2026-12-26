package tmuxccy_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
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

// awaitHeldLine waits for the session's pane to show the wrapper's last line.
func awaitHeldLine(ctx context.Context, t *testing.T, tm *tmuxccy.Tmux, name string) {
	t.Helper()
	var shown string
	for polling := testbound.Polling(); polling(); {
		var err error
		if shown, err = tm.CapturePane(ctx, name, false); err == nil && strings.Contains(shown, screen.EndedText) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%s never showed the held line: %q", name, shown)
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

	awaitHeldLine(ctx, t, tm, "ccy-live")
	for _, name := range held {
		awaitHeldLine(ctx, t, tm, name)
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
}
