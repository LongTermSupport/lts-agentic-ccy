package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports scripts/test-ccy-restore-askpass.bash, the stage and the helper of the restore-only
// SSH_ASKPASS (lib/ssh-handling.bash) and the launcher's half that takes the passphrase file
// (lib/session-registry.bash). A session restored on a headless server unlocks its key with nobody
// at the keyboard: the passphrase lives in a file, a helper answers ssh-add's first question from
// it, and nothing else, so a wrong passphrase fails instead of being asked for for ever.

const askpassPassphrase = "fixture-restore-passphrase"

// restoreSourcing sources the two libraries the way the launcher does.
const restoreSourcing = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/ssh-handling.bash" || exit 91
source "$1/lib/session-registry.bash" || exit 93
`

// askpassStageCall stages a passphrase file ($3) under the runtime directory ($2) and says what the
// stage looks like.
const askpassStageCall = restoreSourcing + `export XDG_RUNTIME_DIR=$2
dir=$(ccy_restore_askpass_stage "$3") || exit 92
printf 'under=%s\n' "$([ "$(dirname "$dir")" = "$2" ] && echo yes || echo no)"
printf 'modes=%s %s %s\n' "$(stat -c %a "$dir")" "$(stat -c %a "$dir/pp")" "$(stat -c %a "$dir/askpass")"
if cmp -s "$3" "$dir/pp"; then echo copy=same; else echo copy=different; fi
if grep -q -F -- "$4" "$dir/askpass"; then echo helper-holds-passphrase=yes; else echo helper-holds-passphrase=no; fi
`

// askpassHelperCall runs the staged helper with one question ($4) and the passphrase file the
// environment names ($5, none when empty).
const askpassHelperCall = restoreSourcing + `export XDG_RUNTIME_DIR=$2
dir=$(ccy_restore_askpass_stage "$3") || exit 92
if [ -n "$5" ]; then export CCY_RESTORE_PP_FILE=$5; else unset CCY_RESTORE_PP_FILE; fi
"$dir/askpass" "$4" >"$2/answer.out" 2>"$2/answer.err"
rc=$?
printf 'rc=%s\nout=[%s]\nerr=[%s]\n' "$rc" "$(cat "$2/answer.out")" "$(cat "$2/answer.err")"
`

// askpassTakeCall is the launcher's call: the file named in the environment ($3, none when empty)
// on a launch that is a session restore ($2 true) or not.
const askpassTakeCall = restoreSourcing + `unset CCY_RESTORE_SSH_PASSPHRASE_FILE
if [ -n "$3" ]; then export CCY_RESTORE_SSH_PASSPHRASE_FILE=$3; fi
ccy_restore_passphrase_take "$2" >"$4/take.out" 2>&1
rc=$?
printf 'rc=%s\nfile=[%s]\nenv=[%s]\n' "$rc" "$RESTORE_SSH_PASSPHRASE_FILE" "${CCY_RESTORE_SSH_PASSPHRASE_FILE-unset}"
printf 'msg=[%s]\n' "$(cat "$4/take.out")"
`

// askpassFixture is a runtime directory and a passphrase file that only its owner can read.
type askpassFixture struct {
	world  *sshWorld
	xdg    string
	phrase string
}

func newAskpassFixture(t *testing.T) askpassFixture {
	t.Helper()

	world := newSSHWorld(t)
	xdg := filepath.Join(world.scratch, "xdg")

	if err := os.MkdirAll(xdg, 0o700); err != nil {
		t.Fatal(err)
	}

	phrase := filepath.Join(world.scratch, "restore-passphrase")

	if err := rootfs.WriteFile(phrase, []byte(askpassPassphrase+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	return askpassFixture{world: world, xdg: xdg, phrase: phrase}
}

func TestTheRestoreStageIsOwnerOnlyAndItsHelperHoldsNoPassphrase(t *testing.T) {
	t.Parallel()

	f := newAskpassFixture(t)

	res := f.world.run(askpassStageCall, nil, f.xdg, f.phrase, askpassPassphrase)
	if res.code != 0 {
		t.Fatalf("staging failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
	}

	for _, want := range []string{
		"under=yes\n",
		"modes=700 600 700\n",
		"copy=same\n",
		"helper-holds-passphrase=no\n",
	} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("the stage lacks %q: %s", want, res.stdout)
		}
	}
}

func TestTheRestoreHelperAnswersOnlyTheFirstPassphraseQuestion(t *testing.T) {
	t.Parallel()

	// A failed ${VAR:?} expansion ends the shell with a status the shell picks (2 in dash), so that
	// case only says it fails (the rc line is not rc=0); a refusal the helper makes itself exits 1.
	cases := []struct {
		name     string
		question string
		noFile   bool
		want     []string
		wantNot  []string
	}{
		{
			"the first question for a key gets the passphrase and nothing else",
			"Enter passphrase for /keys/id: ", false,
			[]string{"rc=0\n", "out=[" + askpassPassphrase + "]\n", "err=[]"},
			nil,
		},
		{
			"a retry means the passphrase was wrong and is refused",
			"Bad passphrase, try again for /keys/id: ", false,
			[]string{"rc=1\n", "out=[]\n", "not answering"},
			[]string{askpassPassphrase},
		},
		{
			"a host key question is refused",
			"Are you sure you want to continue connecting (yes/no)? ", false,
			[]string{"rc=1\n", "out=[]\n", "not answering"},
			[]string{askpassPassphrase},
		},
		{
			"no passphrase file named fails rather than answering empty",
			"Enter passphrase for /keys/id: ", true,
			[]string{"out=[]\n", "no passphrase file named"},
			[]string{"rc=0\n", askpassPassphrase},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAskpassFixture(t)

			named := f.phrase
			if tc.noFile {
				named = ""
			}

			res := f.world.run(askpassHelperCall, nil, f.xdg, f.phrase, tc.question, named)
			if res.code != 0 {
				t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			expectText(t, res.stdout, tc.want, tc.wantNot)
		})
	}
}

// expectText fails for each of want that out lacks and each of wantNot that it holds.
func expectText(t *testing.T, out string, want, wantNot []string) {
	t.Helper()

	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("the answer lacks %q: %s", w, out)
		}
	}

	for _, w := range wantNot {
		if strings.Contains(out, w) {
			t.Errorf("the answer holds %q: %s", w, out)
		}
	}
}

func TestTheLauncherTakesTheRestorePassphraseFileOnlyOnARestore(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		restore string
		set     bool
		want    []string
	}{
		{"an ordinary launch with nothing set takes nothing", "false", false, []string{"rc=0\n", "file=[]", "env=[unset]"}},
		{
			"the file named on a launch that is not a restore is refused", "false", true,
			[]string{"rc=1\n", "file=[]", "env=[unset]", "not a session restore"},
		},
		{"a restore takes the file and removes it from the environment", "true", true, []string{"rc=0\n", "file=[<file>]", "env=[unset]"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAskpassFixture(t)

			named := ""
			if tc.set {
				named = f.phrase
			}

			res := f.world.run(askpassTakeCall, nil, tc.restore, named, f.xdg)
			if res.code != 0 {
				t.Fatalf("the call failed: rc %d: %s%s", res.code, res.stdout, res.stderr)
			}

			want := make([]string, 0, len(tc.want))
			for _, w := range tc.want {
				want = append(want, strings.Replace(w, "<file>", f.phrase, 1))
			}

			expectText(t, res.stdout, want, nil)
		})
	}
}
