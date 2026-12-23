package registry

import (
	"slices"
	"testing"
)

// A bare --resume is the one flag WithoutPicker takes out: one that carries an id, another
// selector and every other argument stay, in order.
func TestWithoutPickerDropsOnlyTheBareResume(t *testing.T) {
	const id = "0f1e2d3c-4b5a-4968-8776-655443322110"

	for name, c := range map[string]struct{ in, want []string }{
		"bare then a flag":  {[]string{"--resume", "--model", "opus"}, []string{"--model", "opus"}},
		"short form":        {[]string{"-r"}, nil},
		"bare last":         {[]string{"--model", "opus", "--resume"}, []string{"--model", "opus"}},
		"with an id":        {[]string{"--resume", id, "--model", "opus"}, []string{"--resume", id, "--model", "opus"}},
		"a session id":      {[]string{"--session-id", id}, []string{"--session-id", id}},
		"nothing to drop":   {[]string{"--model", "opus"}, []string{"--model", "opus"}},
		"no arguments":      {nil, nil},
		"two bare ones":     {[]string{"-r", "--resume"}, nil},
		"a value after one": {[]string{"--session-id", "--resume"}, []string{"--session-id", "--resume"}},
	} {
		if got := WithoutPicker(c.in); !slices.Equal(got, c.want) {
			t.Errorf("%s: WithoutPicker(%v) = %v, want %v", name, c.in, got, c.want)
		}
	}
}
