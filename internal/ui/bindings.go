package ui

import (
	"errors"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/ui/widget"
)

// binding binds a key to a command line.
type binding struct {
	name     key.Name
	mods     key.Modifiers // exactly these modifiers
	optional key.Modifiers // and any of these
	line     string
}

func (b binding) matches(e key.Event) bool {
	return e.Name == b.name && e.Modifiers&^b.optional == b.mods
}

// defaultListBindings are the default keys of the lists that run commands;
// keymap.json changes them (keymap.go, Window.keys). Esc, Backspace in a
// filter and typing stay in listKey. The cursor keys come last
// (cursorBindings).
var defaultListBindings = append([]binding{
	{key.NameUpArrow, key.ModAlt, 0, "Go UP"},
	{key.NameDeleteBackward, 0, 0, "Go UP"},
	{key.NameLeftArrow, key.ModAlt, 0, "Go BACK"},
	{key.NameBack, 0, 0, "Go BACK"},
	{key.NameRightArrow, key.ModAlt, 0, "Go FORWARD"},
	{key.NameF5, 0, 0, "Go REFRESH"},
	{"A", key.ModShortcut, 0, "Select ALL"},
	{"I", key.ModShortcut, 0, "Select INVERT"},
	{key.NameSpace, key.ModShortcut, 0, "Select TOGGLE"},
	{"S", key.ModShortcut | key.ModShift, 0, "Select SAMEASOTHER"},
	{"F", key.ModShortcut, 0, "Search PANEL"},
	{"F", key.ModShortcut | key.ModShift, 0, "Filter PANEL"},
	{"+", key.ModShortcut, key.ModShift, "Select PROMPT"},
	{"-", key.ModShortcut, 0, "Select PROMPT DESELECT"},
	{"1", key.ModShortcut | key.ModShift, 0, "Set VIEW=xlarge"}, // as in Explorer
	{"2", key.ModShortcut | key.ModShift, 0, "Set VIEW=large"},  // as in Explorer
	{"3", key.ModShortcut | key.ModShift, 0, "Set VIEW=medium"},
	{"4", key.ModShortcut | key.ModShift, 0, "Set VIEW=power"},
	{"5", key.ModShortcut | key.ModShift, 0, "Set VIEW=list"},
	{"6", key.ModShortcut | key.ModShift, 0, "Set VIEW=details"},
	{"H", key.ModShortcut, 0, "Set HIDDEN=toggle"},
	{"H", key.ModShortcut | key.ModShift, 0, "Set SYSTEM=toggle"},
	{key.NameF9, 0, 0, "Set DUAL=toggle"},
	{key.NameF9, key.ModShortcut, 0, "Set HORIZONTAL=toggle"},
	{key.NameF8, 0, 0, "Set TREE=toggle"},
	{key.NameF3, 0, 0, "Set VIEWER=toggle"},
	{key.NameF3, key.ModShift, 0, "Set VIEWERMODE=cycle"},
	{key.NameTab, 0, 0, "Focus OTHER"},
	{"E", key.ModShortcut | key.ModShift, 0, "Focus TREE"},
	{key.NameF4, 0, 0, "Focus PATH"},
	{"L", key.ModShortcut, 0, "Focus PATH"},
	{"S", key.ModShortcut | key.ModAlt, 0, "Sizes"},
	{"P", key.ModShortcut | key.ModShift, 0, "CommandLine"},
	{key.NameReturn, 0, 0, "Open"},
	{key.NameEnter, 0, 0, "Open"},
	{"C", key.ModShortcut, 0, "Clipboard COPY"},
	{key.NameInsert, key.ModShortcut, 0, "Clipboard COPY"}, // CUA
	{"X", key.ModShortcut, 0, "Clipboard CUT"},
	{"V", key.ModShortcut, 0, "Clipboard PASTE"},
	{key.NameInsert, key.ModShift, 0, "Clipboard PASTE"},
	{"V", key.ModShortcut | key.ModShift, 0, "Clipboard PASTELINK"},
	{key.NameDeleteForward, 0, 0, "Delete"},
	{key.NameDeleteForward, key.ModShift, 0, "Delete PERMANENT"},
	{key.NameF2, 0, 0, "Rename"},
	{key.NameF2, key.ModShift, 0, "Rename PANEL"},
	{"N", key.ModShortcut, 0, "CreateFolder"},
	{"Z", key.ModShortcut, 0, "Undo"},
	{"T", key.ModShortcut, 0, "Tab DUPLICATE"},
	{"W", key.ModShortcut, 0, "Tab CLOSE"},
	{key.NameTab, key.ModShortcut, 0, "Tab NEXT"},
	{key.NameTab, key.ModShortcut | key.ModShift, 0, "Tab PREV"},
	{key.NameLeftArrow, key.ModAlt | key.ModShift, 0, "Tab MOVE=left"},
	{key.NameRightArrow, key.ModAlt | key.ModShift, 0, "Tab MOVE=right"},
	{"Q", key.ModShortcut | key.ModShift, 0, "Tab QUESTION"},
	{"D", key.ModShortcut, 0, "Favorite TOGGLE"},
	{"J", key.ModShortcut, 0, "Jobs"},
	{"K", key.ModShortcut, 0, "Keymap"},
	{"B", key.ModShortcut | key.ModShift, 0, "Toolbars"},
	{",", key.ModShortcut, 0, "Settings"},
	{key.NameF1, 0, 0, "About"},
	{key.NameF10, key.ModShift, 0, "ContextMenu"},
}, cursorBindings(true)...)

