package app

import (
	"os"
	"sync/atomic"
	"testing"

	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/platform/winpath"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/testtemp/testdrives"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// TestMain keeps the tests from opening files with their applications
// (Activate, OpenPath, OpenShortcut): they must not start programs. Their temp
// folder has long names and no hidden folder on its way (the tree reveals it).
func TestMain(m *testing.M) {
	openFile = func(string) error { return nil }
	newRealCase = func(p string) string { return p } // paths as the tests built them
	SetDrives(testdrives.List)
	local.WatchActive = watchActive
	installHooks()
	cleanup := testtemp.Setup()
	code := m.Run()
	cleanup()
	os.Exit(code)
}

// winPath is testtemp.Path.
func winPath(p string) string { return testtemp.Path(p) }

// foldsCase: names that differ in case are the same here.
var foldsCase = winpath.Same("a", "A")

// spelled returns other, another spelling of name in upper and lower case,
// where the two are the same name; else name itself.
func spelled(name, other string) string {
	if foldsCase {
		return other
	}
	return name
}

// testHook is the function behind a package variable that background
// goroutines call. The variable itself is set only once, in TestMain: a
// goroutine that outlives its test may read it at any time and would race
// with a test assigning it.
type testHook[F any] struct{ f atomic.Pointer[F] }

func (h *testHook[F]) get() F { return *h.f.Load() }

// use makes f the function until the end of the test.
func (h *testHook[F]) use(t *testing.T, f F) {
	t.Helper()
	old := h.f.Swap(&f)
	t.Cleanup(func() { h.f.Store(old) })
}

// The hooks of the variables of the same name.
var (
	readLinkHook     testHook[func(string) (string, error)]
	readLinkDataHook testHook[func([]byte) (platform.Link, error)]
	startLinkedHook  testHook[func(file, params, dir string, admin bool, owner uintptr) error]
)

// installHooks puts the hooks behind their variables; from TestMain only.
func installHooks() {
	link, data := readLink, readLinkData
	start := func(string, string, string, bool, uintptr) error { return nil }
	readLinkHook.f.Store(&link)
	readLinkDataHook.f.Store(&data)
	startLinkedHook.f.Store(&start)
	readLink = func(p string) (string, error) { return readLinkHook.get()(p) }
	readLinkData = func(b []byte) (platform.Link, error) { return readLinkDataHook.get()(b) }
	startLinked = func(file, params, dir string, admin bool, owner uintptr) error {
		return startLinkedHook.get()(file, params, dir, admin, owner)
	}
}
