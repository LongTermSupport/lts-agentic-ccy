package jobs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func rootOf(t *testing.T, dir string) *os.Root {
	t.Helper()
	root, err := openRootDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err = root.Close(); err != nil {
			t.Error(err)
		}
	})
	return root
}

// A copy never overwrites: a destination that exists is refused.
func TestACopyNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "src"), "x")
	writeFile(t, filepath.Join(dir, "dst"), "x")
	if err := copyFile(rootOf(t, dir), "src", filepath.Join(dir, "dst"), newLimits()); err == nil {
		t.Fatal("a file was copied over another")
	}
}

// What is not there, or is not a regular file, is not copied.
func TestACopyRefusesWhatIsNotARegularFile(t *testing.T) {
	dir := t.TempDir()
	root := rootOf(t, dir)
	if err := copyFile(root, "missing", filepath.Join(dir, "dst"), newLimits()); err == nil {
		t.Fatal("a missing file was copied")
	}
	if err := copyFile(root, ".", filepath.Join(dir, "dst"), newLimits()); err == nil {
		t.Fatal("a directory was copied as a file")
	}
	if err := copyTree(root, "missing", filepath.Join(dir, "tree"), newLimits()); err == nil {
		t.Fatal("a missing tree was copied")
	}
	if err := copyTree(root, ".", dir, newLimits()); err == nil {
		t.Fatal("a tree was copied onto itself")
	}
	if _, err := openRootDir(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("a missing directory was opened as a root")
	}
	writeFile(t, filepath.Join(dir, "plain"), "x")
	if _, err := openRootDir(filepath.Join(dir, "plain")); err == nil {
		t.Fatal("a file was opened as a root")
	}
	if err := copyJobFile(filepath.Join(dir, "missing", "job"), filepath.Join(dir, "dst")); err == nil {
		t.Fatal("a job file in a missing directory was copied")
	}
}

// A file that is a link when it is opened is refused even if it was a regular file when it was
// checked, and a file that is not the one that was checked is refused.
func TestAFileSwappedForALinkIsNotRead(t *testing.T) {
	dir := t.TempDir()
	first, other := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	writeFile(t, first, "x")
	writeFile(t, other, "x")
	root := rootOf(t, dir)
	info, err := root.Lstat("a")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(first); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(other, first); err != nil {
		t.Fatal(err)
	}
	if _, openErr := openRegular(root, "a", info); openErr == nil {
		t.Fatal("a link swapped in after the check was read through")
	}
	if _, openErr := openRegular(root, "b", info); openErr == nil {
		t.Fatal("a file that is not the one checked was read")
	}
}

// A tree too big, too many or too deep is refused, naming which, before it fills the store.
func TestACopyIsBounded(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "one"), "12345678")
	writeFile(t, filepath.Join(src, "two"), "12345678")
	if err := os.MkdirAll(filepath.Join(src, "d1", "d2", "d3"), 0o700); err != nil {
		t.Fatal(err)
	}
	root := rootOf(t, src)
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
			err := copyTree(root, ".", filepath.Join(t.TempDir(), "out"), &l)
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
	err := copyTree(rootOf(t, src), ".", filepath.Join(t.TempDir(), "out"), &l)
	if err == nil || !strings.Contains(err.Error(), "directories") {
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
	writeFile(t, filepath.Join(target, "secret"), "x")
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	if err := copyInputs(link, out); err == nil {
		t.Fatal("a link to a directory was copied as the inputs")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("something was made for a refused link: %v", err)
	}
	root := rootOf(t, dir)
	info, err := root.Lstat("target")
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
	if _, err = openDir(root, "target", info); err == nil {
		t.Fatal("a directory swapped for a link was read")
	}
}

// An intermediate directory that is a link out of the inputs is not followed, however the file
// below it was reached: the copy is made through a root, so nothing outside it can be opened.
func TestAnIntermediateLinkThatEscapesIsNotFollowed(t *testing.T) {
	outside, inputs := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(outside, "secret"), "x")
	if err := os.Symlink(outside, filepath.Join(inputs, "sub")); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	if err := copyInputs(inputs, out); err == nil {
		t.Fatal("an inputs tree holding a link out of it was copied")
	}
	// The race: the file was listed below a real directory that was then swapped for the link.
	info, err := os.Lstat(filepath.Join(outside, "secret"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = openRegular(rootOf(t, inputs), "sub/secret", info); err == nil {
		t.Fatal("a file below a link that escapes the root was opened")
	}
}

// A job file is copied from where the caller put it, and the copy is owner only.
func TestAJobFileIsCopiedOwnerOnly(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "job"), "job")
	dst := filepath.Join(t.TempDir(), "copy")
	if err := copyJobFile(filepath.Join(dir, "job"), dst); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", info.Mode().Perm())
	}
}
