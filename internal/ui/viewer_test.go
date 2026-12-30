package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/ui/widget"
	"github.com/waringer/DuxNav/internal/vfs"
)

// viewerDriver is a window on a folder with a.png (64×32), e.png (40×80),
// f.png (10×10), bad.png, c.txt and the folder d.png; short delays.
func viewerDriver(t *testing.T) *uiDriver {
	t.Helper()
	root := t.TempDir()
	writePNG(t, filepath.Join(root, "a.png"), 64, 32)
	writePNG(t, filepath.Join(root, "e.png"), 40, 80)
	writePNG(t, filepath.Join(root, "f.png"), 10, 10)
	for name, data := range map[string]string{
		"bad.png":  "x",
		"c.txt":    "eins\nzwei\n",
		"bin.dat":  "MZ\x00\x01",
		"long.txt": strings.Repeat("word ", 200) + "\n" + strings.Repeat("line\n", 300),
		"wide.txt": strings.Repeat("word ", 200) + "\n" + strings.Repeat("line\n", 300),
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "big.bin"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(filepath.Join(root, "big.bin"), bigBin); err != nil { // sparse: reads are faked
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "d.png"), 0o755); err != nil {
		t.Fatal(err)
	}
	config.SetDir(t.TempDir())
	t.Cleanup(func() { config.SetDir("") })
	setViewerDelays(t, 40*time.Millisecond, 40*time.Millisecond)
	d := newDriver(t)
	d.u.Start(nil, root)
	d.settle()
	return d
}

// setViewerDelays sets the delays of the viewer for a test.
func setViewerDelays(t *testing.T, delay, resize time.Duration) {
	od, or := viewerDelay, viewerResizeDelay
	viewerDelay, viewerResizeDelay = delay, resize
	t.Cleanup(func() { viewerDelay, viewerResizeDelay = od, or })
}

// fakeViewerDecode replaces viewerDecode by f for a test.
func fakeViewerDecode(t *testing.T, f func(viewerFile, int, int) (*image.RGBA, image.Point, error)) {
	t.Helper()
	viewerDecodeHook.use(t, f)
}

// viewOn puts the cursor of the active lister on name and draws a frame.
func (d *uiDriver) viewOn(name string) {
	d.t.Helper()
	l := d.u.lister()
	l.Cursor = thumbRow(d.t, l, name)
	d.frame()
}

// TestViewerToggle: F3 and Set VIEWER open and close the viewer, below the
// panes by default; the session keeps it with its sizes.
func TestViewerToggle(t *testing.T) {
	d := viewerDriver(t)
	u := d.u
	d.key(key.NameF3, 0)
	d.frame()
	if !u.viewer.show {
		t.Fatal("F3 did not open the viewer")
	}
	if o := u.viewer.origin.Sub(u.paneOrigin[0]); o.X != 0 || o.Y < int(viewerMinSize) || u.viewer.area.X != 1000 {
		t.Fatalf("below: viewer at %v of the panes, %v", o, u.viewer.area)
	}
	u.viewer.below.Size = 300
	u.viewer.side.Size = 400
	s := u.Snapshot()
	d.runLine("Set VIEWER=toggle")
	if u.viewer.show {
		t.Fatal("Set VIEWER=toggle did not close the viewer")
	}
	if s.Viewer == nil || !s.Viewer.Show || s.Viewer.Height != 300 || s.Viewer.Width != 400 {
		t.Fatalf("session %+v", s.Viewer)
	}
	u.viewer.below.Size, u.viewer.side.Size = 100, 100
	u.Restore(s)
	if !u.viewer.show || u.viewer.below.Size != 300 || u.viewer.side.Size != 400 {
		t.Fatalf("restored: shown %v, sizes %v %v", u.viewer.show, u.viewer.below.Size, u.viewer.side.Size)
	}
}

