//go:build !linux

package main

import (
	"os"
	"os/exec"
	"os/signal"
)

// otherViews: only Linux shows the same files in more than one place.
func otherViews([]string) []string { return nil }

// ask looks at a path, however long it takes.
func ask(path string) { _, _ = os.Stat(path) }

// sshFiles: only in the Linux sandbox the files of root look like somebody else's.
func sshFiles(_, _ string) map[string]string { return nil }

// launch starts c. On Mac sandbox-exec becomes Claude, and its rules also hold for the files created
// later: there is nothing else to look after.
func launch(c *exec.Cmd, _ func() []string, signals chan<- os.Signal, wanted ...os.Signal) (*os.Process, error) {
	signal.Notify(signals, wanted...)
	err := c.Start()
	return c.Process, err
}
