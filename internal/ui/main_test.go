package ui

import (
	"context"
	"errors"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/go-text/typesetting/fontscan"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/fontlist"
	"github.com/waringer/DuxNav/internal/platform/clip"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/testtemp/testdrives"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// TestMain gives all tests of the package a fake clipboard and keeps them
// from opening files with their applications: they must not touch the real
// clipboard or start programs (a double click on a file row would).
func TestMain(m *testing.M) {
	foldOnOpen = false // the page tests see all rows; TestToolPanelFold turns it on
	osClip = &fakeClip{}
	app.SetFileOpener(func(string) error { return nil }) // also app.OpenPath
	app.SetLinkStarter(func(string, string, string, bool, uintptr) error { return nil })
	// Nothing starts as administrator, and nothing has a program for it.
	adminOpener = func(string) (string, string, error) { return "", "", errors.New("no program") }
	runAdmin = func(string, string, string, bool, uintptr) error { return nil }
	startAsAdmin = func(uintptr, string, string) error { return nil }
	app.SetRealCase(func(p string) string { return p }) // paths as the tests built them
	app.SetDrives(testdrives.List)
	// The recycle bin is empty: no test reads the real one.
	binSource = func(*Window) func(context.Context) ([]string, error) {
		return func(context.Context) ([]string, error) { return nil, nil }
	}
	// The real recycle bin is neither watched nor told of changes.
	watchRecycleBin = func(ctx context.Context, _ func()) error {
		<-ctx.Done()
		return nil
	}
	notifyBinChanged = func() { binNotified.Add(1) }
	// No elevated helper: "Open as admin" would ask the user (tests of it
	// set their own).
	openAdmin = func(*Window) func(context.Context, string) (vfs.Provider, func(), error) { return nil }
	// No update stage in the real configuration, nor the real executable:
	// tests that need them set their own (installServer).
	updateStageDir = func() (string, error) { return "", errors.New("no update stage in tests") }
	updateExe = func() (string, error) { return "", errors.New("no executable in tests") }
	installHooks() // after the variables it covers got their defaults
	// Files have one name; no test holds handles of files the cleanup of
	// its temporary folder wants to remove (hard link tests set their own).
	linkCountOf = func(string) (uint32, error) { return 1, nil }
	// The drop target gets its answers, however slow the machine is
	// (TestDropOverSlowVolume sets its own).
	dropLookupWait = 20 * time.Second
	// settle waits until the shown folders are watched.
	local.WatchActive = watchActive
	// The system is in dark mode and does not change, whatever the machine.
	systemDarkMode = func() (bool, bool) { return true, true }
	watchSystemDarkMode = func(ctx context.Context, _ func()) error {
		<-ctx.Done()
		return nil
	}
	// The system is English, whatever the machine.
	systemLanguages = func() []string { return []string{"en-US"} }
	// The same few fonts are installed, whatever the machine.
	systemFontIndex = func() ([]fontscan.Footprint, error) {
		var fps []fontscan.Footprint
		for _, n := range fakeFonts {
			fps = append(fps, fontscan.Footprint{Family: fontlist.Key(n)})
		}
		return fps, nil
	}
	fontFamilies = func([]fontscan.Footprint) []string { return slices.Clone(fakeFonts) }
	// The temp folder has long names and no hidden folder on its way (the
	// tree reveals it).
	cleanup := testtemp.Setup()
	code := m.Run()
	cleanup()
	os.Exit(code)
}

// fakeFonts are the installed fonts of the tests.
var fakeFonts = []string{"Consolas", "Georgia", "Segoe UI", "Verdana"}

// fakeClip is an in-memory clipboard.
type fakeClip struct {
	mu    sync.Mutex
	seq   uint32
	files []string
	move  bool
	text  string
	image []byte
	// hold, if set, makes the calls that block on the real clipboard wait
	// until it is closed (another program holds the clipboard open), for at
	// most 2 s.
	hold chan struct{}
}

// wait blocks while the clipboard is held.
func (c *fakeClip) wait() {
	c.mu.Lock()
	h := c.hold
	c.mu.Unlock()
	if h != nil {
		select {
		case <-h:
		case <-time.After(2 * time.Second):
		}
	}
}

// holdOpen makes the blocking calls wait until the returned function is
// called.
func (c *fakeClip) holdOpen() (release func()) {
	h := make(chan struct{})
	c.mu.Lock()
	c.hold = h
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		c.hold = nil
		c.mu.Unlock()
		close(h)
	}
}

// testClip returns the fake clipboard, emptied.
func testClip(t *testing.T) *fakeClip {
	t.Helper()
	c := osClip.(*fakeClip)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	c.files, c.move, c.text, c.image = nil, false, "", nil
	c.hold = nil
	return c
}

func (c *fakeClip) Available() clip.Content {
	c.mu.Lock()
	defer c.mu.Unlock()
	return clip.Content{Files: len(c.files) > 0, Text: c.text != "", Image: c.image != nil}
}

func (c *fakeClip) Sequence() uint32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.seq
}

func (c *fakeClip) ReadFiles() ([]string, bool, error) {
	c.wait()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.files) == 0 {
		return nil, false, clip.ErrEmpty
	}
	return slices.Clone(c.files), c.move, nil
}

func (c *fakeClip) WriteFiles(paths []string, cut bool) error {
	c.wait()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	c.files, c.move, c.text, c.image = slices.Clone(paths), cut, "", nil
	return nil
}

func (c *fakeClip) ClearIf(seq uint32) {
	c.wait()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.seq == seq {
		c.seq++
		c.files, c.move = nil, false
	}
}

func (c *fakeClip) ReadText() (string, error) {
	c.wait()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.text == "" {
		return "", clip.ErrEmpty
	}
	return c.text, nil
}

func (c *fakeClip) ReadImage() ([]byte, error) {
	c.wait()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.image == nil {
		return nil, clip.ErrEmpty
	}
	return c.image, nil
}

// setSeq sets the sequence number (another program changed the clipboard).
func (c *fakeClip) setSeq(seq uint32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq = seq
}