// TestViewerPositions: the viewer at each of its places; instead of the
// other pane it hides it, which cannot become active, until it closes.
func TestViewerPositions(t *testing.T) {
	d := viewerDriver(t)
	u := d.u
	if !u.ws.Dual {
		d.runLine("Set DUAL=on")
	}
	split := u.ws.Split
	for _, pos := range []string{app.ViewerBottom, app.ViewerRight, app.ViewerLeft} {
		d.runLine("Settings viewer.position=" + pos)
		d.runLine("Set VIEWER=on")
		d.frame()
		v, p0 := u.viewer.origin, u.paneOrigin[0]
		ok := false
		switch pos {
		case app.ViewerBottom:
			ok = v.X == p0.X && v.Y > p0.Y
		case app.ViewerRight:
			ok = v.Y == p0.Y && v.X > u.paneOrigin[1].X
		case app.ViewerLeft:
			ok = v.Y == p0.Y && p0.X >= v.X+int(viewerMinSize)
		}
		if !ok || !u.ws.Visible(0) || !u.ws.Visible(1) {
			t.Fatalf("%s: viewer at %v, panes at %v", pos, v, u.paneOrigin)
		}
		d.runLine("Set VIEWER=off")
	}
	d.runLine("Settings viewer.position=other")
	d.runLine("Set VIEWER=on")
	d.frame()
	act := u.ws.Active
	if u.ws.Visible(1-act) || !u.ws.Solo || u.viewer.origin != u.paneOrigin[1-act] || u.paneOrigin[1-act] == u.paneOrigin[act] {
		t.Fatalf("other: visible %v, viewer at %v, panes at %v", u.ws.Visible(1-act), u.viewer.origin, u.paneOrigin)
	}
	d.key(key.NameTab, 0)
	d.settleFocus()
	if err := u.runCommandOn(d.gtx(), cmdTarget{p: u.pane(act)}, "Focus OTHER", nil); err == nil || u.ws.Active != act {
		t.Fatalf("other: Focus OTHER: %v, active %d", err, u.ws.Active)
	}
	d.runLine("Set VIEWER=off")
	d.frame()
	if u.ws.Solo || !u.ws.Dual || !u.ws.Visible(1-act) || u.ws.Split != split {
		t.Fatalf("closed: solo %v, dual %v, split %v (was %v)", u.ws.Solo, u.ws.Dual, u.ws.Split, split)
	}
	// The setting applies at once.
	d.runLine("Set VIEWER=on")
	d.runLine("Settings viewer.position=right")
	d.frame()
	if u.ws.Solo || !u.ws.Visible(1-act) {
		t.Fatal("right after other: the other pane is still hidden")
	}
}

// TestViewerFollowsCursor: the viewer shows the picture at the cursor
// after the delay; quick moves decode only the last one.
func TestViewerFollowsCursor(t *testing.T) {
	d := viewerDriver(t)
	v := &d.u.viewer
	d.runLine("Set VIEWER=on")
	d.viewOn("a.png")
	d.waitFor("a.png", func() bool { return v.has && v.name == "a.png" })
	if v.full != image.Pt(64, 32) || v.jobs != 1 {
		t.Fatalf("a.png: %v, %d decodes", v.full, v.jobs)
	}
	for _, name := range []string{"e.png", "f.png", "a.png", "e.png"} {
		d.viewOn(name)
	}
	d.waitFor("e.png", func() bool { return v.has && v.name == "e.png" && len(v.busy) == 0 })
	if v.full != image.Pt(40, 80) || v.jobs != 2 {
		t.Fatalf("e.png: %v, %d decodes", v.full, v.jobs)
	}
}

// TestViewerStale: the result of a file the cursor left is not shown.
func TestViewerStale(t *testing.T) {
	d := viewerDriver(t)
	v := &d.u.viewer
	var mu sync.Mutex
	gates := map[string]chan struct{}{"e.png": make(chan struct{}), "f.png": make(chan struct{})}
	fakeViewerDecode(t, func(f viewerFile, w, h int) (*image.RGBA, image.Point, error) {
		mu.Lock()
		g := gates[filepath.Base(f.path)]
		mu.Unlock()
		<-g
		return image.NewRGBA(image.Rect(0, 0, 4, 4)), image.Pt(4, 4), nil
	})
	t.Cleanup(func() {
		for _, g := range gates {
			select {
			case <-g:
			default:
				close(g)
			}
		}
	})
	d.runLine("Set VIEWER=on")
	d.viewOn("e.png")
	d.waitFor("decode of e.png", func() bool { return v.jobs == 1 })
	d.viewOn("f.png")
	d.waitFor("f.png queued", func() bool { return v.queued != nil })
	close(gates["e.png"])
	d.waitFor("decode of f.png", func() bool { return v.jobs == 2 })
	if v.has || v.shown.path != "" {
		t.Fatalf("shows %q, the cursor left it", v.name)
	}
	close(gates["f.png"])
	d.waitFor("f.png", func() bool { return v.has })
	if v.name != "f.png" {
		t.Fatalf("shows %q", v.name)
	}
}

