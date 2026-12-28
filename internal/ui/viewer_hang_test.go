package ui

import (
	"image"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
)

// slowFiles makes the viewer take the files called names for those of a
// drive of their own whose reads wait for g, and notes the files read.
func slowFiles(t *testing.T, g *gate, names ...string) (read func() []string) {
	t.Helper()
	old := viewerVolume
	viewerVolume = func(p string) string {
		if slices.Contains(names, filepath.Base(p)) {
			return "SLOW"
		}
		return old(p)
	}
	t.Cleanup(func() { viewerVolume = old })
	var mu sync.Mutex
	var files []string
	note := func(f viewerFile) {
		name := filepath.Base(f.path)
		mu.Lock()
		files = append(files, name)
		mu.Unlock()
		if slices.Contains(names, name) {
			g.wait()
		}
	}
	fakeViewerDecode(t, func(f viewerFile, w, h int) (*image.RGBA, image.Point, error) {
		note(f)
		return image.NewRGBA(image.Rect(0, 0, 4, 4)), image.Pt(4, 4), nil
	})
	viewerReadTextHook.use(t, func(f viewerFile, limit int, force bool) (app.TextPreview, error) {
		note(f)
		return app.TextPreview{Lines: []string{"text"}}, nil
	})
	viewerReadAtHook.use(t, func(f viewerFile, off int64, n int) ([]byte, error) {
		note(f)
		return []byte("byte"), nil
	})
	return func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(files) }
}

// TestViewerHangingDrive: a file on a drive that does not answer holds up
// only the files on that drive, one at a time; its late result is dropped.
func TestViewerHangingDrive(t *testing.T) {
	d := viewerDriver(t)
	v := &d.u.viewer
	g := newGate(t)
	read := slowFiles(t, g, "a.png", "e.png")
	d.runLine("Set VIEWER=on")
	d.viewOn("a.png")
	d.waitFor("a.png to hang", func() bool { return slices.Contains(read(), "a.png") })
	d.viewOn("e.png")
	d.waitFor("e.png queued", func() bool { return v.queued != nil })
	d.waitFor("Loading", v.loading)

	d.viewOn("f.png")
	d.waitFor("the picture", func() bool { return v.has && v.name == "f.png" })
	if v.queued != nil {
		t.Fatal("e.png still waits, the cursor left it")
	}
	d.viewOn("c.txt")
	d.waitFor("the text", func() bool { return v.text != nil && v.name == "c.txt" })
	if slices.Contains(read(), "e.png") {
		t.Fatal("two files of the slow drive at once")
	}
	g.open()
	d.waitFor("the end", func() bool { return len(v.busy) == 0 })
	if v.name != "c.txt" || v.text == nil || v.has || slices.Contains(read(), "e.png") {
		t.Fatalf("shows %q, read %v", v.name, read())
	}
}

// TestViewerQueuedStays: a file waiting for the slow drive is not started by
// the end of one on another drive, but by the end of the one it waits for.
func TestViewerQueuedStays(t *testing.T) {
	d := viewerDriver(t)
	v := &d.u.viewer
	slow, quick := newGate(t), newGate(t)
	read := slowFiles(t, slow, "a.png", "e.png")
	decode := viewerDecodeHook.get()
	viewerDecodeHook.use(t, func(f viewerFile, w, h int) (*image.RGBA, image.Point, error) {
		if filepath.Base(f.path) == "f.png" {
			quick.wait()
		}
		return decode(f, w, h)
	})
	d.runLine("Set VIEWER=on")
	d.viewOn("a.png")
	d.waitFor("a.png to hang", func() bool { return slices.Contains(read(), "a.png") })
	d.viewOn("f.png")
	d.waitFor("f.png to run", func() bool { return len(v.busy) == 2 })
	d.viewOn("e.png")
	d.waitFor("e.png queued", func() bool { return v.queued != nil })
	quick.open()
	d.waitFor("the end of f.png", func() bool { return len(v.busy) == 1 })
	time.Sleep(20 * time.Millisecond)
	if v.queued == nil || slices.Contains(read(), "e.png") {
		t.Fatalf("queued %v, read %v", v.queued, read())
	}
	slow.open()
	d.waitFor("e.png", func() bool { return v.has && v.name == "e.png" })
}

// TestViewerHexHangingDrive: a block of a hex view that hangs holds up only
// the hex views of files on its drive.
func TestViewerHexHangingDrive(t *testing.T) {
	d := viewerDriver(t)
	v := &d.u.viewer
	g := newGate(t)
	read := slowFiles(t, g, "big.bin", "a.png")
	d.runLine("Set VIEWERMODE=hex")
	d.viewOn("big.bin")
	d.waitFor("big.bin to hang", func() bool { return slices.Contains(read(), "big.bin") })
	d.viewOn("a.png")
	d.waitFor("a.png", func() bool { return v.name == "a.png" })
	d.viewOn("bin.dat")
	d.waitFor("bin.dat", func() bool {
		return v.name == "bin.dat" && v.hex != nil && strings.HasSuffix(v.hex.line(0), "byte")
	})
	if slices.Contains(read(), "a.png") {
		t.Fatal("two files of the slow drive at once")
	}
	g.open()
	d.waitFor("the end", func() bool { return len(v.hexBusy) == 0 })
	if v.name != "bin.dat" || len(v.hex.blocks) != 1 {
		t.Fatalf("shows %q with %d blocks", v.name, len(v.hex.blocks))
	}
}
