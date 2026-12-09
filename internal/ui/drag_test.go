package ui

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/platform/dnd"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// dragRequest is a drag the window asked the platform for.
type dragRequest struct {
	paths   []string
	allowed dnd.Effect
	right   bool
}

// recordDrags makes the window record its drags instead of starting them.
func (d *uiDriver) recordDrags() *[]dragRequest {
	var got []dragRequest
	d.u.drop.drag = func(paths []string, allowed dnd.Effect, right bool) {
		got = append(got, dragRequest{paths, allowed, right})
	}
	return &got
}

// pressMove presses a button at p, moves the pointer by dy and, if release,
// lets go.
func (d *uiDriver) pressMove(p f32.Point, dy float32, right, release bool, mods key.Modifiers) {
	d.now += time.Second // never a double click
	b := pointer.ButtonPrimary
	if right {
		b = pointer.ButtonSecondary
	}
	q := f32.Pt(p.X, p.Y+dy)
	evs := []any{
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: p, Time: d.now},
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: b, Position: p, Modifiers: mods, Time: d.now},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: b, Position: q, Modifiers: mods, Time: d.now}, // a drag
	}
	if release {
		evs = append(evs, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: q, Modifiers: mods, Time: d.now})
	}
	for _, e := range evs {
		d.router.Queue(e.(pointer.Event))
	}
	d.frame()
}

func TestDragRows(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt", "c.txt")
	d.frame()
	l := d.u.lister()
	got := d.recordDrags()
	a, b := l.IndexOf("a.txt"), l.IndexOf("b.txt")

	// Below the threshold: a click, no drag.
	d.pressMove(d.rowPoint(a), 2, false, true, 0)
	if len(*got) != 0 || !l.IsSelected(a) {
		t.Fatalf("small move: drags %v, a selected %v", *got, l.IsSelected(a))
	}

	// Select a and b; a plain press on b keeps both until the release.
	d.clickMods(d.rowPoint(b), key.ModShortcut, false)
	if !l.IsSelected(a) || !l.IsSelected(b) {
		t.Fatal("ctrl+click did not add b")
	}
	d.pressMove(d.rowPoint(b), 0, false, false, 0)
	if !l.IsSelected(a) || !l.IsSelected(b) {
		t.Fatal("a press on a selected row dropped the selection")
	}
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: d.rowPoint(b), Time: d.now})
	d.frame()
	if l.IsSelected(a) || !l.IsSelected(b) {
		t.Fatal("the release did not select b alone")
	}

	// Drag a multiple selection: all of it, and it stays selected.
	d.clickMods(d.rowPoint(a), key.ModShortcut, false)
	d.pressMove(d.rowPoint(b), 10, false, true, 0)
	want := []string{l.Join("a.txt"), l.Join("b.txt")}
	if len(*got) != 1 || (*got)[0].right || !slices.Equal(sorted((*got)[0].paths), want) {
		t.Fatalf("drag %+v, want %v", *got, want)
	}
	if !l.IsSelected(a) || !l.IsSelected(b) {
		t.Fatal("the drag dropped the selection")
	}
}

func sorted(s []string) []string {
	s = slices.Clone(s)
	slices.Sort(s)
	return s
}

func TestDragRightAndMenu(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt")
	d.frame()
	l := d.u.lister()
	got := d.recordDrags()
	a, b := l.IndexOf("a.txt"), l.IndexOf("b.txt")
	l.Click(a, false, false)
	d.frame()

	// A right drag from an unselected row selects it alone; no menu.
	d.pressMove(d.rowPoint(b), 10, true, true, 0)
	if len(*got) != 1 || !(*got)[0].right || !slices.Equal((*got)[0].paths, []string{l.Join("b.txt")}) {
		t.Fatalf("right drag %+v", *got)
	}
	if l.IsSelected(a) || !l.IsSelected(b) || d.u.menu.IsOpen() {
		t.Fatalf("after the right drag: a %v b %v menu %v", l.IsSelected(a), l.IsSelected(b), d.u.menu.IsOpen())
	}

	// A right click opens the menu at the release, not at the press.
	d.pressMove(d.rowPoint(a), 0, true, false, 0)
	if d.u.menu.IsOpen() {
		t.Fatal("menu open at the press")
	}
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: d.rowPoint(a), Time: d.now})
	d.frame()
	if !d.u.menu.IsOpen() || !l.IsSelected(a) {
		t.Fatalf("menu %v, a selected %v", d.u.menu.IsOpen(), l.IsSelected(a))
	}
	d.key(key.NameEscape, 0)

	// The free area starts no drag.
	d.pressMove(d.rowPoint(10), 20, false, true, 0)
	if len(*got) != 1 {
		t.Fatalf("drag from the free area: %+v", *got)
	}
}

