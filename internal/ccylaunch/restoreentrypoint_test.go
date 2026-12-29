package ccylaunch

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Ports scripts/test-ccy-restore-askpass.bash, the container's side: the entrypoint runs ssh-add
// through the staged helper for its own run only, then removes the copy before Claude starts.

// entrypointAskpass is the two functions of the entrypoint under test, lifted as written.
func entrypointAskpass(t *testing.T) string {
	t.Helper()

	entrypoint := fileText(t, filepath.Join(launcherDir(t), "entrypoint.sh"))

	return "restore_askpass_ssh_add() {" + between(t, entrypoint, "\nrestore_askpass_ssh_add() {", "\n}\n") + "\n}\n" +
		"restore_askpass_finish() {" + between(t, entrypoint, "\nrestore_askpass_finish() {", "\n}\n") + "\n}\n"
}

// entrypointSSHAddCall runs restore_askpass_ssh_add against a stub ssh-add that records what the
// real one would have been given, then says whether the shell itself was left holding the variable.
const entrypointSSHAddCall = `ssh-add() {
    printf 'key=%s\n' "$1"
    printf 'askpass=%s\n' "${SSH_ASKPASS:-unset}"
    printf 'require=%s\n' "${SSH_ASKPASS_REQUIRE:-unset}"
    printf 'ppfile=%s\n' "${CCY_RESTORE_PP_FILE:-unset}"
    printf 'stdin=%s\n' "$(readlink -f /dev/stdin)"
}
restore_askpass_ssh_add "$2" /keys/id
printf 'after-askpass=%s\n' "${SSH_ASKPASS:-unset}"
printf 'after-ppfile=%s\n' "${CCY_RESTORE_PP_FILE:-unset}"
`

func TestTheEntrypointAddsEachKeyThroughTheHelperForItsOwnRunOnly(t *testing.T) {
	t.Parallel()

	lifted := entrypointAskpass(t)

	for _, tc := range []struct {
		name   string
		staged bool
		want   []string
		wantNo []string
	}{
		{
			"a restore's staged helper answers the one ssh-add and nothing else",
			true,
			[]string{"key=/keys/id\n", "askpass=<dir>/askpass\n", "require=force\n", "ppfile=<dir>/pp\n", "stdin=/dev/null\n", "after-askpass=unset\n", "after-ppfile=unset\n"},
			nil,
		},
		{
			"an ordinary launch finds no helper and runs ssh-add plain",
			false,
			[]string{"key=/keys/id\n", "askpass=unset\n", "require=unset\n", "ppfile=unset\n", "after-askpass=unset\n"},
			[]string{"stdin=/dev/null\n"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAskpassFixture(t)
			dir := filepath.Join(f.world.scratch, "mount")

			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}

			if tc.staged {
				for _, name := range []string{"askpass", "pp"} {
					if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}

			res := f.world.run(lifted+entrypointSSHAddCall, nil, dir)
			if res.code != 0 {
				t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout, expandDir(tc.want, dir), tc.wantNo)
		})
	}
}

// expandDir puts the directory where the wants say <dir>.
func expandDir(wants []string, dir string) []string {
	out := make([]string, 0, len(wants))

	for _, w := range wants {
		out = append(out, strings.ReplaceAll(w, "<dir>", dir))
	}

	return out
}

const entrypointFinishCall = `restore_askpass_finish "$2"
restore_askpass_finish "$2"
printf 'pp=%s askpass=%s dir=%s\n' "$([ -e "$2/pp" ] && echo left || echo gone)" "$([ -e "$2/askpass" ] && echo left || echo gone)" "$([ -d "$2" ] && echo kept || echo gone)"
`

func TestTheEntrypointRemovesThePassphraseCopyAndTheHelperBeforeClaudeStartsAndMayRunTwice(t *testing.T) {
	t.Parallel()

	f := newAskpassFixture(t)
	dir := filepath.Join(f.world.scratch, "mount")

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"askpass", "pp"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	res := f.world.run(entrypointAskpass(t)+entrypointFinishCall, nil, dir)
	if res.code != 0 {
		t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
	}

	expectText(t, res.stdout, []string{"pp=gone askpass=gone dir=kept\n"}, nil)
}

// The launcher mounts the stage where the entrypoint looks for it; each names the path on its own.
func TestTheLauncherAndTheEntrypointNameTheSameRestoreMountPath(t *testing.T) {
	t.Parallel()

	path := regexp.MustCompile(`(?m)^(?:CCY_)?RESTORE_ASKPASS_MOUNT="?([^"\n]+)"?$`)

	entrypoint := path.FindStringSubmatch(fileText(t, filepath.Join(launcherDir(t), "entrypoint.sh")))
	launcher := path.FindStringSubmatch(fileText(t, filepath.Join(launcherDir(t), "lib", "ssh-handling.bash")))

	if entrypoint == nil || launcher == nil {
		t.Fatalf("a side names no mount path: entrypoint %v, launcher %v", entrypoint, launcher)
	}

	if entrypoint[1] != launcher[1] {
		t.Errorf("the entrypoint looks in %s, the launcher mounts at %s", entrypoint[1], launcher[1])
	}
}
