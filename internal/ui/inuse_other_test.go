//go:build !windows

package ui

// inUseHint reports whether a rename hint says that something has the entry
// open; that holds up nothing here.
func inUseHint(string) bool { return false }
