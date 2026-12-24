package job

import (
	"io/fs"

	"github.com/waringer/DuxNav/internal/elevate"
)

// fixPlaces notes where the paths of the job lie, before anybody is asked for
// administrator rights: what becomes a link later does not lead the elevated
// helper elsewhere.
func (j *job) fixPlaces() {
	if j.q.cfg.Elevate != nil {
		j.places = elevate.FixRoots(j.spec.roots()) // only read from here on
	}
}

// here is where this process looks at p: once the job runs elevated, where the
// helper works, whatever the path of the user leads to by now.
func (j *job) here(p string) string {
	if j.isElevated() {
		return j.places.At(p)
	}
	return p
}

// removeExact removes the entry path only if it lies there, not behind a link.
func removeExact(fsys FS, path string) error {
	if er, ok := fsys.(elevate.ExactRemover); ok {
		return er.RemoveExact(path)
	}
	return &fs.PathError{Op: "remove", Path: path, Err: errUnsupported}
}
