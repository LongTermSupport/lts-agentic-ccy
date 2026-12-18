package sessions

import "github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"

// hostAgentEnv is what a restored host seat is launched with so git over ssh reaches the user's
// keys: the agent socket found, as an env word. With none the seat still starts, since a host
// whose keys are plain default files restores today and must keep restoring, and the restore says
// why git may fail with publickey.
func (a *App) hostAgentEnv(name string) []string {
	sock := tmuxccy.AgentSocket(a.Getenv)
	if sock == "" {
		a.sayf("note %s: no SSH agent socket in the restore's environment or under the runtime "+
			"directory, so git over ssh in this seat finds only plain default keys\n", name)

		return nil
	}

	return []string{tmuxccy.AgentSocketEnv + "=" + sock}
}
