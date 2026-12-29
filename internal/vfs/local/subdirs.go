package local

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path/filepath"

	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

var _ vfs.SubdirProber = FS{}

// probeLimit is the number of entries HasSubdirs reads before it gives up
// and assumes subfolders.
const probeLimit = 2000

// linksToDir reports whether de is a link or a mount point (a volume mounted
// in a folder, a junction) that leads to a folder. Go reports these as
// irregular or symlink, not as directories, but List shows them as folders.
func linksToDir(dir string, de fs.DirEntry) bool {
	if de.Type()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
		return false
	}
	fi, err := winpath.Stat(filepath.Join(dir, de.Name()))
	return err == nil && fi.IsDir()
}

// HasSubdirs reads dir until it finds a folder. Hidden folders count too.
func (FS) HasSubdirs(ctx context.Context, dir string) (bool, error) {
	if _, share, ok := vfs.SplitUNC(dir); ok && share == "" {
		return true, nil // a server has shares
	}
	d, err := openDir(dir)
	if err != nil {
		return false, err
	}
	defer d.Close()
	for read := 0; read < probeLimit; {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		des, rerr := d.ReadDir(256)
		for _, de := range des {
			if de.IsDir() || linksToDir(dir, de) {
				return true, nil
			}
		}
		read += len(des)
		if errors.Is(rerr, io.EOF) {
			if deleted(d) {
				return false, &fs.PathError{Op: "readdir", Path: dir, Err: fs.ErrNotExist}
			}
			return false, nil
		}
		if rerr != nil {
			return false, rerr
		}
	}
	return true, nil
}
