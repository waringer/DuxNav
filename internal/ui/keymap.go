package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"gioui.org/io/key"

	"github.com/waringer/DuxNav/internal/command"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/i18n"
)

// keymapFile holds the user's keys of the list, the tree and the key panel in the
// configuration directory (M7b2): per key a command line, or null to
// remove the default key.
const keymapFile = "keymap.json"

var keymapMigrations = []config.Migration{
	func(map[string]any) error { return nil },
}

// keymap is the key binding of a window: the defaults with keymap.json
// applied.
type keymap struct {
	list, tree []binding
	keys       []binding // of the key panel (section "keys")
	menus      []binding // of the pages Toolbars and Context menu (section "menus")
	mouse      []binding // clicks (section "mouse"), named by gesture
}

func defaultKeymap() keymap {
	return keymap{list: defaultListBindings, tree: defaultTreeBindings, keys: defaultKeysBindings, menus: defaultMenusBindings, mouse: defaultMouseBindings}
}

// defaultMenusBindings are the default keys of the pages Toolbars and
// Context menu (section "menus"); the cursor keys, Esc and typing stay
// fixed (panelFixedKeys).
var defaultMenusBindings = []binding{
	{key.NameF2, 0, 0, "Toolbars EDIT"}, // first: the key the row menu shows
	{key.NameReturn, 0, 0, "Toolbars EDIT"},
	{key.NameEnter, 0, 0, "Toolbars EDIT"},
	{key.NameInsert, 0, 0, "Toolbars ADD"},
	{key.NameDeleteForward, 0, 0, "Toolbars REMOVE"},
	{key.NameUpArrow, key.ModAlt, 0, "Toolbars UP"},
	{key.NameDownArrow, key.ModAlt, 0, "Toolbars DOWN"},
	{key.NameF10, key.ModShift, 0, "Toolbars MENU"},
	{"L", key.ModShortcut, 0, "Toolbars COMMANDS"},
	{"K", key.ModShortcut, 0, "Keymap"},
	{"B", key.ModShortcut | key.ModShift, 0, "Toolbars"},
	{",", key.ModShortcut, 0, "Settings"},
}

// keyCombo is a key with exactly these modifiers.
type keyCombo struct {
	name key.Name
	mods key.Modifiers
}

// keyNames are the names of keys in keymap.json that are no single
// character, lower case: those of keyLabels and aliases. "enter" is both
// Enter keys, as in the default tables.
var keyNames = map[string][]key.Name{
	"enter": {key.NameReturn, key.NameEnter}, "return": {key.NameReturn, key.NameEnter},
	"del": {key.NameDeleteForward}, "delete": {key.NameDeleteForward},
	"backspace": {key.NameDeleteBackward},
	"ins":       {key.NameInsert}, "insert": {key.NameInsert},
	"esc": {key.NameEscape}, "escape": {key.NameEscape},
	"up": {key.NameUpArrow}, "down": {key.NameDownArrow},
	"left": {key.NameLeftArrow}, "right": {key.NameRightArrow},
	"home": {key.NameHome}, "end": {key.NameEnd},
	"pgup": {key.NamePageUp}, "pageup": {key.NamePageUp},
	"pgdn": {key.NamePageDown}, "pagedown": {key.NamePageDown},
	"space": {key.NameSpace}, "tab": {key.NameTab}, "back": {key.NameBack},
	"plus": {"+"}, "minus": {"-"},
	"f1": {key.NameF1}, "f2": {key.NameF2}, "f3": {key.NameF3}, "f4": {key.NameF4},
	"f5": {key.NameF5}, "f6": {key.NameF6}, "f7": {key.NameF7}, "f8": {key.NameF8},
	"f9": {key.NameF9}, "f10": {key.NameF10}, "f11": {key.NameF11}, "f12": {key.NameF12},
}

// modNames are the modifiers of keymap.json, lower case. Ctrl is the
// shortcut modifier outside macOS, Cmd on macOS.
var modNames = map[string]key.Modifiers{
	"ctrl": key.ModCtrl, "alt": key.ModAlt, "shift": key.ModShift, "cmd": key.ModCommand,
}

