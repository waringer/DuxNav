//go:build !windows

package ui

// shellMenuBuilt reports whether u has built the shell menu; there is none
// here.
func shellMenuBuilt(*Window) bool { return false }

func (u *Window) quietShell() {}
