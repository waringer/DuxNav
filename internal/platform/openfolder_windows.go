package platform

import (
	"errors"
	"io/fs"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// openFolder opens the folder path with the rights access (openEntry). Without
// follow a link at path is opened itself. While the handle is open nobody can
// rename or remove the folder.
func openFolder(path string, access uint32, follow bool) (windows.Handle, error) {
	options := uint32(windows.FILE_DIRECTORY_FILE)
	if !follow {
		options |= windows.FILE_OPEN_REPARSE_POINT
	}
	return openEntry(path, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, options)
}

// openEntry opens the entry path with exactly the rights access. CreateFile
// asks for SYNCHRONIZE besides, which an owner without an entry of its own does
// not have.
func openEntry(path string, access, share, options uint32) (windows.Handle, error) {
	return ntOpen(0, ntPath(path), access, share, options)
}

// ntOpen is openEntry for a path in the form of the NT calls, relative to root
// if that is not 0; "" is root itself.
func ntOpen(root windows.Handle, path string, access, share, options uint32) (windows.Handle, error) {
	return ntCreate(root, path, access, share, windows.FILE_OPEN, options, windows.FILE_ATTRIBUTE_NORMAL, nil)
}

// ntCreate is ntOpen that can also create the entry (disposition), with the
// attributes and, if that is not nil, the access rights sd.
func ntCreate(root windows.Handle, path string, access, share, disposition, options, attributes uint32, sd *windows.SECURITY_DESCRIPTOR) (windows.Handle, error) {
	name, err := windows.NewNTUnicodeString(path)
	if err != nil {
		return 0, err
	}
	oa := windows.OBJECT_ATTRIBUTES{RootDirectory: root, ObjectName: name, Attributes: windows.OBJ_CASE_INSENSITIVE, SecurityDescriptor: sd}
	oa.Length = uint32(unsafe.Sizeof(oa))
	var h windows.Handle
	var iosb windows.IO_STATUS_BLOCK
	err = ntError(windows.NtCreateFile(&h, access, &oa, &iosb, nil, attributes,
		share, disposition, options|windows.FILE_OPEN_FOR_BACKUP_INTENT, 0, 0))
	if err != nil {
		return 0, err
	}
	return h, nil
}

// ntError returns the error of an NT call as one that errors.Is knows.
func ntError(err error) error {
	if s, ok := err.(windows.NTStatus); ok {
		return s.Errno()
	}
	return err
}

// ntPath returns the absolute path in the form of the NT calls.
func ntPath(path string) string {
	p := strings.ReplaceAll(winpath.Plain(path), "/", `\`)
	if len(p) > 1 && p[:2] == `\\` {
		return `\??\UNC` + p[1:]
	}
	return `\??\` + p
}

// RealFolder returns where the folder path really lies, with junctions and
// links resolved, and its ID. Unlike FinalPath it also works for a folder that
// denies the user everything, as long as the one above may be listed.
func RealFolder(path string) (Folder, error) {
	h, err := openFolder(path, windows.FILE_READ_ATTRIBUTES, true)
	if err != nil {
		return Folder{}, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	defer windows.CloseHandle(h)
	p, err := HandlePath(h)
	if err != nil {
		return Folder{}, err
	}
	return Folder{Path: p, ID: HandleID(h)}, nil
}

// nameSurrogate is set in the tags of reparse points that lead elsewhere
// (junctions, symbolic links, mounted volumes), not in those of cloud folders.
const nameSurrogate = 0x20000000

// openExact opens the folder path with the rights access. path must be where
// the folder really lies (RealFolder) and no link: ErrNotThere otherwise. The
// handle holds the folder there, unless its rights do not allow listing it; it
// stays the handle of this folder then too.
func openExact(path string, access uint32) (windows.Handle, error) {
	access |= windows.FILE_READ_ATTRIBUTES // for the tag
	// Windows looks at the share mode only of handles that read or write the
	// content.
	h, err := openFolder(path, access|windows.FILE_LIST_DIRECTORY, false)
	if errors.Is(err, fs.ErrPermission) {
		h, err = openFolder(path, access, false)
	}
	if IsForeignJunction(err) {
		return 0, ErrNotThere
	}
	if err != nil {
		return 0, err
	}
	if err := isExact(h, path); err != nil {
		windows.CloseHandle(h)
		return 0, err
	}
	return h, nil
}

func isExact(h windows.Handle, path string) error {
	var tag struct{ attributes, tag uint32 } // FILE_ATTRIBUTE_TAG_INFO
	if err := windows.GetFileInformationByHandleEx(h, windows.FileAttributeTagInfo, (*byte)(unsafe.Pointer(&tag)), uint32(unsafe.Sizeof(tag))); err != nil {
		return err
	}
	if tag.attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 && tag.tag&nameSurrogate != 0 {
		return ErrNotThere
	}
	real, err := HandlePath(h)
	if err != nil {
		return err
	}
	if !winpath.Same(trimSlash(real), trimSlash(winpath.Plain(path))) {
		return ErrNotThere
	}
	return nil
}

func trimSlash(p string) string {
	return strings.TrimRight(strings.ReplaceAll(p, "/", `\`), `\`)
}
