package modroot

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tree is a fresh directory holding each file of files (slash path, content), made under t.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const ownGoMod = "module " + Module + "\n\ngo 1.26.0\n"

func TestFindClimbsToTheModulesGoMod(t *testing.T) {
	root := tree(t, map[string]string{"go.mod": ownGoMod, "internal/a/b/x.go": "package b\n"})
	got, err := Find(filepath.Join(root, "internal", "a", "b"))
	if err != nil || got != root {
		t.Fatalf("got %q, %v; want %q", got, err, root)
	}
}

func TestFindAcceptsTheRootItself(t *testing.T) {
	root := tree(t, map[string]string{"go.mod": ownGoMod})
	got, err := Find(root)
	if err != nil || got != root {
		t.Fatalf("got %q, %v; want %q", got, err, root)
	}
}

// A nested module (qa/) and a quoted, commented module line are read for their path alone.
func TestFindPassesANestedModuleAndReadsAQuotedPath(t *testing.T) {
	root := tree(t, map[string]string{
		"go.mod":             "// the module\nmodule \"" + Module + "\" // ccy\n",
		"qa/go.mod":          "module " + Module + "/qa\n",
		"qa/rules/x_test.go": "package rules\n",
	})
	got, err := Find(filepath.Join(root, "qa", "rules"))
	if err != nil || got != root {
		t.Fatalf("got %q, %v; want %q", got, err, root)
	}
}

func TestFindRefusesATreeWithoutTheModule(t *testing.T) {
	root := tree(t, map[string]string{"go.mod": "module example.com/other\n", "a/x.go": "package a\n"})
	_, err := Find(filepath.Join(root, "a"))
	if err == nil || !strings.Contains(err.Error(), Module) {
		t.Fatalf("got %v, want a refusal naming %s", err, Module)
	}
}

func TestFindRefusesARelativeStart(t *testing.T) {
	if _, err := Find("internal"); err == nil {
		t.Fatal("a relative start was accepted")
	}
}

func TestFindReportsAnUnreadableGoMod(t *testing.T) {
	root := tree(t, map[string]string{"go.mod/x": ""})
	if _, err := Find(root); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("got %v, want the read error", err)
	}
}

// fakeTB records a fatal failure instead of ending the test.
type fakeTB struct {
	testing.TB
	failed string
}

func (f *fakeTB) Helper() {}

func (f *fakeTB) Fatalf(format string, args ...any) {
	f.failed = format
}

func TestDirIsThisRepositorysRoot(t *testing.T) {
	root := Dir(t)
	if _, err := os.Stat(filepath.Join(root, "internal", "modroot", "modroot_test.go")); err != nil {
		t.Fatalf("%s is not this module's root: %v", root, err)
	}
}

func TestDirFailsTheTestWhenNoRootIsFound(t *testing.T) {
	f := &fakeTB{}
	if got := dirFrom(f, func() (string, error) { return "", errors.New("no cwd") }); got != "" || f.failed == "" {
		t.Fatalf("got %q, failed %q", got, f.failed)
	}
	f = &fakeTB{}
	if got := dirFrom(f, func() (string, error) { return t.TempDir(), nil }); got != "" || f.failed == "" {
		t.Fatalf("got %q, failed %q", got, f.failed)
	}
}
