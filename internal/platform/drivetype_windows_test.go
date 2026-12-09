package platform

import (
	"os"
	"testing"
)

func TestDriveTypeOf(t *testing.T) {
	if got := DriveTypeOf(`\\server\share\dir`); got != DriveNetwork {
		t.Errorf("UNC: %v", got)
	}
	if got := DriveTypeOf("relative"); got != DriveUnknown {
		t.Errorf("relative: %v", got)
	}
	// The system drive is a local disk.
	if got := DriveTypeOf(os.Getenv("SystemRoot")); got != DriveFixed {
		t.Errorf("system drive: %v", got)
	}
}
