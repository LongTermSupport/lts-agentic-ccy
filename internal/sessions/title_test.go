package sessions

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// attached runs the picker to an attach of ccy-a and is the window titles it set on the way.
func attached(t *testing.T, teams Memberships, facts fakeFacts) (*harness, []string) {
	t.Helper()
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a")
	notInProject(h)
	var titles []string
	h.fake.OnFunc([]string{"tmux", "-L", "ccy", "rename-window"}, func(c execx.Cmd) (execx.Result, error) {
		titles = append(titles, c.Args[len(c.Args)-1])
		return execx.Result{}, nil
	})
	h.fake.On([]string{"tmux", "-L", "ccy", "set-option"}, execx.Result{})
	h.app.Teams, h.app.Seats = teams, saying(facts)
	// A team seat's card is headed by its teams.
	newPickerRig(h, "|team-x", "|Attach")
	exitCodeIs(t, h.run(), 0, h)
	if len(s.attached) != 1 {
		t.Fatalf("attached %v, ran %v", s.attached, h.ran())
	}
	return h, titles
}

// The window of a seat with a nickname is titled with it before the terminal attaches; two
// teams' names are listed once each.
func TestAttachingTitlesTheWindowWithTheSeatsNicknames(t *testing.T) {
	_, titles := attached(t,
		seats([]TeamRole{{Team: "team-x", Handle: seatA}, {Team: "team-y", Handle: seatA}, {Team: "team-z", Handle: seatA}}, nil),
		fakeFacts{facts: map[string]SeatFact{
			"team-x " + seatA: {Nickname: "Scribe"},
			"team-y " + seatA: {Nickname: "Night Owl"},
			"team-z " + seatA: {Nickname: "Scribe"},
		}})
	if !slices.Equal(titles, []string{"Scribe, Night Owl"}) {
		t.Fatalf("titles %q", titles)
	}
}

// With no nickname, or one that could steer a terminal, the window is left as tmux names it.
func TestAttachingASeatWithNoUsableNicknameSetsNoTitle(t *testing.T) {
	_, titles := attached(t, seats([]TeamRole{{Team: "team-x", Handle: seatA}, {Team: "team-y", Handle: seatA}}, nil),
		fakeFacts{facts: map[string]SeatFact{"team-y " + seatA: {Nickname: "bad\x1b[31m"}}})
	if len(titles) != 0 {
		t.Fatalf("titles %q", titles)
	}
}
