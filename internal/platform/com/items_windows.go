//go:build windows

package com

import (
	"errors"
	"io/fs"
	"path/filepath"
	"syscall"
	"unsafe"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

var (
	shell32                    = syscall.NewLazyDLL("shell32.dll")
	procSHParseDisplayName     = shell32.NewProc("SHParseDisplayName")
	procSHSimpleIDListFromPath = shell32.NewProc("SHSimpleIDListFromPath")
	procSHBindToParent         = shell32.NewProc("SHBindToParent")
	procSHGetDesktopFolder     = shell32.NewProc("SHGetDesktopFolder")
)

// ParseName returns the absolute ID list of path; Free it. A path the
// shell would take for another entry is refused (winpath.ErrInexact).
func ParseName(path string) (unsafe.Pointer, error) {
	name, err := winpath.ShellUTF16("shell item", path)
	if err != nil {
		return nil, err
	}
	var pidl unsafe.Pointer
	var attrs uint32
	hr, _, _ := procSHParseDisplayName.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&pidl)), 0, uintptr(unsafe.Pointer(&attrs)))
	if err := Check("SHParseDisplayName("+path+")", hr); err != nil {
		return nil, err
	}
	return pidl, nil
}

// parseUnread is ParseName, but a path the user may not read gets an ID list
// made from its name alone: the shell knows no more of the item than that.
func parseUnread(path string) (unsafe.Pointer, error) {
	pidl, err := ParseName(path)
	if !errors.Is(err, fs.ErrPermission) || procSHSimpleIDListFromPath.Find() != nil {
		return pidl, err
	}
	name, nerr := winpath.ShellUTF16("shell item", path)
	if nerr != nil {
		return nil, nerr
	}
	var simple unsafe.Pointer
	r, _, _ := procSHSimpleIDListFromPath.Call(uintptr(unsafe.Pointer(name)))
	*(*uintptr)(unsafe.Pointer(&simple)) = r // the shell's memory, not Go's
	if simple == nil {
		return nil, err
	}
	return simple, nil
}

// UIObjectOf asks the shell for the interface iid of the items at paths
// (IShellFolder::GetUIObjectOf), e.g. their context menu or data object.
// Items of one folder are asked at that folder, as Explorer does; items of
// several folders at the desktop with their absolute ID lists, as the
// Explorer search does. Release the result.
func UIObjectOf(hwnd uintptr, paths []string, iid *GUID) (unsafe.Pointer, error) {
	return uiObject(hwnd, paths, iid, ParseName)
}

// DragObjectOf is UIObjectOf for the data object of a drag: it also takes
// items the user may not read (a folder opened as administrator). Their
// paths are all a drop target gets; what it does with them is up to its own
// rights.
func DragObjectOf(hwnd uintptr, paths []string, iid *GUID) (unsafe.Pointer, error) {
	return uiObject(hwnd, paths, iid, parseUnread)
}

func uiObject(hwnd uintptr, paths []string, iid *GUID, parse func(string) (unsafe.Pointer, error)) (unsafe.Pointer, error) {
	if len(paths) == 0 {
		return nil, errors.New("GetUIObjectOf: no items")
	}
	pidls := make([]unsafe.Pointer, 0, len(paths))
	defer func() {
		for _, p := range pidls {
			Free(p)
		}
	}()
	for _, p := range paths {
		pidl, err := parse(p)
		if err != nil {
			return nil, err
		}
		pidls = append(pidls, pidl)
	}
	var folder unsafe.Pointer
	defer func() { Release(folder) }()
	children := make([]unsafe.Pointer, len(pidls))
	if OneFolder(paths) {
		for i, pidl := range pidls {
			var psf, last unsafe.Pointer
			hr, _, _ := procSHBindToParent.Call(uintptr(pidl), uintptr(unsafe.Pointer(&IIDIShellFolder)), uintptr(unsafe.Pointer(&psf)), uintptr(unsafe.Pointer(&last)))
			if err := Check("SHBindToParent", hr); err != nil {
				return nil, err
			}
			if i == 0 {
				folder = psf
			} else {
				Release(psf) // the same folder as the first
			}
			children[i] = last // points into pidl
		}
	} else {
		hr, _, _ := procSHGetDesktopFolder.Call(uintptr(unsafe.Pointer(&folder)))
		if err := Check("SHGetDesktopFolder", hr); err != nil {
			return nil, err
		}
		copy(children, pidls)
	}
	var obj unsafe.Pointer
	// IShellFolder::GetUIObjectOf(hwnd, cidl, apidl, riid, rgfReserved, ppv)
	hr := Call(folder, 10, hwnd, uintptr(len(children)), uintptr(unsafe.Pointer(&children[0])),
		uintptr(unsafe.Pointer(iid)), 0, uintptr(unsafe.Pointer(&obj)))
	if err := Check("GetUIObjectOf", hr); err != nil {
		return nil, err
	}
	if obj == nil {
		return nil, errors.New("GetUIObjectOf: no object")
	}
	return obj, nil
}

// OneFolder reports whether paths all lie in the same folder.
func OneFolder(paths []string) bool {
	for _, p := range paths[1:] {
		if !winpath.Same(filepath.Dir(p), filepath.Dir(paths[0])) {
			return false
		}
	}
	return true
}
