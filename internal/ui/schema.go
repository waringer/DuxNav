package ui

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/config"
	"github.com/waringer/DuxNav/internal/diag/dlog"
	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/rename"
	"github.com/waringer/DuxNav/internal/ui/theme"
	"github.com/waringer/DuxNav/internal/ui/uiicons"
)

// configSchemas are the JSON schemas DuxNav writes for its configuration
// files, by file name (config.WriteSchema).
var configSchemas = map[string]func() *config.Schema{
	app.SettingsFile:  settingsSchema,
	keymapFile:        keymapSchema,
	toolbarsFile:      toolbarsSchema,
	contextMenuFile:   contextMenuSchema,
	presetsFile:       presetsSchema,
	renamePresetsFile: renamePresetsSchema,
	filterPresetsFile: filtersSchema,
	theme.FileName:    themeSchema,
}

// writeSchemas writes the schemas of configSchemas; it reads and writes
// the disk: not on the UI goroutine. Without a schema an editor only
// lacks its help, so errors are logged.
func writeSchemas() {
	for name, schema := range configSchemas {
		if err := config.WriteSchema(name, schema()); err != nil {
			dlog.Errorf("schema of %s: %v", name, err)
		}
	}
}

// schemaRefProperty is the property "$schema" of a configuration file.
func schemaRefProperty(name string) *config.Schema {
	return &config.Schema{Type: "string", Description: "The JSON schema of this file, for editors; DuxNav writes " + config.SchemaRef(name) + "."}
}

// versionProperty is the property "version" of a configuration file with
// migrations up to version v.
func versionProperty(v int) *config.Schema {
	max := float64(v)
	return &config.Schema{Type: "integer", Minimum: new(float64), Maximum: &max,
		Description: "The version of the file's format; older files are upgraded when read."}
}

// settingsSchema is the schema of settings.json, with the texts of the
// panel "Settings" (settingDefs).
func settingsSchema() *config.Schema {
	sections := map[string]*config.Schema{
		"tree":        (&config.Schema{Type: "object", Description: "The folder tree (page Tree)."}).Closed(),
		"lister":      (&config.Schema{Type: "object", Description: "The file lists (page Lister)."}).Closed(),
		"tabs":        (&config.Schema{Type: "object", Description: "The tab bars (page Tabs)."}).Closed(),
		"jobs":        (&config.Schema{Type: "object", Description: "Copying, moving and deleting (page Jobs)."}).Closed(),
		"appearance":  (&config.Schema{Type: "object", Description: "The look of the windows (page Appearance)."}).Closed(),
		"diagnostics": (&config.Schema{Type: "object", Description: "Help for finding faults (page Diagnostics)."}).Closed(),
		"update":      (&config.Schema{Type: "object", Description: "The check for new versions (page Updates)."}).Closed(),
		"thumbnails":  (&config.Schema{Type: "object", Description: "The thumbnails of the tile views and their cache (page Lister)."}).Closed(),
		"viewer":      (&config.Schema{Type: "object", Description: "The viewer panel (page Lister)."}).Closed(),
		"system":      (&config.Schema{Type: "object", Description: "DuxNav in Windows (page System)."}).Closed(),
		"backup":      (&config.Schema{Type: "object", Description: "Backups of the configuration (page Backup)."}).Closed(),
	}
	for _, d := range settingDefs {
		if d.external() {
			continue // not in settings.json
		}
		sec, key, _ := strings.Cut(d.path, ".")
		s := sections[sec]
		if s.Properties == nil {
			s.Properties = map[string]*config.Schema{}
		}
		s.Properties[key] = settingSchema(d)
	}
	ids := make([]any, 0, len(app.GroupIDs()))
	for _, id := range app.GroupIDs() {
		ids = append(ids, id)
	}
	sections["tree"].Properties["groups"] = &config.Schema{
		Type:        "array",
		Description: english(treeGroupsLabel) + ": " + english(treeGroupsHelp),
		Items: (&config.Schema{Type: "object", Required: []string{"id"}, Properties: map[string]*config.Schema{
			"id":   {Enum: ids, Description: "The group."},
			"show": {Type: "boolean", Description: "Whether the tree shows the group."},
		}}).Closed(),
	}
	sections["update"].Properties["dismissed"] = &config.Schema{
		Type:        "string",
		Description: "The release whose line \"… is available\" was closed with ×: it does not show again, a newer release does.",
		Examples:    []any{"Alpha-2026-12-10.01"},
	}
	folders := make([]any, 0, len(app.UserFolderIDs()))
	for _, id := range app.UserFolderIDs() {
		folders = append(folders, id)
	}
	sections["tree"].Properties["userFolders"] = &config.Schema{
		Type:        "array",
		Description: english(userFoldersLabel) + ": " + english(userFoldersHelp),
		Items: (&config.Schema{Type: "object", Required: []string{"id"}, Properties: map[string]*config.Schema{
			"id":   {Enum: folders, Description: "The user folder."},
			"show": {Type: "boolean", Description: "Whether the tree shows the user folder."},
		}}).Closed(),
	}
	root := &config.Schema{
		Draft:       config.SchemaDraft,
		Title:       "DuxNav " + app.SettingsFile,
		Description: "The settings of DuxNav, also changed in the panel Settings (Ctrl+,).",
		Type:        "object",
		Properties: map[string]*config.Schema{
			"$schema": schemaRefProperty(app.SettingsFile),
			"version": versionProperty(app.DefaultSettings().Version),
		},
	}
	for name, s := range sections {
		root.Properties[name] = s
	}
	return root.Closed()
}

