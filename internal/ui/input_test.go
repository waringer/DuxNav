package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/icons"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/testtemp"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// uiDriver renders frames through a real input router so that pointer
// events take the same path as in the application.
type uiDriver struct {
	t      *testing.T
	u      *Window
	router input.Router
	ops    op.Ops
	dirty  chan struct{}
	now    time.Duration
	skew   time.Duration // added to the frame time (tooltip delays)
	clock  time.Time     // if set, the frame time, which then stands still
	wider  int           // added to the width of the window, 1000
	taller int           // added to the height of the window, 600
	ended  []job.Info    // by the queue of useQueueFS, see allJobs
}

func newDriver(t *testing.T) *uiDriver {
	d := &uiDriver{t: t, dirty: make(chan struct{}, 1)}
	d.u = New(func() {
		select {
		case d.dirty <- struct{}{}:
		default:
		}
	}, func(string) {})
	// No OS icons: they would load in the background and redraw at random.
	d.u.icons = icons.New(noIcons{}, nil)
	d.u.quietShell()
	// Most tests click at fixed positions of the panes; tree tests show it.
	d.u.setTreeShown(false)
	// The window is never closed: its listers would watch on, each watch
	// with a thread, until the process runs out of them (-count).
	t.Cleanup(func() {
		for _, p := range d.u.ws.Panes {
			for _, l := range p.Tabs {
				l.Close()
			}
		}
		// The cache is opened in the background and makes its folder in the
		// configuration folder of the test: not while that is removed.
		for end := time.Now().Add(20 * time.Second); d.u.thumbView.opening && time.Now().Before(end); time.Sleep(time.Millisecond) {
			d.u.runPosted()
		}
		waitLinks()
		// Threads and workers left behind slow down the tests after this one.
		for _, w := range append(d.u.stopMenus(), d.u.stopOps()...) {
			w.Stop()
		}
		d.u.icons.Close()
		d.u.tree.model.Close()
		d.u.thumbView.close() // its workers
		if c := d.u.thumbView.cache; c != nil {
			c.Close() // waits: the cache is in the test folder
		}
	})
	// Files saved in the background (settings.json after ×, …) are written
	// before the configuration folder of the test goes: a slow runner
	// wrote into it while it was removed ("directory is not empty"). This
	// cleanup runs before those of TempDirs made before newDriver.
	t.Cleanup(d.u.waitSavers)
	return d
}

// waitSavers waits for all files saved in the background, as Run does on
// closing.
func (u *Window) waitSavers() {
	if u.favorites != nil { // nil without Start
		u.favorites.Wait()
	}
	u.saver.wait()
	u.groupsSaver.wait()
	u.presetsSaver.wait()
	u.renamePresetsSaver.wait()
	u.filterPresetsSaver.wait()
	u.keymapSaver.wait()
	u.toolbarsSaver.wait()
	u.ctxMenuSaver.wait()
	u.settingsSaver.wait()
}

func (d *uiDriver) frame() {
	d.ops.Reset()
	gtx := layout.Context{
		Ops:         &d.ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(1000+d.wider, 600+d.taller)),
		Now:         time.Now().Add(d.skew),
		Source:      d.router.Source(),
	}
	if !d.clock.IsZero() {
		gtx.Now = d.clock
	}
	d.u.Layout(gtx)
	d.router.Frame(gtx.Ops)
}

// settle renders frames until loading and sorting are done.
func (d *uiDriver) settle() {
	d.t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		d.frame()
		if !d.busy() && !d.unwatched() {
			d.frame()
			return
		}
		select {
		case <-d.dirty:
		case <-time.After(10 * time.Millisecond): // a watch starts without a frame
		case <-deadline:
			d.t.Fatalf("did not settle: busy %v, unwatched %v\n%s", d.busy(), d.unwatched(), testtemp.Goroutines())
		}
	}
}

// click sends a primary press and release at window position p.
func (d *uiDriver) click(p f32.Point) {
	d.now += 50 * time.Millisecond
	d.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p, Time: d.now},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Time: d.now},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p, Time: d.now},
	)
	d.frame()
}

// rowPoint returns a window position inside row i of the list.
func (d *uiDriver) rowPoint(i int) f32.Point {
	// top bar + border + header (all at 1 px/dp)
	top := markerHeight + float32(d.u.th.BarHeight) + 1 + float32(d.u.th.RowHeight) + 4
	return f32.Pt(50, top+float32(i)*float32(d.u.th.RowHeight)+float32(d.u.th.RowHeight)/2)
}

