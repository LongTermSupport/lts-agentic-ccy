package sessions

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
)

// listenAt makes a live unix socket at dir/name, as an ssh-agent's, and removes it at the end.
// The directory is short so the path fits a socket address.
func listenAt(t *testing.T, dir, name string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}

	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	})

	return path
}

func shortDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("", "ccyagent")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})

	return dir
}

// A host seat restored after a reboot is started by a session that may have no agent of its own
// (lts-agentic-ccy#226): the restore gives the seat the agent socket it was given, so git over ssh
// reaches the user's keys.
func TestARestoredHostSeatCarriesTheAgentSocketItWasGiven(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)

	sock := listenAt(t, shortDir(t), "agent.sock")
	h.env["SSH_AUTH_SOCK"] = sock

	a := realDir(t, h, "a")
	record(t, h, registry.Record{Name: "cc-a", Dir: a, Launcher: "/launch/cc", Prefix: "cc", Restore: true, Args: []string{"--bus"}})
	exitCodeIs(t, h.run("restore"), 0, h)

	calls := startedSessions(h)
	if len(calls) != 1 {
		t.Fatalf("one session started: %v", h.ran())
	}

	contains(t, "cc-a", strings.Join(calls[0].Args, " "), " ccy-tmux env CCY_SESSION_RESTORE=1 SSH_AUTH_SOCK="+sock+" /launch/cc ")
}

// With no socket in the restore's own environment, the user's agent is where the user manager
// puts it: under the runtime directory.
func TestARestoredHostSeatFindsTheUsersAgentUnderTheRuntimeDirectory(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)

	runtime := shortDir(t)
	sock := listenAt(t, runtime, "ssh-agent.socket")
	h.env["XDG_RUNTIME_DIR"] = runtime
	delete(h.env, "SSH_AUTH_SOCK")

	a := realDir(t, h, "a")
	record(t, h, registry.Record{Name: "cc-a", Dir: a, Launcher: "/launch/cc", Prefix: "cc", Restore: true, Args: []string{"--bus"}})
	exitCodeIs(t, h.run("restore"), 0, h)

	calls := startedSessions(h)
	if len(calls) != 1 {
		t.Fatalf("one session started: %v", h.ran())
	}

	contains(t, "cc-a", strings.Join(calls[0].Args, " "), " ccy-tmux env CCY_SESSION_RESTORE=1 SSH_AUTH_SOCK="+sock+" /launch/cc ")
}

// A host with no agent but plain default keys restores today and must keep restoring: the seat
// starts, and the restore says the cause, so a git failure with publickey is not a mystery.
func TestARestoredHostSeatWithNoAgentStartsAndSaysWhy(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)

	delete(h.env, "SSH_AUTH_SOCK")
	h.env["XDG_RUNTIME_DIR"] = shortDir(t)

	a := realDir(t, h, "a")
	record(t, h, registry.Record{Name: "cc-a", Dir: a, Launcher: "/launch/cc", Prefix: "cc", Restore: true, Args: []string{"--bus"}})
	exitCodeIs(t, h.run("restore"), 0, h)

	calls := startedSessions(h)
	if len(calls) != 1 {
		t.Fatalf("the seat starts without an agent: %v", h.ran())
	}

	if strings.Contains(strings.Join(calls[0].Args, " "), "SSH_AUTH_SOCK=") {
		t.Fatalf("no socket exists to carry: %v", calls[0].Args)
	}

	contains(t, "progress", h.stderr(), "cc-a", "no SSH agent socket")
}

// A ccy session is a container: it takes the agent only when asked (--ssh-agent), so the restore
// never adds one to it.
func TestARestoredCcySessionIsNeverGivenAnAgentSocket(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)

	h.env["SSH_AUTH_SOCK"] = listenAt(t, shortDir(t), "agent.sock")

	b := realDir(t, h, "b")
	record(t, h, registry.Record{Name: "ccy-b", Dir: b, Launcher: "/launch/ccy", Prefix: "ccy", Restore: true, Compose: "started", Args: []string{"--resume", "0a1b-old"}})
	exitCodeIs(t, h.run("restore"), 0, h)

	calls := startedSessions(h)
	if len(calls) != 1 {
		t.Fatalf("one session started: %v", h.ran())
	}

	if strings.Contains(strings.Join(calls[0].Args, " "), "SSH_AUTH_SOCK=") {
		t.Fatalf("a ccy session is not given the socket: %v", calls[0].Args)
	}
}
