package ui

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
)

// Mouse clicks are bound in the section "mouse" of keymap.json, by target:
// {"ListEntry": {"Ctrl+MiddleClick": "Open NEWTAB BACKGROUND"}}. Inside,
// a click is a binding like a key, named by its gesture "Target Click"
// (e.g. "ListEntry MiddleClick"), with the modifiers held; the entries of
// the section are kept flat in that spelling ("Ctrl+ListEntry
// MiddleClick", flattenMouse) and nested again when saved (nestMouse).

// mouseTarget is what a click lands on: its name in keymap.json, its
// label in the key panel, the clicks on it that can be bound and those
// that stay hard-wired, with the reason.
type mouseTarget struct {
	name     string
	label    string
	gestures []string
	fixed    map[string]string
}

var mouseTargets = []mouseTarget{
	{"ListEntry", "List entry", []string{"DoubleClick", "MiddleClick", "RightClick", "Button4", "Button5"}, map[string]string{"Click": "selection"}},
	{"ListBackground", "List background", []string{"DoubleClick", "MiddleClick", "RightClick", "Button4", "Button5"}, map[string]string{"Click": "selection, rubber band"}},
	{"TreeFolder", "Tree folder", []string{"Click", "DoubleClick", "MiddleClick", "RightClick", "Button4", "Button5"}, nil},
	{"TreeBackground", "Tree background", []string{"MiddleClick", "RightClick", "Button4", "Button5"}, nil},
	{"Tab", "Tab", []string{"DoubleClick", "MiddleClick", "RightClick", "Button4", "Button5"}, map[string]string{"Click": "select, drag"}},
	{"TabBar", "Tab bar", []string{"DoubleClick", "MiddleClick", "RightClick", "Button4", "Button5"}, nil},
	{"Back", "Back ←", []string{"Click", "MiddleClick", "RightClick", "Button4", "Button5"}, nil},
	{"Forward", "Forward →", []string{"Click", "MiddleClick", "RightClick", "Button4", "Button5"}, nil},
	{"Up", "Up ↑", []string{"Click", "MiddleClick", "RightClick", "Button4", "Button5"}, nil},
	{"Refresh", "Refresh ⟳", []string{"Click", "MiddleClick", "RightClick", "Button4", "Button5"}, nil},
	{"Favorites", "Favorites ★", []string{"Click", "MiddleClick", "RightClick", "Button4", "Button5"}, nil},
	{"Lister", "Lister", []string{"Button4", "Button5"}, nil},
}

// mouseClicks are the clicks of all targets; clickLabels their names in
// the key panel.
var (
	mouseClicks = []string{"Click", "DoubleClick", "MiddleClick", "RightClick", "Button4", "Button5"}
	clickLabels = map[string]string{
		"Click": "Click", "DoubleClick": "Double click", "MiddleClick": "Middle click",
		"RightClick": "Right click", "Button4": "Button 4", "Button5": "Button 5",
	}
)

// gesture is the binding name of click on target.
func gesture(target, click string) key.Name { return key.Name(target + " " + click) }

// isGesture reports whether n names a mouse click, not a key.
func isGesture(n key.Name) bool { return strings.Contains(string(n), " ") }

// splitGesture returns the target and the click of gesture n.
func splitGesture(n key.Name) (target, click string) {
	target, click, _ = strings.Cut(string(n), " ")
	return target, click
}

// targetByName returns the target named name in any case.
func targetByName(name string) (mouseTarget, bool) {
	for _, t := range mouseTargets {
		if strings.EqualFold(t.name, name) {
			return t, true
		}
	}
	return mouseTarget{}, false
}

// clickName returns the click named s in any case and spacing
// ("middle click"), "" if none.
func clickName(s string) string {
	s = strings.Join(strings.Fields(s), "")
	for _, c := range mouseClicks {
		if strings.EqualFold(c, s) {
			return c
		}
	}
	return ""
}

// clickNames are the labels of the clicks, for messages.
func clickNames(cs []string) string {
	ls := make([]string, len(cs))
	for i, c := range cs {
		ls[i] = clickLabels[c]
	}
	return strings.Join(ls, ", ")
}

