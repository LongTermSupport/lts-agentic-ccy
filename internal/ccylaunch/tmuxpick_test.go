package ccylaunch

import "testing"

// The session list the launcher shows is narrowed by what is typed, never matched fuzzily.

const fzfArgsStub = `#!/usr/bin/env bash
set -euo pipefail
cat >/dev/null
printf 'arg=%s\n' "$@" >&2
echo alpha
`

const tmuxPickCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/tmux-session.bash" || exit 91
printf 'alpha\n' | "$2" title header
`

func TestTheSessionListFiltersOnWhatIsTyped(t *testing.T) {
	t.Parallel()

	w := newSSHWorld(t)
	writeStub(t, w.bin, "fzf", fzfArgsStub)

	res := w.run(tmuxPickCall, nil, "ccy_tmux_pick")
	if res.code != 0 {
		t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
	}

	expectText(t, res.stderr, []string{"arg=--exact\n", "arg=--ignore-case\n"}, nil)
}
