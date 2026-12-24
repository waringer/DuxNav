package shell

import (
	"os"
	"path/filepath"

	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// exactDelete watches over a RecycleExact: before each of paths its folder is
// checked and held, afterwards the entry in the recycle bin is compared. It
// runs on the worker thread.
type exactDelete struct {
	paths pathIndex
	at    string // the one of paths that is held
	held  *platform.HeldEntry
	err   error // why the operation has to end
}

// before is called before the shell deletes the item path; false: it must not.
func (x *exactDelete) before(path string) bool {
	if x.err != nil {
		return false
	}
	if x.held != nil && below(path, x.at) {
		return true // a part of the entry
	}
	x.release()
	p, ok := x.paths.find(path)
	if !ok {
		x.err = &os.PathError{Op: "recycle", Path: path, Err: platform.ErrNotThere}
		return false
	}
	h, err := platform.HoldEntry(p)
	if err != nil {
		x.err = &os.PathError{Op: "recycle", Path: p, Err: err}
		return false
	}
	x.at, x.held = p, h
	return true
}

// after is called when the shell is done with the item path, which is bin now
// ("": not in the recycle bin); false: it was another entry.
func (x *exactDelete) after(path, bin string, ok bool) bool {
	if x.held == nil || !sameName(path, x.at) {
		return true
	}
	defer x.release()
	if !ok || bin == "" || x.held.Became(bin) {
		return true
	}
	dlog.Errorf("recycle: %s: another entry took its place and is in the recycle bin as %s", x.at, bin)
	x.err = &os.PathError{Op: "recycle", Path: x.at, Err: platform.ErrOtherEntry}
	return false
}

func (x *exactDelete) release() {
	if x.held != nil {
		x.held.Close()
		x.held = nil
	}
}

// pathIndex finds the path a caller gave for the one the shell reports, which
// may differ in case. There may be very many.
type pathIndex map[string]string

func indexPaths(paths []string) pathIndex {
	x := make(pathIndex, len(paths))
	for _, p := range paths {
		k := winpath.Key(filepath.Clean(p))
		if _, ok := x[k]; !ok { // the first one counts
			x[k] = p
		}
	}
	return x
}

func (x pathIndex) find(path string) (given string, ok bool) {
	given, ok = x[winpath.Key(filepath.Clean(path))]
	return given, ok
}

func sameName(a, b string) bool {
	return winpath.Same(filepath.Clean(a), filepath.Clean(b))
}

func below(path, dir string) bool {
	rest, ok := winpath.Rest(filepath.Clean(path), filepath.Clean(dir))
	return ok && rest != ""
}
