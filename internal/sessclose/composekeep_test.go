package sessclose

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// startPane runs a session's trampoline over a launcher that waits at its question, and returns
// once the launcher is running. The returned func answers the question and waits for the pane.
func (w *world) startPane(name, file string) (answer func()) {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testbound.Wait)
	w.t.Cleanup(cancel)
	started := filepath.Join(w.t.TempDir(), "started")
	stdin, keys := io.Pipe()
	ended := make(chan error, 1)
	go func() {
		_, err := execx.OS{}.Run(ctx, execx.Cmd{
			Name:  "bash",
			Args:  []string{"-c", registry.Trampoline(file, name, "ccy"), "ccy-tmux", "sh", "-c", `: >"$1"; read -r line`, "sh", started},
			Stdin: stdin,
		})
		ended <- err
	}()
	for waiting := testbound.Polling(); ; time.Sleep(10 * time.Millisecond) {
		_, err := os.Stat(started)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrNotExist) || !waiting() {
			w.t.Fatalf("the pane's launcher did not start: %v", err)
		}
	}
	return func() {
		w.t.Helper()
		if _, err := io.WriteString(keys, "n\n"); err != nil {
			w.t.Fatal(err)
		}
		if err := keys.Close(); err != nil {
			w.t.Fatal(err)
		}
		if err := <-ended; err != nil {
			w.t.Fatal(err)
		}
	}
}

// issue 104: a close that leaves the pane at "Stop compose services?" keeps the session's record
// when that question is answered later, unless the close was asked to retire the session.
func TestTheComposeQuestionAnsweredAfterACloseLeavesTheRecordUnlessRetired(t *testing.T) {
	for name, retire := range map[string]bool{"kept": false, "retired": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "ccy-proj")
			w.record("ccy-proj", "--teams", "1@beta")
			before, file, err := w.store.Find("ccy-proj")
			if err != nil {
				t.Fatal(err)
			}
			answer := w.startPane("ccy-proj", file)
			w.find("ccy-proj").pane = "\nStop compose services?"
			r := one(t, w.close(Target{Name: "ccy-proj", Retire: retire}))
			if r.Outcome != Exited || !strings.HasPrefix(r.Note, noteCompose) {
				t.Fatalf("result %+v", r)
			}
			answer()
			after, kept := w.recorded("ccy-proj")
			if kept == retire || kept && strings.Join(after.Args, " ") != strings.Join(before.Args, " ") {
				t.Fatalf("after the answer: kept %v %+v; result %+v", kept, after, r)
			}
		})
	}
}
