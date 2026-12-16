package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// TestColumnFill: Name fills the list width by default; Column FILL= and
// the header menu choose another column or none; hiding the fill column
// gives it back to Name, as does Reset columns. Column FIT=all fits all
// columns.
func TestColumnFill(t *testing.T) {
	d := newFileDriver(t, "b.txt", "a.zip")
	d.u.ws.ToggleDual() // one pane, room to spare
	d.wider = 800
	d.settle()
	list := d.tv().list
	fill := func(want string) {
		t.Helper()
		d.frame()
		if got := fillOf(list.Columns); got != want {
			t.Fatalf("fill column %q, want %q", got, want)
		}
		if j := columnIndex(list.Columns, want); j >= 0 && list.ShownWidth(j) <= list.Columns[j].Width {
			t.Fatalf("%s shows %v, own width %v: does not fill", want, list.ShownWidth(j), list.Columns[j].Width)
		}
	}
	fill(idName)

	d.run("Column FILL=size")
	fill(idSize)
	if list.ShownWidth(0) != list.Columns[0].Width {
		t.Fatalf("name shows %v, own width %v", list.ShownWidth(0), list.Columns[0].Width)
	}
	if err := d.u.runCommandOn(d.gtx(), d.u.toolbarTarget(), "Column FILL=size", nil); err == nil {
		t.Fatal("FILL of the fill column is not disabled")
	}

	// The menu of the Size header: Fill width is checked and so turns it
	// off; for Type it makes Type fill.
	d.clickMods(d.headerPoint(1), 0, true)
	d.frame()
	items := d.u.menu.Menu(0).Items
	k := slices.IndexFunc(items, func(it widget.MenuItem) bool { return it.Label == "Fill width" })
	if k < 0 || !items[k].Checked {
		t.Fatalf("menu %+v", items)
	}
	d.u.menu.Close()
	d.frame()
	d.headerMenu(1, "Fill width")
	fill("")
	d.headerMenu(2, "Fill width")
	fill(idType)

	// Hiding the fill column: Name fills.
	d.run("Column HIDE=type")
	fill(idName)

	// FIT=ALL: all columns fit; with room to spare no scrollbar.
	for j := range list.Columns {
		list.Columns[j].Width = 700
	}
	d.frame()
	if list.HBar().Empty() {
		t.Fatal("no scrollbar with wide columns")
	}
	// The values are all and none; ALL and NONE (any case) still work.
	if c := d.u.completeCmd("Column FIT=al", len("Column FIT=al")); len(c.Items) != 1 || strings.TrimSpace(c.Items[0].Text) != "all" {
		t.Fatalf("FIT=al completes to %+v", c.Items)
	}
	if c := d.u.completeCmd("Column FILL=no", len("Column FILL=no")); len(c.Items) != 1 || strings.TrimSpace(c.Items[0].Text) != "none" {
		t.Fatalf("FILL=no completes to %+v", c.Items)
	}
	d.run("Column FIT=all")
	d.frame()
	for _, c := range list.Columns {
		if c.Width >= 700 {
			t.Fatalf("FIT=all: %s keeps %v", c.ID, c.Width)
		}
	}
	if !list.HBar().Empty() {
		t.Fatal("scrollbar after FIT=all")
	}

	d.run("Column FILL=NONE")
	fill("")
	d.run("Column FILL=name")
	fill(idName)
	d.run("Column FILL=none")
	fill("")
	d.run("Column RESET")
	fill(idName)
}

// TestColumnFillSession: the fill column of tabs and of the shared views
// survives a session; none is kept as NoFill; an older session (neither)
// fills with Name.
func TestColumnFillSession(t *testing.T) {
	cs := fillColumn(defaultColumns(), idSize)
	ts := sortState(app.SortSpec{}, cs)
	if ts.NoFill || fillOf(tabColumns(ts)) != idSize {
		t.Fatalf("size: saved %+v", ts)
	}
	ts = sortState(app.SortSpec{}, fillColumn(cs, ""))
	if !ts.NoFill || fillOf(tabColumns(ts)) != "" {
		t.Fatalf("none: saved %+v", ts)
	}
	old := TabState{Cols: []ColState{{ID: idSize, Width: 80}, {ID: idName, Width: 200}}}
	if got := fillOf(tabColumns(old)); got != idName {
		t.Fatalf("older session: fill %q", got)
	}

	// The shared views: Name fills by default, a choice is saved.
	for _, v := range []sharedView{newBinView().sharedView, newSearchView(), newDrivesView()} {
		if fillOf(v.cols) != idName {
			t.Fatalf("default view %v", colIDs(v.cols))
		}
	}
	v := newDrivesView()
	v.cols = fillColumn(v.cols, idFree)
	var r sharedView
	restoreShared(&r, app.KindDrives, sharedState(v))
	if fillOf(r.cols) != idFree {
		t.Fatalf("restored drives view %+v", r.cols)
	}
	v.cols = fillColumn(v.cols, "")
	restoreShared(&r, app.KindDrives, sharedState(v))
	if fillOf(r.cols) != "" {
		t.Fatalf("restored drives view without fill %+v", r.cols)
	}
}
