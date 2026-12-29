package local

import (
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// The platform calls of openDir; variables so tests can fake them.
var (
	// reconnect connects the remembered network drive of a folder that
	// failed to open.
	reconnect = platform.Reconnect
	// networkError reports whether an open failed for an unreachable server.
	networkError = platform.IsNetworkError
	// onNetworkDrive reports whether a path lies on a network drive.
	onNetworkDrive = platform.IsNetworkPath
	// shares lists the shares of a server.
	shares = platform.Shares
)

// openDir opens dir. When that fails and dir lies on a remembered network
// drive that is not connected, it connects the drive silently and opens dir
// again, like Explorer does. A failed connect returns the
// platform.ReconnectError instead of the error of the open.
//
// It also keeps the disconnected marks of network drives: an open that fails
// with a network error marks the drive, a successful one clears the mark
// (platform.SetDriveOffline, which notifies a change).
func openDir(dir string) (*winpath.File, error) {
	d, err := tryOpen(dir)
	if err == nil {
		return d, nil
	}
	if networkError(err) && onNetworkDrive(dir) {
		platform.SetDriveOffline(dir, true)
	}
	return nil, err
}

func tryOpen(dir string) (*winpath.File, error) {
	d, err := winpath.OpenDir(dir)
	if err != nil {
		tried, rerr := reconnect(dir)
		if !tried {
			return nil, err
		}
		if rerr != nil {
			return nil, rerr
		}
		if d, err = winpath.OpenDir(dir); err != nil {
			return nil, err
		}
	}
	platform.SetDriveOffline(dir, false) // memory only: no syscall
	return d, nil
}
