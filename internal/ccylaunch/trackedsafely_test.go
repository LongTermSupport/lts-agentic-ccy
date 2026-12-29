package ccylaunch

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// trackedSafely is the front's own copy of the guard in check_ccy_gitignore_safety: when it says
// nothing, the front goes on in process and the bash never runs, so a name it lets through that the
// bash refuses is a leak the bash test cannot see. It is empty only when everything git lists is a
// file a project may track.
func TestTrackedSafelyIsEmptyOnlyForFilesAProjectMayTrack(t *testing.T) {
	t.Parallel()

	const (
		mustNot = "a file that must not be tracked is tracked under .claude/ccy"
		quoted  = "git quotes"
	)

	for name, tc := range map[string]struct {
		tracked []string
		why     string
	}{
		"nothing tracked":                  {nil, ""},
		"every safe name":                  {safeTrackedPaths(), ""},
		"a supervisor, with any extension": {[]string{".claude/ccy/claude-supervise.py", ".claude/ccy/claude-supervise"}, ""},
		"a safe name in a folder":          {[]string{".claude/ccy/docs/README.md"}, ""},
		"ccy.env.local":                    {[]string{".claude/ccy/ccy.env.local"}, mustNot},
		"history.jsonl":                    {[]string{".claude/ccy/history.jsonl"}, mustNot},
		".last-launch.conf":                {[]string{".claude/ccy/.last-launch.conf"}, mustNot},
		"a token file":                     {[]string{".claude/ccy/tokens"}, mustNot},
		"session data in a folder":         {[]string{".claude/ccy/sessions/one"}, mustNot},
		"a name that only starts safe":     {[]string{".claude/ccy/ccy.env.local.dist.bak"}, mustNot},
		"a name that starts like one":      {[]string{".claude/ccy/claude-history"}, mustNot},
		"a name that only contains one":    {[]string{".claude/ccy/old-claude-supervise.py"}, mustNot},
		"a safe file, then session data":   {[]string{".claude/ccy/ccy.env", ".claude/ccy/history.jsonl"}, mustNot},
		"session data, then a safe file":   {[]string{".claude/ccy/history.jsonl", ".claude/ccy/ccy.env"}, mustNot},
		"a path git quotes":                {[]string{".claude/ccy/café/README.md"}, quoted},
	} {
		t.Run(name, func(t *testing.T) {
			r := repoRun(t, nil, "--prevent")
			r.tracked(tc.tracked...)

			got := r.front.trackedSafely(t.Context())

			if tc.why == "" && got != "" || tc.why != "" && !strings.Contains(got, tc.why) {
				t.Fatalf("tracked %q: why %q, want %q", tc.tracked, got, tc.why)
			}
		})
	}
}

func TestTrackedSafelyIsNotEmptyWhenGitCannotBeAsked(t *testing.T) {
	t.Parallel()

	r := repoRun(t, nil, "--prevent")
	r.runner.On([]string{"git", "ls-files"}, execx.Result{Stderr: []byte("fatal: detected dubious ownership"), ExitCode: 128})

	if got := r.front.trackedSafely(t.Context()); !strings.Contains(got, "git cannot list the tracked files") {
		t.Fatalf("why %q: a gate that cannot run must not pass", got)
	}
}

// safeTrackedPaths is each name of the list, under the folder.
func safeTrackedPaths() []string {
	var paths []string
	for _, name := range safeTracked {
		paths = append(paths, ".claude/ccy/"+name)
	}

	return paths
}

// The front holds the one list of files a project may track; the bash library asks it and keeps
// no list of its own.
func TestTheBashLibraryAsksTheFrontWhichTrackedFilesAreRefused(t *testing.T) {
	t.Parallel()

	lib := fileText(t, filepath.Join(launcherDir(t), "lib", "common.bash"))

	if ask := `"$SCRIPT_DIR/claude-yolo" ` + checkoutFilesFlag + ` "$PWD" tracked <<< "$tracked_files") || return 1`; !strings.Contains(lib, ask) {
		t.Fatalf("common.bash does not ask the front: want %q", ask)
	}

	if list := regexp.MustCompile(`(?m)^\s+\.gitignore\|[^)\n]*\)`).FindString(lib); list != "" {
		t.Fatalf("common.bash states the list again: %q", list)
	}
}
