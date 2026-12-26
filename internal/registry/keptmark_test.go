package registry

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// keptAfterMark runs script over a launcher ending with status and says whether the record
// stays. With during, the launcher puts the mark there while it runs; without, the mark is left
// over from before the start.
func keptAfterMark(t *testing.T, script func(rec string) string, status int, during bool) bool {
	t.Helper()
	dir := t.TempDir()
	store := New(filepath.Join(dir, "sessions"))
	if err := os.MkdirAll(filepath.Join(dir, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	rec := filepath.Join(dir, "sessions", "ccy-proj")
	if err := os.WriteFile(rec, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkKept("ccy-proj"); err != nil {
		t.Fatal(err)
	}
	marks, staged := filepath.Join(dir, keptDir), filepath.Join(dir, "staged")
	launcher := "exit " + strconv.Itoa(status)
	if during {
		// The mark MarkKept made is set aside, for the launcher to put back.
		if err := os.Rename(marks, staged); err != nil {
			t.Fatal(err)
		}
		launcher = `mv "$1" "$2"; ` + launcher
	}
	_, err := execx.OS{}.Run(context.Background(), execx.Cmd{
		Name: "bash", Args: []string{"-c", script(rec), "ccy-tmux", "sh", "-c", launcher, "sh", staged, marks},
		Stdin: strings.NewReader("\n"),
	})
	exitErr, exited := errors.AsType[*execx.ExitError](err)
	if err != nil && (!exited || exitErr.Code != status) {
		t.Fatal(err)
	}
	_, err = os.Stat(rec)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

// Both trampolines leave the record of a session marked kept while its launcher ran, and drop
// a mark left over from an earlier start of the name.
func TestBothTrampolinesLeaveARecordMarkedKeptWhileTheirLauncherRan(t *testing.T) {
	twins := map[string]func(rec string) string{
		"go": func(rec string) string { return Trampoline(rec, "ccy-proj", "ccy") },
		"bash": func(rec string) string {
			return bashWithArgs(t, `ccy_registry_trampoline "$1" "$2" "$3"`, rec, "ccy-proj", "ccy")
		},
	}
	for twin, script := range twins {
		for _, status := range []int{0, 1} {
			// The Go trampoline keeps every failed launch's record, marked or not.
			keptAnyway := twin == "go" && status != 0
			t.Run(twin+" "+strconv.Itoa(status), func(t *testing.T) {
				if !keptAfterMark(t, script, status, true) {
					t.Error("marked while running: the record was removed")
				}
				if got := keptAfterMark(t, script, status, false); got != keptAnyway {
					t.Errorf("left from before: record kept %v, want %v", got, keptAnyway)
				}
			})
		}
	}
}
