package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports scripts/test-ccy-network-version-probes.bash, the launcher's half: what the launcher does
// with the Go front's answers to --claude-versions and --check-network. The front's own half is in
// netcheck_test.go. The launcher's functions are lifted as written from the launcher file and run
// against a stub front that answers from environment variables.

// probeFront is the stub Go front: --claude-versions prints STUB_VERSIONS, or fails saying
// STUB_WORDS on stderr; --check-network says STUB_WORDS on stderr and exits STUB_RC. A call is
// logged so a case can show the front was never asked.
const probeFront = `#!/usr/bin/env bash
echo "$1" >>"$STUB_STATE/asked"
case "$1" in
    --claude-versions)
        if [ -n "${STUB_WORDS:-}" ]; then echo "$STUB_WORDS" >&2; exit 1; fi
        echo "$STUB_VERSIONS" ;;
    --check-network)
        [ -z "${STUB_WORDS:-}" ] || echo "$STUB_WORDS" >&2
        exit "${STUB_RC:-0}" ;;
esac
`

// launcherPart is the text of the launcher between two markers.
func launcherPart(t *testing.T, open, closing string) string {
	t.Helper()

	return open + between(t, fileText(t, filepath.Join(launcherDir(t), "claude-yolo")), open, closing) + closing
}

// updateCall runs the launcher's auto_update_claude_code once and says whether it left the day's
// stamp and whether it asked the front.
const updateCall = `source "$1/lib/common-pure.bash" || exit 90
export STUB_STATE=$2
VERSION_CHECK_CACHE=$2/cache
SCRIPT_DIR=$2/front
CONTAINER_ENGINE=podman
ccy_image_build_locked() { echo "build-called"; }
auto_update_claude_code claude-yolo:latest
printf 'rc=%s\n' "$?"
if [ -e "$VERSION_CHECK_CACHE/claude-yolo_latest" ]; then echo stamp=yes; else echo stamp=no; fi
`

// networkCall runs the launcher's network preflight block in a subshell, as the launcher would.
const networkCall = `source "$1/lib/common-pure.bash" || exit 90
export STUB_STATE=$2
SCRIPT_DIR=$2/front
CONTAINER_ENGINE=podman
NO_NETWORK_MODE=false
SELECTED_NETWORK=net-A
cd "$2" || exit 91
(
`

type probeWorld struct {
	*sshWorld
	state string
}

