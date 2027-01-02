package tmuxccy_test

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Ports the cases of scripts/test-ccy-tmux-targets.bash that a fake tmux cannot prove: what a
// real server answers to each target form. The tests need a tmux binary and fail without one,
// as the first real-tmux test of this package does.

// realServer is a Tmux on a private socket and a private TMUX_TMPDIR, so no test touches a user's
// own server, and the server it starts is killed with the test.
func realServer(t *testing.T) *tmuxccy.Tmux {
	t.Helper()

	if _, err := exec.LookPath("tmux"); err != nil {
		t.Fatalf("tmux is required, a real server is what these tests prove against: %v", err)
	}

	// The socket path must fit sockaddr_un's 108 bytes, which t.TempDir's test-named directory
	// does not for these descriptive names.
	short, err := os.MkdirTemp("", "ccy")
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("TMUX_TMPDIR", short)
	t.Setenv("TMUX", "")

	tm := newTmux(execx.OS{})
	tm.Socket = "ccy-targets-test"
	t.Cleanup(func() {
		if _, killErr := tm.Run(context.Background(), "kill-server"); killErr != nil && !strings.Contains(killErr.Error(), "no server running") {
			t.Logf("kill-server: %v", killErr)
		}

		if rmErr := os.RemoveAll(short); rmErr != nil {
			t.Logf("removing %s: %v", short, rmErr)
		}
	})

	return tm
}

func startSession(t *testing.T, tm *tmuxccy.Tmux, name, dir string) {
	t.Helper()

	if _, err := tm.Run(context.Background(), "new-session", "-d", "-s", name, "-c", dir, "-x", "100", "-y", "20", "cat"); err != nil {
		t.Fatal(err)
	}
}

func TestARealServerWithNoSessionsListsNothingAndNamesAnAbsentSessionGone(t *testing.T) {
	tm := realServer(t)
	ctx := context.Background()

	sessions, err := tm.List(ctx)
	if err != nil || len(sessions) != 0 {
		t.Fatalf("no server is an empty list, got %+v, %v", sessions, err)
	}

	if _, err = tm.Clients(ctx, "alpha"); !errors.Is(err, tmuxccy.ErrSessionGone) {
		t.Fatalf("a session on no server is gone, got %v", err)
	}
}

func TestARealServerNamesASessionWithItsDirectoryAndNoTerminalAndTellsAGoneOneApart(t *testing.T) {
	tm := realServer(t)
	ctx := context.Background()
	dir := t.TempDir()
	startSession(t, tm, "alpha", dir)

	sessions, err := tm.List(ctx)
	if err != nil || len(sessions) != 1 || sessions[0] != (tmuxccy.Session{Name: "alpha", Attached: 0, Path: dir}) {
		t.Fatalf("sessions %+v, %v", sessions, err)
	}

	if clients, clientsErr := tm.Clients(ctx, "alpha"); clientsErr != nil || len(clients) != 0 {
		t.Fatalf("no terminal on it: %+v, %v", clients, clientsErr)
	}

	if _, err = tm.Clients(ctx, "beta"); !errors.Is(err, tmuxccy.ErrSessionGone) {
		t.Fatalf("a session the running server does not hold is gone, got %v", err)
	}

	if detached, detachedErr := tm.IsDetached(ctx, "alpha"); detachedErr != nil || !detached {
		t.Fatalf("detached %v, %v", detached, detachedErr)
	}

	if _, err = tm.Run(ctx, "has-session", "-t", "=alpha"); err != nil {
		t.Fatalf("has-session accepts the exact-match session form: %v", err)
	}

	if _, err = tm.Run(ctx, "has-session", "-t", "=beta"); err == nil {
		t.Fatal("has-session refuses a session that is not there")
	}
}

func TestARealServerRefusesTheBarePaneFormInCapturePaneAndSendKeysAndSaysWhy(t *testing.T) {
	tm := realServer(t)
	ctx := context.Background()
	startSession(t, tm, "alpha", t.TempDir())

	for _, args := range [][]string{
		{"capture-pane", "-p", "-t", "=alpha"},
		{"send-keys", "-t", "=alpha", "x"},
	} {
		_, err := tm.Run(ctx, args...)
		if err == nil || !strings.Contains(err.Error(), "can't find pane") {
			t.Fatalf("%s with the bare form: %v", args[0], err)
		}
	}

	if _, err := tm.CapturePane(ctx, "alpha", false); err != nil {
		t.Fatalf("the colon form is accepted: %v", err)
	}
}

// A control-mode client is a real client with no terminal, so the attach, the client list and the
// detach run against the server as they do for a person's terminal.
func TestARealServerCountsAnAttachedClientAndDetachesItByTheSessionTarget(t *testing.T) {
	tm := realServer(t)
	ctx := context.Background()
	startSession(t, tm, "alpha", t.TempDir())

	attach := exec.CommandContext(context.WithoutCancel(t.Context()), "tmux", "-L", tm.Socket, "-C", "attach-session", "-t", "=alpha")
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

	waitForClients(t, tm, "alpha", 1)

	sessions, err := tm.List(ctx)
	if err != nil || len(sessions) != 1 || sessions[0].Attached != 1 {
		t.Fatalf("the session counts its terminal: %+v, %v", sessions, err)
	}

	if detached, detachedErr := tm.IsDetached(ctx, "alpha"); detachedErr != nil || detached {
		t.Fatalf("an attached session is not detached: %v, %v", detached, detachedErr)
	}

	if _, err = tm.Run(ctx, "detach-client", "-s", "=alpha"); err != nil {
		t.Fatalf("detach-client accepts the exact-match session form: %v", err)
	}

	waitForClients(t, tm, "alpha", 0)
}

func waitForClients(t *testing.T, tm *tmuxccy.Tmux, name string, want int) {
	t.Helper()

	var got int

	for polling := testbound.Polling(); polling(); {
		clients, err := tm.Clients(context.Background(), name)
		if err != nil {
			t.Fatal(err)
		}

		if got = len(clients); got == want {
			return
		}

		time.Sleep(50 * time.Millisecond)
	}

	t.Fatalf("%s never reached %d terminal(s), it has %d", name, want, got)
}
