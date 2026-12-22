//go:build windows

package platform

import (
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

func init() {
	// No "insert a disk" dialogs when probing empty card readers or drives.
	windows.SetErrorMode(windows.SEM_FAILCRITICALERRORS | windows.SEM_NOOPENFILEERRORBOX)
}

// Drives returns all logical drives and the remembered network drives that
// are not connected (Disconnected). A drive that does not answer within a
// second comes back as Pending; its answer is then notified (see
// SetOnDriveChange). Call it off the UI goroutine.
func Drives() []Drive {
	return markOffline(mergeRemembered(logicalDrives(), rememberedDrives()))
}

var driveAsks = newDriveQueries(queryDrive, notifyDriveChange)

func logicalDrives() []Drive {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var out []Drive
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		p, _ := windows.UTF16PtrFromString(root)
		out = append(out, Drive{Root: root, Type: rootType(p)})
	}
	return driveAsks.all(out)
}

// queryDrive completes d, whose Root and Type are set. It may hang.
func queryDrive(d Drive) Drive {
	p, _ := windows.UTF16PtrFromString(d.Root)
	var label, fs [windows.MAX_PATH + 1]uint16
	if err := windows.GetVolumeInformation(p, &label[0], uint32(len(label)), nil, nil, nil, &fs[0], uint32(len(fs))); err == nil {
		d.Ready = true
		d.Label = windows.UTF16ToString(label[:])
		d.FS = windows.UTF16ToString(fs[:])
	}
	if d.Ready {
		d.Free, d.Total, _ = DiskFree(d.Root)
	}
	return d
}

// DiskFree returns the bytes available to the caller and the total size of
// the volume containing path.
func DiskFree(path string) (free, total uint64, err error) {
	p, err := winpath.UTF16(path)
	if err != nil {
		return 0, 0, err
	}
	var totalFree uint64
	err = windows.GetDiskFreeSpaceEx(p, &free, &total, &totalFree)
	return free, total, err
}

// IsNetworkPath reports whether path is a UNC path or lies on a mapped
// network drive.
func IsNetworkPath(path string) bool {
	if len(path) >= 2 && path[0] == '\\' && path[1] == '\\' {
		return !strings.HasPrefix(path, `\\?\`) && !strings.HasPrefix(path, `\\.\`) ||
			len(path) > 8 && strings.EqualFold(path[:8], `\\?\UNC\`)
	}
	if len(path) < 2 || path[1] != ':' {
		return false
	}
	p, _ := windows.UTF16PtrFromString(path[:2] + `\`)
	return windows.GetDriveType(p) == windows.DRIVE_REMOTE
}

var (
	netapi32         = windows.NewLazySystemDLL("netapi32.dll")
	procNetShareEnum = netapi32.NewProc("NetShareEnum")
)

// shareInfo1 is SHARE_INFO_1.
type shareInfo1 struct {
	netname *uint16
	typ     uint32
	remark  *uint16
}

const (
	stypeMask       = 0xff       // STYPE_DISKTREE, STYPE_PRINTQ, ...
	stypeDisktree   = 0          // STYPE_DISKTREE
	stypeSpecial    = 0x80000000 // STYPE_SPECIAL: admin shares like C$, IPC$
	maxPreferredLen = 0xffffffff // MAX_PREFERRED_LENGTH
)

// Shares lists the visible disk shares of server (`\\server` or `server`),
// like Explorer does: no printers, no admin shares, no names ending in "$".
// The call can block for a long time on unreachable servers.
//
// It asks SMB (NetShareEnum) first, then the network providers
// (WNetOpenEnum): servers like \\wsl.localhost belong to another provider
// (P9NP) and are unknown to SMB. If both fail, the error is SMB's.
func Shares(server string) ([]string, error) {
	server = strings.TrimLeft(server, `\`)
	names, err := netShareList(server)
	if err == nil {
		return names, nil
	}
	if p, perr := providerShareList(server); perr == nil {
		return p, nil
	}
	return nil, err
}

// The two ways of Shares; tests replace them.
var (
	netShareList      = netShares
	providerShareList = providerShares
)

// netShares lists the disk shares of server through SMB (NetShareEnum).
func netShares(server string) ([]string, error) {
	srv, err := windows.UTF16PtrFromString(`\\` + server)
	if err != nil {
		return nil, err
	}
	var out []string
	var resume uint32
	for {
		var buf *byte
		var read, total uint32
		r, _, _ := procNetShareEnum.Call(
			uintptr(unsafe.Pointer(srv)), 1, uintptr(unsafe.Pointer(&buf)), maxPreferredLen,
			uintptr(unsafe.Pointer(&read)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&resume)))
		if r != 0 && windows.Errno(r) != windows.ERROR_MORE_DATA {
			return nil, windows.Errno(r)
		}
		if buf != nil {
			for _, s := range unsafe.Slice((*shareInfo1)(unsafe.Pointer(buf)), read) {
				name := windows.UTF16PtrToString(s.netname)
				if s.typ&stypeMask != stypeDisktree || s.typ&stypeSpecial != 0 || strings.HasSuffix(name, "$") {
					continue
				}
				out = append(out, name)
			}
			windows.NetApiBufferFree(buf)
		}
		if r == 0 {
			return out, nil
		}
	}
}

// Open runs the default action of path, like a double click in Explorer.
// For paths the shell would take for another entry, also as the target of a
// shortcut, see SetStartDirect.
func Open(path string) error {
	if winpath.Inexact(path) {
		if !startDirect.Load() {
			return refused("open", path, whyOff)
		}
		return startExact(path, "", "")
	}
	if typeExt(path) == ".lnk" && filepath.IsAbs(path) {
		if done, err := openShortcut(path); done {
			return err
		}
	}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, file, nil, nil, windows.SW_SHOWNORMAL)
}

// UIFont is the preferred UI typeface of the platform.
func UIFont() string { return "Segoe UI" }

// DriveTypeOf returns the type of the drive path lies on; UNC paths are
// network drives.
func DriveTypeOf(path string) DriveType {
	if IsNetworkPath(path) {
		return DriveNetwork
	}
	if len(path) < 2 || path[1] != ':' {
		return DriveUnknown
	}
	p, _ := windows.UTF16PtrFromString(path[:2] + `\`)
	return rootType(p)
}

// rootType classifies the drive with the root directory p.
func rootType(p *uint16) DriveType {
	switch windows.GetDriveType(p) {
	case windows.DRIVE_FIXED:
		return DriveFixed
	case windows.DRIVE_REMOVABLE:
		return DriveRemovable
	case windows.DRIVE_REMOTE:
		return DriveNetwork
	case windows.DRIVE_CDROM:
		return DriveOptical
	case windows.DRIVE_RAMDISK:
		return DriveRAM
	}
	return DriveUnknown
}
