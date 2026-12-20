package jobs

import (
	"os"
	"path/filepath"
	"testing"
)

// A copy never overwrites: a destination that exists is refused.
func TestACopyNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	for _, p := range []string{src, dst} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := copyFile(src, dst); err == nil {
		t.Fatal("a file was copied over another")
	}
}

// What is not there, or is not a regular file, is not copied.
func TestACopyRefusesWhatIsNotARegularFile(t *testing.T) {
	dir := t.TempDir()
	if err := copyFile(filepath.Join(dir, "missing"), filepath.Join(dir, "dst")); err == nil {
		t.Fatal("a missing file was copied")
	}
	if err := copyFile(dir, filepath.Join(dir, "dst")); err == nil {
		t.Fatal("a directory was copied as a file")
	}
	if err := copyTree(filepath.Join(dir, "missing"), filepath.Join(dir, "tree")); err == nil {
		t.Fatal("a missing tree was copied")
	}
	if err := copyTree(dir, dir); err == nil {
		t.Fatal("a tree was copied onto itself")
	}
}
