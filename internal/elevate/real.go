package elevate

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// folders are what the calls of a lease may touch: the roots as the job
// named them, and where they really lie (normalized).
type folders struct {
	roots, real []string
	readOnly    bool // only opStat, opList, opWatch and opRead (Client.LeaseRead)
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

// opened returns the check of what was opened as path: a folder on the way may
// have become a link since checkRequest, so what counts is where it really lies.
func (f *folders) opened(path string) func(real string) error {
	return func(real string) error {
		if n, ok := normalize(real); !ok || !inRoots(n, f.real) {
			return i18n.Errorf("%w: %s leads to %s", ErrOutsideJob, path, real)
		}
		return nil
	}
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
		r, err := final(winpath.Long(p))
		if err == nil {
			p = r
			break
		}
		if platform.IsForeignJunction(err) {
			return "", i18n.Errorf("%w: %s", ErrForeignLink, p)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", i18n.Errorf("cannot tell where %s leads: %w", p, err)
		}
		parent := filepath.Dir(p)
		if parent == p {
			break // no such drive here; the call itself will say so
		}
		if _, err := winpath.Lstat(p); err == nil {
			return "", i18n.Errorf("%w: %s is a link to something missing", ErrOutsideJob, p)
		}
		rest = append(rest, filepath.Base(p))
		p = parent
	}
	for _, name := range slices.Backward(rest) {
		p = strings.TrimSuffix(p, sepOf()) + sepOf() + name
	}
	return p, nil
}
