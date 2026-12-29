package procfs

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"testing/fstest"
)

// failing answers every call, and every read of a file it opened, with err.
type failing struct {
	err  error
	open bool
}

func (f failing) Open(name string) (fs.File, error) {
	if f.open {
		return brokenFile(f), nil
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: f.err}
}

type brokenFile failing

func (b brokenFile) Stat() (fs.FileInfo, error) { return nil, b.err }
func (b brokenFile) Read([]byte) (int, error)   { return 0, b.err }
func (brokenFile) Close() error                 { return nil }

func TestBothAnswersOfAProcessThatHasGoneAreNotExist(t *testing.T) {
	for _, answer := range []error{syscall.ENOENT, syscall.ESRCH} {
		gone := Over(failing{err: answer})
		_, openErr := gone.Open("1/stat")
		_, readErr := fs.ReadFile(gone, "1/stat")
		_, statErr := fs.Stat(gone, "1/stat")
		_, dirErr := fs.ReadDir(gone, "1/fd")
		opened, err := Over(failing{err: answer, open: true}).Open("1/stat")
		if err != nil {
			t.Fatal(err)
		}
		_, lateErr := io.ReadAll(opened)
		for what, got := range map[string]error{"open": openErr, "read": readErr, "stat": statErr, "readdir": dirErr, "read of an open file": lateErr} {
			if !errors.Is(got, fs.ErrNotExist) || !errors.Is(got, answer) {
				t.Errorf("%v, %s: %v", answer, what, got)
			}
		}
	}
}

func TestAnotherFailureStaysWhatItIs(t *testing.T) {
	_, err := fs.ReadFile(Over(failing{err: syscall.EACCES}), "1/stat")
	if errors.Is(err, fs.ErrNotExist) || !errors.Is(err, syscall.EACCES) {
		t.Fatalf("%v", err)
	}
}

func TestAFileReadsAndItsEndIsStillEOF(t *testing.T) {
	proc := Over(fstest.MapFS{"1/stat": {Data: []byte("1 (init) S")}})
	f, err := proc.Open("1/stat")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(f)
	if err != nil || string(data) != "1 (init) S" {
		t.Fatalf("%q %v", data, err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDirReadsUnderTheRootGivenAndSeesALinkAsALink(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "stat"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("stat", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	proc := Dir(root)
	data, err := fs.ReadFile(proc, "stat")
	if err != nil || string(data) != "x" {
		t.Fatalf("%q %v", data, err)
	}
	info, err := fs.Lstat(proc, "link")
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Fatalf("%v %v", info, err)
	}
}

func TestShownNamesTheTableOrAnEntryOfIt(t *testing.T) {
	if got := Shown(""); got != "/proc" {
		t.Errorf("%q", got)
	}
	if got := Shown("1/stat"); got != "/proc/1/stat" {
		t.Errorf("%q", got)
	}
}

func TestShownInNamesAnEntryOfTheTableAtThatRoot(t *testing.T) {
	if got := ShownIn("", "1/stat"); got != "/proc/1/stat" {
		t.Errorf("%q", got)
	}
	if got := ShownIn("/elsewhere", "1/stat"); got != "/elsewhere/1/stat" {
		t.Errorf("%q", got)
	}
}

func TestDirOfNothingIsTheMachinesProcessTable(t *testing.T) {
	data, err := fs.ReadFile(Dir(""), "self/stat")
	if err != nil || len(data) == 0 {
		t.Fatalf("%d %v", len(data), err)
	}
}
