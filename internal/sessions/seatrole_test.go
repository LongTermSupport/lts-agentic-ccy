package sessions

import (
	"encoding/json"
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

// invalidRecord is a seat's line of a record the reader refuses, wrapped as --list wraps it.
var invalidRecord = []string{"  alpha · Scribe (proj.1)", "    role not recorded: team record unreadable: not a valid record"}

// firstMember is world's record with its first member's key set to value, as no writer of the
// record would leave it.
func firstMember(t *testing.T, world factsWorld, key, value string) {
	t.Helper()
	data, err := os.ReadFile(world.record)
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]any
	if err = json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	members, ok := record["members"].([]any)
	if !ok || len(members) == 0 {
		t.Fatalf("no members in %s", data)
	}
	member, ok := members[0].(map[string]any)
	if !ok {
		t.Fatalf("a member that is no object in %s", data)
	}
	member[key] = value
	if data, err = json.Marshal(record); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(world.record, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// The reason names the kind of failure and never carries the reader's text, which the warning
// does. A row with an empty role or an empty duty is one the reader refuses, so no listed seat
// reaches a card without a role.
func TestAnUnreadableTeamRecordIsTheReasonNoRoleShows(t *testing.T) {
	cases := map[string]func(*testing.T, factsWorld){
		"cut short": func(t *testing.T, w factsWorld) {
			t.Helper()
			if err := os.WriteFile(w.record, []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"empty role": func(t *testing.T, w factsWorld) { t.Helper(); firstMember(t, w, "role", "") },
		"empty duty": func(t *testing.T, w factsWorld) { t.Helper(); firstMember(t, w, "duty", "") },
	}
	for name, spoil := range cases {
		t.Run(name, func(t *testing.T) {
			world := newFactsWorld(t)
			spoil(t, world)
			wantLines(t, listedIn(t, world, TeamRole{Team: "alpha", Handle: seatA}), invalidRecord...)
		})
	}
}

// A failure to open the record is named by the file system's own words. The row is a link at the
// record's path: the reader follows none, so the open fails for any user, root included. A
// directory there opens and is then refused as no record.
func TestARecordThatCannotBeOpenedNamesTheFileSystemsReason(t *testing.T) {
	cases := map[string]struct {
		put  func(path string) error
		want string
	}{
		"a link":      {func(path string) error { return os.Symlink(path, path) }, "too many levels of symbolic links"},
		"a directory": {func(path string) error { return os.Mkdir(path, 0o750) }, "not a valid record"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			world := newFactsWorld(t)
			if err := os.Remove(world.record); err != nil {
				t.Fatal(err)
			}
			if err := c.put(world.record); err != nil {
				t.Fatal(err)
			}
			wantLines(t, listedIn(t, world, TeamRole{Team: "alpha", Handle: seatA}),
				"  alpha · Scribe (proj.1)", "    role not recorded: team record unreadable: "+c.want)
		})
	}
}

func TestARoleFromTheSessionsRecordSaysSo(t *testing.T) {
	got := listedIn(t, newFactsWorld(t), TeamRole{Team: "beta", Handle: seatB, Role: "worker"})
	wantLines(t, got, "  beta · proj.1 · worker (from the session's record)")
}
