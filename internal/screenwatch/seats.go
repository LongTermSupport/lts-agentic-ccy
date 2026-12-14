package screenwatch

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
)

// Placement is where a session sits in teamchat: its team, and the seat handle teamchat knows it
// by, as an envelope's from: line shows it (<name>.<n>+<host>.<runtime>).
type Placement struct {
	Team   string
	Handle string
}

// Placer says where a session sits. found is false for a session on no team, which has no
// coordinator to tell; an error is a placement that could not be read.
type Placer interface {
	Place(ctx context.Context, session string) (Placement, bool, error)
}

// BornLister is the tmux sessions with the time each was created.
type BornLister interface {
	Born(ctx context.Context) ([]tmuxccy.Born, error)
}

// TmuxSeats are the sessions to watch: the host's tmux sessions that sit on a team. A container
// seat's window is a host session too, so one list holds both.
type TmuxSeats struct {
	born   BornLister
	placer Placer
	warn   func(string)
}

// NewTmuxSeats is the seat source over a tmux and a placer; warn says each session left out.
func NewTmuxSeats(born BornLister, placer Placer, warn func(string)) *TmuxSeats {
	return &TmuxSeats{born: born, placer: placer, warn: warn}
}

// Seats lists the sessions on a team. A session whose placement or start cannot be read is said
// and left out, so one broken session does not blind the watch of the rest; a session list that
// cannot be read is an error.
func (s *TmuxSeats) Seats(ctx context.Context) ([]Seat, error) {
	born, err := s.born.Born(ctx)
	if err != nil {
		return nil, fmt.Errorf("the tmux sessions could not be listed: %w", err)
	}
	var out []Seat
	for _, b := range born {
		place, found, err := s.placer.Place(ctx, b.Name)
		if err != nil {
			s.warn(fmt.Sprintf("session %s is not watched: its team seat could not be read: %v", b.Name, err))
			continue
		}
		if !found {
			continue
		}
		secs, err := strconv.ParseInt(b.Created, 10, 64)
		if err != nil {
			s.warn(fmt.Sprintf("session %s is not watched: its start %q is not a time, so its start-up grace is unknown", b.Name, b.Created))
			continue
		}
		out = append(out, Seat{Name: b.Name, Team: place.Team, ID: place.Handle, StartedAt: time.Unix(secs, 0).UTC()})
	}
	return out, nil
}
