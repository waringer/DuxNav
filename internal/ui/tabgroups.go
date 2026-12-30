package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"unicode/utf8"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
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

// tabGroupsRead is tabgroups.json as read (readTabGroupsFile).
type tabGroupsRead struct {
	gs     []TabGroup
	key    string // canonKey of the file as read
	exists bool
	err    error // the file exists but cannot be used
}

// loadTabGroups reads the saved groups (readTabGroupsFile): the groups, or
// why the file cannot be used.
func loadTabGroups() ([]TabGroup, error) {
	r := readTabGroupsFile()
	return r.gs, r.err
}

// readTabGroupsFile reads the saved groups, sorted by name. A missing file
// is no group; one without "groups" (a typing error) cannot be used. It
// reads the disk: not on the UI goroutine (but at the start).
func readTabGroupsFile() tabGroupsRead {
	var f map[string]json.RawMessage
	err := config.Load(tabGroupsFile, &f, tabGroupsMigrations)
	if errors.Is(err, fs.ErrNotExist) {
		return tabGroupsRead{}
	}
	r := tabGroupsRead{exists: true, err: err}
	if err != nil {
		return r
	}
	if f["groups"] == nil {
		r.err = errors.New(`no "groups"`)
		return r
	}
	if err := json.Unmarshal(f["groups"], &r.gs); err != nil {
		r.gs, r.err = nil, fmt.Errorf(`"groups": %w`, err)
		return r
	}
	sortGroups(r.gs)
	r.key = canonKey(f)
	return r
}

// reloadTabGroups applies tabgroups.json as read after a change of the
// file: a missing file leaves no groups; one that cannot be read keeps them
// for loading, but saving, renaming and deleting are off (they would write
// over the file being edited), with a dialog once until it can be read
// again; else its groups apply. A file this window wrote (groupsOwn)
// changes nothing. An open dialog looks its group up by name when it is
// answered.
func (u *Window) reloadTabGroups(r tabGroupsRead) {
	switch {
	case r.exists && r.err == nil && u.groupsErr == nil && u.groupsOwn.Read(r.key, u.groupsSaver.idle()):
		return
	case r.err != nil:
		dlog.Errorf("tab groups: %v", r.err)
		u.groupsErr = r.err
		u.showConfigError(tabGroupsFile, configErrRead, i18n.T("Tab groups"), i18n.Tf("%s cannot be read:\n%v\nThe tab groups stay as they were; saving, renaming and deleting are off until the file can be read again.", tabGroupsFile, r.err))
	default:
		u.groups, u.groupsErr, u.groupsOwn = r.gs, nil, nil
		u.closeConfigError(tabGroupsFile)
	}
	u.invalidate()
}

