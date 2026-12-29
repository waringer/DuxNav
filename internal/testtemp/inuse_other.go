//go:build !windows

package testtemp

// Held reports false: open handles hold up nothing here.
func Held(error) bool { return false }
