package registry

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/restore"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/screen"
)

// A detached pane is this wide, and what reads a held pane reads the pane's rows, not the lines
// the trampoline printed.
const detachedColumns = 80

func wrapped(printed string, columns int) string {
	var rows []string
	for line := range strings.SplitSeq(printed, "\n") {
		if line == "" {
			rows = append(rows, "")
		}
		for chunk := range slices.Chunk([]rune(line), columns) {
			rows = append(rows, string(chunk))
		}
	}
	return strings.Join(rows, "\n")
}

// Every line a trampoline holds a pane on is still read once the pane has wrapped what was printed.
func TestEveryHeldPaneIsReadInADetachedPanesWidth(t *testing.T) {
	regdir := filepath.Join(t.TempDir(), "sessions")
	if err := os.MkdirAll(regdir, 0o700); err != nil {
		t.Fatal(err)
	}
	rec := filepath.Join(regdir, "ccy-proj")
	trampolines := map[string]string{
		"go":   Trampoline(rec, "ccy-proj", "ccy"),
		"bash": bashWithArgs(t, `ccy_registry_trampoline "$1" "$2" "$3"`, rec, "ccy-proj", "ccy"),
	}
	for twin, script := range trampolines {
		for status, want := range map[int]restore.Verdict{
			ExitUnattendedStop: {State: restore.StateNotStarted, Detail: restore.DetailUnattendedStop},
			127:                {State: restore.StateDead, Detail: restore.DetailLauncherExited},
		} {
			res, err := execx.OS{}.Run(context.Background(), execx.Cmd{
				Name: "bash", Args: []string{"-c", script, "ccy-tmux", "sh", "-c", "exit " + strconv.Itoa(status)},
				Stdin: strings.NewReader("\n"),
			})
			if err == nil {
				t.Fatalf("%s, status %d: ended with success", twin, status)
			}
			pane := wrapped(string(res.Stdout), detachedColumns)
			if got := restore.Judge("ccy", true, pane, restore.ContainerNone, restore.GoingOutcome{}); got != want {
				t.Errorf("%s, status %d: judged %+v, want %+v; pane %q", twin, status, got, want, pane)
			}
			if got := screen.Classify(pane); got != screen.Ended {
				t.Errorf("%s, status %d: classed %v, want the ended screen", twin, status, got)
			}
			if status != ExitUnattendedStop && !screen.LauncherExited(pane) {
				t.Errorf("%s, status %d: not read as an exited launcher; pane %q", twin, status, pane)
			}
		}
	}
}
