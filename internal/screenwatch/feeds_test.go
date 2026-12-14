package screenwatch

import (
	"context"
	"errors"
	"testing"
	"time"
)

type teamFeed struct {
	polled Polled
	err    error
	polls  int
}

func (f *teamFeed) Poll(context.Context, time.Time) (Polled, error) {
	f.polls++

	return f.polled, f.err
}

func feedsOver(seats []Seat, feeds map[string]*teamFeed, built *[]string) *FeedAll {
	return &FeedAll{
		Seats: fakeSeats{seats: seats},
		New: func(team string) FailureSource {
			*built = append(*built, team)

			return feeds[team]
		},
	}
}

func TestEveryTeamOfTheHostsSeatsIsPolledOnceAndTheRecordsAreMerged(t *testing.T) {
	feeds := map[string]*teamFeed{
		"team-a": {polled: Polled{Failures: []SeatFailure{{Session: "s1", Item: "i1"}}, Rejected: 1}},
		"team-b": {polled: Polled{Failures: []SeatFailure{{Session: "s2", Item: "i2"}}, Unmapped: []string{"guest.3+h.lxc"}}},
	}

	var built []string

	all := feedsOver([]Seat{{Name: "s1@team-a", Team: "team-a"}, {Name: "s2@team-b", Team: "team-b"}, {Name: "s3@team-a", Team: "team-a"}}, feeds, &built)

	got, err := all.Poll(context.Background(), t0)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Failures) != 2 || got.Rejected != 1 || len(got.Unmapped) != 1 {
		t.Fatalf("merged %+v", got)
	}

	if feeds["team-a"].polls != 1 || feeds["team-b"].polls != 1 {
		t.Fatalf("polls a=%d b=%d, want one each", feeds["team-a"].polls, feeds["team-b"].polls)
	}

	if _, err := all.Poll(context.Background(), t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	if len(built) != 2 {
		t.Fatalf("feeds built %v: a team's feed is built once and kept, for its cursor", built)
	}
}

func TestAFeedThatFailsDoesNotHideTheOthersAndIsReported(t *testing.T) {
	feeds := map[string]*teamFeed{
		"team-a": {err: errors.New("teamchat unreachable")},
		"team-b": {polled: Polled{Failures: []SeatFailure{{Session: "s2", Item: "i2"}}}},
	}

	var built []string

	all := feedsOver([]Seat{{Name: "s1@team-a", Team: "team-a"}, {Name: "s2@team-b", Team: "team-b"}}, feeds, &built)

	got, err := all.Poll(context.Background(), t0)
	if err == nil || len(got.Failures) != 1 {
		t.Fatalf("err %v, polled %+v: the failing team is said and the healthy one still read", err, got)
	}
}

func TestSeatsThatCannotBeListedAreAnErrorAndNoSeatsMeansNothingToPoll(t *testing.T) {
	var built []string

	if _, err := (&FeedAll{Seats: fakeSeats{err: errors.New("no tmux")}, New: func(string) FailureSource { return nil }}).Poll(context.Background(), t0); err == nil {
		t.Fatal("an unreadable seat list was taken as no teams")
	}

	got, err := feedsOver(nil, nil, &built).Poll(context.Background(), t0)
	if err != nil || len(got.Failures) != 0 || len(built) != 0 {
		t.Fatalf("got %+v, %v, built %v", got, err, built)
	}
}
