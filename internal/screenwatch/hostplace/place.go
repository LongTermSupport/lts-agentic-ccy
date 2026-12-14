// Package hostplace says where a host's ccy session sits in teamchat, from the registry and the
// membership the session's launch left: each team, and the seat handle teamchat takes for --seat.
package hostplace

import (
	"context"
	"fmt"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screenwatch"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/hot"
)

// Placer finds a session's places. Record reads the registry record of a session, found false when
// it has none; Running reads the membership its launch left (hot.Lookup.Running in production).
type Placer struct {
	Record  func(session string) (registry.Record, bool, error)
	Running func(rec registry.Record) (hot.Running, error)
}

// Place is the session's team and seat handle for each team it sits on, in the order of its
// desired.json. A session with no record, or whose membership is not a teamchat one or holds no
// seat, is on no team: the agent bus is not what the notice verb serves. Anything that cannot be
// read is an error.
func (p Placer) Place(ctx context.Context, session string) ([]screenwatch.Placement, error) {
	rec, found, err := p.Record(session)
	if err != nil {
		return nil, fmt.Errorf("the record of %s could not be read: %w", session, err)
	}
	if !found {
		return nil, nil
	}
	run, err := p.Running(rec)
	if err != nil {
		return nil, fmt.Errorf("the membership of %s could not be read: %w", session, err)
	}
	if run.Bus != hot.BusV2 {
		return nil, nil
	}
	var places []screenwatch.Placement
	seen := map[string]bool{}
	for _, s := range run.V2.Desired().Seats {
		team := s.Team.String()
		if seen[team] {
			continue
		}
		seen[team] = true
		handle, err := run.V2.Handle(ctx, team)
		if err != nil {
			return nil, fmt.Errorf("the seat handle of %s in team %s could not be read: %w", session, team, err)
		}
		places = append(places, screenwatch.Placement{Team: team, Handle: handle})
	}
	return places, nil
}
