package declare

import (
	"strings"
	"testing"
)

func TestMarkAbsentSetsStateAndPurgeAndKeepsEveryOtherLine(t *testing.T) {
	cases := []struct {
		name, in, want string
		purge          bool
	}{
		{
			name: "neither key set: both go under the team line",
			in:   "a: 1\nagent_bus_teams:\n  - team: alpha\n    port: 6167 # kept\n  - team: beta\n    port: 6168\nz: 2\n",
			want: "a: 1\nagent_bus_teams:\n  - team: alpha\n    purge: false\n    state: absent\n    port: 6167 # kept\n  - team: beta\n    port: 6168\nz: 2\n",
		},
		{
			name:  "both set: replaced where they are",
			in:    "agent_bus_teams:\n  - team: alpha\n    state: present\n    purge: false\n",
			want:  "agent_bus_teams:\n  - team: alpha\n    state: absent\n    purge: true\n",
			purge: true,
		},
		{
			name: "the first key of the item keeps its dash",
			in:   "agent_bus_teams:\n  - state: present\n    team: alpha\n",
			want: "agent_bus_teams:\n  - state: absent\n    team: alpha\n    purge: false\n",
		},
		{
			name:  "a replaced line keeps its comment and the space before it",
			in:    "agent_bus_teams:\n  - team: alpha\n    state: present   # up since May\n    purge: false\t#keep\n",
			want:  "agent_bus_teams:\n  - team: alpha\n    state: absent   # up since May\n    purge: true\t#keep\n",
			purge: true,
		},
		{
			name: "a team line with no newline",
			in:   "agent_bus_teams:\n  - team: alpha",
			want: "agent_bus_teams:\n  - team: alpha\n    purge: false\n    state: absent\n",
		},
	}
	for _, c := range cases {
		got, err := MarkAbsent(c.in, "alpha", c.purge)
		if err != nil || got != c.want {
			t.Errorf("%s: err %v, got\n%q\nwant\n%q", c.name, err, got, c.want)
		}
	}
}

func TestMarkAbsentRefusesWhatItCannotEdit(t *testing.T) {
	cases := []struct {
		name, in, want string
		code           int
	}{
		{"not declared", "agent_bus_teams:\n  - team: beta\n", "team alpha is not declared in agent_bus_teams", 64},
		{"nested lines", "agent_bus_teams:\n  - team: alpha\n    purge: false\n      more\n", "set it by hand", 78},
		{"a file the reader refuses", "agent_bus_teams: []\n", "written inline", 78},
	}
	for _, c := range cases {
		got, err := MarkAbsent(c.in, "alpha", false)
		refusal, ok := asError(err)
		if !ok || got != "" || refusal.Code() != c.code || !strings.Contains(refusal.Message, c.want) {
			t.Errorf("%s: got %q, err %v", c.name, got, err)
		}
	}
}
