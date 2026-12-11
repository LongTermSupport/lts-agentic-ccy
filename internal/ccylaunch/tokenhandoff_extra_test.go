package ccylaunch

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Cases the review of the first port asked for: properties lib/token-handoff.bash claims that no
// earlier case proved (the system's id, a file with no newline, the writer's cleanup and the
// insulation order, and each documented base directory).

const handoffDieAfterGive = `source "$1/lib/token-handoff.bash" || exit 1
ccy_token_handoff_give || exit 1
printf %s "$CCY_GH_TOKEN_HANDOFF"
exit 3
`

const handoffDropCall = `source "$1/lib/token-handoff.bash" || exit 1
ccy_token_handoff_give || exit 1
dir=${CCY_GH_TOKEN_HANDOFF%/token}
trap - EXIT
ccy_token_handoff_drop
printf 'gone=%s var=%s\n' "$([ -e "$dir" ] && echo no || echo yes)" "${CCY_GH_TOKEN_HANDOFF-unset}"
`

// handoffInsulate stubs the tmux step the real launcher provides and prints what happened.
const handoffInsulate = `source "$1/lib/token-handoff.bash" || exit 1
ccy_tmux_insulate() { echo INSULATE; return 0; }
ccy_token_handoff_insulate project launcher
printf 'rc=%s GH_TOKEN=%s\n' "$?" "${GH_TOKEN-unset}"
`

// A PATH entry must not be able to plant an id that says the user is someone else.
func TestAPlantedIdOnPathCannotChangeWhoTheUserIs(t *testing.T) {
	w := newHandoffWorld(t)
	file := w.handoff("PlantI", 0o700, 0o600)

	fake := filepath.Join(w.scratch, "fakebin")
	if err := os.MkdirAll(fake, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(filepath.Join(fake, "id"), []byte("#!/bin/sh\necho 4242\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	got := w.take(file, "PATH="+fake+":"+os.Getenv("PATH"))
	if got.code != 0 || !strings.HasPrefix(got.stdout, "INNER GH_TOKEN="+w.token) {
		t.Fatalf("a genuine hand-off was refused under a planted id: exit %d, %q, %q", got.code, got.stdout, got.stderr)
	}
}

// A launcher before 3.99.13.17 wrote the token with no trailing newline; it is still taken.
func TestAHandoffFileWithNoTrailingNewlineIsTaken(t *testing.T) {
	w := newHandoffWorld(t)
	file := w.plant(filepath.Join(w.runtime, "ccy-gh-token.NoNewl"), w.token)

	got := w.take(file)
	if got.code != 0 || got.stdout != "INNER GH_TOKEN="+w.token+" HANDOFF=unset CHILD=unset/unset\n" {
		t.Fatalf("exit %d, %q, %q", got.code, got.stdout, got.stderr)
	}

	if got.stderr != "" {
		t.Errorf("a good file is taken without a word, got %q", got.stderr)
	}

	if left := w.leftInRuntime(); len(left) != 0 {
		t.Errorf("left in the runtime directory: %v", left)
	}
}

// Each documented base is taken from: the runtime directory and TMPDIR are covered elsewhere, and
// /tmp is the last resort.
func TestAHandoffUnderSlashTmpIsTaken(t *testing.T) {
	takeFromBase(t, "/tmp")
}

func TestAHandoffUnderTheUsersRunDirectoryIsTaken(t *testing.T) {
	base := "/run/user/" + strconv.Itoa(os.Getuid())
	if _, err := os.Stat(base); err != nil {
		if mkErr := os.MkdirAll(base, 0o700); mkErr != nil {
			t.Skipf("%s does not exist here and cannot be made: %v", base, mkErr)
		}

		t.Cleanup(func() {
			if rmErr := os.Remove(base); rmErr != nil {
				t.Error(rmErr)
			}
		})
	}

	takeFromBase(t, base)
}

// takeFromBase hands a token off through a directory of the exact shape the library makes (six
// characters after the dot) directly under base, and expects the inner launcher to take it with
// the runtime directory pointing elsewhere.
func takeFromBase(t *testing.T, base string) {
	t.Helper()

	w := newHandoffWorld(t)
	dir := filepath.Join(base, "ccy-gh-token."+fmt.Sprintf("%06d", os.Getpid()%1000000))

	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Skipf("cannot make a hand-off under %s: %v", base, err)
	}

	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})

	file := filepath.Join(dir, "token")
	if err := rootfs.WriteFile(file, []byte(w.token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got := w.take(file)
	if got.code != 0 || !strings.HasPrefix(got.stdout, "INNER GH_TOKEN="+w.token) {
		t.Fatalf("exit %d, %q, %q", got.code, got.stdout, got.stderr)
	}
}

// A launcher that dies before the file is taken must not leave a token on disk.
func TestALauncherThatDiesBeforeTheFileIsTakenLeavesNoTokenBehind(t *testing.T) {
	w := newHandoffWorld(t)

	got := w.bashIn(handoffDieAfterGive, w.environ("XDG_RUNTIME_DIR="+w.runtime, "GH_TOKEN="+w.token), w.lib)
	if got.code != 3 {
		t.Fatalf("exit %d, want 3: %q", got.code, got.stderr)
	}

	if !strings.HasPrefix(got.stdout, w.runtime+"/ccy-gh-token.") {
		t.Fatalf("the hand-off is not in the runtime directory: %q", got.stdout)
	}

	if left := w.leftInRuntime(); len(left) != 0 {
		t.Errorf("the EXIT trap left %v behind", left)
	}
}

func TestDroppingAHandoffRemovesItsDirectoryAndForgetsThePath(t *testing.T) {
	w := newHandoffWorld(t)

	got := w.bashIn(handoffDropCall, w.environ("XDG_RUNTIME_DIR="+w.runtime, "GH_TOKEN="+w.token), w.lib)
	if got.code != 0 || got.stdout != "gone=yes var=unset\n" {
		t.Fatalf("exit %d, %q, %q", got.code, got.stdout, got.stderr)
	}
}

// Insulation runs only after the token was handed off: when the hand-off cannot be written the
// launch ends there, and tmux is never started without it.
func TestInsulationDoesNotRunWhenTheHandoffCouldNotBeMade(t *testing.T) {
	w := newHandoffWorld(t)

	got := w.bashIn(handoffInsulate,
		w.environ("XDG_RUNTIME_DIR="+filepath.Join(w.scratch, "no-such-run"), "GH_TOKEN="+w.token), w.lib)
	if strings.Contains(got.stdout, "INSULATE") {
		t.Errorf("insulation ran without a hand-off: %q", got.stdout)
	}

	if !strings.Contains(got.stdout, "rc=1") || !strings.Contains(got.stderr, "cannot make a private directory") {
		t.Errorf("stdout %q, stderr %q; want rc=1 and the reason", got.stdout, got.stderr)
	}
}

// When insulation applies it is handed the token through the file, and the same launcher takes it
// back once insulation returns.
func TestInsulationHandsTheTokenOnAndTheLauncherTakesItBack(t *testing.T) {
	w := newHandoffWorld(t)

	got := w.bashIn(handoffInsulate, w.environ("XDG_RUNTIME_DIR="+w.runtime, "GH_TOKEN="+w.token), w.lib)
	if got.code != 0 || got.stdout != "INSULATE\nrc=0 GH_TOKEN="+w.token+"\n" {
		t.Fatalf("exit %d, %q, %q", got.code, got.stdout, got.stderr)
	}

	if left := w.leftInRuntime(); len(left) != 0 {
		t.Errorf("left in the runtime directory: %v", left)
	}
}
