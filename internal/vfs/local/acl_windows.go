//go:build windows

package local

import (
	"errors"
	"io/fs"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// CreateWithACL creates the empty file path with the access rights (DACL)
// of the file model if model has rights of its own: a DACL that does not
// inherit, or an entry that is not inherited. Otherwise (also where there
// is no model or no rights, as on FAT) it creates nothing and returns
// false: the file gets the rights of its folder as any other. The rights
// are there from the start, so path never has those of the folder.
func (FS) CreateWithACL(path, model string) (bool, error) {
	sd, err := windows.GetNamedSecurityInfo(winpath.Long(model), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if noACLs(err) || noModel(err) {
		return false, nil
	}
	if err != nil {
		return false, &os.PathError{Op: "read rights of", Path: model, Err: err}
	}
	if own, err := ownRights(sd); err != nil || !own {
		return false, err
	}
	p, err := winpath.UTF16(path)
	if err != nil {
		return false, err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	h, err := windows.CreateFile(p, windows.GENERIC_WRITE|windows.WRITE_DAC, windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE,
		&sa, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return false, &os.PathError{Op: "create", Path: path, Err: err}
	}
	defer windows.CloseHandle(h)
	keepAutoInherit(h, sd)
	return true, nil
}

// keepAutoInherit gives the new file open as h the rights sd once more.
func keepAutoInherit(h windows.Handle, sd *windows.SECURITY_DESCRIPTOR) {
	// Creating drops the mark that the DACL follows the folder by itself
	// (SE_DACL_AUTO_INHERITED); setting it again with the request keeps it.
	// The rights are the same either way, so errors do not matter.
	if sd.SetControl(windows.SE_DACL_AUTO_INHERIT_REQ, windows.SE_DACL_AUTO_INHERIT_REQ) == nil {
		windows.SetKernelObjectSecurity(h, windows.DACL_SECURITY_INFORMATION, sd)
	}
}

// noACLs reports whether err means that the file system has no rights.
func noACLs(err error) bool {
	return errors.Is(err, windows.ERROR_NOT_SUPPORTED) || errors.Is(err, windows.ERROR_INVALID_FUNCTION) ||
		errors.Is(err, windows.ERROR_CALL_NOT_IMPLEMENTED)
}

// noModel reports whether err means that there is no file to take the rights
// of. A server that cannot be reached does not say so, though Go counts
// ERROR_BAD_NETPATH as fs.ErrNotExist.
func noModel(err error) bool {
	return errors.Is(err, fs.ErrNotExist) && !platform.IsNetworkError(err)
}

// ownRights reports whether the DACL of sd holds more than what the folder
// passes on.
func ownRights(sd *windows.SECURITY_DESCRIPTOR) (bool, error) {
	ctl, _, err := sd.Control()
	if err != nil {
		return false, err
	}
	if ctl&windows.SE_DACL_PRESENT == 0 {
		return false, nil
	}
	if ctl&windows.SE_DACL_PROTECTED != 0 {
		return true, nil
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil { // no DACL: everyone may do everything, as FAT reports it
		return false, err
	}
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return false, err
		}
		if ace.Header.AceFlags&windows.INHERITED_ACE == 0 {
			return true, nil
		}
	}
	return false, nil
}
