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

// Placer says where a session sits: one placement per team. No placement is a session on no team,
// which has no coordinator to tell; an error is a placement that could not be read.
type Placer interface {
	Place(ctx context.Context, session string) ([]Placement, error)
}

// BornLister is the tmux sessions with the time each was created.
type BornLister interface {
	Born(ctx context.Context) ([]tmuxccy.Born, error)
}

// TmuxSeats are the sessions to watch: the host's tmux sessions that sit on a team, a seat for
// each team of a session so each coordinator hears of it. A container seat's window is a host
// session too, so one list holds both.
type TmuxSeats struct {
	// Now is the clock the placement window is kept by.
	Now    func() time.Time
	born   BornLister
	placer Placer
	warn   func(string)
	known  map[string]placed
}

// placeEvery is how long a session's placement is trusted before it is read again. A read opens
// the seat store once per team, which every 20 s cycle for every session would be a lot of; a seat
// that joined or left a team is found within this window.
const placeEvery = 5 * time.Minute

// placed is what was read of one session: its seats, when, and the tmux start it was read for, so
// a session that restarted under the same name is read again at once.
type placed struct {
	seats   []Seat
	at      time.Time
	created string
}

// NewTmuxSeats is the seat source over a tmux and a placer; warn says each read that failed.
func NewTmuxSeats(born BornLister, placer Placer, warn func(string)) *TmuxSeats {
	return &TmuxSeats{Now: time.Now, born: born, placer: placer, warn: warn, known: map[string]placed{}}
}

// Seats lists the sessions on a team. A session whose placement or start cannot be read is said,
// and keeps the seats it had when last read: a read that failed (a file caught mid-rewrite) is not
// a session that left, and must not look like one to whoever forgets what is absent. A session
// never read has nothing to keep and is left out. A session list that cannot be read is an error.
func (s *TmuxSeats) Seats(ctx context.Context) ([]Seat, error) {
	born, err := s.born.Born(ctx)
	if err != nil {
		return nil, fmt.Errorf("the tmux sessions could not be listed: %w", err)
	}
	var out []Seat
	live := map[string]bool{}
	now := s.Now()
	for _, b := range born {
		live[b.Name] = true
		have, seen := s.known[b.Name]
		if seen && have.created == b.Created && now.Sub(have.at) < placeEvery {
			out = append(out, have.seats...)
			continue
		}
		seats, err := s.read(ctx, b)
		if err != nil {
			s.warn(fmt.Sprintf("session %s: %v", b.Name, err))
			out = append(out, have.seats...)
			continue
		}
		s.known[b.Name] = placed{seats: seats, at: now, created: b.Created}
		out = append(out, seats...)
	}
	for name := range s.known {
		if !live[name] {
			delete(s.known, name)
		}
	}
	return out, nil
}

// SessionOf is the session a seat handle belongs to, from the last listing; false for a handle it
// cannot place, which is never guessed at (an LXC guest's seat is one until its store is on the
// host).
func (s *TmuxSeats) SessionOf(handle string) (string, bool) {
	for session, have := range s.known {
		for _, seat := range have.seats {
			if seat.ID == handle {
				return session, true
			}
		}
	}
	return "", false
}

// read is the seats of one session: none when it is on no team.
func (s *TmuxSeats) read(ctx context.Context, b tmuxccy.Born) ([]Seat, error) {
	places, err := s.placer.Place(ctx, b.Name)
	if err != nil {
		return nil, fmt.Errorf("its team seat could not be read: %w", err)
	}
	if len(places) == 0 {
		return nil, nil
	}
	secs, err := strconv.ParseInt(b.Created, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("its start %q is not a time, so its start-up grace is unknown", b.Created)
	}
	started := time.Unix(secs, 0).UTC()
	seats := make([]Seat, 0, len(places))
	for _, p := range places {
		seats = append(seats, Seat{Name: b.Name + "@" + p.Team, Session: b.Name, Team: p.Team, ID: p.Handle, StartedAt: started})
	}
	return seats, nil
}
