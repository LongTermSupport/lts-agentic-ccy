package discovery

import (
	"os"
	"path/filepath"
	"testing"
)

// elsewhere writes a table outside the repository tree, as a repository whose single source for
// the list is not qa/trees.tsv keeps it, and returns its path.
func elsewhere(t *testing.T, text string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "qa-trees.tsv")
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// --trees names the table to read, so a repository that keeps its list elsewhere is judged by that
// list and not by a qa/trees.tsv it does not have (or has another copy of).
func TestTheTreesFlagReadsTheTableFromThatFile(t *testing.T) {
	w := newWorld(t)
	w.track("scripts/a.bash", bashShebang)
	w.track("vendor/b.bash", bashShebang)
	wantPaths(t, w.main("tracked-shell"), "scripts/a.bash", "vendor/b.bash")

	table := elsewhere(t, "shell\t.git\nshell\tvendor\npython\t.venv\n")
	wantPaths(t, w.main("--trees", table, "tracked-shell"), "scripts/a.bash")
}

func TestTheTreesFlagNeedsNoTableInTheRoot(t *testing.T) {
	w := newWorld(t)
	w.track("scripts/a.bash", bashShebang)
	if err := os.Remove(filepath.Join(w.root, "qa", "trees.tsv")); err != nil {
		t.Fatal(err)
	}
	table := elsewhere(t, defaultTrees)
	wantPaths(t, w.main("--trees", table, "tracked-shell"), "scripts/a.bash")
}

func TestATreesFileThatCannotBeReadIsNamedAndFails(t *testing.T) {
	w := newWorld(t)
	w.track("scripts/a.bash", bashShebang)
	missing := filepath.Join(t.TempDir(), "no-such.tsv")
	got := w.main("--trees", missing, "tracked-shell")
	wantExit(t, got, ExitCannotRun)
	wantStderr(t, got, "ERROR:", missing)
}

func TestATreesFileThatIsNotATableFailsNamingIt(t *testing.T) {
	w := newWorld(t)
	w.track("scripts/a.bash", bashShebang)
	table := elsewhere(t, "shell\t.git\n")
	got := w.main("--trees", table, "tracked-shell")
	wantExit(t, got, ExitCannotRun)
	wantStderr(t, got, "ERROR:", table)
}

func TestTheTreesFlagNeedsAValue(t *testing.T) {
	for name, args := range map[string][]string{
		"no value":      {"tracked-shell", "--trees"},
		"empty value":   {"--trees", "", "tracked-shell"},
		"a flag as one": {"--trees", "--root", "tracked-shell"},
	} {
		t.Run(name, func(t *testing.T) {
			got := newWorld(t).main(args...)
			wantExit(t, got, ExitCannotRun)
			wantStderr(t, got, "ERROR:", "usage: qa-discovery")
		})
	}
}

// A relative path is the command's own working directory's, as every other path argument is.
func TestARelativeTreesPathIsReadFromTheWorkingDirectory(t *testing.T) {
	w := newWorld(t)
	w.track("scripts/a.bash", bashShebang)
	w.track("vendor/b.bash", bashShebang)
	if err := os.WriteFile(filepath.Join(w.root, "list.tsv"), []byte("shell\t.git\nshell\tvendor\npython\t.venv\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantPaths(t, w.main("--trees", "list.tsv", "tracked-shell"), "scripts/a.bash")
}
