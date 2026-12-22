//go:build windows

package platform

import (
	"strings"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// FinalPath returns the path path really leads to, with junctions,
// symbolic links and mount folders on the way resolved. path must exist.
func FinalPath(path string) (string, error) {
	p, err := windows.UTF16PtrFromString(winpath.Exact(path))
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
	buf := make([]uint16, windows.MAX_PATH)
	for {
		// Flags 0: FILE_NAME_NORMALIZED | VOLUME_NAME_DOS (drive letters).
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if err != nil {
			return "", err
		}
		if int(n) < len(buf) {
			return stripLongPrefix(windows.UTF16ToString(buf[:n])), nil
		}
		buf = make([]uint16, n+1)
	}
}

// stripLongPrefix turns `\\?\C:\a` into `C:\a` and `\\?\UNC\srv\share`
// into `\\srv\share`.
func stripLongPrefix(p string) string {
	const long, unc = `\\?\`, `\\?\UNC\`
	switch {
	case strings.HasPrefix(p, unc):
		return `\\` + p[len(unc):]
	case strings.HasPrefix(p, long):
		return p[len(long):]
	}
	return p
}
