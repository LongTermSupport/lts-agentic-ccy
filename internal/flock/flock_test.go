package flock_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/flock"
)

func open(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func busy(t *testing.T, path string) bool {
	t.Helper()
	f := open(t, path)
	held, err := flock.Busy(f, syscall.LOCK_SH)
	if err = errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
	return held
}

// startProcesses keeps children starting until the test ends: each holds a copy of every
// descriptor until it execs.
func startProcesses(t *testing.T) {
	t.Helper()
	stop := make(chan struct{})
	done := make(chan error)
	const starters = 8
	for range starters {
		go func() {
			for {
				select {
				case <-stop:
					done <- nil
					return
				default:
				}
				if err := exec.CommandContext(context.Background(), "true").Run(); err != nil {
					done <- err
					return
				}
			}
		}()
	}
	t.Cleanup(func() {
		close(stop)
		for range starters {
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
	})
}

func TestAReleasedLockIsFreeWhileProcessesStart(t *testing.T) {
	t.Parallel()

	startProcesses(t)
	path := filepath.Join(t.TempDir(), "lock")
	held := 0
	const rounds = 3000
	for range rounds {
		l, err := flock.Take(open(t, path), syscall.LOCK_EX)
		if err != nil {
			t.Fatal(err)
		}
		if err := l.Release(); err != nil {
			t.Fatal(err)
		}
		if busy(t, path) {
			held++
		}
	}
	if held != 0 {
		t.Fatalf("still held after %d of %d releases", held, rounds)
	}
}

func TestAHeldLockIsBusyAndCannotBeTakenWithoutWaiting(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "lock")
	l, err := flock.Take(open(t, path), syscall.LOCK_EX)
	if err != nil {
		t.Fatal(err)
	}
	if !busy(t, path) {
		t.Error("a held lock reads as free")
	}
	other := open(t, path)
	if _, err := flock.Take(other, syscall.LOCK_EX|syscall.LOCK_NB); !errors.Is(err, syscall.EWOULDBLOCK) {
		t.Errorf("err %v, want EWOULDBLOCK", err)
	}
	if err := errors.Join(other.Close(), l.Release()); err != nil {
		t.Fatal(err)
	}
}

func TestAClosedFileIsAnError(t *testing.T) {
	t.Parallel()

	f := open(t, filepath.Join(t.TempDir(), "lock"))
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := flock.Take(f, syscall.LOCK_EX); err == nil {
		t.Error("took a lock on a closed file")
	}
}
