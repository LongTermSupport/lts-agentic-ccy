package tmuxccy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// AgentSocketEnv is the variable ssh, and so git over ssh, finds the user's agent by.
const AgentSocketEnv = "SSH_AUTH_SOCK"

// agentSocketsUnderRuntime are where the user manager keeps the agent of a login, under the
// runtime directory, in the order they are tried.
var agentSocketsUnderRuntime = []string{"ssh-agent.socket", "gcr/ssh", "keyring/ssh"}

// AgentSocket is the user's ssh-agent socket as a session started without a login can find it:
// the one in its own environment, else one under the runtime directory. A restore started at boot
// has no login's environment (lts-agentic-ccy#226). A path that is not a socket is not one, and
// "" is none. A path that could not be looked at is an error naming it, never read as absent. The
// socket is looked for, not asked for its keys.
func AgentSocket(getenv func(string) string) (string, error) {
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
		case info.Mode()&os.ModeSocket != 0:
			return path, nil
		}
	}

	return "", nil
}
