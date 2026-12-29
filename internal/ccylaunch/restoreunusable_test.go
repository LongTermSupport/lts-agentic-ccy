package ccylaunch

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports scripts/test-ccy-restore-askpass.bash: the launcher refuses a passphrase file it cannot use,
// an ordinary launch's ssh-add is given no askpass, and the container's ssh-add unlocks a real key
// through the staged helper.

func TestTheLauncherRefusesAnUnusableRestorePassphraseFile(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		content string
		mode    fs.FileMode
		absent  bool
		want    []string
	}{
		{"a file that is not there is named", "", 0, true, []string{"rc=1\n", "no-such-file", "is missing"}},
		{"a file others can read is refused", askpassPassphrase + "\n", 0o644, false, []string{"rc=1\n", "has mode 644"}},
		{"an empty file is refused", "", 0o600, false, []string{"rc=1\n", "unreadable or empty"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAskpassFixture(t)
			file := filepath.Join(f.world.scratch, "no-such-file")

			if !tc.absent {
				file = filepath.Join(f.world.scratch, "unusable-pp")
				if err := rootfs.WriteFile(file, []byte(tc.content), 0o600); err != nil {
					t.Fatal(err)
				}

				// The umask would narrow the mode the file is created with, so it is set after.
				if err := os.Chmod(file, tc.mode); err != nil {
					t.Fatal(err)
				}
			}

			res := f.world.run(askpassTakeCall, nil, "true", file, f.xdg)
			if res.code != 0 {
				t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout, tc.want, []string{askpassPassphrase})
		})
	}
}

const ordinaryAddKeyCall = restoreSourcing + `ssh-add() {
    printf 'askpass=%s\nrequire=%s\nppfile=%s\n' "${SSH_ASKPASS:-unset}" "${SSH_ASKPASS_REQUIRE:-unset}" "${CCY_RESTORE_PP_FILE:-unset}"
}
CCY_PROBE_AGENT_SOCK=$2/none
_probe_agent_add_key /keys/id
`

func TestAnOrdinaryLaunchsSSHAddIsGivenNoAskpass(t *testing.T) {
	t.Parallel()

	f := newAskpassFixture(t)

	res := f.world.bashIn(ordinaryAddKeyCall, f.world.environ("HOME="+f.world.scratch), f.world.lib, f.xdg)
	if res.code != 0 {
		t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
	}

	expectText(t, res.stdout, []string{"askpass=unset\n", "require=unset\n", "ppfile=unset\n"}, nil)
}

// entrypointRealAgentCall stages the helper as the launcher does, then runs the entrypoint's own
// ssh-add function against a real agent and says what the agent ended up holding.
const entrypointRealAgentCall = restoreSourcing + `export XDG_RUNTIME_DIR=$2
dir=$(ccy_restore_askpass_stage "$3") || exit 92
agent=$(ssh-agent -s)
SSH_AUTH_SOCK=$(printf '%s' "$agent" | grep -oP 'SSH_AUTH_SOCK=\K[^;]+')
SSH_AGENT_PID=$(printf '%s' "$agent" | grep -oP 'SSH_AGENT_PID=\K[0-9]+')
export SSH_AUTH_SOCK
restore_askpass_ssh_add "$dir" "$4" >"$2/add.out" 2>&1
printf 'rc=%s\n' "$?"
if ssh-add -l >/dev/null 2>&1; then echo agent=holds-a-key; else echo agent=empty; fi
printf 'after=%s|%s|%s\n' "${SSH_ASKPASS:-unset}" "${SSH_ASKPASS_REQUIRE:-unset}" "${CCY_RESTORE_PP_FILE:-unset}"
printf 'add-output=[%s]\n' "$(cat "$2/add.out")"
kill "$SSH_AGENT_PID"
`

func TestTheEntrypointUnlocksARealKeyThroughTheStagedHelper(t *testing.T) {
	t.Parallel()

	f := newAskpassFixture(t)
	key := lockedKey(t, f.world.scratch, "locked", askpassPassphrase)

	res := f.world.bashIn(entrypointAskpass(t)+entrypointRealAgentCall, f.world.environ("HOME="+f.world.scratch), f.world.lib, f.xdg, f.phrase, key)
	if res.code != 0 {
		t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
	}

	expectText(t, res.stdout, []string{"rc=0\n", "agent=holds-a-key\n", "after=unset|unset|unset\n"}, []string{askpassPassphrase})
}
