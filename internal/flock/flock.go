// Package flock is where ccy takes and lets go of flocks.
//
// A flock belongs to the open file description, and a process being started holds a copy of
// every descriptor until it execs, so closing alone can leave the lock held. It is let go by
// unlocking.
package flock

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// Lock is a held flock and the file it is on.
type Lock struct{ file *os.File }

// Take locks f as how says (syscall.LOCK_SH or LOCK_EX, with LOCK_NB not to wait). On an error f
// is still the caller's; syscall.EWOULDBLOCK is in it when another holds the lock.
func Take(f *os.File, how int) (*Lock, error) {
	if err := call(f, how); err != nil {
		return nil, fmt.Errorf("lock %s: %w", f.Name(), err)
	}
	return &Lock{file: f}, nil
}

// Busy is whether another holds a lock that keeps f from being locked as how says. It holds
// nothing afterwards and f stays open.
func Busy(f *os.File, how int) (bool, error) {
	err := call(f, how|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("try the lock %s: %w", f.Name(), err)
	}
	return false, unlock(f)
}

// Release unlocks and closes the file.
func (l *Lock) Release() error {
	return errors.Join(unlock(l.file), l.file.Close())
}

func unlock(f *os.File) error {
	if err := call(f, syscall.LOCK_UN); err != nil {
		return fmt.Errorf("unlock %s: %w", f.Name(), err)
	}
	return nil
}

func call(f *os.File, how int) error {
	for {
		if err := syscall.Flock(int(f.Fd()), how); !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}
