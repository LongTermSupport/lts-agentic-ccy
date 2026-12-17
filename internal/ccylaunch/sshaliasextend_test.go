package ccylaunch

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
)

// lib/ssh-alias.bash hands the launch's aliases to _ccy-ssh-alias and takes the stanzas and pins
// back. These cases run the real library against a stub command placed first on PATH.

const extendCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/ssh-handling.bash" || exit 92
source "$1/lib/ssh-alias.bash" || exit 91
CCY_AGENT_FILTER_KEYS=()
[ -z "${FILTERED:-}" ] || CCY_AGENT_FILTER_KEYS=("$FILTERED")
SSH_KEYS=(/keys/main /keys/a)
SSH_CONFIG_EXTRA_B64=project
SSH_KNOWN_HOSTS_PINS=""
GITHUB_ALIAS_HOST=${PROJECT_ALIAS:-}
ccy_ssh_alias_extend
rc=$?
printf 'rc=%s\nb64=%s\npins=%s\n' "$rc" "$SSH_CONFIG_EXTRA_B64" "$SSH_KNOWN_HOSTS_PINS"
`

// aliasStub records its arguments and answers compose with one fixed line.
const aliasStub = `#!/usr/bin/env bash
printf '%s\n' "$@" >"$STUB_ARGV"
printf 'stanzas\tssh.github.com:443\n'
`

// extended is what the library printed, and the arguments the command was run with.
type extended struct{ out, argv string }

func runExtend(t *testing.T, withCommand bool, env ...string) extended {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o750); err != nil {
		t.Fatal(err)
	}
	if withCommand {
		if err := os.WriteFile(filepath.Join(bin, "_ccy-ssh-alias"), []byte(aliasStub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	argvFile := filepath.Join(dir, "argv")
	cmd := exec.Command("bash", "-c", extendCall, "bash", filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-yolo"))
	cmd.Env = append([]string{"PATH=" + bin + ":/usr/bin:/bin", "STUB_ARGV=" + argvFile}, env...)
	raw, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	recorded, readErr := os.ReadFile(filepath.Clean(argvFile))
	if readErr != nil && !os.IsNotExist(readErr) {
		t.Fatal(readErr)
	}
	return extended{out: string(raw), argv: string(recorded)}
}

func TestALaunchWithNoAliasNeverReachesTheCommand(t *testing.T) {
	got := runExtend(t, false)
	if !strings.Contains(got.out, "rc=0\nb64=project\npins=\n") || got.argv != "" {
		t.Fatalf("%+v", got)
	}
}

func TestAnAliasWithTheCommandMissingStopsTheLaunchNamingTheCommand(t *testing.T) {
	got := runExtend(t, false, "CCY_SSH_ALIASES=deploy-a")
	if !strings.Contains(got.out, "rc=1\n") || !strings.Contains(got.out, "_ccy-ssh-alias is not installed") || !strings.Contains(got.out, "b64=project\n") {
		t.Fatalf("%+v", got)
	}
}

func TestAnAliasTakesTheStanzasAndPinsTheCommandAnswers(t *testing.T) {
	got := runExtend(t, true, "CCY_SSH_ALIASES=deploy-a", "PROJECT_ALIAS=proj")
	if !strings.Contains(got.out, "rc=0\nb64=stanzas\npins=ssh.github.com:443\n") {
		t.Fatalf("%+v", got)
	}
	if want := "compose\n--project\nproj\n--keys\n/keys/main\n/keys/a\n"; got.argv != want {
		t.Fatalf("argv %q, want %q", got.argv, want)
	}
}

// A key the one-key agent forwards is never a file in the container, so the command is given an
// empty entry in its place: the position stays the key's name and the command refuses the alias.
func TestAKeyTheAgentForwardsIsPassedAsEmptyNotAsAFile(t *testing.T) {
	got := runExtend(t, true, "CCY_SSH_ALIASES=deploy-a", "FILTERED=/keys/a")
	if want := "compose\n--project\n\n--keys\n/keys/main\n\n"; got.argv != want {
		t.Fatalf("argv %q, want %q", got.argv, want)
	}
}

func TestSELinuxStagingIsPassedOnToTheCommand(t *testing.T) {
	got := runExtend(t, true, "CCY_SSH_ALIASES=deploy-a", "CCY_SELINUX_MODE=enforcing")
	if !strings.Contains(got.argv, "--selinux\n--keys\n") {
		t.Fatalf("%+v", got)
	}
}
