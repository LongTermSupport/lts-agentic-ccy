package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/doclinks"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

func TestArgumentsThatCannotRun(t *testing.T) {
	cases := [][]string{{"--nope"}, {"extra"}, {"-skip", "no-reason/"}}
	for _, args := range cases {
		if code := run(args); code != doclinks.ExitCannotRun {
			t.Errorf("run(%q) exited %d", args, code)
		}
	}
}

func TestADirectoryThatIsNoRepositoryCannotRun(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := tracked(dir); err == nil || !strings.Contains(err.Error(), "git ls-files") {
		t.Fatalf("tracked: %v", err)
	}
	t.Chdir(dir)
	if code := run(nil); code != doclinks.ExitCannotRun {
		t.Fatalf("exit %d", code)
	}
}

// git runs one git command in root, with no hooks.
func git(t *testing.T, root string, args ...string) {
	t.Helper()
	argv := append([]string{"git", "-c", "core.hooksPath=/dev/null"}, args...)
	res, err := proc.OS{}.Run(t.Context(), proc.Cmd{Argv: argv, Dir: root})
	if err != nil || res.Code != 0 {
		t.Fatalf("%v: %v %s", argv, err, res.Stderr)
	}
}

func TestTrackedListsTheIndexAlone(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "-q")
	for _, name := range []string{"a.md", "b.md"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, root, "add", "a.md")
	// A submodule's entry: its mode, and a commit that need not be here.
	git(t, root, "update-index", "--add", "--cacheinfo",
		"160000,1111111111111111111111111111111111111111,sub")
	files, submodules, err := tracked(root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(files, []string{"a.md", "sub"}) || !slices.Equal(submodules, []string{"sub"}) {
		t.Fatalf("tracked %q, submodules %q", files, submodules)
	}
}
