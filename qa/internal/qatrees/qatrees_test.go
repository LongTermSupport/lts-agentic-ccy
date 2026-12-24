package qatrees

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

const table = "# a comment\n\nshell\t.claude/hooks\nshell\tCLAUDE/Plan/mkplan.bash\nshell\tboth\npython\tboth\npython\tpyonly\n"

func TestLoadReadsThisRepositorysFileAndNamesOneThatIsMissing(t *testing.T) {
	if _, err := Load(fstest.MapFS{}); err == nil || !strings.Contains(err.Error(), "excluded trees") {
		t.Fatalf("a missing table loaded: %v", err)
	}
	tab, err := Load(fstest.MapFS{File: {Data: []byte(table)}})
	if err != nil || strings.Join(tab.Shell, ",") != ".claude/hooks,CLAUDE/Plan/mkplan.bash,both" {
		t.Fatalf("%+v %v", tab, err)
	}
	if _, err := Load(fstest.MapFS{File: {Data: []byte("shell\n")}}); err == nil || !strings.Contains(err.Error(), File) {
		t.Fatalf("a bad table is refused naming %s: %v", File, err)
	}
}

func TestLoadFileReadsTheFileGivenAndNamesIt(t *testing.T) {
	good := filepath.Join(t.TempDir(), "trees.tsv")
	if err := os.WriteFile(good, []byte(table), 0o600); err != nil {
		t.Fatal(err)
	}
	tab, err := LoadFile(good)
	if err != nil || strings.Join(tab.Python, ",") != "both,pyonly" {
		t.Fatalf("%+v %v", tab, err)
	}
	if _, err := LoadFile(filepath.Join(t.TempDir(), "missing.tsv")); err == nil || !strings.Contains(err.Error(), "excluded trees") {
		t.Fatalf("a missing file loaded: %v", err)
	}
	bad := filepath.Join(t.TempDir(), "bad.tsv")
	if err := os.WriteFile(bad, []byte("shell\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(bad); err == nil || !strings.Contains(err.Error(), bad) {
		t.Fatalf("a bad table is refused naming its path: %v", err)
	}
}

func TestExcludedIsTheKitsWholeSegmentRule(t *testing.T) {
	dirs := []string{".claude/hooks", "both"}
	for rel, want := range map[string]bool{
		".claude/hooks/pre-tool-use":  true,
		"sub/both/x.txt":              true,
		".claude/hooksx/pre-tool-use": false,
		"notboth/x.txt":               false,
	} {
		if got := Excluded(rel, dirs); got != want {
			t.Errorf("%s: %v, want %v", rel, got, want)
		}
	}
}
