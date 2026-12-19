package nickname

import "testing"

// The roster as a team's status record serves it: members with a handle and, when the team
// declared one, a nickname. A v0.1.25 record has none, and a reader never refuses the record for
// a label it dislikes.
func TestFromRosterReadsTheMembersNicknamesAndToleratesTheirAbsence(t *testing.T) {
	cases := map[string]struct {
		json string
		want map[string]string
	}{
		"none declared (a v0.1.25 record)": {
			`{"members":[{"handle":"a.1+example.test","role":"worker"},{"handle":"b.2+example.test","role":"coordinator"}]}`,
			map[string]string{},
		},
		"one declared": {
			`{"members":[{"handle":"a.1+example.test","nickname":"Reviewer"},{"handle":"b.2+example.test"}]}`,
			map[string]string{"a.1+example.test": "Reviewer"},
		},
		"a bad label is dropped and the roster still reads": {
			`{"members":[{"handle":"a.1+example.test","nickname":"bad\nname"},{"handle":"b.2+example.test","nickname":"Fine one"}]}`,
			map[string]string{"b.2+example.test": "Fine one"},
		},
		"a repeat under case fold is dropped for both": {
			`{"members":[{"handle":"a.1+example.test","nickname":"Same"},{"handle":"b.2+example.test","nickname":"sAME"},{"handle":"c.3+example.test","nickname":"Other"}]}`,
			map[string]string{"c.3+example.test": "Other"},
		},
		"unknown fields of a newer record are ignored": {
			`{"members":[{"handle":"a.1+example.test","nickname":"Ok","future_field":{"x":1}}],"also_new":true}`,
			map[string]string{"a.1+example.test": "Ok"},
		},
		"no members": {`{}`, map[string]string{}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := FromRoster([]byte(c.json))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
			for h, n := range c.want {
				if got[h] != n {
					t.Errorf("%s: %q, want %q", h, got[h], n)
				}
			}
		})
	}
}

func TestFromRosterRefusesAFileThatIsNotJSON(t *testing.T) {
	if _, err := FromRoster([]byte("not json")); err == nil {
		t.Fatal("a file that is not JSON read as an empty roster")
	}
}