// TestViewerNotes: folders, other files, files only online, damaged
// pictures and virtual places show a note.
func TestViewerNotes(t *testing.T) {
	d := viewerDriver(t)
	u, v := d.u, &d.u.viewer
	d.runLine("Set VIEWER=on")
	for name, want := range map[string]string{
		"d.png":   "No preview of folders",
		"bad.png": "The picture cannot be shown",
	} {
		d.viewOn(name)
		d.waitFor(name, func() bool { return strings.HasPrefix(v.shownNote(), want) && v.name == name })
	}
	l := u.lister()
	i := thumbRow(t, l, "a.png")
	l.Entry(i).Attr |= vfs.AttrOffline
	jobs := v.jobs
	d.viewOn("a.png")
	if !strings.HasPrefix(v.shownNote(), "The file is only online") || v.jobs != jobs {
		t.Fatalf("online: %q, %d decodes", v.shownNote(), v.jobs-jobs)
	}
	l.Navigate(app.ThisPC)
	d.settle()
	if v.shownNote() != "No preview here" || v.has {
		t.Fatalf("This PC: %q", v.shownNote())
	}
}

// TestViewerResize: a new size of the panel makes the picture again only
// after the panel kept it for a while.
func TestViewerResize(t *testing.T) {
	d := viewerDriver(t)
	v := &d.u.viewer
	setViewerDelays(t, 40*time.Millisecond, 300*time.Millisecond)
	d.runLine("Set VIEWER=on")
	d.viewOn("a.png")
	d.waitFor("a.png", func() bool { return v.has && len(v.busy) == 0 })
	jobs, box := v.jobs, v.shown.box
	d.wider = 50
	start := time.Now()
	d.frame()
	d.frame()
	if v.jobs != jobs || !v.has {
		t.Fatalf("decoded at once after resizing: %d", v.jobs-jobs)
	}
	d.waitFor("new size", func() bool { return v.jobs == jobs+1 && len(v.busy) == 0 })
	if time.Since(start) < 250*time.Millisecond || v.shown.box == box || v.shown.box.X != box.X+50 {
		t.Fatalf("after %v: box %v, was %v", time.Since(start), v.shown.box, box)
	}
}

// TestViewerUIThread: a picture hanging on the disk does not hold up the
// UI goroutine.
func TestViewerUIThread(t *testing.T) {
	d := viewerDriver(t)
	g := newGate(t)
	fakeViewerDecode(t, func(viewerFile, int, int) (*image.RGBA, image.Point, error) {
		g.wait()
		return image.NewRGBA(image.Rect(0, 0, 4, 4)), image.Pt(4, 4), nil
	})
	d.runLine("Set VIEWER=on")
	returnsWhile(t, "the viewer", g, func() {
		d.viewOn("a.png")
		deadline := time.Now().Add(500 * time.Millisecond)
		for time.Now().Before(deadline) && d.u.viewer.jobs == 0 {
			d.frame()
			time.Sleep(10 * time.Millisecond)
		}
		d.frame()
	})
	if d.u.viewer.jobs != 1 {
		t.Fatalf("%d decodes", d.u.viewer.jobs)
	}
}

