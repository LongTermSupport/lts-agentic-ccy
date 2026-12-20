package jobs

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// copyFile copies the regular file src to dst, owner only. Anything else, a link included, is
// refused: the copy is what the seat reads, so it is made from files and nothing they point at.
func copyFile(src, dst string) error {
	src = filepath.Clean(src)
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", src)
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(filepath.Clean(dst), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return errors.Join(err, in.Close())
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, in.Close(), out.Close())
}

// copyTree copies the directory src to dst, owner only, files and directories alone.
func copyTree(src, dst string) error {
	src = filepath.Clean(src)
	if err := os.Mkdir(filepath.Clean(dst), 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		from, to := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
		if e.IsDir() {
			err = copyTree(from, to)
		} else {
			err = copyFile(from, to)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
