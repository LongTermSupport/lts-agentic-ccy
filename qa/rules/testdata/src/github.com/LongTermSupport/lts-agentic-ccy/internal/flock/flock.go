package flock

import "syscall"

func call(fd, how int) error { return syscall.Flock(fd, how) }
