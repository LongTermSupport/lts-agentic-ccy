package sessions

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen/screentest"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Ports the cases of scripts/test-ccy-tmux-targets.bash that a fake tmux cannot prove for the
// binary itself: the real server's own answers to --list and set-going. Every tmux command runs
// on a real server on a private socket directory; every other command stays a fake. The tests
// need a tmux binary and fail without one.

// realTmuxRunner sends the tmux commands to a real server and every other command to the fake.
type realTmuxRunner struct {
	real  execx.OS
	other *execx.Fake
}

func (r realTmuxRunner) Run(ctx context.Context, c execx.Cmd) (execx.Result, error) {
	if c.Name == "tmux" {
		return r.real.Run(ctx, c)
	}

	return r.other.Run(ctx, c)
}

// onARealServer routes the harness's tmux commands to a real server whose socket directory is short
// enough for sockaddr_un (t.TempDir is not, for these long test names), and ends the server with
// the test.
func onARealServer(t *testing.T, h *harness) {
	t.Helper()

	if _, err := exec.LookPath("tmux"); err != nil {
		t.Fatalf("tmux is required, a real server is what these tests prove against: %v", err)
	}

	short, err := os.MkdirTemp("", "ccy")
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("TMUX_TMPDIR", short)
	t.Setenv("TMUX", "")

	router := realTmuxRunner{real: execx.OS{}, other: h.fake}
	h.app.Runner = router
	h.app.Tmux.Runner = router
	h.app.Probe.Tmux = &tmuxccy.Tmux{Runner: router, Term: h.app.Term}

	t.Cleanup(func() {
		if _, killErr := router.real.Run(context.Background(), execx.Cmd{Name: "tmux", Args: []string{"-L", "ccy", "kill-server"}}); killErr != nil &&
			!strings.Contains(killErr.Error(), "no server running") {
			t.Logf("kill-server: %v", killErr)
		}

		if rmErr := os.RemoveAll(short); rmErr != nil {
			t.Logf("removing %s: %v", short, rmErr)
		}
	})
}

// startPane starts a session whose pane draws screen, then echoes what is typed into it.
func startPane(t *testing.T, h *harness, name, dir, screen string) {
	t.Helper()

	file := filepath.Join(h.root, name+".screen")
	if err := os.WriteFile(file, []byte(screen), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := h.app.Runner.Run(context.Background(), execx.Cmd{Name: "tmux", Args: []string{
		"-L", "ccy", "new-session", "-d", "-s", name, "-c", dir, "-x", "100", "-y", "20", "cat " + file + "; exec cat",
	}})
	if err != nil {
		t.Fatalf("starting %s: %v (%s)", name, err, res.Stderr)
	}
}

// paneText is what the real pane of the session shows, as the binary's own capture reads it.
func paneText(t *testing.T, h *harness, name string) string {
	t.Helper()

	text, err := h.app.Tmux.CapturePane(context.Background(), name, false)
	if err != nil {
		t.Fatal(err)
	}

	return text
}

func TestListReadsTheStateOfASessionFromARealServer(t *testing.T) {
	h := newHarness(t)
	onARealServer(t, h)
	h.fake.On([]string{"ps"}, execx.Result{})
	h.fake.On([]string{"podman", "ps"}, execx.Result{})
	startPane(t, h, "ccy-a", h.root, "")

	if state := listRow(t, h, "ccy-a"); !strings.Contains(state, "detached") {
		t.Fatalf("a session with no terminal reads detached: %q", state)
	}

	attach := exec.CommandContext(context.WithoutCancel(t.Context()), "tmux", "-L", "ccy", "-C", "attach-session", "-t", "=ccy-a")
	attach.Stdout = io.Discard

	hold, err := attach.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}

	if err = attach.Start(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if closeErr := hold.Close(); closeErr != nil {
			t.Logf("closing the client's input: %v", closeErr)
		}

		if killErr := attach.Process.Kill(); killErr != nil && !errors.Is(killErr, os.ErrProcessDone) {
			t.Error(killErr)
		}

		if waitErr := attach.Wait(); waitErr != nil {
			t.Logf("the client ended: %v", waitErr)
		}
	})

	var row string

	for polling := testbound.Polling(); polling(); {
		if row = listRow(t, h, "ccy-a"); strings.Contains(row, "open elsewhere") {
			return
		}

		time.Sleep(50 * time.Millisecond)
	}

	t.Fatalf("a session with a terminal on it never read open elsewhere: %q", row)
}

// listRow runs --list and returns the row of the named session.
func listRow(t *testing.T, h *harness, name string) string {
	t.Helper()

	h.out.Reset()
	h.errOut.Reset()
	exitCodeIs(t, h.run("--list"), 0, h)

	for line := range strings.SplitSeq(h.stdout(), "\n") {
		if strings.HasPrefix(line, name+" ") {
			return line
		}
	}

	t.Fatalf("no row for %s in %q", name, h.stdout())

	return ""
}

func TestSetGoingTypesIntoARealPaneThroughTheExactMatchTargetAndTheTextShows(t *testing.T) {
	h := goingHost(t)
	onARealServer(t, h)

	a := realDir(t, h, "a")
	writeTranscript(t, ccyTranscript(a), 5000)
	writeEntries(t, h, pending("ccy-a", "ccy", a))
	startPane(t, h, "ccy-a", a, promptScreen)

	var screen string

	for polling := testbound.Polling(); polling(); {
		if screen = paneText(t, h, "ccy-a"); strings.Contains(screen, "bypass permissions") {
			break
		}

		time.Sleep(50 * time.Millisecond)
	}

	if !strings.Contains(screen, "bypass permissions") {
		t.Fatalf("the pane never drew its screen: %q", screen)
	}

	exitCodeIs(t, h.run("set-going"), 0, h)

	if text := paneText(t, h, "ccy-a"); !strings.Contains(text, "continue") {
		t.Fatalf("the typed text is on the real screen: %q", text)
	}
}

// verify-restore reads the host through the pane pids the server reports, so the process list
// is scripted around the real pane's own pid.
func TestVerifyRestoreNamesASessionFromTheScreenOfARealPane(t *testing.T) {
	h := newHarness(t)
	h.env["CCY_SESSIONS_POLL_SECONDS"] = "0"
	onARealServer(t, h)
	h.fake.On([]string{"podman", "ps"}, execx.Result{})
	h.fake.On([]string{"systemctl", "is-enabled", "teamchat-lxc-boot.service"}, execx.Result{Stdout: []byte("disabled\n"), ExitCode: 1})

	dir := realDir(t, h, "c")
	writeEntries(t, h, pending("cc-c", "cc", dir))
	startPane(t, h, "cc-c", dir, screentest.Ready)

	var panes []tmuxccy.Pane

	for polling := testbound.Polling(); polling(); {
		var err error
		if panes, err = h.app.Tmux.Panes(context.Background()); err != nil {
			t.Fatal(err)
		}

		if len(panes) == 1 && strings.Contains(paneText(t, h, "cc-c"), "for shortcuts") {
			break
		}

		time.Sleep(50 * time.Millisecond)
	}

	if len(panes) != 1 {
		t.Fatalf("panes %+v", panes)
	}

	h.fake.On([]string{"ps"}, execx.Result{Stdout: []byte(fmt.Sprintf("%d 1 bash -c trampoline\n", panes[0].PID))})

	if report, code := verifyReport(h); code != term.ExitBusy || report != "cc-c SETTING-GOING" {
		t.Fatalf("%d %q (stderr %q)", code, report, h.stderr())
	}
}
