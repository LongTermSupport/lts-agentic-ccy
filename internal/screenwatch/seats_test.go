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
	places map[string]Placement
	errs   map[string]error
}

func (f fakePlacer) Place(_ context.Context, session string) (Placement, bool, error) {
	if err := f.errs[session]; err != nil {
		return Placement{}, false, err
	}
	p, ok := f.places[session]
	return p, ok, nil
}

func TestEachTeamSessionIsASeatWithItsTeamHandleAndStart(t *testing.T) {
	var said []string
	seats := NewTmuxSeats(fakeBorn{born: []tmuxccy.Born{
		{Name: "ccy-a", Created: "1797249000"},
		{Name: "plain", Created: "1797249001"},
	}}, fakePlacer{places: map[string]Placement{"ccy-a": {Team: "team-a", Handle: "worker.7+host.podman"}}}, func(s string) { said = append(said, s) })
	got, err := seats.Seats(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := Seat{Name: "ccy-a", Team: "team-a", ID: "worker.7+host.podman", StartedAt: time.Unix(1797249000, 0).UTC()}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want %+v: a session on no team is not watched, it has no coordinator to tell", got, want)
	}
	if len(said) != 0 {
		t.Fatalf("a session on no team is not worth a warning each cycle: %q", said)
	}
}

func TestASessionWhosePlacementCannotBeReadIsSaidAndTheRestAreStillWatched(t *testing.T) {
	var said []string
	seats := NewTmuxSeats(fakeBorn{born: []tmuxccy.Born{
		{Name: "ccy-a", Created: "1797249000"},
		{Name: "ccy-b", Created: "1797249000"},
	}}, fakePlacer{
		places: map[string]Placement{"ccy-b": {Team: "team-a", Handle: "worker.8+host.podman"}},
		errs:   map[string]error{"ccy-a": errors.New("desired.json unreadable")},
	}, func(s string) { said = append(said, s) })
	got, err := seats.Seats(context.Background())
	if err != nil || len(got) != 1 || got[0].Name != "ccy-b" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if len(said) != 1 || !strings.Contains(said[0], "ccy-a") || !strings.Contains(said[0], "desired.json unreadable") {
		t.Fatalf("said %q: the session left out must be named with the reason", said)
	}
}

func TestASessionWithAStartThatIsNotATimeIsSaidAndLeftOut(t *testing.T) {
	var said []string
	seats := NewTmuxSeats(fakeBorn{born: []tmuxccy.Born{{Name: "ccy-a", Created: "soon"}}},
		fakePlacer{places: map[string]Placement{"ccy-a": {Team: "t", Handle: "h"}}}, func(s string) { said = append(said, s) })
	got, err := seats.Seats(context.Background())
	if err != nil || len(got) != 0 || len(said) != 1 {
		t.Fatalf("got %+v, %v, said %q: no start means no start-up grace, so the seat is not watched blind", got, err, said)
	}
}

func TestAnUnreadableSessionListIsAnError(t *testing.T) {
	seats := NewTmuxSeats(fakeBorn{err: errors.New("no tmux server")}, fakePlacer{}, func(string) {})
	if _, err := seats.Seats(context.Background()); err == nil {
		t.Fatal("a session list that could not be read was taken as no sessions")
	}
}