// nullIsTrue are the settings with two options that may also be null in the
// file, which is true, as if they were missing.
var nullIsTrue = map[string]bool{"lister.confirmNoBin": true, "lister.markBlanks": true, "lister.markExtBlanks": true}

// settingSchema is the schema of the value of setting d.
func settingSchema(d settingDef) *config.Schema {
	s := &config.Schema{Description: english(d.label) + ": " + english(d.help)}
	switch {
	case d.isOn != nil:
		s.Type = "boolean"
	case d.path == "lister.slowClick":
		// Milliseconds; null (or missing) is no limit, 0 is off.
		s.Type, s.Minimum = []string{"integer", "null"}, new(float64)
		s.Description += " Milliseconds; 0 is off, null (or none) no time limit."
		s.Examples = []any{0, 500, 1000, 2000, nil}
	case d.path == "lister.runEachAsk":
		// A number of items; 0 never asks, null (or missing) is the default.
		s.Type, s.Minimum = []string{"integer", "null"}, new(float64)
		s.Description += fmt.Sprintf(" A number of items; 0 never asks, null (or none) is %d.", app.DefaultRunEachAsk)
		s.Examples = []any{0, 2, 5, app.DefaultRunEachAsk, 25, 100}
	case d.path == "appearance.theme":
		// Any folder of themes goes besides the built-in ones.
		s.Type = "string"
		s.Description += " \"system\", \"dark\", \"light\" or the folder of an own theme (themes/<folder>/theme.json)."
		s.Examples = []any{app.ThemeSystem, app.ThemeDark, app.ThemeLight}
	case d.path == "appearance.language":
		// Any BCP 47 tag goes; those with translations are examples.
		s.Type = []string{"string", "null"}
		s.Description += " A BCP 47 tag such as \"de\", built in or of an own file lang/<tag>.po; null (or none) is the language of the system."
		for _, v := range i18n.Languages() {
			s.Examples = append(s.Examples, v)
		}
	case d.path == "appearance.fontSize":
		// Any size within the limits goes; the steps of the panel are examples.
		lo, hi := float64(app.MinFontSize), float64(app.MaxFontSize)
		s.Type, s.Minimum, s.Maximum = []string{"integer", "null"}, &lo, &hi
		s.Description += fmt.Sprintf(" Points; null (or none) is %d.", app.DefaultFontSize)
		for _, n := range fontSizeSteps {
			s.Examples = append(s.Examples, n)
		}
	case d.path == "diagnostics.pprofPort":
		lo, hi := float64(app.MinPprofPort), float64(app.MaxPprofPort)
		s.Type, s.Minimum, s.Maximum = []string{"integer", "null"}, &lo, &hi
		s.Description += fmt.Sprintf(" null (or none) is %d.", app.DefaultPprofPort)
		s.Examples = []any{app.DefaultPprofPort}
	case d.path == "thumbnails.cacheDir":
		s.Type = "string"
		s.Description += " Empty (or none) is the folder \"thumbs\" in the cache folder of DuxNav."
	case d.path == "backup.dir":
		s.Type = "string"
	case d.path == "thumbnails.cacheSize":
		lo, hi := float64(1), float64(app.MaxThumbCacheSize)
		s.Type, s.Minimum, s.Maximum = []string{"integer", "null"}, &lo, &hi
		s.Description += fmt.Sprintf(" MB; null (or none) is %d.", app.DefaultThumbCacheSize)
		for _, n := range thumbSizeSteps {
			s.Examples = append(s.Examples, n)
		}
	case d.path == "appearance.font":
		// Any font family goes; installed or not is checked when it is used.
		s.Type = []string{"string", "null"}
		s.Description += fmt.Sprintf(" The name of a font family, such as %q; null (or none) is the font of the system.", "Consolas")
	case d.list:
		// Any BCP 47 tag goes; the list of the panel are examples.
		s.Type = []string{"string", "null"}
		s.Description += " A BCP 47 tag such as \"sv\" or \"de-u-co-phonebk\", \"und\" for the Unicode order; null (or none) is the language of the system."
		// The order of English, as the schema is the same in every language.
		for _, v := range sortLanguageList(i18n.English).values {
			s.Examples = append(s.Examples, v)
		}
	default:
		for _, v := range d.values {
			var j any = v
			if d.jsonValue != nil {
				j = d.jsonValue(v)
			}
			s.Enum = append(s.Enum, j)
		}
		s.EnumDescriptions = englishTexts(d.labels)
		if nullIsTrue[d.path] {
			s.Enum = append(s.Enum, nil)
			s.EnumDescriptions = append(s.EnumDescriptions, "The default, as true")
		}
	}
	return s
}

