package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// HeldEntry is an entry whose folder is held open: nobody can rename or replace
// that folder or one above it meanwhile. It is for the shell, which takes only
// paths.
type HeldEntry struct {
	dir windows.Handle
	id  fileID
}

// fileID tells the entries of all volumes apart; zero: not known.
type fileID struct{ volume, high, low uint32 }

// HoldEntry holds the folder of the entry path, which must really lie there:
// ErrNotThere otherwise. Close the result.
func HoldEntry(path string) (*HeldEntry, error) {
	p := filepath.Clean(winpath.Plain(path))
	up := filepath.Dir(p)
	if up == p || !filepath.IsAbs(p) {
		return nil, fs.ErrInvalid
	}
	// Windows looks at the share mode only of handles that read or write the
	// content.
	const share = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE
	dir, err := openThereShared(up, windows.FILE_LIST_DIRECTORY|windows.FILE_READ_ATTRIBUTES, share, windows.FILE_DIRECTORY_FILE)
	if errors.Is(err, fs.ErrPermission) {
		dir, err = openThereShared(up, windows.FILE_READ_ATTRIBUTES, share, windows.FILE_DIRECTORY_FILE)
	}
	if err != nil {
		return nil, err
	}
	h := &HeldEntry{dir: dir}
	e, err := ntOpen(dir, filepath.Base(p), windows.FILE_READ_ATTRIBUTES, shareAll, windows.FILE_OPEN_REPARSE_POINT)
	switch {
	case err == nil:
		h.id = idOf(e)
		windows.CloseHandle(e)
	case !errors.Is(err, fs.ErrPermission): // the shell may be able to all the same
		h.Close()
		return nil, movedError(err)
	}
	exactOpened()
	return h, nil
}

// Became reports whether the entry now lies at path, on the same volume; also
// true if that cannot be told.
func (h *HeldEntry) Became(path string) bool {
	if h.id == (fileID{}) {
		return true
	}
	e, err := openEntry(path, windows.FILE_READ_ATTRIBUTES, shareAll, windows.FILE_OPEN_REPARSE_POINT)
	if err != nil {
		return true
	}
	defer windows.CloseHandle(e)
	id := idOf(e)
	return id == (fileID{}) || id == h.id
}

func (h *HeldEntry) Close() { windows.CloseHandle(h.dir) }

// HandleID tells the file open as h from all others, also after it was moved
// and on other volumes; "" if its file system cannot (FAT).
func HandleID(h windows.Handle) string {
	id := idOf(h)
	if id == (fileID{}) {
		return ""
	}
	return fmt.Sprintf("%08x-%08x%08x", id.volume, id.high, id.low)
}

// idOf is the ID of the entry open as h, if its file system keeps it when the
// entry is moved: FAT does not.
func idOf(h windows.Handle) fileID {
	var flags uint32
	if err := windows.GetVolumeInformationByHandle(h, nil, 0, nil, nil, &flags, nil, 0); err != nil || flags&windows.FILE_PERSISTENT_ACLS == 0 {
		return fileID{}
	}
	var i windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &i); err != nil {
		return fileID{}
	}
	return fileID{i.VolumeSerialNumber, i.FileIndexHigh, i.FileIndexLow}
}