// TestViewerSplitter: the bar between the panes and the viewer drags its
// size at each of the places with a splitter of its own.
func TestViewerSplitter(t *testing.T) {
	d := viewerDriver(t)
	u, v := d.u, &d.u.viewer
	d.runLine("Set VIEWER=on")
	for _, c := range []struct {
		pos  string
		sp   *widget.Splitter
		bar  func() f32.Point // middle of the bar in the window
		move f32.Point        // to grow the viewer by 50
	}{
		{app.ViewerBottom, &v.below, func() f32.Point { return f32.Pt(300, float32(v.origin.Y)-2) }, f32.Pt(0, -50)},
		{app.ViewerRight, &v.side, func() f32.Point { return f32.Pt(float32(v.origin.X)-2, 300) }, f32.Pt(-50, 0)},
		{app.ViewerLeft, &v.side, func() f32.Point { return f32.Pt(float32(u.paneOrigin[0].X)-2, 300) }, f32.Pt(50, 0)},
	} {
		d.runLine("Settings viewer.position=" + c.pos)
		d.frame()
		size := c.sp.Size
		p := c.bar()
		d.now += time.Second
		d.router.Queue(
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Time: d.now},
			pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p.Add(c.move), Time: d.now},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p.Add(c.move), Time: d.now},
		)
		d.frame()
		d.frame()
		if got := c.sp.Size; got < size+45 || got > size+55 {
			t.Fatalf("%s: size %v after dragging, was %v", c.pos, got, size)
		}
	}
}

// dragBar drags the splitter bar at p by delta.
func (d *uiDriver) dragBar(p, delta f32.Point) {
	d.now += time.Second
	d.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Time: d.now},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p.Add(delta), Time: d.now},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p.Add(delta), Time: d.now},
	)
	d.frame()
	d.frame()
}

// TestViewerBetween: between two panes the viewer takes from both as
// ws.Split says and has the width (beside) or height (stacked) of the
// other places; the outer bar moves it, the inner one sizes it. With one
// pane it is below it.
func TestViewerBetween(t *testing.T) {
	d := viewerDriver(t)
	d.wider, d.taller = 400, 400
	u, v := d.u, &d.u.viewer
	if !u.ws.Dual {
		d.runLine("Set DUAL=on")
	}
	d.runLine("Settings viewer.position=between")
	for _, stacked := range []bool{false, true} {
		if stacked {
			d.runLine("Set HORIZONTAL=on")
		}
		along := func(p image.Point) int { // the coordinate along the panes
			if stacked {
				return p.Y
			}
			return p.X
		}
		size := &v.side.Size
		if stacked {
			size = &v.below.Size
		}
		u.ws.Split = 0.5
		d.frame()
		first := along(u.paneOrigin[1]) - 4 - along(u.paneOrigin[0]) // the first pane alone
		d.runLine("Set VIEWER=on")
		d.frame()
		o, p0, p1 := along(v.origin), along(u.paneOrigin[0]), along(u.paneOrigin[1])
		// Each pane gives half of the viewer and its bar.
		if want := first - (int(*size)+4)/2; absInt(o-4-p0-want) > 1 || p1 != o+int(*size)+4 || !u.ws.Visible(0) || !u.ws.Visible(1) {
			t.Fatalf("stacked %v: viewer at %d, panes at %d and %d; first pane was %d, size %v", stacked, o, p0, p1, first, *size)
		}
		at := func(n int) f32.Point { // on the bar ending at n
			if stacked {
				return f32.Pt(300, float32(n)-2)
			}
			return f32.Pt(float32(n)-2, 300)
		}
		by := func(n float32) f32.Point {
			if stacked {
				return f32.Pt(0, n)
			}
			return f32.Pt(n, 0)
		}
		// The inner bar sizes the viewer.
		was := *size
		d.dragBar(at(p1), by(-30))
		if *size < was-35 || *size > was-25 || along(v.origin) != o {
			t.Fatalf("stacked %v: inner bar: size %v (was %v), viewer at %d (was %d)", stacked, *size, was, along(v.origin), o)
		}
		// The outer bar moves it.
		was = *size
		d.dragBar(at(o), by(40))
		if n := along(v.origin); n < o+35 || n > o+45 || *size != was {
			t.Fatalf("stacked %v: outer bar: viewer at %d (was %d), size %v (was %v)", stacked, n, o, *size, was)
		}
		// Closed, the panes share the room as they did beside the viewer.
		split, total := u.ws.Split, v.total
		d.runLine("Set VIEWER=off")
		d.frame()
		if w, want := along(u.paneOrigin[1])-4-along(u.paneOrigin[0]), int(split*float32(total)); absInt(w-want) > 1 {
			t.Fatalf("stacked %v: closed: first pane %d, want %d", stacked, w, want)
		}
	}
	d.runLine("Set DUAL=off")
	d.runLine("Set VIEWER=on")
	d.frame()
	if o := v.origin; o.Y <= u.paneOrigin[0].Y || o.X != u.paneOrigin[0].X {
		t.Fatalf("one pane: viewer at %v, pane at %v", o, u.paneOrigin[0])
	}
}