// keymapSchema is the schema of keymap.json: the keys of the sections
// and the clicks of the targets (by pattern, in any case), the command
// lines (by their command), the defaults as suggestions.
func keymapSchema() *config.Schema {
	all := commands.Names()
	var panel []string
	for _, n := range all {
		if panelCommand(n) {
			panel = append(panel, n)
		}
	}
	root := &config.Schema{
		Draft:       config.SchemaDraft,
		Title:       "DuxNav " + keymapFile,
		Description: "The keys and clicks of DuxNav, also changed in the panel Settings (pages Keyboard and Mouse). Per key a command line, or null to remove the default key.",
		Type:        "object",
		Properties: map[string]*config.Schema{
			"$schema": schemaRefProperty(keymapFile),
			"version": versionProperty(len(keymapMigrations)),
			"list":    keySectionSchema("The keys of the file lists.", defaultListBindings, all),
			"tree":    keySectionSchema("The keys of the folder tree.", defaultTreeBindings, all),
			"keys":    keySectionSchema("The keys of the pages Keyboard and Mouse of the panel Settings; only Keymap, Toolbars and Settings commands.", defaultKeysBindings, panel),
			"menus":   keySectionSchema("The keys of the pages Toolbars and Context menu of the panel Settings; only Keymap, Toolbars and Settings commands.", defaultMenusBindings, panel),
			"mouse":   mouseSchema(all),
		},
	}
	return root.Closed()
}

// keySectionSchema is the schema of a section of keys: names by
// keyPattern, values by lineSchema, the default keys as properties.
func keySectionSchema(desc string, defaults []binding, names []string) *config.Schema {
	return &config.Schema{
		Type:                 "object",
		Description:          desc + " A key is modifiers (Ctrl, Alt, Shift, Cmd) joined by + with a key name, such as \"Ctrl+Shift+P\"; null removes a default key.",
		PropertyNames:        &config.Schema{Pattern: keyPattern()},
		AdditionalProperties: lineSchema("", names),
		Properties:           defaultProperties(defaults, names, func(b binding) string { return b.label() }),
	}
}

// mouseSchema is the schema of the section mouse: per target the clicks
// that can be bound.
func mouseSchema(names []string) *config.Schema {
	s := &config.Schema{
		Type:        "object",
		Description: "The mouse clicks, by target: per click (with modifiers, such as \"Ctrl+MiddleClick\") a command line, or null to remove a default click.",
		Properties:  map[string]*config.Schema{},
	}
	for _, t := range mouseTargets {
		var defaults []binding
		for _, b := range defaultMouseBindings {
			if target, _ := splitGesture(b.name); target == t.name {
				defaults = append(defaults, b)
			}
		}
		s.Properties[t.name] = &config.Schema{
			Type:                 "object",
			Description:          english(t.label) + ". Possible: " + clickNames(t.gestures).Error() + "; with Ctrl, Alt, Shift.",
			PropertyNames:        &config.Schema{Pattern: clickPattern(t.gestures)},
			AdditionalProperties: lineSchema("", names),
			Properties: defaultProperties(defaults, names, func(b binding) string {
				_, click := splitGesture(b.name)
				return binding{mods: b.mods}.label() + click
			}),
		}
	}
	return s.Closed()
}

// defaultProperties are the default bindings by their spelling in the
// file (label), described by their command lines.
func defaultProperties(defaults []binding, names []string, label func(binding) string) map[string]*config.Schema {
	lines := map[string][]string{}
	var order []string
	for _, b := range defaults {
		l := label(b)
		if _, ok := lines[l]; !ok {
			order = append(order, l)
		}
		if !slices.Contains(lines[l], b.line) { // both Enter keys
			lines[l] = append(lines[l], b.line)
		}
	}
	ps := map[string]*config.Schema{}
	for _, l := range order {
		ps[l] = lineSchema("Default: "+strings.Join(lines[l], "; "), names)
	}
	return ps
}

// lineSchema is the schema of a command line of one of the commands
// names, or null.
func lineSchema(desc string, names []string) *config.Schema {
	return &config.Schema{
		Type:        []string{"string", "null"},
		Description: desc,
		Pattern:     commandPattern(names),
		Examples:    commandExamples(names),
	}
}

// commandPattern matches a command line of one of the commands names, in
// any case.
func commandPattern(names []string) string {
	alts := make([]string, len(names))
	for i, n := range names {
		alts[i] = ciPattern(n)
	}
	return `^\s*(?:` + strings.Join(alts, "|") + `)(?:\s|$)`
}

// commandExamples are the commands names as suggestions.
func commandExamples(names []string) []any {
	examples := make([]any, len(names))
	for i, n := range names {
		examples[i] = n
	}
	return examples
}

// modPattern matches the modifiers of a key or click, each followed by +.
func modPattern() string {
	mods := slices.Sorted(maps.Keys(modNames))
	for i, m := range mods {
		mods[i] = ciPattern(m)
	}
	return `(?:(?:` + strings.Join(mods, "|") + `)\s*\+\s*)*`
}

