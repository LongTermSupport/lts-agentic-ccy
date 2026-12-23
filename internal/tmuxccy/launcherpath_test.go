package tmuxccy_test

import (
	"context"
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

// A restore unit starts with the user manager's bare PATH, which lacks the directory ccy installs
// its commands in: the launcher's call to ccy-teams then fails with 127 inside the new pane.
func TestLauncherPathPutsTheInstallDirectoryFirstWhenTheUnitLacksIt(t *testing.T) {
	got := tmuxccy.LauncherPath(env(map[string]string{"HOME": "/home/u", "PATH": "/usr/local/bin:/usr/bin"}))
	if want := "/home/u/.local/bin:/usr/local/bin:/usr/bin"; got != want {
		t.Fatalf("LauncherPath = %q, want %q", got, want)
	}
}

func TestLauncherPathLeavesAPathThatHasTheDirectoryAlone(t *testing.T) {
	got := tmuxccy.LauncherPath(env(map[string]string{"HOME": "/home/u", "PATH": "/usr/bin:/home/u/.local/bin"}))
	if got != "" {
		t.Fatalf("LauncherPath = %q, want none: the path is right", got)
	}
}

func TestLauncherPathNeedsAHomeAndAPath(t *testing.T) {
	for _, vars := range []map[string]string{
		{"PATH": "/usr/bin"},
		{"HOME": "/home/u"},
		{"HOME": "relative", "PATH": "/usr/bin"},
	} {
		if got := tmuxccy.LauncherPath(env(vars)); got != "" {
			t.Errorf("LauncherPath(%v) = %q, want none", vars, got)
		}
	}
}

func TestStartDetachedSetsThePaneEnvironmentPathWhenGiven(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"systemd-escape", "--", "ccy-proj"}, ok("ccy-proj\n"))
	f.On([]string{"systemd-run"}, ok(""))
	spec := startSpec()
	spec.Path = "/home/u/.local/bin:/usr/bin"
	if err := startRig(f).StartDetached(context.Background(), spec); err != nil {
		t.Fatal(err)
	}
	call := f.Calls()[1]
	run := append([]string{call.Name}, call.Args...)
	i := slices.Index(run, "new-session")
	if i < 0 || !slices.Equal(run[i+1:i+9], []string{"-d", "-s", "ccy-proj", "-c", "/srv/my proj", "-e", "PATH=/home/u/.local/bin:/usr/bin", "--"}) {
		t.Fatalf("argv %q: want -e PATH=... between -c dir and --", run)
	}
}
