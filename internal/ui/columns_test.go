package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// arrowAt returns the column with the first sort mark, or -1.
func arrowAt(l *widget.ColumnList) int {
	if len(l.Sorts) == 0 {
		return -1
	}
	return l.Sorts[0].Col
}

func colIDs(cs []widget.Column) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.ID)
	}
	return out
}

// headerPoint is a window position in the header of column j of the
// first pane.
func (d *uiDriver) headerPoint(j int) f32.Point {
	x := float32(0)
	list := d.tv().list
	for k := range j {
		x += float32(list.ShownWidth(k))
	}
	y := markerHeight + float32(d.u.th.BarHeight) + 1 + (float32(d.u.th.RowHeight)+4)/2
	return f32.Pt(x+float32(list.ShownWidth(j))/2, y)
}

// headerMenu right-clicks the header of column j and clicks the menu item
// labelled label.
func (d *uiDriver) headerMenu(j int, label string) {
	d.t.Helper()
	d.clickMods(d.headerPoint(j), 0, true)
	d.frame()
	m := &d.u.menu
	if !m.IsOpen() {
		d.t.Fatal("no header menu")
	}
	for k, it := range m.Menu(0).Items {
		if it.Label == label {
			d.clickMods(widget.Center(m.ItemRect(0, k)), 0, false)
			d.frame()
			return
		}
	}
	d.t.Fatalf("no item %q in %+v", label, m.Menu(0).Items)
}

func TestColumnChoice(t *testing.T) {
	d := newFileDriver(t, "b.txt", "a.zip")
	d.frame()
	list := d.tv().list
	l := d.u.lister()
	if got := colIDs(list.Columns); !slices.Equal(got, []string{idName, idSize, idType, idModified, idAttr}) {
		t.Fatalf("default columns %v", got)
	}

	// The menu: a check per column, Name always on and disabled.
	d.clickMods(d.headerPoint(1), 0, true)
	d.frame()
	items := d.u.menu.Menu(0).Items
	// Without the columns of the recycle bin.
	if len(items) != len(columnIDsIn(app.KindNone))+6 || !items[0].Checked || !items[0].Disabled || items[4].Checked || !items[3].Checked {
		t.Fatalf("menu %+v", items)
	}
	d.key(key.NameEscape, 0)
	d.frame()
	if d.u.menu.IsOpen() || len(list.Columns) != 5 {
		t.Fatalf("after Esc: open %v, %v", d.u.menu.IsOpen(), colIDs(list.Columns))
	}

	// Created goes behind Modified, Extension behind it; cells are filled.
	d.headerMenu(1, "Created")
	d.headerMenu(1, "Extension")
	if got := colIDs(list.Columns); !slices.Equal(got, []string{idName, idSize, idType, idModified, idCreated, idExt, idAttr}) {
		t.Fatalf("after showing: %v", got)
	}
	i := l.IndexOf("a.zip")
	if c := d.u.cell(l, list.Columns, i, 5); c.Text != "zip" {
		t.Fatalf("extension cell %q", c.Text)
	}
	if c := d.u.cell(l, list.Columns, i, 4); c.Text == "" {
		t.Fatal("created cell empty")
	}

	// Hide Size.
	d.headerMenu(1, "Size")
	if columnIndex(list.Columns, idSize) >= 0 {
		t.Fatalf("size still shown: %v", colIDs(list.Columns))
	}

	// A click on the Extension header sorts by it; the arrow is there.
	for k := range list.Columns[:4] { // make Extension visible in the pane
		list.Columns[k].Width = 60
	}
	d.frame()
	ext := columnIndex(list.Columns, idExt)
	d.click(d.headerPoint(ext))
	d.frame()
	if l.Sort.Key != app.ByExt || arrowAt(list) != ext {
		t.Fatalf("sort %v, arrow at %d, want %d", l.Sort.Key, arrowAt(list), ext)
	}
	// Hiding the sort column keeps the order, without an arrow.
	d.headerMenu(1, "Extension")
	if l.Sort.Key != app.ByExt || arrowAt(list) != -1 {
		t.Fatalf("after hiding: sort %v, arrow %d", l.Sort.Key, arrowAt(list))
	}

	// A new tab takes the columns of its tab.
	want := colIDs(list.Columns)
	d.u.addTab(0, l.Path, 0, false, l)
	nl := d.u.ws.Panes[0].Tabs[1]
	if got := colIDs(d.u.view(nl).list.Columns); !slices.Equal(got, want) {
		t.Fatalf("new tab %v, want %v", got, want)
	}

	// Reset.
	d.headerMenu(0, "Reset columns")
	if got := colIDs(list.Columns); !slices.Equal(got, []string{idName, idSize, idType, idModified, idAttr}) {
		t.Fatalf("after reset %v", got)
	}
}