// parseGesture parses "Target Click" (the flat spelling) in any case and
// spacing into its binding name; whether the click can be bound on the
// target, gestureAllowed tells.
func parseGesture(s string) (key.Name, error) {
	f := strings.Fields(s)
	if len(f) < 2 {
		return "", fmt.Errorf(`unknown key "%s"`, s)
	}
	t, ok := targetByName(f[0])
	if !ok {
		names := make([]string, len(mouseTargets))
		for i, t := range mouseTargets {
			names[i] = t.name
		}
		return "", fmt.Errorf(`unknown click target "%s" (%s)`, f[0], strings.Join(names, ", "))
	}
	c := clickName(strings.Join(f[1:], ""))
	if c == "" {
		return "", fmt.Errorf(`unknown click "%s" (%s)`, strings.Join(f[1:], " "), clickNames(mouseClicks))
	}
	return gesture(t.name, c), nil
}

// parseClick parses a click on target as the key panel shows it, e.g.
// "Ctrl+Middle click", in any case and spacing.
func parseClick(target, s string) (keyCombo, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return keyCombo{}, fmt.Errorf("no click")
	}
	mods, name := "", s
	if i := strings.LastIndexByte(s, '+'); i >= 0 {
		mods, name = s[:i+1], s[i+1:]
	}
	if clickName(name) == "" {
		return keyCombo{}, fmt.Errorf(`unknown click "%s" (%s)`, strings.TrimSpace(name), clickNames(mouseClicks))
	}
	cs, err := parseKey(mods + target + " " + clickName(name))
	if err != nil {
		return keyCombo{}, err
	}
	return cs[0], nil
}

// gestureAllowed returns why gesture n cannot be bound, nil if it can.
func gestureAllowed(n key.Name) error {
	target, click := splitGesture(n)
	t, ok := targetByName(target)
	if !ok {
		return fmt.Errorf(`unknown click target "%s"`, target)
	}
	if why, ok := t.fixed[click]; ok {
		return fmt.Errorf("%s on %s is fixed (%s)", clickLabels[click], t.label, why)
	}
	if !slices.Contains(t.gestures, click) {
		return fmt.Errorf("%s on %s cannot be bound (possible: %s)", clickLabels[click], t.label, clickNames(t.gestures))
	}
	return nil
}

// targetLabel returns the label of the target named name, the name itself
// if it is unknown.
func targetLabel(name string) string {
	if t, ok := targetByName(name); ok {
		return t.label
	}
	return name
}

// clickLabel is a click as the key panel shows it, e.g. "Ctrl+Middle click".
func clickLabel(c keyCombo) string {
	_, click := splitGesture(c.name)
	l := clickLabels[click]
	if l == "" {
		l = click
	}
	return binding{mods: c.mods}.label() + l
}

// possibleClicks is the hint of what can be bound on target.
func possibleClicks(target string) string {
	t, _ := targetByName(target)
	return fmt.Sprintf("Possible: %s; with Ctrl, Alt, Shift.", clickNames(t.gestures))
}

// splitEntry splits a flat entry key ("Ctrl+ListEntry MiddleClick") into
// its target and the click as nested in keymap.json ("Ctrl+MiddleClick").
func splitEntry(k string) (target, click string) {
	mods, rest := "", k
	if i := strings.LastIndexByte(k, '+'); i >= 0 {
		mods, rest = k[:i+1], k[i+1:]
	}
	target, click, _ = strings.Cut(strings.TrimSpace(rest), " ")
	return target, mods + strings.TrimSpace(click)
}

// flattenMouse turns the section as written (target → click → line) into
// flat entries ("Ctrl+ListEntry MiddleClick" → line).
func flattenMouse(nested map[string]map[string]*string) map[string]*string {
	flat := map[string]*string{}
	for target, clicks := range nested {
		for k, line := range clicks {
			mods, name := "", k
			if i := strings.LastIndexByte(k, '+'); i >= 0 {
				mods, name = k[:i+1], k[i+1:]
			}
			flat[mods+target+" "+strings.TrimSpace(name)] = line
		}
	}
	return flat
}

// nestMouse turns flat entries back into the section as saved.
func nestMouse(flat map[string]*string) map[string]map[string]*string {
	nested := map[string]map[string]*string{}
	for _, k := range slices.Sorted(maps.Keys(flat)) {
		target, click := splitEntry(k)
		if nested[target] == nil {
			nested[target] = map[string]*string{}
		}
		nested[target][click] = flat[k]
	}
	return nested
}

// anyMods are the modifiers a default click ignores, as before clicks
// could be bound.
const anyMods = key.ModCtrl | key.ModAlt | key.ModShift | key.ModCommand

