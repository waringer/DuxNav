// Package local implements vfs.Provider for the local file system.
package local

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path/filepath"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
)

// DefaultBatch is the number of entries read and delivered per batch.
const DefaultBatch = 1024

// FS is the local file system provider.
type FS struct {
	Batch int // entries per batch; DefaultBatch if 0
}

var (
	_ vfs.Provider = FS{}
	_ vfs.Opener   = FS{}
)

// Open opens the file path for reading.
func (FS) Open(path string) (io.ReadCloser, error) { return winpath.Open(path) }

// List streams dir in batches. On Windows os.ReadDir already carries size,
// time and attributes from FindNextFile, so Info() needs no extra syscall.
func (f FS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	if server, share, ok := vfs.SplitUNC(dir); ok && share == "" {
		return listShares(server, out)
	}
	batch := f.Batch
	if batch <= 0 {
		batch = DefaultBatch
	}
	d, err := openDir(dir)
	if err != nil {
		return err
	}
	defer d.Close()

	buf := make([]vfs.Entry, 0, batch)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		des, rerr := d.ReadDir(batch)
		for _, de := range des {
			if e, ok := entryOf(dir, de); ok {
				buf = append(buf, e)
			}
		}
		if len(buf) > 0 {
			out(buf)
			buf = buf[:0]
		}
		if errors.Is(rerr, io.EOF) {
			return nil
		}
		if rerr != nil {
			return rerr
		}
	}
}

// listShares lists the shares of a server (`\\server`) as folders. Like
// openDir it marks the server disconnected on a network error and clears
// the mark when the listing works.
func listShares(server string, out func([]vfs.Entry)) error {
	root := `\\` + server
	names, err := shares(server)
	if err != nil {
		if networkError(err) {
			platform.SetDriveOffline(root, true)
		}
		return err
	}
	platform.SetDriveOffline(root, false)
	es := make([]vfs.Entry, len(names))
	for i, n := range names {
		es[i] = vfs.Entry{Name: n, Attr: vfs.AttrDir}
	}
	if len(es) > 0 {
		out(es)
	}
	return nil
}

// Stat returns the entry name in dir without following a final link.
func (FS) Stat(dir, name string) (vfs.Entry, error) {
	info, err := winpath.Lstat(filepath.Join(dir, name))
	if err != nil {
		return vfs.Entry{}, err
	}
	return entryFromInfo(dir, name, info, info.IsDir()), nil
}

func entryOf(dir string, de fs.DirEntry) (vfs.Entry, bool) {
	info, err := de.Info()
	if err != nil {
		return vfs.Entry{}, false // vanished between ReadDir and Info
	}
	return entryFromInfo(dir, de.Name(), info, de.IsDir()), true
}

func entryFromInfo(dir, name string, info fs.FileInfo, isDir bool) vfs.Entry {
	e := vfs.Entry{
		Name:    name,
		Size:    info.Size(),
		ModTime: info.ModTime().Unix(),
		Created: createdOf(info),
		Attr:    attrsOf(info),
	}
	if isDir {
		e.Attr |= vfs.AttrDir
	}
	if e.Attr&vfs.AttrLink != 0 && e.Attr&vfs.AttrDir == 0 {
		// Links are reported without following them; resolve the target so
		// links to directories can be entered. Rare, so the extra stat is fine.
		ti, err := winpath.Stat(filepath.Join(dir, e.Name))
		if err == nil && ti.IsDir() || err != nil && folderLink(info) {
			// A folder link whose target is gone stays a folder: it sorts
			// with the folders and is entered (and reported) like one.
			e.Attr |= vfs.AttrDir
		}
	}
	if e.IsDir() {
		e.Size = 0
	}
	return e
}
