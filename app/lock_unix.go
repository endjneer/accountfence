//go:build linux || darwin

package main

import (
	"os"
	"syscall"
)

// lockFile tries to take the exclusive lock, without waiting. Where locks do not exist (some
// network drives) we go on without one, as before locks were used.
func lockFile(f *os.File) bool {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	return err == nil || err != syscall.EWOULDBLOCK && err != syscall.EINTR
}
