// Package leftprocess gives a test a program whose run is not a clean one.
package leftprocess

import (
	"errors"
	"os"
	"testing"
)

// LeaveAProcess puts first on PATH a program of this name that exits 0 while a process it
// started still holds its output: a run a caller must not take for a clean one.
func LeaveAProcess(t *testing.T, program string) {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(root.WriteFile(program, []byte("#!/bin/sh\nsleep 30 &\n"), 0o700), root.Close()); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
