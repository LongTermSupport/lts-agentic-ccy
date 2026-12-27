package tmuxccy

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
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

// AgentSocket is the user's ssh-agent socket as a session started without a login can find it:
// the one in its own environment, else one under the runtime directory. A restore started at boot
// has no login's environment (lts-agentic-ccy#226). A path that is not a socket is not one, nor is
// a socket nothing listens on, and "" is none. A path that could not be looked at or connected to
// is an error naming it, never read as absent.
func AgentSocket(ctx context.Context, getenv func(string) string) (string, error) {
	candidates := []string{getenv(AgentSocketEnv)}

	if dir := getenv("XDG_RUNTIME_DIR"); dir != "" {
		for _, name := range agentSocketsUnderRuntime {
			candidates = append(candidates, filepath.Join(dir, name))
		}
	}

	for _, path := range candidates {
		if path == "" {
			continue
		}

		info, err := os.Stat(path)

		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return "", fmt.Errorf("the ssh agent socket %s could not be looked at: %w", path, err)
		case info.Mode()&os.ModeSocket == 0:
			continue
		}

		listening, err := listensOn(ctx, path)
		if err != nil {
			return "", fmt.Errorf("the ssh agent socket %s could not be connected to: %w", path, err)
		}

		if listening {
			return path, nil
		}
	}

	return "", nil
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

	var exit *execx.ExitError

	switch {
	case err == nil && res.ExitCode == 0:
		return nil
	case res.ExitCode == 1:
		return fmt.Errorf("the SSH agent at %s holds no keys", sock)
	case err == nil, errors.As(err, &exit):
		return fmt.Errorf("the SSH agent at %s does not answer (ssh-add -l exited %d)", sock, res.ExitCode)
	default:
		return fmt.Errorf("the SSH agent at %s could not be asked for its keys: %w", sock, err)
	}
}