func TestColumnSession(t *testing.T) {
	// By ID, with widths; unknown IDs dropped, Name first.
	cs := tabColumns(TabState{Cols: []ColState{{ID: idCreated, Width: 111}, {ID: "bogus", Width: 50}, {ID: idName, Width: 222}}})
	if got := colIDs(cs); !slices.Equal(got, []string{idName, idCreated}) || cs[0].Width != 222 || cs[1].Width != 111 {
		t.Fatalf("cols %v %+v", got, cs)
	}
	// An older session: widths by position.
	var ts TabState
	if err := json.Unmarshal([]byte(`{"path":"x","sort":"name","showHidden":false,"columns":[300,80,100,120,70]}`), &ts); err != nil {
		t.Fatal(err)
	}
	cs = tabColumns(ts)
	if got := colIDs(cs); !slices.Equal(got, []string{idName, idSize, idType, idModified, idAttr}) || cs[0].Width != 300 || cs[4].Width != 70 {
		t.Fatalf("legacy %v %+v", got, cs)
	}
	if got := colIDs(tabColumns(TabState{})); len(got) != 5 {
		t.Fatalf("empty %v", got)
	}

	// Snapshot and restore keep the columns of a tab.
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "f"), nil, 0o644)
	d := newDriver(t)
	d.u.Open(root)
	d.settle()
	list := d.tv().list
	list.Columns = setColumnShown(list.Columns, idCreated, true)
	list.Columns[0].Width = 250
	s := d.u.Snapshot()
	d2 := newDriver(t)
	d2.u.Restore(s)
	d2.settle()
	got := d2.tv().list.Columns
	if !slices.Equal(colIDs(got), colIDs(list.Columns)) || got[0].Width != 250 {
		t.Fatalf("restored %v", colIDs(got))
	}
}

// headerDrag presses on the header at x[0] (window coordinates), moves the
// pointer through the other x and releases it at the last one.
func (d *uiDriver) headerDrag(release bool, xs ...float32) {
	d.now += time.Second // never a double click
	y := d.headerPoint(0).Y
	b := pointer.ButtonPrimary
	evs := []pointer.Event{
		{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(xs[0], y), Time: d.now},
		{Kind: pointer.Press, Source: pointer.Mouse, Buttons: b, Position: f32.Pt(xs[0], y), Time: d.now},
	}
	for _, x := range xs[1:] {
		evs = append(evs, pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: b, Position: f32.Pt(x, y), Time: d.now})
	}
	if release {
		evs = append(evs, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(xs[len(xs)-1], y), Time: d.now})
	}
	for _, e := range evs {
		d.router.Queue(e)
	}
	d.frame()
}

func TestColumnReorder(t *testing.T) {
	d := newFileDriver(t, "b.txt", "a.zip")
	d.frame()
	list := d.tv().list
	l := d.u.lister()
	list.Columns[0].Width = 200
	for k := range list.Columns[1:] {
		list.Columns[k+1].Width = 60
	}
	d.frame()
	ids := func(want ...string) {
		t.Helper()
		if got := colIDs(list.Columns); !slices.Equal(got, want) {
			t.Fatalf("columns %v, want %v", got, want)
		}
	}
	left := func(j int) float32 { return d.headerPoint(j).X - float32(list.ShownWidth(j))/2 }

	// Type in front of Size; widths and cells go along, the order stays.
	list.Columns[2].Width = 70
	d.frame()
	d.headerDrag(true, d.headerPoint(2).X, left(1)+20, left(1)+5)
	ids(idName, idType, idSize, idModified, idAttr)
	if list.Columns[1].Width != 70 || l.Sort.Key != app.ByName {
		t.Fatalf("width %v, sort %v", list.Columns[1].Width, l.Sort.Key)
	}
	i := l.IndexOf("a.zip")
	if c := d.u.cell(l, list.Columns, i, 2); c.Text == "" || c.Text != d.u.cell(l, []widget.Column{list.Columns[2]}, i, 0).Text {
		t.Fatalf("size cell %q", c.Text)
	}

	// A move within the slop is a click and sorts.
	p := d.headerPoint(2).X
	d.headerDrag(true, p, p+2)
	if l.Sort.Key != app.BySize || arrowAt(list) != 2 {
		t.Fatalf("slop click: sort %v at %d", l.Sort.Key, arrowAt(list))
	}
	desc := l.Sort.Desc

	// The sort column moves to the end; the arrow goes along, no sorting.
	d.headerDrag(true, d.headerPoint(2).X, 300, 480)
	ids(idName, idType, idModified, idAttr, idSize)
	if l.Sort.Key != app.BySize || l.Sort.Desc != desc || arrowAt(list) != 4 {
		t.Fatalf("after move: sort %v desc %v at %d", l.Sort.Key, l.Sort.Desc, arrowAt(list))
	}

	// Name cannot be dragged; nothing goes in front of it.
	d.headerDrag(true, d.headerPoint(0).X, 300, 400)
	ids(idName, idType, idModified, idAttr, idSize)
	d.headerDrag(true, d.headerPoint(3).X, 100, 2)
	ids(idName, idAttr, idType, idModified, idSize)

	// Back to where it was: no change.
	p = d.headerPoint(2).X
	d.headerDrag(true, p, p+25, p)
	ids(idName, idAttr, idType, idModified, idSize)

	// A shown column goes behind its predecessor in the standard order.
	d.headerMenu(1, "Created")
	ids(idName, idAttr, idType, idModified, idCreated, idSize)

	// The session keeps the order.
	var got []string
	for _, c := range d.u.Snapshot().Panes[0].Tabs[0].Cols {
		got = append(got, c.ID)
	}
	if !slices.Equal(got, colIDs(list.Columns)) {
		t.Fatalf("session %v", got)
	}

	// Reset restores the standard order.
	d.headerMenu(0, "Reset columns")
	ids(idName, idSize, idType, idModified, idAttr)
}

