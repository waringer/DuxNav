//go:build !windows

package ui

// inUse reports whether err is a sharing violation; there are none here.
func inUse(error) bool { return false }

// inUseText is the message of a sharing violation; none can occur here.
func inUseText() string { return "\x00no sharing violations" }
