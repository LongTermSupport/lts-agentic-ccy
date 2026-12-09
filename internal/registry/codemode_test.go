package registry

import (
	"slices"
	"testing"
)

// A session started in Code Mode resumes only with Code Mode on (issue 152), and a restore starts
// the launcher in an environment of its own. A session created from a terminal whose environment
// enables Code Mode therefore records the choice as --code-mode, with the arguments it replays;
// ccy_registry_code_mode_launch puts it among the launch arguments, the one place the pane's
// command and the record both take them from.
func TestLaunchArgumentsGainCodeModeWhenTheEnvironmentEnablesIt(t *testing.T) {
	cases := []struct {
		name string
		env  string
		args []string
		want []string
	}{
		{"enabled", "CLAUDE_CODE_EXPERIMENTAL_CODE_MODE=1", []string{"--token", "work"}, []string{"--code-mode", "--token", "work"}},
		{"enabled with nothing else", "CLAUDE_CODE_EXPERIMENTAL_CODE_MODE=1", nil, []string{"--code-mode"}},
		{"already asked for", "CLAUDE_CODE_EXPERIMENTAL_CODE_MODE=1", []string{"--no-ssh", "--code-mode"}, []string{"--no-ssh", "--code-mode"}},
		{"off value", "CLAUDE_CODE_EXPERIMENTAL_CODE_MODE=0", []string{"--token", "work"}, []string{"--token", "work"}},
		{"empty value", "CLAUDE_CODE_EXPERIMENTAL_CODE_MODE=", []string{"--token", "work"}, []string{"--token", "work"}},
		{"not set", "UNRELATED=1", []string{"--token", "work"}, []string{"--token", "work"}},
		{"before claude's own arguments", "CLAUDE_CODE_EXPERIMENTAL_CODE_MODE=1", []string{"--", "--code-mode"}, []string{"--code-mode", "--", "--code-mode"}},
	}
	for _, c := range cases {
		out := bashWithArgs(t, `export `+c.env+`
launch=("$@")
ccy_registry_code_mode_launch launch
printf '%s\n' ${launch[@]+"${launch[@]}"}`, c.args...)
		if got := bashLines(out); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
