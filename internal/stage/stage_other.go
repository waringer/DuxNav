//go:build !windows

package stage

import (
	"errors"
	"math"
	"syscall"
)

func longPath(p string) string { return p }

// running reports whether a process with the ID pid runs. IDs above the
// range of an int32 exist nowhere (kill would take them as negative).
func running(pid uint32) bool {
	if pid > math.MaxInt32 {
		return false
	}
	err := syscall.Kill(int(pid), 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