// fileMod and fileKey look up the name of a modifier and of a key in
// keymap.json, in any case.
func fileMod(s string) (key.Modifiers, bool) {
	m, ok := modNames[strings.ToLower(s)]
	return m, ok
}

func fileKey(s string) ([]key.Name, bool) {
	ns, ok := keyNames[strings.ToLower(s)]
	return ns, ok
}

// shownMod and shownKey are fileMod and fileKey that also know the names in
// the language of the interface; those come first, so what is shown is read
// as it was meant.
func shownMod(s string) (key.Modifiers, bool) {
	for _, m := range shownModNames {
		if strings.EqualFold(i18n.T(m.name), s) {
			return m.mod, true
		}
	}
	return fileMod(s)
}

func shownKey(s string) ([]key.Name, bool) {
	// An own translation may name two keys the same: always take the first.
	var found key.Name
	for n, m := range shownKeys {
		if strings.EqualFold(i18n.T(m), s) && (found == "" || n < found) {
			found = n
		}
	}
	switch found {
	case "":
		return fileKey(s)
	case key.NameEnter, key.NameReturn:
		return fileKey("enter") // both have the same name
	}
	return []key.Name{found}, true
}

// parseKey parses a key of keymap.json such as "Ctrl+Shift+P", "Alt+Up" or
// "Ctrl++": modifiers in any order and case, then the key. Enter gives both
// Enter keys. The names are English in every language.
func parseKey(s string) ([]keyCombo, error) { return parseKeyAs(s, fileMod, fileKey) }

// parseShownKey is parseKey for a key typed on the page "Keyboard": it takes
// the names in the language of the interface ("Strg+Entf") and those of
// keymap.json.
func parseShownKey(s string) ([]keyCombo, error) { return parseKeyAs(s, shownMod, shownKey) }

// parseKeyAs is parseKey with the names that modOf and keyOf know.
func parseKeyAs(s string, modOf func(string) (key.Modifiers, bool), keyOf func(string) ([]key.Name, bool)) ([]keyCombo, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, i18n.Errorf("no key")
	}
	mods, name, hasMods := "", s, false
	switch {
	case s == "+":
	case strings.HasSuffix(s, "++"):
		mods, name, hasMods = s[:len(s)-2], "+", true
	default:
		if i := strings.LastIndexByte(s, '+'); i >= 0 {
			mods, name, hasMods = s[:i], strings.TrimSpace(s[i+1:]), true
		}
	}
	var m key.Modifiers
	if hasMods {
		for p := range strings.SplitSeq(mods, "+") {
			p = strings.TrimSpace(p)
			mod, ok := modOf(p)
			switch {
			case p == "":
				return nil, i18n.Errorf("empty modifier")
			case !ok:
				return nil, i18n.Errorf(`unknown modifier "%s"`, p)
			case m&mod != 0:
				return nil, i18n.Errorf("%s given twice", p)
			}
			m |= mod
		}
	}
	if name == "" {
		return nil, i18n.Errorf("no key after the modifiers")
	}
	if _, ok := modOf(name); ok {
		return nil, i18n.Errorf("no key after %s", name)
	}
	names, ok := keyOf(name)
	if !ok && strings.ContainsAny(name, " \t") { // a mouse click: "Row MiddleClick"
		g, err := parseGesture(name)
		if err != nil {
			return nil, err
		}
		return []keyCombo{{g, m}}, nil
	}
	if !ok {
		if utf8.RuneCountInString(name) != 1 {
			return nil, i18n.Errorf(`unknown key "%s"`, name)
		}
		names = []key.Name{key.Name(strings.ToUpper(name))} // letters as Gio names them
	}
	out := make([]keyCombo, len(names))
	for i, n := range names {
		out[i] = keyCombo{n, m}
	}
	return out, nil
}

// namedKeys are the key names that type no text.
var namedKeys = func() map[key.Name]bool {
	m := map[key.Name]bool{}
	for _, ns := range keyNames {
		for _, n := range ns {
			m[n] = true
		}
	}
	delete(m, key.NameSpace)
	delete(m, "+")
	delete(m, "-")
	return m
}()

