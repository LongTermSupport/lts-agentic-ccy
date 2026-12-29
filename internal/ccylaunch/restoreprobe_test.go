package ccylaunch

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// Ports scripts/test-ccy-restore-askpass.bash, the restore probe (_probe_unlock_keys in
// lib/ssh-handling.bash): on a session restore every selected key is unlocked into a private
// ssh-agent through askpass with nobody asked, or the launch fails there, loudly, and in either
// case no copy of the passphrase is left behind.

// probeCall runs the probe as the launcher does: the passphrase file the restore named ($3, none
// when empty), one key ($4), a runtime directory ($2) and a real ssh-agent. It then says what the
// agent holds, whether a stage is left, and what the probe printed. command_exists is the one
// function of lib/common.bash the probe uses, restated here because that library will not load
// without a container engine.
const probeCall = restoreSourcing + `command_exists() { command -v "$1" &> /dev/null; }
export XDG_RUNTIME_DIR=$2
RESTORE_SSH_PASSPHRASE_FILE=$3
SSH_KEYS=("$4")
SSH_AGENT_SENTINEL=__agent__
ccy_agent_filter_forwards() { return 1; }
_probe_unlock_keys ccy >"$2/probe.out" 2>&1
rc=$?
if [ -n "$CCY_PROBE_AGENT_SOCK" ] && SSH_AUTH_SOCK=$CCY_PROBE_AGENT_SOCK ssh-add -l >/dev/null 2>&1; then
    echo agent=holds-a-key
elif [ -n "$CCY_PROBE_AGENT_SOCK" ]; then
    echo agent=empty
else
    echo agent=none
fi
_probe_agent_stop
printf 'rc=%s\nstage-left=%s\n' "$rc" "$(find "$2" -maxdepth 1 -name 'ccy-askpass.*' | wc -l)"
printf 'probe=[%s]\n' "$(cat "$2/probe.out")"
`

// containerStageCall stages the container's copy ($3 names the passphrase file, $4 the SELinux
// mode) and says what went into the engine's options and the environment.
const containerStageCall = restoreSourcing + `export XDG_RUNTIME_DIR=$2
CCY_SELINUX_MODE=$4
SSH_RUN_OPTS=(-v /keep/this:/mount)
ccy_restore_askpass_container "$3" || exit 92
printf 'opts=%s\n' "${SSH_RUN_OPTS[*]}"
printf 'dir-is-staged=%s\n' "$([ -x "$CCY_RESTORE_ASKPASS_DIR/askpass" ] && echo yes || echo no)"
printf 'exported=%s\n' "$(env | grep -c -E 'SSH_ASKPASS|CCY_RESTORE_PP_FILE')"
printf 'opts-hold-passphrase=%s\n' "$(printf '%s' "${SSH_RUN_OPTS[*]}" | grep -c -F -- "$(cat "$3")")"
`

func TestTheContainerStageIsMountedAloneKeepsTheOtherOptionsAndExportsNothing(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, selinux string
		want          []string
	}{
		{"without SELinux the mount has no relabel", "off", []string{"/run/ccy/restore-askpass\n"}},
		{"with SELinux the mount is relabelled", "on", []string{"/run/ccy/restore-askpass:Z\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAskpassFixture(t)

			res := f.world.run(containerStageCall, nil, f.xdg, f.phrase, tc.selinux)
			if res.code != 0 {
				t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout,
				append(tc.want, "opts=-v /keep/this:/mount -v ", "dir-is-staged=yes\n", "exported=0\n", "opts-hold-passphrase=0\n"),
				[]string{askpassPassphrase})
		})
	}
}

// lockedKey is an encrypted key in the fixture's scratch directory.
func lockedKey(t *testing.T, dir, name, passphrase string) string {
	t.Helper()

	path := filepath.Join(dir, name)

	out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", passphrase, "-C", "fixture", "-f", path).CombinedOutput()
	if err != nil {
		t.Fatalf("ssh-keygen: %v: %s", err, out)
	}

	return path
}

func TestTheRestoreProbeUnlocksTheKeyUnattendedAndLeavesNoPassphraseCopy(t *testing.T) {
	t.Parallel()

	f := newAskpassFixture(t)
	key := lockedKey(t, f.world.scratch, "locked", askpassPassphrase)

	res := f.world.bashIn(probeCall, f.world.environ("HOME="+f.world.scratch), f.world.lib, f.xdg, f.phrase, key)
	if res.code != 0 {
		t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
	}

	expectText(t, res.stdout, []string{"rc=0\n", "agent=holds-a-key\n", "stage-left=0\n"}, []string{askpassPassphrase})
}

func TestTheRestoreProbeFailsOnAKeyThePassphraseDoesNotOpen(t *testing.T) {
	t.Parallel()

	f := newAskpassFixture(t)
	key := lockedKey(t, f.world.scratch, "other-locked", "a-different-passphrase")

	res := f.world.bashIn(probeCall, f.world.environ("HOME="+f.world.scratch), f.world.lib, f.xdg, f.phrase, key)
	if res.code != 0 {
		t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
	}

	expectText(t, res.stdout,
		[]string{"rc=1\n", "agent=empty\n", "stage-left=0\n", "Could not unlock SSH key: " + key},
		[]string{askpassPassphrase, "a-different-passphrase"})
}

func TestTheRestoreProbeWithTheFileGoneFailsBeforeAskingAnything(t *testing.T) {
	t.Parallel()

	f := newAskpassFixture(t)
	key := lockedKey(t, f.world.scratch, "locked", askpassPassphrase)
	gone := filepath.Join(f.world.scratch, "no-such-passphrase-file")

	res := f.world.bashIn(probeCall, f.world.environ("HOME="+f.world.scratch), f.world.lib, f.xdg, gone, key)
	if res.code != 0 {
		t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
	}

	expectText(t, res.stdout, []string{"rc=1\n", "agent=none\n", "stage-left=0\n", gone}, []string{askpassPassphrase})
}

func TestAnOrdinaryLaunchWithNoTerminalUnlocksNothingAndStagesNoPassphrase(t *testing.T) {
	t.Parallel()

	f := newAskpassFixture(t)
	key := lockedKey(t, f.world.scratch, "locked", askpassPassphrase)

	res := f.world.bashIn(probeCall, f.world.environ("HOME="+f.world.scratch), f.world.lib, f.xdg, "", key)
	if res.code != 0 {
		t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
	}

	expectText(t, res.stdout, []string{"rc=0\n", "agent=none\n", "stage-left=0\n"}, []string{askpassPassphrase})
}
