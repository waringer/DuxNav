package winpath

import (
	"os"
	"path/filepath"
)

// Resolve returns the full path that p, a typed path or the target of a
// link, means in the folder base: a full path itself, a drive ("C:") its
// root, one from the root without a drive (`\x`) that of the volume of base,
// a relative one below base. It only reads the text, so that a name keeps
// the dot or space at its end and nothing depends on the working folder of
// the process. ok is false for what cannot be told: a relative path without
// a full base, and "C:x", which counts from a folder of the process.
func Resolve(base, p string) (full string, ok bool) {
	if filepath.IsAbs(p) {
		return filepath.Clean(p), true
	}
	if vol := filepath.VolumeName(p); vol != "" {
		if vol != p {
			return "", false
		}
		return p + string(filepath.Separator), true
	}
	if !filepath.IsAbs(base) {
		return "", false
	}
	if p != "" && os.IsPathSeparator(p[0]) {
		return filepath.Clean(filepath.VolumeName(base) + p), true
	}
	return filepath.Join(base, p), true
}
