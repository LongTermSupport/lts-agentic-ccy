package sessions

import (
	"os"
	"path/filepath"
)

// agentSocketEnv is the variable ssh, and so git over ssh, finds the user's agent by.
const agentSocketEnv = "SSH_AUTH_SOCK"

// agentSocketsUnderRuntime are where the user manager keeps the agent of a login, under the
// runtime directory, in the order they are tried.
var agentSocketsUnderRuntime = []string{"ssh-agent.socket", "gcr/ssh", "keyring/ssh"}

// agentSocket is the user's ssh-agent socket as the restore can find it: the one in its own
// environment, else one under the runtime directory. A restore started by the boot unit has no
// login's environment (lts-agentic-ccy#226). A path that is not a socket is not one; "" is none.
func (a *App) agentSocket() string {
	candidates := []string{a.Getenv(agentSocketEnv)}

	if dir := a.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		for _, name := range agentSocketsUnderRuntime {
			candidates = append(candidates, filepath.Join(dir, name))
		}
	}

	for _, path := range candidates {
		if path == "" {
			continue
		}

		if info, err := os.Stat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
			return path
		}
	}

	return ""
}

// hostAgentEnv is what a restored host seat is launched with so git over ssh reaches the user's
// keys: the agent socket found, as an env word. With none the seat still starts, since a host
// whose keys are plain default files restores today and must keep restoring, and the restore says
// why git may fail with publickey.
func (a *App) hostAgentEnv(name string) []string {
	sock := a.agentSocket()
	if sock == "" {
		a.sayf("note %s: no SSH agent socket in the restore's environment or under the runtime "+
			"directory, so git over ssh in this seat finds only plain default keys\n", name)

		return nil
	}

	return []string{agentSocketEnv + "=" + sock}
}
