package lxcattach

import "testing"

// A repository that keeps its table of excluded trees somewhere other than qa/trees.tsv names it
// with --trees, and the command hands that file to the discovery of the tracked scripts.
func TestTheTreesFlagReachesTheTrackedList(t *testing.T) {
	w := newWorld(t, map[string]string{"scripts/a.bash": "true\n"})
	expect(t, w, ExitOK, "--trees", "config/excluded.tsv")
	// A relative path is the working directory's, made absolute before the discovery, which runs
	// in the repository root, sees it.
	if w.trees != "/repo/config/excluded.tsv" {
		t.Fatalf("the tracked list was given %q, want the --trees file made absolute", w.trees)
	}
}

func TestAnAbsoluteTreesPathIsGivenAsItIs(t *testing.T) {
	w := newWorld(t, map[string]string{"scripts/a.bash": "true\n"})
	expect(t, w, ExitOK, "--trees", "/etc/elsewhere/qa-trees.tsv")
	if w.trees != "/etc/elsewhere/qa-trees.tsv" {
		t.Fatalf("trees %q", w.trees)
	}
}

func TestWithoutTheTreesFlagTheDefaultTableIsUsed(t *testing.T) {
	w := newWorld(t, map[string]string{"scripts/a.bash": "true\n"})
	expect(t, w, ExitOK)
	if w.trees != "" {
		t.Fatalf("the tracked list was given the table %q with no --trees", w.trees)
	}
}

func TestTheTreesFlagWorksBesideTheRootFlags(t *testing.T) {
	w := newWorld(t, map[string]string{"scripts/a.bash": "true\n"})
	expect(t, w, ExitOK, "--root", "/repo", "--trees", "t.tsv")
	if w.trees != "/repo/t.tsv" {
		t.Fatalf("trees %q", w.trees)
	}
}

func TestATreesFlagWithNoFileCannotRun(t *testing.T) {
	for name, args := range map[string][]string{
		"no value":      {"--trees"},
		"empty value":   {"--trees", ""},
		"a flag as one": {"--trees", "--root", "/repo"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, map[string]string{"scripts/a.bash": "true\n"})
			expect(t, w, ExitCannotRun, args...)
			contains(t, w.err.String(), "--trees needs a file")
		})
	}
}

// The help text and an unknown argument are answered whatever else is wrong on the line.
func TestHelpAndUnknownArgumentsWinOverABadTreesFlag(t *testing.T) {
	w := newWorld(t, nil)
	expect(t, w, ExitOK, "--help", "--trees")
	contains(t, w.out.String(), "--trees FILE")
	w = newWorld(t, nil)
	expect(t, w, ExitCannotRun, "--bogus", "--trees")
	contains(t, w.err.String(), "--bogus")
}

func TestTheUsageNamesTheTreesFlag(t *testing.T) {
	w := newWorld(t, nil)
	expect(t, w, ExitOK, "--help")
	contains(t, w.out.String(), "--trees FILE")
}