// absInt returns |n|.
func absInt(n int) int { return max(n, -n) }

// TestViewerPlaceChecked: the menu items of the places of the viewer show a
// check mark at the current one.
func TestViewerPlaceChecked(t *testing.T) {
	d := viewerDriver(t)
	u := d.u
	items := viewerPlaceItems()
	for _, pos := range []string{app.ViewerBottom, app.ViewerLeft} {
		d.runLine("Settings viewer.position=" + pos)
		for i, it := range items {
			if got, want := u.linesChecked(u.toolbarTarget(), it.Command), viewerPositions[i] == pos; got != want {
				t.Errorf("%s: %q checked %v", pos, it.Text, got)
			}
		}
	}
	for _, c := range []struct {
		line string
		want bool
	}{
		{"Settings thumbnails.show=on", u.settings.Thumbnails.ShowOf()},
		{"Settings thumbnails.show=off", !u.settings.Thumbnails.ShowOf()},
		{"Settings viewer.position=next", false},
		{"Settings viewer.position=left,right", false},
		{"Set VIEWER=on", u.viewer.show},
		{"Settings viewer.wrap=toggle", u.settings.Viewer.WrapOf()},
	} {
		if got := u.linesChecked(u.toolbarTarget(), cmdLines{c.line}); got != c.want {
			t.Errorf("%s: checked %v", c.line, got)
		}
	}
}

// viewerCenter is the middle of the viewer panel in window coordinates.
func (d *uiDriver) viewerCenter() f32.Point {
	v := &d.u.viewer
	return f32.Pt(float32(v.origin.X+v.area.X/2), float32(v.origin.Y+v.area.Y/2))
}

// TestViewerText: a text file shows its lines with the encoding; another
// size of the panel does not read it again.
func TestViewerText(t *testing.T) {
	d := viewerDriver(t)
	v := &d.u.viewer
	d.runLine("Set VIEWER=on")
	d.viewOn("c.txt")
	d.waitFor("c.txt", func() bool { return v.text != nil && v.name == "c.txt" && len(v.busy) == 0 })
	if !slices.Equal(v.text.Lines, []string{"eins", "zwei"}) || v.text.Encoding != app.TextUTF8 || v.shownNote() != "" {
		t.Fatalf("lines %q, %v, note %q", v.text.Lines, v.text.Encoding, v.shownNote())
	}
	if info := v.text.info(v.name, v.bytes, 1024); !strings.Contains(info, "UTF-8  ·  2 lines") || strings.Contains(info, "shown") {
		t.Fatalf("info %q", info)
	}
	jobs := v.jobs
	d.wider = 50
	d.frame()
	time.Sleep(2 * viewerResizeDelay)
	d.frame()
	time.Sleep(2 * viewerResizeDelay)
	d.frame()
	if v.jobs != jobs || v.text == nil {
		t.Fatalf("read again after resizing: %d", v.jobs-jobs)
	}
}

// TestViewerTextLimit: the viewer reads at most viewer.textLimit; another
// limit reads the file again.
func TestViewerTextLimit(t *testing.T) {
	d := viewerDriver(t)
	v := &d.u.viewer
	d.runLine("Set VIEWER=on")
	d.runLine("Settings viewer.textLimit=1")
	d.viewOn("long.txt")
	d.waitFor("1 KB", func() bool { return v.text != nil && v.text.Truncated && len(v.busy) == 0 })
	if n := len(v.text.Lines); n > 1024/5+1 {
		t.Fatalf("%d lines in 1 KB", n)
	}
	if info := v.text.info(v.name, v.bytes, v.shown.limit>>10); !strings.HasSuffix(info, "first 1 KB shown") {
		t.Fatalf("info %q", info)
	}
	d.runLine("Settings viewer.textLimit=4")
	d.waitFor("4 KB", func() bool { return v.text != nil && !v.text.Truncated && len(v.busy) == 0 })
	if n := len(v.text.Lines); n != 301 {
		t.Fatalf("%d lines in 4 KB", n)
	}
}

