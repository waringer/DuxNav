package job

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
)

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// pathKey makes paths comparable like samePath, as map keys.
func pathKey(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}

// Within reports whether path is dir itself or lies below it.
func Within(path, dir string) bool { return within(path, dir) }

// within reports whether path is dir itself or lies below it.
func within(path, dir string) bool {
	path, dir = filepath.Clean(path), filepath.Clean(dir)
	if samePath(path, dir) {
		return true
	}
	sep := string(filepath.Separator)
	if !strings.HasSuffix(dir, sep) {
		dir += sep
	}
	return len(path) > len(dir) && samePath(path[:len(dir)], dir)
}

// into reports whether folder dir lies in folder src, by name or because a
// junction or link on the way leads there. Paths that cannot be resolved
// (dir does not exist yet) are compared by name only.
func (j *job) into(dir, src string) bool {
	if within(dir, src) {
		return true
	}
	rd, err := j.q.cfg.FinalPath(dir)
	if err != nil {
		return false
	}
	rs, err := j.q.cfg.FinalPath(src)
	if err != nil {
		return false
	}
	return within(rd, rs)
}

// splitExt splits a file name at its extension; folders have none.
func splitExt(name string, dir bool) (base, ext string) {
	if dir {
		return name, ""
	}
	ext = filepath.Ext(name)
	if ext == name { // ".gitignore"
		return name, ""
	}
	return strings.TrimSuffix(name, ext), ext
}

// numbered returns "base (n)ext".
func numbered(base, ext string, n int) string { return fmt.Sprintf("%s (%d)%s", base, n, ext) }

// copyName returns Explorer's name for a copy in the same folder:
// "a - Copy.txt", then "a - Copy (2).txt".
func copyName(name string, dir bool, n int) string {
	base, ext := splitExt(name, dir)
	if n <= 1 {
		return base + " - Copy" + ext
	}
	return numbered(base+" - Copy", ext, n)
}

var errBadName = errors.New("invalid name")

// TrimName removes the ASCII blanks around a name typed by the user. Other
// spaces belong to the name: a folder may be named a no-break space
// (U+00A0), which strings.TrimSpace would remove.
func TrimName(name string) string { return strings.Trim(name, " \t\r\n") }

// ValidName checks a new name typed by the user.
func ValidName(name string) error {
	if name == "" || name == "." || name == ".." {
		return errBadName
	}
	bad := "/\x00"
	if runtime.GOOS == "windows" {
		bad = `<>:"/\|?*`
		if strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
			return fmt.Errorf("%w: must not end with a space or dot", errBadName)
		}
	}
	for _, r := range name {
		if r < 32 || strings.ContainsRune(bad, r) {
			return fmt.Errorf("%w: %q is not allowed", errBadName, r)
		}
	}
	if runtime.GOOS == "windows" && reservedName(name) {
		return fmt.Errorf("%w: %s is reserved by Windows", errBadName, name)
	}
	return nil
}

// reservedName reports whether name is a device name of Windows (CON, NUL,
// COM1 …), with or without an extension: "nul.txt" is NUL as well.
func reservedName(name string) bool {
	stem, _, _ := strings.Cut(name, ".")
	stem = strings.ToUpper(strings.TrimRight(stem, " "))
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	for _, dev := range []string{"COM", "LPT"} {
		if n, ok := strings.CutPrefix(stem, dev); ok {
			switch n {
			case "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³":
				return true
			}
		}
	}
	return false
}
