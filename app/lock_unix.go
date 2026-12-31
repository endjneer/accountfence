//go:build linux || darwin

package main

import (
	"os"
	"syscall"
)

// withSudo tells whether this is root in the home of somebody else.
func withSudo(home string) bool {
	info, err := os.Stat(home)
	if err != nil || os.Geteuid() != 0 {
		return false
	}
	s, ok := info.Sys().(*syscall.Stat_t)
	return ok && s.Uid != 0
}

// lockFile tries to take the exclusive lock, without waiting. Where locks do not exist (some
// network drives) we go on without one, as before locks were used.
func lockFile(f *os.File) bool {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	return err == nil || err != syscall.EWOULDBLOCK && err != syscall.EINTR
}
