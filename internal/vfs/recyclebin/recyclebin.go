// Package recyclebin implements vfs.Provider for the recycle bin, a virtual
// folder: its entries are the items of the bins of all drives. Which items
// there are comes from the system (Items); name, origin and time of deletion
// from the record ($I…) next to each item ($R…).
package recyclebin

import (
	"context"
	"encoding/binary"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// FS is the recycle bin provider.
type FS struct {
	// Items lists the paths of the items in the bin ($R…). nil: there is no
	// recycle bin (List answers vfs.ErrUnsupported).
	Items func(ctx context.Context) ([]string, error)
}

var _ vfs.Provider = FS{}

// List delivers all items of the bin in one batch, whatever dir is. Name is
// the item's path in the bin; Ext carries the name shown, the folder it came
// from and the time of deletion. It reads the disk: not on the UI goroutine.
func (f FS) List(ctx context.Context, _ string, out func([]vfs.Entry)) error {
	if f.Items == nil {
		return vfs.ErrUnsupported
	}
	paths, err := f.Items(ctx)
	if err != nil {
		return err
	}
	es := make([]vfs.Entry, 0, len(paths))
	for _, p := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		if e, ok := Entry(p); ok {
			es = append(es, e)
		}
	}
	if len(es) > 0 {
		out(es)
	}
	return nil
}

// Stat is not supported: the bin is listed as a whole.
func (FS) Stat(_, _ string) (vfs.Entry, error) { return vfs.Entry{}, vfs.ErrUnsupported }

// Entry builds the entry of the item p in a bin ($R…); false if p is gone.
// Without a readable record the item's own name is shown.
func Entry(p string) (vfs.Entry, bool) {
	e, err := local.FS{}.Stat(filepath.Dir(p), filepath.Base(p))
	if err != nil {
		return vfs.Entry{}, false
	}
	e.Name = p
	ext := &vfs.EntryExt{Display: filepath.Base(p)}
	if info, err := ReadInfo(InfoPath(p)); err == nil {
		e.Size = info.Size
		ext.Display = filepath.Base(info.Path)
		ext.Origin = filepath.Dir(info.Path)
		ext.Deleted = info.Deleted.Unix()
	}
	e.Ext = ext
	return e, true
}

// InfoPath is the record ($I…) of the item p ($R…); "" if p is not named
// like an item.
func InfoPath(p string) string {
	name := filepath.Base(p)
	if len(name) < 3 || !strings.HasPrefix(name, "$R") {
		return ""
	}
	return filepath.Join(filepath.Dir(p), "$I"+name[2:])
}

// Info is the content of a record ($I…).
type Info struct {
	Path    string    // where the item was deleted
	Size    int64     // its size, a folder's with all its content
	Deleted time.Time // when
}

// ReadInfo reads the record path.
func ReadInfo(path string) (Info, error) {
	if path == "" {
		return Info{}, errBadInfo
	}
	b, err := winpath.ReadFile(path)
	if err != nil {
		return Info{}, err
	}
	return ParseInfo(b)
}

var errBadInfo = errors.New("not a recycle bin record") //i18n:skip never shown: the item goes without its record

// ParseInfo decodes a record: version 1 (Windows Vista to 8) has the path in
// 260 UTF-16 units, version 2 (Windows 10 on) with its length before it.
func ParseInfo(b []byte) (Info, error) {
	if len(b) < 24 {
		return Info{}, errBadInfo
	}
	le := binary.LittleEndian
	version := le.Uint64(b)
	info := Info{
		Size:    int64(le.Uint64(b[8:])),
		Deleted: fileTime(le.Uint64(b[16:])),
	}
	var name []byte
	switch version {
	case 1:
		name = b[24:]
	case 2:
		if len(b) < 28 {
			return Info{}, errBadInfo
		}
		n := int(le.Uint32(b[24:]))
		name = b[28:]
		if n*2 < len(name) {
			name = name[:n*2]
		}
	default:
		return Info{}, errBadInfo
	}
	u := make([]uint16, 0, len(name)/2)
	for i := 0; i+1 < len(name); i += 2 {
		c := le.Uint16(name[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	if len(u) == 0 {
		return Info{}, errBadInfo
	}
	info.Path = winpath.FromUTF16(u)
	return info, nil
}

// fileTime converts a Windows FILETIME (100 ns since 1601).
func fileTime(ft uint64) time.Time {
	const epochDiff = 116444736000000000 // 1601 to 1970 in 100 ns
	if ft < epochDiff {
		return time.Time{}
	}
	ft -= epochDiff
	return time.Unix(int64(ft/1e7), int64(ft%1e7)*100)
}
