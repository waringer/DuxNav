//go:build !windows

package testtemp

// suitable returns "": the temp folder stays as it is.
func suitable(string) (dir string, created bool) { return "", false }