// keyPattern matches a key as parseKey reads it: modifiers, then a key
// name of keyNames or a single character, in any case.
func keyPattern() string {
	names := slices.Sorted(maps.Keys(keyNames))
	for i, n := range names {
		names[i] = ciPattern(n)
	}
	return `^\s*` + modPattern() + `(?:` + strings.Join(names, "|") + `|\S)\s*$`
}

// clickPattern matches a click of clicks with modifiers as flattenMouse
// and clickName read it: in any case, with spaces between its words
// ("Middle Click").
func clickPattern(clicks []string) string {
	alts := make([]string, len(clicks))
	for i, c := range clicks {
		var b strings.Builder
		for j, r := range c {
			if j > 0 && (unicode.IsUpper(r) || unicode.IsDigit(r)) {
				b.WriteString(`\s*`)
			}
			b.WriteString(ciPattern(string(r)))
		}
		alts[i] = b.String()
	}
	return `^\s*` + modPattern() + `(?:` + strings.Join(alts, "|") + `)\s*$`
}

// ciPattern is a pattern matching s in any case: JSON schemas use
// ECMA-262 patterns, which have no (?i).
func ciPattern(s string) string {
	var b strings.Builder
	for _, r := range s {
		lo, up := unicode.ToLower(r), unicode.ToUpper(r)
		if lo != up {
			b.WriteString("[" + string(up) + string(lo) + "]")
			continue
		}
		b.WriteString(regexp.QuoteMeta(string(r)))
	}
	return b.String()
}

// toolbarsSchema is the schema of toolbars.json: the toolbars with their
// buttons, separators and menus (nested to any depth), the commands of
// their lines and the built-in icons as suggestions.
func toolbarsSchema() *config.Schema {
	m := newMenuSchemas()
	ref, str, required, fields := schemaRef, m.str, schemaRequired, m.fields
	defaults := []any{}
	for _, n := range restoreArgs {
		defaults = append(defaults, n)
	}
	toolbar := &config.Schema{
		Type:        "object",
		Description: "A toolbar.",
		Properties: map[string]*config.Schema{
			"name":   str("The name of the toolbar, for Toolbar NAME=… and the right-click menu."),
			"hidden": {Type: "boolean", Description: "true keeps the toolbar out of the window; it stays in the file and the page Toolbars."},
			"position": {Enum: []any{"", posTop, posBottom}, EnumDescriptions: []string{"At the top.", "At the top of the window.", "At the bottom of the window."},
				Description: "Where the toolbar stands: at the top (default) or at the bottom of the window."},
			"row": {Enum: []any{"", rowNew, rowSame}, EnumDescriptions: []string{"A row of its own.", "A row of its own.", "In the row of the toolbar before it in the file (at the same position)."},
				Description: "Whether the toolbar starts a row of its own (default) or stands in the row of the toolbar before it."},
			"align": {Enum: []any{"", alignLeft, alignRight}, EnumDescriptions: []string{"At the left.", "At the left of its row.", "At the right of its row."},
				Description: "Whether the toolbar stands at the left (default) or at the right of its row."},
			"offset": {Type: "integer", Minimum: new(0.0), Maximum: new(float64(maxOffset)),
				Description: "Where the toolbar stands in its row, in dp: a left toolbar that far from the left edge to its start, a right one that far from the right edge to its end. Missing: right after the left toolbar before it in the file, or right before the right one after it. A toolbar lying over another one shortens the one lower down (earlier in the file) on the side facing it, down to its more button. Set by dragging the toolbar with Alt by its grip."},
			"default": {Enum: defaults, Description: "Instead of buttons: the toolbar has the buttons of this default toolbar and follows its changes in new versions of DuxNav."},
			"buttons": {Type: "array", Description: "The buttons and separators of the toolbar.", Items: ref("button")},
		},
		Not: required("default", "buttons"),
	}
	button := &config.Schema{
		Description: "A button: a command, a menu or both (a split button), with a text, an icon or both; or a separator {\"separator\": true}.",
		If:          m.isSeparator,
		Then:        ref("separator"),
		Else: (&config.Schema{
			Type:       "object",
			Properties: fields("The tooltip; else the text or the command line."),
			AllOf: []*config.Schema{
				{AnyOf: []*config.Schema{required("command"), required("menu")}},
				{AnyOf: []*config.Schema{required("text"), required("icon")}},
			},
		}).Closed(),
	}
	root := &config.Schema{
		Draft:       config.SchemaDraft,
		Title:       "DuxNav " + toolbarsFile,
		Description: "The toolbars of DuxNav, also changed on the page Toolbars of the panel Settings (Ctrl+Shift+B).",
		Type:        "object",
		Required:    []string{"toolbars"},
		Properties: map[string]*config.Schema{
			"$schema":  schemaRefProperty(toolbarsFile),
			"version":  versionProperty(len(toolbarMigrations)),
			"toolbars": {Type: "array", Description: "The toolbars, from the top; an empty list shows none.", Items: ref("toolbar")},
		},
		Definitions: m.definitions("The items of a drop-down menu; with a command too, the button is a split button."),
	}
	root.Definitions["toolbar"] = toolbar.Closed()
	root.Definitions["button"] = button
	return root.Closed()
}

