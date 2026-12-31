//go:build linux || darwin

package main

import (
	"os"
	"syscall"
)

// bloccaFile prova a prendere il blocco esclusivo, senza aspettare. Dove i blocchi non esistono
// (certi dischi di rete) si procede senza, come prima che ci fossero.
func bloccaFile(f *os.File) bool {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	return err == nil || err != syscall.EWOULDBLOCK && err != syscall.EINTR
}
