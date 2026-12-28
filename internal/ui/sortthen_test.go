package ui

import (
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// levels are the sort levels of l as "key" or "key-" (descending).
func levels(l *app.Lister) string {
	var out []string
	for _, lv := range l.Sort.Levels() {
		s := sortNames[lv.Key]
		if lv.Desc {
			s += "-"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// TestSetThen: Set THEN adds a sort level or flips it, like a Shift click
// on a header.
func TestSetThen(t *testing.T) {
	d := newFileDriver(t, "a.txt", "b.txt")
	d.settleFocus()
	l := d.u.lister()
	l.SetSortSpec(app.SortSpec{Key: app.ByName})
	l.SetGroup(app.GroupBy(app.ByType))
	for _, c := range []struct{ line, want string }{
		{"Set THEN=size", "name size"},
		{"Set THEN=size", "name size-"},
		{"Set THEN=modified", "name size- modified"},
		{"Set THEN=type", "name size- type"}, // three at most: the last one goes
		{"Set THEN=name", "name- size- type"},
		{"Set SORT=type SORTORDER=asc THEN=size", "type size"}, // starts anew
		{"Set SORT=type THEN=size", "type size"},
		{"Set THEN=modified SORTORDER=desc", "type- size modified"}, // SORTORDER: the first level only
	} {
		d.runBar(c.line)
		if got := levels(l); got != c.want {
			t.Fatalf("%s: %q, want %q", c.line, got, c.want)
		}
		if l.Sort.Group != app.GroupBy(app.ByType) {
			t.Fatalf("%s: grouping lost", c.line)
		}
	}

	d.runBar("Set SORT=size THEN=size")
	if got := levels(l); got != "type- size modified" || !strings.Contains(d.tv().cmdBar.Hint, "THEN") {
		t.Fatalf("same column twice: %q, hint %q", got, d.tv().cmdBar.Hint)
	}
	d.closeBar()
}

// TestSetThenChecked: a line with THEN has a check mark when the column is
// a further level, and is greyed out where the column does not exist.
func TestSetThenChecked(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.settleFocus()
	l := d.u.lister()
	l.SetSortSpec(app.SortOf([]app.SortLevel{{Key: app.ByType}, {Key: app.BySize, Desc: true}}))
	x := cmdTarget{p: d.u.pane(0)}
	for line, want := range map[string]bool{
		"Set THEN=size":           true,
		"Set THEN=type":           false, // the first level
		"Set THEN=modified":       false,
		"Set SORT=type THEN=size": true,
		"Set SORT=name THEN=size": false,
		"Set VIEW=larger":         false,
		"Set VIEW=smaller":        false,
	} {
		if err := commands.Check(&cmdCtx{cmdTarget: x, u: d.u}, line); err != nil {
			t.Errorf("%s: %v", line, err)
		}
		if got := commands.Checked(&cmdCtx{cmdTarget: x, u: d.u}, line); got != want {
			t.Errorf("%s: checked %v, want %v", line, got, want)
		}
	}
	if !d.u.commandDisabled(x, "Set THEN=free") || d.u.commandDisabled(x, "Set THEN=modified") {
		t.Error("folder: THEN=free enabled or THEN=modified disabled")
	}
	l.Path = app.ThisPC // only for the check: no listing of the drives
	if !d.u.commandDisabled(x, "Set THEN=modified") || d.u.commandDisabled(x, "Set THEN=free") {
		t.Error("This PC: THEN=modified enabled or THEN=free disabled")
	}
}

// TestSetViewSteps: Set VIEW=larger and smaller go through the views like
// Ctrl+wheel and stay at the ends.
func TestSetViewSteps(t *testing.T) {
	d := newFileDriver(t, "a.txt")
	d.settleFocus()
	l := d.u.lister()
	l.SetView(app.ViewDetails)
	d.runBar("Set VIEW=smaller")
	if l.View != app.ViewDetails {
		t.Fatalf("smaller than details: %v", l.View)
	}
	for _, want := range append(slices.Clone(viewSteps[1:]), app.ViewHugeIcons) {
		if d.runBar("Set VIEW=larger"); l.View != want {
			t.Fatalf("larger: %v, want %v", l.View, want)
		}
	}
	if d.runBar("Set VIEW=smaller"); l.View != app.ViewXLargeIcons {
		t.Fatalf("smaller: %v", l.View)
	}

	// GROUP looks at the view the step leads to.
	x := cmdTarget{p: d.u.pane(0)}
	for i, v := range viewSteps {
		l.SetView(v)
		next := viewSteps[min(i+1, len(viewSteps)-1)]
		if got := d.u.commandDisabled(x, "Set VIEW=larger GROUP=type"); got == next.ShowsGroups() {
			t.Errorf("larger from %v: GROUP disabled %v", v, got)
		}
	}
}

// TestSortZoomMouse: a Shift click on a header and Ctrl+wheel run the
// commands they equal; while the tab shows a question they do nothing.
func TestSortZoomMouse(t *testing.T) {
	d := newFileDriver(t, numbered(5)...)
	d.settleFocus()
	b := captureLog(t)
	dlog.SetLevel(dlog.Debug)
	l := d.u.lister()
	l.SetView(app.ViewDetails)
	l.SetSortSpec(app.SortSpec{Key: app.ByName})
	size := columnIndex(d.tv().list.Columns, "size")
	d.frame()
	logged := func(line string) {
		t.Helper()
		if s := b.take(); strings.Count(s, "command: "+line) != 1 {
			t.Errorf("want one %q in:\n%s", line, s)
		}
	}
	b.take()
	d.clickMods(d.headerPoint(size), key.ModShift, false)
	if got := levels(l); got != "name size" {
		t.Fatalf("shift click: %q", got)
	}
	logged("Set THEN=size (mouse)")
	d.clickMods(d.headerPoint(size), key.ModShift, false)
	if got := levels(l); got != "name size-" {
		t.Fatalf("second shift click: %q", got)
	}
	logged("Set THEN=size (mouse)")
	d.clickMods(d.headerPoint(size), 0, false)
	if got := levels(l); got != "size" {
		t.Fatalf("plain click: %q", got)
	}

	b.take()
	d.wheel(d.itemPoint(0), -120, key.ModShortcut)
	if l.View != app.ViewPower {
		t.Fatalf("Ctrl+wheel up: %v", l.View)
	}
	logged("Set VIEW=larger (mouse)")
	d.wheel(d.itemPoint(0), 120, key.ModShortcut)
	if l.View != app.ViewDetails {
		t.Fatalf("Ctrl+wheel down: %v", l.View)
	}
	logged("Set VIEW=smaller (mouse)")

	at, head := d.itemPoint(0), d.headerPoint(size)
	d.u.askTab(l, widget.Dialog{Title: "Q", Buttons: []string{"Yes", "No"}, Cancel: 1}, 0, nil)
	d.settle()
	d.clickMods(head, key.ModShift, false)
	d.wheel(at, -120, key.ModShortcut)
	if levels(l) != "size" || l.View != app.ViewDetails {
		t.Fatalf("with a question: %q, %v", levels(l), l.View)
	}
}
