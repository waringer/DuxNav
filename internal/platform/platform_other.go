//go:build !windows

package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"golang.org/x/sys/unix"
)

// Drives returns the file system root. Mount point enumeration follows with
// Linux/macOS support.
func Drives() []Drive {
	d := Drive{Root: "/", Label: "Root", Type: DriveFixed, Ready: true}
	d.Free, d.Total, _ = DiskFree("/")
	return []Drive{d}
}

// IsNetworkPath reports whether path lies on a network file system. Not yet
// detected outside Windows.
func IsNetworkPath(string) bool { return false }

// Shares lists the disk shares of a server; only supported on Windows.
func Shares(string) ([]string, error) { return nil, errors.ErrUnsupported }

// DiskFree returns the bytes available to the caller and the total size of
// the file system containing path.
func DiskFree(path string) (free, total uint64, err error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	bs := uint64(st.Bsize)
	return uint64(st.Bavail) * bs, uint64(st.Blocks) * bs, nil
}

// Open opens path with its associated application.
func Open(path string) error {
	cmd := "xdg-open"
	if runtime.GOOS == "darwin" {
		cmd = "open"
	}
	return exec.Command(cmd, path).Start()
}

// UIFont is the preferred UI typeface of the platform.
func UIFont() string { return "" }

// LinkTarget is only supported on Windows.
func LinkTarget(string) (string, error) { return "", errors.ErrUnsupported }

// ReadLink is only supported on Windows.
func ReadLink(string) (Link, error) { return Link{}, errors.ErrUnsupported }

// ReadLinkData is only supported on Windows.
func ReadLinkData([]byte) (Link, error) { return Link{}, errors.ErrUnsupported }

// KnownFolders returns the home folder; the XDG user folders follow with
// Linux support.
func KnownFolders() []KnownFolder {
	if h, err := os.UserHomeDir(); err == nil {
		return []KnownFolder{{ID: "home", Name: "place\x04Home", Path: h}}
	}
	return nil
}

// ExpandEnv expands $VAR references.
func ExpandEnv(s string) string { return os.ExpandEnv(s) }

// DoubleClickTime is the double click interval; desktop settings are not
// read yet outside Windows.
func DoubleClickTime() time.Duration { return 500 * time.Millisecond }

// FinalPath returns the path path really leads to, with symbolic links on
// the way resolved. path must exist.
func FinalPath(path string) (string, error) {
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return filepath.Abs(p)
}

// IsForeignJunction: only Windows can refuse to follow links (see
// BlockForeignJunctions there).
func IsForeignJunction(error) bool { return false }

// IsElevated and ElevatedByUAC: administrator rights are not looked at outside
// Windows yet.
func IsElevated() bool { return false }

func ElevatedByUAC() bool { return false }

// RealCase returns path unchanged: file systems outside Windows keep the
// case of names, so there is nothing to correct.
func RealCase(path string) string { return path }

// VolumeOf returns the file system device of path (or of its nearest
// existing parent). The kind is not detected yet.
func VolumeOf(path string) (Volume, error) {
	for {
		var st unix.Stat_t
		err := unix.Stat(path, &st)
		if err == nil {
			return Volume{ID: fmt.Sprint(st.Dev), Kind: VolumeHDD}, nil
		}
		parent := filepath.Dir(path)
		if parent == path {
			return Volume{}, err
		}
		path = parent
	}
}

// CreateLink is only supported on Windows.
func CreateLink(context.Context, string, string) error { return errors.ErrUnsupported }

// LinkData is only supported on Windows.
func LinkData(context.Context, string, string) ([]byte, error) { return nil, errors.ErrUnsupported }

// InheritACL does nothing: there are no inherited rights to take again.
func InheritACL(string) error { return nil }

// DriveTypeOf returns the type of the drive path lies on; not yet detected
// outside Windows.
func DriveTypeOf(string) DriveType { return DriveUnknown }

// rememberedDrives lists persistent network drive connections; there are
// none outside Windows.
func rememberedDrives() []remembered { return nil }

func osConnUnavailable(string) (string, bool) { return "", false }

func osRestoreConn(string) error { return errors.ErrUnsupported }

func osNeedsSignIn(error) bool { return false }

func osIsNetErr(error) bool { return false }

// CurrentUserSID, RealFolder, GrantRead, UserRights and SetUserRights are only
// supported on Windows.
func CurrentUserSID() (string, error) { return "", errors.ErrUnsupported }

// RemoveExact is os.Remove for now: there is no elevated helper here.
func RemoveExact(path string) error { return os.Remove(path) }

func RealFolder(string) (Folder, error) { return Folder{}, errors.ErrUnsupported }

func UserRights(Folder, string) (string, error) { return "", errors.ErrUnsupported }

func GrantRead(Folder, string) (before, after string, err error) {
	return "", "", errors.ErrUnsupported
}

func SetUserRights(Folder, string, string) error { return errors.ErrUnsupported }
