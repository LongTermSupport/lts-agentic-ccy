package sessions

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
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

// The seat's agent is asked for its keys, and what is wrong with it is said; the seat starts
// either way. What the agent lists is its owner's and is never printed.
func TestARestoredHostSeatsAgentIsAskedForItsKeys(t *testing.T) {
	const listed = "256 SHA256:0000 someone@somewhere (ED25519)"

	for _, c := range []struct {
		name string
		exit int
		says string
	}{
		{"holds keys", 0, ""},
		{"holds none", 1, "holds no keys"},
		{"does not answer", 2, "does not answer"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			restoreHost(h)
			h.fake.On([]string{"ssh-add", "-l"}, execx.Result{ExitCode: c.exit, Stdout: []byte(listed + "\n")})
			h.env["SSH_AUTH_SOCK"] = listenAt(t, shortDir(t), "agent.sock")

			a := realDir(t, h, "a")
			record(t, h, registry.Record{Name: "cc-a", Dir: a, Launcher: "/launch/cc", Prefix: "cc", Restore: true, Args: []string{"--bus"}})
			exitCodeIs(t, h.run("restore"), 0, h)

			if calls := startedSessions(h); len(calls) != 1 {
				t.Fatalf("the seat starts whatever its agent holds: %v", h.ran())
			}

			said := h.stderr()
			if strings.Contains(said, "someone@somewhere") || strings.Contains(said, "SHA256:") {
				t.Fatalf("the agent's listing was printed: %q", said)
			}

			if c.says == "" {
				if strings.Contains(said, "SSH agent") {
					t.Fatalf("an agent with keys needs no word: %q", said)
				}

				return
			}

			contains(t, "progress", said, "cc-a", c.says)
		})
	}
}

// A socket that takes no connection does not stop the seat: it starts without it, and the
// restore names the socket.
func TestARestoredHostSeatStartsWhenTheSocketCannotBeConnectedTo(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)

	odd := filepath.Join(shortDir(t), "odd.sock")

	l, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: odd, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	})

	h.env["SSH_AUTH_SOCK"] = odd
	h.env["XDG_RUNTIME_DIR"] = shortDir(t)

	a := realDir(t, h, "a")
	record(t, h, registry.Record{Name: "cc-a", Dir: a, Launcher: "/launch/cc", Prefix: "cc", Restore: true, Args: []string{"--bus"}})
	exitCodeIs(t, h.run("restore"), 0, h)

	calls := startedSessions(h)
	if len(calls) != 1 || strings.Contains(strings.Join(calls[0].Args, " "), "SSH_AUTH_SOCK=") {
		t.Fatalf("the seat starts without the socket: %v", h.ran())
	}

	contains(t, "progress", h.stderr(), "cc-a", "could not be connected to")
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
