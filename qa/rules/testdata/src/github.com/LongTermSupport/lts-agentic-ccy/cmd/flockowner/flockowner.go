package flockowner

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func direct(f *os.File) error {
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil { // want `take and let go of a lock with internal/flock`
		return err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil { // want `take and let go of a lock with internal/flock`
		return err
	}
	held := syscall.Flock // want `take and let go of a lock with internal/flock`
	return held(int(f.Fd()), syscall.LOCK_UN)
}

type locker struct{}

func (locker) Flock(int, int) error { return nil }

func ownMethod(l locker) error { return l.Flock(1, 2) }