// TestViewerTextWrap: viewer.wrap breaks the long line without reading
// again; without it, a sideways wheel scrolls; the wheel scrolls down, and
// a new file starts at the top.
func TestViewerTextWrap(t *testing.T) {
	d := viewerDriver(t)
	v := &d.u.viewer
	d.runLine("Set VIEWER=on")
	d.viewOn("long.txt")
	d.waitFor("long.txt", func() bool { return v.text != nil && len(v.busy) == 0 })
	d.frame()
	wrapped, jobs := v.tv.firstH, v.jobs
	d.runLine("Settings viewer.wrap=off")
	d.frame()
	if v.jobs != jobs || v.tv.firstH*3 > wrapped {
		t.Fatalf("not wrapped: line %d px, wrapped %d px, %d reads", v.tv.firstH, wrapped, v.jobs-jobs)
	}
	if v.tv.maxScrollX() == 0 {
		t.Fatalf("nothing to scroll sideways: content %d, view %d", v.tv.contentW, v.tv.viewW)
	}
	p := d.viewerCenter()
	d.now += 50 * time.Millisecond
	d.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p, Time: d.now},
		pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: p, Scroll: f32.Pt(120, 0), Time: d.now},
	)
	d.frame()
	d.frame()
	if v.tv.scrollX != 120 {
		t.Fatalf("sideways: scrollX %d", v.tv.scrollX)
	}
	d.wheel(p, 200, 0)
	if v.tv.list.Position.First == 0 {
		t.Fatalf("wheel: %+v", v.tv.list.Position)
	}
	d.viewOn("wide.txt")
	d.waitFor("wide.txt", func() bool { return v.name == "wide.txt" && len(v.busy) == 0 })
	d.frame()
	if v.tv.scrollX != 0 || v.tv.list.Position.First != 0 {
		t.Fatalf("new file: scrollX %d, %+v", v.tv.scrollX, v.tv.list.Position)
	}
}

// TestViewerTextUIThread: a text file hanging on the disk does not hold up
// the UI goroutine.
func TestViewerTextUIThread(t *testing.T) {
	d := viewerDriver(t)
	g := newGate(t)
	viewerReadTextHook.use(t, func(viewerFile, int, bool) (app.TextPreview, error) {
		g.wait()
		return app.TextPreview{Lines: []string{"x"}}, nil
	})
	d.runLine("Set VIEWER=on")
	returnsWhile(t, "the viewer", g, func() {
		d.viewOn("c.txt")
		deadline := time.Now().Add(500 * time.Millisecond)
		for time.Now().Before(deadline) && d.u.viewer.jobs == 0 {
			d.frame()
			time.Sleep(10 * time.Millisecond)
		}
		d.frame()
	})
	if d.u.viewer.jobs != 1 {
		t.Fatalf("%d reads", d.u.viewer.jobs)
	}
}

// bigBin is the size of big.bin in viewerDriver.
const bigBin = 100 << 20

// waitShown waits until the viewer shows name, settled.
func (d *uiDriver) waitShown(name string) {
	d.t.Helper()
	v := &d.u.viewer
	d.viewOn(name)
	d.waitFor(name, func() bool {
		return v.shown.path != "" && v.name == name && len(v.busy) == 0 && v.next == v.asked && v.asked == v.shown
	})
	d.frame()
}

// viewerShows tells what the viewer shows: picture, text, hex or note.
func viewerShows(v *viewerView) string {
	switch {
	case v.has:
		return "picture"
	case v.text != nil:
		return "text"
	case v.hex != nil:
		return "hex"
	}
	return "note"
}

