package job

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

func samePath(a, b string) bool { return winpath.Same(a, b) }

// pathKey makes paths comparable like samePath, as map keys.
func pathKey(p string) string { return winpath.Key(filepath.Clean(p)) }

// Within reports whether path is dir itself or lies below it.
func Within(path, dir string) bool { return within(path, dir) }

// within reports whether path is dir itself or lies below it.
func within(path, dir string) bool {
	_, ok := winpath.Rest(filepath.Clean(path), filepath.Clean(dir))
	return ok
}

// into reports whether the folder of target lies in folder src, by name or
// because a junction or link on the way leads there. A folder that does not
// exist yet is resolved through its nearest existing parent; any other
// failure to resolve is an error, so that a folder is never copied into
// itself unnoticed. This process looks first; once the job runs elevated, the
// helper looks at what this process may not.
func (j *job) into(target, src string) (bool, error) {
	in, err := j.leadsInto(filepath.Dir(target), src)
	if errors.Is(err, fs.ErrPermission) {
		if el, ok := j.fsys().(elevatedFS); ok {
			return el.Into(target, src)
		}
	}
	return in, err
}

// leadsInto is into as far as this process can tell.
func (j *job) leadsInto(dir, src string) (bool, error) {
	if within(dir, src) {
		return true, nil
	}
	rs, err := j.q.cfg.FinalPath(src)
	if err != nil {
		return false, err
	}
	rd, err := j.finalNear(dir)
	if err != nil {
		return false, err
	}
	return within(rd, rs), nil
}

// finalNear resolves path like FinalPath; for a path that does not exist
// yet it resolves the nearest existing parent and appends the rest.
func (j *job) finalNear(path string) (string, error) {
	var rest []string
	for {
		r, err := j.q.cfg.FinalPath(path)
		if err == nil {
			for i := len(rest) - 1; i >= 0; i-- {
				r = filepath.Join(r, rest[i])
			}
			return r, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(path)
		if parent == path {
			return "", err
		}
		rest = append(rest, filepath.Base(path))
		path = parent
	}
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

// NameError is why ValidName refuses a name.
type NameError struct {
	Reason error // nil: nothing more to say
}

func (e NameError) Error() string {
	if e.Reason == nil {
		return "invalid name"
	}
	return "invalid name: " + e.Reason.Error()
}

// ErrText is the error in the language of the interface (i18n.ErrText).
func (e NameError) ErrText() string {
	if e.Reason == nil {
		return i18n.T("invalid name")
	}
	return i18n.Tf("invalid name: %v", e.Reason)
}

func (e NameError) Unwrap() error { return e.Reason }

// BlankName reports whether name is empty or only ASCII blanks, which counts
// as no name. Other spaces are one: a folder may be named a no-break space
// (U+00A0).
func BlankName(name string) bool { return strings.Trim(name, " \t\r\n") == "" }

// ValidName checks a new name typed by the user. It may end with a dot or a
// space: whether that is possible is up to the file system. Every error is a
// NameError.
func ValidName(name string) error {
	if name == "" || name == "." || name == ".." {
		return NameError{}
	}
	if BlankName(name) {
		return NameError{i18n.Errorf("must not be blank")}
	}
	bad := "/\x00"
	if runtime.GOOS == "windows" {
		bad = `<>:"/\|?*`
	}
	for _, r := range name {
		switch {
		case r < 32: // cannot be seen: escaped
			return NameError{i18n.Errorf("%q is not allowed", r)}
		case strings.ContainsRune(bad, r):
			return NameError{i18n.Errorf("'%c' is not allowed", r)}
		}
	}
	if runtime.GOOS == "windows" && reservedName(name) {
		return NameError{i18n.Errorf("%s is reserved by Windows", name)}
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

// replaceName names the temp file that replaces name: "name.~duxnav<n>", the
// name shortened so that it stays within the 255 characters of a name.
func replaceName(name string) func(int) string {
	if r := []rune(name); len(r) > 200 {
		name = string(r[:200])
	}
	return func(n int) string { return fmt.Sprintf("%s.~duxnav%d", name, n) }
}

// maxTaken bounds the names tried for one temp file when others take them.
const maxTaken = 100

// tempFor returns a free name for the temp file that replaces dst. With
// rights, if dst has rights of its own, the file is created with them (made)
// before it gets any content; the copy then overwrites it.
func (j *job) tempFor(dst string, rights bool) (tmp string, made bool, err error) {
	for n := 0; ; n++ {
		tmp = j.freeName(filepath.Dir(dst), replaceName(filepath.Base(dst)))
		ac, ok := j.fsys().(elevate.ACLCreator)
		if !rights || !ok {
			return tmp, false, nil
		}
		made, err = ac.CreateWithACL(tmp, dst)
		if !errors.Is(err, fs.ErrExist) || n >= maxTaken {
			return tmp, made, err
		}
	}
}
