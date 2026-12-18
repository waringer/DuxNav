package job

import (
	"context"
	"errors"
	"io/fs"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/vfs"
)

// fsys is the file system the job works with: the queue's, or the
// elevated helper's once the job runs elevated.
func (j *job) fsys() FS {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.elevated != nil {
		return j.elevated
	}
	return j.q.cfg.FS
}

func (j *job) isElevated() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.elevated != nil
}

// canElevate reports whether a failure with err can be answered with
// RetryElevated. Every kind of job can run elevated.
func (j *job) canElevate(err error, canRetry bool) bool {
	return canRetry && j.q.cfg.Elevate != nil &&
		errors.Is(err, fs.ErrPermission) && !j.isElevated()
}

// elevate switches the job to the elevated helper.
func (j *job) elevate() error {
	fsys, release, err := j.q.cfg.Elevate(j.ctx, j.spec.roots())
	if err != nil {
		return err
	}
	j.mu.Lock()
	j.elevated, j.unlease = elevatedFS{fsys}, release
	j.mu.Unlock()
	j.q.changed()
	return nil
}

// endElevation ends the job's use of the helper.
func (j *job) endElevation() {
	j.mu.Lock()
	release := j.unlease
	j.unlease = nil
	j.mu.Unlock()
	if release != nil {
		release()
	}
}

// elevatedFS marks the errors of the helper's file system: an access
// denied from before the job ran elevated is retried at once, one from the
// helper is asked about (report).
type elevatedFS struct{ FS }

// elevatedError is an error of the elevated helper.
type elevatedError struct{ error }

func (e elevatedError) Unwrap() error { return e.error }

func mark(err error) error {
	if err == nil {
		return nil
	}
	return elevatedError{err}
}

func fromHelper(err error) bool {
	var e elevatedError
	return errors.As(err, &e)
}

func (f elevatedFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	return mark(f.FS.List(ctx, dir, out))
}

func (f elevatedFS) Stat(dir, name string) (vfs.Entry, error) {
	e, err := f.FS.Stat(dir, name)
	return e, mark(err)
}

func (f elevatedFS) Mkdir(path string) error             { return mark(f.FS.Mkdir(path)) }
func (f elevatedFS) Rename(from, to string) error        { return mark(f.FS.Rename(from, to)) }
func (f elevatedFS) RenameReplace(from, to string) error { return mark(f.FS.RenameReplace(from, to)) }
func (f elevatedFS) Remove(path string) error            { return mark(f.FS.Remove(path)) }
func (f elevatedFS) Flush(path string) error             { return mark(f.FS.Flush(path)) }
func (f elevatedFS) CopyDirLink(src, dst string) error   { return mark(f.FS.CopyDirLink(src, dst)) }
func (f elevatedFS) CopyMeta(src, dst string) error      { return mark(f.FS.CopyMeta(src, dst)) }
func (f elevatedFS) HardLink(src, dst string) error      { return mark(f.FS.HardLink(src, dst)) }
func (f elevatedFS) Symlink(target, dst string, dir bool) error {
	return mark(f.FS.Symlink(target, dst, dir))
}
func (f elevatedFS) Junction(target, dst string) error { return mark(f.FS.Junction(target, dst)) }
func (f elevatedFS) Create(path string, data []byte) error {
	return mark(f.FS.Create(path, data))
}
func (f elevatedFS) InheritACL(path string) error {
	ai, ok := f.FS.(elevate.ACLInheriter)
	if !ok {
		return mark(errUnsupported)
	}
	return mark(ai.InheritACL(path))
}
func (f elevatedFS) CopyFile(ctx context.Context, src, dst string, overwrite bool, progress func(done, total int64)) error {
	return mark(f.FS.CopyFile(ctx, src, dst, overwrite, progress))
}

// Linker is implemented by a file system that also creates shortcuts, as
// the elevated helper's does.
type Linker interface {
	Link(ctx context.Context, lnk, target string) error
}

// linker returns how the job creates shortcuts: the helper's way once it
// runs elevated (if the helper can), else Config.Link; nil: not supported.
func (j *job) linker() func(ctx context.Context, lnk, target string) error {
	j.mu.Lock()
	el := j.elevated
	j.mu.Unlock()
	if el == nil {
		return j.q.cfg.Link
	}
	// Elevated but without shortcuts: an error of the helper, so that a
	// denied Config.Link is not retried unasked again and again.
	l, ok := el.(elevatedFS).FS.(Linker)
	if !ok {
		return func(context.Context, string, string) error { return mark(errUnsupported) }
	}
	return func(ctx context.Context, lnk, target string) error { return mark(l.Link(ctx, lnk, target)) }
}