// TestViewerModes: auto shows pictures, text and binary files as hex;
// text and hex show every file so and stay for the next files; next goes
// round; the command opens the viewer.
func TestViewerModes(t *testing.T) {
	d := viewerDriver(t)
	v := &d.u.viewer
	d.runLine("Set VIEWER=on")
	check := func(mode string, want map[string]string) {
		t.Helper()
		for name, w := range want {
			d.waitShown(name)
			if got := viewerShows(v); got != w || v.modeOf() != mode {
				t.Fatalf("%s: %s shows %s, want %s", mode, name, got, w)
			}
		}
	}
	check(viewerModeAuto, map[string]string{"a.png": "picture", "c.txt": "text", "bin.dat": "hex"})
	d.runLine("Set VIEWERMODE=text")
	check(viewerModeText, map[string]string{"a.png": "text", "bin.dat": "text", "c.txt": "text"})
	d.waitShown("bin.dat")
	if l := v.text.Lines; len(l) != 1 || l[0] != "MZ··" {
		t.Fatalf("binary as text: %q", l)
	}
	d.runLine("Set VIEWERMODE=hex")
	check(viewerModeHex, map[string]string{"a.png": "hex", "c.txt": "hex", "bin.dat": "hex"})
	d.waitShown("bin.dat")
	d.waitFor("bin.dat as hex", func() bool { return len(v.hex.blocks) == 1 && len(v.hexBusy) == 0 })
	if got := v.hex.line(0); !strings.HasPrefix(got, "00000000  4D 5A 00 01 ") || !strings.HasSuffix(got, "MZ..") {
		t.Fatalf("hex line %q", got)
	}
	d.runLine("Set VIEWERMODE=cycle")
	if v.modeOf() != viewerModeAuto {
		t.Fatalf("cycle after hex: %s", v.modeOf())
	}
	d.key(key.NameF3, key.ModShift) // Set VIEWERMODE=cycle
	d.settle()
	if v.modeOf() != viewerModeText {
		t.Fatalf("Shift+F3 after auto: %s", v.modeOf())
	}
	d.runLine("Set VIEWER=off")
	d.runLine("Set VIEWERMODE=hex")
	if !v.show || v.modeOf() != viewerModeHex {
		t.Fatalf("closed: shown %v, %s", v.show, v.modeOf())
	}
}

// TestViewerModeInput: Shift+F3 goes to the next mode; a click on a
// button sets its mode and the list keeps the focus; the mode stays in
// the session.
func TestViewerModeInput(t *testing.T) {
	d := viewerDriver(t)
	u, v := d.u, &d.u.viewer
	d.runLine("Set VIEWER=on")
	d.waitShown("c.txt")
	d.key(key.NameF3, key.ModShift)
	if v.modeOf() != viewerModeText {
		t.Fatalf("Shift+F3: %s", v.modeOf())
	}
	r := v.modeRects[2].Add(v.origin.Add(v.infoAt))
	d.click(f32.Pt(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2)))
	d.frame()
	tag := u.pane(u.ws.Active).tv.list.Tag()
	if v.modeOf() != viewerModeHex || !d.focusedOn(tag) {
		t.Fatalf("click on Hex: %s, list focused %v", v.modeOf(), d.focusedOn(tag))
	}
	s := u.Snapshot()
	d2 := newDriver(t)
	d2.u.Restore(s)
	d2.settle()
	if d2.u.viewer.modeOf() != viewerModeHex || !d2.u.viewer.show {
		t.Fatalf("restored: %s, shown %v", d2.u.viewer.modeOf(), d2.u.viewer.show)
	}
}

// fakeViewerReadAt replaces viewerReadAt: blocks of the byte of their
// offset's block, the offsets asked for in reads, and whether two ran at
// once.
func fakeViewerReadAt(t *testing.T, g *gate) (reads func() []int64, overlap func() bool) {
	var mu sync.Mutex
	var offs []int64
	running, both := 0, false
	viewerReadAtHook.use(t, func(_ viewerFile, off int64, n int) ([]byte, error) {
		mu.Lock()
		offs = append(offs, off)
		running++
		both = both || running > 1
		mu.Unlock()
		if g != nil {
			g.wait()
		}
		b := make([]byte, min(int64(n), bigBin-off))
		for i := range b {
			b[i] = byte(off / hexBlock)
		}
		mu.Lock()
		running--
		mu.Unlock()
		return b, nil
	})
	return func() []int64 { mu.Lock(); defer mu.Unlock(); return slices.Clone(offs) },
		func() bool { mu.Lock(); defer mu.Unlock(); return both }
}

