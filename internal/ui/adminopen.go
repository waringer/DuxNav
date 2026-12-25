package ui

import (
	"context"
	"errors"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/platform/elevation"
	"github.com/waringer/DuxNav/internal/vfs"
)

// openAdmin is app.Lister.OpenAdmin of the listers ("Open as admin"): the
// elevated helper of the window for reading, shared with the jobs; a
// variable for tests, which must not start it.
var openAdmin = func(u *Window) func(context.Context, string) (vfs.Provider, func(), error) {
	if !elevation.Supported {
		return nil
	}
	return u.openAdmin
}

func (u *Window) openAdmin(ctx context.Context, dir string) (vfs.Provider, func(), error) {
	p, release, err := u.elevManager().GetRead(ctx, []string{dir})
	if err != nil {
		return nil, nil, openAdminErr(err)
	}
	return adminFS{p}, release, nil
}

// openAdminErr is err of the manager as the lister knows it.
func openAdminErr(err error) error {
	switch {
	case errors.Is(err, elevation.ErrDeclined):
		return app.ErrAdminDeclined
	case errors.Is(err, elevation.ErrBlocked):
		return app.ErrAdminBlocked
	}
	return err
}

// adminFS is the helper's file system with the refusals of the helper as
// the errors the lister knows.
type adminFS struct{ p vfs.Provider }

func (f adminFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	return adminErr(f.p.List(ctx, dir, out))
}

func (f adminFS) Stat(dir, name string) (vfs.Entry, error) {
	e, err := f.p.Stat(dir, name)
	return e, adminErr(err)
}

func (f adminFS) Watch(ctx context.Context, dir string, out func(vfs.Changes)) error {
	w, ok := f.p.(vfs.Watcher)
	if !ok {
		return vfs.ErrUnsupported
	}
	return adminErr(w.Watch(ctx, dir, out))
}

// ReadRange is that of the helper; its lease is for reading.
func (f adminFS) ReadRange(path string, off int64, n int) (vfs.FileRange, error) {
	r, ok := f.p.(vfs.RangeReader)
	if !ok {
		return vfs.FileRange{}, vfs.ErrUnsupported
	}
	out, err := r.ReadRange(path, off, n)
	return out, adminErr(err)
}

// ReadZone is that of the helper.
func (f adminFS) ReadZone(path string) (vfs.FileRange, error) {
	r, ok := f.p.(vfs.ZoneReader)
	if !ok {
		return vfs.FileRange{}, vfs.ErrUnsupported
	}
	out, err := r.ReadZone(path)
	return out, adminErr(err)
}

func adminErr(err error) error {
	switch {
	case errors.Is(err, elevate.ErrGone), errors.Is(err, elevate.ErrNotLeased):
		return app.ErrAdminEnded
	case errors.Is(err, elevate.ErrOutsideJob), errors.Is(err, elevate.ErrForeignLink):
		// Opened as admin itself, the folder is found behind the link.
		return app.ErrAdminOutside
	}
	return err
}