// panelFixedKeys are the keys the key panel keeps: the cursor and Esc
// (filter, close), without modifiers.
var panelFixedKeys = map[key.Name]bool{
	key.NameUpArrow: true, key.NameDownArrow: true, key.NamePageUp: true, key.NamePageDown: true,
	key.NameHome: true, key.NameEnd: true, key.NameEscape: true,
}

// foldKeys collapse and expand the rows of the pages "Toolbars", "Context
// menu" and "Favorites" (F9g); fixed there like the cursor keys.
var foldKeys = map[key.Name]bool{key.NameLeftArrow: true, key.NameRightArrow: true}

// keyAllowed returns why c cannot be bound in section ("list", "tree",
// "keys", "menus" or "mouse"), nil if it can.
func keyAllowed(c keyCombo, section string) error {
	if isGesture(c.name) != (section == "mouse") {
		if section == "mouse" {
			return i18n.Errorf("a key, not a click")
		}
		return i18n.Errorf("a mouse click: belongs to the section mouse")
	}
	if section == "mouse" {
		return gestureAllowed(c.name)
	}
	if !namedKeys[c.name] && c.mods&(key.ModCtrl|key.ModAlt|key.ModCommand) == 0 {
		return i18n.Errorf("types text (filter, jump): needs Ctrl or Alt")
	}
	if c.name == key.NameEscape && section == "list" {
		return i18n.Errorf("fixed in the list (filter, sizes, panels, selection)")
	}
	if section == "keys" && c.mods == 0 && panelFixedKeys[c.name] {
		return i18n.Errorf("fixed in the key panel (cursor, filter)")
	}
	if section == "menus" && c.mods == 0 && (panelFixedKeys[c.name] || foldKeys[c.name]) {
		return i18n.Errorf("fixed in the page (cursor, filter)")
	}
	return nil
}

// applyKeymap applies the entries of one section of keymap.json to the
// default bindings: an entry replaces the bindings of its key, null removes
// them. New bindings come first, so they win over a default with optional
// modifiers and are shown in menus. validate checks a command line. An
// entry with an error is skipped and its error returned by its key; the
// others apply.
func applyKeymap(defaults []binding, entries map[string]*string, section string, validate func(string) error) ([]binding, map[string]error) {
	type entry struct {
		key    string
		combos []keyCombo
		line   *string
	}
	errs := map[string]error{}
	report := func(k string, err error) {
		if errs[k] == nil {
			errs[k] = err
		}
	}
	var es []entry
	owner := map[keyCombo]string{} // the entry a key belongs to
	clash := map[string]bool{}
	for _, k := range slices.Sorted(maps.Keys(entries)) {
		cs, err := parseKey(k)
		if err == nil {
			for _, c := range cs {
				if err = keyAllowed(c, section); err != nil {
					break
				}
			}
		}
		if err == nil && entries[k] != nil {
			err = validate(*entries[k])
		}
		if err != nil {
			report(k, err)
			continue
		}
		for _, c := range cs {
			if o, ok := owner[c]; ok && o != k {
				clash[o], clash[k] = true, true
				report(o, i18n.Errorf(`the same key as "%s"`, k))
				report(k, i18n.Errorf(`the same key as "%s"`, o))
			}
			owner[c] = k
		}
		es = append(es, entry{k, cs, entries[k]})
	}
	bs := slices.Clone(defaults)
	var added []binding
	for _, e := range es {
		if clash[e.key] {
			continue
		}
		for _, c := range e.combos {
			var optional key.Modifiers
			bs = slices.DeleteFunc(bs, func(b binding) bool {
				if b.name == c.name && b.mods == c.mods {
					optional |= b.optional
					return true
				}
				return false
			})
			if e.line != nil {
				added = append(added, binding{c.name, c.mods, optional, *e.line})
			}
		}
	}
	return append(added, bs...), errs
}