// schemaRef refers to definition name of the schema.
func schemaRef(name string) *config.Schema { return &config.Schema{Ref: "#/definitions/" + name} }

// schemaRequired is a schema requiring properties names.
func schemaRequired(names ...string) *config.Schema { return &config.Schema{Required: names} }

// menuSchemas are the parts of the schemas of toolbars.json and
// contextmenu.json for menu items: the fields of an item and the
// definitions "item", "separator", "menu", "command" and "icon".
type menuSchemas struct {
	isSeparator *config.Schema // matches a separator {"separator": true}
}

func newMenuSchemas() menuSchemas {
	return menuSchemas{isSeparator: &config.Schema{Required: []string{"separator"}, Properties: map[string]*config.Schema{"separator": {Const: true}}}}
}

func (menuSchemas) str(desc string) *config.Schema {
	return &config.Schema{Type: "string", Description: desc}
}

// fields returns the fields of a button or menu item that is no
// separator.
func (m menuSchemas) fields(tip string) map[string]*config.Schema {
	return map[string]*config.Schema{
		"text":      m.str("The text on the button or in the menu."),
		"icon":      schemaRef("icon"),
		"tip":       m.str(tip),
		"command":   schemaRef("command"),
		"menu":      schemaRef("menu"),
		"separator": {Const: false, Description: "true makes a separator, without other fields."},
	}
}

// item returns the schema of a menu item that is no separator, with the
// fields extra besides those of fields (nil: none).
func (m menuSchemas) item(extra map[string]*config.Schema) *config.Schema {
	ps := m.fields("The tooltip of an item with a command; a submenu has none.")
	maps.Copy(ps, extra)
	return (&config.Schema{
		Type:       "object",
		Properties: ps,
		Required:   []string{"text"},
		OneOf:      []*config.Schema{schemaRequired("command"), schemaRequired("menu")},
		If:         schemaRequired("menu"),
		Then:       &config.Schema{Not: schemaRequired("tip")},
	}).Closed()
}

// definitions returns the definitions of menu items; menu describes a
// menu (a list of items).
func (m menuSchemas) definitions(menu string) map[string]*config.Schema {
	one := 1
	names := commands.Names()
	icons := []any{}
	for _, n := range uiicons.NamedIcons() {
		icons = append(icons, app.IconTabler+n)
	}
	return map[string]*config.Schema{
		"item": {
			Description: "An item of a menu: a text with a command or a submenu; or a separator {\"separator\": true}.",
			If:          m.isSeparator,
			Then:        schemaRef("separator"),
			Else:        m.item(nil),
		},
		"separator": (&config.Schema{Type: "object", Description: "A separator.",
			Properties: map[string]*config.Schema{"separator": {Const: true}}}).Closed(),
		"menu": {Type: "array", MinItems: &one, Items: schemaRef("item"), Description: menu},
		"command": {Type: []string{"string", "array"}, MinItems: &one, Pattern: commandPattern(names), Examples: commandExamples(names),
			Description: "A command line, or a list of them run one after the other.",
			Items:       &config.Schema{Type: "string", Pattern: commandPattern(names), Examples: commandExamples(names)}},
		"icon": {Description: "tabler:<name> for a built-in icon, <file>,<index> for an icon in an .ico, .exe or .dll file (%SystemRoot% allowed), shell:<path> for the icon the lister shows for a file or folder.",
			AnyOf: []*config.Schema{
				{Enum: icons},
				{Type: "string", Pattern: `^shell:.+`},
				{Type: "string", Pattern: `^.+,\d+$`},
			}},
	}
}

// contextMenuSchema is the schema of contextmenu.json: entries as the
// items of a toolbar menu, with their filters match and folders.
func contextMenuSchema() *config.Schema {
	m := newMenuSchemas()
	entry := &config.Schema{
		Description: "An own entry of the context menu of list entries: a text with a command or a submenu, shown for the entries its filters match; or a separator {\"separator\": true}.",
		If:          m.isSeparator,
		Then:        schemaRef("separator"),
		Else: m.item(map[string]*config.Schema{
			"match": {Type: "array", Items: &config.Schema{Type: "string", Pattern: ".", Description: "A pattern (not empty)."},
				Description: "Name patterns of the files the entry is for: wildcards (*.jpg) or a regular expression after re:, case-insensitive. Missing: every file; []: none.",
				Examples:    []any{[]any{"*.jpg", "*.png"}, []any{`re:\.(jpe?g|png)$`}, []any{}}},
			"folders": {Type: "boolean", Description: "true shows the entry for folders and drives too."},
		}),
	}
	root := &config.Schema{
		Draft:       config.SchemaDraft,
		Title:       "DuxNav " + contextMenuFile,
		Description: "Own entries of the context menu of list entries in DuxNav, below the built-in ones; an entry shows if every entry the menu is for matches it.",
		Type:        "object",
		Required:    []string{"entries"},
		Properties: map[string]*config.Schema{
			"$schema": schemaRefProperty(contextMenuFile),
			"version": versionProperty(len(ctxMenuMigrations)),
			"entries": {Type: "array", Description: "The entries, in the order of the menu.", Items: schemaRef("entry")},
		},
		Definitions: m.definitions("The items of a submenu."),
	}
	root.Definitions["entry"] = entry
	return root.Closed()
}

