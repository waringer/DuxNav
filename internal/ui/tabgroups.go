package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"unicode/utf8"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// tabGroupsFile holds the saved tab groups in the configuration directory.
const tabGroupsFile = "tabgroups.json"

var tabGroupsMigrations = []config.Migration{
	func(map[string]any) error { return nil },
}

// TabGroup is a saved set of tabs: of one lister, or of both (Both) with
// the active one. Loading it replaces the tabs.
type TabGroup struct {
	Name   string      `json:"name"`
	Both   bool        `json:"both,omitempty"`
	Active int         `json:"active,omitempty"` // with Both
	Panes  []PaneState `json:"panes"`            // one, or two with Both
}

type tabGroups struct {
	Version int        `json:"version"`
	Groups  []TabGroup `json:"groups"`
}

// loadTabGroups reads the saved groups, sorted by name. A missing file is
// no group. It reads the disk: only at the start, before the first frame.
func loadTabGroups() ([]TabGroup, error) {
	var f tabGroups
	err := config.Load(tabGroupsFile, &f, tabGroupsMigrations)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	sortGroups(f.Groups)
	return f.Groups, nil
}

// tabGroups returns a copy of the groups to change, or why they cannot be
// used.
func (u *Window) tabGroups() ([]TabGroup, error) {
	if u.groupsErr != nil {
		return nil, u.groupsErr
	}
	return slices.Clone(u.groups), nil
}

// setGroups keeps gs as the groups and saves them in the background; a
// failure is reported in a dialog then.
func (u *Window) setGroups(gs []TabGroup) {
	sortGroups(gs)
	u.groups = gs
	u.groupsSaver.save(tabGroups{Version: len(tabGroupsMigrations), Groups: slices.Clone(gs)})
}

