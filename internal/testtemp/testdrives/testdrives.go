// Package testdrives gives tests a drive that does not depend on the machine.
package testdrives

import (
	"os"
	"path/filepath"

	"github.com/waringer/DuxNav/internal/platform"
)

// List stands in for platform.Drives: one drive, that of the temp folder.
// Those of the machine may take their time to answer, above all if many tests
// ask at once.
func List() []platform.Drive {
	return []platform.Drive{{
		Root:  filepath.VolumeName(os.TempDir()) + string(filepath.Separator),
		Label: "Test", Type: platform.DriveFixed, Ready: true, FS: "NTFS", Total: 5000, Free: 1000,
	}}
}
