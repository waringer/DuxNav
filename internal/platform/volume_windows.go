//go:build windows

package platform

import (
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var volumes sync.Map // lower-case volume root -> Volume

// VolumeOf returns the volume path lies on; path need not exist. Network
// paths are identified by their share (UNC) or drive letter. Results are
// cached per volume root, so the device query runs once.
func VolumeOf(path string) (Volume, error) {
	// GetVolumePathName takes no `\\?\` paths; the root is in the first
	// part anyway (mount folders deeper than that are not seen).
	for len(path) > 240 {
		path = filepath.Dir(path)
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return Volume{}, err
	}
	var buf [windows.MAX_PATH + 1]uint16
	if err := windows.GetVolumePathName(p, &buf[0], uint32(len(buf))); err != nil {
		return Volume{}, err
	}
	root := windows.UTF16ToString(buf[:])
	key := strings.ToLower(root)
	if v, ok := volumes.Load(key); ok {
		return v.(Volume), nil
	}
	v := queryVolume(root, key)
	volumes.Store(key, v)
	return v, nil
}

func queryVolume(root, key string) Volume {
	if IsNetworkPath(root) {
		return Volume{ID: key, Kind: VolumeNetwork}
	}
	v := Volume{ID: key, Kind: VolumeHDD}
	r, _ := windows.UTF16PtrFromString(root)
	var name [64]uint16
	if windows.GetVolumeNameForVolumeMountPoint(r, &name[0], uint32(len(name))) == nil {
		v.ID = strings.ToLower(windows.UTF16ToString(name[:]))
	}
	switch windows.GetDriveType(r) {
	case windows.DRIVE_REMOVABLE, windows.DRIVE_CDROM:
		v.Kind = VolumeRemovable
	case windows.DRIVE_RAMDISK:
		v.Kind = VolumeSSD
	case windows.DRIVE_FIXED:
		if strings.HasPrefix(v.ID, `\\?\volume`) && !seekPenalty(strings.TrimSuffix(v.ID, `\`)) {
			v.Kind = VolumeSSD
		}
	}
	return v
}

const (
	ioctlStorageQueryProperty        = 0x2D1400
	storageDeviceSeekPenaltyProperty = 7
	propertyStandardQuery            = 0
)

type storagePropertyQuery struct {
	PropertyID uint32
	QueryType  uint32
	Additional [4]byte
}

type seekPenaltyDescriptor struct {
	Version           uint32
	Size              uint32
	IncursSeekPenalty byte
	_                 [3]byte
}

// seekPenalty reports whether the device behind volume (`\\?\Volume{…}`)
// has slow seeks (a spinning disk). Unknown counts as yes.
func seekPenalty(volume string) bool {
	p, err := windows.UTF16PtrFromString(volume)
	if err != nil {
		return true
	}
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return true
	}
	defer windows.CloseHandle(h)
	q := storagePropertyQuery{PropertyID: storageDeviceSeekPenaltyProperty, QueryType: propertyStandardQuery}
	var d seekPenaltyDescriptor
	var n uint32
	err = windows.DeviceIoControl(h, ioctlStorageQueryProperty, (*byte)(unsafe.Pointer(&q)), uint32(unsafe.Sizeof(q)),
		(*byte)(unsafe.Pointer(&d)), uint32(unsafe.Sizeof(d)), &n, nil)
	if err != nil || n < 9 {
		return true
	}
	return d.IncursSeekPenalty != 0
}
