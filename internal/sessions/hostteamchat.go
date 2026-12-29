package sessions

import (
	"context"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/discover"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamchatlaunch"
)

// hostTeamchatRefusal is why cc would refuse the host's teamchat for a record that starts seats.
func (a *App) hostTeamchatRefusal(ctx context.Context, rec registry.Record, file string) restorePlan {
	if rec.Prefix != prefixCC || discover.RecordTeams(rec) == "" || !discover.LaunchedWithBus(rec) {
		return restorePlan{}
	}
	if _, err := teamchatlaunch.JudgeHostTeamchat(a.HostTeamchat(ctx)); err != nil {
		return restorePlan{why: whyHostTeamchat, sentence: err.Error() + keptAt(file)}
	}
	return restorePlan{}
}
