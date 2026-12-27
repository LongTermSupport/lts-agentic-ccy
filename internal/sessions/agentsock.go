package sessions

import (
	"context"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
)

// hostAgentEnv is what a restored host seat is launched with so git over ssh reaches the user's
// keys: the agent socket found, as an env word, with what there is to say about it said.
func (a *App) hostAgentEnv(ctx context.Context, name string) []string {
	sock, note := tmuxccy.HostAgent(ctx, a.Runner, a.Getenv)
	if note != "" {
		a.sayf("note %s: %s\n", name, note)
	}

	if sock == "" {
		return nil
	}

	return []string{tmuxccy.AgentSocketEnv + "=" + sock}
}
