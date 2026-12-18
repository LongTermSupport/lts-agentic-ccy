package screenwatch

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
)

type fakeSeats struct {
	seats []Seat
	err   error
}

func (f fakeSeats) Seats(context.Context) ([]Seat, error) { return f.seats, f.err }

type fakeScreens struct {
	panes   map[string]string
	errs    map[string]error
	clients map[string]time.Time
}

func (f fakeScreens) Capture(_ context.Context, name string) (string, error) {
	if err := f.errs[name]; err != nil {
		return "", err
	}
	return f.panes[name], nil
}

func (f fakeScreens) ClientActive(_ context.Context, name string) (time.Time, error) {
	return f.clients[name], nil
}

const rule = "────────────────────────────────────────"

func box(above ...string) string {
	return strings.Join(append(above, rule, "❯ ", rule, ""), "\n")
}

func TestTakeBuildsASamplePerSeatWithItsClassTeamAndID(t *testing.T) {
	seats := fakeSeats{seats: []Seat{
		{Name: "seat-a", Team: "team-a", ID: "id-a", StartedAt: t0.Add(-time.Hour)},
		{Name: "seat-b", Team: "team-a", ID: "id-b", StartedAt: t0.Add(-time.Hour)},
	}}
	scr := fakeScreens{
		panes: map[string]string{
			"seat-a": box("● working"),
			"seat-b": "Do you want to proceed?\n❯ 1. Yes\n  2. No\n",
		},
		clients: map[string]time.Time{"seat-b": at(-30 * time.Second)},
	}
	got, err := Take(context.Background(), seats, scr, at(0))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("%d readings, want 2", len(got))
	}
	a, b := got[0], got[1]
	if a.Sample.Class != screen.Normal || !a.Sample.Readable || a.Team != "team-a" || a.SeatID != "id-a" {
		t.Fatalf("seat-a: %+v", a)
	}
	if b.Sample.Class != screen.Abnormal || b.Sample.ClientActiveAt != at(-30*time.Second) {
		t.Fatalf("seat-b: %+v", b)
	}
	if b.Detail != (Detail{}) {
		t.Fatalf("detail %+v: no text of an abnormal screen is carried", b.Detail)
	}
}

func TestTakeMarksAnUnreadablePaneAndSkipsAGoneSession(t *testing.T) {
	seats := fakeSeats{seats: []Seat{{Name: "seat-a"}, {Name: "seat-b"}}}
	scr := fakeScreens{errs: map[string]error{"seat-a": errors.New("no server"), "seat-b": ErrGone}}
	got, err := Take(context.Background(), seats, scr, at(0))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Sample.Seat != "seat-a" || got[0].Sample.Readable {
		t.Fatalf("readings %+v, want only seat-a, unreadable", got)
	}
}

func TestTakeFailsWhenTheRegistryCannotBeRead(t *testing.T) {
	_, err := Take(context.Background(), fakeSeats{err: errors.New("registry unreadable")}, fakeScreens{}, at(0))
	if err == nil || !strings.Contains(err.Error(), "registry unreadable") {
		t.Fatalf("err %v, want the registry error carried", err)
	}
}

func TestABusyScreenCarriesProgressThatChangesWithItsTimer(t *testing.T) {
	scr := func(secs string) fakeScreens {
		pane := strings.Join([]string{"✻ Working… (" + secs + " · esc to interrupt)", "", rule, "❯ ", rule, ""}, "\n")
		return fakeScreens{panes: map[string]string{"s": pane}}
	}
	seats := fakeSeats{seats: []Seat{{Name: "s"}}}
	one, err := Take(context.Background(), seats, scr("12s"), at(0))
	if err != nil {
		t.Fatal(err)
	}
	two, err := Take(context.Background(), seats, scr("32s"), at(20*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if !one[0].Sample.Busy || one[0].Sample.BusyLine == "" || one[0].Sample.BusyLine == two[0].Sample.BusyLine {
		t.Fatalf("busy %v, lines %q and %q", one[0].Sample.Busy, one[0].Sample.BusyLine, two[0].Sample.BusyLine)
	}
}

func TestATypedBoxCarriesAKeyThatChangesWithTheLineAndNeverTheLine(t *testing.T) {
	read := func(line string) Sample {
		pane := strings.Join([]string{rule, "❯ " + line, rule, ""}, "\n")
		got, err := Take(context.Background(), fakeSeats{seats: []Seat{{Name: "s"}}}, fakeScreens{panes: map[string]string{"s": pane}}, at(0))
		if err != nil {
			t.Fatal(err)
		}
		return got[0].Sample
	}
	one, again, other, empty := read("half a thought"), read("half a thought"), read("another"), read("")
	if !one.Typed || one.TypedKey == "" || one.TypedKey != again.TypedKey || one.TypedKey == other.TypedKey {
		t.Fatalf("keys %q, %q and %q: want one per line", one.TypedKey, again.TypedKey, other.TypedKey)
	}
	if strings.Contains(one.TypedKey, "thought") {
		t.Fatalf("the key %q carries the typed text", one.TypedKey)
	}
	if empty.Typed || empty.TypedKey != "" {
		t.Fatalf("an empty box is typed: %+v", empty)
	}
}

func TestATypedKeyChangesWhenOnlyALineBelowTheArrowChanges(t *testing.T) {
	read := func(second string) string {
		pane := strings.Join([]string{rule, "❯ a long message that wrapped", "  " + second, rule, ""}, "\n")
		got, err := Take(context.Background(), fakeSeats{seats: []Seat{{Name: "s"}}}, fakeScreens{panes: map[string]string{"s": pane}}, at(0))
		if err != nil {
			t.Fatal(err)
		}
		return got[0].Sample.TypedKey
	}
	if read("still typing") == read("still typing more") {
		t.Fatal("the key ignores the lines below the arrow: a person typing there would be raised as stalled")
	}
}

func TestAUsageLimitScreenCarriesItsResetTime(t *testing.T) {
	seats := fakeSeats{seats: []Seat{{Name: "s"}}}
	scr := fakeScreens{panes: map[string]string{"s": "5-hour limit reached ∙ resets 3pm (UTC)\n"}}
	got, err := Take(context.Background(), seats, scr, at(0))
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Sample.Class != screen.UsageLimit || got[0].Detail.Reset != "3pm (UTC)" {
		t.Fatalf("reading %+v", got[0])
	}
}
