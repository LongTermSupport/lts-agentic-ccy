package sessions

import (
	"strings"
	"testing"
)

// A team seat's card is titled by its record's fields, never by its container name (issue 147):
// the teams, each once, then the project the session runs in.
func TestACardTitleIsBuiltFromTheRecordsFields(t *testing.T) {
	cases := []struct {
		name string
		row  tableRow
		want string
	}{
		{
			"a seat in two teams",
			tableRow{Name: longSession, Dir: "/home/u/src/project-a", Teams: []TeamRole{{Team: "team-x", Role: "coordinator"}, {Team: "team-y", Role: "worker"}}},
			"team-x, team-y · project-a",
		},
		{
			"a team named twice is said once",
			tableRow{Name: "any-name", Dir: "/srv/project-b", Teams: []TeamRole{{Team: "team-x", Role: "worker"}, {Team: "team-x", Role: "reviewer"}}},
			"team-x · project-b",
		},
		{
			"one team",
			tableRow{Name: "name-whatever", Dir: "/srv/project-c/", Teams: []TeamRole{{Team: "team-z", Role: "worker"}}},
			"team-z · project-c",
		},
		{
			"a naming shape no code has seen",
			tableRow{Name: "next-gen:v9/" + strings.Repeat("q", 70), Dir: "/p/project-d", Teams: []TeamRole{{Team: "team-n", Role: ""}}},
			"team-n · project-d",
		},
		{"no team keeps the container name", tableRow{Name: "session-b", Dir: "/srv/other dir"}, "session-b"},
		{"unreadable teams keep the container name", tableRow{Name: "session-c", Dir: "/srv/x", TeamsErr: "desired.json: not JSON"}, "session-c"},
		{"a team seat with no directory is its teams alone", tableRow{Name: "s", Teams: []TeamRole{{Team: "team-x"}}}, "team-x"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.row.title(); got != c.want {
				t.Fatalf("title %q, want %q", got, c.want)
			}
		})
	}
}

// A card's first line keeps the title and adds the seat's nickname after it, and a seat with no
// nickname, or an invalid one, keeps the line it has today (issue 219).
func TestACardsFirstLineAddsTheNicknameAfterTheTitle(t *testing.T) {
	row := tableRow{Name: "session-b", Dir: "/srv/x"}
	plain := strings.SplitN(row.card("/home/u"), "\n", 2)[0]
	for nick, want := range map[string]string{
		"":         plain,
		"Reviewer": plain + " (Reviewer)",
		"bad\x1b":  plain,
	} {
		row.Nickname = nick
		if got := strings.SplitN(row.card("/home/u"), "\n", 2)[0]; got != want {
			t.Errorf("nickname %q: first line %q, want %q", nick, got, want)
		}
	}
}

// The full container name is on no card of a team seat: it is in the Enter menu's heading.
func TestATeamSeatsCardLeavesTheContainerNameToTheMenu(t *testing.T) {
	header, cards := shownToFzf(t, cardWorld(t, 120, twoTeams()))
	if header == "" || len(cards) == 0 {
		t.Fatal("the picker showed nothing")
	}

	if strings.Contains(strings.Join(strings.Fields(cards[0]), ""), longSession) {
		t.Fatalf("the long container name is on the card:\n%s", cards[0])
	}

	if first := strings.SplitN(cards[0], "\n", 2)[0]; first != "team-x, team-y · project-a" {
		t.Fatalf("the card's title is %q", first)
	}
}

// Enter opens a menu whose first entry attaches, whether or not another terminal has the session
// (issue 148): no later menu change can bury it.
func TestTheEnterMenuOpensOnAttach(t *testing.T) {
	for name, row := range map[string]tableRow{
		"detached":       {Name: "session-a", Attached: 0},
		"open elsewhere": {Name: "session-a", Attached: 1},
	} {
		t.Run(name, func(t *testing.T) {
			acts := sessionMenu(row).Actions
			if len(acts) == 0 || !strings.HasPrefix(acts[0].Label, "Attach") {
				t.Fatalf("the first entry is %+v", acts)
			}
		})
	}
}

// The list's header says in a phrase what Enter and Ctrl-T each do.
func TestTheHeaderSaysWhatEnterAndCtrlTDo(t *testing.T) {
	header, cards := shownToFzf(t, cardWorld(t, 200, twoTeams()))
	if len(cards) == 0 {
		t.Fatal("the picker showed nothing")
	}

	flat := strings.Join(strings.Fields(header), " ")
	for _, want := range []string{"Enter opens the session's menu, attach first", "Ctrl-T attach here, taking it from another terminal"} {
		if !strings.Contains(flat, want) {
			t.Errorf("the header lacks %q:\n%s", want, header)
		}
	}
}
