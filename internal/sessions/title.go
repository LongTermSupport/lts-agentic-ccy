package sessions

import (
	"context"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// titleSeats titles a session's window with its seats' nicknames, so a person scanning a terminal
// sees who it is. A session with none is left alone, and nothing here stops an attach.
func (a *App) titleSeats(ctx context.Context, name string) {
	teams, err := a.Teams.Of(name)
	if err != nil {
		a.sayf("Warning: %v\n", err)
		return
	}
	facts := a.Seats()
	var names []string
	for _, t := range teams {
		fact, err := facts.Of(t.Team, t.Handle)
		if err != nil {
			a.sayf("Warning: %v\n", err)
		}
		if proto.ValidNickname(fact.Nickname) && !slices.Contains(names, fact.Nickname) {
			names = append(names, fact.Nickname)
		}
	}
	if len(names) == 0 {
		return
	}
	if err := a.Tmux.SetTitle(ctx, name, strings.Join(names, ", ")); err != nil {
		a.sayf("Warning: %v\n", err)
	}
}
