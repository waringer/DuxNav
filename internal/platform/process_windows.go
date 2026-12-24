package platform

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// IsElevated reports whether this process has administrator rights.
func IsElevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

// tokenElevationTypeFull is TokenElevationTypeFull.
const tokenElevationTypeFull = 2

// ElevatedByUAC reports whether this process has administrator rights that
// other programs of the same account do not have. Without UAC they all have
// the same rights, so it is false then.
func ElevatedByUAC() bool {
	var kind, n uint32
	err := windows.GetTokenInformation(windows.GetCurrentProcessToken(), windows.TokenElevationType,
		(*byte)(unsafe.Pointer(&kind)), uint32(unsafe.Sizeof(kind)), &n)
	if err != nil {
		return IsElevated() // rather refuse too much
	}
	return kind == tokenElevationTypeFull
}

// OnlySystemDLLs makes Windows look for DLLs given by name only in its system
// folder, for the whole process and until it ends: not next to the executable,
// where others may be able to write. Programs it starts do not inherit that.
func OnlySystemDLLs() error {
	return windows.SetDefaultDllDirectories(windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
}
