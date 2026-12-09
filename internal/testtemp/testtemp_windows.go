package testtemp

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// suitable returns the folder to use instead of temp, "" to keep temp;
// created reports a folder made here, to be removed after the tests.
func suitable(temp string) (dir string, created bool) {
	long := longPath(temp)
	if !hiddenOnWay(long) {
		if long == temp {
			return "", false
		}
		return long, false
	}
	// %PUBLIC% (C:\Users\Public) is visible and writable for every user.
	if base := os.Getenv("PUBLIC"); base != "" {
		base = longPath(base)
		if !hiddenOnWay(base) {
			if d, err := os.MkdirTemp(base, "DuxNavTest-"); err == nil {
				return longPath(d), true
			}
		}
	}
	return long, false // at least the long names
}

// longPath expands 8.3 short names in p; p if that fails.
func longPath(p string) string {
	in, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return p
	}
	buf := make([]uint16, windows.MAX_PATH)
	for {
		n, err := windows.GetLongPathName(in, &buf[0], uint32(len(buf)))
		if err != nil || n == 0 {
			return p
		}
		if int(n) < len(buf) {
			return windows.UTF16ToString(buf[:n])
		}
		buf = make([]uint16, n)
	}
}

// hiddenOnWay reports whether p or a folder above it (not the drive root)
// has the hidden attribute.
func hiddenOnWay(p string) bool {
	p = filepath.Clean(p)
	for {
		parent := filepath.Dir(p)
		if parent == p {
			return false // the root
		}
		if hidden(p) {
			return true
		}
		p = parent
	}
}

// hidden reports whether the entry p has the hidden attribute.
func hidden(p string) bool {
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return false
	}
	a, err := windows.GetFileAttributes(u)
	return err == nil && a&windows.FILE_ATTRIBUTE_HIDDEN != 0
}