// keyLabels are the names of keys in keymap.json where key.Name is a symbol.
// They are never translated; shownKeys are the names shown.
var keyLabels = map[key.Name]string{
	key.NameReturn: "Enter", key.NameEnter: "Enter", key.NameDeleteForward: "Del",
	key.NameDeleteBackward: "Backspace", key.NameInsert: "Ins", key.NameEscape: "Esc",
	key.NameUpArrow: "Up", key.NameDownArrow: "Down", key.NameLeftArrow: "Left", key.NameRightArrow: "Right",
	key.NameHome: "Home", key.NameEnd: "End", key.NamePageUp: "PgUp", key.NamePageDown: "PgDn",
	"+": "Plus", "-": "Minus",
}

// label is the spelling of b in keymap.json, e.g. "Ctrl+Shift+V": English
// in every language. What is shown takes shown.
func (b binding) label() string {
	s := ""
	if b.mods&key.ModCommand != 0 { // the shortcut modifier on macOS
		s += "Cmd+"
	}
	if b.mods&key.ModCtrl != 0 {
		s += "Ctrl+"
	}
	if b.mods&key.ModAlt != 0 {
		s += "Alt+"
	}
	if b.mods&key.ModShift != 0 {
		s += "Shift+"
	}
	if l, ok := keyLabels[b.name]; ok {
		return s + l
	}
	return s + string(b.name)
}

// shownKeys are the names of keys in menus, in tooltips and on the page
// "Keyboard", for those that have one; letters, signs and function keys stay as Gio names them.
var shownKeys = map[key.Name]i18n.Msg{
	key.NameReturn: "key\x04Enter", key.NameEnter: "key\x04Enter", key.NameDeleteForward: "key\x04Del",
	key.NameDeleteBackward: "key\x04Backspace", key.NameInsert: "key\x04Ins", key.NameEscape: "key\x04Esc",
	key.NameUpArrow: "key\x04Up", key.NameDownArrow: "key\x04Down", key.NameLeftArrow: "key\x04Left", key.NameRightArrow: "key\x04Right",
	key.NameHome: "key\x04Home", key.NameEnd: "key\x04End", key.NamePageUp: "key\x04PgUp", key.NamePageDown: "key\x04PgDn",
	key.NameSpace: "key\x04Space", key.NameTab: "key\x04Tab", key.NameBack: "key\x04Back",
	"+": "key\x04Plus", "-": "key\x04Minus",
}

// shown is the text of b in menus, in tooltips and on the page "Keyboard",
// in the language of the interface; parseShownKey reads it.
func (b binding) shown() string {
	s := shownMods(b.mods)
	if m, ok := shownKeys[b.name]; ok {
		return s + i18n.T(m)
	}
	return s + string(b.name)
}

