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

// Both trampolines leave the record of a session marked kept while its launcher ran, and drop
// a mark left over from an earlier start of the name.
func TestBothTrampolinesLeaveARecordMarkedKeptWhileTheirLauncherRan(t *testing.T) {
	for twin, script := range map[string]func(rec string) string{
		"go":   func(rec string) string { return Trampoline(rec, "ccy-proj", "ccy") },
		"bash": func(rec string) string {
			return bashWithArgs(t, `ccy_registry_trampoline "$1" "$2" "$3"`, rec, "ccy-proj", "ccy")
		},
	} {
		for _, status := range []int{0, 1} {
			for name, during := range map[string]bool{"marked while running": true, "left from before": false} {
				t.Run(twin+" "+strconv.Itoa(status)+" "+name, func(t *testing.T) {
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
					if _, exited := errors.AsType[*execx.ExitError](err); err != nil && !exited {
						t.Fatal(err)
					}
					_, statErr := os.Stat(rec)
					if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
						t.Fatal(statErr)
					}
					// The Go trampoline keeps every failed launch's record, marked or not.
					want := during || (twin == "go" && status != 0)
					if kept := statErr == nil; kept != want {
						t.Fatalf("record kept %v, want %v", kept, want)
					}
				})
			}
		}
	}
}
