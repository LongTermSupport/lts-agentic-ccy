package sessions

import (
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/duty"
	"github.com/LongTermSupport/lts-agentic-teamchat/status"
)

// listedIn runs --list with one seat of one session, read against the host world describes, and
// is the lines under that session.
func listedIn(t *testing.T, world factsWorld, seat TeamRole) []string {
	t.Helper()
	h := newHarness(t)
	probeTables(h, h.env["HOME"])
	h.app.Teams = seats([]TeamRole{seat}, nil)
	h.app.Seats = func() SeatFacts { return factsOver(world.env, os.ReadFile) }
	exitCodeIs(t, h.run("--list"), 0, h)
	return under(t, strings.Split(strings.TrimSuffix(h.stdout(), "\n"), "\n")[1:], "ccy-a")
}

func TestASeatsRoleIsTheDutyTheTeamsRecordGivesIt(t *testing.T) {
	host := duty.Host
	world := newFactsWorldOf(t, status.Member{Handle: seatA, Kind: "agent", Role: "worker", Duty: &host, State: "enrolled", Rooms: map[string]string{}})
	wantLines(t, listedIn(t, world, TeamRole{Team: "alpha", Handle: seatA}), "  alpha · Scribe (proj.1) · host")
}

func TestARoleNobodyGivesSaysWhy(t *testing.T) {
	cases := map[string]struct {
		seat TeamRole
		want string
	}{
		"no record": {TeamRole{Team: "beta", Handle: seatB}, "  beta · proj.1 · role not recorded: no record of the team on this host"},
		"unlisted":  {TeamRole{Team: "alpha", Handle: seatC}, "  alpha · proj.2 · role not recorded: the team's record has no such seat"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			wantLines(t, listedIn(t, newFactsWorld(t), c.seat), c.want)
		})
	}
}

func TestAnUnreadableTeamRecordIsTheReasonNoRoleShows(t *testing.T) {
	world := newFactsWorld(t)
	if err := os.WriteFile(world.record, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := listedIn(t, world, TeamRole{Team: "alpha", Handle: seatA})
	contains(t, "why", strings.Join(got, "\n"), "role not recorded: team record unreadable: ")
}

func TestARoleFromTheSessionsRecordSaysSo(t *testing.T) {
	got := listedIn(t, newFactsWorld(t), TeamRole{Team: "beta", Handle: seatB, Role: "worker"})
	wantLines(t, got, "  beta · proj.1 · worker (from the session's record)")
}
