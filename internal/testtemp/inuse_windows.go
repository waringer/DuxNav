package testtemp

import (
	"errors"

	"golang.org/x/sys/windows"
)

// Held reports whether err may come from an open handle: on the entry itself
// (sharing violation), on a folder below it (access denied), or on an entry
// already deleted that stays until the handle is closed (not empty).
func Held(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) ||
		errors.Is(err, windows.ERROR_ACCESS_DENIED) ||
		errors.Is(err, windows.ERROR_DIR_NOT_EMPTY)
}