func newProbeWorld(t *testing.T) *probeWorld {
	t.Helper()

	w := &probeWorld{sshWorld: newSSHWorld(t)}
	w.state = filepath.Join(w.scratch, "state")

	if err := os.MkdirAll(filepath.Join(w.state, "front"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(w.state, "front", "claude-yolo"), []byte(probeFront), 0o700); err != nil {
		t.Fatal(err)
	}

	return w
}

// asked says which verbs the front was asked, one per line.
func (w *probeWorld) asked(t *testing.T) string {
	t.Helper()

	body, err := os.ReadFile(filepath.Join(w.state, "asked"))
	if os.IsNotExist(err) {
		return ""
	}

	if err != nil {
		t.Fatal(err)
	}

	return string(body)
}

func autoUpdateScript(t *testing.T) string {
	t.Helper()

	return launcherPart(t, "\nauto_update_claude_code() {", "\n}\n") + "\n" + updateCall
}

func TestTheLauncherActsOnTheVersionsTheFrontReads(t *testing.T) {
	t.Parallel()

	script := autoUpdateScript(t)

	for _, tc := range []struct {
		name    string
		env     []string
		want    []string
		wantNot []string
	}{
		{
			"equal versions are up to date and stamp the day",
			[]string{"STUB_VERSIONS=2.1.3 2.1.3"},
			[]string{"up to date (2.1.3)", "stamp=yes"},
			[]string{"build-called"},
		},
		{
			"behind with auto-update off offers the update, names both versions and stamps the day",
			[]string{"STUB_VERSIONS=2.0.0 2.1.3", "CCY_AUTO_UPDATE=0"},
			[]string{"2.0.0 → 2.1.3", "Auto-update disabled (CCY_AUTO_UPDATE=0)", "ccy --rebuild=claude", "stamp=yes"},
			[]string{"build-called"},
		},
		{
			"versions the front could not read say its words, skip the check, never say offline, and still stamp the day",
			[]string{"STUB_WORDS=the registry could not be reached: Could not resolve host"},
			[]string{"Could not resolve host", "Skipping the Claude Code update check for today", "rc=0\n", "stamp=yes"},
			[]string{"offline", "build-called"},
		},
		{
			"an image that would not run says why, skips the check and still stamps the day",
			[]string{"STUB_WORDS=claude --version in claude-yolo:latest failed"},
			[]string{"claude --version in claude-yolo:latest failed", "Skipping the Claude Code update check for today", "stamp=yes"},
			[]string{"offline"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newProbeWorld(t)

			res := w.run(script, tc.env, w.state)
			if res.code != 0 {
				t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout+res.stderr, tc.want, tc.wantNot)
		})
	}
}

func TestTheLauncherAFreshStampAsksTheFrontNothing(t *testing.T) {
	t.Parallel()

	script := autoUpdateScript(t)
	w := newProbeWorld(t)

	if err := os.MkdirAll(filepath.Join(w.state, "cache"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(w.state, "cache", "claude-yolo_latest"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	res := w.run(script, []string{"STUB_VERSIONS=1.0.0 2.0.0"}, w.state)
	if res.code != 0 {
		t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
	}

	expectText(t, res.stdout+res.stderr, []string{"rc=0\n", "stamp=yes"}, []string{"Checking for Claude Code updates"})

	if got := w.asked(t); got != "" {
		t.Errorf("the front was asked %q on a day already checked", got)
	}
}

func TestTheLauncherActsOnTheNetworkProbesAnswer(t *testing.T) {
	t.Parallel()

	block := launcherPart(t, "if [[ -n \"${CCY_SKIP_NETWORK_PREFLIGHT:-}\" ]]; then", "\nfi\n")
	script := networkCall + block + "\n)\nprintf 'rc=%s\\n' \"$?\"\n"

	for _, tc := range []struct {
		name    string
		env     []string
		want    []string
		wantNot []string
		asked   string
	}{
		{
			"a network that reaches the internet passes",
			[]string{"STUB_RC=0"},
			[]string{"has internet access", "rc=0\n"},
			[]string{"NETWORK ERROR", "Debugging steps"},
			"--check-network\n",
		},
		{
			"a probe that ran and found nothing is no internet, with the probe's words and the debugging guide, exit 1",
			[]string{"STUB_RC=4", "STUB_WORDS=wget said: bad address"},
			[]string{"wget said: bad address", "NETWORK ERROR: 'net-A' has no internet access", "Debugging steps:", "rc=1\n"},
			nil,
			"--check-network\n",
		},
		{
			"a probe that could not run is not no internet: it says so, gives no guide, exit 1",
			[]string{"STUB_RC=1", "STUB_WORDS=pull failed"},
			[]string{"pull failed", "The network check could not be run (above)", "nothing is known about 'net-A'", "rc=1\n"},
			[]string{"NETWORK ERROR", "no internet access", "Debugging steps"},
			"--check-network\n",
		},
		{
			"a named skip never asks the front",
			[]string{"CCY_SKIP_NETWORK_PREFLIGHT=1", "STUB_RC=4"},
			[]string{"Network preflight skipped (CCY_SKIP_NETWORK_PREFLIGHT set)", "rc=0\n"},
			[]string{"NETWORK ERROR"},
			"",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newProbeWorld(t)

			res := w.run(script, tc.env, w.state)
			if res.code != 0 {
				t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout+res.stderr, tc.want, tc.wantNot)

			if got := w.asked(t); got != tc.asked {
				t.Errorf("the front was asked %q, want %q", strings.TrimSpace(got), strings.TrimSpace(tc.asked))
			}
		})
	}
}
