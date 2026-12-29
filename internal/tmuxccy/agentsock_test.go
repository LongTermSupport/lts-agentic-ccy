package tmuxccy

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

func listen(t *testing.T, path string) string {
	t.Helper()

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

func shortTemp(t *testing.T) string {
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

func envOf(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func socketOf(t *testing.T, vars map[string]string) string {
	t.Helper()

	got, err := AgentSocket(t.Context(), envOf(vars))
	if err != nil {
		t.Fatal(err)
	}

	return got
}

// The agent a session was given wins over any the runtime directory holds.
func TestTheAgentSocketOfTheEnvironmentWinsOverTheRuntimeDirectorys(t *testing.T) {
	given := listen(t, filepath.Join(shortTemp(t), "given.sock"))
	runtime := shortTemp(t)
	listen(t, filepath.Join(runtime, "ssh-agent.socket"))

	got := socketOf(t, map[string]string{AgentSocketEnv: given, "XDG_RUNTIME_DIR": runtime})
	if got != given {
		t.Fatalf("got %q, want the given %q", got, given)
	}
}

// A file that is not a socket is not an agent: a stale path in the environment or a plain file
// where the agent should be is passed over for the next place, and with nothing left there is none.
func TestAPathThatIsNotASocketIsNotAnAgent(t *testing.T) {
	runtime := shortTemp(t)
	plain := filepath.Join(runtime, "ssh-agent.socket")

	if err := os.WriteFile(plain, []byte("not a socket"), 0o600); err != nil {
		t.Fatal(err)
	}

	vars := map[string]string{AgentSocketEnv: filepath.Join(runtime, "gone.sock"), "XDG_RUNTIME_DIR": runtime}
	if got := socketOf(t, vars); got != "" {
		t.Fatalf("got %q, want none", got)
	}

	want := listen(t, filepath.Join(runtime, "gcr", "ssh"))
	if got := socketOf(t, vars); got != want {
		t.Fatalf("got %q, want the next candidate %q", got, want)
	}
}

// A socket left behind by an agent that is gone is still a socket to look at; nothing listens
// on it, so it is passed over for the next place.
func TestASocketNothingListensOnIsPassedOver(t *testing.T) {
	stale := filepath.Join(shortTemp(t), "stale.sock")

	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: stale, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}

	l.SetUnlinkOnClose(false)

	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	runtime := shortTemp(t)
	want := listen(t, filepath.Join(runtime, "ssh-agent.socket"))

	got := socketOf(t, map[string]string{AgentSocketEnv: stale, "XDG_RUNTIME_DIR": runtime})
	if got != want {
		t.Fatalf("got %q, want the next candidate %q", got, want)
	}
}

// A socket that takes no stream connection is passed over too, and named: here it is a datagram
// socket, which refuses one for a reason other than having no listener.
func TestASocketThatCannotBeConnectedToIsPassedOverAndNamed(t *testing.T) {
	odd := filepath.Join(shortTemp(t), "odd.sock")

	l, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: odd, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	})

	runtime := shortTemp(t)
	vars := map[string]string{AgentSocketEnv: odd, "XDG_RUNTIME_DIR": runtime}

	for _, want := range []string{"", filepath.Join(runtime, "ssh-agent.socket")} {
		if want != "" {
			listen(t, want)
		}

		got, err := AgentSocket(t.Context(), envOf(vars))
		if got != want || err == nil || !strings.Contains(err.Error(), odd) {
			t.Fatalf("got %q, %v; want %q and an error naming %s", got, err, want, odd)
		}
	}
}

// What ssh-add -l did decides what is said, and nothing it listed is part of it.
func TestWhatTheAgentAnsweredDecidesWhatIsSaid(t *testing.T) {
	const listed = "256 SHA256:0000 someone@somewhere (ED25519)"

	// The fake runner makes the ExitError of a non-zero exit itself.
	for _, c := range []struct {
		name string
		exit int
		err  error
		says string
	}{
		{"holds keys", 0, nil, ""},
		{"holds none", 1, nil, "holds no keys"},
		{"does not answer", 2, nil, "does not answer (ssh-add -l exited 2)"},
		{"cannot be run", 0, errors.New("executable file not found"), "could not be asked"},
		{"ended by a signal", 0, &execx.ExitError{Name: "ssh-add", Code: -1, Signal: syscall.SIGKILL}, "could not be asked"},
	} {
		t.Run(c.name, func(t *testing.T) {
			fake := &execx.Fake{}
			fake.OnFunc([]string{"ssh-add", "-l"}, func(execx.Cmd) (execx.Result, error) {
				return execx.Result{ExitCode: c.exit, Stdout: []byte(listed)}, c.err
			})

			err := AgentKeys(t.Context(), fake, "/run/agent.sock")

			switch {
			case c.says == "":
				if err != nil {
					t.Fatalf("an agent with keys needs no word: %v", err)
				}
			case err == nil || !strings.Contains(err.Error(), c.says):
				t.Fatalf("got %v, want %q", err, c.says)
			case strings.Contains(err.Error(), "someone@somewhere"):
				t.Fatalf("the listing is in the error: %v", err)
			}
		})
	}
}

