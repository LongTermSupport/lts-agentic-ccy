package screenwatch

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
)

type fakeBorn struct {
	born []tmuxccy.Born
	err  error
}

func (f fakeBorn) Born(context.Context) ([]tmuxccy.Born, error) { return f.born, f.err }

type fakePlacer struct {
	places map[string][]Placement
	errs   map[string]error
}

func (f fakePlacer) Place(_ context.Context, session string) ([]Placement, error) {
	if err := f.errs[session]; err != nil {
		return nil, err
	}
	return f.places[session], nil
}

func TestEachTeamOfASessionIsASeatWithItsTeamHandleAndStart(t *testing.T) {
	var said []string
	seats := NewTmuxSeats(fakeBorn{born: []tmuxccy.Born{
		{Name: "ccy-a", Created: "1797249000"},
		{Name: "plain", Created: "1797249001"},
	}}, fakePlacer{places: map[string][]Placement{"ccy-a": {
		{Team: "team-a", Handle: "worker.7+host.podman"},
		{Team: "team-b", Handle: "worker.2+host.podman"},
	}}}, func(s string) { said = append(said, s) })
	got, err := seats.Seats(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	started := time.Unix(1797249000, 0).UTC()
	want := []Seat{
		{Name: "ccy-a@team-a", Session: "ccy-a", Team: "team-a", ID: "worker.7+host.podman", StartedAt: started},
		{Name: "ccy-a@team-b", Session: "ccy-a", Team: "team-b", ID: "worker.2+host.podman", StartedAt: started},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %+v, want %+v: one seat per team, and a session on no team is not watched", got, want)
	}
	if len(said) != 0 {
		t.Fatalf("a session on no team is not worth a warning each cycle: %q", said)
	}
}

func TestASessionNeverReadWhosePlacementFailsIsSaidAndTheRestAreStillWatched(t *testing.T) {
	var said []string
	seats := NewTmuxSeats(fakeBorn{born: []tmuxccy.Born{
		{Name: "ccy-a", Created: "1797249000"},
		{Name: "ccy-b", Created: "1797249000"},
	}}, fakePlacer{
		places: map[string][]Placement{"ccy-b": {{Team: "team-a", Handle: "worker.8+host.podman"}}},
		errs:   map[string]error{"ccy-a": errors.New("desired.json unreadable")},
	}, func(s string) { said = append(said, s) })
	got, err := seats.Seats(context.Background())
	if err != nil || len(got) != 1 || got[0].Session != "ccy-b" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if len(said) != 1 || !strings.Contains(said[0], "ccy-a") || !strings.Contains(said[0], "desired.json unreadable") {
		t.Fatalf("said %q: the session left out must be named with the reason", said)
	}
}

func TestAPlacementThatFailsOnceKeepsTheSeatsItHadSoItIsNotTakenForGone(t *testing.T) {
	var said []string
	placer := &flakyPlacer{place: Placement{Team: "team-a", Handle: "worker.7+host.podman"}}
	seats := NewTmuxSeats(fakeBorn{born: []tmuxccy.Born{{Name: "ccy-a", Created: "1797249000"}}}, placer, func(s string) { said = append(said, s) })
	clock := t0
	seats.Now = func() time.Time { return clock }
	if got, err := seats.Seats(context.Background()); err != nil || len(got) != 1 {
		t.Fatalf("first read: %+v, %v", got, err)
	}
	placer.fail = true
	for range 3 {
		clock = clock.Add(placeEvery)
		got, err := seats.Seats(context.Background())
		if err != nil || len(got) != 1 || got[0].ID != "worker.7+host.podman" {
			t.Fatalf("a read that failed dropped the seat: %+v, %v", got, err)
		}
	}
	if len(said) != 3 {
		t.Fatalf("said %q, want each failure said", said)
	}
}

type flakyPlacer struct {
	place Placement
	fail  bool
}

func (f *flakyPlacer) Place(context.Context, string) ([]Placement, error) {
	if f.fail {
		return nil, errors.New("caught mid-rewrite")
	}
	return []Placement{f.place}, nil
}

func TestASessionWithAStartThatIsNotATimeIsSaidAndLeftOut(t *testing.T) {
	var said []string
	seats := NewTmuxSeats(fakeBorn{born: []tmuxccy.Born{{Name: "ccy-a", Created: "soon"}}},
		fakePlacer{places: map[string][]Placement{"ccy-a": {{Team: "t", Handle: "h"}}}}, func(s string) { said = append(said, s) })
	got, err := seats.Seats(context.Background())
	if err != nil || len(got) != 0 || len(said) != 1 {
		t.Fatalf("got %+v, %v, said %q: no start means no start-up grace, so the seat is not watched blind", got, err, said)
	}
}

type countingPlacer struct{ calls int }

func (c *countingPlacer) Place(context.Context, string) ([]Placement, error) {
	c.calls++

	return []Placement{{Team: "team-a", Handle: "worker.7+host.podman"}}, nil
}

func TestAPlacementIsReadOncePerWindowNotOnEveryCycle(t *testing.T) {
	placer := &countingPlacer{}
	clock := t0
	seats := NewTmuxSeats(fakeBorn{born: []tmuxccy.Born{{Name: "ccy-a", Created: "1797249000"}}}, placer, func(string) {})
	seats.Now = func() time.Time { return clock }

	for range 3 {
		if got, err := seats.Seats(context.Background()); err != nil || len(got) != 1 {
			t.Fatalf("got %+v, %v", got, err)
		}

		clock = clock.Add(20 * time.Second)
	}

	if placer.calls != 1 {
		t.Fatalf("%d placement reads in a minute, want 1: the seat store is opened once per team each time", placer.calls)
	}

	clock = clock.Add(placeEvery)

	if _, err := seats.Seats(context.Background()); err != nil || placer.calls != 2 {
		t.Fatalf("%d placement reads after the window, err %v, want 2: a seat that moved team is found", placer.calls, err)
	}
}

func TestASeatHandleMapsToItsSessionAndAnUnknownOneToNone(t *testing.T) {
	seats := NewTmuxSeats(fakeBorn{born: []tmuxccy.Born{{Name: "ccy-a", Created: "1797249000"}}},
		fakePlacer{places: map[string][]Placement{"ccy-a": {{Team: "team-a", Handle: "worker.7+host.podman"}, {Team: "team-b", Handle: "worker.2+host.podman"}}}}, func(string) {})
	if _, err := seats.Seats(context.Background()); err != nil {
		t.Fatal(err)
	}
	if session, ok := seats.SessionOf("worker.2+host.podman"); !ok || session != "ccy-a" {
		t.Fatalf("SessionOf = %q, %v", session, ok)
	}
	if session, ok := seats.SessionOf("guest.3+host.lxc"); ok || session != "" {
		t.Fatalf("an unknown handle was guessed at: %q", session)
	}
}

func TestAnUnreadableSessionListIsAnError(t *testing.T) {
	seats := NewTmuxSeats(fakeBorn{err: errors.New("no tmux server")}, fakePlacer{}, func(string) {})
	if _, err := seats.Seats(context.Background()); err == nil {
		t.Fatal("a session list that could not be read was taken as no sessions")
	}
}
