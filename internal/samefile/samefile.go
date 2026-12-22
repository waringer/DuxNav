// Package samefile tells whether replacing one entry with another would
// lose the file: both are names of one file, or the one is a link that
// leads to the other. The job queue asks it, and the elevated helper for
// entries the job queue's process has no access to.
package samefile

import (
	"errors"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// maxLinks bounds the links followed from one entry.
const maxLinks = 64

var errTooManyLinks = errors.New("too many links")

// Checker compares entries. Its answers have three values: true, false and,
// with an error, unknown; the error is the reason, without a path.
type Checker struct {
	FileID    func(path string) (platform.FileIdentity, uint32, error) // platform.FileID
	FinalPath func(path string) (string, error)                        // platform.FinalPath
	// Strict: what is missing on the way makes the answer unknown instead
	// of false. For a process that may see less than the one that asks, as
	// the elevated helper, which has no mapped drives.
	Strict bool
}

// Same reports whether replacing dst with src would lose dst: both are one
// file (OneFile) or, with link, src is a link that leads to dst (LeadsTo).
func (c Checker) Same(src, dst string, link bool) (bool, error) {
	same, err := c.OneFile(src, dst)
	if same || !link {
		return same, err
	}
	leads, lerr := c.LeadsTo(src, dst)
	if leads {
		return true, nil
	}
	if err == nil {
		err = lerr
	}
	return false, err
}

// OneFile reports whether a and b are names of one file or folder (hard
// links, or a junction, subst drive or share on the way); a link is asked
// itself, not its target. Without file IDs the paths are compared. Where the
// file system has none, that misses hard links; where an ID could not be
// read for want of access or of the server, different paths leave the
// answer unknown.
func (c Checker) OneFile(a, b string) (bool, error) {
	ia, _, errA := c.FileID(a)
	ib, _, errB := c.FileID(b)
	if errA == nil && errB == nil && ia.Ino != 0 && ib.Ino != 0 {
		return ia == ib, nil
	}
	pa, err := c.entryPath(a)
	if err != nil {
		return false, c.unknown(err)
	}
	pb, err := c.entryPath(b)
	if err != nil {
		return false, c.unknown(err)
	}
	if samePath(pa, pb) {
		return true, nil
	}
	for _, err := range []error{errA, errB} {
		if errors.Is(err, fs.ErrPermission) || platform.IsNetworkError(err) || c.Strict && errors.Is(err, fs.ErrNotExist) {
			return false, reason(err)
		}
	}
	return false, nil
}

// entryPath returns the path of the entry at path with the folders on the
// way resolved, but not the entry itself if it is a link.
func (c Checker) entryPath(path string) (string, error) {
	dir, err := c.FinalPath(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, filepath.Base(path)), nil
}

// LeadsTo reports whether the link src leads to dst, directly or through
// further links: replacing dst with src would leave a link to itself. Two
// links that lead to the same file do not lead to each other.
func (c Checker) LeadsTo(src, dst string) (bool, error) {
	var unknown error // why a false would be a guess
	note := func(err error) {
		if unknown == nil {
			unknown = err
		}
	}
	// The end as the system finds it, also past links of kinds that
	// linkTargets cannot read.
	end, endErr := c.FinalPath(src)
	if endErr == nil {
		same, err := c.OneFile(end, dst)
		if same {
			return true, nil
		}
		note(err)
	} else {
		note(c.unknown(endErr))
	}
	// The links between src and the end.
	todo := []string{src}
	for n := 0; n < len(todo); n++ {
		if n == maxLinks {
			note(errTooManyLinks)
			break
		}
		targets, err := c.linkTargets(todo[n])
		note(err)
		for _, p := range targets {
			if endErr == nil {
				// Not where the system goes: the other reading of a
				// relative target.
				if e, err := c.FinalPath(p); err != nil || !samePath(e, end) {
					continue
				}
			}
			same, err := c.OneFile(p, dst)
			if same {
				return true, nil
			}
			note(err)
			todo = append(todo, p)
		}
	}
	return false, unknown
}

// linkTargets returns the path the link at path leads to, none for
// anything else; an error if it may not be read. A relative target may have
// two readings: Windows starts at the folder as it is reached behind a
// junction, at the real folder behind a symbolic link.
func (c Checker) linkTargets(path string) ([]string, error) {
	t, err := winpath.Readlink(path)
	if errors.Is(err, fs.ErrPermission) || platform.IsNetworkError(err) {
		return nil, reason(err)
	}
	if err != nil {
		return nil, nil
	}
	if filepath.IsAbs(t) {
		return []string{t}, nil
	}
	if vol := filepath.VolumeName(path); vol != "" && strings.HasPrefix(t, `\`) { // \dir\name
		return []string{vol + t}, nil
	}
	dir := filepath.Dir(path)
	out := []string{filepath.Join(dir, t)}
	if real, err := c.FinalPath(dir); err == nil && !samePath(real, dir) {
		out = append(out, filepath.Join(real, t))
	}
	return out, nil
}

// unknown returns why err leaves an answer unknown; nil if it settles it:
// what does not exist is not the other entry. A server that cannot be
// reached settles nothing, though Go counts ERROR_BAD_NETPATH as
// fs.ErrNotExist.
func (c Checker) unknown(err error) error {
	if errors.Is(err, fs.ErrNotExist) && !platform.IsNetworkError(err) && !c.Strict {
		return nil
	}
	return reason(err)
}

// reason returns err without the path, which may lie outside of what the
// caller asked about.
func reason(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
