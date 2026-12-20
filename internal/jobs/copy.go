package jobs

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// What a job may bring in: the deadline does not cover the copy, so a tree that is too big, too
// many or too deep is refused before it fills the store.
const (
	maxInputBytes = 64 << 20
	maxInputFiles = 1000
	maxInputDepth = 8
)

// limits is what is left of the allowance of one job's copy.
type limits struct {
	bytes int64
	files int
	depth int
}

func newLimits() *limits {
	return &limits{bytes: maxInputBytes, files: maxInputFiles, depth: maxInputDepth}
}

// openRegular opens src without following a link and checks that what was opened is the regular
// file info described, so the check and the read are one fact: a file swapped for a link between
// the two is refused.
func openRegular(src string, info os.FileInfo) (*os.File, error) {
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", src)
	}
	f, err := os.OpenFile(filepath.Clean(src), os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, errors.Join(fmt.Errorf("%s is not the file that was checked", src), f.Close())
	}
	return f, nil
}

// copyFile copies the regular file src to dst, owner only, within the allowance l. Anything else,
// a link included, is refused: the copy is what the seat reads, so it is made from files and
// nothing they point at.
func copyFile(src, dst string, l *limits) error {
	info, err := os.Lstat(filepath.Clean(src))
	if err != nil {
		return err
	}
	if l.files--; l.files < 0 {
		return fmt.Errorf("more than %d files and directories", maxInputFiles)
	}
	in, err := openRegular(src, info)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(filepath.Clean(dst), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return errors.Join(err, in.Close())
	}
	n, err := io.Copy(out, io.LimitReader(in, l.bytes+1))
	if l.bytes -= n; err == nil && l.bytes < 0 {
		err = fmt.Errorf("more than %d bytes", maxInputBytes)
	}
	return errors.Join(err, in.Close(), out.Close())
}

// openDir opens the directory src without following a link and checks that what was opened is
// the directory info described, as openRegular does for a file.
func openDir(src string, info os.FileInfo) (*os.File, error) {
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", src)
	}
	d, err := os.OpenFile(filepath.Clean(src), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_DIRECTORY, 0)
	if err != nil {
		return nil, err
	}
	opened, err := d.Stat()
	if err != nil {
		return nil, errors.Join(err, d.Close())
	}
	if !opened.IsDir() || !os.SameFile(info, opened) {
		return nil, errors.Join(fmt.Errorf("%s is not the directory that was checked", src), d.Close())
	}
	return d, nil
}

// readDir lists the directory src through a handle opened without following a link.
func readDir(src string) ([]os.DirEntry, error) {
	info, err := os.Lstat(filepath.Clean(src))
	if err != nil {
		return nil, err
	}
	d, err := openDir(src, info)
	if err != nil {
		return nil, err
	}
	entries, err := d.ReadDir(-1)
	return entries, errors.Join(err, d.Close())
}

// copyTree copies the directory src to dst, owner only, files and directories alone, within the
// allowance l. A directory counts against the same allowance as a file.
func copyTree(src, dst string, l *limits) error {
	src = filepath.Clean(src)
	if l.depth--; l.depth < 0 {
		return fmt.Errorf("deeper than %d directories", maxInputDepth)
	}
	if l.files--; l.files < 0 {
		return fmt.Errorf("more than %d files and directories", maxInputFiles)
	}
	entries, err := readDir(src)
	if err != nil {
		return err
	}
	if err = os.Mkdir(filepath.Clean(dst), 0o700); err != nil {
		return err
	}
	for _, e := range entries {
		from, to := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
		if e.IsDir() {
			err = copyTree(from, to, l)
		} else {
			err = copyFile(from, to, l)
		}
		if err != nil {
			return err
		}
	}
	l.depth++
	return nil
}
