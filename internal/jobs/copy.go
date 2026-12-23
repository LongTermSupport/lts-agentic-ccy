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

// openRootDir opens dir as a root that every later open is made relative to, so a link planted on
// any component below it, even one swapped in during the copy, can not lead out of it. The path
// of dir itself is the caller's choice and must be a directory, not a link.
func openRootDir(dir string) (*os.Root, error) {
	dir = filepath.Clean(dir)
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	opened, err := root.Stat(".")
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	if !os.SameFile(info, opened) {
		return nil, errors.Join(fmt.Errorf("%s is not the directory that was checked", dir), root.Close())
	}
	return root, nil
}

// openRegular opens name below root without following a link and checks that what was opened is
// the regular file info described, so the check and the read are one fact.
func openRegular(root *os.Root, name string, info os.FileInfo) (*os.File, error) {
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, errors.Join(fmt.Errorf("%s is not the file that was checked", name), f.Close())
	}
	return f, nil
}

// copyFile copies the regular file name below root to dst, owner only, within the allowance l.
// Anything else, a link included, is refused: the copy is what the seat reads, so it is made from
// files and nothing they point at.
func copyFile(root *os.Root, name, dst string, l *limits) error {
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if l.files--; l.files < 0 {
		return fmt.Errorf("more than %d files and directories", maxInputFiles)
	}
	in, err := openRegular(root, name, info)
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

// openDir opens the directory name below root without following a link and checks that what was
// opened is the directory info described, as openRegular does for a file.
func openDir(root *os.Root, name string, info os.FileInfo) (*os.File, error) {
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", name)
	}
	d, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_DIRECTORY, 0)
	if err != nil {
		return nil, err
	}
	opened, err := d.Stat()
	if err != nil {
		return nil, errors.Join(err, d.Close())
	}
	if !opened.IsDir() || !os.SameFile(info, opened) {
		return nil, errors.Join(fmt.Errorf("%s is not the directory that was checked", name), d.Close())
	}
	return d, nil
}

// readDir lists the directory name below root through a handle opened without following a link.
func readDir(root *os.Root, name string) ([]os.DirEntry, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	d, err := openDir(root, name, info)
	if err != nil {
		return nil, err
	}
	entries, err := d.ReadDir(-1)
	return entries, errors.Join(err, d.Close())
}

// copyTree copies the directory name below root to dst, owner only, files and directories alone,
// within the allowance l. A directory counts against the same allowance as a file.
func copyTree(root *os.Root, name, dst string, l *limits) error {
	if l.depth--; l.depth < 0 {
		return fmt.Errorf("deeper than %d directories", maxInputDepth)
	}
	if l.files--; l.files < 0 {
		return fmt.Errorf("more than %d files and directories", maxInputFiles)
	}
	entries, err := readDir(root, name)
	if err != nil {
		return err
	}
	if err = os.Mkdir(filepath.Clean(dst), 0o700); err != nil {
		return err
	}
	for _, e := range entries {
		from, to := filepath.Join(name, e.Name()), filepath.Join(dst, e.Name())
		if e.IsDir() {
			err = copyTree(root, from, to, l)
		} else {
			err = copyFile(root, from, to, l)
		}
		if err != nil {
			return err
		}
	}
	l.depth++
	return nil
}

// copyJobFile copies the caller's job file into dst, through a root on its directory.
func copyJobFile(path, dst string) error {
	root, err := openRootDir(filepath.Dir(path))
	if err != nil {
		return err
	}
	return errors.Join(copyFile(root, filepath.Base(path), dst, newLimits()), root.Close())
}

// copyInputs copies the caller's inputs directory into dst, through a root on it, so a link
// anywhere in the tree, including one that escapes it, is refused.
func copyInputs(dir, dst string) error {
	root, err := openRootDir(dir)
	if err != nil {
		return err
	}
	return errors.Join(copyTree(root, ".", dst, newLimits()), root.Close())
}
