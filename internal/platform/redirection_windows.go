//go:build windows

package platform

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procSetProcessMitigationPolicy = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetProcessMitigationPolicy")

const (
	processRedirectionTrustPolicy = 16  // ProcessRedirectionTrustPolicy
	enforceRedirectionTrust       = 0x1 // EnforceRedirectionTrust

	errUntrustedMountPoint = windows.Errno(448) // ERROR_UNTRUSTED_MOUNT_POINT
)

// IsForeignJunction reports whether err says that BlockForeignJunctions kept
// a call from following a junction.
func IsForeignJunction(err error) bool { return errors.Is(err, errUntrustedMountPoint) }

// BlockForeignJunctions makes Windows refuse, for the whole process and until
// it ends, to follow junctions that were created without administrator
// rights: calls through one fail with ERROR_UNTRUSTED_MOUNT_POINT. The
// junction itself can still be read, renamed and removed. It fails where
// Windows does not know the policy (before Windows 10 22H2).
func BlockForeignJunctions() error {
	if err := procSetProcessMitigationPolicy.Find(); err != nil {
		return err
	}
	flags := uint32(enforceRedirectionTrust)
	r, _, err := procSetProcessMitigationPolicy.Call(processRedirectionTrustPolicy, uintptr(unsafe.Pointer(&flags)), unsafe.Sizeof(flags))
	if r == 0 {
		return fmt.Errorf("SetProcessMitigationPolicy: %w", err)
	}
	return nil
}