// TestViewerHexPaging: hex reads only the blocks shown, one at a time; the
// end of a large file reads only its last block; resizing reads nothing.
func TestViewerHexPaging(t *testing.T) {
	d := viewerDriver(t)
	v := &d.u.viewer
	reads, overlap := fakeViewerReadAt(t, nil)
	d.runLine("Set VIEWERMODE=hex")
	d.waitShown("big.bin")
	d.waitFor("first block", func() bool { return len(v.hex.blocks) == 1 && len(v.hexBusy) == 0 })
	if got := reads(); !slices.Equal(got, []int64{0}) {
		t.Fatalf("reads at the start: %v", got)
	}
	if got := v.hex.line(0); !strings.HasPrefix(got, "00000000  00 00") {
		t.Fatalf("line 0 %q", got)
	}
	jobs := v.jobs
	d.wider = 50
	d.frame()
	time.Sleep(2 * viewerResizeDelay)
	d.frame()
	d.frame()
	if v.jobs != jobs || len(reads()) != 1 {
		t.Fatalf("resized: %d jobs, reads %v", v.jobs-jobs, reads())
	}
	rows := v.hex.rows()
	v.tv.list.Position = layout.Position{First: rows - 3}
	last := int64(bigBin-1) / hexBlock * hexBlock
	d.waitFor("last block", func() bool { return v.hex.blocks[last/hexBlock] != nil && len(v.hexBusy) == 0 })
	if got := reads(); !slices.Equal(got, []int64{0, last}) || overlap() {
		t.Fatalf("reads at the end: %v, overlap %v", got, overlap())
	}
	want := fmt.Sprintf("%08X  %02X", int64(rows-1)*16, byte(last/hexBlock))
	if got := v.hex.line(rows - 1); !strings.HasPrefix(got, want) {
		t.Fatalf("last line %q, want %q…", got, want)
	}
}

// TestViewerHexUIThread: a block hanging on the disk does not hold up the
// UI goroutine.
func TestViewerHexUIThread(t *testing.T) {
	d := viewerDriver(t)
	g := newGate(t)
	reads, _ := fakeViewerReadAt(t, g)
	d.runLine("Set VIEWERMODE=hex")
	returnsWhile(t, "the hex view", g, func() {
		d.viewOn("big.bin")
		deadline := time.Now().Add(500 * time.Millisecond)
		for time.Now().Before(deadline) && len(reads()) == 0 {
			d.frame()
			time.Sleep(10 * time.Millisecond)
		}
		for range 5 { // the hanging block stays the only read
			d.frame()
			time.Sleep(10 * time.Millisecond)
		}
	})
	if len(reads()) != 1 {
		t.Fatalf("reads %v", reads())
	}
}

// The viewer belongs to the window: while the tab asks a question, the
// commands work like the buttons of its modes. With another argument Set
// stays disabled there.
func TestViewerTabQuestion(t *testing.T) {
	d := viewerDriver(t)
	u, v := d.u, &d.u.viewer
	l := u.lister()
	u.askTab(l, widget.Dialog{Title: "Q", Buttons: []string{"Yes", "No"}, Cancel: 1}, 0, nil)
	d.settleFocus()
	x := cmdTarget{p: u.pane(u.ws.Active)}
	run := func(line string) {
		t.Helper()
		if u.commandDisabled(x, line) {
			t.Errorf("%s is disabled", line)
		}
		if err := u.runCommandOn(d.gtx(), x, line, nil); err != nil {
			t.Errorf("%s: %v", line, err)
		}
		d.settle()
	}
	run("Set VIEWER=on")
	if !v.show {
		t.Error("Set VIEWER=on did not open the viewer")
	}
	run("Set viewermode=hex")
	if v.modeOf() != viewerModeHex {
		t.Errorf("Set viewermode=hex: %s", v.modeOf())
	}
	run("Set VIEWER=toggle")
	if v.show {
		t.Error("Set VIEWER=toggle did not close the viewer")
	}
	for _, line := range []string{"Set VIEW=list VIEWER=on", "Set VIEWERMODE=text HIDDEN=toggle"} {
		if !u.commandDisabled(x, line) {
			t.Errorf("%s should be disabled", line)
		}
	}
	if !u.tabAsking(l) || !d.questionFocused(l) {
		t.Error("the question lost the focus")
	}
}
