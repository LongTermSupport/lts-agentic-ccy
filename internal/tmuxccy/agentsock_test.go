package tmuxccy

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
