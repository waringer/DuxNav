//go:build windows

package platform

import (
	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// FinalPath returns the path path really leads to, with junctions,
// symbolic links and mount folders on the way resolved. path must exist.
func FinalPath(path string) (string, error) {
	p, err := winpath.UTF16(path)
	if err != nil {
		return "", err
	}
	// Backup semantics opens folders too; no access is needed for the name.
	h, err := windows.CreateFile(p, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	return HandlePath(h)
}

// HandlePath is FinalPath for the file or folder open as h.
func HandlePath(h windows.Handle) (string, error) {
	buf := make([]uint16, windows.MAX_PATH)
	for {
		// Flags 0: FILE_NAME_NORMALIZED | VOLUME_NAME_DOS (drive letters).
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if err != nil {
			return "", err
		}
		if int(n) < len(buf) {
			return winpath.Plain(windows.UTF16ToString(buf[:n])), nil
		}
		buf = make([]uint16, n+1)
	}
}
