package ui

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/elevate"
	"github.com/waringer/DuxNav/internal/stage"
	"github.com/waringer/DuxNav/internal/vfs"
)

// ReadZone: every file is marked as downloaded, but p.exe and p.vbs; that
// of e.exe and e.vbs cannot be read. link.exe lies elsewhere, noid.exe has no
// ID, and of gone.exe nothing is known.
func (f contentFS) ReadZone(path string) (vfs.FileRange, error) {
	if f.markHang != nil {
		f.markHang.wait()
	}
	name := filepath.Base(path)
	r := vfs.FileRange{Place: path, ID: "id of " + name}
	switch name {
	case "p.exe", "p.vbs":
	case "link.exe":
		r.Place = realProgram
	case "noid.exe":
		r.ID = ""
	case "gone.exe":
		return vfs.FileRange{}, elevate.ErrGone
	case "e.exe", "e.vbs":
		return r, errors.New("no mark for you")
	default:
		r.Data = []byte("mark of " + name)
	}
	return r, nil
}

// copyRecorder stands in for stage: the copies are files named after the
// original in a folder of the test.
type copyRecorder struct {
	mu      sync.Mutex
	dir     string
	sources []stage.Source
	data    []string
	removed atomic.Int32
	hang    *gate // nil: none; else each copy waits for it or its context
	opened  []string
}

