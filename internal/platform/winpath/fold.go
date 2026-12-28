package winpath

import (
	"os"
	"path/filepath"
	"unicode/utf8"
)

// Paths are the same where Windows says so: it makes each UTF-16 unit upper
// case by a table of its own. strings.EqualFold and strings.ToLower know more
// pairs, "ſ" (U+017F) and "s" for one, which are two names in one folder.
// Outside Windows only equal paths are the same.

// Same reports whether a and b are the same path or name but for the case.
func Same(a, b string) bool {
	if a == b {
		return true
	}
	rest, ok := CutPrefix(a, b)
	return ok && rest == ""
}

// Key returns p in a form that is equal for paths that are the Same, for maps.
func Key(p string) string {
	for i := 0; i < len(p); i++ {
		if c := p[i]; c >= utf8.RuneSelf || upperASCII(c) != c {
			return string(AppendKey(make([]byte, 0, len(p)+8), p))
		}
	}
	return p
}

// VolumeKey returns the Key of the drive (`C:`) or share (`\\server\share`) of
// path, for maps by volume; the root without either. It does not touch the
// disk: a folder that leads to another drive counts for the one it lies on.
func VolumeKey(path string) string {
	if vol := filepath.VolumeName(filepath.FromSlash(path)); vol != "" {
		return Key(vol)
	}
	return string(filepath.Separator)
}

// AppendKey appends the Key of p to b.
func AppendKey(b []byte, p string) []byte {
	for i := 0; i < len(p); {
		if c := p[i]; c < utf8.RuneSelf {
			b = append(b, upperASCII(c))
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(p[i:])
		if up := upper(r); up != r && n > 1 {
			b = utf8.AppendRune(b, up)
		} else {
			b = append(b, p[i:i+n]...) // also half of a surrogate pair
		}
		i += n
	}
	return b
}

// Rest reports whether path is dir itself or lies below it and returns the
// path from there, "" for dir itself. Both are clean and have the same form.
func Rest(path, dir string) (rest string, ok bool) {
	rest, ok = CutPrefix(path, dir)
	switch {
	case !ok || dir == "":
		return "", ok && path == ""
	case rest == "" || os.IsPathSeparator(dir[len(dir)-1]): // C:\
		return rest, true
	case os.IsPathSeparator(rest[0]):
		return rest[1:], true
	}
	return "", false
}

// CutPrefix is strings.CutPrefix for paths that are the Same. The two may differ
// in length: "ɐ" has two bytes, "Ɐ" three.
func CutPrefix(s, prefix string) (rest string, ok bool) {
	for prefix != "" {
		if s == "" {
			return "", false
		}
		if a, b := s[0], prefix[0]; a < utf8.RuneSelf && b < utf8.RuneSelf {
			if a != b && upperASCII(a) != upperASCII(b) {
				return "", false
			}
			s, prefix = s[1:], prefix[1:]
			continue
		}
		r, n := utf8.DecodeRuneInString(s)
		q, m := utf8.DecodeRuneInString(prefix)
		// Bytes that are no UTF-8 (half of a surrogate pair) are only equal to
		// themselves.
		if n == 1 && r == utf8.RuneError || m == 1 && q == utf8.RuneError {
			if s[0] != prefix[0] {
				return "", false
			}
			n, m = 1, 1
		} else if r != q && upper(r) != upper(q) {
			return "", false
		}
		s, prefix = s[n:], prefix[m:]
	}
	return s, true
}
