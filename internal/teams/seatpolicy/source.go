package seatpolicy

import (
	"context"
	"fmt"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/launchpolicy"
	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
)

// noRole is the role of a seat of a team this machine does not declare: it has no floor.
const noRole = "none"

// Source is a launch's policy from the machine: the host_vars declaration (the seats' models, and
// which teams are declared here) and teamchat-admin (the effective floors and roles).
type Source struct {
	Admin       Admin
	Declaration func() (declare.Declaration, error)
}

// Resolve is the one policy of seats' session. A team this machine does not declare (a member
// machine's, or one served elsewhere) has no policy to read, so its seats have no floor and no
// model; a declared team whose policy cannot be read refuses the launch.
func (s Source) Resolve(ctx context.Context, seats []Seat) (launchpolicy.Policy, error) {
	d, err := s.Declaration()
	if err != nil {
		return launchpolicy.Policy{}, fmt.Errorf("read the team declarations for the seats' policy: %w", err)
	}
	here := map[string]declare.Team{}
	for _, t := range d.Teams {
		if t.State == declare.StatePresent {
			here[t.ID.String()] = t
		}
	}
	teams := map[string]Team{}
	models := map[string]map[string]Declared{}
	for _, seat := range seats {
		if _, done := teams[seat.Team]; done {
			continue
		}
		dt, declared := here[seat.Team]
		if !declared {
			teams[seat.Team] = Team{}
			continue
		}
		if teams[seat.Team], err = s.Admin.Team(ctx, seat.Team); err != nil {
			return launchpolicy.Policy{}, fmt.Errorf("team %s: %w", seat.Team, err)
		}
		models[seat.Team] = map[string]Declared{}
		for handle, m := range dt.Models {
			models[seat.Team][handle] = Declared{Model: m.Model.String(), Effort: m.Effort.String()}
		}
	}
	for _, seat := range seats {
		if _, declared := here[seat.Team]; !declared {
			if teams[seat.Team].Roles == nil {
				teams[seat.Team] = Team{Roles: map[string]string{}}
			}
			teams[seat.Team].Roles[seat.Handle] = noRole
		}
	}
	return Resolve(seats, teams, models)
}
