package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/vfs"
)

// gateListing makes the listers hold back the listing of dir until the
// returned function is called (also at the end of the test).
func gateListing(t *testing.T, dir string) (release func()) {
	t.Helper()
	gate := make(chan struct{})
	old := localFS
	localFS = func() vfs.Provider { return gatedFS{blocked: dir, gate: gate} }
	done := false
	release = func() {
		if !done {
			done = true
			close(gate)
		}
	}
	t.Cleanup(func() { release(); localFS = old })
	return release
}

// busyDriver starts a window with the default toolbar on a folder and
// returns its subfolder "slow", whose listing waits until release.
func busyDriver(t *testing.T) (d *uiDriver, slow string, release func()) {
	t.Helper()
	useToolbarsFile(t, "")
	root := t.TempDir()
	slow = filepath.Join(root, "slow")
	if err := os.Mkdir(slow, 0o755); err != nil {
		t.Fatal(err)
	}
	release = gateListing(t, slow)
	d = newDriver(t)
	d.u.Start(nil, root)
	d.u.setTreeShown(false)
	d.settle()
	return d, slow, release
}

// hover moves the mouse to p and renders a frame at skew after now.
func (d *uiDriver) hover(p f32.Point, skew time.Duration) pointer.Cursor {
	d.now += 50 * time.Millisecond
	d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p, Time: d.now})
	d.skew = skew
	d.frame()
	d.frame() // the cursor of the areas of this frame
	return d.router.Cursor()
}

// While the active lister loads, the pointer shows that it works, but only
// after busyCursorDelay: quick folders do not make it flicker.
func TestBusyCursor(t *testing.T) {
	d, slow, release := busyDriver(t)
	at := d.rowPoint(0)
	if c := d.hover(at, 0); c != pointer.CursorDefault {
		t.Fatalf("pointer %v before loading", c)
	}
	d.u.lister().Navigate(slow)
	if c := d.hover(at, 0); c != pointer.CursorDefault {
		t.Fatalf("pointer %v at once", c)
	}
	if c := d.hover(at, busyCursorDelay+50*time.Millisecond); c != pointer.CursorProgress {
		t.Fatalf("pointer %v after %v of loading", c, busyCursorDelay)
	}
	release()
	d.settle()
	d.frame()
	if c := d.router.Cursor(); c != pointer.CursorDefault {
		t.Fatalf("pointer %v after loading", c)
	}
}

// Buttons and splitters keep their own pointer while the lister loads.
func TestBusyCursorKeepsOwn(t *testing.T) {
	d, slow, _ := busyDriver(t)
	d.u.lister().Navigate(slow)
	late := busyCursorDelay + 50*time.Millisecond
	if c := d.hover(d.toolPoint("New Folder"), late); c != pointer.CursorPointer {
		t.Errorf("pointer %v over a button", c)
	}
	x := float32(d.u.split.BarPos()) + 2
	if c := d.hover(f32.Pt(x, 300), late); c != pointer.CursorColResize {
		t.Errorf("pointer %v over the splitter", c)
	}
	if c := d.hover(d.rowPoint(0), late); c != pointer.CursorProgress {
		t.Errorf("pointer %v over the list", c)
	}
}
