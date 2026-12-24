package platform

import (
	"io/fs"
	"unsafe"

	"golang.org/x/sys/windows"
)

// What a copy of a file needs, besides exactdir_windows.go.

const fileOptions = windows.FILE_NON_DIRECTORY_FILE | windows.FILE_SYNCHRONOUS_IO_NONALERT

// OpenContent opens the file path for reading. Unlike OpenExact it reads what
// a placeholder of a cloud folder stands for; a link is refused (ErrNotThere).
// Others may write to the file only if someone has it open for that already.
func OpenContent(path string) (windows.Handle, error) {
	const options = fileOptions | windows.FILE_SEQUENTIAL_ONLY
	h, err := openThereShared(path, windows.GENERIC_READ|windows.SYNCHRONIZE, windows.FILE_SHARE_READ, options)
	if err == windows.ERROR_SHARING_VIOLATION {
		h, err = openThereShared(path, windows.GENERIC_READ|windows.SYNCHRONIZE, shareAll, options)
	}
	if err == nil {
		exactOpened()
	}
	return h, err
}

// OpenFile opens the file path, or what a link there leads to, with the rights
// access. Others may do anything with it meanwhile.
func OpenFile(path string, access uint32) (windows.Handle, error) {
	return openEntry(path, access, shareAll, windows.FILE_NON_DIRECTORY_FILE)
}

const contentAccess = windows.GENERIC_READ | windows.GENERIC_WRITE | windows.DELETE | windows.SYNCHRONIZE

// CreateContent creates the file path for a copy, with attributes. It fails if
// path exists.
func CreateContent(path string, attributes uint32) (windows.Handle, error) {
	dir, name, err := openParent(path)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(dir)
	h, err := ntCreate(dir, name, contentAccess, windows.FILE_SHARE_READ, windows.FILE_CREATE,
		fileOptions|windows.FILE_OPEN_REPARSE_POINT, attributes, nil)
	return h, movedError(err)
}

// ReplaceContent empties the existing file path for a copy; it keeps its access
// rights and gets attributes. A link is refused (ErrNotThere). After an error
// the file is as it was.
func ReplaceContent(path string, attributes uint32) (windows.Handle, error) {
	dir, name, err := openParent(path)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(dir)
	before, err := unguard(dir, name)
	if err != nil {
		return 0, movedError(err)
	}
	// Nothing else is open now: Windows cannot begin to encrypt the file then.
	h, err := ntCreate(dir, name, contentAccess, windows.FILE_SHARE_READ, windows.FILE_OVERWRITE,
		fileOptions|windows.FILE_OPEN_REPARSE_POINT, attributes, nil)
	if err != nil && before&guarded != 0 {
		if a, err := openAttributes(dir, name); err == nil {
			setAttributes(a, before)
			windows.CloseHandle(a)
		}
	}
	return h, movedError(err)
}

// guarded are the attributes of files that Windows refuses to empty.
const guarded = windows.FILE_ATTRIBUTE_READONLY | windows.FILE_ATTRIBUTE_HIDDEN | windows.FILE_ATTRIBUTE_SYSTEM

// unguard takes the guarded attributes from the file name in dir and returns
// those it had. A link is refused (ErrNotThere).
func unguard(dir windows.Handle, name string) (before uint32, err error) {
	h, err := openAttributes(dir, name)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(h)
	var tag struct{ attributes, tag uint32 } // FILE_ATTRIBUTE_TAG_INFO
	if err := windows.GetFileInformationByHandleEx(h, windows.FileAttributeTagInfo, (*byte)(unsafe.Pointer(&tag)), uint32(unsafe.Sizeof(tag))); err != nil {
		return 0, err
	}
	if tag.attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 && tag.tag&nameSurrogate != 0 {
		return 0, ErrNotThere
	}
	if tag.attributes&guarded != 0 {
		err = setAttributes(h, tag.attributes&^guarded|windows.FILE_ATTRIBUTE_NORMAL)
	}
	return tag.attributes, err
}

func openAttributes(dir windows.Handle, name string) (windows.Handle, error) {
	return ntOpen(dir, name, windows.FILE_READ_ATTRIBUTES|windows.FILE_WRITE_ATTRIBUTES, shareAll,
		windows.FILE_OPEN_REPARSE_POINT|windows.FILE_NON_DIRECTORY_FILE)
}

func setAttributes(h windows.Handle, attributes uint32) error {
	i := basicInfo{attributes: attributes}
	return windows.SetFileInformationByHandle(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&i)), uint32(unsafe.Sizeof(i)))
}

// OpenStream opens the alternate data stream name (":name:$DATA") of the file
// open as h for reading, or with create a new or emptied one for writing.
func OpenStream(h windows.Handle, name string, create bool) (windows.Handle, error) {
	if len(name) < 2 || name[0] != ':' {
		return 0, fs.ErrInvalid
	}
	// h may have the right DELETE, which counts for all streams of a file.
	if create {
		return ntCreate(h, name, windows.FILE_WRITE_DATA|windows.SYNCHRONIZE, windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE, windows.FILE_OVERWRITE_IF,
			fileOptions, windows.FILE_ATTRIBUTE_NORMAL, nil)
	}
	return ntOpen(h, name, windows.FILE_READ_DATA|windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE, shareAll, fileOptions|windows.FILE_SEQUENTIAL_ONLY)
}
