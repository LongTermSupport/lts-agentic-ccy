package tmuxccy_test

import (
	"context"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// One server holds a running session, one whose pane's process has exited and was kept, and one a
// person named with a space. Every listing names each of them whole, and only the exited one reads
// as not running (issue 102).
func TestEverySessionIsListedBesideAKeptDeadPaneWithRealTmux(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Fatalf("tmux is required, a real server is what this test proves against: %v", err)
	}
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")
	tm := startRig(&execx.Fake{})
	tm.Runner = scopeless{}
	tm.Socket = "ccy-listed-beside"
	ctx := context.Background()
	t.Cleanup(func() {
		if _, err := tm.Run(context.Background(), "kill-server"); err != nil && !strings.Contains(err.Error(), "no server running") {
			t.Logf("kill-server: %v", err)
		}
	})
	dir := t.TempDir()
	const spaced, running, exited = "a person's session", "ccy-running", "ccy-exited"
	for _, args := range [][]string{
		{"new-session", "-d", "-s", running, "-c", dir, "--", "sleep", "600"},
		{"set-option", "-g", "remain-on-exit", "on"},
		{"new-session", "-d", "-s", exited, "-c", dir, "--", "sh", "-c", "exit 7"},
		{"new-session", "-d", "-s", spaced, "-c", dir, "--", "sleep", "600"},
	} {
		if _, err := tm.Run(ctx, args...); err != nil {
			t.Fatal(err)
		}
	}
	all := []string{spaced, exited, running}
	slices.Sort(all)

	over := awaitOver(ctx, t, tm, exited)
	if got := slices.Sorted(maps.Keys(over)); !slices.Equal(got, []string{exited}) {
		t.Errorf("not running: %q, want only %q", got, exited)
	}
	sessions, err := tm.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sessions {
		if s.Over != (s.Name == exited) {
			t.Errorf("List says %q is over: %v", s.Name, s.Over)
		}
	}
	for listing, names := range map[string][]string{
		"Panes": paneNames(ctx, t, tm),
		"List":  listNames(ctx, t, tm, dir),
		"Born":  bornNames(ctx, t, tm, dir),
	} {
		slices.Sort(names)
		if !slices.Equal(names, all) {
			t.Errorf("%s names %q, want %q", listing, names, all)
		}
	}
}

// awaitOver asks for the sessions that are not running until the named one is among them, or the
// wait runs out, and returns the last answer.
func awaitOver(ctx context.Context, t *testing.T, tm *tmuxccy.Tmux, name string) map[string]bool {
	t.Helper()
	var over map[string]bool
	for polling := testbound.Polling(); polling(); {
		var err error
		if over, err = tm.DeadSessions(ctx); err != nil {
			t.Fatal(err)
		}
		if over[name] {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return over
}

func paneNames(ctx context.Context, t *testing.T, tm *tmuxccy.Tmux) []string {
	t.Helper()
	panes, err := tm.Panes(ctx)
	if err != nil {
		t.Errorf("Panes: %v", err)
	}
	var names []string
	for _, p := range panes {
		names = append(names, p.Session)
	}
	return names
}

func listNames(ctx context.Context, t *testing.T, tm *tmuxccy.Tmux, dir string) []string {
	t.Helper()
	sessions, err := tm.List(ctx)
	if err != nil {
		t.Errorf("List: %v", err)
	}
	var names []string
	for _, s := range sessions {
		names = append(names, s.Name)
		if s.Path != dir {
			t.Errorf("List gives %q the directory %q, want %q", s.Name, s.Path, dir)
		}
	}
	return names
}

func bornNames(ctx context.Context, t *testing.T, tm *tmuxccy.Tmux, dir string) []string {
	t.Helper()
	born, err := tm.Born(ctx)
	if err != nil {
		t.Errorf("Born: %v", err)
	}
	var names []string
	for _, b := range born {
		names = append(names, b.Name)
		if b.Path != dir {
			t.Errorf("Born gives %q the directory %q, want %q", b.Name, b.Path, dir)
		}
	}
	return names
}
