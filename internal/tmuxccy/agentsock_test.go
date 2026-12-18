package tmuxccy

import (
	"net"
	"os"
	"path/filepath"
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

	t.Cleanup(func() { l.Close() })

	return path
}

func shortTemp(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("", "ccyagent")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { os.RemoveAll(dir) })

	return dir
}

func envOf(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

// The agent a session was given wins over any the runtime directory holds.
func TestTheAgentSocketOfTheEnvironmentWinsOverTheRuntimeDirectorys(t *testing.T) {
	given := listen(t, filepath.Join(shortTemp(t), "given.sock"))
	runtime := shortTemp(t)
	listen(t, filepath.Join(runtime, "ssh-agent.socket"))

	got := AgentSocket(envOf(map[string]string{AgentSocketEnv: given, "XDG_RUNTIME_DIR": runtime}))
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
	if got := AgentSocket(envOf(vars)); got != "" {
		t.Fatalf("got %q, want none", got)
	}

	want := listen(t, filepath.Join(runtime, "gcr", "ssh"))
	if got := AgentSocket(envOf(vars)); got != want {
		t.Fatalf("got %q, want the next candidate %q", got, want)
	}
}

// With no runtime directory and no socket in the environment there is nothing to look in.
func TestNoAgentSocketWhereNothingNamesOne(t *testing.T) {
	if got := AgentSocket(envOf(nil)); got != "" {
		t.Fatalf("got %q, want none", got)
	}
}
