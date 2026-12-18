package screenwatch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
)

// ErrGone is what a Screens returns for a session that no longer exists: it is skipped, not a
// reading that failed.
var ErrGone = errors.New("the session is gone")

// Seat is one session to watch, from the registry: a container seat's window is a host tmux pane
// like any other, so one list covers both.
type Seat struct {
	// Name is what the watch keys the seat by: the session, and for a session on several teams the
	// session with each team (name@team), so each team's coordinator hears of it once.
	Name string
	// Session is the tmux session to read, when it is not Name.
	Session string
	// Team is the team the seat is in, the group a notice ceiling counts against; ID is the seat's
	// full ID, the name teamchat knows it by.
	Team      string
	ID        string
	StartedAt time.Time
}

// session is the tmux session this seat reads.
func (s Seat) session() string {
	if s.Session != "" {
		return s.Session
	}
	return s.Name
}

// Seats lists the sessions to watch.
type Seats interface {
	Seats(ctx context.Context) ([]Seat, error)
}

// Screens reads a session's pane and the activity of the tmux clients attached to it. Capture
// returns ErrGone for a session that no longer exists; ClientActive returns the zero time when no
// client is attached.
type Screens interface {
	Capture(ctx context.Context, name string) (string, error)
	ClientActive(ctx context.Context, name string) (time.Time, error)
}

// Reading is one seat's sample with what a message about it carries.
type Reading struct {
	Sample Sample
	// Session is the tmux session the sample was read from.
	Session string
	Team    string
	SeatID  string
	Detail  Detail
}

// Take reads every seat once. A pane that cannot be read is a sample that says so, never a skipped
// seat; a registry that cannot be read is an error, because nothing can be judged without it.
func Take(ctx context.Context, seats Seats, screens Screens, now time.Time) ([]Reading, error) {
	list, err := seats.Seats(ctx)
	if err != nil {
		return nil, fmt.Errorf("the sessions to watch could not be listed: %w", err)
	}
	var out []Reading
	for _, seat := range list {
		r, err := read(ctx, screens, seat, now)
		if errors.Is(err, ErrGone) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// read is one seat's reading; an error other than ErrGone is returned inside the sample as
// Readable false and is not an error of the poll.
func read(ctx context.Context, screens Screens, seat Seat, now time.Time) (Reading, error) {
	r := Reading{Session: seat.session(), Team: seat.Team, SeatID: seat.ID, Sample: Sample{Seat: seat.Name, At: now, StartedAt: seat.StartedAt}}
	pane, err := screens.Capture(ctx, seat.session())
	if err != nil {
		if errors.Is(err, ErrGone) {
			return r, err
		}
		return r, nil
	}
	r.Sample.Readable = true
	r.Sample.Class = screen.Classify(pane)
	switch screen.ClaudeState(pane) {
	case screen.Busy:
		r.Sample.Busy, r.Sample.BusyLine = true, screen.Progress(pane)
	case screen.Typed:
		sum := sha256.Sum256([]byte(strings.TrimSpace(screen.Plain(screen.InputLine(pane)))))
		r.Sample.Typed, r.Sample.TypedKey = true, hex.EncodeToString(sum[:])
	case screen.Ready, screen.NotDrawn:
	}
	if active, clientErr := screens.ClientActive(ctx, seat.session()); clientErr == nil {
		r.Sample.ClientActiveAt = active
	}
	if r.Sample.Class == screen.UsageLimit {
		r.Detail.Reset = screen.LimitReset(pane)
	}
	return r, nil
}
