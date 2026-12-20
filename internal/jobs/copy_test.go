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
		"too many files": {limits{bytes: 1000, files: 2, depth: 100}, "files"},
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

// Directories count against the allowance too: a wide tree of empty directories is refused.
func TestEmptyDirectoriesCountAgainstTheAllowance(t *testing.T) {
	src := t.TempDir()
	for _, name := range []string{"a", "b", "c"} {
		if err := os.Mkdir(filepath.Join(src, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	l := limits{bytes: 1000, files: 3, depth: 100}
	if err := copyTree(src, filepath.Join(t.TempDir(), "out"), &l); err == nil || !strings.Contains(err.Error(), "directories") {
		t.Fatalf("err %v", err)
	}
}

// The inputs directory itself may not be a link, and a directory swapped for a link after the
// parent was listed is not read through it.
func TestADirectoryThatIsALinkIsNotFollowed(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "secret"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	if err := copyTree(link, out, newLimits()); err == nil {
		t.Fatal("a link to a directory was copied as the inputs")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("something was made for a refused link: %v", err)
	}
	info, err := os.Lstat(target)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(target, "secret")); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(dir, target); err != nil {
		t.Fatal(err)
	}
	if _, err = openDir(target, info); err == nil {
		t.Fatal("a directory swapped for a link was read")
	}
}
