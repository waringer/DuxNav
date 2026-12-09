package app

import (
	"os"
	"testing"
)

// TestMain keeps the tests from opening files with their applications
// (Activate, OpenPath): they must not start programs.
func TestMain(m *testing.M) {
	openFile = func(string) error { return nil }
	newRealCase = func(p string) string { return p } // paths as the tests built them
	os.Exit(m.Run())
}
