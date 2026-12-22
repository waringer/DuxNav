package app

import (
	"os"
	"sync/atomic"
	"testing"

	"github.com/waringer/DuxNav/internal/testtemp"
)

// TestMain keeps the tests from opening files with their applications
// (Activate, OpenPath): they must not start programs. Their temp folder has
// long names and no hidden folder on its way (the tree reveals it).
func TestMain(m *testing.M) {
	openFile = func(string) error { return nil }
	newRealCase = func(p string) string { return p } // paths as the tests built them
	link := readLink
	readLinkHook.Store(&link)
	readLink = func(p string) (string, error) { return (*readLinkHook.Load())(p) }
	cleanup := testtemp.Setup()
	code := m.Run()
	cleanup()
	os.Exit(code)
}

// readLinkHook is the function behind readLink. The variable itself is set
// only once, in TestMain: a loader that outlives its test may read it at
// any time and would race with a test assigning it.
var readLinkHook atomic.Pointer[func(string) (string, error)]

// useReadLink makes f the function behind readLink until the end of the
// test.
func useReadLink(t *testing.T, f func(string) (string, error)) {
	t.Helper()
	old := readLinkHook.Swap(&f)
	t.Cleanup(func() { readLinkHook.Store(old) })
}