// noShift are the modifiers a default click with Shift ignores.
const noShift = anyMods &^ key.ModShift

// defaultMouseBindings are the default clicks that run commands. With
// Shift a context menu has the extended verbs: that binding comes first,
// the one without Shift takes the other modifiers.
var defaultMouseBindings = []binding{
	{gesture("ListEntry", "DoubleClick"), 0, key.ModAlt, "Open"},
	{gesture("ListEntry", "MiddleClick"), 0, anyMods, "Open NEWTAB BACKGROUND"},
	{gesture("ListEntry", "RightClick"), key.ModShift, noShift, "ContextMenu EXTENDED"},
	{gesture("ListEntry", "RightClick"), 0, noShift, "ContextMenu"},
	{gesture("ListBackground", "RightClick"), key.ModShift, noShift, "ContextMenu EXTENDED"},
	{gesture("ListBackground", "RightClick"), 0, noShift, "ContextMenu"},
	{gesture("TreeFolder", "Click"), 0, anyMods, "Tree OPEN"},
	{gesture("TreeFolder", "DoubleClick"), 0, anyMods, "Tree TOGGLE"},
	{gesture("TreeFolder", "MiddleClick"), 0, anyMods, "Tree OPEN NEWTAB BACKGROUND"},
	{gesture("TreeFolder", "RightClick"), key.ModShift, noShift, "ContextMenu EXTENDED"},
	{gesture("TreeFolder", "RightClick"), 0, noShift, "ContextMenu"},
	{gesture("TreeBackground", "RightClick"), key.ModShift, noShift, "ContextMenu EXTENDED"},
	{gesture("TreeBackground", "RightClick"), 0, noShift, "ContextMenu"},
	{gesture("Tab", "MiddleClick"), 0, anyMods, "Tab CLOSE"},
	{gesture("Tab", "RightClick"), 0, anyMods, "ContextMenu TAB"},
	{gesture("TabBar", "DoubleClick"), 0, anyMods, "Tab NEW"},
	{gesture("TabBar", "RightClick"), 0, anyMods, "ContextMenu TAB"},
	{gesture("Back", "Click"), 0, anyMods, "Go BACK"},
	{gesture("Back", "RightClick"), 0, anyMods, "Go BACK MENU"},
	{gesture("Forward", "Click"), 0, anyMods, "Go FORWARD"},
	{gesture("Forward", "RightClick"), 0, anyMods, "Go FORWARD MENU"},
	{gesture("Up", "Click"), 0, anyMods, "Go UP"},
	{gesture("Refresh", "Click"), 0, anyMods, "Go REFRESH"},
	{gesture("Favorites", "Click"), 0, anyMods, "Favorite MENU"},
	{gesture("Favorites", "RightClick"), 0, anyMods, "Favorite TOGGLE"},
	{gesture("Lister", "Button4"), 0, anyMods, "Go BACK"},
	{gesture("Lister", "Button5"), 0, anyMods, "Go FORWARD"},
}

// mouseLine returns the command line bound to click on target with mods
// held, "" if none.
func mouseLine(bs []binding, target, click string, mods key.Modifiers) string {
	line, _ := lookupBinding(bs, key.Event{Name: gesture(target, click), Modifiers: mods})
	return line
}

// mouseRun runs the command bound to click on target in context x; it
// reports whether one is bound.
func (u *Window) mouseRun(gtx layout.Context, x cmdTarget, target, click string, mods key.Modifiers) bool {
	line := mouseLine(u.keys.mouse, target, click, mods)
	if line == "" {
		return false
	}
	x.mouse, x.via = true, viaMouse
	u.runReported(gtx, x, line)
	return true
}

// clickWords are the clicks as tooltips name them.
var clickWords = map[string]string{
	"Click": "click", "DoubleClick": "double-click", "MiddleClick": "middle-click", "RightClick": "right-click",
	"Button4": "mouse button 4", "Button5": "mouse button 5",
}

// gestureOf returns how a tooltip names the click on target that runs
// line, e.g. "Ctrl+middle-click"; "" if none does.
func gestureOf(bs []binding, target, line string) string {
	for _, b := range bs {
		t, click := splitGesture(b.name)
		if t == target && sameLine(b.line, line) {
			w := clickWords[click]
			if w == "" {
				w = click
			}
			return binding{mods: b.mods}.label() + w // the modifiers, e.g. "Ctrl+"
		}
	}
	return ""
}