// enumOf returns names as the values of an enum.
func enumOf(names []string) []any {
	vs := make([]any, len(names))
	for i, n := range names {
		vs[i] = n
	}
	return vs
}

// presetValues are the values of of for all locations of presets, each
// once, in the order of the first location having it.
func presetValues(of func(kind int) []string) []string {
	var vs []string
	for _, l := range presetLocations {
		for _, v := range of(l.kind) {
			if !slices.Contains(vs, v) {
				vs = append(vs, v)
			}
		}
	}
	return vs
}

// presetsSchema is the schema of presets.json: the view presets, each with
// at least one of view, columns and sort, and the columns and sorts of the
// kind of location it is for. Names, columns and sort levels given twice
// are only found by DuxNav.
func presetsSchema() *config.Schema {
	levels := maxPresetSort
	zero := 0.0
	column := (&config.Schema{
		Type:        "object",
		Description: "A column, in the order shown; the name column comes first anyway.",
		Required:    []string{"id"},
		Properties: map[string]*config.Schema{
			"id":    {Type: "string", Enum: enumOf(presetValues(columnIDsIn)), Description: "The column, as in the command Column; only those of the location."},
			"width": {Type: "number", Minimum: &zero, Description: "The width in dp; missing or 0: the default width."},
		},
	}).Closed()
	level := (&config.Schema{
		Type:        "object",
		Description: "A sort level; the first sorts, the others decide ties.",
		Required:    []string{"by"},
		Properties: map[string]*config.Schema{
			"by":   {Type: "string", Enum: enumOf(presetValues(sortNamesIn)), Description: "What is sorted by, as in Set SORT; only what the location has."},
			"desc": {Type: "boolean", Description: "true sorts descending."},
		},
	}).Closed()
	// The columns, sorts and groups of each location. Without "required" an "if"
	// holds when the location is missing: so for folders, not the others.
	var byLocation []*config.Schema
	for _, l := range presetLocations {
		var req []string
		if l.kind != app.KindNone {
			req = []string{"location"}
		}
		byLocation = append(byLocation, &config.Schema{
			If: &config.Schema{Required: req, Properties: map[string]*config.Schema{"location": {Const: l.name}}},
			Then: &config.Schema{Properties: map[string]*config.Schema{
				"columns": {Items: &config.Schema{Properties: map[string]*config.Schema{"id": {Enum: enumOf(columnIDsIn(l.kind))}}}},
				"fill":    {Enum: enumOf(append(columnIDsIn(l.kind), presetNoFill))},
				"sort":    {Items: &config.Schema{Properties: map[string]*config.Schema{"by": {Enum: enumOf(sortNamesIn(l.kind))}}}},
				"group":   {Enum: enumOf(groupNamesIn(l.kind))},
			}},
		})
	}
	// A fill column only with columns.
	byLocation = append(byLocation, &config.Schema{If: schemaRequired("fill"), Then: schemaRequired("columns")})
	preset := (&config.Schema{
		Type:        "object",
		Description: "A view preset: the parts it has are set on the tab it is applied to, the others stay.",
		Required:    []string{"name"},
		AnyOf:       []*config.Schema{schemaRequired("view"), schemaRequired("columns"), schemaRequired("sort"), schemaRequired("group")},
		AllOf:       byLocation,
		Properties: map[string]*config.Schema{
			"name": {Type: "string", Pattern: `\S`, Description: "The name of the preset (Preset APPLY=<name>), used once over all locations, ignoring case.", Examples: []any{"Photos"}},
			"location": {Type: "string", Enum: enumOf(presetLocationNames()), Description: "Where the preset can be applied; missing: folders.",
				EnumDescriptions: []string{"Folders", "The recycle bin", "Search results", "This PC (the drives)"}},
			"view": {Type: "string", Enum: enumOf(viewNames), Description: "The view, as in Set VIEW.",
				EnumDescriptions: []string{"Details with columns", "Details with large icons in higher rows", "A list of names", "Medium icons", "Large icons", "Extra large icons", "Huge icons"}},
			"columns": {Type: "array", Items: column, Description: "The columns of the details view, with their widths.",
				Examples: []any{[]any{map[string]any{"id": "name", "width": 320}, map[string]any{"id": "modified"}}}},
			"fill": {Type: "string", Enum: enumOf(append(presetValues(columnIDsIn), presetNoFill)),
				Description: fmt.Sprintf("The column filling the list width, one of columns (or name); %q: none. Missing: the tab keeps its own if the preset shows it.", presetNoFill)},
			"sort": {Type: "array", Items: level, MaxItems: &levels, Description: fmt.Sprintf("The sort, at most %d levels.", levels),
				Examples: []any{[]any{map[string]any{"by": "modified", "desc": true}, map[string]any{"by": "name"}}}},
			"group": {Type: "string", Enum: enumOf(groupArgs()),
				Description: fmt.Sprintf("What the entries are grouped by, as in Set GROUP, only what the location has; %q: not grouped. Missing: the tab keeps its grouping.", groupNone)},
		},
	}).Closed()
	root := &config.Schema{
		Draft:       config.SchemaDraft,
		Title:       "DuxNav " + presetsFile,
		Description: "The view presets of DuxNav: named views, columns, sorts and groupings applied to a tab on request (Preset APPLY=<name>).",
		Type:        "object",
		Properties: map[string]*config.Schema{
			"$schema": schemaRefProperty(presetsFile),
			"version": versionProperty(len(presetsMigrations)),
			"presets": {Type: "array", Description: "The presets; DuxNav keeps them sorted by name.", Items: schemaRef("preset")},
		},
		Definitions: map[string]*config.Schema{"preset": preset},
	}
	return root.Closed()
}

