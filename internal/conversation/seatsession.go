package conversation

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/discover"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/membership"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// SessionSeats is the list `seats conversation --session <name> --set` sets in checkout for rec:
// the record's own --teams list. The error says why it cannot be set there; a restore's refusal
// asks the same question, so it names the command only where the command is accepted.
func SessionSeats(rec registry.Record, checkout string, getenv func(string) string) (string, error) {
	top, err := CheckoutOf(rec)
	if err != nil {
		return "", fmt.Errorf("the checkout of %s", rec.Name)
	}
	if filepath.Clean(checkout) != filepath.Clean(top) {
		return "", fmt.Errorf("it is of another checkout: it ran in %s, so run this there", rec.Dir)
	}
	if filepath.Clean(rec.Dir) != filepath.Clean(top) {
		return "", fmt.Errorf("it ran in %s, below the checkout's top, and --set sets a cc conversation of the top only", rec.Dir)
	}
	list := discover.RecordTeams(rec)
	seats, err := membership.ParseSeats(list)
	if err != nil {
		return "", fmt.Errorf("its --teams list %q names no seat: %w", list, err)
	}
	if len(seats) == 0 {
		return list, nil
	}
	for _, s := range seats {
		known, err := checkoutKnowsTeam(checkout, s.Team, getenv)
		if err != nil {
			return "", err
		}
		if !known {
			return "", fmt.Errorf("this checkout has no seat of %s, in its pool or in a seat record", s.Team)
		}
	}
	return list, nil
}

// checkoutKnowsTeam is whether checkout has a seat of team: one in its pool, or one with a seat
// record.
func checkoutKnowsTeam(checkout, team string, getenv func(string) string) (bool, error) {
	store, err := seatStore(getenv)
	if err != nil {
		return false, fmt.Errorf("team %s has no seat", team)
	}
	id, err := paths.ParseTeamID(team)
	if err != nil {
		return false, fmt.Errorf("the team %s: %w", team, err)
	}
	pooled, err := poolHolds(store, checkout)(id)
	if err != nil || pooled {
		return pooled, err
	}
	entries, err := teamRecordEntries(checkout, team)
	if err != nil {
		return false, fmt.Errorf("team %s has no seat", team)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") && e.Type().IsRegular() {
			return false, nil
		}
	}
	return false, nil
}
