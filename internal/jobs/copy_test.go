package jobs

import (
	"os"
	"path/filepath"
	"strings"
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
	if err := copyFile(src, dst, newLimits()); err == nil {
		t.Fatal("a file was copied over another")
	}
}

// What is not there, or is not a regular file, is not copied.
func TestACopyRefusesWhatIsNotARegularFile(t *testing.T) {
	dir := t.TempDir()
	if err := copyFile(filepath.Join(dir, "missing"), filepath.Join(dir, "dst"), newLimits()); err == nil {
		t.Fatal("a missing file was copied")
	}
	if err := copyFile(dir, filepath.Join(dir, "dst"), newLimits()); err == nil {
		t.Fatal("a directory was copied as a file")
	}
	if err := copyTree(filepath.Join(dir, "missing"), filepath.Join(dir, "tree"), newLimits()); err == nil {
		t.Fatal("a missing tree was copied")
	}
	if err := copyTree(dir, dir, newLimits()); err == nil {
		t.Fatal("a tree was copied onto itself")
	}
}

// A file that is a link when it is opened is refused even if it was a regular file when it was
// checked, and a file that is not the one that was checked is refused.
func TestAFileSwappedForALinkIsNotRead(t *testing.T) {
	dir := t.TempDir()
	first, other := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for _, p := range []string{first, other} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Lstat(first)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(first); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(other, first); err != nil {
		t.Fatal(err)
	}
	if _, openErr := openRegular(first, info); openErr == nil {
		t.Fatal("a link swapped in after the check was read through")
	}
	if _, openErr := openRegular(other, info); openErr == nil {
		t.Fatal("a file that is not the one checked was read")
	}
}

// A tree too big, too many or too deep is refused, naming which, before it fills the store.
func TestACopyIsBounded(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "one"), []byte("12345678"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "two"), []byte("12345678"), 0o600); err != nil {
		t.Fatal(err)
	}
	deep := filepath.Join(src, "d1", "d2", "d3")
	if err := os.MkdirAll(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		l    limits
		want string
	}{
		"too many bytes": {limits{bytes: 10, files: 100, depth: 100}, "bytes"},
		"too many files": {limits{bytes: 1000, files: 1, depth: 100}, "files"},
		"too deep":       {limits{bytes: 1000, files: 100, depth: 2}, "deeper"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			l := c.l
			err := copyTree(src, filepath.Join(t.TempDir(), "out"), &l)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want a refusal naming %q", err, c.want)
			}
		})
	}
}
