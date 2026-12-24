//go:build !windows

package dnd

// Register is not supported here.
func Register(hwnd uintptr, t Target) error { return ErrUnsupported }

// Dragging reports false: there are no drags here.
func Dragging() bool { return false }

// DragFiles is not supported here.
func DragFiles(hwnd uintptr, paths []string, allowed Effect, right bool) (Effect, error) {
	return None, ErrUnsupported
}

// DragFilesOwn is not supported here.
func DragFilesOwn(hwnd uintptr, paths []string, allowed Effect) (Effect, error) {
	return None, ErrUnsupported
}