func (c *copyRecorder) copy(ctx context.Context, src stage.Source, progress func(int64)) (string, error) {
	b, err := io.ReadAll(src.Data)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	c.sources, c.data = append(c.sources, src), append(c.data, string(b))
	c.mu.Unlock()
	progress(1)
	if c.hang != nil {
		select {
		case <-c.hang.ch:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return filepath.Join(c.dir, src.Name), nil
}

func (c *copyRecorder) counts() (copies, opened int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.sources), len(c.opened)
}

func recordCopies(t *testing.T) *copyRecorder {
	t.Helper()
	c := &copyRecorder{dir: t.TempDir()}
	oldCopy, oldRemove := openCopy, removeCopies
	openCopy = c.copy
	removeCopies = func() error { c.removed.Add(1); return nil }
	app.SetFileOpener(func(p string) error { c.mu.Lock(); c.opened = append(c.opened, p); c.mu.Unlock(); return nil })
	t.Cleanup(func() {
		openCopy, removeCopies = oldCopy, oldRemove
		app.SetFileOpener(func(string) error { return nil })
	})
	return c
}

func (d *uiDriver) activate(name string) {
	d.t.Helper()
	l := d.u.lister()
	l.Activate(thumbRow(d.t, l, name))
	d.frame()
}

// activateAsk is activate for a document: it waits for the question.
func (d *uiDriver) activateAsk(name string) {
	d.t.Helper()
	d.activate(name)
	d.waitFor("the question", func() bool { return d.tv().ask.dlg.IsOpen() })
}

// A file of a folder opened as admin is opened as a copy, after a question.
func TestAdminOpenCopy(t *testing.T) {
	c := recordCopies(t)
	d := adminViewer(t, newContentFS(t))
	d.allowCopies(true)
	ask := &d.tv().ask
	d.activateAsk("a.txt")
	if !ask.dlg.IsOpen() || ask.dlg.Title != "Open a.txt?" || !strings.Contains(ask.dlg.Text, "Open a copy (15 B):") {
		t.Fatalf("dialog %v %q %q", ask.dlg.IsOpen(), ask.dlg.Title, ask.dlg.Text)
	}
	d.settleFocus()
	d.key(key.NameEscape, 0)
	d.waitFor("the end of the question", func() bool { return !ask.dlg.IsOpen() })
	d.settle()
	if n, o := c.counts(); n+o != 0 {
		t.Fatalf("cancelled: %d copied, %d opened", n, o)
	}
	d.activateAsk("a.txt")
	d.settleFocus()
	d.key(key.NameReturn, 0) // the button selected
	d.waitFor("the copy opened", func() bool { _, o := c.counts(); return o == 1 })
	if src := c.sources[0]; c.opened[0] != filepath.Join(c.dir, "a.txt") || src.Name != "a.txt" || c.data[0] != "from the helper" ||
		src.Size != 15 || string(src.Zone) != "mark of a.txt" {
		t.Errorf("opened %q, source %+v with %q", c.opened, src, c.data[0])
	}
	if ask.dlg.IsOpen() || d.u.dlg.IsOpen() {
		t.Error("a dialog is open")
	}
}

// The helper ended: the reason shows in the tab.
func TestAdminOpenEnded(t *testing.T) {
	c := recordCopies(t)
	fs := newContentFS(t)
	d := adminViewer(t, fs)
	d.allowCopies(true)
	fs.mu.Lock()
	*fs.gone = true
	fs.mu.Unlock()
	d.activateAsk("a.txt")
	d.settleFocus()
	d.key(key.NameReturn, 0)
	ask := &d.tv().ask
	d.waitFor("the error", func() bool { return ask.dlg.IsOpen() && ask.dlg.Title == "Error" })
	if !strings.Contains(ask.dlg.Text, "Cannot open a.txt") || !strings.Contains(ask.dlg.Text, app.ErrAdminEnded.Error()) {
		t.Errorf("text %q", ask.dlg.Text)
	}
	if n, o := c.counts(); n+o != 0 {
		t.Errorf("%d copied, %d opened", n, o)
	}
}

// copyingDriver is copying a.txt, which does not end by itself.
func copyingDriver(t *testing.T) (*uiDriver, *copyRecorder) {
	c := recordCopies(t)
	c.hang = newGate(t)
	d := adminViewer(t, newContentFS(t))
	d.allowCopies(true)
	d.activateAsk("a.txt")
	d.settleFocus()
	d.key(key.NameReturn, 0)
	d.waitFor("the copy", func() bool { done, _, ok := d.u.lister().Copying(); return ok && done == 1 })
	return d, c
}

// While it is copied the tab tells how far that is; leaving the folder ends
// it without a word.
func TestAdminCopying(t *testing.T) {
	d, c := copyingDriver(t)
	d.activate("a.txt") // again: nothing
	d.settle()
	if d.tv().ask.dlg.IsOpen() {
		t.Error("asked again")
	}
	s := &d.tv().loading
	d.frameAt(openBarAfter - 500*time.Millisecond)
	if s.bar || s.copying != "" {
		t.Errorf("early: %+v", *s)
	}
	d.frameAt(openTextAfter + time.Second)
	if !s.bar || s.copying != "Copying a.txt: 1 B of 15 B…" || s.unopened != "" || s.box.Empty() {
		t.Errorf("shown: %+v", *s)
	}
	d.u.lister().Navigate(viewerPlainDir(t))
	d.settle()
	d.waitFor("the end", d.noneOpening)
	d.frame()
	if _, o := c.counts(); o != 0 || d.tv().ask.dlg.IsOpen() || d.u.dlg.IsOpen() {
		t.Errorf("left: %d opened, dialog %q", o, d.tv().ask.dlg.Text)
	}
}

// A helper that does not answer does not hold up the UI goroutine.
func TestAdminOpenUIThread(t *testing.T) {
	recordCopies(t)
	fs := newContentFS(t)
	g := newGate(t)
	fs.hang = g
	d := adminViewer(t, fs)
	d.allowCopies(true)
	returnsWhile(t, "opening", g, func() {
		d.activateAsk("a.txt")
		d.settleFocus()
		d.key(key.NameReturn, 0)
		d.frame()
	})
	if d.noneOpening() {
		t.Error("not being opened")
	}
	g.open()
	d.waitFor("the end", d.noneOpening) // or it copies into the next test
}

// On exit a copy being made ends, then the copies go; none is made after it.
func TestAdminCopiesExit(t *testing.T) {
	d, c := copyingDriver(t)
	d.u.closeWork()
	if c.removed.Load() != 1 {
		t.Errorf("removed %d times", c.removed.Load())
	}
	d.waitFor("the end", d.noneOpening)
	d.frame()
	if _, o := c.counts(); o != 0 || d.tv().ask.dlg.IsOpen() {
		t.Errorf("%d opened, dialog %q", o, d.tv().ask.dlg.Text)
	}
	d.activateAsk("a.txt")
	d.settleFocus()
	d.key(key.NameReturn, 0)
	d.waitFor("nothing", d.noneOpening)
	if n, _ := c.counts(); n != 1 {
		t.Error("copied after the exit")
	}

	var unused adminCopies
	unused.stop()
	unused.remove()
	if c.removed.Load() != 1 {
		t.Error("removed without copies")
	}
}

// The real way: a file in the temp folder with the contents of the helper.
func TestAdminCopyReal(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMP", tmp)
	t.Setenv("TMPDIR", tmp)
	fs := newContentFS(t)
	f := app.AdminFile{Path: filepath.Join("x", "a.txt"), FS: adminFS{fs}}
	f.Entry.Name = "a.txt"
	p, err := copyAdminFile(t.Context(), f, func(int64) {})
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "from the helper" || !strings.HasPrefix(p, tmp) {
		t.Errorf("%s: %q, %v", p, b, err)
	}
	if err := removeCopies(); err != nil {
		t.Error(err)
	}
	if es, _ := os.ReadDir(tmp); len(es) > 0 {
		t.Errorf("left %v", es)
	}
}