// shownModNames are the names of the modifiers as shown, in their order.
var shownModNames = []struct {
	mod  key.Modifiers
	name i18n.Msg
}{
	{key.ModCommand, "key\x04Cmd"}, // the shortcut modifier on macOS
	{key.ModCtrl, "key\x04Ctrl"},
	{key.ModAlt, "key\x04Alt"},
	{key.ModShift, "key\x04Shift"},
}

// shownMods is the part of shown before the key, e.g. "Ctrl+Shift+".
func shownMods(mods key.Modifiers) string {
	s := ""
	for _, m := range shownModNames {
		if mods&m.mod != 0 {
			s += i18n.T(m.name) + "+"
		}
	}
	return s
}

// sameLine reports whether two command lines are the same, ignoring case
// and spacing.
func sameLine(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}

// shortcutIn returns the key of line in binding table bs (the list's or the
// tree's) as shown, "" if none.
func shortcutIn(bs []binding, line string) string {
	for _, b := range bs {
		if sameLine(b.line, line) {
			return b.shown()
		}
	}
	return ""
}

// lookupBinding returns the command line bound to e in bs.
func lookupBinding(bs []binding, e key.Event) (string, bool) {
	for _, b := range bs {
		if b.matches(e) {
			return b.line, true
		}
	}
	return "", false
}

// bindingFilters returns the key filters for the keys of bs on tag.
func bindingFilters(tag event.Tag, bs []binding) []event.Filter {
	out := make([]event.Filter, len(bs))
	for i, b := range bs {
		out[i] = key.Filter{Focus: tag, Name: b.name, Required: b.mods, Optional: b.optional}
	}
	return out
}

// runBinding runs the command line of a key in pane p. Errors show as a
// dialog, but a key whose command has nothing to work on does nothing, as
// before there were commands (no other lister, no files, nothing to undo).
func (u *Window) runBinding(gtx layout.Context, p paneParts, line string) {
	u.runReported(gtx, cmdTarget{p: p, via: viaKey}, line)
}

// runReported runs line on x for a key or a menu: an error shows as a
// dialog in the tab of x (also one from the background), nothing to do
// stays silent.
func (u *Window) runReported(gtx layout.Context, x cmdTarget, line string) {
	report := func(err error) {
		if err != nil && !isDisabled(err) {
			u.cmdError(x, line, err)
		}
	}
	if err := u.runCommandOn(gtx, x, line, report); !errors.Is(err, errPending) {
		report(err)
	}
}

// runButton runs line on the active lister for a button of the window (a
// panel or a dialog).
func (u *Window) runButton(gtx layout.Context, line string) {
	x := u.toolbarTarget()
	x.via = viaButton
	u.runReported(gtx, x, line)
}

// cmdItem adds menu item it that runs line on x: the key text comes from
// the binding table, and the item is greyed out if the command has nothing
// to do there.
func (u *Window) cmdItem(b *menuBuilder, it widget.MenuItem, x cmdTarget, line string) {
	bs := u.keys.list
	if x.tree {
		bs = u.keys.tree
	}
	u.cmdItemKeys(b, it, x, bs, line)
}

// pageItem is cmdItem for the menus of the pages of the panel "Settings":
// line works on the page, bs are the keys of its section.
func (u *Window) pageItem(b *menuBuilder, it widget.MenuItem, bs []binding, line string) {
	u.cmdItemKeys(b, it, u.toolbarTarget(), bs, line)
}

// cmdItemKeys is cmdItem with the key text from bs.
func (u *Window) cmdItemKeys(b *menuBuilder, it widget.MenuItem, x cmdTarget, bs []binding, line string) {
	if it.Shortcut == "" { // the favorites menu shows the path there
		it.Shortcut = shortcutIn(bs, line)
	}
	it.Disabled = it.Disabled || u.commandDisabled(x, line)
	x.via = viaMenu
	b.add(it, func(gtx layout.Context) { u.runReported(gtx, x, line) })
}
