package ccylaunch

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// The launch questions of lib/ssh-handling.bash, as scripts/test-ccy-compose-restore.bash asked
// them: no SSH key at all, a key whose passphrase did not open it, and GitHub over 443. Each takes
// its one safe answer where nobody can answer, and a person on a terminal is asked.

func TestComposeGithubOver443IsAnsweredYesUnaskedAndAPersonsNoIsNo(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		terminal bool
		answers  string
		env      []string
		wantRC   int
		want     []string
	}{
		{"no terminal says yes unasked", false, "", nil, 0, []string{"enabling 443 automatically"}},
		{"a restore on a terminal says yes unasked", true, "", []string{"CCY_UNATTENDED_LAUNCH=true"}, 0, []string{"enabling 443 automatically"}},
		{"a person's n is no", true, "n\n", nil, 1, []string{asked443}},
		{"a person's y is yes", true, "y\n", nil, 0, []string{asked443}},
		{"Enter is yes", true, "\n", nil, 0, []string{asked443}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newComposeWorld(t)

			var res bashResult
			if tc.terminal {
				res = w.onTerminal(sshCallRC, tc.answers, tc.env, "ccy_github_443_answer")
			} else {
				res = w.run(sshCallRC, tc.env, "ccy_github_443_answer")
			}

			// Where nobody can answer the question is never shown; where a person can, it is.
			var wantNot []string
			if !slices.Contains(tc.want, asked443) {
				wantNot = []string{asked443}
			}

			expectText(t, res.stdout+res.stderr, append(tc.want, "rc="+strconv.Itoa(tc.wantRC)), wantNot)
		})
	}
}

const asked443 = "Enable GitHub SSH over 443 for this session?"

const askedNoKey = "Press Enter to continue WITHOUT SSH key"

// sshCallRC runs the function named after the library root and says how it ended.
const sshCallRC = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/ssh-handling.bash" || exit 91
source "$1/lib/unattended-stop.bash" || exit 92
shift
"$@"
printf 'rc=%s\n' "$?"
`

// noKeyCall runs the launcher-side text of ssh-handling.bash that follows the "No SSH Keys
// Available" warning: the lifted block, then a line that says the launch went on.
const noKeyCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/unattended-stop.bash" || exit 92
%s
echo launch-went-on
`

func TestComposeNoSSHKeyAtAllCarriesOnWithoutOneAndAsksNobodyWhereNobodyCanAnswer(t *testing.T) {
	t.Parallel()

	text := claudeYoloFile(t, "lib", "ssh-handling.bash")
	start := "if ccy_launch_unattended; then\n            echo \"Nobody to ask (a restore, a restart or no terminal): continuing WITHOUT an SSH key.\""
	block := start + launcherSpan(t, text, start, "\n        fi\n") + "\nfi\n"
	script := strings.Replace(noKeyCall, "%s", block, 1)

	for _, tc := range []struct {
		name     string
		terminal bool
		answers  string
		env      []string
		want     []string
		wantNot  []string
	}{
		{
			"a restore carries on without a key, asking nothing", true, "",
			[]string{"CCY_UNATTENDED_LAUNCH=true"},
			[]string{"continuing WITHOUT an SSH key", "launch-went-on"},
			[]string{askedNoKey},
		},
		{
			"no terminal carries on without a key, asking nothing", false, "", nil,
			[]string{"continuing WITHOUT an SSH key", "launch-went-on"},
			[]string{askedNoKey},
		},
		{
			"a person is asked, and Enter carries on", true, "\n", nil,
			[]string{askedNoKey, "launch-went-on"},
			[]string{"continuing WITHOUT an SSH key"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newComposeWorld(t)

			var res bashResult
			if tc.terminal {
				res = w.onTerminal(script, tc.answers, tc.env)
			} else {
				res = w.run(script, tc.env)
			}

			if res.code != 0 {
				t.Fatalf("the launch did not go on: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout+res.stderr, tc.want, tc.wantNot)
		})
	}
}

func TestComposeAPassphraseThatDidNotOpenTheKeyStopsAnUnattendedLaunchByName(t *testing.T) {
	t.Parallel()

	w := newComposeWorld(t)

	if err := rootfs.WriteFile(filepath.Join(w.bin, "ssh-add"),
		[]byte("#!/usr/bin/env bash\necho \"$*\" >>\"$STUB_STATE/ssh-add-calls\"\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	res := w.run(sshCallRC, []string{
		"STUB_STATE=" + w.state,
		"CCY_PROBE_AGENT_SOCK=" + filepath.Join(w.scratch, "agent.sock"),
		"CCY_UNATTENDED_STOP_FILE=" + filepath.Join(w.state, "stopfile"),
	}, "_probe_agent_add_key", "/keys/project_a")

	expectText(t, res.stdout+res.stderr, []string{"Key not unlocked: /keys/project_a", "ssh-passphrase-retry"}, []string{"rc="})

	if res.code != 88 {
		t.Errorf("the launch ended with %d, want the unattended stop 88", res.code)
	}

	calls, err := os.ReadFile(filepath.Join(w.state, "ssh-add-calls"))
	if err != nil {
		t.Fatal(err)
	}

	if got := strings.Count(string(calls), "\n"); got != 1 {
		t.Errorf("ssh-add was tried %d times, want one try before the refusal", got)
	}

	stop, err := os.ReadFile(filepath.Join(w.state, "stopfile"))
	if err != nil || !strings.HasPrefix(string(stop), "ssh-passphrase-retry ") {
		t.Errorf("the stop file names %q (%v), want it to start with ssh-passphrase-retry", stop, err)
	}
}