// renamePresetsSchema is the schema of rename-presets.json: the presets of
// the rename panel, each with its steps; a step is an object with "type"
// and the fields of its kind, a missing field has the default of the
// panel. Names used twice and settings that do not go together (a
// pattern, a regex) are only found by DuxNav.
func renamePresetsSchema() *config.Schema {
	num := func(lo, hi float64, desc string) *config.Schema {
		return &config.Schema{Type: "integer", Minimum: &lo, Maximum: &hi, Description: desc}
	}
	str := func(desc string) *config.Schema { return &config.Schema{Type: "string", Description: desc} }
	flag := func(desc string) *config.Schema { return &config.Schema{Type: "boolean", Description: desc} }
	scope := func(def string) *config.Schema {
		return &config.Schema{Type: "string", Enum: enumOf(scopeValues), EnumDescriptions: englishTexts(replaceScopes),
			Description: "What the step works on; missing: " + def + "."}
	}
	cases := func(values []string, desc string) *config.Schema {
		return &config.Schema{Type: "string", Enum: enumOf(values), EnumDescriptions: englishTexts(caseNames[:len(values)]), Description: desc}
	}
	const (
		maxCounter = float64(rename.MaxCounter)
		maxPos     = float64(rename.MaxPos)
	)
	step := func(kind renameStepKind, desc string, props map[string]*config.Schema) *config.Schema {
		props["type"] = &config.Schema{Const: stepTypes[kind], Description: "The kind of the step: " + english(stepForms[kind].label) + "."}
		return (&config.Schema{Type: "object", Description: desc, Required: []string{"type"}, Properties: props}).Closed()
	}
	defs := map[string]*config.Schema{
		stepTypes[stepPattern]: step(stepPattern, "A rename pattern with placeholders such as {name} and {ext}.", map[string]*config.Schema{
			"pattern": {Type: "string", Description: "The pattern; missing: " + defaultRenamePattern + " (no change).", Examples: []any{"{date:2006-01-02}_{name}{ext}"}},
		}),
		stepTypes[stepReplace]: step(stepReplace, "Find and replace.", map[string]*config.Schema{
			"find":      str("The text or regular expression to find; missing or empty: the step does nothing."),
			"with":      str("The replacement; with regex, $1 is the first group."),
			"regex":     flag("true: find is a regular expression (Go syntax)."),
			"matchCase": flag("true: upper and lower case must match."),
			"first":     flag("true: only the first match is replaced."),
			"scope":     scope("whole"),
		}),
		stepTypes[stepNumber]: step(stepNumber, "A number counting through the items.", map[string]*config.Schema{
			"start":     num(-maxCounter, maxCounter, "The number of the first item; missing: 1."),
			"step":      {Type: "integer", Minimum: new(-maxCounter), Maximum: new(maxCounter), Not: &config.Schema{Const: 0}, Description: "Added for each item, not 0; negative counts down; missing: 1."},
			"digits":    num(0, rename.MaxDigits, "The least number of digits, padded with zeros; missing or 0: as many as needed."),
			"separator": str(`Between the number and the name (before and after); missing: "_".`),
			"position": {Type: "string", Enum: enumOf(positionValues), EnumDescriptions: englishTexts(numberPositions),
				Description: "Where the number goes; missing: before."},
			"at":      num(0, maxPos, "With position at: the characters of the name before the number; missing: 0."),
			"fromEnd": flag("With position at: at counts from the end of the name."),
		}),
		stepTypes[stepCase]: step(stepCase, "Upper and lower case.", map[string]*config.Schema{
			"name": cases(caseValues, "The case of the name; missing: keep."),
			"ext":  cases(caseExtValues, "The case of the extension; missing: lower."),
		}),
		stepTypes[stepRemove]: step(stepRemove, "Remove characters.", map[string]*config.Schema{
			"count":   num(0, maxPos, "How many characters; missing: 1."),
			"at":      num(0, maxPos, "The characters before them; missing: 0."),
			"fromEnd": flag("true: at counts from the end."),
			"scope":   scope("name"),
		}),
		stepTypes[stepInsert]: step(stepInsert, "Insert a text.", map[string]*config.Schema{
			"text":    str("The text; missing or empty: the step does nothing."),
			"at":      num(0, maxPos, "The characters before it; missing: 0."),
			"fromEnd": flag("true: at counts from the end."),
			"scope":   scope("name"),
		}),
		stepTypes[stepTrim]: step(stepTrim, "Trim white space and more characters at the start and the end.", map[string]*config.Schema{
			"chars": str("More characters to trim besides white space."),
			"start": flag("Trim at the start; missing: true."),
			"end":   flag("Trim at the end; missing: true."),
			"scope": scope("name"),
		}),
	}
	kinds := make([]*config.Schema, len(stepTypes))
	for k, name := range stepTypes {
		kinds[k] = schemaRef(name)
	}
	one := 1
	defs["preset"] = (&config.Schema{
		Type:        "object",
		Description: "A rename preset: steps applied in order, as in the rename panel.",
		Required:    []string{"name", "steps"},
		Properties: map[string]*config.Schema{
			"name": {Type: "string", Pattern: `\S`, Description: "The name of the preset (Rename PRESET=<name>), used once, ignoring case.", Examples: []any{"Photos"}},
			"steps": {Type: "array", MinItems: &one, Items: &config.Schema{OneOf: kinds}, Description: "The steps, each working on the name the one before made.",
				Examples: []any{[]any{
					map[string]any{"type": "replace", "find": "_", "with": " "},
					map[string]any{"type": "number", "start": 1, "digits": 3, "separator": " - "},
				}}},
		},
	}).Closed()
	root := &config.Schema{
		Draft:       config.SchemaDraft,
		Title:       "DuxNav " + renamePresetsFile,
		Description: "The rename presets of DuxNav: named pipelines of the rename panel (Rename PRESET=<name>).",
		Type:        "object",
		Properties: map[string]*config.Schema{
			"$schema": schemaRefProperty(renamePresetsFile),
			"version": versionProperty(len(renamePresetsMigrations)),
			"presets": {Type: "array", Description: "The presets; DuxNav shows them sorted by name.", Items: schemaRef("preset")},
		},
		Definitions: defs,
	}
	return root.Closed()
}

