package tmuxccy

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// AgentSocketEnv is the variable ssh, and so git over ssh, finds the user's agent by.
const AgentSocketEnv = "SSH_AUTH_SOCK"

// agentAnswerWait bounds what is asked of an agent, so a hung one cannot hold a restore.
const agentAnswerWait = 10 * time.Second

// agentSocketsUnderRuntime are where the user manager keeps the agent of a login, under the
// runtime directory, in the order they are tried.
var agentSocketsUnderRuntime = []string{"ssh-agent.socket", "gcr/ssh", "keyring/ssh"}

// HostAgent is what a restore or a restart gives a host seat so git over ssh reaches the user's
// keys: the agent socket found, "" with none, and what there is to say about it, "" with nothing.
// The seat starts whatever this finds, since a host whose keys are plain default files restores
// today and must keep restoring (lts-agentic-ccy#226).
func HostAgent(ctx context.Context, runner execx.Runner, getenv func(string) string) (sock, note string) {
	sock, err := AgentSocket(ctx, getenv)

	var said []string

	if err != nil {
		said = append(said, strings.ReplaceAll(err.Error(), "\n", "; "))
	}

	var keys error

	switch {
	case sock != "":
		if keys = AgentKeys(ctx, runner, sock); keys != nil {
			said = append(said, keys.Error())
		}
	case err == nil:
		said = append(said, "no SSH agent socket in this environment or under the runtime directory")
	}

	note = strings.Join(said, "; ")
	if sock == "" || keys != nil {
		note += ", so git over ssh in this seat may find only plain default keys"
	}

	return sock, note
}

// AgentSocket is the user's ssh-agent socket as a session started without a login can find it:
// the one in its own environment, else one under the runtime directory. A restore started at boot
// has no login's environment (lts-agentic-ccy#226). A path that is not a socket is not one, nor is
// a socket nothing listens on, and "" is none. A path that could not be looked at or connected to
// is passed over too, and is in the error whether or not a later place has the agent: it is never
// read as absent.
func AgentSocket(ctx context.Context, getenv func(string) string) (string, error) {
	candidates := []string{getenv(AgentSocketEnv)}

	if dir := getenv("XDG_RUNTIME_DIR"); dir != "" {
		for _, name := range agentSocketsUnderRuntime {
			candidates = append(candidates, filepath.Join(dir, name))
		}
	}

	var passed []error

	for _, path := range candidates {
		if path == "" {
			continue
		}

		info, err := os.Stat(path)

		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			passed = append(passed, fmt.Errorf("the ssh agent socket %s could not be looked at: %w", path, err))
			continue
		case info.Mode()&os.ModeSocket == 0:
			continue
		}

		listening, err := listensOn(ctx, path)
		if err != nil {
			passed = append(passed, fmt.Errorf("the ssh agent socket %s could not be connected to: %w", path, err))
			continue
		}

		if listening {
			return path, errors.Join(passed...)
		}
	}

	return "", errors.Join(passed...)
}

func listensOn(ctx context.Context, path string) (bool, error) {
	conn, err := (&net.Dialer{Timeout: agentAnswerWait}).DialContext(ctx, "unix", path)

	switch {
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	}

	return true, conn.Close()
}

// AgentKeys asks the agent at sock for its keys, and is nil when it holds at least one. What the
// agent lists is its owner's, so none of it is part of the error.
func AgentKeys(ctx context.Context, runner execx.Runner, sock string) error {
	ctx, cancel := context.WithTimeout(ctx, agentAnswerWait)
	defer cancel()

	res, err := runner.Run(ctx, execx.Cmd{Name: "ssh-add", Args: []string{"-l"}, Env: []string{AgentSocketEnv + "=" + sock}})

	switch {
	case err == nil && res.ExitCode == 0:
		return nil
	case res.ExitCode == 1:
		return fmt.Errorf("the SSH agent at %s holds no keys", sock)
	// A nil error here is a Runner that gives a non-zero code without one: still not success.
	case err == nil, execx.ExitedNonZero(err):
		return fmt.Errorf("the SSH agent at %s does not answer (ssh-add -l exited %d)", sock, res.ExitCode)
	default:
		return fmt.Errorf("the SSH agent at %s could not be asked for its keys: %w", sock, err)
	}
}
