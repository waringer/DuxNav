//go:build windows

package platform

import (
	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// InheritACL makes path (and what is below it) take the inherited rights
// of its folder again, keeping its own (explicit) ones, as the shell does
// when it restores from the recycle bin. Moving a file keeps the rights it
// inherited where it was, the recycle bin's say. An entry that does not
// inherit (protected DACL) is left as it is.
//
// Setting the DACL unprotected drops the inherited ACEs it holds and adds
// those of the folder (TestInheritACL).
func InheritACL(path string) error {
	sd, err := windows.GetNamedSecurityInfo(winpath.Exact(path), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	ctl, _, err := sd.Control()
	if err != nil {
		return err
	}
	if ctl&windows.SE_DACL_PROTECTED != 0 {
		return nil
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(winpath.Exact(path), windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.UNPROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}
