package app

import (
	"os"
	"testing"

	"github.com/waringer/DuxNav/internal/testtemp"
)

// TestMain keeps the tests from opening files with their applications
// (Activate, OpenPath): they must not start programs. Their temp folder has
// long names and no hidden folder on its way (the tree reveals it).
func TestMain(m *testing.M) {
	openFile = func(string) error { return nil }
	newRealCase = func(p string) string { return p } // paths as the tests built them
	cleanup := testtemp.Setup()
	code := m.Run()
	cleanup()
	os.Exit(code)
}