func TestColumnReorderScroll(t *testing.T) {
	d := newFileDriver(t, "a")
	d.frame()
	list := d.tv().list
	pv := d.u.panes[0]
	lr := pv.listRect.Add(d.u.paneOrigin[0])
	if list.ScrollX() != 0 || list.ViewWidth() >= 790 {
		t.Skipf("columns fit: view %d", list.ViewWidth())
	}
	right := float32(lr.Max.X + 40) // beyond the edge: faster
	d.headerDrag(false, d.headerPoint(1).X, 300, right)
	end := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(end) {
		d.frame()
		time.Sleep(10 * time.Millisecond)
	}
	if list.ScrollX() == 0 {
		t.Fatal("no sideways scroll at the right edge")
	}
	d.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(right, d.headerPoint(0).Y), Time: d.now})
	d.frame()
	if columnIndex(list.Columns, idSize) < 2 {
		t.Fatalf("not moved: %v", colIDs(list.Columns))
	}
}

// headerClick clicks the header of column j with mods.
func (d *uiDriver) headerClick(j int, mods key.Modifiers) {
	d.now += time.Second // never a double click
	p := d.headerPoint(j)
	for _, e := range []pointer.Event{
		{Kind: pointer.Move, Source: pointer.Mouse, Position: p, Time: d.now},
		{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Modifiers: mods, Time: d.now},
		{Kind: pointer.Release, Source: pointer.Mouse, Position: p, Modifiers: mods, Time: d.now},
	} {
		d.router.Queue(e)
	}
	d.frame()
	d.settle()
}

func TestSortLevelsUI(t *testing.T) {
	d := newFileDriver(t, "b.txt", "a.zip", "c.zip")
	d.frame()
	list := d.tv().list
	l := d.u.lister()
	for k := range list.Columns {
		list.Columns[k].Width = 80
	}
	d.frame()
	marks := func(want ...widget.SortMark) {
		t.Helper()
		d.frame()
		if !slices.Equal(list.Sorts, want) {
			t.Fatalf("marks %+v, want %+v", list.Sorts, want)
		}
	}
	names := func() []string {
		var out []string
		for i := range l.Len() {
			out = append(out, l.Entry(i).Name)
		}
		return out
	}
	marks(widget.SortMark{Col: 0})

	// Type, then Shift+Name descending.
	d.headerClick(2, 0)
	d.headerClick(0, key.ModShift)
	d.headerClick(0, key.ModShift)
	if got := l.Sort.Levels(); !slices.Equal(got, []app.SortLevel{{Key: app.ByType}, {Key: app.ByName, Desc: true}}) {
		t.Fatalf("levels %v", got)
	}
	marks(widget.SortMark{Col: 2, Level: 1}, widget.SortMark{Col: 0, Desc: true, Level: 2})
	if got := names(); !slices.Equal(got, []string{"b.txt", "c.zip", "a.zip"}) {
		t.Fatalf("order %v", got)
	}

	// The marks follow a moved column; a hidden level keeps sorting.
	d.headerDrag(true, d.headerPoint(2).X, d.headerPoint(1).X-30, d.headerPoint(1).X-35)
	marks(widget.SortMark{Col: 1, Level: 1}, widget.SortMark{Col: 0, Desc: true, Level: 2})
	d.headerMenu(0, "Type")
	marks(widget.SortMark{Col: 0, Desc: true, Level: 2})
	if l.Sort.Key != app.ByType {
		t.Fatalf("hidden level dropped: %v", l.Sort.Levels())
	}

	// The session keeps the levels.
	s := d.u.Snapshot()
	if ts := s.Panes[0].Tabs[0]; ts.Sort != "type" || !slices.Equal(ts.Then, []SortState{{Sort: "name", Desc: true}}) {
		t.Fatalf("session %+v", ts)
	}
	if got := tabSort(TabState{Sort: "size", Then: []SortState{{Sort: "bogus"}, {Sort: "ext", Desc: true}}}); !slices.Equal(got.Levels(), []app.SortLevel{{Key: app.BySize}, {Key: app.ByExt, Desc: true}}) {
		t.Fatalf("tabSort %v", got.Levels())
	}

	// A plain click sorts by one column again.
	d.headerClick(1, 0)
	if !l.Sort.Single() || l.Sort.Key != app.BySize {
		t.Fatalf("after click: %v", l.Sort.Levels())
	}
	marks(widget.SortMark{Col: 1})
}
