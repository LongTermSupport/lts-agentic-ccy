package sessions

import "github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"

// hostAgentEnv is what a restored host seat is launched with so git over ssh reaches the user's
// keys: the agent socket found, as an env word. With none the seat still starts, since a host
// whose keys are plain default files restores today and must keep restoring, and the restore says
// why git may fail with publickey, or what it could not look at.
func (a *App) hostAgentEnv(name string) []string {
	sock, err := tmuxccy.AgentSocket(a.Getenv)

	switch {
	case err != nil:
		a.sayf("note %s: %v, so git over ssh in this seat finds only plain default keys\n", name, err)

		return nil
	case sock == "":
		a.sayf("note %s: no SSH agent socket in the restore's environment or under the runtime "+
			"directory, so git over ssh in this seat finds only plain default keys\n", name)

		return nil
	}

	return []string{tmuxccy.AgentSocketEnv + "=" + sock}
}
