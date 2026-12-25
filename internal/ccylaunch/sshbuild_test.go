package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports scripts/test-ccy-ssh-handling.bash, batch 2c: a key forwarded through ccy's one-key agent
// is probed as itself and never mounted as a file, a forwarded key GitHub refuses prints the
// one-key agent's log, and an unattended 443 fallback with no answer is an unattended stop.

const sshBuildCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/ssh-handling.bash" || exit 91
source "$1/lib/ssh-alias.bash" || exit 95
source "$1/lib/unattended-stop.bash" || exit 92
shift
command_exists() { command -v "$1" >/dev/null; }
cd "$BUILD_CWD" || exit 93
SSH_KEYS=("$@")
CCY_AGENT_FILTER_KEYS=()
for k in $BUILD_FILTER; do CCY_AGENT_FILTER_KEYS+=("$k"); done
CCY_AGENT_FILTER_SOCK=$BUILD_SOCK
CCY_AGENT_FILTER_DIR=$BUILD_DIR
CCY_SSH_ALIAS_KEYS=()
for k in ${BUILD_ALIAS_KEYS:-}; do CCY_SSH_ALIAS_KEYS+=("$k"); done
CCY_SELINUX_MODE=off
export GH_TOKEN=fixture-not-a-real-one
build_ssh_mounts_and_validate ccy </dev/null >"$BUILD_OUT" 2>&1
rc=$?
printf 'rc=%s\nforwarded=%s\npaths=%s\nmounts=%s\nopts=%s\n' "$rc" "$SSH_AGENT_FORWARDED" \
    "${#SSH_KEY_PATHS[@]}" "${#SSH_MOUNTS[@]}" "${SSH_RUN_OPTS[*]}"
`

type buildWorld struct {
	*sshWorld
	alpha, locked1, locked2 string
	cwd, sock, dir, out     string
}

func newBuildWorld(t *testing.T) *buildWorld {
	t.Helper()

	b := &buildWorld{sshWorld: newSSHWorld(t)}
	b.cwd = filepath.Join(b.scratch, "norepo")
	b.dir = filepath.Join(b.scratch, "filter-dir")
	b.sock = filepath.Join(b.scratch, "filter.sock")
	b.out = filepath.Join(b.scratch, "build.out")

	for _, d := range []string{b.cwd, b.dir, filepath.Join(b.scratch, "stopped")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	b.alpha = filepath.Join(b.keys, "project_b")
	b.locked1 = filepath.Join(b.keys, "project_a")
	b.locked2 = filepath.Join(b.scratch, "locked_key_2")

	if err := rootfs.WriteFile(b.locked2, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	// gh is only looked for, never run: a caller GH_TOKEN is used as it is.
	if err := rootfs.WriteFile(filepath.Join(b.bin, "gh"), []byte("#!/bin/sh\necho unexpected gh >&2\nexit 99\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	return b
}

func (b *buildWorld) build(extra []string, filter []string, keys ...string) (bashResult, string) {
	b.t.Helper()

	got := b.run(sshBuildCall, append([]string{
		"BUILD_CWD=" + b.cwd, "BUILD_FILTER=" + strings.Join(filter, " "), "BUILD_SOCK=" + b.sock,
		"BUILD_DIR=" + b.dir, "BUILD_OUT=" + b.out,
	}, extra...), keys...)

	return got, fileText(b.t, b.out)
}

func TestAForwardedKeyIsProbedAsItselfThroughTheOneKeyAgent(t *testing.T) {
	t.Parallel()

	b := newBuildWorld(t)
	argv := filepath.Join(b.scratch, "probe.argv")

	if err := rootfs.WriteFile(argv, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	got := b.run(sshCallGlobalsNone, []string{
		"BUILD_FILTER=" + b.locked1, "BUILD_SOCK=" + b.sock, "STUB_SSH_ARGV_LOG=" + argv,
		greeting("person"),
	}, "_github_probe_identity", b.locked1, "github.com", "22")

	if got.stdout != "person\n" {
		t.Errorf("identity %q, want person (stderr %q)", got.stdout, got.stderr)
	}

	words := strings.Split(fileText(t, argv), "\n")
	has := func(w string) bool {
		for _, x := range words {
			if x == w {
				return true
			}
		}

		return false
	}

	for _, want := range []string{"IdentityAgent=" + b.sock, "IdentitiesOnly=yes", "BatchMode=yes", b.locked1} {
		if !has(want) {
			t.Errorf("the probe never passed %q to ssh: %q", want, words)
		}
	}
}

// sshCallGlobalsNone marks the keys in BUILD_FILTER as forwarded by the one-key agent, then runs
// the words given.
const sshCallGlobalsNone = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/ssh-handling.bash" || exit 91
source "$1/lib/ssh-alias.bash" || exit 95
source "$1/lib/unattended-stop.bash" || exit 92
shift
CCY_AGENT_FILTER_KEYS=("$BUILD_FILTER")
CCY_AGENT_FILTER_SOCK=$BUILD_SOCK
"$@"
`

