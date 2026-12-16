package ui

import (
	"strconv"
	"strings"

	"gioui.org/layout"

	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// Collapsing the levels of the pages "Toolbars", "Context menu" and
// "Favorites" (F9g). A collapsed row hides the rows below it unless the
// filter has text: then every hit shows. The state lives until the panel
// "Settings" closes; a fresh page starts with its top rows collapsed.

// Values of Toolbars FOLD.
const (
	foldCollapse = "collapse"
	foldExpand   = "expand"
	foldToggle   = "toggle"
	foldAll      = "all"  // collapse all
	foldNone     = "none" // expand all
)

var foldArgs = []string{foldCollapse, foldExpand, foldToggle, foldAll, foldNone}

// foldKey is the key of row k in toolPanel.collapsed: the kinds and labels
// of the row and its parents. Unlike its place it stays when the row
// moves.
func (p *toolPanel) foldKey(k int) string {
	var b strings.Builder
	for ; k >= 0; k = p.rows[k].parent {
		r := p.rows[k]
		b.WriteString(strconv.Itoa(int(r.kind)))
		b.WriteByte(':')
		b.WriteString(r.label())
		b.WriteByte(0)
	}
	return b.String()
}

// hasKids reports whether row k has rows below it.
func (p *toolPanel) hasKids(k int) bool {
	return k+1 < len(p.rows) && p.rows[k+1].parent == k
}

// isCollapsed reports whether row k hides its children.
func (p *toolPanel) isCollapsed(k int) bool {
	return p.collapsed != nil && p.collapsed[p.foldKey(k)] && p.hasKids(k)
}

// folding reports whether collapsed rows hide their children: not while
// the filter has text.
func (p *toolPanel) folding() bool {
	return strings.TrimSpace(p.filter.Text()) == ""
}

// foldedAway reports whether row k is below a collapsed row (folding).
func (p *toolPanel) foldedAway(k int) bool {
	if p.rows[k].draft {
		return false // the entry being added always shows
	}
	for a := p.rows[k].parent; a >= 0; a = p.rows[a].parent {
		if p.isCollapsed(a) {
			return true
		}
	}
	return false
}

// expanderOf returns the expander of shown row i.
func (p *toolPanel) expanderOf(i int) dwidget.Expander {
	k := p.shown[i]
	switch {
	case !p.folding() || !p.hasKids(k):
		return dwidget.NoExpander
	case p.isCollapsed(k):
		return dwidget.Collapsed
	}
	return dwidget.Expanded
}

// foldOnOpen: a page shown afresh starts with its top rows collapsed. The
// tests of the pages turn it off (TestMain); those of folding on.
var foldOnOpen = true

// collapseTop collapses the rows of depth 0 that have children (a page
// shown afresh).
func (p *toolPanel) collapseTop() {
	p.collapsed = map[string]bool{}
	if !foldOnOpen {
		return
	}
	for k, r := range p.rows {
		if r.depth == 0 && p.hasKids(k) {
			p.collapsed[p.foldKey(k)] = true
		}
	}
}

// setFold collapses or expands row k and shows the rows again.
func (p *toolPanel) setFold(k int, collapse bool) {
	if p.collapsed == nil {
		p.collapsed = map[string]bool{}
	}
	if collapse {
		p.collapsed[p.foldKey(k)] = true
	} else {
		delete(p.collapsed, p.foldKey(k))
	}
	p.reshow()
}

// reshow shows the rows again after a change of folding; the cursor stays
// on its row, or goes to the nearest shown row above it in the tree.
func (p *toolPanel) reshow() {
	k := -1
	if p.cursor >= 0 && p.cursor < len(p.shown) {
		k = p.shown[p.cursor]
	}
	p.refilter()
	for ; k >= 0; k = p.rows[k].parent {
		for i, s := range p.shown {
			if s == k {
				p.setCursor(i)
				return
			}
		}
	}
}

// reveal expands the parents of row k; false if none was collapsed.
func (p *toolPanel) reveal(k int) bool {
	changed := false
	for a := p.rows[k].parent; a >= 0; a = p.rows[a].parent {
		if p.isCollapsed(a) {
			delete(p.collapsed, p.foldKey(a))
			changed = true
		}
	}
	return changed
}

// fold runs Toolbars FOLD=v on the cursor row (all and none: on every
// row).
func (p *toolPanel) fold(v string) {
	switch v {
	case foldAll:
		p.collapsed = map[string]bool{}
		for k := range p.rows {
			if p.hasKids(k) {
				p.collapsed[p.foldKey(k)] = true
			}
		}
		p.reshow()
		return
	case foldNone:
		p.collapsed = nil
		p.reshow()
		return
	}
	if p.cursor < 0 || p.cursor >= len(p.shown) {
		return
	}
	k := p.shown[p.cursor]
	switch v {
	case foldCollapse:
		p.setFold(k, true)
	case foldExpand:
		p.setFold(k, false)
	case foldToggle:
		p.setFold(k, !p.isCollapsed(k))
	}
}

// foldEnabled tells whether Toolbars FOLD=v does something on panel p.
func (p *toolPanel) foldEnabled(v string) bool {
	if !p.folding() {
		return false
	}
	switch v {
	case foldAll, foldNone:
		for k := range p.rows {
			if p.hasKids(k) && p.isCollapsed(k) == (v == foldNone) {
				return true
			}
		}
		return false
	}
	if p.cursor < 0 || p.cursor >= len(p.shown) {
		return false
	}
	k := p.shown[p.cursor]
	switch v {
	case foldCollapse:
		return p.hasKids(k) && !p.isCollapsed(k)
	case foldExpand:
		return p.isCollapsed(k)
	}
	return p.hasKids(k)
}

// foldKeyPress handles ← and → in the table: ← collapses an open row, else
// goes to its parent; → expands a collapsed row, else goes to its first
// child.
func (p *toolPanel) foldKeyPress(right bool) {
	if p.cursor < 0 || p.cursor >= len(p.shown) {
		return
	}
	k := p.shown[p.cursor]
	folding := p.folding()
	switch {
	case right && folding && p.isCollapsed(k):
		p.setFold(k, false)
	case right:
		if p.cursor+1 < len(p.shown) && p.rows[p.shown[p.cursor+1]].parent == k {
			p.setCursor(p.cursor + 1)
		}
	case folding && p.hasKids(k) && !p.isCollapsed(k):
		p.setFold(k, true)
	default:
		for i, s := range p.shown {
			if s == p.rows[k].parent {
				p.setCursor(i)
				return
			}
		}
	}
}

// foldMenu adds the entries for folding to a menu of panel p: Collapse or
// Expand for the cursor row (row), Collapse all and Expand all.
func (p *toolPanel) foldMenu(b *menuBuilder, row bool) {
	b.sep()
	if row {
		label, v := "Collapse", foldCollapse
		if k, ok := p.cursorIndex(); ok && p.isCollapsed(k) {
			label, v = "Expand", foldExpand
		}
		b.add(dwidget.MenuItem{Label: label, Disabled: !p.foldEnabled(v)},
			func(layout.Context) { p.fold(v) })
	}
	b.add(dwidget.MenuItem{Label: "Collapse all", Disabled: !p.foldEnabled(foldAll)},
		func(layout.Context) { p.fold(foldAll) })
	b.add(dwidget.MenuItem{Label: "Expand all", Disabled: !p.foldEnabled(foldNone)},
		func(layout.Context) { p.fold(foldNone) })
}

// cursorIndex returns the index into rows of the cursor row.
func (p *toolPanel) cursorIndex() (int, bool) {
	if p.cursor < 0 || p.cursor >= len(p.shown) {
		return 0, false
	}
	return p.shown[p.cursor], true
}
