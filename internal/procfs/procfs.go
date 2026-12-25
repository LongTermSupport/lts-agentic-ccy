// Package procfs is the one place the process table is opened. A process that has gone answers a
// read either "file not found" or "no such process"; through here both are fs.ErrNotExist.
package procfs

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"syscall"
)

const table = "/proc"

// Dir is the process table at root; "" is the machine's own.
func Dir(root string) fs.FS {
	if root == "" {
		root = table
	}
	return Over(os.DirFS(root))
}

// Shown is the path of the entry name as a message names it; "" names the table itself. It is
// for people, never for opening.
func Shown(name string) string { return path.Join(table, name) }

// ShownIn is Shown for the table at root, "" the machine's own, as Dir takes it.
func ShownIn(root, name string) string {
	if root == "" {
		return Shown(name)
	}
	return path.Join(root, name)
}

// Over reads proc as a process table.
func Over(proc fs.FS) fs.FS { return entries{proc} }

type entries struct{ proc fs.FS }

// Open opens the entry name.
func (e entries) Open(name string) (fs.File, error) {
	f, err := e.proc.Open(name)
	if err != nil {
		return nil, gone(err)
	}
	return file{f}, nil
}

// ReadFile reads the entry name.
func (e entries) ReadFile(name string) ([]byte, error) {
	data, err := fs.ReadFile(e.proc, name)
	return data, gone(err)
}

// Stat describes the entry name.
func (e entries) Stat(name string) (fs.FileInfo, error) {
	info, err := fs.Stat(e.proc, name)
	return info, gone(err)
}

// Lstat describes the entry name, a link as itself.
func (e entries) Lstat(name string) (fs.FileInfo, error) {
	info, err := fs.Lstat(e.proc, name)
	return info, gone(err)
}

// ReadLink is where the link name points.
func (e entries) ReadLink(name string) (string, error) {
	target, err := fs.ReadLink(e.proc, name)
	return target, gone(err)
}

// ReadDir lists the directory name.
func (e entries) ReadDir(name string) ([]fs.DirEntry, error) {
	list, err := fs.ReadDir(e.proc, name)
	return list, gone(err)
}

// file is an open entry: a process can go between the open and the read.
type file struct{ fs.File }

func (f file) Read(p []byte) (int, error) {
	n, err := f.File.Read(p)
	if errors.Is(err, io.EOF) {
		return n, io.EOF
	}
	return n, gone(err)
}

func (f file) Stat() (fs.FileInfo, error) {
	info, err := f.File.Stat()
	return info, gone(err)
}

// gone is err, also saying fs.ErrNotExist when it says the process is not there.
func gone(err error) error {
	if errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("%w: %w", fs.ErrNotExist, err)
	}
	return err
}
