package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
)

// foldOn turns on folding on open for one test.
func foldOn(t *testing.T) {
	t.Helper()
	foldOnOpen = true
	t.Cleanup(func() { foldOnOpen = false })
}

// TestToolPanelFold: the page Toolbars opens with its toolbars collapsed;
// ← → and a click on the expander fold, the filter shows hits in collapsed
// toolbars, Toolbars FOLD acts on the cursor row or all rows, a new entry
// reveals its toolbar, and the state lasts until the panel closes.
func TestToolPanelFold(t *testing.T) {
	foldOn(t)
	d := toolPanelDriver(t, panelToolbars)
	u := d.u
	p := &u.toolPanel
	d.openToolPanel()
	want := func(what string, sigs ...string) {
		t.Helper()
		if got := shownSigs(u); !slices.Equal(got, sigs) {
			t.Fatalf("%s: rows\n%s\nwant\n%s", what, strings.Join(got, "\n"), strings.Join(sigs, "\n"))
		}
	}
	top := []string{`0 Error unknown field "extra"`, "0 Toolbar Main", "0 Error Toolbar 2"}
	want("open", top...)
	main := slices.Index(shownSigs(u), "0 Toolbar Main")
	p.setCursor(main)

	// → expands, → again goes to the first child, ← to the parent, ←
	// collapses.
	d.key(key.NameRightArrow, 0)
	if !slices.Contains(shownSigs(u), "1 Button Copy") || cursorSig(u) != "0 Toolbar Main" {
		t.Fatalf("→: rows %q, cursor %q", shownSigs(u), cursorSig(u))
	}
	// The menus inside were never collapsed: they show at once.
	if !slices.Contains(shownSigs(u), "2 Item Here") {
		t.Fatal("→ left the menus collapsed")
	}
	d.key(key.NameRightArrow, 0)
	if s := cursorSig(u); s != "1 Button Copy" {
		t.Fatalf("second →: cursor %q", s)
	}
	d.key(key.NameLeftArrow, 0)
	if s := cursorSig(u); s != "0 Toolbar Main" {
		t.Fatalf("← on a child: cursor %q", s)
	}
	d.key(key.NameLeftArrow, 0)
	want("← on the open toolbar", top...)

	// A click on the expander toggles without moving the cursor.
	p.setCursor(0)
	d.frame()
	pt := d.toolRowPoint(main)
	pt.X -= 60 - float32(u.th.Pad+u.th.IconSize)/2 // the expander slot
	d.click(pt)
	if !slices.Contains(shownSigs(u), "1 Button Copy") || p.cursor != 0 {
		t.Fatalf("click on ▸: rows %q, cursor %d", shownSigs(u), p.cursor)
	}
	d.now += time.Second // no double click
	d.click(pt)
	want("click on ▾", top...)

	// The filter shows hits in collapsed toolbars; clearing it folds again.
	d.typeText("Deep")
	want("filter", "0 Toolbar Main", "1 Menu button Go", "2 Submenu More", "3 Item Deep")
	if e := p.expanderOf(0); e != 0 {
		t.Fatalf("expander while filtering: %d", e)
	}
	d.key(key.NameEscape, 0)
	want("filter cleared", top...)

	// FOLD=none expands all, FOLD=all collapses all, collapse is grey on a
	// collapsed row.
	run := func(line string) {
		t.Helper()
		if err := u.runCommandOn(d.gtx(), u.toolbarTarget(), line, nil); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		d.settle()
	}
	run("Toolbars FOLD=none")
	if !slices.Contains(shownSigs(u), "3 Item Deep") {
		t.Fatalf("FOLD=none: %q", shownSigs(u))
	}
	run("Toolbars FOLD=all")
	want("FOLD=all", top...)
	p.cursorTo(p.rows[slices.IndexFunc(p.rows, func(r toolRow) bool { return rowSig(r) == "0 Toolbar Main" })])
	if !u.commandDisabled(u.toolbarTarget(), "Toolbars FOLD=collapse") {
		t.Error("FOLD=collapse enabled on a collapsed row")
	}
	run("Toolbars FOLD=toggle")
	if !slices.Contains(shownSigs(u), "1 Button Copy") || slices.Contains(shownSigs(u), "2 Item Here") {
		// FOLD=all collapsed the menus too.
		t.Fatalf("FOLD=toggle: %q", shownSigs(u))
	}
	run("Toolbars FOLD=all")

	// A new button in a collapsed toolbar reveals it; the draft shows.
	p.setCursor(main)
	run("Toolbars NEW=button")
	if !p.edit.on || !slices.ContainsFunc(p.rows, func(r toolRow) bool { return r.draft }) {
		t.Fatalf("NEW: editing %v", p.edit.on)
	}
	if k, ok := p.cursorIndex(); !ok || !p.rows[k].draft {
		t.Fatalf("NEW: cursor on %q", cursorSig(u))
	}
	d.key(key.NameEscape, 0)
	d.settle()
	if !slices.Contains(shownSigs(u), "1 Button Copy") {
		t.Fatalf("after NEW the toolbar is collapsed again: %q", shownSigs(u))
	}

	// Another page and back: the state stays; closing the panel ends it.
	run("Toolbars FOLD=all")
	run("Toolbars FOLD=none")
	run("Settings PAGE=tree")
	run("Settings PAGE=toolbars")
	if !slices.Contains(shownSigs(u), "3 Item Deep") {
		t.Fatalf("back on the page: %q", shownSigs(u))
	}
	run("Settings CLOSE")
	d.openToolPanel()
	want("reopened", top...)
}

// TestCtxFold: the page Context menu folds the same way.
func TestCtxFold(t *testing.T) {
	foldOn(t)
	d := ctxPageDriver(t, ctxPageFile)
	u := d.u
	p := &u.ctxPanel
	var got []string
	for _, k := range p.shown {
		got = append(got, p.rows[k].label())
	}
	if want := []string{`unknown field "future"`, "Git", "Odd", "Half", "", "Conv"}; !slices.Equal(got, want) {
		t.Fatalf("open: %q, want %q", got, want)
	}
	d.frame()
	d.click(d.toolRowPoint(1)) // on Git: focuses the table
	d.settleFocus()
	if !p.focused || p.cursor != 1 {
		t.Fatalf("click on Git: focused %v, cursor %d", p.focused, p.cursor)
	}
	d.key(key.NameRightArrow, 0)
	if len(p.shown) != 9 {
		t.Fatalf("→ on Git: %d rows", len(p.shown))
	}
	if err := u.runCommandOn(d.gtx(), u.toolbarTarget(), "Toolbars FOLD=none", nil); err != nil {
		t.Fatal(err)
	}
	if len(p.shown) != len(p.rows) {
		t.Fatalf("FOLD=none: %d of %d rows", len(p.shown), len(p.rows))
	}
}