// filtersSchema is the schema of filters.json: named advanced filters,
// each with the criteria of Filter by their argument names. Invalid values
// and names used twice are only found by DuxNav.
func filtersSchema() *config.Schema {
	crit := func(desc string, examples ...any) *config.Schema {
		return &config.Schema{Type: "string", Pattern: `\S`, Description: desc, Examples: examples}
	}
	criteria := (&config.Schema{
		Type:        "object",
		Description: "The criteria, by the argument names of Filter; all must match.",
		Properties: map[string]*config.Schema{
			"NAME":     crit("The name: wildcards * and ?, or a regular expression after re:.", "*.log", `re:^IMG_\d+`),
			"EXT":      crit("Extensions separated by commas, with * and ? as wildcards; a leading . or *. is dropped.", "jpg,jpeg,png", "htm?"),
			"SIZE":     crit("FROM..TO (either side may be missing), one size, or >, >=, <, <=, = a size; units B, KB, MB, GB, TB (1024).", ">100KB", "1MB..10MB"),
			"MODIFIED": crit("FROM..TO of dates (YYYY-MM-DD) or ages (12h, 7d, 2w, 3m, 1y), one date, or a comparison: <7d is newer than 7 days.", "<7d", "2026-01-01..2026-06-30"),
			"CREATED":  crit("As MODIFIED, for the creation time.", ">1y"),
			"ATTR":     crit("+x or -x for r (read-only), h (hidden), s (system), a (archive).", "+h", "-r +a"),
			"SHOW": {Type: "string", Enum: enumOf([]string{"all", "files", "folders"}),
				EnumDescriptions: []string{"Files and folders.", "Only files.", "Only folders."},
				Description:      "Which kinds of entries are shown."},
		},
	}).Closed()
	root := &config.Schema{
		Draft:       config.SchemaDraft,
		Title:       "DuxNav " + filterPresetsFile,
		Description: "The named filters of DuxNav (Filter PRESET=<name>).",
		Type:        "object",
		Properties: map[string]*config.Schema{
			"$schema": schemaRefProperty(filterPresetsFile),
			"version": versionProperty(len(filterPresetsMigrations)),
			"filters": {Type: "array", Description: "The named filters; DuxNav shows them sorted by name.", Items: schemaRef("filter")},
		},
		Definitions: map[string]*config.Schema{
			"filter": (&config.Schema{
				Type:        "object",
				Description: "A named filter: applying it copies its criteria to the tab.",
				Required:    []string{"name", "filter"},
				Properties: map[string]*config.Schema{
					"name":   {Type: "string", Pattern: `\S`, Description: "The name of the filter (Filter PRESET=<name>), used once, ignoring case.", Examples: []any{"Photos"}},
					"filter": criteria,
				},
			}).Closed(),
		},
	}
	return root.Closed()
}
