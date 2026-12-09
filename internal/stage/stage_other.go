//go:build !windows

package stage

import (
	"errors"
	"syscall"
)

func longPath(p string) string { return p }

// running reports whether a process with the ID pid runs.
func running(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
