package rootfs_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

func TestReadFileReadsTheNamedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	if err := rootfs.WriteFile(path, []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := rootfs.ReadFile(path)
	if err != nil || string(got) != "text" {
		t.Fatalf("ReadFile = %q, %v; want text", got, err)
	}
}

func TestReadFileFollowsASymlinkedDirectory(t *testing.T) {
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "a.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if got, err := rootfs.ReadFile(filepath.Join(link, "a.txt")); err != nil || string(got) != "x" {
		t.Fatalf("ReadFile through a linked directory = %q, %v", got, err)
	}
}

func TestReadFileRefusesALinkOutOfItsDirectory(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if got, err := rootfs.ReadFile(filepath.Join(dir, "link")); err == nil {
		t.Fatalf("ReadFile followed a link out of its directory: %q", got)
	}
}

func TestReadFileErrorNamesTheWholePathAndKeepsItsCause(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent")
	_, err := rootfs.ReadFile(path)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v; want ErrNotExist", err)
	}
	var pe *fs.PathError
	if !errors.As(err, &pe) || pe.Path != path {
		t.Fatalf("err = %v; want a PathError naming %s", err, path)
	}
}

func TestReadFileOfAMissingDirectoryFails(t *testing.T) {
	if _, err := rootfs.ReadFile(filepath.Join(t.TempDir(), "no", "a")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v; want ErrNotExist", err)
	}
}

func TestOpenFileExclusiveCreateRefusesAnExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a")
	first, err := rootfs.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := rootfs.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("second create err = %v; want ErrExist", err)
	}
}

func TestStatOfAMissingFileIsNotExist(t *testing.T) {
	dir := t.TempDir()
	if _, err := rootfs.Stat(filepath.Join(dir, "absent")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v; want ErrNotExist", err)
	}
	if err := rootfs.WriteFile(filepath.Join(dir, "a"), []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := rootfs.Stat(filepath.Join(dir, "a"))
	if err != nil || info.Size() != 3 || !info.Mode().IsRegular() {
		t.Fatalf("Stat = %v, %v; want a regular file of 3 bytes", info, err)
	}
}

func TestOpenReadsAFileThatOutlivesTheRoot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a")
	if err := rootfs.WriteFile(path, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := rootfs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 3)
	if _, err := f.Read(buf); err != nil || string(buf) != "abc" {
		t.Fatalf("Read = %q, %v", buf, err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// A path the product follows by design (a launcher or settings file the user linked into a
// dotfiles tree) is read through its link: the link is resolved first, then the target is read
// confined to its own directory.
func TestReadFileFollowingReadsThroughALinkOutOfItsDirectory(t *testing.T) {
	dir, elsewhere := t.TempDir(), t.TempDir()
	target := filepath.Join(elsewhere, "real")
	if err := os.WriteFile(target, []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	got, err := rootfs.ReadFileFollowing(link)
	if err != nil || string(got) != "kept" {
		t.Fatalf("ReadFileFollowing = %q, %v, want the target's text", got, err)
	}

	if _, err := rootfs.ReadFile(link); err == nil {
		t.Error("ReadFile followed a link out of its directory")
	}
}

func TestReadFileFollowingOfAMissingFileKeepsItsCause(t *testing.T) {
	_, err := rootfs.ReadFileFollowing(filepath.Join(t.TempDir(), "absent"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("error = %v, want ErrNotExist", err)
	}
}
