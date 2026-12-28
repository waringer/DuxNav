package ui

import (
	"slices"
	"strings"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
)

// The Checked functions of the commands (command.Spec.Checked): whether a
// line already holds, so that its menu item shows a check mark and its
// toolbar button is drawn on. Switches hold with on and toggle when on,
// with off when off; values when they apply; next, prev, lists and actions
// never. A line with several arguments holds when all of them do.

// linesChecked tells whether c is one line that already holds for x.
func (u *Window) linesChecked(x cmdTarget, c cmdLines) bool {
	if len(c) != 1 {
		return false
	}
	return commands.Checked(&cmdCtx{cmdTarget: x, u: u}, c[0])
}

// switchHolds tells whether the switch value v (on, off, toggle) holds for
// a switch that is on.
func switchHolds(on bool, v string) bool {
	switch strings.ToLower(v) {
	case "on", "toggle":
		return on
	case "off":
		return !on
	}
	return false
}

// setChecked is the Checked of Set.
func setChecked(c *cmdCtx, a command.Args) bool {
	u, l := c.u, c.p.l
	needsList := a.Has("VIEW") || a.Has("SORT") || a.Has("THEN") || a.Has("SORTORDER") || a.Has("GROUP") || a.Has("HIDDEN") || a.Has("SYSTEM") || a.Has("FOLDERSIZES")
	if needsList && l == nil {
		return false
	}
	ok := true
	check := func(name string, holds func(v string) bool) {
		if v := a.String(name); a.Has(name) {
			ok = ok && holds(v)
		}
	}
	check("VIEW", func(v string) bool { m, ok := viewArgs[v]; return ok && l.View == m })
	check("SORT", func(v string) bool { return l.Sort.Key == sortKey(v) })
	check("THEN", func(v string) bool {
		return slices.ContainsFunc(l.Sort.Levels()[1:], func(lv app.SortLevel) bool { return lv.Key == sortKey(v) })
	})
	check("SORTORDER", func(v string) bool { return v == "asc" && !l.Sort.Desc || v != "asc" && l.Sort.Desc })
	check("GROUP", func(v string) bool { return l.Sort.Group == groupOf(v) })
	check("HIDDEN", func(v string) bool { return switchHolds(l.ShowHidden, v) })
	check("SYSTEM", func(v string) bool { return switchHolds(l.ShowSystem, v) })
	check("FOLDERSIZES", func(v string) bool { return switchHolds(l.FolderSizes, v) })
	check("DUAL", func(v string) bool { return switchHolds(u.ws.Dual, v) })
	check("HORIZONTAL", func(v string) bool { return switchHolds(u.ws.Horizontal, v) })
	check("TREE", func(v string) bool { return switchHolds(u.tree.show, v) })
	check("VIEWER", func(v string) bool { return switchHolds(u.viewer.show, v) })
	check("VIEWERMODE", func(v string) bool { return strings.ToLower(v) == u.viewer.modeOf() })
	check("TOOLBAR", func(v string) bool { return switchHolds(!u.toolbarOff, v) })
	return ok
}

// columnChecked is the Checked of Column: SHOW and TOGGLE when the column
// is shown, HIDE when hidden, FILL when the column (NONE: none) fills.
func columnChecked(c *cmdCtx, a command.Args) bool {
	if c.p.tv == nil {
		return false
	}
	cs := c.p.tv.list.Columns
	switch {
	case a.Has("SHOW"):
		return columnIndex(cs, a.String("SHOW")) >= 0
	case a.Has("TOGGLE"):
		return columnIndex(cs, a.String("TOGGLE")) >= 0
	case a.Has("HIDE"):
		return columnIndex(cs, a.String("HIDE")) < 0
	case a.Has("FILL"):
		return fillOf(cs) == fillArg(a.String("FILL"))
	}
	return false
}

// tabChecked is the Checked of Tab: LOCK when the tab has that mode.
func tabChecked(c *cmdCtx, a command.Args) bool {
	m, ok := tabLocks[a.String("LOCK")]
	return ok && c.p.l != nil && c.p.l.Lock == m
}

// filterChecked is the Checked of Filter: PRESET alone when the filter of
// the lister is that named filter.
func filterChecked(c *cmdCtx, a command.Args) bool {
	if a.Len() != 1 || !a.Has("PRESET") || c.p.l == nil {
		return false
	}
	p, ok := c.u.filterPresetNamed(a.String("PRESET"))
	return ok && p.f.Equal(c.p.l.AdvFilter())
}

// settingChecked is the Checked of Settings: every setting given has the
// value already; switches with on and toggle when on, off when off; other
// settings with one of their values; lists, next and prev never.
func settingChecked(c *cmdCtx, a command.Args) bool {
	sa := settingArgs(a)
	if len(sa) == 0 {
		return false
	}
	for _, x := range sa {
		if x.def.isSwitch() {
			if !switchHolds(x.def.on(c.u), x.value) {
				return false
			}
			continue
		}
		if v := strings.ToLower(x.value); x.def.isBool() && slices.Contains(switchArg, v) {
			if !switchHolds(x.def.get(&c.u.settings) == "true", v) {
				return false
			}
			continue
		}
		if strings.Contains(x.value, ",") || x.def.get == nil || !strings.EqualFold(x.def.get(&c.u.settings), x.value) {
			return false
		}
	}
	return true
}
