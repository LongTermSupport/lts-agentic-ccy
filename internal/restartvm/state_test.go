package restartvm_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/restartvm"
)

func TestRowsSurviveTheStateFileUnchanged(t *testing.T) {
	before := []restartvm.Row{
		{Session: "s-a", Kind: restartvm.Container, Compacted: true},
		{Session: "s-b", Kind: restartvm.LXC, Reason: "wind-down: it was still in a turn"},
	}

	data, err := restartvm.EncodeState(before)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	after, err := restartvm.DecodeState(data)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(after) != len(before) || after[0] != before[0] || after[1] != before[1] {
		t.Fatalf("after = %+v, want %+v", after, before)
	}
}

func TestADamagedOrForeignStateFileIsRefusedNotGuessedAt(t *testing.T) {
	cases := []struct {
		name string
		data string
		why  string
	}{
		{"not json", "not json", "state"},
		{"unknown version", `{"version":99,"rows":[{"session":"s-a","kind":"container"}]}`, "version"},
		{"unknown field", `{"version":1,"rows":[],"extra":true}`, "state"},
		{"no rows", `{"version":1,"rows":[]}`, "no session"},
		{"unknown kind", `{"version":1,"rows":[{"session":"s-a","kind":"vm"}]}`, "kind"},
		{"empty session id", `{"version":1,"rows":[{"session":"","kind":"lxc"}]}`, "session id"},
		{"duplicate session", `{"version":1,"rows":[{"session":"s-a","kind":"lxc"},{"session":"s-a","kind":"lxc"}]}`, "twice"},
		{"trailing data", `{"version":1,"rows":[{"session":"s-a","kind":"lxc"}]} {}`, "state"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := restartvm.DecodeState([]byte(c.data))

			if err == nil || !strings.Contains(err.Error(), c.why) {
				t.Fatalf("err = %v, want a refusal mentioning %q", err, c.why)
			}
		})
	}
}

func TestAnEmptyRowListIsNotWrittenAsAState(t *testing.T) {
	if _, err := restartvm.EncodeState(nil); err == nil {
		t.Fatal("encoding no rows must fail: there is nothing to resume")
	}
}
