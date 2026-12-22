package main

import (
	"context"
	"errors"

	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/shell"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// helperFS is what the elevated helper serves: the local file system,
// shortcuts and the recycle bin.
type helperFS struct {
	local.FS
	ops *shell.Lane
}

var (
	_ elevate.Linker   = (*helperFS)(nil)
	_ elevate.Recycler = (*helperFS)(nil)
)

// newHelperFS returns the file system of the elevated helper.
func newHelperFS() elevate.FS { return &helperFS{ops: shell.NewLane(nil)} }

func (*helperFS) Link(ctx context.Context, lnk, target string) error {
	return platform.CreateLink(ctx, lnk, target)
}

// Recycle moves paths into the recycle bin; the questions of the shell
// belong to owner, a window of the main process.
func (f *helperFS) Recycle(ctx context.Context, paths []string, owner uintptr, done func(orig, bin string)) error {
	err := f.ops.Recycle(ctx, paths, owner, done)
	if errors.Is(err, shell.ErrAborted) && ctx.Err() == nil {
		return elevate.ErrDeclined
	}
	if errors.Is(err, shell.ErrNoBin) {
		return elevate.ErrNoBin
	}
	return err
}