func TestClickAndDoubleClick(t *testing.T) {
	root := t.TempDir()
	for _, n := range []string{"a", "b", "c"} {
		if err := os.Mkdir(filepath.Join(root, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()

	d.click(d.rowPoint(1))
	if d.u.lister().Cursor != 1 {
		t.Fatalf("click: cursor %d, want 1", d.u.lister().Cursor)
	}

	d.click(d.rowPoint(2))
	d.click(d.rowPoint(2)) // double click within DoubleClickTime
	d.settle()
	if want := filepath.Join(root, "c"); d.u.lister().Path != want {
		t.Fatalf("double click: path %q, want %q", d.u.lister().Path, want)
	}
}

func TestMouseBackButton(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	d.u.lister().Navigate(filepath.Join(root, "sub"))
	d.settle()

	p := d.rowPoint(3)
	d.now += time.Second
	d.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonQuaternary, Position: p, Time: d.now},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p, Time: d.now},
	)
	d.frame()
	d.settle()
	if d.u.lister().Path != root {
		t.Fatalf("mouse back: path %q, want %q", d.u.lister().Path, root)
	}
}

func TestHeaderSortAndBreadcrumbClick(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t)
	d.u.Open(filepath.Join(root, "sub"))
	d.u.ws.ToggleDual() // full width: the breadcrumb shows all segments
	d.settle()

	// Size header: right after the Name column, vertically inside the header.
	headerY := markerHeight + float32(d.u.th.BarHeight) + 1 + (float32(d.u.th.RowHeight)+4)/2
	d.click(f32.Pt(float32(d.tv().list.ShownWidth(colName))+20, headerY))
	if d.u.lister().Sort.Key != colSize {
		t.Fatalf("header click: sort key %d, want %d", d.u.lister().Sort.Key, colSize)
	}

	// "This PC" has no segment of its own: the first one is the drive (unless
	// the path is too long for the bar and leading segments are hidden),
	// and a click on it navigates there. A copy: the next layout refills the
	// breadcrumb's slice.
	segs := slices.Clone(d.tv().crumb.Segments())
	if len(segs) == 0 || segs[0].Path == "" {
		t.Fatalf("segments %v: This PC must not be drawn", segs)
	}
	if d.tv().crumb.BackRect().Empty() && !app.SamePath(segs[0].Path, filepath.VolumeName(root)+`\`) {
		t.Fatalf("segments %v: the first one is not the drive", segs)
	}
	navW := float32(d.u.panes[0].nav.Width(layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}, d.u.th))
	r := segs[0].Rect
	d.click(f32.Pt(navW+float32(r.Min.X+r.Max.X)/2, markerHeight+float32(d.u.th.BarHeight)/2))
	d.settle()
	if !app.SamePath(d.u.lister().Path, segs[0].Path) {
		t.Fatalf("breadcrumb click: path %q, want %q", d.u.lister().Path, segs[0].Path)
	}

	// The location icon leads to This PC.
	d.u.lister().Navigate(segs[len(segs)-1].Path)
	d.settle()
	d.click(f32.Pt(navW+float32(d.u.th.Pad+d.u.th.IconSize)/2, markerHeight+float32(d.u.th.BarHeight)/2))
	d.settle()
	if d.u.lister().Path != "" {
		t.Fatalf("icon click: path %q, want This PC", d.u.lister().Path)
	}
	d.u.lister().Navigate(segs[0].Path)
	d.settle()

	// At This PC itself the label stays: the bar would be empty otherwise.
	d.u.lister().Navigate("")
	d.settle()
	if segs := d.tv().crumb.Segments(); len(segs) != 1 || segs[0].Path != "" {
		t.Fatalf("This PC segments %v", segs)
	}
}

// clickMods sends a click with modifiers (primary, or secondary if right).
func (d *uiDriver) clickMods(p f32.Point, mods key.Modifiers, right bool) {
	d.now += time.Second // never a double click
	b := pointer.ButtonPrimary
	if right {
		b = pointer.ButtonSecondary
	}
	d.router.Queue(
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p, Time: d.now},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: b, Position: p, Modifiers: mods, Time: d.now},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p, Modifiers: mods, Time: d.now},
	)
	d.frame()
}

func (d *uiDriver) key(name key.Name, mods key.Modifiers) {
	d.router.Queue(
		key.Event{Name: name, Modifiers: mods, State: key.Press},
		key.Event{Name: name, Modifiers: mods, State: key.Release},
	)
	d.frame()
}

// typeText inserts s at the current selection, like gioui.org/app does for
// typed characters (callbacks.EditorInsert), caret after the text.
func (d *uiDriver) typeText(s string) {
	r := d.router.EditorState().Selection.Range
	start := min(r.Start, r.End) + utf8.RuneCountInString(s)
	d.router.Queue(key.EditEvent{Range: r, Text: s}, key.SelectionEvent{Start: start, End: start})
	d.frame()
}

func newFileDriver(t *testing.T, names ...string) *uiDriver {
	root := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(root, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	return d
}

func TestMouseSelection(t *testing.T) {
	d := newFileDriver(t, "a", "b", "c", "d", "e")
	l := d.u.lister()
	sel := l.SelectedNames

	d.clickMods(d.rowPoint(1), 0, false)
	d.clickMods(d.rowPoint(3), key.ModShift, false)
	if got := sel(); !slices.Equal(got, []string{"b", "c", "d"}) {
		t.Fatalf("shift click: %v", got)
	}
	d.clickMods(d.rowPoint(2), key.ModShortcut, false)
	if got := sel(); !slices.Equal(got, []string{"b", "d"}) {
		t.Fatalf("ctrl click: %v", got)
	}
	d.clickMods(d.rowPoint(0), 0, true) // right click on unselected row
	if got := sel(); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("right click: %v", got)
	}
	if !d.u.menu.IsOpen() {
		t.Fatal("right click should open the context menu")
	}
	d.clickMods(d.rowPoint(20), 0, false) // closes the menu only
	if d.u.menu.IsOpen() || len(sel()) != 1 {
		t.Fatalf("click outside the menu: open %v, selection %v", d.u.menu.IsOpen(), sel())
	}
	d.clickMods(d.rowPoint(20), 0, false) // free area below the rows
	if got := sel(); len(got) != 0 {
		t.Fatalf("click on free area: %v", got)
	}
}

func TestKeyboardSelectionAndFilter(t *testing.T) {
	var names []string
	for i := range 12 {
		names = append(names, fmt.Sprintf("file%02d.txt", i))
	}
	names = append(names, "other.go", "main.go")
	d := newFileDriver(t, names...)
	l := d.u.lister()

	if !d.tv().listFocused {
		t.Fatal("list should have the focus after start")
	}
	d.key(key.NameDownArrow, 0) // cursor 0 → 1, selects file01
	d.key(key.NameDownArrow, key.ModShift)
	d.key(key.NameDownArrow, key.ModShift)
	if got := l.SelectedNames(); !slices.Equal(got, []string{"file01.txt", "file02.txt", "file03.txt"}) {
		t.Fatalf("shift+down: %v", got)
	}
	d.key("A", key.ModShortcut)
	if l.SelFiles != len(names) {
		t.Fatalf("ctrl+a: %d selected", l.SelFiles)
	}
	d.key(key.NameEscape, 0)
	if l.SelFiles != 0 {
		t.Fatal("esc should clear the selection")
	}

	d.typeText(".g")
	d.typeText("o")
	if got := viewNamesUI(d); !slices.Equal(got, []string{"main.go", "other.go"}) || l.Filter != ".go" {
		t.Fatalf("filter %q: %v", l.Filter, got)
	}
	d.key(key.NameDeleteBackward, 0) // ".g" still matches only .go files
	if l.Filter != ".g" || l.Path == "" {
		t.Fatalf("backspace edits the filter: %q", l.Filter)
	}
	d.key(key.NameEscape, 0)
	if l.Filter != "" || l.Len() != len(names) {
		t.Fatalf("esc clears the filter: %q, %d rows", l.Filter, l.Len())
	}

	// Pattern selection: Ctrl+Plus opens the bar prefilled with "*".
	d.key("+", key.ModShortcut)
	if !d.tv().pattern.Open {
		t.Fatal("pattern bar not open")
	}
	d.frame() // editor takes the focus; "*" is selected and gets replaced
	d.typeText("*.go")
	d.key(key.NameReturn, 0)
	d.settleFocus()
	if got := l.SelectedNames(); !slices.Equal(got, []string{"main.go", "other.go"}) {
		t.Fatalf("pattern select: %v (pattern bar open %v)", got, d.tv().pattern.Open)
	}
	if d.tv().pattern.Open || !d.tv().listFocused {
		t.Fatal("pattern bar should close and return the focus to the list")
	}
}

func viewNamesUI(d *uiDriver) []string {
	out := make([]string, d.u.lister().Len())
	for i := range out {
		out[i] = d.u.lister().Entry(i).Name
	}
	return out
}

// tv returns the UI state of the active tab.
func (d *uiDriver) tv() *tabView { return d.u.view(d.u.lister()) }

// busy reports whether any visible lister is still loading or sorting.
func (d *uiDriver) busy() bool {
	for i, p := range d.u.ws.Panes {
		if l := p.Lister(); d.u.ws.Visible(i) && (l.Loading || l.Sorting) {
			return true
		}
	}
	return false
}

// paneX returns an x position inside the left part of pane i (dual,
// side by side, default split).
func (d *uiDriver) paneX(i int) float32 { return 50 + float32(i)*510 }

func TestDualPanesFocusAndActivation(t *testing.T) {
	d := newFileDriver(t, "a", "b", "c")
	ws := d.u.ws
	if ws.Active != 0 || !d.tv().listFocused {
		t.Fatal("pane 0 should be active and focused at start")
	}
	d.key(key.NameTab, 0)
	d.settleFocus()
	if ws.Active != 1 || !d.tv().listFocused {
		t.Fatalf("tab: active %d focused %v", ws.Active, d.tv().listFocused)
	}
	d.key(key.NameDownArrow, 0)
	if ws.Panes[1].Lister().Cursor != 1 || ws.Panes[0].Lister().Cursor != 0 {
		t.Fatal("keys must go to the active pane")
	}

	// Click into pane 0 activates it.
	p := d.rowPoint(2)
	p.X = d.paneX(0)
	d.clickMods(p, 0, false)
	d.settleFocus()
	if ws.Active != 0 || ws.Panes[0].Lister().Cursor != 2 || !d.tv().listFocused {
		t.Fatalf("click: active %d cursor %d", ws.Active, ws.Panes[0].Lister().Cursor)
	}

	// Ctrl+Shift+S selects the names selected in the other pane.
	ws.Panes[1].Lister().Click(0, false, false)
	d.key("S", key.ModShortcut|key.ModShift)
	if got := ws.Panes[0].Lister().SelectedNames(); !slices.Equal(got, []string{"a", "c"}) {
		t.Fatalf("same as other: %v", got)
	}

	d.key(key.NameF9, 0)
	if ws.Dual {
		t.Fatal("F9 should switch to a single pane")
	}
	d.key(key.NameTab, 0)
	if ws.Active != 0 {
		t.Fatal("tab must not switch to a hidden pane")
	}
	d.key(key.NameF9, 0)
	d.key(key.NameF9, key.ModShortcut)
	if !ws.Dual || !ws.Horizontal {
		t.Fatal("F9 / Ctrl+F9")
	}
}

func TestSplitterDrag(t *testing.T) {
	d := newFileDriver(t, "a")
	ws := d.u.ws
	x := float32(d.u.split.BarPos()) + 2
	d.now += time.Second
	d.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, 300), Time: d.now},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x+200, 300), Time: d.now},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(x+200, 300), Time: d.now},
	)
	d.frame()
	if ws.Split < 0.65 || ws.Split > 0.75 {
		t.Fatalf("split %.2f after dragging 200 px of 996", ws.Split)
	}
}

// tabBarY is the vertical center of the tab bar (above the status bar).
func (d *uiDriver) tabBarY() float32 {
	th := d.u.th
	return 600 - float32(th.BarHeight) - (float32(th.RowHeight)+4)/2
}

func TestTabs(t *testing.T) {
	root := t.TempDir()
	for _, n := range []string{"alpha", "beta"} {
		if err := os.Mkdir(filepath.Join(root, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	ws := d.u.ws
	pane := ws.Panes[0]

	// Middle click on a folder opens it in a background tab.
	d.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonTertiary, Position: d.rowPoint(1), Time: d.now},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: d.rowPoint(1), Time: d.now},
	)
	d.frame()
	if len(pane.Tabs) != 2 || pane.Current != 0 || pane.Tabs[1].Path != filepath.Join(root, "beta") {
		t.Fatalf("middle click: tabs %d current %d", len(pane.Tabs), pane.Current)
	}

	// Click on the second tab selects it and loads it.
	r := d.u.panes[0].tabs.TabRect(1)
	d.clickMods(f32.Pt(float32(r.Min.X+10), d.tabBarY()), 0, false)
	d.settle()
	if pane.Current != 1 || d.u.lister().Path != filepath.Join(root, "beta") {
		t.Fatalf("tab click: current %d path %q", pane.Current, d.u.lister().Path)
	}

	d.key("T", key.ModShortcut)
	d.frame() // the new tab takes the focus
	d.key(key.NameTab, key.ModShortcut)
	d.frame()
	if len(pane.Tabs) != 3 || pane.Current != 0 {
		t.Fatalf("ctrl+t, ctrl+tab: tabs %d current %d", len(pane.Tabs), pane.Current)
	}
	d.key(key.NameTab, key.ModShortcut|key.ModShift)
	d.frame()
	if pane.Current != 2 {
		t.Fatalf("ctrl+shift+tab: current %d", pane.Current)
	}
	d.key("W", key.ModShortcut)
	if len(pane.Tabs) != 2 || len(d.u.views) > 3 {
		t.Fatalf("ctrl+w: tabs %d views %d", len(pane.Tabs), len(d.u.views))
	}
	// × of the current tab closes it.
	r = d.u.panes[0].tabs.CloseRect(pane.Current)
	d.clickMods(f32.Pt(float32(r.Min.X+r.Dx()/2), d.tabBarY()), 0, false)
	if len(pane.Tabs) != 1 {
		t.Fatalf("×: tabs %d", len(pane.Tabs))
	}
	d.u.ws.Panes[0].Tabs[0].Navigate(root)
	d.settle()
}

func TestTabLabel(t *testing.T) {
	// in → label with the drive, label without it.
	cases := map[string][2]string{"": {widget.RootLabel, widget.RootLabel}}
	if runtime.GOOS == "windows" {
		cases[`C:\`] = [2]string{"C:", "C:"}
		cases[`F:\Code\DuxNav`] = [2]string{"F: DuxNav", "DuxNav"}
		cases[`\\srv`] = [2]string{`\\srv`, `\\srv`}
		cases[`\\srv\share`] = [2]string{"share", "share"}
		cases[`\\srv\share\docs`] = [2]string{"share: docs", "docs"}
	}
	for in, want := range cases {
		for i, drive := range []bool{true, false} {
			if got := tabLabel(in, drive); got != want[i] {
				t.Errorf("tabLabel(%q, %v) = %q, want %q", in, drive, got, want[i])
			}
		}
	}
}

// settleFocus renders the frames a focus change needs: the request is
// executed in the next frame and the FocusEvent arrives one frame later.
func (d *uiDriver) settleFocus() {
	for range 3 {
		d.frame()
	}
}

func TestContextMenu(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "file.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	ws := d.u.ws
	m := &d.u.menu

	// Right click on the folder → "Open in new tab" by mouse.
	d.clickMods(d.rowPoint(0), 0, true)
	if !m.IsOpen() {
		t.Fatal("menu not open")
	}
	pos := m.Rect(0).Min
	if p := d.rowPoint(0); pos.X != int(p.X) || pos.Y != int(p.Y) {
		t.Fatalf("menu at %v, want at pointer %v", pos, p)
	}
	d.clickMods(widget.Center(m.ItemRect(0, 1)), 0, false) // "Open in new tab"
	if m.IsOpen() || len(ws.Panes[0].Tabs) != 2 || ws.Panes[0].Tabs[1].Path != filepath.Join(root, "dir") {
		t.Fatalf("open in new tab: open %v tabs %d", m.IsOpen(), len(ws.Panes[0].Tabs))
	}
	d.settleFocus()
	if !d.tv().listFocused {
		t.Fatal("the list should get the focus back after the menu")
	}

	// Shift+F10 on the file, keyboard navigation and mnemonic.
	d.key(key.NameDownArrow, 0) // cursor on file.txt
	d.key(key.NameF10, key.ModShift)
	d.frame() // menu takes the focus
	if !m.IsOpen() {
		t.Fatal("shift+f10: menu not open")
	}
	d.key(key.NameEscape, 0)
	if m.IsOpen() {
		t.Fatal("esc should close the menu")
	}
	d.settleFocus()

	// Free area: menus have no mnemonics, "H" neither toggles "Show hidden
	// files" nor closes the menu.
	d.clickMods(d.rowPoint(10), 0, true)
	d.frame()
	hidden := d.u.lister().ShowHidden
	d.key("H", 0)
	d.frame()
	if !m.IsOpen() || d.u.lister().ShowHidden != hidden {
		t.Fatalf("letter in menu: open %v showHidden %v", m.IsOpen(), d.u.lister().ShowHidden)
	}
	d.key(key.NameEscape, 0)
}

func TestHistoryMenu(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	l := d.u.lister()
	l.Navigate(filepath.Join(root, "a"))
	d.settle()
	l.Navigate(sub)
	d.settle()

	back := f32.Pt(float32(d.u.th.BarHeight)/2, markerHeight+float32(d.u.th.BarHeight)/2)
	d.clickMods(back, 0, true)
	if !d.u.menu.IsOpen() {
		t.Fatal("right click on back should open the history")
	}
	d.clickMods(widget.Center(d.u.menu.ItemRect(0, 1)), 0, false) // root
	d.settle()
	if l.Path != root {
		t.Fatalf("history jump: %q", l.Path)
	}
}

// A right click on a menu item must not run it; the menu stays open.
func TestMenuIgnoresRightClick(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	l := d.u.lister()
	l.Navigate(filepath.Join(root, "a"))
	d.settle()
	l.Navigate(sub)
	d.settle()

	back := f32.Pt(float32(d.u.th.BarHeight)/2, markerHeight+float32(d.u.th.BarHeight)/2)
	d.clickMods(back, 0, true)
	if !d.u.menu.IsOpen() {
		t.Fatal("right click on back should open the history")
	}
	d.clickMods(widget.Center(d.u.menu.ItemRect(0, 1)), 0, true) // root, right button
	d.settle()
	if !d.u.menu.IsOpen() || l.Path != sub {
		t.Fatalf("right click chose an item: open=%v path=%q", d.u.menu.IsOpen(), l.Path)
	}
	d.clickMods(widget.Center(d.u.menu.ItemRect(0, 1)), 0, false) // left button still works
	d.settle()
	if l.Path != root {
		t.Fatalf("left click after right click: %q", l.Path)
	}
}

func TestTabDrag(t *testing.T) {
	d := newFileDriver(t, "a")
	ws := d.u.ws
	pane := ws.Panes[0]
	first := pane.Tabs[0]
	ws.AddTab(0, first.Path, -1, false)
	ws.AddTab(0, first.Path, -1, false)
	d.settle()
	bar := &d.u.pane(0).pv.tabs
	r0, r2 := bar.TabRect(0), bar.TabRect(2)
	y := d.tabBarY()
	at := func(x int) f32.Point { return f32.Pt(float32(x), y) }

	// Drag the first tab to the last place; it stays the current tab.
	d.now += time.Second
	d.router.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(r0.Min.X + 10), Time: d.now},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(r0.Max.X + 5), Time: d.now},
	)
	d.frame()
	if pane.Index(first) != 0 {
		t.Fatal("touching the neighbour must not move the tab yet")
	}
	for _, x := range []int{(bar.TabRect(1).Min.X + bar.TabRect(1).Max.X) / 2, r2.Max.X - 5} {
		d.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: at(x + 1), Time: d.now})
		d.frame()
	}
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: at(r2.Max.X - 5), Time: d.now})
	d.frame()
	if pane.Index(first) != 2 || pane.Lister() != first {
		t.Fatalf("dragged tab at %d, current %d", pane.Index(first), pane.Current)
	}
}

func TestShowSystemSwitch(t *testing.T) {
	d := newFileDriver(t, "a")
	d.settleFocus()
	l := d.u.lister()
	if !l.ShowHidden || l.ShowSystem {
		t.Fatal("hidden files start on, system files off")
	}
	d.key("H", key.ModShortcut)
	if l.ShowHidden || l.ShowSystem {
		t.Fatalf("Ctrl+H: hidden %v system %v", l.ShowHidden, l.ShowSystem)
	}
	d.key("H", key.ModShortcut|key.ModShift)
	if l.ShowHidden || !l.ShowSystem {
		t.Fatalf("Ctrl+Shift+H: hidden %v system %v", l.ShowHidden, l.ShowSystem)
	}
	var b menuBuilder
	d.u.tabSettings(&b, cmdTarget{p: d.u.pane(0)})
	var got []string
	for _, it := range b.items {
		if it.Label == "Show hidden files" || it.Label == "Show system files" {
			got = append(got, fmt.Sprintf("%s=%v", it.Label, it.Checked))
		}
	}
	if !slices.Equal(got, []string{"Show hidden files=false", "Show system files=true"}) {
		t.Fatalf("menu %v", got)
	}
}

func TestRowRightClickOption(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt")
	d.settleFocus()
	l := d.u.lister()
	outside := func(i int) f32.Point { // right of the name column, inside the row
		p := d.rowPoint(i)
		p.X = float32(d.tv().list.Columns[colName].Width) + 20
		return p
	}
	hasOpen := func() bool { return slices.Contains(menuLabels(d.u.menu.Menu(0)), "Open") }

	// Default: a right click anywhere in the row is on the entry.
	d.clickMods(outside(0), 0, true)
	d.frame()
	if d.u.menu.Menu(0) == nil || !hasOpen() {
		t.Fatal("default: no entry menu")
	}
	d.key(key.NameEscape, 0)

	// "name": outside the name it is the free area; the selection is cleared.
	d.u.settings.Lister.RowRightClick = app.RightClickName
	l.Click(1, false, false)
	d.clickMods(outside(0), 0, true)
	d.frame()
	if d.u.menu.Menu(0) == nil || hasOpen() {
		t.Fatal("name: expected the folder menu")
	}
	if len(l.SelectedNames()) != 0 {
		t.Fatalf("selection %v", l.SelectedNames())
	}
	d.key(key.NameEscape, 0)

	// On the name it is still the entry.
	d.clickMods(d.rowPoint(0), 0, true)
	d.frame()
	if d.u.menu.Menu(0) == nil || !hasOpen() {
		t.Fatal("name: no entry menu on the name")
	}
}

// tabs.showDrive=false leaves the drive out of the tab names from the next
// frame on; cycling true,false brings it back.
func TestTabLabelSetting(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("drive letters")
	}
	d := toolbarDriver(t, "")
	t.Cleanup(d.u.settingsSaver.wait)
	l := d.u.ws.Panes[0].Lister()
	label := func() string { return d.u.tabItem(d.gtx(), l).Label }
	base := filepath.Base(l.Path)
	if want := filepath.VolumeName(l.Path) + " " + base; label() != want {
		t.Fatalf("default: %q, want %q", label(), want)
	}
	d.run("Settings tabs.showDrive=false")
	if label() != base || d.u.settings.Tabs.DriveInLabel() {
		t.Fatalf("off: %q, want %q", label(), base)
	}
	d.run("Settings tabs.showDrive=true,false") // cycles
	if want := filepath.VolumeName(l.Path) + " " + base; label() != want {
		t.Fatalf("cycled: %q, want %q", label(), want)
	}
}

// TestDriverWaitsForSavers: when a test ends, nothing is still being saved
// into its configuration folder, which goes right after (a slow CI runner
// failed to remove it).
func TestDriverWaitsForSavers(t *testing.T) {
	// A slow disk, as on the runner: the save outlasts the test.
	old := configSave
	configSave = func(file string, v any) error {
		time.Sleep(200 * time.Millisecond)
		return old(file, v)
	}
	t.Cleanup(func() { configSave = old })
	var u *Window
	t.Run("save", func(t *testing.T) {
		// Registered before the driver: runs after its cleanups, before
		// the configuration folder goes.
		t.Cleanup(func() {
			u.settingsSaver.mu.Lock()
			busy := u.settingsSaver.busy
			u.settingsSaver.mu.Unlock()
			if busy {
				t.Error("settings.json still being saved when the test ends")
			}
		})
		// As in TestUpdateNotice, which failed on the runner.
		d := toolbarDriver(t, "", "a.txt")
		u = d.u
		u.upd.found.Tag = testNewer // × saves update.dismissed in the background
		u.dismissUpdate()
		u.settingsSaver.mu.Lock()
		busy := u.settingsSaver.busy
		u.settingsSaver.mu.Unlock()
		if !busy {
			t.Fatal("× started no save")
		}
	})
}