// codeOnly is a Runner that gives an exit code with no error, which the fake runner never does.
type codeOnly int

func (c codeOnly) Run(context.Context, execx.Cmd) (execx.Result, error) {
	return execx.Result{ExitCode: int(c)}, nil
}

// A non-zero code is never read as an agent with keys, whether or not an error comes with it.
func TestANonZeroCodeWithoutAnErrorIsNotSuccess(t *testing.T) {
	err := AgentKeys(t.Context(), codeOnly(2), "/run/agent.sock")
	if err == nil || !strings.Contains(err.Error(), "does not answer") {
		t.Fatalf("got %v, want %q", err, "does not answer")
	}
}

// What is said of a host seat's agent, and whether it ends by saying what that costs the seat: it
// does when the seat has no socket or its agent holds no key, not when a later place has both.
func TestWhatIsSaidOfAHostSeatsAgent(t *testing.T) {
	odd := filepath.Join(shortTemp(t), "odd.sock")

	l, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: odd, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	})

	runtime := shortTemp(t)
	agent := listen(t, filepath.Join(runtime, "ssh-agent.socket"))

	for _, c := range []struct {
		name  string
		vars  map[string]string
		exit  int
		sock  string
		says  []string
		costs bool
	}{
		{"no socket at all", nil, 0, "", []string{"no SSH agent socket"}, true},
		{"an agent with keys", map[string]string{"XDG_RUNTIME_DIR": runtime}, 0, agent, nil, false},
		{
			"one passed over, a later one with keys",
			map[string]string{AgentSocketEnv: odd, "XDG_RUNTIME_DIR": runtime},
			0, agent,
			[]string{odd},
			false,
		},
		{"an agent with none", map[string]string{"XDG_RUNTIME_DIR": runtime}, 1, agent, []string{"holds no keys"}, true},
		{"only one passed over", map[string]string{AgentSocketEnv: odd}, 0, "", []string{odd}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			fake := &execx.Fake{}
			fake.On([]string{"ssh-add", "-l"}, execx.Result{ExitCode: c.exit})

			sock, note := HostAgent(t.Context(), fake, envOf(c.vars))
			if sock != c.sock {
				t.Fatalf("got the socket %q, want %q", sock, c.sock)
			}

			noteSays(t, note, c.says, c.costs)
		})
	}
}

// noteSays holds a note to its words: none where nothing is wanted, and the closing words of what
// it costs the seat only where costs is set.
func noteSays(t *testing.T, note string, says []string, costs bool) {
	t.Helper()

	const cost = "so git over ssh in this seat may find only plain default keys"

	if len(says) == 0 && note != "" {
		t.Fatalf("nothing is to be said: %q", note)
	}

	for _, want := range says {
		if !strings.Contains(note, want) {
			t.Fatalf("the note %q does not say %q", note, want)
		}
	}

	if strings.HasSuffix(note, cost) != costs {
		t.Fatalf("the note %q ends with the cost: want %v", note, costs)
	}
}

// With no runtime directory and no socket in the environment there is nothing to look in.
func TestNoAgentSocketWhereNothingNamesOne(t *testing.T) {
	if got := socketOf(t, nil); got != "" {
		t.Fatalf("got %q, want none", got)
	}
}

// A path that cannot be looked at is an error naming it, not a path that is absent: here the
// runtime directory is a file, so nothing under it can be read.
func TestAPathThatCannotBeLookedAtIsAnErrorNamingIt(t *testing.T) {
	file := filepath.Join(shortTemp(t), "runtime")

	if err := os.WriteFile(file, []byte("a file"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := AgentSocket(t.Context(), envOf(map[string]string{"XDG_RUNTIME_DIR": file}))
	if err == nil || !strings.Contains(err.Error(), filepath.Join(file, "ssh-agent.socket")) {
		t.Fatalf("got %v, want an error naming %s", err, filepath.Join(file, "ssh-agent.socket"))
	}
}
