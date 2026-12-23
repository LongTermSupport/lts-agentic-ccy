package sessions

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// fakeFacts is what the teams say of their seats, keyed "team handle", with err on every read.
type fakeFacts struct {
	facts map[string]SeatFact
	err   error
}

func (f fakeFacts) Of(team, handle string) (SeatFact, error) { return f.facts[team+" "+handle], f.err }

func saying(f fakeFacts) func() SeatFacts { return func() SeatFacts { return f } }

// Two seats of one repository and number on two hosts, and one of another number.
const (
	seatA = "proj.1+host-a.podman"
	seatB = "proj.1+host-b.podman"
	seatC = "proj.2+host-a.podman"
)

// seats is a Memberships of the two sessions probeTables lists.
func seats(ccyA, ccB []TeamRole) *fakeTeams {
	return &fakeTeams{teams: map[string][]TeamRole{"ccy-a": ccyA, "cc-b": ccB}}
}

// listed runs --list over ccy-a and cc-b and is its lines after the heading.
func listed(t *testing.T, teams Memberships, facts fakeFacts) (*harness, []string) {
	t.Helper()
	h := newHarness(t)
	probeTables(h, h.env["HOME"])
	h.app.Teams, h.app.Seats = teams, saying(facts)
	exitCodeIs(t, h.run("--list"), 0, h)
	return h, strings.Split(strings.TrimSuffix(h.stdout(), "\n"), "\n")[1:]
}

// under is the lines printed under the session's row, up to the next row.
func under(t *testing.T, lines []string, session string) []string {
	t.Helper()
	at := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, session+" ") })
	if at < 0 {
		t.Fatalf("no row for %s in %q", session, lines)
	}
	var out []string
	for _, l := range lines[at+1:] {
		if !strings.HasPrefix(l, "  ") {
			break
		}
		out = append(out, l)
	}
	return out
}

