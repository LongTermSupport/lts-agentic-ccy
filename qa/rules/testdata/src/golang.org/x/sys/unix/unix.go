// Package unix is the part of golang.org/x/sys/unix the fixtures call.
package unix

const (
	LOCK_EX = 2
	LOCK_UN = 8
)

func Flock(fd int, how int) error { return nil }