func TestDragTree(t *testing.T) {
	d, root := newTreeDriver(t, "a", "b")
	u := d.u
	m := u.tree.model
	u.favorites.Add(filepath.Join(root, "a"))
	u.favorites.Add(filepath.Join(root, "b"))
	d.frame()
	got := d.recordDrags()
	all := dnd.Copy | dnd.Move | dnd.Link

	// A favorite is dragged as its folder; the favorites keep their order.
	d.pressMove(d.treePoint(2, 100), 10, false, true, 0)
	want := dragRequest{[]string{filepath.Join(root, "b")}, all, false}
	if len(*got) != 1 || !sameDrag((*got)[0], want) {
		t.Fatalf("favorite drag %+v, want %+v", *got, want)
	}
	if it := u.favorites.Items; it[0].Name != "a" || it[1].Name != "b" {
		t.Fatalf("favorites moved: %v", it)
	}

	// A group header is not dragged.
	d.pressMove(d.treePoint(0, 100), 10, false, true, 0)
	if len(*got) != 1 {
		t.Fatalf("group drag %+v", *got)
	}

	// A drive only links.
	drive := -1
	for i := range m.Len() {
		if m.Node(i).Kind == app.NodeDrive {
			drive = i
			break
		}
	}
	if drive < 0 {
		t.Fatal("no drive in the tree")
	}
	d.pressMove(d.treePoint(drive, 100), 10, false, true, 0)
	if len(*got) != 2 || (*got)[1].allowed != dnd.Link || !slices.Equal((*got)[1].paths, []string{m.Node(drive).Path}) {
		t.Fatalf("drive drag %+v", *got)
	}

	// A right click opens the menu at the release; a right drag opens none.
	p := d.treePoint(1, 100)
	d.pressMove(p, 0, true, false, 0)
	if u.menu.IsOpen() {
		t.Fatal("menu open at the press")
	}
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: p, Time: d.now})
	d.frame()
	if !u.menu.IsOpen() {
		t.Fatal("no menu at the release")
	}
	d.key(key.NameEscape, 0)
	d.pressMove(d.treePoint(1, 100), 10, true, true, 0)
	want = dragRequest{[]string{filepath.Join(root, "a")}, all, true}
	if len(*got) != 3 || !sameDrag((*got)[2], want) || u.menu.IsOpen() {
		t.Fatalf("right drag %+v, menu %v", *got, u.menu.IsOpen())
	}
}

func TestDragCrumb(t *testing.T) {
	d, root, _ := dropDriver(t)
	sub := filepath.Join(root, "sub")
	d.u.lister().Navigate(sub)
	d.settle()
	d.frame()
	got := d.recordDrags()
	pv := d.u.panes[0]
	at := func(s widget.CrumbSegment) f32.Point { return widget.Center(s.Rect.Add(pv.crumbRect.Min)) }
	segs := d.tv().crumb.Segments()
	if len(segs) < 3 || segs[len(segs)-1].Path != sub {
		t.Fatalf("segments %+v", segs)
	}
	all := dnd.Copy | dnd.Move | dnd.Link

	// The current folder, left and right.
	d.pressMove(at(segs[len(segs)-1]), 10, false, true, 0)
	d.pressMove(at(segs[len(segs)-1]), 10, true, true, 0)
	if len(*got) != 2 || !sameDrag((*got)[0], dragRequest{[]string{sub}, all, false}) ||
		!sameDrag((*got)[1], dragRequest{[]string{sub}, all, true}) {
		t.Fatalf("drags %+v", *got)
	}
	if !app.SamePath(d.u.lister().Path, sub) {
		t.Fatalf("a drag navigated to %q", d.u.lister().Path)
	}

	// This PC is not dragged; a drive only links.
	for _, s := range segs {
		n := len(*got)
		d.pressMove(at(s), 10, false, true, 0)
		switch {
		case s.Path == "" || s.Path == app.ThisPC:
			if len(*got) != n {
				t.Errorf("This PC dragged: %+v", (*got)[n:])
			}
		case isRoot(s.Path):
			if len(*got) != n+1 || (*got)[n].allowed != dnd.Link {
				t.Errorf("drive %q: %+v", s.Path, (*got)[n:])
			}
		}
	}

	// A click without moving still navigates.
	d.pressMove(at(segs[len(segs)-2]), 0, false, true, 0)
	d.settle()
	d.frame()
	if !app.SamePath(d.u.lister().Path, root) {
		t.Fatalf("click went to %q", d.u.lister().Path)
	}
}

func sameDrag(a, b dragRequest) bool {
	return a.allowed == b.allowed && a.right == b.right && slices.Equal(a.paths, b.paths)
}

func TestDragEffects(t *testing.T) {
	all := dnd.Copy | dnd.Move | dnd.Link
	for path, want := range map[string]dnd.Effect{
		"":                  dnd.None,
		`C:\`:               dnd.Link,
		`C:`:                dnd.Link,
		`\\srv`:             dnd.Link,
		`\\srv\share`:       dnd.Link,
		`\\srv\share\`:      dnd.Link,
		`\\srv\share\x`:     all,
		`C:\Users`:          all,
		`C:\Users\me\Docs\`: all,
	} {
		if got := dragEffects(path); got != want {
			t.Errorf("dragEffects(%q) = %v, want %v", path, got, want)
		}
	}
}