func wantLines(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestListShowsEachSeatUnderItsSessionWithTeamNicknameHandleAndRole(t *testing.T) {
	_, lines := listed(t, seats([]TeamRole{{Team: "team-x", Handle: seatA}}, nil),
		fakeFacts{facts: map[string]SeatFact{"team-x " + seatA: {Nickname: "Scribe", Role: "worker"}}})
	wantLines(t, under(t, lines, "ccy-a"), "  team-x · Scribe (proj.1) · worker")
}

func TestASeatWithNoNicknameOrAnInvalidOneShowsItsHandle(t *testing.T) {
	_, lines := listed(t,
		seats([]TeamRole{{Team: "team-x", Handle: seatA, Role: "worker"}}, []TeamRole{{Team: "team-x", Handle: seatC, Role: "worker"}}),
		fakeFacts{facts: map[string]SeatFact{"team-x " + seatC: {Nickname: "bad\x1b[31m"}}})
	wantLines(t, under(t, lines, "ccy-a"), "  team-x · proj.1 · worker")
	wantLines(t, under(t, lines, "cc-b"), "  team-x · proj.2 · worker")
}

// The team's status record names the role; without one it is the duty the session's own record
// holds.
func TestASeatsRoleIsTheTeamsThenTheSessionsThenSaidToBeMissing(t *testing.T) {
	_, lines := listed(t,
		seats([]TeamRole{{Team: "team-x", Handle: seatA, Role: "reviewer"}, {Team: "team-y", Handle: seatA, Role: "reviewer"}, {Team: "team-z", Handle: seatA}}, nil),
		fakeFacts{facts: map[string]SeatFact{"team-x " + seatA: {Role: "coordinator"}}})
	wantLines(t, under(t, lines, "ccy-a"),
		"  team-x · proj.1 · coordinator", "  team-y · proj.1 · reviewer", "  team-z · proj.1 · role not recorded")
	wantLines(t, under(t, lines, "cc-b"))
}

func TestAMembershipThatCannotBeReadIsSaidAndEveryRowStillPrints(t *testing.T) {
	teams := seats(nil, []TeamRole{{Team: "team-x", Handle: seatA, Role: "worker"}})
	teams.errs = map[string]error{"ccy-a": errors.New("the record of ccy-a is broken")}
	h, lines := listed(t, teams, fakeFacts{})
	wantLines(t, under(t, lines, "ccy-a"), "  teams unknown")
	wantLines(t, under(t, lines, "cc-b"), "  team-x · proj.1 · worker")
	contains(t, "why", h.stderr(), "the record of ccy-a is broken")
}

func TestAnUnreadableTeamRecordKeepsTheLineAndIsSaidOnce(t *testing.T) {
	h, lines := listed(t,
		seats([]TeamRole{{Team: "team-x", Handle: seatA, Role: "worker"}}, []TeamRole{{Team: "team-x", Handle: seatC, Role: "worker"}}),
		fakeFacts{err: errors.New("the status record of team-x cannot be read")})
	wantLines(t, under(t, lines, "ccy-a"), "  team-x · proj.1 · worker")
	wantLines(t, under(t, lines, "cc-b"), "  team-x · proj.2 · worker")
	if n := strings.Count(h.stderr(), "cannot be read"); n != 1 {
		t.Fatalf("said %d times: %q", n, h.stderr())
	}
}

func TestALongSeatLineWrapsWithin80Columns(t *testing.T) {
	const team, handle, nick = "team-with-a-long-name", "project-with-a-long-name.13+host-a.podman", "Release engineer number2"
	_, lines := listed(t, seats([]TeamRole{{Team: team, Handle: handle}}, nil),
		fakeFacts{facts: map[string]SeatFact{team + " " + handle: {Nickname: nick, Role: "coordinator"}}})
	got := under(t, lines, "ccy-a")
	for _, l := range got {
		if utf8.RuneCountInString(l) > 80 {
			t.Errorf("%d columns: %q", utf8.RuneCountInString(l), l)
		}
	}
	contains(t, "whole", strings.Join(got, "\n"), team, nick+" (project-with-a-long-name.13)", "coordinator")
}

// Two seats of a team that differ only by host would read the same without it, so both keep it.
func TestSeatsThatWouldReadTheSameWithoutTheirHostKeepIt(t *testing.T) {
	_, lines := listed(t,
		seats([]TeamRole{{Team: "team-x", Handle: seatA, Role: "worker"}, {Team: "team-y", Handle: seatA, Role: "worker"}},
			[]TeamRole{{Team: "team-x", Handle: seatB, Role: "worker"}}),
		fakeFacts{})
	wantLines(t, under(t, lines, "ccy-a"), "  team-x · "+seatA+" · worker", "  team-y · proj.1 · worker")
	wantLines(t, under(t, lines, "cc-b"), "  team-x · "+seatB+" · worker")
}

// A keeper's report and a record are another program's text: nothing of theirs steers the terminal.
func TestASeatLineCarriesNoControlCharacterFromARecord(t *testing.T) {
	_, lines := listed(t, seats([]TeamRole{{Team: "team-x", Handle: "seat\x1b[31m1", Role: "worker\x1b]0;x\a\n"}}, nil), fakeFacts{})
	wantLines(t, under(t, lines, "ccy-a"), "  team-x · seat[31m1 · worker]0;x")
}

func TestAPickerCardShowsTheSameSeatLine(t *testing.T) {
	rig := cardWorldWith(t, 120, func(h *harness) Memberships {
		h.app.Seats = saying(fakeFacts{facts: map[string]SeatFact{"team-x " + seatA: {Nickname: "Scribe", Role: "coordinator"}}})
		return &fakeTeams{teams: map[string][]TeamRole{longSession: {{Team: "team-x", Handle: seatA}}}}
	})
	_, cards := shownToFzf(t, rig)
	contains(t, "card", strings.Join(cards, "\n"), cardIndent+"team-x · Scribe (proj.1) · coordinator")
}

func TestASessionStillAttachesWhenItsTeamRecordCannotBeRead(t *testing.T) {
	h := newHarness(t)
	s := newServer(h)
	s.listSessions("/srv/a", "ccy-a", "ccy-b")
	notInProject(h)
	h.app.Teams = &fakeTeams{teams: map[string][]TeamRole{"ccy-b": {{Team: "team-x", Handle: seatA}}}}
	h.app.Seats = saying(fakeFacts{err: errors.New("unreadable")})
	// The card of a team seat is titled by its team.
	newPickerRig(h, "|team-x", "|Attach")
	exitCodeIs(t, h.run(), 0, h)
	if len(s.attached) != 1 || s.attached[0] != "ccy-b" {
		t.Fatalf("attached %v, ran %v", s.attached, h.ran())
	}
}
