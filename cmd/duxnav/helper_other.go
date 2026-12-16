//go:build !windows

package main

import (
	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// newHelperFS returns the file system of the elevated helper: here only the
// local one, without shortcuts and recycle bin (elevation.RunHelper is not
// supported on this platform yet).
func newHelperFS() elevate.FS { return &local.FS{} }
