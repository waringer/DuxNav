package ui

import (
	"encoding/json"
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/i18n"
	dwidget "github.com/waringer/DuxNav/internal/ui/widget"
)

// errToolNotDefault is the note for resetting a toolbar that is none of
// the default toolbars.
var errToolNotDefault = toolNote{msg: "Only the default toolbars (Files, View, Tools) can be reset."}

// errToolHasDefault is the note for restoring a default toolbar that is
// there already.
var errToolHasDefault = toolNote{msg: "There is a toolbar of this name already; reset it instead."}

// restoreArgs are the values of Toolbars RESTORE: the default toolbars by
// name, in lower case.
var restoreArgs = func() []string {
	var names []string
	for _, tb := range defaultToolbars() {
		names = append(names, strings.ToLower(tb.Name))
	}
	return names
}()

// defaultToolbarNamed returns the default toolbar called name (any case).
func defaultToolbarNamed(name string) (toolbarDef, bool) {
	for _, tb := range defaultToolbars() {
		if strings.EqualFold(tb.Name, name) {
			return tb, true
		}
	}
	return toolbarDef{}, false
}

// defaultReferred returns the default toolbar that "default": name of a
// toolbar refers to, or why it cannot; buttons is whether the toolbar
// lists buttons too.
func defaultReferred(name string, buttons bool) (toolbarDef, error) {
	def, ok := defaultToolbarNamed(name)
	if !ok {
		return def, i18n.Errorf(`unknown default toolbar "%s" (%s)`, name, strings.Join(restoreArgs, ", "))
	}
	if buttons {
		return def, i18n.Errorf("default or buttons, not both")
	}
	return def, nil
}

// defaultButtonsOf returns the default toolbar (as in restoreArgs) that has
// just the buttons bs, "" if none has.
func defaultButtonsOf(bs []buttonState) string {
	defs := make([]toolButton, len(bs))
	for i, b := range bs {
		if !b.decoded || b.err != nil {
			return ""
		}
		defs[i] = b.def
	}
	key := buttonsKey(defs)
	if key == "" {
		return ""
	}
	for _, tb := range defaultToolbars() {
		if buttonsKey(tb.Buttons) == key {
			return strings.ToLower(tb.Name)
		}
	}
	return ""
}

// followedName returns the name of the default toolbar whose buttons bs
// are, "" if none: the toolbar with them follows it.
func followedName(bs []buttonState) string {
	def, _ := defaultToolbarNamed(defaultButtonsOf(bs))
	return def.Name
}

// buttonsKey returns bs as JSON, for comparing: missing and empty fields
// are the same.
func buttonsKey(bs []toolButton) string {
	data, err := json.Marshal(bs)
	if err != nil {
		return ""
	}
	return string(data)
}

// hasBar reports whether a toolbar called name (any case) is in s.
func (s *toolbarsState) hasBar(name string) bool {
	return slices.ContainsFunc(s.bars, func(tb toolbarState) bool {
		return tb.err == nil && strings.EqualFold(tb.name, name)
	})
}

// resetBar gives toolbar bar the buttons of its default toolbar again; its
// name, place and whether it is shown stay. With apply false it only
// reports whether it can.
func (s *toolbarsState) resetBar(bar int, apply bool) error {
	if bar < 0 || bar >= len(s.bars) || s.bars[bar].err != nil {
		return errToolOutside
	}
	def, ok := defaultToolbarNamed(s.bars[bar].name)
	if !ok {
		return errToolNotDefault
	}
	if apply {
		s.bars[bar].buttons = barsOf([]toolbarDef{def})[0].buttons
	}
	return nil
}

// resetAll makes the toolbars the default toolbars, as without the file:
// own toolbars, unknown fields and a read error go.
func (s *toolbarsState) resetAll() {
	s.bars = barsOf(defaultToolbars())
	s.readErr, s.kept = nil, false
	s.other, s.rawOther = nil, nil
	s.key = ""
}

// restoreBar adds the default toolbar def at at (newPlace of a toolbar).
func (s *toolbarsState) restoreBar(at toolRow, def toolbarDef) {
	s.bars = slices.Insert(s.bars, at.bar, barsOf([]toolbarDef{def})[0])
}

// onToolPage says why a Toolbars action of what cannot be done now: the
// page "Toolbars" must be shown and nothing be edited or added.
func (u *Window) onToolPage(what string) error {
	p := &u.toolPanel
	if u.menuPage != p || !p.show || p.edit.on {
		return notHere("Toolbars " + what)
	}
	return u.toolAddBlocked()
}

// resetToolbarEnabled says why the toolbar of the cursor row of the page
// "Toolbars" cannot be reset (Toolbars RESET); nil if it can.
func (u *Window) resetToolbarEnabled() error {
	if err := u.onToolPage("RESET"); err != nil {
		return err
	}
	bar, err := u.toolCursorBar("RESET")
	if err != nil {
		return err
	}
	return u.toolbarsState.resetBar(bar, false)
}

