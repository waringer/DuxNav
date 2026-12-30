package ui

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/vfs"
	"github.com/waringer/DuxNav/internal/vfs/local"
)

// contentFS is the helper's file system: the names on the disk, but contents
// of its own, so that a file read directly shows.
type contentFS struct {
	local.FS
	mu    *sync.Mutex
	files map[string][]byte
	gone  *bool
	hang  *gate // nil: none
	reads *int

	markHang *gate // ReadZone waits for it; nil: none
}

func (f contentFS) ReadRange(path string, off int64, n int) (vfs.FileRange, error) {
	if f.hang != nil {
		f.hang.wait()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	*f.reads++
	if *f.gone {
		return vfs.FileRange{}, elevate.ErrGone
	}
	b := f.files[filepath.Base(path)]
	rest := b[min(off, int64(len(b))):]
	return vfs.FileRange{Data: bytes.Clone(rest[:min(n, len(rest))]), Size: int64(len(b))}, nil
}

func newContentFS(t *testing.T) contentFS {
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 30, 20))); err != nil {
		t.Fatal(err)
	}
	return contentFS{mu: new(sync.Mutex), gone: new(bool), reads: new(int), files: map[string][]byte{
		"a.txt": []byte("from the helper"), "p.png": pic.Bytes(), "z.bin": append([]byte{0, 1, 2}, make([]byte, 300)...),
	}}
}

// adminViewer shows a folder opened as admin through fs with the viewer open;
// on the disk its files hold "direct".
func adminViewer(t *testing.T, fs contentFS) *uiDriver {
	t.Helper()
	setViewerDelays(t, 10*time.Millisecond, 10*time.Millisecond)
	d, sub := adminDriver(t, func(context.Context, string) (vfs.Provider, func(), error) {
		return adminFS{fs}, func() {}, nil
	})
	for name := range fs.files {
		writeSized(t, filepath.Join(sub, name), "direct", len(fs.files[name]))
	}
	if err := d.runOn("Go ADMIN"); err != nil {
		t.Fatal(err)
	}
	d.settle()
	if !d.u.lister().AsAdmin() {
		t.Fatal("not opened as admin")
	}
	return d
}

// The viewer reads pictures, text and hex of a folder opened as admin through
// the helper, and says so when that has ended.
func TestAdminViewer(t *testing.T) {
	fs := newContentFS(t)
	d := adminViewer(t, fs)
	v := &d.u.viewer
	d.runLine("Set VIEWER=on")
	d.viewOn("a.txt")
	d.waitFor("the text", func() bool { return v.shown.path != "" && v.name == "a.txt" })
	if v.text == nil || v.text.Lines[0] != "from the helper" {
		t.Fatalf("text %+v, note %q", v.text, v.shownNote())
	}
	d.viewOn("p.png")
	d.waitFor("the picture", func() bool { return v.name == "p.png" })
	if !v.has || v.full != image.Pt(30, 20) {
		t.Fatalf("picture %v, note %q", v.full, v.shownNote())
	}
	d.viewOn("z.bin")
	d.waitFor("the hex view", func() bool { return v.name == "z.bin" && v.hex != nil && len(v.hex.blocks) == 1 })
	if got := v.hex.line(0); !strings.HasPrefix(got, "00000000  00 01 02") {
		t.Fatalf("line 0 %q", got)
	}

	fs.mu.Lock()
	*fs.gone = true
	fs.mu.Unlock()
	d.viewOn("a.txt")
	d.waitFor("the note", func() bool { return v.name == "a.txt" })
	if v.text != nil || !strings.Contains(v.shownNote(), "cannot be read") || !strings.Contains(v.shownNote(), app.ErrAdminEnded.Error()) {
		t.Errorf("helper ended: note %q", v.shownNote())
	}
	if d.u.dlg.IsOpen() {
		t.Error("a dialog is open")
	}

	// Another folder is read directly again.
	d.u.lister().Navigate(viewerPlainDir(t))
	d.settle()
	fs.mu.Lock()
	n := *fs.reads
	fs.mu.Unlock()
	d.viewOn("n.txt")
	d.waitFor("the plain text", func() bool { return v.name == "n.txt" })
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if v.text == nil || !strings.HasPrefix(v.text.Lines[0], "direct") || *fs.reads != n {
		t.Errorf("plain folder: text %+v, note %q, %d reads through the helper", v.text, v.shownNote(), *fs.reads-n)
	}
}

func viewerPlainDir(t *testing.T) string {
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "n.txt"), "direct", 20)
	return dir
}

// A helper that does not answer does not hold up the UI goroutine.
func TestAdminViewerUIThread(t *testing.T) {
	fs := newContentFS(t)
	g := newGate(t)
	fs.hang = g
	d := adminViewer(t, fs)
	d.runLine("Set VIEWER=on")
	returnsWhile(t, "the viewer", g, func() {
		d.viewOn("a.txt")
		deadline := time.Now().Add(500 * time.Millisecond)
		for time.Now().Before(deadline) && d.u.viewer.jobs == 0 {
			d.frame()
			time.Sleep(10 * time.Millisecond)
		}
		d.frame()
	})
	if d.u.viewer.jobs != 1 {
		t.Fatalf("%d jobs", d.u.viewer.jobs)
	}
}

// adminFS passes reads on, with the errors the lister knows.
func TestAdminReadRange(t *testing.T) {
	if _, err := (adminFS{struct{ vfs.Provider }{}}).ReadRange("x", 0, 1); err != vfs.ErrUnsupported {
		t.Errorf("no reader: %v", err)
	}
	fs := newContentFS(t)
	*fs.gone = true
	if _, err := (adminFS{fs}).ReadRange("x", 0, 1); err != app.ErrAdminEnded {
		t.Errorf("helper ended: %v", err)
	}
}

// writeSized writes a file of size bytes that starts with text.
func writeSized(t *testing.T, path, text string, size int) {
	t.Helper()
	b := bytes.Repeat([]byte{' '}, max(size, len(text)))
	copy(b, text)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
