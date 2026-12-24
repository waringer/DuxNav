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
	sd, err := windows.GetNamedSecurityInfo(winpath.Long(path), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	dacl, err := inheriting(sd)
	if err != nil || dacl == nil {
		return err
	}
	return windows.SetNamedSecurityInfo(winpath.Long(path), windows.SE_FILE_OBJECT, inheritInfo, nil, nil, dacl, nil)
}

// InheritACLExact is InheritACL for the entry that really lies at path
// (ErrNotThere otherwise); a link is not followed.
func InheritACLExact(path string) error {
	h, err := OpenExact(path, windows.READ_CONTROL|windows.WRITE_DAC|windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	dacl, err := inheriting(sd)
	if err != nil || dacl == nil {
		return err
	}
	return windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, inheritInfo, nil, nil, dacl, nil)
}

const inheritInfo = windows.DACL_SECURITY_INFORMATION | windows.UNPROTECTED_DACL_SECURITY_INFORMATION

// inheriting returns the DACL of sd, nil if it does not inherit.
func inheriting(sd *windows.SECURITY_DESCRIPTOR) (*windows.ACL, error) {
	ctl, _, err := sd.Control()
	if err != nil || ctl&windows.SE_DACL_PROTECTED != 0 {
		return nil, err
	}
	dacl, _, err := sd.DACL()
	return dacl, err
}
