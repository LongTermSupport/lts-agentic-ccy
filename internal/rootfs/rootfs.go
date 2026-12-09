// Package rootfs reads, opens and writes a file named by a path, confined to the file's own
// directory: the directory is opened as an os.Root and the base name is resolved inside it, so a
// name that is a link out of the directory, or climbs out of it, is refused. A link in the
// directory part of the path is followed, as it is the directory the caller named.
package rootfs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// withRoot opens path's directory as a root and runs do on path's base name inside it.
func withRoot[T any](path string, do func(root *os.Root, name string) (T, error)) (T, error) {
	var zero T
	dir, name := filepath.Split(path)
	if dir == "" {
		dir = "."
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return zero, err
	}
	got, doErr := do(root, name)
	if closeErr := root.Close(); closeErr != nil && doErr == nil {
		return zero, fmt.Errorf("close %s: %w", dir, closeErr)
	}
	return got, wholePath(doErr, path)
}

// wholePath names the whole path in a path error, which os.Root fills with the base name alone.
func wholePath(err error, path string) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return &fs.PathError{Op: pe.Op, Path: path, Err: pe.Err}
	}
	return err
}

// ReadFile is os.ReadFile of path, confined to its directory.
func ReadFile(path string) ([]byte, error) {
	return withRoot(path, func(root *os.Root, name string) ([]byte, error) { return root.ReadFile(name) })
}

// ReadFileFollowing is os.ReadFile of path with its links followed: a path the product follows by
// design, such as a launcher or settings file the user linked into a dotfiles tree. The links are
// resolved first and the target is read confined to its own directory.
func ReadFileFollowing(path string) ([]byte, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	return ReadFile(resolved)
}

// WriteFile is os.WriteFile of path, confined to its directory.
func WriteFile(path string, data []byte, perm fs.FileMode) error {
	_, err := withRoot(path, func(root *os.Root, name string) (struct{}, error) {
		return struct{}{}, root.WriteFile(name, data, perm)
	})
	return err
}

// OpenFile is os.OpenFile of path, confined to its directory. The file stays usable after the
// directory's root is closed.
func OpenFile(path string, flag int, perm fs.FileMode) (*os.File, error) {
	return withRoot(path, func(root *os.Root, name string) (*os.File, error) { return root.OpenFile(name, flag, perm) })
}

// Chmod is os.Chmod of path, confined to its directory: a link at path is refused rather than
// followed, so the mode of a file outside the directory is never changed.
func Chmod(path string, perm fs.FileMode) error {
	_, err := withRoot(path, func(root *os.Root, name string) (struct{}, error) {
		return struct{}{}, root.Chmod(name, perm)
	})
	return err
}

// Stat is os.Stat of path, confined to its directory.
func Stat(path string) (fs.FileInfo, error) {
	return withRoot(path, func(root *os.Root, name string) (fs.FileInfo, error) { return root.Stat(name) })
}

// Open is os.Open of path, confined to its directory.
func Open(path string) (*os.File, error) {
	return OpenFile(path, os.O_RDONLY, 0)
}