// keymapSections are the sections of keymap.json.
//
//i18n:skip names of keymap.json
var keymapSections = []string{"list", "tree", "keys", "menus", "mouse"}

// panelSection reports whether section sec holds the keys of pages of the
// panel Settings ("keys", "menus"), which run only panel commands.
func panelSection(sec string) bool { return sec == "keys" || sec == "menus" }

// lineValidator returns the check of a command line in section sec: the
// pages of the panel Settings run only the commands of the panels (others
// would work on the lister behind it).
func lineValidator(sec string) func(string) error {
	if !panelSection(sec) {
		return commands.Validate
	}
	outside := func() error { return i18n.Errorf("only Keymap, Toolbars and Settings commands in the key panel") }
	if sec == "menus" {
		outside = func() error {
			return i18n.Errorf("only Keymap, Toolbars and Settings commands in the pages Toolbars and Context menu")
		}
	}
	return func(line string) error {
		if call, err := command.Parse(line); err == nil && !panelCommand(call.Name) {
			return outside()
		}
		return commands.Validate(line)
	}
}

// panelCommand reports whether command name opens or works in a panel
// shown in place of the panes (Keymap, Toolbars, Settings): the panels run
// only these.
func panelCommand(name string) bool {
	return strings.EqualFold(name, "Keymap") || strings.EqualFold(name, "Toolbars") || strings.EqualFold(name, "Settings")
}

// keymapState is what loadKeymap read from keymap.json, for the key panel:
// the entries as written (bad ones included) with their errors.
type keymapState struct {
	path    string                        // of keymap.json; "" if the directory is unknown
	exists  bool                          // the file was found
	readErr error                         // the file cannot be read: the default keys apply
	plain   bool                          // no comments or trailing commas
	entries map[string]map[string]*string // section → key → command line (nil: removed)
	errs    map[string]map[string]error   // section → key → why the entry is skipped
	other   []string                      // problems outside the entries (unknown sections)
	raw     map[string]json.RawMessage    // sections not read (unknown or broken), saved as they are
	locked  error                         // why the keys cannot be changed in the panel, nil if they can
	key     string                        // the file as read (canonKey), to tell own writes
}

// entriesFor returns the keys of the entries that bind c, in any spelling
// ("Enter" binds both Enter keys).
func entriesFor(entries map[string]*string, c keyCombo) []string {
	var ks []string
	for k := range entries {
		if cs, err := parseKey(k); err == nil && slices.Contains(cs, c) {
			ks = append(ks, k)
		}
	}
	return ks
}

// comboLabel is the spelling of c in keymap.json.
func comboLabel(c keyCombo) string { return binding{name: c.name, mods: c.mods}.label() }

// putEntry binds c to line (nil: removes the default key): it replaces
// the entries of c in other spellings, so no two entries clash.
func putEntry(entries map[string]*string, c keyCombo, line *string) {
	resetKey(entries, c)
	entries[comboLabel(c)] = line
}

// bindKey binds c to line like putEntry, but where line is the default
// of c (defaults) the entries of c go instead: the file keeps no entry
// that only repeats the default.
func bindKey(entries map[string]*string, defaults []binding, c keyCombo, line *string) {
	if line != nil && slices.ContainsFunc(defaults, func(b binding) bool {
		return b.name == c.name && b.mods == c.mods && sameLine(b.line, *line)
	}) {
		resetKey(entries, c)
		return
	}
	putEntry(entries, c, line)
}

// freeKey leaves c unbound: null if a default key is on c, else its
// entries go.
func freeKey(entries map[string]*string, defaults []binding, c keyCombo) {
	if slices.ContainsFunc(defaults, func(b binding) bool { return b.name == c.name && b.mods == c.mods }) {
		putEntry(entries, c, nil)
		return
	}
	resetKey(entries, c)
}

// resetKey removes the entries of c: its default key, if any, applies.
func resetKey(entries map[string]*string, c keyCombo) {
	for _, k := range entriesFor(entries, c) {
		delete(entries, k)
	}
}

