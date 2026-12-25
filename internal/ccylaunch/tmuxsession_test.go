package ccylaunch

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports scripts/test-ccy-sessions-take-over.bash, the two functions of lib/tmux-session.bash the Go
// picker does not replace: which session this launcher IS, and what attaching says when the
// single-attach hook sent this terminal away. A stub tmux stands in for the server: it answers the
// one question the real tmux would, by comparing the pane's pid with the two pids the function
// puts in its format string.

const tmuxCurrentStub = `#!/usr/bin/env bash
set -euo pipefail
echo x >>"$STUB_STATE/asked"
fmt=${@: -1}
shell_pid=$(grep -oP '==:#\{pane_pid\},\K[0-9]+' <<<"$fmt" | awk 'NR==1')
parent_pid=$(grep -oP '==:#\{pane_pid\},\K[0-9]+' <<<"$fmt" | awk 'NR==2')
case "$STUB_PANE" in
SELF) pane=$shell_pid ;;
PARENT) pane=$parent_pid ;;
*) pane=1 ;;
esac
if [ "$pane" = "$shell_pid" ] || [ "$pane" = "$parent_pid" ]; then
    echo ccy-the-session
fi
`

const tmuxCurrentCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/tmux-session.bash" || exit 91
name=$(ccy_tmux_current_session)
asked=0
if [ -f "$2/asked" ]; then asked=$(wc -l <"$2/asked"); fi
printf 'name=[%s]\nasked=%s\n' "$name" "$asked"
`

func TestTheCurrentSessionIsNamedOnlyFromThePaneThisLauncherWasStartedIn(t *testing.T) {
	t.Parallel()

	const own = "/tmp/tmux-0/ccy,111,0"

	for _, tc := range []struct {
		name string
		env  []string
		want []string
	}{
		{"the pane's process is this shell", []string{"TMUX=" + own, "TMUX_PANE=%1", "STUB_PANE=SELF"}, []string{"name=[ccy-the-session]\n", "asked=1\n"}},
		{"the pane's process is this shell's parent", []string{"TMUX=" + own, "TMUX_PANE=%1", "STUB_PANE=PARENT"}, []string{"name=[ccy-the-session]\n", "asked=1\n"}},
		{"another process of the pane is nobody's session", []string{"TMUX=" + own, "TMUX_PANE=%1", "STUB_PANE=OTHER"}, []string{"name=[]\n", "asked=1\n"}},
		{"TMUX without TMUX_PANE asks nothing", []string{"TMUX=" + own, "STUB_PANE=SELF"}, []string{"name=[]\n", "asked=0\n"}},
		{"a user's own tmux is not asked", []string{"TMUX=/tmp/tmux-0/default,111,0", "TMUX_PANE=%1", "STUB_PANE=SELF"}, []string{"name=[]\n", "asked=0\n"}},
		{"outside tmux asks nothing", []string{"STUB_PANE=SELF"}, []string{"name=[]\n", "asked=0\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newSSHWorld(t)
			state := filepath.Join(w.scratch, "state")

			writeStub(t, w.bin, "tmux", tmuxCurrentStub)
			writeStub(t, state, "keep", "")

			res := w.run(tmuxCurrentCall, append([]string{"STUB_STATE=" + state, "TMUX=", "TMUX_PANE="}, tc.env...), state)
			if res.code != 0 {
				t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout, tc.want, nil)
		})
	}
}

const tmuxAttachStub = `#!/usr/bin/env bash
set -euo pipefail
shift 2
case "$1" in
list-clients)
    if [ -f "$STUB_STATE/attached" ]; then echo "/dev/pts/9 1700000000"; fi
    ;;
set-hook) ;;
attach-session)
    if [ "$STUB_OTHER_STAYS" = yes ]; then touch "$STUB_STATE/attached"; fi
    ;;
esac
`

const tmuxAttachCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/tmux-session.bash" || exit 91
ccy_tmux_attach ccy-a >"$2/attach.out" 2>&1
rc=$?
printf 'rc=%s\nout=[%s]\n' "$rc" "$(cat "$2/attach.out")"
`

func TestAttachingSaysSoAndReturnsThreeWhenTheHookSentThisTerminalAway(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, otherStays string
		want             []string
		wantNot          []string
	}{
		{"another terminal is on the session afterwards", "yes", []string{"rc=3\n", "was not attached"}, []string{"Detached."}},
		{"this terminal was the only one and left it running", "no", []string{"rc=0\n", "Detached. 'ccy-a' keeps running"}, []string{"was not attached"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newSSHWorld(t)
			state := filepath.Join(w.scratch, "state")

			writeStub(t, w.bin, "tmux", tmuxAttachStub)
			writeStub(t, state, "keep", "")

			res := w.run(tmuxAttachCall, []string{"STUB_STATE=" + state, "STUB_OTHER_STAYS=" + tc.otherStays}, state)
			if res.code != 0 {
				t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout, tc.want, tc.wantNot)
		})
	}
}

// writeStub writes an executable file, making its directory first.
func writeStub(t *testing.T, dir, name, body string) {
	t.Helper()

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(dir, name), []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
}
