//go:build !windows

package dnd

// Register is not supported here.
func Register(hwnd uintptr, t Target) error { return ErrUnsupported }

// DragFiles is not supported here.
func DragFiles(hwnd uintptr, paths []string, allowed Effect, right bool) (Effect, error) {
	return None, ErrUnsupported
}

// DragFilesOwn is not supported here.
func DragFilesOwn(hwnd uintptr, paths []string, allowed Effect) (Effect, error) {
	return None, ErrUnsupported
}