func sortGroups(gs []TabGroup) {
	slices.SortStableFunc(gs, func(a, b TabGroup) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
}

// groupIndex returns the group called name (ignoring case), or -1.
func groupIndex(gs []TabGroup, name string) int {
	return slices.IndexFunc(gs, func(g TabGroup) bool { return strings.EqualFold(g.Name, name) })
}

// groupsMenu adds the submenu of the tab groups of the lister of x to b:
// save this lister or both, the saved groups to load, rename and delete.
func (u *Window) groupsMenu(b *menuBuilder, x cmdTarget) {
	gs, err := u.groups, u.groupsErr
	b.sub("Groups", uiicons.MenuTabGroups, func(sb *menuBuilder) {
		u.cmdItem(sb, widget.MenuItem{Label: "Save tabs…", Icon: uiicons.MenuSave}, x, "TabGroup SAVE")
		u.cmdItem(sb, widget.MenuItem{Label: "Save tabs (both sides)…", Icon: uiicons.MenuSave}, x, "TabGroup SAVE BOTH")
		if err != nil {
			sb.sep()
			sb.add(widget.MenuItem{Label: "Saved groups cannot be read", Disabled: true}, func(layout.Context) {})
			return
		}
		if len(gs) == 0 {
			return
		}
		sb.sep()
		sb.add(widget.MenuItem{Label: "Saved tab groups", Disabled: true}, func(layout.Context) {})
		for _, g := range gs {
			icon := uiicons.MenuGroupOne
			if g.Both {
				icon = uiicons.MenuGroupBoth
			}
			u.cmdItem(sb, widget.MenuItem{Label: g.Name, Icon: icon}, x, "TabGroup LOAD="+command.Quote(g.Name))
		}
		sb.sep()
		sb.sub("Rename", uiicons.MenuRename, func(rb *menuBuilder) {
			for _, g := range gs {
				u.cmdItem(rb, widget.MenuItem{Label: g.Name}, x, "TabGroup RENAME="+command.Quote(g.Name))
			}
		})
		sb.sub("Delete", uiicons.MenuDelete, func(db *menuBuilder) {
			for _, g := range gs {
				u.cmdItem(db, widget.MenuItem{Label: g.Name}, x, "TabGroup DELETE="+command.Quote(g.Name))
			}
		})
	})
}

// saveGroupDialog asks for a name and saves the tabs of pane (both: of both
// panes) as a group; then (may be nil) runs after it was saved.
func (u *Window) saveGroupDialog(pane int, both bool, then func()) {
	name := u.lastGroup[pane]
	title := "Save tabs"
	if both {
		name, title = u.lastGroupBoth, "Save tabs of both sides"
	}
	u.askInit(widget.Dialog{
		Title:   title,
		Text:    "Name of the group.",
		Buttons: []string{"Save", "Cancel"},
		Cancel:  1,
		Validate: func(d *widget.Dialog, r widget.DialogResult) string {
			// A group of this name: warn first; saving again with the
			// warning still shown (the text unchanged) replaces it.
			if i := groupIndex(u.groups, strings.TrimSpace(r.Text)); i >= 0 && d.Error() == "" {
				return fmt.Sprintf("A group called \"%s\" exists already. Save again to replace it.", u.groups[i].Name)
			}
			return ""
		},
	}, 0, func(r widget.DialogResult) {
		name := strings.TrimSpace(r.Text)
		if r.Button != 0 || name == "" {
			return
		}
		g := TabGroup{Name: name, Both: both}
		if both {
			g.Active = u.ws.Active
			g.Panes = []PaneState{u.paneState(0), u.paneState(1)}
		} else {
			g.Panes = []PaneState{u.paneState(pane)}
		}
		gs, err := u.tabGroups()
		if err != nil {
			u.showError("Save tabs", "The saved groups cannot be read, so the group is not saved:\n"+err.Error())
			return
		}
		if i := groupIndex(gs, name); i >= 0 {
			gs[i] = g
		} else {
			gs = append(gs, g)
		}
		u.setGroups(gs)
		u.rememberGroup(g, pane)
		if then != nil {
			then()
		}
	}, func() { u.dlg.SetInput(name, utf8.RuneCountInString(name)) })
}

// rememberGroup notes g as the last group saved or loaded into pane: the
// name offered when saving again.
func (u *Window) rememberGroup(g TabGroup, pane int) {
	if g.Both {
		u.lastGroupBoth = g.Name
	} else {
		u.lastGroup[pane] = g.Name
	}
}

// loadGroupAsk loads the group called name into pane (a group of both
// sides into both) after asking whether the tabs it replaces are saved
// first.
func (u *Window) loadGroupAsk(name string, pane int) {
	gs, err := u.tabGroups()
	i := -1
	if err == nil {
		i = groupIndex(gs, name)
	}
	if i < 0 {
		u.groupMissing("Load tab group", name, err)
		return
	}
	both := gs[i].Both
	what := "the tabs of this lister"
	if both {
		what = "the tabs of both listers"
	}
	u.ask(widget.Dialog{
		Title:   "Load tab group",
		Text:    fmt.Sprintf("\"%s\" replaces %s.\nSave the current tabs as a group first?", name, what),
		Buttons: []string{"Save…", "Don't save", "Cancel"},
		Cancel:  2,
	}, 0, func(r widget.DialogResult) {
		switch r.Button {
		case 0:
			u.saveGroupDialog(pane, both, func() { u.loadGroup(name, pane) })
		case 1:
			u.loadGroup(name, pane)
		}
	})
}

// loadGroup replaces the tabs of pane (or both panes) by the group called
// name.
func (u *Window) loadGroup(name string, pane int) {
	gs, err := u.tabGroups()
	i := -1
	if err == nil {
		i = groupIndex(gs, name)
	}
	if i < 0 {
		u.groupMissing("Load tab group", name, err)
		return
	}
	g := gs[i]
	ws := u.ws
	switch {
	case g.Both && len(g.Panes) == 2:
		ws.Dual = true
		ws.Active = min(max(g.Active, 0), 1)
		u.restorePane(0, g.Panes[0])
		u.restorePane(1, g.Panes[1])
	case !g.Both && len(g.Panes) == 1:
		u.restorePane(pane, g.Panes[0])
	default:
		u.showError("Load tab group", fmt.Sprintf("The group \"%s\" is damaged.", name))
		return
	}
	u.rememberGroup(g, pane)
	u.focusList = true
}

// groupMissing reports a group that cannot be read or is gone.
func (u *Window) groupMissing(title, name string, err error) {
	if err != nil {
		u.showError(title, "The saved groups cannot be read:\n"+err.Error())
		return
	}
	u.showError(title, fmt.Sprintf("The group \"%s\" does not exist anymore.", name))
}

// renameGroupDialog asks for a new name of the group called name.
func (u *Window) renameGroupDialog(name string) {
	u.askInit(widget.Dialog{
		Title:   "Rename tab group",
		Text:    fmt.Sprintf("New name of \"%s\":", name),
		Buttons: []string{"Rename", "Cancel"},
		Cancel:  1,
		Validate: func(_ *widget.Dialog, r widget.DialogResult) string {
			if j := groupIndex(u.groups, strings.TrimSpace(r.Text)); j >= 0 && j != groupIndex(u.groups, name) {
				return fmt.Sprintf("A group called \"%s\" exists already.", u.groups[j].Name)
			}
			return ""
		},
	}, 0, func(r widget.DialogResult) {
		to := strings.TrimSpace(r.Text)
		if r.Button != 0 || to == "" || to == name {
			return
		}
		gs, err := u.tabGroups()
		i := -1
		if err == nil {
			i = groupIndex(gs, name)
		}
		if i < 0 {
			u.groupMissing("Rename tab group", name, err)
			return
		}
		if j := groupIndex(gs, to); j >= 0 && j != i {
			u.showError("Rename tab group", fmt.Sprintf("A group called \"%s\" exists already.", gs[j].Name))
			return
		}
		gs[i].Name = to
		u.setGroups(gs)
		for k := range u.lastGroup {
			if strings.EqualFold(u.lastGroup[k], name) {
				u.lastGroup[k] = to
			}
		}
		if strings.EqualFold(u.lastGroupBoth, name) {
			u.lastGroupBoth = to
		}
	}, func() { u.dlg.SetInput(name, utf8.RuneCountInString(name)) })
}

// deleteGroupAsk deletes the group called name after asking.
func (u *Window) deleteGroupAsk(name string) {
	u.ask(widget.Dialog{
		Title:   "Delete tab group",
		Text:    fmt.Sprintf("Delete the group \"%s\"?\nThis cannot be undone.", name),
		Buttons: []string{"Delete", "Cancel"},
		Cancel:  1,
	}, 1, func(r widget.DialogResult) {
		if r.Button != 0 {
			return
		}
		gs, err := u.tabGroups()
		i := -1
		if err == nil {
			i = groupIndex(gs, name)
		}
		if i < 0 {
			u.groupMissing("Delete tab group", name, err)
			return
		}
		u.setGroups(slices.Delete(gs, i, i+1))
	})
}