// An alias's key is mounted like any key, but it is not one of the container's agent identities
// (SSH_KEY_PATHS): the entrypoint loads those into the agent, or lists them under Host github.com,
// and a deploy key there would be offered to every connection, ahead of the account key.
func TestAnAliasKeyIsMountedButNotListedForTheContainersAgent(t *testing.T) {
	t.Parallel()

	b := newBuildWorld(t)

	got, out := b.build([]string{greeting("owner/repo"), "BUILD_ALIAS_KEYS=" + b.alpha}, nil, b.locked1, b.alpha)

	for _, want := range []string{"rc=0", "forwarded=0", "paths=1", "mounts=4"} {
		if !strings.Contains("\n"+got.stdout, "\n"+want+"\n") {
			t.Errorf("no %q in %q (output %q)", want, got.stdout, out)
		}
	}
}

func TestForwardedKeysAreMountedAsTheOneKeyAgentAndNotAsFiles(t *testing.T) {
	t.Parallel()

	b := newBuildWorld(t)

	got, out := b.build([]string{greeting("owner/repo")}, []string{b.locked1, b.locked2}, b.locked1, b.locked2, b.alpha)

	for _, want := range []string{
		"rc=0", "forwarded=1", "paths=1", "mounts=2",
		"opts=-v " + b.sock + ":/run/ccy/ssh-agent -e SSH_AUTH_SOCK=/run/ccy/ssh-agent --security-opt label=disable",
	} {
		if !strings.Contains("\n"+got.stdout, "\n"+want+"\n") {
			t.Errorf("no %q in %q (output %q)", want, got.stdout, out)
		}
	}

	if !strings.Contains(out, "from your ssh-agent") || strings.Contains(out, "Enter passphrase") {
		t.Errorf("the forwarded keys are not named as from the agent, or a passphrase was asked: %q", out)
	}
}

func TestAForwardedKeyThatDoesNotAuthenticateFailsAndPrintsTheOneKeyAgentsLog(t *testing.T) {
	t.Parallel()

	b := newBuildWorld(t)

	if err := rootfs.WriteFile(filepath.Join(b.dir, "log"),
		[]byte("ccy ssh-agent filter: upstream agent fixture.sock: message not completed within 30.0s\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, out := b.build([]string{"STUB_GREETING=git@github.com: Permission denied (publickey)."}, []string{b.locked1}, b.locked1)

	if !strings.Contains(got.stdout, "rc=1\n") || !strings.Contains(out, "message not completed within 30.0s") {
		t.Errorf("rc/log: %q / %q", got.stdout, out)
	}
}

// Port 22 refuses the key and the 443 fallback is the probe that hangs, so the fallback's status
// must not be lost: it is an unattended stop (88) with its reason written down.
func TestAnUnattended443FallbackProbeWithNoAnswerEndsTheLaunchAsAnUnattendedStop(t *testing.T) {
	t.Parallel()

	b := newBuildWorld(t)
	stop := filepath.Join(b.scratch, "stopped", "probe")

	got, out := b.build([]string{
		"CCY_UNATTENDED_LAUNCH=true", "CCY_UNATTENDED_PROBE_SECONDS=2", "STUB_SSH_HANG=30",
		"STUB_SSH_HANG_TARGET=git@ssh.github.com", "CCY_UNATTENDED_STOP_FILE=" + stop,
		"STUB_GREETING=git@github.com: Permission denied (publickey).",
	}, nil, b.alpha)

	if got.code != 88 {
		t.Fatalf("exit %d, want 88 (stdout %q, output %q)", got.code, got.stdout, out)
	}

	if !strings.HasPrefix(fileText(t, stop), "github-probe-unanswered ") {
		t.Errorf("stop reason %q", fileText(t, stop))
	}
}