// tabGroups returns a copy of the groups to change, or why they cannot be
// changed.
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
	doc := tabGroups{Version: len(tabGroupsMigrations), Groups: slices.Clone(gs)}
	u.groupsOwn.Note(canonKey(doc))
	u.groupsSaver.save(doc)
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
// While tabgroups.json cannot be read, only the groups kept to load and why.
func (u *Window) groupsMenu(b *menuBuilder, x cmdTarget) {
	gs, err := u.groups, u.groupsErr
	b.sub(i18n.C("tabs", "Groups"), uiicons.MenuTabGroups, func(sb *menuBuilder) {
		u.cmdItem(sb, widget.MenuItem{Label: i18n.T("Save tabs…"), Icon: uiicons.MenuSave}, x, "TabGroup SAVE")
		u.cmdItem(sb, widget.MenuItem{Label: i18n.T("Save tabs (both sides)…"), Icon: uiicons.MenuSave}, x, "TabGroup SAVE BOTH")
		if err != nil {
			sb.sep()
			sb.add(widget.MenuItem{Label: i18n.T("Saved groups cannot be read"), Disabled: true}, func(layout.Context) {})
		}
		if len(gs) == 0 {
			return
		}
		sb.sep()
		sb.add(widget.MenuItem{Label: i18n.T("Saved tab groups"), Disabled: true}, func(layout.Context) {})
		for _, g := range gs {
			icon := uiicons.MenuGroupOne
			if g.Both {
				icon = uiicons.MenuGroupBoth
			}
			u.cmdItem(sb, widget.MenuItem{Label: g.Name, Icon: icon}, x, "TabGroup LOAD="+command.Quote(g.Name))
		}
		if err != nil {
			return
		}
		sb.sep()
		sb.sub(i18n.T("Rename"), uiicons.MenuRename, func(rb *menuBuilder) {
			for _, g := range gs {
				u.cmdItem(rb, widget.MenuItem{Label: g.Name}, x, "TabGroup RENAME="+command.Quote(g.Name))
			}
		})
		sb.sub(i18n.T("Delete"), uiicons.MenuDelete, func(db *menuBuilder) {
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
	title := i18n.T("Save tabs")
	if both {
		name, title = u.lastGroupBoth, i18n.T("Save tabs of both sides")
	}
	u.askInit(widget.Dialog{
		Title:   title,
		Text:    i18n.T("Name of the group."),
		Buttons: []string{i18n.T("Save"), i18n.T("Cancel")},
		Cancel:  1,
		Validate: func(d *widget.Dialog, r widget.DialogResult) string {
			// A group of this name: warn first; saving again with the
			// warning still shown (the text unchanged) replaces it.
			if i := groupIndex(u.groups, strings.TrimSpace(r.Text)); i >= 0 && d.Error() == "" {
				return i18n.Tf("A group called \"%s\" exists already. Save again to replace it.", u.groups[i].Name)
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
			u.showError(i18n.T("Save tabs"), i18n.Tf("The saved groups cannot be read, so the group is not saved:\n%v", err))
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
// first; while tabgroups.json cannot be read, they cannot be.
func (u *Window) loadGroupAsk(name string, pane int) {
	i := groupIndex(u.groups, name)
	if i < 0 {
		u.groupMissing(i18n.T("Load tab group"), name, u.groupsErr)
		return
	}
	both := u.groups[i].Both
	if u.groupsErr != nil {
		text := i18n.Tf("\"%s\" replaces the tabs of this lister.\nThey cannot be saved as a group now: %s cannot be read.", name, tabGroupsFile)
		if both {
			text = i18n.Tf("\"%s\" replaces the tabs of both listers.\nThey cannot be saved as a group now: %s cannot be read.", name, tabGroupsFile)
		}
		u.ask(widget.Dialog{
			Title:   i18n.T("Load tab group"),
			Text:    text,
			Buttons: []string{i18n.T("Load"), i18n.T("Cancel")},
			Cancel:  1,
		}, 0, func(r widget.DialogResult) {
			if r.Button == 0 {
				u.loadGroup(name, pane)
			}
		})
		return
	}
	text := i18n.Tf("\"%s\" replaces the tabs of this lister.\nSave the current tabs as a group first?", name)
	if both {
		text = i18n.Tf("\"%s\" replaces the tabs of both listers.\nSave the current tabs as a group first?", name)
	}
	u.ask(widget.Dialog{
		Title:   i18n.T("Load tab group"),
		Text:    text,
		Buttons: []string{i18n.T("Save…"), i18n.T("Don't save"), i18n.T("Cancel")},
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
	i := groupIndex(u.groups, name)
	if i < 0 {
		u.groupMissing(i18n.T("Load tab group"), name, u.groupsErr)
		return
	}
	g := u.groups[i]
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
		u.showError(i18n.T("Load tab group"), i18n.Tf("The group \"%s\" is damaged.", name))
		return
	}
	u.rememberGroup(g, pane)
	u.focusList = true
}

// groupMissing reports a group that cannot be read or is gone.
func (u *Window) groupMissing(title, name string, err error) {
	if err != nil {
		u.showError(title, i18n.Tf("The saved groups cannot be read:\n%v", err))
		return
	}
	u.showError(title, i18n.Tf("The group \"%s\" does not exist anymore.", name))
}

// renameGroupDialog asks for a new name of the group called name.
func (u *Window) renameGroupDialog(name string) {
	u.askInit(widget.Dialog{
		Title:   i18n.T("Rename tab group"),
		Text:    i18n.Tf("New name of \"%s\":", name),
		Buttons: []string{i18n.T("Rename"), i18n.T("Cancel")},
		Cancel:  1,
		Validate: func(_ *widget.Dialog, r widget.DialogResult) string {
			if j := groupIndex(u.groups, strings.TrimSpace(r.Text)); j >= 0 && j != groupIndex(u.groups, name) {
				return i18n.Tf("A group called \"%s\" exists already.", u.groups[j].Name)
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
			u.groupMissing(i18n.T("Rename tab group"), name, err)
			return
		}
		if j := groupIndex(gs, to); j >= 0 && j != i {
			u.showError(i18n.T("Rename tab group"), i18n.Tf("A group called \"%s\" exists already.", gs[j].Name))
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
		Title:   i18n.T("Delete tab group"),
		Text:    i18n.Tf("Delete the group \"%s\"?\nThis cannot be undone.", name),
		Buttons: []string{i18n.T("Delete"), i18n.T("Cancel")},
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
			u.groupMissing(i18n.T("Delete tab group"), name, err)
			return
		}
		u.setGroups(slices.Delete(gs, i, i+1))
	})
}
