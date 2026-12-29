//go:build !windows

package local

import "github.com/waringer/DuxNav/internal/platform/winpath"

// deleted reports whether the open folder d was deleted meanwhile. It is
// only found out on Windows; elsewhere such a folder is listed as empty, as
// with os.Open.
func deleted(*winpath.File) bool { return false }