// doc returns keymap.json as it is saved: the reference to its schema,
// the entries, entries with errors included, and the sections not read.
func (s *keymapState) doc() map[string]any {
	d := map[string]any{}
	for k, v := range s.raw {
		d[k] = v
	}
	d["$schema"] = config.SchemaRef(keymapFile)
	d["version"] = len(keymapMigrations)
	for _, sec := range keymapSections {
		switch e := s.entries[sec]; {
		case len(e) == 0:
		case sec == "mouse":
			d[sec] = nestMouse(e)
		default:
			d[sec] = maps.Clone(e)
		}
	}
	return d
}

// problems returns the messages of the errors of s, one per line.
func (s *keymapState) problems() []string {
	ps := slices.Clone(s.other)
	for _, sec := range keymapSections {
		for _, k := range slices.Sorted(maps.Keys(s.errs[sec])) {
			if sec == "mouse" { // as written: by target
				t, c := splitEntry(k)
				ps = append(ps, fmt.Sprintf(`%s "%s" "%s": %v`, sec, t, c, s.errs[sec][k])) //i18n:skip the reason in the dialog and the log is English
				continue
			}
			ps = append(ps, fmt.Sprintf(`%s "%s": %v`, sec, k, s.errs[sec][k])) //i18n:skip the reason in the dialog and the log is English
		}
	}
	return ps
}

// loadKeymap reads keymap.json and returns the key binding, what was read
// (for the key panel) and the messages of its errors. A missing file is
// the default binding; a file that cannot be read is left as it is. It
// reads the disk: only at the start, before the first frame.
func loadKeymap() (keymap, keymapState, []error) {
	km := defaultKeymap()
	st := keymapState{entries: map[string]map[string]*string{}, errs: map[string]map[string]error{}, raw: map[string]json.RawMessage{}, plain: true}
	if dir, err := config.Dir(); err == nil {
		st.path = filepath.Join(dir, keymapFile)
	}
	var f map[string]json.RawMessage
	plain, err := config.LoadPlain(keymapFile, &f, keymapMigrations)
	if errors.Is(err, fs.ErrNotExist) {
		return km, st, nil
	}
	st.exists, st.plain = true, plain
	if err != nil {
		st.readErr = err
		st.locked = i18n.Errorf("%s cannot be read: %v. The default keys are used; editing is off.", keymapFile, err)
		return km, st, []error{i18n.Errorf("%s cannot be read:\n%v\nThe default keys are used; the file is left as it is.", keymapFile, err)}
	}
	st.key = canonKey(f)
	sections := map[string]*[]binding{"list": &km.list, "tree": &km.tree, "keys": &km.keys, "menus": &km.menus, "mouse": &km.mouse}
	for _, name := range slices.Sorted(maps.Keys(f)) {
		if name == "version" || name == "$schema" { // "$schema" is written by doc
			continue
		}
		bs, ok := sections[name]
		if !ok {
			//i18n:skip only for the dialog and the log
			st.other = append(st.other, fmt.Sprintf(`unknown section "%s" (%s)`, name, strings.Join(keymapSections, ", ")))
			st.raw[name] = f[name]
			continue
		}
		var entries map[string]*string
		var err error
		if name == "mouse" { // by target
			var nested map[string]map[string]*string
			if err = json.Unmarshal(f[name], &nested); err == nil {
				entries = flattenMouse(nested)
			}
		} else {
			err = json.Unmarshal(f[name], &entries)
		}
		if err != nil {
			st.other = append(st.other, fmt.Sprintf("%s: %v", name, err)) //i18n:skip the reason in the dialog and the log is English
			st.raw[name] = f[name]
			st.locked = i18n.Errorf(`Section "%s" of %s is not a list of keys; editing is off.`, name, keymapFile)
			continue
		}
		st.entries[name] = entries
		*bs, st.errs[name] = applyKeymap(*bs, entries, name, lineValidator(name))
	}
	ps := st.problems()
	if len(ps) > 0 {
		return km, st, []error{i18n.Errorf("%s has errors; these entries are skipped:\n%s", keymapFile, strings.Join(ps, "\n"))}
	}
	return km, st, nil
}
