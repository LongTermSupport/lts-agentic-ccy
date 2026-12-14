package screenwatch

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// FeedAll is the failed-delivery feed of every team the host's seats sit on: one feed per team,
// built when the team first shows among the seats and kept, since a feed remembers what it has
// already reported.
type FeedAll struct {
	Seats Seats
	// New builds the feed of one team.
	New   func(team string) FailureSource
	feeds map[string]FailureSource
}

// Poll reads each team's feed and merges what they say. A team whose feed fails is reported, and
// the others are still read.
func (f *FeedAll) Poll(ctx context.Context, now time.Time) (Polled, error) {
	seats, err := f.Seats.Seats(ctx)
	if err != nil {
		return Polled{}, fmt.Errorf("the teams of the failed-delivery feed could not be found: %w", err)
	}

	if f.feeds == nil {
		f.feeds = map[string]FailureSource{}
	}

	var merged Polled

	var errs []error

	done := map[string]bool{}

	for _, seat := range seats {
		if seat.Team == "" || done[seat.Team] {
			continue
		}

		done[seat.Team] = true

		feed, built := f.feeds[seat.Team]
		if !built {
			feed = f.New(seat.Team)
			f.feeds[seat.Team] = feed
		}

		polled, err := feed.Poll(ctx, now)
		if err != nil {
			errs = append(errs, fmt.Errorf("team %s: %w", seat.Team, err))

			continue
		}

		merged.Failures = append(merged.Failures, polled.Failures...)
		merged.Unmapped = append(merged.Unmapped, polled.Unmapped...)
		merged.Partial = merged.Partial || polled.Partial
		merged.Rejected += polled.Rejected
	}

	return merged, errors.Join(errs...)
}
