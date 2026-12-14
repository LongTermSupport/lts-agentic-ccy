// Package hostplace says where a host's ccy session sits in teamchat, from the registry and the
// membership the session's launch left: the team, and the seat handle teamchat takes for --seat.
package hostplace

import (
	"context"
	"fmt"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screenwatch"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/hot"
)

// Placer finds a session's place. Record reads the registry record of a session, found false when
// it has none; Running reads the membership its launch left (hot.Lookup.Running in production).
type Placer struct {
	Record  func(session string) (registry.Record, bool, error)
	Running func(rec registry.Record) (hot.Running, error)
}

// Place is the session's team and seat handle. A session with no record, or whose membership is
// not a teamchat one or holds no seat, is on no team (found false): the agent bus is not what the
// notice verb serves. A session on several teams is placed by its first, in the order of its
// desired.json; a notice per team is not built. Anything that cannot be read is an error.
func (p Placer) Place(ctx context.Context, session string) (screenwatch.Placement, bool, error) {
	rec, found, err := p.Record(session)
	if err != nil {
		return screenwatch.Placement{}, false, fmt.Errorf("the record of %s could not be read: %w", session, err)
	}
	if !found {
		return screenwatch.Placement{}, false, nil
	}
	run, err := p.Running(rec)
	if err != nil {
		return screenwatch.Placement{}, false, fmt.Errorf("the membership of %s could not be read: %w", session, err)
	}
	if run.Bus != hot.BusV2 {
		return screenwatch.Placement{}, false, nil
	}
	seats := run.V2.Desired().Seats
	if len(seats) == 0 {
		return screenwatch.Placement{}, false, nil
	}
	team := seats[0].Team.String()
	handle, err := run.V2.Handle(ctx, team)
	if err != nil {
		return screenwatch.Placement{}, false, fmt.Errorf("the seat handle of %s in team %s could not be read: %w", session, team, err)
	}
	return screenwatch.Placement{Team: team, Handle: handle}, true, nil
}
