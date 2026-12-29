//go:build !windows

package winpath

// OpenDir is Open.
func OpenDir(path string) (*File, error) { return Open(path) }
