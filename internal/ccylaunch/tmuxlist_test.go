package ccylaunch

import (
	"path/filepath"
	"testing"
)

// Ports scripts/test-ccy-tmux-targets.bash, the bash library's own readers of tmux
// (lib/tmux-session.bash) and the registry's trampoline, against a stub tmux that answers in the
// words real tmux uses. What a real server says is held by the real-tmux tests of internal/tmuxccy,
// which run wherever tmux is installed; these hold the library's reading of those words.

const tmuxListStub = `#!/usr/bin/env bash
set -euo pipefail
shift 2
case "$STUB_MODE" in
ok)
    case "$1" in
    list-sessions) echo "ccy-a:0:/srv/project-a" ;;
    list-clients) ;;
    esac
    ;;
noserver)
    echo "no server running on /tmp/tmux-0/ccy" >&2
    exit 1
    ;;
nosocket)
    echo "error connecting to /tmp/tmux-0/ccy (No such file or directory)" >&2
    exit 1
    ;;
nosession)
    echo "can't find session: ccy-a" >&2
    exit 1
    ;;
other)
    echo "protocol version mismatch" >&2
    exit 1
    ;;
esac
`

const tmuxListCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/tmux-session.bash" || exit 91
out=$("$2" ccy-a 2>&1)
rc=$?
printf 'rc=%s\nout=[%s]\n' "$rc" "$out"
`

func TestTheLibraryReadsTmuxsListOfSessionsAndTreatsNoServerAsEmpty(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, mode string
		want       []string
	}{
		{"a session is named unattached with its directory", "ok", []string{"rc=0\n", "out=[ccy-a:0:/srv/project-a]"}},
		{"no server running is an empty list", "noserver", []string{"rc=0\n", "out=[]"}},
		{"a missing socket is an empty list", "nosocket", []string{"rc=0\n", "out=[]"}},
		{"any other failure is an error that says what tmux said", "other", []string{"rc=1\n", "tmux list-sessions failed: protocol version mismatch"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newSSHWorld(t)
			writeStub(t, w.bin, "tmux", tmuxListStub)

			res := w.run(tmuxListCall, []string{"STUB_MODE=" + tc.mode}, "ccy_tmux_list")
			if res.code != 0 {
				t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout, tc.want, nil)
		})
	}
}

func TestTheLibraryReadsATerminalListAndSaysGoneInSilence(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, mode string
		want       []string
		wantNot    []string
	}{
		{"a session with no terminal gives none and succeeds", "ok", []string{"rc=0\n", "out=[]"}, nil},
		{"a session that does not exist is gone, silently", "nosession", []string{"rc=2\n", "out=[]"}, nil},
		{"no server running is gone, silently", "noserver", []string{"rc=2\n", "out=[]"}, nil},
		{"a missing socket is gone, silently", "nosocket", []string{"rc=2\n", "out=[]"}, nil},
		{"any other failure is an error naming the session", "other", []string{"rc=1\n", "could not list the terminals on 'ccy-a'"}, []string{"rc=2\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newSSHWorld(t)
			writeStub(t, w.bin, "tmux", tmuxListStub)

			res := w.run(tmuxListCall, []string{"STUB_MODE=" + tc.mode}, "_ccy_tmux_clients")
			if res.code != 0 {
				t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout, tc.want, tc.wantNot)
		})
	}
}

const trampolineCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/session-registry.bash" || exit 93
ccy_registry_trampoline "$2/records/ccy-a" ccy-a ccy
`

func TestTheRegistrysTrampolineClearsAStaleStopFileAndNamesItBeforeRunningTheLauncher(t *testing.T) {
	t.Parallel()

	w := newSSHWorld(t)
	records := filepath.Join(w.scratch, "records")
	stop, mark := records+"/../stopped/ccy-a", records+"/../kept/ccy-a"

	res := w.run(trampolineCall, nil, w.scratch)
	if res.code != 0 {
		t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
	}

	// The kept mark of an earlier start is cleared with the stop file, before the launcher runs.
	expectText(t, res.stdout, []string{"rm -f -- " + stop + " " + mark + "; CCY_UNATTENDED_STOP_FILE=" + stop + " \"$@\";"}, nil)
}
