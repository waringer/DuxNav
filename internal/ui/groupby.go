package ui

import (
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// groupNone is the value of Set GROUP for no grouping.
const groupNone = "none"

// groupArgs are the values of Set GROUP: none and the names of the sorts
// (as in the session) a listing can be grouped by.
func groupArgs() []string {
	ns := []string{groupNone}
	for k, n := range sortNames {
		if app.Groupable(app.SortKey(k)) {
			ns = append(ns, n)
		}
	}
	return ns
}

// groupName returns the value of Set GROUP for g.
func groupName(g app.GroupKey) string {
	if k, ok := g.Column(); ok {
		return sortNames[k]
	}
	return groupNone
}

// groupOf returns the grouping called name; unknown names give none.
func groupOf(name string) app.GroupKey {
	if i := slices.Index(sortNames[:], strings.ToLower(name)); i >= 0 && app.Groupable(app.SortKey(i)) {
		return app.GroupBy(app.SortKey(i))
	}
	return app.GroupNone
}

// groupIn reports whether listings at locations of kind (colKind) can be
// grouped by k: its column exists there. The capacity of drives has no
// steps.
func groupIn(k app.SortKey, kind int) bool {
	return app.Groupable(k) && sortIn(k, kind) && (kind != app.KindDrives || k != app.BySize)
}

// groupNamesIn are the values of Set GROUP for locations of kind (colKind).
func groupNamesIn(kind int) []string {
	return slices.DeleteFunc(groupArgs(), func(n string) bool {
		k, ok := groupOf(n).Column()
		return ok && !groupIn(k, kind)
	})
}

// groupEnabled is the Enabled of Set GROUP: the column exists at the
// location, and the view (that of Set VIEW, if given too) shows groups.
func groupEnabled(c *cmdCtx, a command.Args) error {
	v := a.String("GROUP")
	if v == "" {
		return nil
	}
	view := c.p.l.View
	if w := a.String("VIEW"); w != "" {
		view = viewAfter(view, w)
	}
	if k, ok := groupOf(v).Column(); !view.ShowsGroups() || ok && !groupIn(k, colKind(c.p.l.Path)) {
		return notHere("Set GROUP")
	}
	return nil
}

// groupMenu adds the columns to group by to b (a submenu of the tab and
// folder menus).
func (u *Window) groupMenu(b *menuBuilder, x cmdTarget) {
	l := x.p.l
	kind := colKind(l.Path)
	for _, d := range columnDefs {
		if d.in(kind) && !d.NoSort && groupIn(d.Sort, kind) {
			u.cmdItem(b, widget.MenuItem{Label: i18n.T(d.Label), Checked: l.Sort.Group == app.GroupBy(d.Sort)}, x, "Set GROUP="+sortNames[d.Sort])
		}
	}
	b.sep()
	u.cmdItem(b, widget.MenuItem{Label: i18n.C("group", "None"), Checked: l.Sort.Group == app.GroupNone}, x, "Set GROUP="+groupNone)
}

// groupColumnItem adds "Group by this column" for column id to the menu of
// the list header, checked and switching off if it is grouped by already.
func (u *Window) groupColumnItem(b *menuBuilder, x cmdTarget, id string) {
	d, ok := colDefOf(id)
	if !ok || d.NoSort || !groupIn(d.Sort, colKind(x.p.l.Path)) {
		return
	}
	on, arg := x.p.l.Sort.Group == app.GroupBy(d.Sort), sortNames[d.Sort]
	if on {
		arg = groupNone
	}
	u.cmdItem(b, widget.MenuItem{Label: i18n.T("Group by this column"), Icon: uiicons.MenuGroupBy, Checked: on}, x, "Set GROUP="+arg)
}

// shownGroups are the groups of a lister as the list widget takes them.
type shownGroups struct {
	of   []app.Group // what rows was made from
	rows []widget.RowGroup
}

// syncGroups gives the list of tv the groups of l.
func (tv *tabView) syncGroups(l *app.Lister) {
	gs := l.Groups() // a new slice whenever they change
	c := &tv.groups
	if len(gs) != len(c.of) || len(gs) > 0 && &gs[0] != &c.of[0] {
		c.of, c.rows = gs, make([]widget.RowGroup, len(gs))
		for i, g := range gs {
			c.rows[i] = widget.RowGroup{Label: g.Label, First: g.First, N: g.N, Collapsed: g.Collapsed}
		}
	}
	tv.list.Groups = c.rows
}

// groupWhat are the actions of the command Group.
var groupWhat = []string{"COLLAPSE", "EXPAND", "TOGGLE"}

// groupFold returns what Group does with a: collapse (true) or expand the
// group of the cursor or, with ALL, all of them; ok is false if there is
// nothing to do. As the cursor is never in a collapsed group, EXPAND and
// TOGGLE open the one that was collapsed at the cursor last.
func groupFold(l *app.Lister, what string, all bool) (collapse, ok bool) {
	canClose, canOpen := l.Len() > 0 && l.Groups() != nil, l.CanReopen()
	if all {
		canClose, canOpen = l.AnyGroup(false), l.AnyGroup(true)
	}
	switch what {
	case "COLLAPSE":
		return true, canClose
	case "EXPAND":
		return false, canOpen
	}
	if all {
		return canClose, canClose || canOpen // collapses the rest first
	}
	return !canOpen, canClose || canOpen
}

func registerGroupCommand(r *command.Registry[*cmdCtx]) {
	r.Register(command.Spec[*cmdCtx]{
		Name:      "Group",
		Args:      append(flags(groupWhat...), flags("ALL")...),
		CheckArgs: oneOf("Group", groupWhat...),
		Run: func(c *cmdCtx, a command.Args) error {
			what, err := one("Group", a, groupWhat...)
			if err != nil {
				return err
			}
			l, all := c.p.l, a.Has("ALL")
			collapse, ok := groupFold(l, what, all)
			switch {
			case !ok:
				return notHere("Group")
			case all:
				l.CollapseAll(collapse)
			case collapse:
				l.CollapseAtCursor()
			default:
				l.Reopen()
			}
			return nil
		},
		Enabled: func(c *cmdCtx, a command.Args) error {
			what, err := one("Group", a, groupWhat...)
			if err != nil {
				return nil // Run reports it
			}
			if _, ok := groupFold(c.p.l, what, a.Has("ALL")); !ok {
				return notHere("Group")
			}
			return nil
		},
	})
}

// groupClicked handles a click on the header of the group labelled label:
// it collapses or expands the group; the right button opens a menu.
func (u *Window) groupClicked(p paneParts, label string, secondary bool) {
	i := slices.IndexFunc(p.l.Groups(), func(g app.Group) bool { return g.Label == label })
	if i < 0 {
		return // gone since the press
	}
	key, shut := p.l.Groups()[i].Key, p.l.Groups()[i].Collapsed
	if !secondary {
		p.l.Collapse(key, !shut)
		return
	}
	var b menuBuilder
	x := cmdTarget{p: p, free: true}
	it := widget.MenuItem{Label: i18n.T("Collapse group"), Icon: uiicons.MenuCollapse}
	if shut {
		it = widget.MenuItem{Label: i18n.T("Expand group"), Icon: uiicons.MenuExpand}
	}
	b.add(it, func(layout.Context) { p.l.Collapse(key, !shut) })
	b.sep()
	u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Collapse all")}, x, "Group COLLAPSE ALL")
	u.cmdItem(&b, widget.MenuItem{Label: i18n.T("Expand all")}, x, "Group EXPAND ALL")
	b.sep()
	b.sub(i18n.T("Group by"), uiicons.MenuGroupBy, func(sb *menuBuilder) { u.groupMenu(sb, x) })
	u.openMenu(&b, u.pointer)
}
