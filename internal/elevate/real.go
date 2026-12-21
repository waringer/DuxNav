package elevate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// folders are what the calls of a lease may touch: the roots as the job
// named them, and where they really lie (normalized).
type folders struct {
	roots, real []string
}

// resolver returns where an existing path really leads to, with junctions
// and links resolved (platform.FinalPath).
type resolver func(path string) (string, error)

// newFolders resolves roots, which validRoots accepted. A root counts as
// the entry itself and, if it is a link, also as what it leads to: the
// target folder of a job may be a junction. One that cannot be resolved
// opens nothing.
func newFolders(roots []string, final resolver) *folders {
	f := &folders{roots: slices.Clone(roots)}
	for _, r := range roots {
		n, _ := normalize(r)
		for _, follow := range []bool{false, true} {
			if p, err := final.real(n, follow); err == nil && !slices.Contains(f.real, p) {
				f.real = append(f.real, p)
			}
		}
	}
	return f
}

// real returns where the normalized path p really lies. With follow a link
// at p itself is resolved too, otherwise only those on the way to it. What
// does not exist yet lies below its nearest existing parent; a link that
// leads nowhere is an error, since writing through it would create its
// target.
func (final resolver) real(p string, follow bool) (string, error) {
	var rest []string
	if parent := filepath.Dir(p); !follow && parent != p {
		rest = append(rest, filepath.Base(p))
		p = parent
	}
	for {
		r, err := final(longForm(p))
		if err == nil {
			p = r
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("cannot tell where %s leads: %w", p, err)
		}
		parent := filepath.Dir(p)
		if parent == p {
			break // no such drive here; the call itself will say so
		}
		if _, err := os.Lstat(longForm(p)); err == nil {
			return "", fmt.Errorf("%w: %s is a link to something missing", ErrOutsideJob, p)
		}
		rest = append(rest, filepath.Base(p))
		p = parent
	}
	for _, name := range slices.Backward(rest) {
		p = strings.TrimSuffix(p, sepOf()) + sepOf() + name
	}
	return p, nil
}

// longForm returns the normalized path p as the file system calls use it:
// on Windows with `\\?\`, which also allows long paths.
func longForm(p string) string {
	switch {
	case !windowsPaths:
		return p
	case strings.HasPrefix(p, `\\`):
		return `\\?\UNC\` + p[2:]
	}
	return `\\?\` + p
}