// resetToolbar gives the toolbar of the cursor row its default buttons
// again; why it cannot is said in the status row.
func (u *Window) resetToolbar() {
	p := &u.toolPanel
	if err := u.resetToolbarEnabled(); err != nil {
		p.note = err
		return
	}
	bar, _ := u.toolCursorBar("RESET")
	u.toolbarsState.resetBar(bar, true)
	u.toolStructChanged()
	p.cursorTo(toolRow{bar: bar, button: -1})
}

// resetAllToolbarsEnabled says why the toolbars cannot be reset (Toolbars
// RESETALL); also a file that cannot be read can, it is overwritten.
func (u *Window) resetAllToolbarsEnabled() error { return u.onToolPage("RESETALL") }

// resetAllToolbarsAsk makes the toolbars the default toolbars after
// asking; why it cannot is said in the status row.
func (u *Window) resetAllToolbarsAsk() {
	p := &u.toolPanel
	if err := u.resetAllToolbarsEnabled(); err != nil {
		p.note = err
		return
	}
	text := i18n.T("Replace all toolbars with the default toolbars (Files, View, Tools)?\nYour own toolbars and changes are lost. This cannot be undone.")
	if u.toolbarsState.readErr != nil {
		text += "\n\n" + i18n.Tf("%s cannot be read; it is overwritten.", toolbarsFile)
	}
	u.ask(dwidget.Dialog{
		Title:   i18n.T("Reset toolbars"),
		Text:    text,
		Buttons: []string{i18n.T("Reset"), i18n.T("Cancel")},
		Cancel:  1,
	}, 1, func(r dwidget.DialogResult) {
		if r.Button != 0 || u.resetAllToolbarsEnabled() != nil {
			return
		}
		// A file read meanwhile is replaced as well.
		u.toolbarsPending = nil
		u.toolbarsState.resetAll()
		u.toolStructChanged()
		p.cursorTo(toolRow{bar: 0, button: -1})
	})
}

// restoreToolbarPlace returns where the default toolbar called name goes
// (with end at the end), or why it cannot (Toolbars RESTORE).
func (u *Window) restoreToolbarPlace(name string, end bool) (toolRow, toolbarDef, error) {
	p := &u.toolPanel
	def, ok := defaultToolbarNamed(name)
	if err := u.onToolPage("RESTORE"); err != nil || !ok {
		return toolRow{}, def, notHere("Toolbars RESTORE")
	}
	at, err := u.toolNewPlace(p, toolNewToolbar, end)
	if err == nil && u.toolbarsState.hasBar(def.Name) {
		err = errToolHasDefault
	}
	return at, def, err
}

// restoreToolbar adds the default toolbar called name where a new toolbar
// goes; why it cannot is said in the status row.
func (u *Window) restoreToolbar(name string, end bool) {
	p := &u.toolPanel
	at, def, err := u.restoreToolbarPlace(name, end)
	if err != nil {
		p.note = err
		return
	}
	u.toolbarsState.restoreBar(at, def)
	u.toolStructChanged()
	p.cursorTo(at)
}

// toolResetMenu adds the resets to b, the menu of the cursor row or (row
// false) of the free area of the page "Toolbars".
func (u *Window) toolResetMenu(b *menuBuilder, row bool) {
	b.sep()
	if row {
		u.pageItem(b, dwidget.MenuItem{Label: i18n.T("Reset to default")}, u.keys.menus, "Toolbars RESET")
	}
	u.pageItem(b, dwidget.MenuItem{Label: i18n.T("Reset all toolbars…")}, u.keys.menus, "Toolbars RESETALL")
}

// toolRestoreMenu adds the submenu "Default toolbar" to b, the menu New
// of the page "Toolbars" (with end at the end of the toolbars).
func (u *Window) toolRestoreMenu(b *menuBuilder, end bool) {
	b.subItem(dwidget.MenuItem{Label: i18n.T("Default toolbar")}, func(sb *menuBuilder) {
		for _, tb := range defaultToolbars() {
			if !end {
				u.pageItem(sb, dwidget.MenuItem{Label: tb.Name}, u.keys.menus, "Toolbars RESTORE="+strings.ToLower(tb.Name))
				continue
			}
			_, _, err := u.restoreToolbarPlace(tb.Name, true)
			sb.add(dwidget.MenuItem{Label: tb.Name, Disabled: err != nil},
				func(layout.Context) { u.restoreToolbar(tb.Name, true) })
		}
	})
}

// wrapNotHere returns the error of command cmd that is not available if
// err says why, else nil.
func wrapNotHere(cmd string, err error) error {
	if err != nil {
		return notHere(cmd)
	}
	return nil
}
