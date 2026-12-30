package ui

import (
	"gioui.org/unit"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// powerIcon is the size of the icons of ViewPower.
const powerIcon unit.Dp = 48

// rowIconSize is the size of the icons in the rows of view v (widget.Rows),
// 0 for that of the theme.
func rowIconSize(v app.ViewMode) unit.Dp {
	if v == app.ViewPower {
		return powerIcon
	}
	return 0
}

// viewSteps are the views Ctrl+wheel steps through: those with columns,
// then those without, each from the densest.
var viewSteps = []app.ViewMode{app.ViewDetails, app.ViewPower, app.ViewList, app.ViewIcons, app.ViewLargeIcons, app.ViewXLargeIcons, app.ViewHugeIcons}

// zoomView returns the view after v one step towards larger items (dir
// +1) or smaller ones (-1); it stays at the ends.
func zoomView(v app.ViewMode, dir int) app.ViewMode {
	for i, s := range viewSteps {
		if s == v {
			return viewSteps[min(max(i+dir, 0), len(viewSteps)-1)]
		}
	}
	return v
}

// listMode is how the list widget arranges the entries of view v; ViewPower
// is ModeDetails with larger icons (rowIconSize).
func listMode(v app.ViewMode) widget.Mode {
	switch v {
	case app.ViewList:
		return widget.ModeList
	case app.ViewIcons:
		return widget.ModeIcons
	case app.ViewLargeIcons:
		return widget.ModeLargeIcons
	case app.ViewXLargeIcons:
		return widget.ModeXLargeIcons
	case app.ViewHugeIcons:
		return widget.ModeHugeIcons
	}
	return widget.ModeDetails
}

// viewMenu adds the views to b (a submenu of the tab and folder menus).
func (u *Window) viewMenu(b *menuBuilder, x cmdTarget) {
	l := x.p.l
	for _, v := range []struct {
		label i18n.Msg
		arg   string
		view  app.ViewMode
	}{
		{"Details", "details", app.ViewDetails},
		{"Power", "power", app.ViewPower},
		{"view\x04List", "list", app.ViewList},
		{"Medium icons", "medium", app.ViewIcons},
		{"Large icons", "large", app.ViewLargeIcons},
		{"Extra large icons", "xlarge", app.ViewXLargeIcons},
		{"Huge icons", "huge", app.ViewHugeIcons},
	} {
		u.cmdItem(b, widget.MenuItem{Label: i18n.T(v.label), Checked: l.View == v.view}, x, "Set VIEW="+v.arg)
	}
}

// sortMenu adds the sort keys and the direction to b (a submenu of the tab
// and folder menus): the views without a header sort here.
func (u *Window) sortMenu(b *menuBuilder, x cmdTarget) {
	l := x.p.l
	kind := colKind(l.Path)
	for _, d := range columnDefs {
		if !d.in(kind) || d.NoSort {
			continue
		}
		u.cmdItem(b, widget.MenuItem{Label: i18n.T(d.Label), Checked: l.Sort.Key == d.Sort}, x, "Set SORT="+sortNames[d.Sort])
	}
	b.sep()
	u.cmdItem(b, widget.MenuItem{Label: i18n.T("Ascending"), Checked: !l.Sort.Desc}, x, "Set SORTORDER=asc")
	u.cmdItem(b, widget.MenuItem{Label: i18n.T("Descending"), Checked: l.Sort.Desc}, x, "Set SORTORDER=desc")
}

// sub adds a submenu labelled label with icon (a uiicons ID) whose items
// fill builds.
func (b *menuBuilder) sub(label, icon string, fill func(sb *menuBuilder)) {
	b.subItem(widget.MenuItem{Label: label, Icon: icon}, fill)
}

// subItem adds item it as a submenu whose items fill builds.
func (b *menuBuilder) subItem(it widget.MenuItem, fill func(sb *menuBuilder)) {
	sb := &menuBuilder{acts: b.acts}
	fill(sb)
	b.acts = sb.acts
	it.ID, it.Sub = -1, &widget.Menu{Items: sb.items}
	b.items = append(b.items, it)
}

// trimSep drops a separator at the end of the items.
func (b *menuBuilder) trimSep() {
	if n := len(b.items); n > 0 && b.items[n-1].Separator {
		b.items = b.items[:n-1]
	}
}

// lockMenu adds the submenu of the lock modes of the tab of x to b.
func (u *Window) lockMenu(b *menuBuilder, x cmdTarget) {
	l := x.p.l
	b.sub(i18n.T("Lock"), uiicons.MenuTabLock, func(sb *menuBuilder) {
		for _, m := range []struct {
			label i18n.Msg
			arg   string
			mode  app.LockMode
		}{
			{"lock\x04Off", "off", app.LockOff},
			{"Locked", "locked", app.LockHard},
			{"Locked, changes allowed", "changes", app.LockSoft},
		} {
			u.cmdItem(sb, widget.MenuItem{Label: i18n.T(m.label), Checked: l.Lock == m.mode}, x, "Tab LOCK="+m.arg)
		}
	})
}
